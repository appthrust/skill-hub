// Unified diff text (`FileDiff.patch`) → hunks of numbered lines for the
// review screen. The server's patch may carry `---`/`+++`/`diff` headers or
// start straight at `@@`; both parse the same.
import type { FileDiff, FileEntry, Finding } from '../api/skill-hub'

export type DiffLine =
  | { kind: 'context'; text: string; oldLine: number; newLine: number }
  | { kind: 'add'; text: string; newLine: number }
  | { kind: 'del'; text: string; oldLine: number }
  /** `\ No newline at end of file` and similar markers. */
  | { kind: 'note'; text: string }

export type Hunk = { header: string; section: string; oldStart: number; oldLines: number; newStart: number; newLines: number; lines: DiffLine[] }

const HUNK_HEADER = /^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@ ?(.*)$/

export function parsePatch(patch: string): Hunk[] {
  const hunks: Hunk[] = []
  let current: Hunk | undefined
  let oldLine = 0
  let newLine = 0
  const lines = patch.split('\n')
  // A trailing newline leaves one empty string that is not a line of the diff.
  if (lines.at(-1) === '') lines.pop()
  for (const raw of lines) {
    const line = raw.endsWith('\r') ? raw.slice(0, -1) : raw
    const header = HUNK_HEADER.exec(line)
    if (header) {
      oldLine = Number(header[1])
      newLine = Number(header[3])
      current = {
        header: line,
        section: header[5] ?? '',
        oldStart: oldLine,
        oldLines: header[2] === undefined ? 1 : Number(header[2]),
        newStart: newLine,
        newLines: header[4] === undefined ? 1 : Number(header[4]),
        lines: [],
      }
      hunks.push(current)
      continue
    }
    // File headers before the first hunk (`diff --git`, `---`, `+++`, `index`).
    if (!current) continue
    const marker = line[0]
    const text = line.slice(1)
    if (marker === '+') current.lines.push({ kind: 'add', text, newLine: newLine++ })
    else if (marker === '-') current.lines.push({ kind: 'del', text, oldLine: oldLine++ })
    else if (marker === '\\') current.lines.push({ kind: 'note', text: line })
    else current.lines.push({ kind: 'context', text: marker === ' ' ? text : line, oldLine: oldLine++, newLine: newLine++ })
  }
  return hunks
}

/** Added and removed line counts of a parsed patch. */
export function hunkStats(hunks: readonly Hunk[]): { added: number; removed: number } {
  let added = 0
  let removed = 0
  for (const hunk of hunks) {
    for (const line of hunk.lines) {
      if (line.kind === 'add') added++
      else if (line.kind === 'del') removed++
    }
  }
  return { added, removed }
}

/** Files of the new version that the diff does not list: unchanged, shown collapsed. */
export function unchangedFiles(files: readonly FileEntry[], diffFiles: readonly Pick<FileDiff, 'path'>[]): FileEntry[] {
  const changed = new Set(diffFiles.map((file) => file.path))
  return files.filter((file) => !changed.has(file.path))
}

/** Findings by file, for marking lines in the diff (`line` 0 = the whole file). */
export function findingsByPath(findings: readonly Finding[]): Map<string, Finding[]> {
  const byPath = new Map<string, Finding[]>()
  for (const finding of findings) {
    const list = byPath.get(finding.path)
    if (list) list.push(finding)
    else byPath.set(finding.path, [finding])
  }
  return byPath
}

/** Block findings first, then warnings; within a severity by path and line. */
export function sortFindings(findings: readonly Finding[]): Finding[] {
  const rank = { block: 0, warn: 1 } as const
  return [...findings].sort((a, b) => rank[a.severity] - rank[b.severity] || (a.path < b.path ? -1 : a.path > b.path ? 1 : 0) || a.line - b.line)
}

/** A long patch starts collapsed so the review page stays scannable; the reader opens it. */
export const COLLAPSE_LINES = 400

/** The DOM id of a file's block in the diff, for links from findings. */
export function diffAnchor(path: string): string {
  // Every other UTF-16 unit becomes `_` + 4 hex digits, so two paths never share an anchor.
  return `diff-${path.replace(/[^A-Za-z0-9-]/g, (char) => `_${char.charCodeAt(0).toString(16).padStart(4, '0')}`)}`
}
