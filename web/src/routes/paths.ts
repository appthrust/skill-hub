// Every SPA URL, built as a string (`HrefLink href`). List state lives in the query.
import type { ListSearch } from '../model/skills'

export const SETUP_TABS = ['skillhub', 'skills-cli', 'claude-code', 'mcp'] as const
export type SetupTab = (typeof SETUP_TABS)[number]

function withQuery(path: string, query: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(query)) if (value !== undefined && value !== '') search.set(key, String(value))
  const text = search.toString()
  return text ? `${path}?${text}` : path
}

export const paths = {
  home: '/',
  skills: (search: ListSearch = {}) => withQuery('/', search),
  skill: (name: string, query: { rev?: number; file?: string } = {}) => withQuery(`/skills/${encodeURIComponent(name)}`, query),
  version: (name: string, revision: number, query: { from?: number } = {}) => withQuery(`/skills/${encodeURIComponent(name)}/versions/${revision}`, query),
  review: '/review',
  agents: '/agents',
  activity: (skill?: string) => withQuery('/activity', { skill }),
  setup: (tab?: SetupTab) => withQuery('/setup', { tab: tab === 'skillhub' ? undefined : tab }),
  feeds: (query: { create?: boolean } = {}) => withQuery('/feeds', { create: query.create ? '1' : undefined }),
  settings: '/settings',
}
