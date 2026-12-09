// A readable unified diff, one collapsible block per changed file: added lines
// green, removed lines red, both line numbers, hunk headers. A lint finding on
// a line is shown right under that line; a finding about the whole file at the
// top of its block. Very long patches start collapsed. Text is rendered as
// text, never as HTML.
import { ChevronRight, TriangleAlert, OctagonX } from 'lucide-react'
import { Fragment } from 'react'
import type { FileChange, FileDiff, Finding } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { COLLAPSE_LINES, diffAnchor, hunkStats, parsePatch, type DiffLine } from '../../model/diff'
import { formatBytes } from '../../model/skills'
import { Badge, cn, type BadgeTone } from '../../ui'

const CHANGE_TONE: Record<FileChange, BadgeTone> = { added: 'accent', removed: 'bad', modified: 'neutral', mode: 'busy' }

export function FindingLine({ finding, compact = false }: { finding: Finding; compact?: boolean }) {
  const { t } = useText()
  const block = finding.severity === 'block'
  return (
    <div className={cn('flex items-start gap-2 text-[13px]', compact ? 'px-3 py-1.5' : '')}>
      <span className={cn('mt-0.5 shrink-0 [&_svg]:size-4', block ? 'text-bad' : 'text-busy-ink')} role="img" aria-label={t(`skill-hub.findings.severity.${finding.severity}`)}>
        {block ? <OctagonX aria-hidden /> : <TriangleAlert aria-hidden />}
      </span>
      <p className="min-w-0 text-stone-800">
        <span className="mr-1.5 font-mono text-[11px] text-stone-500">{finding.rule}</span>
        {finding.message}
      </p>
    </div>
  )
}

export function FileDiffBlock({ file, findings }: { file: FileDiff; findings: readonly Finding[] }) {
  const { t, locale } = useText()
  const hunks = file.patch ? parsePatch(file.patch) : []
  const { added, removed } = hunkStats(hunks)
  const lineCount = hunks.reduce((total, hunk) => total + hunk.lines.length, 0)
  const byLine = new Map<number, Finding[]>()
  for (const finding of findings) if (finding.line > 0) byLine.set(finding.line, [...(byLine.get(finding.line) ?? []), finding])
  const wholeFile = findings.filter((finding) => finding.line === 0)
  return (
    <details id={diffAnchor(file.path)} open={lineCount <= COLLAPSE_LINES} className="group scroll-mt-6 overflow-hidden rounded-lg border border-line bg-white">
      <summary className="flex min-h-11 cursor-pointer list-none flex-wrap items-center gap-x-2 gap-y-1 border-line bg-stone-50 px-3 py-2 group-open:border-b hover:bg-stone-100/70 [&::-webkit-details-marker]:hidden">
        <ChevronRight aria-hidden className="size-4 shrink-0 text-stone-400 transition-transform group-open:rotate-90" />
        <Badge tone={CHANGE_TONE[file.change]}>{t(`skill-hub.diff.change.${file.change}`)}</Badge>
        <span className="min-w-0 flex-1 font-mono text-[13px] font-medium break-all text-stone-900">{file.path}</span>
        {findings.length > 0 ? (
          <Badge tone={findings.some((finding) => finding.severity === 'block') ? 'bad' : 'busy'} icon={<TriangleAlert />}>
            {t('skill-hub.diff.findingCount', { count: findings.length })}
          </Badge>
        ) : null}
        {file.patch ? (
          <span className="font-mono text-xs tabular-nums">
            <span className="text-emerald-700">+{added}</span> <span className="text-bad-ink">−{removed}</span>
          </span>
        ) : null}
      </summary>
      {wholeFile.length > 0 ? (
        <div className="space-y-1 border-b border-amber-200 bg-busy-soft py-1">
          {wholeFile.map((finding, index) => (
            <FindingLine key={index} finding={finding} compact />
          ))}
        </div>
      ) : null}
      {file.binary ? (
        <p className="px-4 py-4 text-sm text-stone-600">{t('skill-hub.diff.binary', { from: formatBytes(file.oldSize, locale), to: formatBytes(file.newSize, locale) })}</p>
      ) : file.change === 'mode' ? (
        <p className="px-4 py-4 text-sm text-stone-600">{t('skill-hub.diff.mode')}</p>
      ) : !file.patch ? (
        <p className="px-4 py-4 text-sm text-stone-600">{t('skill-hub.diff.tooLarge', { size: formatBytes(file.newSize || file.oldSize, locale) })}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse font-mono text-[12.5px] leading-5">
            <caption className="sr-only">{t('skill-hub.diff.caption', { path: file.path })}</caption>
            <tbody>
              {hunks.map((hunk, hunkIndex) => (
                <Fragment key={hunkIndex}>
                  <tr className="bg-accent-soft/50 text-stone-500">
                    <td colSpan={3} className="px-3 py-1 text-xs whitespace-pre">
                      {hunk.header}
                    </td>
                  </tr>
                  {hunk.lines.map((line, lineIndex) => (
                    <Fragment key={lineIndex}>
                      <Row line={line} />
                      {line.kind !== 'del' && line.kind !== 'note' && byLine.has(line.newLine) ? (
                        <tr>
                          <td colSpan={3} className="border-y border-amber-200 bg-busy-soft py-1 font-sans">
                            {byLine.get(line.newLine)?.map((finding, index) => <FindingLine key={index} finding={finding} compact />)}
                          </td>
                        </tr>
                      ) : null}
                    </Fragment>
                  ))}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </details>
  )
}

const ROW: Record<DiffLine['kind'], { row: string; sign: string; label?: 'added' | 'removed' }> = {
  add: { row: 'bg-emerald-50 text-emerald-950', sign: '+', label: 'added' },
  del: { row: 'bg-red-50 text-red-950', sign: '−', label: 'removed' },
  context: { row: 'text-stone-700', sign: ' ' },
  note: { row: 'text-stone-400 italic', sign: ' ' },
}

function Row({ line }: { line: DiffLine }) {
  const { t } = useText()
  const style = ROW[line.kind]
  const oldNumber = line.kind === 'context' || line.kind === 'del' ? line.oldLine : ''
  const newNumber = line.kind === 'context' || line.kind === 'add' ? line.newLine : ''
  const gutter = cn('w-px px-2 text-right align-top tabular-nums select-none', line.kind === 'add' ? 'bg-emerald-100/60 text-emerald-800/70' : line.kind === 'del' ? 'bg-red-100/60 text-red-800/70' : 'text-stone-400')
  return (
    <tr className={style.row}>
      <td className={gutter}>{oldNumber}</td>
      <td className={gutter}>{newNumber}</td>
      <td className="pr-4 whitespace-pre">
        <span aria-hidden className="inline-block w-5 pl-1.5 select-none">
          {style.sign}
        </span>
        {style.label ? <span className="sr-only">{t(`skill-hub.diff.${style.label}`)} </span> : null}
        {line.text || ' '}
      </td>
    </tr>
  )
}
