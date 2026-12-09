// A version's files: a tree on the left (a list on a phone) and a viewer for
// the selected file. Text is shown as text with line numbers (never as HTML),
// png/jpeg/webp inline, anything else by size only with a download link.
// The selected file is in the URL (`?file=`), so a link can open it.
import { useQuery } from '@tanstack/react-query'
import { Download, File, FileCode2, FileImage, FileText, Folder } from 'lucide-react'
import type { ReactNode } from 'react'
import { fileQuery } from '../../api/queries'
import { fileUrl, type FileEntry, type Finding } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { buildFileTree, formatBytes, isImagePath, type TreeNode } from '../../model/skills'
import { Badge, buttonClasses, cn, LoadFailed, Loading } from '../../ui'

/** Beyond this many lines the viewer stops and offers the download (a skill file is at most 1 MiB). */
const MAX_LINES = 4000

function fileIcon(path: string): ReactNode {
  if (isImagePath(path)) return <FileImage />
  if (/\.(md|txt)$/i.test(path)) return <FileText />
  if (/\.(sh|py|js|ts|rb|go|bash|zsh)$/i.test(path) || path.startsWith('scripts/')) return <FileCode2 />
  return <File />
}

export function FileBrowser({
  name,
  revision,
  files,
  selected,
  onSelect,
  findings = [],
}: {
  name: string
  revision: number
  files: readonly FileEntry[]
  selected: string | undefined
  onSelect: (path: string) => void
  findings?: readonly Finding[]
}) {
  const { t } = useText()
  const tree = buildFileTree(files)
  const flagged = new Set(findings.map((finding) => finding.path))
  const file = files.find((entry) => entry.path === selected)
  const renderNodes = (nodes: TreeNode[], depth: number): ReactNode =>
    nodes.map((node) =>
      node.kind === 'dir' ? (
        <li key={node.path}>
          <p className="flex h-8 items-center gap-1.5 text-xs text-stone-500 [&_svg]:size-3.5" style={{ paddingLeft: `${depth * 14 + 8}px` }}>
            <Folder aria-hidden className="text-stone-400" />
            {node.name}/
          </p>
          <ul>{renderNodes(node.children, depth + 1)}</ul>
        </li>
      ) : (
        <li key={node.path}>
          <button
            type="button"
            onClick={() => onSelect(node.path)}
            aria-current={node.path === selected ? 'true' : undefined}
            className={cn(
              'flex h-10 w-full items-center gap-1.5 rounded-md pr-2 text-left text-[13px] md:h-8 [&_svg]:size-3.5 [&_svg]:shrink-0',
              node.path === selected ? 'bg-accent-soft font-medium text-accent-strong [&_svg]:text-accent' : 'text-stone-700 hover:bg-stone-100 [&_svg]:text-stone-400'
            )}
            style={{ paddingLeft: `${depth * 14 + 8}px` }}
          >
            <span aria-hidden className="contents">
              {fileIcon(node.path)}
            </span>
            <span className="min-w-0 flex-1 truncate font-mono text-[12.5px]">{node.name}</span>
            {flagged.has(node.path) ? <span aria-label={t('skill-hub.files.hasFindings')} title={t('skill-hub.files.hasFindings')} className="size-2 shrink-0 rounded-full bg-busy" /> : null}
          </button>
        </li>
      )
    )
  return (
    <div className="overflow-hidden rounded-lg border border-line bg-white md:grid md:grid-cols-[14rem_minmax(0,1fr)]">
      <nav aria-label={t('skill-hub.files.tree')} className="max-h-72 overflow-y-auto border-b border-line bg-stone-50/60 p-1.5 md:max-h-[32rem] md:border-r md:border-b-0">
        <ul>{renderNodes(tree, 0)}</ul>
      </nav>
      <div className="min-w-0">{file ? <FileViewer key={`${revision}:${file.path}`} name={name} revision={revision} file={file} /> : <p className="px-4 py-10 text-center text-sm text-stone-500">{t('skill-hub.files.pick')}</p>}</div>
    </div>
  )
}

export function FileViewer({ name, revision, file }: { name: string; revision: number; file: FileEntry }) {
  const { t, locale } = useText()
  const url = fileUrl(name, revision, file.path)
  const image = isImagePath(file.path)
  return (
    <section aria-label={file.path}>
      <header className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-line px-3 py-2">
        <h3 className="min-w-0 flex-1 truncate font-mono text-[13px] font-medium text-stone-900" title={file.path}>
          {file.path}
        </h3>
        {file.executable ? <Badge tone="busy">{t('skill-hub.files.executable')}</Badge> : null}
        <span className="text-xs text-stone-500 tabular-nums">{formatBytes(file.size, locale)}</span>
        <a href={url} download={file.path.split('/').at(-1)} className={buttonClasses('ghost', 'sm')}>
          <Download aria-hidden />
          {t('skill-hub.files.download')}
        </a>
      </header>
      {image ? (
        <div className="flex justify-center bg-[repeating-conic-gradient(var(--color-stone-100)_0%_25%,white_0%_50%)] bg-[length:16px_16px] p-4">
          <img src={url} alt={file.path} loading="lazy" className="max-h-[28rem] max-w-full rounded border border-line bg-white object-contain" />
        </div>
      ) : (
        <TextOrBinary name={name} revision={revision} file={file} />
      )}
    </section>
  )
}

function TextOrBinary({ name, revision, file }: { name: string; revision: number; file: FileEntry }) {
  const { t, locale } = useText()
  const query = useQuery(fileQuery(name, revision, file.path))
  if (query.isPending) return <Loading className="px-4" />
  if (query.isError) return <div className="p-4"><LoadFailed error={query.error} onRetry={() => void query.refetch()} /></div>
  if (query.data.text === null) return <p className="px-4 py-10 text-center text-sm text-stone-500">{t('skill-hub.files.binary', { size: formatBytes(file.size, locale) })}</p>
  return <NumberedText text={query.data.text} />
}

/** Text with line numbers; each line is a text node, so nothing in the file is interpreted. */
function NumberedText({ text }: { text: string }) {
  const { t } = useText()
  const lines = text.split('\n')
  if (lines.at(-1) === '') lines.pop()
  const shown = lines.slice(0, MAX_LINES)
  if (lines.length === 0) return <p className="px-4 py-10 text-center text-sm text-stone-500">{t('skill-hub.files.empty')}</p>
  return (
    <div className="max-h-[32rem] overflow-auto">
      <table className="w-full border-collapse font-mono text-[12.5px] leading-5">
        <tbody>
          {shown.map((line, index) => (
            <tr key={index}>
              <td className="w-px border-r border-stone-100 px-3 text-right align-top text-stone-400 tabular-nums select-none">{index + 1}</td>
              <td className="px-3 whitespace-pre text-stone-800">{line || ' '}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {lines.length > shown.length ? <p className="border-t border-line px-4 py-2 text-xs text-stone-500">{t('skill-hub.files.truncated', { count: lines.length - shown.length })}</p> : null}
    </div>
  )
}
