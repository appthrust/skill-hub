// Pure helpers behind the skill list and the skill page: the list's URL state
// and its API query, who published what, which revision a page shows, the
// file tree, file kinds, and paths inside a skill.
import type { FetchRow, FileEntry, Person, Skill, SkillListParams, SkillSort } from '../api/skill-hub'

export const SKILL_SORTS: readonly SkillSort[] = ['updated', 'fetches', 'name']
export const PUBLISHER_KINDS = ['person', 'agent'] as const
export type PublisherKind = (typeof PUBLISHER_KINDS)[number]
/** `all` = the server default (active and deprecated); `archived` is Admin only. */
export const STATUS_FILTERS = ['all', 'active', 'deprecated', 'archived'] as const
export type StatusFilter = (typeof STATUS_FILTERS)[number]

/** The skill list's state, kept in the URL (`/?q=&tag=&publisher=&review=pending&status=&sort=`). */
export type ListSearch = { q?: string; tag?: string; publisher?: PublisherKind; review?: 'pending'; status?: StatusFilter; sort?: SkillSort }

const isOneOf = <T extends string>(values: readonly T[], value: unknown): value is T => typeof value === 'string' && (values as readonly string[]).includes(value)

/** Keeps only valid, non-default values so the URL stays short and a bad link falls back to defaults. */
export function validateListSearch(raw: Record<string, unknown>): ListSearch {
  const search: ListSearch = {}
  if (typeof raw.q === 'string' && raw.q.trim()) search.q = raw.q
  if (typeof raw.tag === 'string' && raw.tag) search.tag = raw.tag
  if (isOneOf(PUBLISHER_KINDS, raw.publisher)) search.publisher = raw.publisher
  if (raw.review === 'pending') search.review = 'pending'
  if (isOneOf(STATUS_FILTERS, raw.status) && raw.status !== 'all') search.status = raw.status
  if (isOneOf(SKILL_SORTS, raw.sort) && raw.sort !== 'updated') search.sort = raw.sort
  return search
}

/** The `GET /skills` parameters for the list's state. */
export function listParams(search: ListSearch): SkillListParams {
  return {
    q: search.q?.trim() || undefined,
    tag: search.tag,
    publisher: search.publisher,
    review: search.review,
    status: search.status && search.status !== 'all' ? search.status : undefined,
    sort: search.sort,
  }
}

/** True when anything narrows the list (the sort does not). */
export function hasFilters(search: ListSearch): boolean {
  return Boolean(search.q?.trim() || search.tag || search.publisher || search.review || (search.status && search.status !== 'all'))
}

/** The list's state with one key changed; `undefined` removes it. */
export function withSearch<K extends keyof ListSearch>(search: ListSearch, key: K, value: ListSearch[K] | undefined): ListSearch {
  const next = { ...search }
  if (value === undefined || value === '') delete next[key]
  else next[key] = value
  return validateListSearch(next)
}

/** Who stands behind what agents get: the stable version's publisher, else the newest version's. */
export function publisherOf(skill: Pick<Skill, 'stable' | 'latest'>): Person | null {
  return skill.stable?.publisher ?? skill.latest?.publisher ?? null
}

/** The revision a skill page shows: the one asked for, else stable, else the newest pending one. */
export function shownRevision(skill: Pick<Skill, 'stable' | 'latest'>, requested?: number): number | null {
  return requested ?? skill.stable?.revision ?? skill.latest?.revision ?? null
}

/**
 * What agents receive right now. `none`: nothing approved and nothing pending;
 * `pendingOnly`: no approved version yet, one waits; `pendingUpdate`: a newer
 * version waits on top of stable; `stable`: stable is the newest.
 */
export type Channel = 'none' | 'pendingOnly' | 'pendingUpdate' | 'stable'

export function channelOf(skill: Pick<Skill, 'stable' | 'latest'>): Channel {
  const { stable, latest } = skill
  if (!stable) return latest?.reviewState === 'pending' ? 'pendingOnly' : 'none'
  if (latest && latest.reviewState === 'pending' && latest.revision > stable.revision) return 'pendingUpdate'
  return 'stable'
}

/** "Who runs it": how many actors fetched the stable revision last, and how many are on an older one. */
export function fetchSummary(rows: readonly FetchRow[]): { current: number; behind: number } {
  let current = 0
  for (const row of rows) if (row.current) current++
  return { current, behind: rows.length - current }
}

/** `---`-fenced YAML at the very start of a SKILL.md, split from the body that is rendered. */
export function splitFrontmatter(markdown: string): { frontmatter: string | null; body: string } {
  const match = /^---\r?\n([\s\S]*?)\r?\n---[ \t]*(?:\r?\n|$)/.exec(markdown)
  if (!match) return { frontmatter: null, body: markdown }
  return { frontmatter: match[1] ?? '', body: markdown.slice(match[0].length) }
}

export type TreeNode = { kind: 'dir'; name: string; path: string; children: TreeNode[] } | { kind: 'file'; name: string; path: string; file: FileEntry }

/** Files as a tree: directories first, then files, each by name (byte order, like the manifest). */
export function buildFileTree(files: readonly FileEntry[]): TreeNode[] {
  const root: TreeNode[] = []
  const dirs = new Map<string, TreeNode[]>([['', root]])
  for (const file of files) {
    const parts = file.path.split('/')
    let parent = root
    for (let index = 0; index < parts.length - 1; index++) {
      const path = parts.slice(0, index + 1).join('/')
      let children = dirs.get(path)
      if (!children) {
        children = []
        dirs.set(path, children)
        parent.push({ kind: 'dir', name: parts[index] ?? '', path, children })
      }
      parent = children
    }
    parent.push({ kind: 'file', name: parts.at(-1) ?? file.path, path: file.path, file })
  }
  const order = (nodes: TreeNode[]) => {
    nodes.sort((a, b) => (a.kind !== b.kind ? (a.kind === 'dir' ? -1 : 1) : a.name < b.name ? -1 : a.name > b.name ? 1 : 0))
    for (const node of nodes) if (node.kind === 'dir') order(node.children)
  }
  order(root)
  return root
}

/** The file a skill page opens first: the asked-for one if it exists, else the first file that is not SKILL.md (already rendered above), else SKILL.md. */
export function initialFile(files: readonly FileEntry[], requested?: string): string | undefined {
  if (requested && files.some((file) => file.path === requested)) return requested
  const others = files.map((file) => file.path).filter((path) => path !== 'SKILL.md')
  others.sort()
  return others[0] ?? files.find((file) => file.path === 'SKILL.md')?.path
}

const IMAGE_EXTENSIONS: Record<string, true> = { png: true, jpg: true, jpeg: true, webp: true }

/** Images are shown with `<img>` straight from the file route; everything else is fetched and shown as text or as size only. */
export function isImagePath(path: string): boolean {
  const extension = path.slice(path.lastIndexOf('.') + 1).toLowerCase()
  return path.includes('.') && IMAGE_EXTENSIONS[extension] === true
}

/**
 * A link or image inside a skill's Markdown, resolved against `fromPath`
 * (the Markdown file's own path) to a path inside the skill. Absolute URLs,
 * `mailto:`, fragments and paths that climb out of the skill are `null`.
 */
export function resolveSkillPath(fromPath: string, href: string): string | null {
  if (!href || href.startsWith('#') || href.startsWith('/') || /^[a-z][a-z0-9+.-]*:/i.test(href)) return null
  const clean = href.split(/[?#]/)[0] ?? ''
  if (!clean) return null
  let decoded: string
  try {
    decoded = decodeURIComponent(clean)
  } catch {
    return null
  }
  const parts = fromPath.split('/').slice(0, -1)
  for (const segment of decoded.split('/')) {
    if (segment === '' || segment === '.') continue
    if (segment === '..') {
      if (parts.length === 0) return null
      parts.pop()
    } else parts.push(segment)
  }
  return parts.length > 0 ? parts.join('/') : null
}

/** "12 KB", "1.2 MB" in the reader's locale (1024-based, like the limits in the design). */
export function formatBytes(size: number, locale: string): string {
  const [value, unit] = size >= 1024 * 1024 ? [size / (1024 * 1024), 'megabyte'] : size >= 1024 ? [size / 1024, 'kilobyte'] : [size, 'byte']
  return new Intl.NumberFormat(locale, { style: 'unit', unit, unitDisplay: unit === 'byte' ? 'narrow' : 'short', maximumFractionDigits: unit === 'byte' ? 0 : 1 }).format(value)
}

/** The first line of a note (review queue rows, version lists). */
export function firstLine(text: string): string {
  return text.trim().split(/\r?\n/, 1)[0] ?? ''
}
