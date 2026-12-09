// Read-model loading and writes (React Query). Every query is a
// `queryOptions()` / `infiniteQueryOptions()` factory so route loaders
// (`ensureQueryData`) and components share one key and fetcher. Freshness:
// lists refetch on window focus and every 30 s while visible (no push in
// v0.1); a write refreshes every query of the skill it touched plus the
// review queue, which drives the navigation badge.
import { infiniteQueryOptions, QueryClient, queryOptions, useMutation, useQueryClient } from '@tanstack/react-query'
import {
  skillHubApi,
  SkillHubApiError,
  type ActivityParams,
  type CreateAgentInput,
  type CreateFeedInput,
  type FeedbackInput,
  type Me,
  type Permission,
  type ReviewInput,
  type SkillListParams,
  type UpdateAgentInput,
  type UpdateSkillInput,
  type UpdateWorkspaceInput,
} from './skill-hub'

/** Retries for a call nothing answered (rollout gap, network blip). */
const TRANSIENT_RETRIES = 3
export const REFETCH_INTERVAL_MS = 30_000
/** The navigation badge counts at most this many pending versions ("99+"). */
export const QUEUE_BADGE_LIMIT = 99

/** Any answer with a status (4xx, coded 5xx) is final; unanswered calls are retried with backoff. */
export const retryQuery = (failureCount: number, error: unknown) => (error instanceof SkillHubApiError && !error.transient ? false : failureCount < TRANSIENT_RETRIES)

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: retryQuery,
      retryDelay: (attempt) => Math.min(1000 * 2 ** attempt, 8000),
      staleTime: 5_000,
      refetchInterval: REFETCH_INTERVAL_MS,
      refetchOnWindowFocus: true,
    },
  },
})

/** Every Skill Hub key starts with this. */
const KEY = ['skill-hub'] as const
const SKILLS_KEY = [...KEY, 'skills'] as const
const SKILL_KEY = [...KEY, 'skill'] as const
const QUEUE_KEY = [...KEY, 'review-queue'] as const
const ACTIVITY_KEY = [...KEY, 'activity'] as const
const AGENTS_KEY = [...KEY, 'agents'] as const
const FEEDS_KEY = [...KEY, 'feeds'] as const

/** True when the signed-in caller holds `permission` (`GET /me`). */
export function can(me: Pick<Me, 'permissions'>, permission: Permission): boolean {
  return me.permissions.includes(permission)
}

export const meQuery = queryOptions({ queryKey: [...KEY, 'me'], queryFn: () => skillHubApi.me(), staleTime: 60_000, refetchInterval: false })
export const workspaceQuery = queryOptions({ queryKey: [...KEY, 'workspace'], queryFn: () => skillHubApi.workspace.get(), staleTime: 60_000 })
export const setupQuery = queryOptions({ queryKey: [...KEY, 'setup'], queryFn: () => skillHubApi.setup(), staleTime: 5 * 60_000, refetchInterval: false })
export const tagsQuery = queryOptions({ queryKey: [...KEY, 'tags'], queryFn: () => skillHubApi.tags(), staleTime: 60_000 })

export const skillsQuery = (params: SkillListParams) =>
  infiniteQueryOptions({
    queryKey: [...SKILLS_KEY, params],
    queryFn: ({ pageParam }) => skillHubApi.skills.list({ ...params, cursor: pageParam }),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  })

export const skillQuery = (name: string) => queryOptions({ queryKey: [...SKILL_KEY, name], queryFn: () => skillHubApi.skills.get(name) })

export const versionsQuery = (name: string) =>
  infiniteQueryOptions({
    queryKey: [...SKILL_KEY, name, 'versions'],
    queryFn: ({ pageParam }) => skillHubApi.versions.list(name, pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  })

export const versionQuery = (name: string, revision: number) => queryOptions({ queryKey: [...SKILL_KEY, name, 'version', revision], queryFn: () => skillHubApi.versions.get(name, revision) })

/** A version's content never changes, so its diff and files are cached for the session. */
export const diffQuery = (name: string, revision: number, from?: number) =>
  queryOptions({ queryKey: [...SKILL_KEY, name, 'diff', revision, from ?? null], queryFn: () => skillHubApi.versions.diff(name, revision, from), staleTime: Infinity, refetchInterval: false })

export const fileQuery = (name: string, revision: number, path: string) =>
  queryOptions({ queryKey: [...KEY, 'file', name, revision, path], queryFn: () => skillHubApi.versions.file(name, revision, path), staleTime: Infinity, refetchInterval: false })

export const feedbackQuery = (name: string) => queryOptions({ queryKey: [...SKILL_KEY, name, 'feedback'], queryFn: () => skillHubApi.feedback.list(name) })
export const fetchesQuery = (name: string) => queryOptions({ queryKey: [...SKILL_KEY, name, 'fetches'], queryFn: () => skillHubApi.fetches(name) })

export const reviewQueueQuery = infiniteQueryOptions({
  queryKey: [...QUEUE_KEY, 'list'],
  queryFn: ({ pageParam }) => skillHubApi.reviewQueue({ cursor: pageParam }),
  initialPageParam: null as string | null,
  getNextPageParam: (last) => last.nextCursor,
})

/** The navigation badge: one small page is enough to say "3" or "99+". */
export const reviewCountQuery = queryOptions({
  queryKey: [...QUEUE_KEY, 'count'],
  queryFn: () => skillHubApi.reviewQueue({ limit: QUEUE_BADGE_LIMIT }),
  select: (page) => (page.nextCursor ? `${QUEUE_BADGE_LIMIT}+` : page.items.length > 0 ? String(page.items.length) : null),
})

export const agentsQuery = queryOptions({ queryKey: [...AGENTS_KEY], queryFn: () => skillHubApi.agents.list({ includeDisabled: true }) })
export const peopleQuery = (q: string) => queryOptions({ queryKey: [...KEY, 'people', q], queryFn: () => skillHubApi.people(q), staleTime: 60_000, refetchInterval: false })
export const feedsQuery = queryOptions({ queryKey: [...FEEDS_KEY], queryFn: () => skillHubApi.feeds.list() })

export const activityQuery = (params: Omit<ActivityParams, 'cursor'>) =>
  infiniteQueryOptions({
    queryKey: [...ACTIVITY_KEY, params],
    queryFn: ({ pageParam }) => skillHubApi.activity({ ...params, cursor: pageParam }),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.nextCursor,
  })

/** A fresh `Idempotency-Key` per attempt of a form (the form keeps it across retries of the same submission). */
export function newIdempotencyKey(): string {
  return crypto.randomUUID()
}

/** After a review decision, a yank or a status change: the skill, its lists, the queue, the activity. */
function useSkillRefresh() {
  const client = useQueryClient()
  return (name: string) =>
    Promise.all([
      client.invalidateQueries({ queryKey: [...SKILL_KEY, name] }),
      client.invalidateQueries({ queryKey: SKILLS_KEY }),
      client.invalidateQueries({ queryKey: QUEUE_KEY }),
      client.invalidateQueries({ queryKey: ACTIVITY_KEY }),
      client.invalidateQueries({ queryKey: [...KEY, 'tags'] }),
    ])
}

export function useReview(name: string, revision: number) {
  const refresh = useSkillRefresh()
  return useMutation({
    mutationFn: ({ input, idempotencyKey }: { input: ReviewInput; idempotencyKey: string }) => skillHubApi.versions.review(name, revision, input, idempotencyKey),
    onSettled: () => refresh(name),
  })
}

export function useYank(name: string, revision: number) {
  const refresh = useSkillRefresh()
  return useMutation({
    mutationFn: ({ reason, idempotencyKey }: { reason: string; idempotencyKey: string }) => skillHubApi.versions.yank(name, revision, { reason }, idempotencyKey),
    onSettled: () => refresh(name),
  })
}

export function useUpdateSkill(name: string) {
  const refresh = useSkillRefresh()
  return useMutation({ mutationFn: (input: UpdateSkillInput) => skillHubApi.skills.update(name, input), onSettled: () => refresh(name) })
}

export function useFeedback(name: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: ({ input, idempotencyKey }: { input: FeedbackInput; idempotencyKey: string }) => skillHubApi.feedback.put(name, input, idempotencyKey),
    onSettled: () => Promise.all([client.invalidateQueries({ queryKey: [...SKILL_KEY, name] }), client.invalidateQueries({ queryKey: SKILLS_KEY })]),
  })
}

export function useAgentMutations() {
  const client = useQueryClient()
  const refresh = () => Promise.all([client.invalidateQueries({ queryKey: AGENTS_KEY }), client.invalidateQueries({ queryKey: ACTIVITY_KEY })])
  return {
    create: useMutation({ mutationFn: ({ input, idempotencyKey }: { input: CreateAgentInput; idempotencyKey: string }) => skillHubApi.agents.create(input, idempotencyKey), onSettled: refresh }),
    update: useMutation({ mutationFn: ({ id, input }: { id: string; input: UpdateAgentInput }) => skillHubApi.agents.update(id, input), onSettled: refresh }),
  }
}

export function useFeedMutations() {
  const client = useQueryClient()
  const refresh = () => Promise.all([client.invalidateQueries({ queryKey: FEEDS_KEY }), client.invalidateQueries({ queryKey: ACTIVITY_KEY })])
  return {
    create: useMutation({ mutationFn: ({ input, idempotencyKey }: { input: CreateFeedInput; idempotencyKey: string }) => skillHubApi.feeds.create(input, idempotencyKey), onSettled: refresh }),
    revoke: useMutation({ mutationFn: (id: string) => skillHubApi.feeds.revoke(id), onSettled: refresh }),
  }
}

export function useUpdateWorkspace() {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (input: UpdateWorkspaceInput) => skillHubApi.workspace.update(input),
    onSuccess: (workspace) => client.setQueryData(workspaceQuery.queryKey, workspace),
    onSettled: () => Promise.all([client.invalidateQueries({ queryKey: [...KEY, 'workspace'] }), client.invalidateQueries({ queryKey: ACTIVITY_KEY })]),
  })
}
