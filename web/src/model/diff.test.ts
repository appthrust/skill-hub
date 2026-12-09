import { describe, expect, test } from 'bun:test'
import { unifiedPatch } from '../dev/mock-skill-hub'
import { diffAnchor, findingsByPath, hunkStats, parsePatch, sortFindings, unchangedFiles, type Hunk } from './diff'

/** The new file's lines as the hunks describe them (context and added lines in order). */
const newSide = (hunks: Hunk[]) => hunks.flatMap((hunk) => hunk.lines.flatMap((line) => (line.kind === 'context' || line.kind === 'add' ? [line.text] : [])))

describe('unified diff parsing', () => {
  test('numbers old and new lines through context, removals and additions; headers before the first hunk are skipped', () => {
    const hunks = parsePatch(['diff --git a/x b/x', '--- a/x', '+++ b/x', '@@ -3,4 +3,5 @@ section', ' keep', '-old', '+new', '+added', ' tail', ' end', ''].join('\n'))
    expect(hunks).toHaveLength(1)
    const [hunk] = hunks
    expect(hunk).toMatchObject({ oldStart: 3, oldLines: 4, newStart: 3, newLines: 5, section: 'section' })
    expect(hunk?.lines).toEqual([
      { kind: 'context', text: 'keep', oldLine: 3, newLine: 3 },
      { kind: 'del', text: 'old', oldLine: 4 },
      { kind: 'add', text: 'new', newLine: 4 },
      { kind: 'add', text: 'added', newLine: 5 },
      { kind: 'context', text: 'tail', oldLine: 5, newLine: 6 },
      { kind: 'context', text: 'end', oldLine: 6, newLine: 7 },
    ])
    expect(hunkStats(hunks)).toEqual({ added: 2, removed: 1 })
  })

  test('several hunks restart numbering; counts default to 1; the no-newline marker is a note, not a line', () => {
    const hunks = parsePatch('@@ -1 +1 @@\n-a\n+b\n\\ No newline at end of file\n@@ -10,2 +10,2 @@\n x\n-y\n+z\n')
    expect(hunks.map((hunk) => [hunk.oldStart, hunk.oldLines, hunk.newStart, hunk.newLines])).toEqual([
      [1, 1, 1, 1],
      [10, 2, 10, 2],
    ])
    expect(hunks[0]?.lines.at(-1)).toEqual({ kind: 'note', text: '\\ No newline at end of file' })
    expect(hunks[1]?.lines.at(-1)).toEqual({ kind: 'add', text: 'z', newLine: 11 })
    expect(hunkStats(hunks)).toEqual({ added: 2, removed: 2 })
    expect(parsePatch('')).toEqual([])
  })

  test('a whole new file reads back from its patch; HTML in a line stays text', () => {
    const text = 'line 1\n<script>alert(1)</script>\nline 3\n'
    const hunks = parsePatch(unifiedPatch('SKILL.md', null, text))
    expect(hunks[0]).toMatchObject({ oldStart: 0, oldLines: 0, newStart: 1, newLines: 3 })
    expect(newSide(hunks)).toEqual(['line 1', '<script>alert(1)</script>', 'line 3'])
  })

  test('a modified file: the hunks carry every changed line with the right numbers', () => {
    const before = Array.from({ length: 20 }, (_, index) => `line ${index + 1}`)
    const after = [...before]
    after[1] = 'changed 2'
    after.splice(15, 0, 'inserted')
    const hunks = parsePatch(unifiedPatch('a.md', `${before.join('\n')}\n`, `${after.join('\n')}\n`))
    expect(hunks).toHaveLength(2)
    expect(hunkStats(hunks)).toEqual({ added: 2, removed: 1 })
    const inserted = hunks[1]?.lines.find((line) => line.kind === 'add')
    expect(inserted).toEqual({ kind: 'add', text: 'inserted', newLine: 16 })
    const changed = hunks[0]?.lines.find((line) => line.kind === 'del')
    expect(changed).toEqual({ kind: 'del', text: 'line 2', oldLine: 2 })
  })
})

describe('review helpers', () => {
  const findings = [
    { rule: 'executable', severity: 'warn' as const, path: 'scripts/a.sh', line: 0, message: '' },
    { rule: 'pipe-to-shell', severity: 'warn' as const, path: 'scripts/a.sh', line: 7, message: '' },
    { rule: 'credential', severity: 'block' as const, path: 'z.md', line: 2, message: '' },
    { rule: 'short-description', severity: 'warn' as const, path: 'SKILL.md', line: 0, message: '' },
  ]

  test('blocks come first, then warnings by path and line; findings group by file', () => {
    expect(sortFindings(findings).map((finding) => `${finding.severity}:${finding.path}:${finding.line}`)).toEqual(['block:z.md:2', 'warn:SKILL.md:0', 'warn:scripts/a.sh:0', 'warn:scripts/a.sh:7'])
    expect(findingsByPath(findings).get('scripts/a.sh')?.map((finding) => finding.line)).toEqual([0, 7])
  })

  test('files the diff does not list are the unchanged ones', () => {
    const entry = (path: string) => ({ path, executable: false, size: 1, sha256: '' })
    expect(unchangedFiles([entry('SKILL.md'), entry('a.md'), entry('b.md')], [{ path: 'a.md' }]).map((file) => file.path)).toEqual(['SKILL.md', 'b.md'])
  })

  test('anchors are valid ids and distinct for paths that differ only in punctuation', () => {
    const anchors = ['a/b.md', 'a_b.md', 'a-b.md', 'a b.md', 'a_002fb.md'].map(diffAnchor)
    expect(new Set(anchors).size).toBe(5)
    for (const anchor of anchors) expect(anchor).toMatch(/^[A-Za-z][A-Za-z0-9_-]*$/)
  })
})
