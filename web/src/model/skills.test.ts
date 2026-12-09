import { describe, expect, test } from 'bun:test'
import type { FileEntry, Person, VersionRef } from '../api/skill-hub'
import {
  buildFileTree,
  channelOf,
  fetchSummary,
  formatBytes,
  hasFilters,
  initialFile,
  isImagePath,
  listParams,
  publisherOf,
  resolveSkillPath,
  shownRevision,
  splitFrontmatter,
  validateListSearch,
  withSearch,
} from './skills'

const agent: Person = { sub: 'agent:A1', name: 'Astra', kind: 'agent', agent: { id: 'A1', handle: 'astra', owner: { sub: 'dev-ken', name: '田中 健', kind: 'person' }, disabled: false } }
const person: Person = { sub: 'dev-alex', name: 'Alex Chen', kind: 'person' }
const ref = (revision: number, reviewState: VersionRef['reviewState'], publisher: Person = person): VersionRef => ({ revision, digest: `sha256:${revision}`, reviewState, publisher, publishedAt: '2026-12-01T00:00:00Z' })
const file = (path: string, size = 10): FileEntry => ({ path, executable: false, size, sha256: 'x' })

describe('skill list state', () => {
  test('a URL keeps only valid, non-default values', () => {
    expect(validateListSearch({ q: 'k8s', tag: 'debug', publisher: 'agent', review: 'pending', status: 'deprecated', sort: 'fetches' })).toEqual({
      q: 'k8s',
      tag: 'debug',
      publisher: 'agent',
      review: 'pending',
      status: 'deprecated',
      sort: 'fetches',
    })
    expect(validateListSearch({ q: '  ', publisher: 'robot', review: 'yes', status: 'all', sort: 'updated' })).toEqual({})
  })

  test('the list state maps to GET /skills parameters; "all" statuses use the server default', () => {
    expect(listParams({ q: ' k8s ', status: 'archived', publisher: 'person' })).toEqual({ q: 'k8s', tag: undefined, publisher: 'person', review: undefined, status: 'archived', sort: undefined })
    expect(listParams({ status: 'all' }).status).toBeUndefined()
  })

  test('changing one filter keeps the others; clearing removes the key; sorting alone is not a filter', () => {
    const search = { tag: 'docs', sort: 'name' as const }
    expect(withSearch(search, 'publisher', 'agent')).toEqual({ tag: 'docs', sort: 'name', publisher: 'agent' })
    expect(withSearch(search, 'tag', undefined)).toEqual({ sort: 'name' })
    expect(withSearch(search, 'q', '')).toEqual(search)
    expect(hasFilters({ sort: 'name' })).toBe(false)
    expect(hasFilters({ review: 'pending' })).toBe(true)
  })
})

describe('what agents receive', () => {
  test('channels: nothing, pending only, a pending update on top of stable, or stable', () => {
    expect(channelOf({ stable: null, latest: null })).toBe('none')
    expect(channelOf({ stable: null, latest: ref(1, 'pending', agent) })).toBe('pendingOnly')
    expect(channelOf({ stable: ref(2, 'approved'), latest: ref(3, 'pending', agent) })).toBe('pendingUpdate')
    expect(channelOf({ stable: ref(2, 'approved'), latest: ref(2, 'approved') })).toBe('stable')
  })

  test('the page shows the asked-for revision, else stable, else the newest pending one', () => {
    expect(shownRevision({ stable: ref(2, 'approved'), latest: ref(3, 'pending') })).toBe(2)
    expect(shownRevision({ stable: ref(2, 'approved'), latest: ref(3, 'pending') }, 1)).toBe(1)
    expect(shownRevision({ stable: null, latest: ref(1, 'pending') })).toBe(1)
    expect(shownRevision({ stable: null, latest: null })).toBeNull()
  })

  test('the publisher shown for a skill is the stable version’s, so a pending agent version does not take it over', () => {
    expect(publisherOf({ stable: ref(2, 'approved', person), latest: ref(3, 'pending', agent) })).toBe(person)
    expect(publisherOf({ stable: null, latest: ref(1, 'pending', agent) })).toBe(agent)
  })

  test('who runs it: current vs behind', () => {
    const row = (current: boolean) => ({ actor: agent, revision: 1, digest: 'd', at: '2026-12-01T00:00:00Z', current })
    expect(fetchSummary([row(true), row(false), row(false)])).toEqual({ current: 1, behind: 2 })
    expect(fetchSummary([])).toEqual({ current: 0, behind: 0 })
  })
})

describe('skill files', () => {
  test('frontmatter is split from the rendered body; a document without one is all body', () => {
    expect(splitFrontmatter('---\nname: x\ndescription: y\n---\n\n# Title\n')).toEqual({ frontmatter: 'name: x\ndescription: y', body: '\n# Title\n' })
    expect(splitFrontmatter('# Title\n---\n')).toEqual({ frontmatter: null, body: '# Title\n---\n' })
    expect(splitFrontmatter('---\r\nname: x\r\n---\r\nbody')).toEqual({ frontmatter: 'name: x', body: 'body' })
  })

  test('the tree lists directories first, then files, by name at every level', () => {
    const tree = buildFileTree([file('scripts/run.sh'), file('SKILL.md'), file('assets/b.png'), file('assets/a/deep.md'), file('README.md')])
    const names = (nodes: ReturnType<typeof buildFileTree>): unknown[] => nodes.map((node) => (node.kind === 'dir' ? { [node.name]: names(node.children) } : node.name))
    expect(names(tree)).toEqual([{ assets: [{ a: ['deep.md'] }, 'b.png'] }, { scripts: ['run.sh'] }, 'README.md', 'SKILL.md'])
  })

  test('the viewer opens the asked-for file, else the first file other than SKILL.md, else SKILL.md', () => {
    const files = [file('SKILL.md'), file('scripts/run.sh'), file('references/a.md')]
    expect(initialFile(files, 'scripts/run.sh')).toBe('scripts/run.sh')
    expect(initialFile(files, 'missing.md')).toBe('references/a.md')
    expect(initialFile([file('SKILL.md')])).toBe('SKILL.md')
    expect(initialFile([])).toBeUndefined()
  })

  test('only png, jpeg and webp are shown as images', () => {
    expect(['a.png', 'b.JPG', 'c.jpeg', 'd.webp'].every(isImagePath)).toBe(true)
    expect(['a.svg', 'b.gif', 'png', 'notes.png.md'].some(isImagePath)).toBe(false)
  })

  test('relative links resolve inside the skill; absolute URLs, anchors and climbing out do not', () => {
    expect(resolveSkillPath('SKILL.md', 'references/triage.md')).toBe('references/triage.md')
    expect(resolveSkillPath('SKILL.md', './assets/flow%20chart.png#x')).toBe('assets/flow chart.png')
    expect(resolveSkillPath('references/a.md', '../scripts/run.sh')).toBe('scripts/run.sh')
    expect(resolveSkillPath('SKILL.md', '../outside.md')).toBeNull()
    expect(resolveSkillPath('SKILL.md', 'https://example.com/x.png')).toBeNull()
    expect(resolveSkillPath('SKILL.md', 'mailto:a@example.com')).toBeNull()
    expect(resolveSkillPath('SKILL.md', '#section')).toBeNull()
    expect(resolveSkillPath('SKILL.md', '/etc/passwd')).toBeNull()
  })

  test('sizes read in KB and MB', () => {
    expect(formatBytes(512, 'en-US')).toBe('512B')
    expect(formatBytes(1536, 'en-US')).toBe('1.5 kB')
    expect(formatBytes(5 * 1024 * 1024, 'en-US')).toBe('5 MB')
  })
})
