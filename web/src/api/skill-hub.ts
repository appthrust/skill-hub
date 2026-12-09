// The one typed client of the Skill Hub API (`/api/skill-hub/v1`, design/API.md).
// The types below mirror API.md "Types" exactly; inputs mirror the route table.
// The browser never handles a token: calls are same-origin and the OIDC edge in
// front of cmd/server attaches the bearer.

// --- API.md "Types" -----------------------------------------------------------

export type ActorKind = 'person' | 'agent' | 'feed'
/** person: sub = OIDC subject. agent: sub = 'agent:<id>'. feed: sub = 'feed:<id>', name = label. */
export type Person = { sub: string; name: string; kind: ActorKind; agent?: AgentIdentity }
export type AgentIdentity = { id: string; handle: string; owner: Person; disabled: boolean }
export type Agent = {
  id: string
  handle: string
  name: string
  description: string
  owner: Person
  disabled: boolean
  registeredByKey: string | null
  publishedSkills: number
  lastSeenAt: string | null
  createdAt: string
  updatedAt: string
}

export type Permission = 'skills:read' | 'skills:publish' | 'skills:review' | 'skills:admin'
export type Me = { kind: 'person' | 'agent'; sub: string; name: string; permissions: Permission[]; agent?: AgentIdentity }

export type ReviewState = 'pending' | 'approved' | 'rejected' | 'yanked'
export type Review = { state: ReviewState; by: Person | null; at: string | null; comment: string }
export type FileEntry = { path: string; executable: boolean; size: number; sha256: string }
export type Finding = { rule: string; severity: 'block' | 'warn'; path: string; line: number /* 0 = whole file */; message: string }
export type ArtifactFormat = 'agentskills-tar' | 'claude-plugin-zip'
export type ArtifactRef = { format: ArtifactFormat; sha256: string; size: number }
export type VersionRef = { revision: number; digest: string; reviewState: ReviewState; publisher: Person; publishedAt: string }
export type Version = {
  id: string
  skill: string
  revision: number
  /** 'sha256:<hex>' tree digest */
  digest: string
  parent: number | null
  note: string
  description: string
  tags: string[]
  publisher: Person
  publishedAt: string
  review: Review
  size: number
  fileCount: number
  artifacts: ArtifactRef[]
  /** Present on single-version reads only. */
  files?: FileEntry[]
  /** Present on single-version reads only. */
  findings?: Finding[]
}

export type SkillStatus = 'active' | 'deprecated' | 'archived'
export type SkillStats = { fetches30d: number; actors30d: number; worked: number; failed: number }
export type Skill = {
  name: string
  description: string
  tags: string[]
  status: SkillStatus
  deprecationNote: string
  maintainers: Person[]
  stable: VersionRef | null
  latest: VersionRef | null
  pendingCount: number
  stats: SkillStats
  createdAt: string
  updatedAt: string
}

export type Feedback = { actor: Person; revision: number; outcome: 'worked' | 'failed'; note: string; updatedAt: string }
export type FetchRow = { actor: Person; revision: number; digest: string; at: string; current: boolean }

/** Exactly one of `all`, `tags`, `skills` is used. */
export type FeedSelector = { all: boolean; tags: string[]; skills: string[] }
export type FeedState = 'active' | 'revoked' | 'expired'
export type Feed = {
  id: string
  label: string
  selector: FeedSelector
  createdBy: Person
  createdAt: string
  expiresAt: string
  revokedAt: string | null
  lastUsedAt: string | null
  requests: number
  state: FeedState
}

export type AgentPublish = 'review' | 'direct'
export type FeedsSetting = 'enabled' | 'disabled'
export type Workspace = { id: string; name: string; agentPublish: AgentPublish; feeds: FeedsSetting; relayUrl: string | null }
export type ActivityKind =
  | 'published'
  | 'approved'
  | 'rejected'
  | 'yanked'
  | 'deprecated'
  | 'reactivated'
  | 'archived'
  | 'maintainers_changed'
  | 'agent_registered'
  | 'agent_disabled'
  | 'agent_enabled'
  | 'feed_created'
  | 'feed_revoked'
  | 'workspace_settings'
export type Activity = { id: string; kind: ActivityKind; skill: string | null; revision: number | null; actor: Person; at: string; detail: string }

export type FileChange = 'added' | 'removed' | 'modified' | 'mode'
export type FileDiff = {
  path: string
  change: FileChange
  binary: boolean
  oldSize: number
  newSize: number
  /** Unified diff; null for binary, mode-only, or > 256 KiB. */
  patch: string | null
}
export type Diff = { skill: string; from: number | null; to: number; files: FileDiff[] }

// --- Route shapes ---------------------------------------------------------------

export type Page<T> = { items: T[]; nextCursor: string | null }
export type Tag = { tag: string; skills: number }
export type Setup = {
  projectId: string
  publicUrl: string
  accessUrl: string
  relayUrl: string | null
  accessKeySpace: 'skill-hub'
  scopes: ['skills:read', 'skills:publish']
  bootstrapUrl: string
}

export type SkillSort = 'updated' | 'fetches' | 'name'
export type SkillListParams = {
  q?: string
  tag?: string
  /** Comma-separated `SkillStatus` values; the server default is `active,deprecated`. */
  status?: string
  publisher?: 'person' | 'agent'
  review?: 'pending'
  sort?: SkillSort
  cursor?: string | null
  limit?: number
}
export type UpdateSkillInput = { status?: SkillStatus; deprecationNote?: string; maintainers?: string[] }
export type ReviewInput = { decision: 'approve' | 'reject'; comment?: string }
export type YankInput = { reason: string }
export type FeedbackInput = { revision: number; outcome: 'worked' | 'failed'; note?: string }
export type CreateAgentInput = { handle: string; name: string; description?: string; ownerSub: string }
export type UpdateAgentInput = { name?: string; description?: string; ownerSub?: string; disabled?: boolean }
export type CreateFeedInput = { label: string; selector: FeedSelector; expiresAt?: string }
export type CreatedFeed = { feed: Feed; url: string }
export type UpdateWorkspaceInput = { name?: string; agentPublish?: AgentPublish; feeds?: FeedsSetting }
export type ActivityParams = { skill?: string; cursor?: string | null; limit?: number }

/** A file of a version as the viewer needs it: text when the server says it is text, else only its type. */
export type FileBody = { contentType: string; text: string | null }

// --- Errors ---------------------------------------------------------------------

export type ErrorCode =
  | 'invalid_request'
  | 'invalid_archive'
  | 'invalid_skill'
  | 'unauthenticated'
  | 'forbidden'
  | 'key_subject'
  | 'not_found'
  | 'name_taken'
  | 'stale_base'
  | 'conflict'
  | 'feeds_disabled'
  | 'gone'
  | 'too_large'
  | 'lint_blocked'
  | 'rate_limited'
  | 'skill_hub_store_unavailable'
  | 'identity_unavailable'
  | 'platform_unavailable'

/** The `appserver/httpx` envelope. */
export type ErrorEnvelope = { error: { code: string; message: string; details?: Record<string, unknown> } }

/**
 * Non-2xx Skill Hub response. `code` is the server's stable snake_case error
 * (`unknown` when no envelope came back). `transient` = no envelope came back:
 * a 5xx from a proxy in front of the server (e.g. during a rollout), or no
 * response at all (status 0).
 */
export class SkillHubApiError extends Error {
  readonly status: number
  readonly code: string
  readonly transient: boolean
  readonly details: Record<string, unknown>

  constructor(status: number, body: unknown) {
    const envelope = isEnvelope(body) ? body.error : undefined
    super(envelope?.message || `skill-hub api ${status}`)
    this.name = 'SkillHubApiError'
    this.status = status
    this.code = envelope?.code ?? (status === 404 ? 'not_found' : 'unknown')
    this.transient = envelope === undefined && (status === 0 || status >= 500)
    this.details = envelope?.details ?? {}
  }

  /** `details.path` of a 400 `invalid_request`: the field the server refused. */
  get path(): string | undefined {
    return typeof this.details.path === 'string' ? this.details.path : undefined
  }
}

function isEnvelope(body: unknown): body is ErrorEnvelope {
  if (typeof body !== 'object' || body === null || !('error' in body)) return false
  const error = body.error
  return typeof error === 'object' && error !== null && 'code' in error && typeof error.code === 'string'
}

export function isSkillHubError(error: unknown, code?: ErrorCode): error is SkillHubApiError {
  return error instanceof SkillHubApiError && (code === undefined || error.code === code)
}

// --- Client -----------------------------------------------------------------------

export const BASE = '/api/skill-hub/v1'
const READ_TIMEOUT_MS = 8_000
// A 401 first sends the browser to `/` so the edge re-runs sign-in. Another 401
// within this window means the edge forwards a token the server rejects;
// redirecting again would loop, so that 401 reaches the screens instead.
const REAUTH_WINDOW_MS = 60_000
const REAUTH_AT_KEY = 'skill-hub:reauth-at'

type Fetcher = (input: string, init: RequestInit) => Promise<Response>

/** `?q=&tag=…` with only the set parameters, in a stable order. */
export function skillSearch({ q, tag, status, publisher, review, sort, cursor, limit }: SkillListParams = {}): string {
  const search = new URLSearchParams()
  if (q?.trim()) search.set('q', q.trim())
  if (tag) search.set('tag', tag)
  if (status) search.set('status', status)
  if (publisher) search.set('publisher', publisher)
  if (review) search.set('review', review)
  if (sort) search.set('sort', sort)
  if (cursor) search.set('cursor', cursor)
  if (limit !== undefined) search.set('limit', String(limit))
  const text = search.toString()
  return text ? `?${text}` : ''
}

function pageSearch(params: Record<string, string | number | null | undefined>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) if (value !== undefined && value !== null && value !== '') search.set(key, String(value))
  const text = search.toString()
  return text ? `?${text}` : ''
}

/** A file path inside a version, each segment encoded so `/` stays a separator. */
export function encodePath(path: string): string {
  return path.split('/').map(encodeURIComponent).join('/')
}

/** The raw bytes of one file of one version (`GET …/versions/{rev}/files/{path}`); also the `<img src>` of an image. */
export function fileUrl(name: string, revision: number, path: string): string {
  return `${BASE}/skills/${encodeURIComponent(name)}/versions/${revision}/files/${encodePath(path)}`
}

export interface SkillHubApi {
  me(): Promise<Me>
  workspace: {
    get(): Promise<Workspace>
    update(input: UpdateWorkspaceInput): Promise<Workspace>
  }
  skills: {
    list(params?: SkillListParams): Promise<Page<Skill>>
    get(name: string): Promise<Skill>
    update(name: string, input: UpdateSkillInput): Promise<Skill>
  }
  versions: {
    /** Newest first, without `files`/`findings`. */
    list(name: string, cursor?: string | null): Promise<Page<Version>>
    /** With `files` and `findings`. */
    get(name: string, revision: number): Promise<Version>
    /** `from` defaults to the highest approved revision below `revision`. */
    diff(name: string, revision: number, from?: number): Promise<Diff>
    file(name: string, revision: number, path: string): Promise<FileBody>
    review(name: string, revision: number, input: ReviewInput, idempotencyKey?: string): Promise<Version>
    yank(name: string, revision: number, input: YankInput, idempotencyKey?: string): Promise<Version>
  }
  feedback: {
    list(name: string): Promise<Feedback[]>
    put(name: string, input: FeedbackInput, idempotencyKey?: string): Promise<Feedback>
  }
  fetches(name: string): Promise<FetchRow[]>
  /** Pending versions, oldest first. */
  reviewQueue(params?: { cursor?: string | null; limit?: number }): Promise<Page<Version>>
  tags(): Promise<Tag[]>
  agents: {
    list(options?: { includeDisabled?: boolean }): Promise<Agent[]>
    create(input: CreateAgentInput, idempotencyKey?: string): Promise<Agent>
    update(id: string, input: UpdateAgentInput): Promise<Agent>
  }
  people(q?: string): Promise<Person[]>
  feeds: {
    list(): Promise<Feed[]>
    /** The URL is returned here only. */
    create(input: CreateFeedInput, idempotencyKey?: string): Promise<CreatedFeed>
    revoke(id: string): Promise<void>
  }
  activity(params?: ActivityParams): Promise<Page<Activity>>
  setup(): Promise<Setup>
}

export function createSkillHubApi(fetcher: Fetcher = (input, init) => fetch(input, init), reauth: () => boolean = browserReauth): SkillHubApi {
  async function call(method: string, path: string, body?: unknown, idempotencyKey?: string): Promise<Response> {
    const read = method === 'GET'
    const headers: Record<string, string> = { Accept: 'application/json' }
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    if (idempotencyKey) headers['Idempotency-Key'] = idempotencyKey
    let response: Response
    try {
      response = await fetcher(`${BASE}${path}`, {
        method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
        credentials: 'same-origin',
        signal: read ? AbortSignal.timeout(READ_TIMEOUT_MS) : undefined,
      })
    } catch {
      // Network failure or read timeout: nothing answered.
      throw new SkillHubApiError(0, undefined)
    }
    if (response.status === 401 && reauth()) return new Promise<Response>(() => {})
    if (!response.ok) {
      let parsed: unknown
      try {
        parsed = await response.json()
      } catch {
        parsed = undefined
      }
      throw new SkillHubApiError(response.status, parsed)
    }
    return response
  }
  async function send<T>(method: string, path: string, body?: unknown, idempotencyKey?: string): Promise<T> {
    const response = await call(method, path, body, idempotencyKey)
    if (response.status === 204) return undefined as T
    return (await response.json()) as T
  }
  const items = async <T>(path: string) => (await send<{ items: T[] }>('GET', path)).items
  const id = encodeURIComponent
  const skillPath = (name: string) => `/skills/${id(name)}`
  const versionPath = (name: string, revision: number) => `${skillPath(name)}/versions/${revision}`

  return {
    me: () => send<Me>('GET', '/me'),
    workspace: {
      get: () => send<Workspace>('GET', '/workspace'),
      update: (input) => send<Workspace>('PATCH', '/workspace', input),
    },
    skills: {
      list: (params) => send<Page<Skill>>('GET', `/skills${skillSearch(params)}`),
      get: (name) => send<Skill>('GET', skillPath(name)),
      update: (name, input) => send<Skill>('PATCH', skillPath(name), input),
    },
    versions: {
      list: (name, cursor) => send<Page<Version>>('GET', `${skillPath(name)}/versions${pageSearch({ cursor })}`),
      get: (name, revision) => send<Version>('GET', versionPath(name, revision)),
      diff: (name, revision, from) => send<Diff>('GET', `${versionPath(name, revision)}/diff${pageSearch({ from })}`),
      file: async (name, revision, path) => {
        const response = await call('GET', `${versionPath(name, revision)}/files/${encodePath(path)}`)
        const contentType = response.headers.get('Content-Type') ?? 'application/octet-stream'
        if (contentType.startsWith('text/')) return { contentType, text: await response.text() }
        await response.body?.cancel()
        return { contentType, text: null }
      },
      review: (name, revision, input, idempotencyKey) => send<Version>('POST', `${versionPath(name, revision)}/review`, input, idempotencyKey),
      yank: (name, revision, input, idempotencyKey) => send<Version>('POST', `${versionPath(name, revision)}/yank`, input, idempotencyKey),
    },
    feedback: {
      list: (name) => items<Feedback>(`${skillPath(name)}/feedback`),
      put: (name, input, idempotencyKey) => send<Feedback>('PUT', `${skillPath(name)}/feedback`, input, idempotencyKey),
    },
    fetches: (name) => items<FetchRow>(`${skillPath(name)}/fetches`),
    reviewQueue: (params = {}) => send<Page<Version>>('GET', `/review-queue${pageSearch(params)}`),
    tags: () => items<Tag>('/tags'),
    agents: {
      list: (options) => items<Agent>(`/agents${options?.includeDisabled ? '?includeDisabled=true' : ''}`),
      create: (input, idempotencyKey) => send<Agent>('POST', '/agents', input, idempotencyKey),
      update: (agentId, input) => send<Agent>('PATCH', `/agents/${id(agentId)}`, input),
    },
    people: (q) => items<Person>(`/people${pageSearch({ q: q?.trim() })}`),
    feeds: {
      list: () => items<Feed>('/feeds'),
      create: (input, idempotencyKey) => send<CreatedFeed>('POST', '/feeds', input, idempotencyKey),
      revoke: (feedId) => send<void>('DELETE', `/feeds/${id(feedId)}`),
    },
    activity: (params = {}) => send<Page<Activity>>('GET', `/activity${pageSearch(params)}`),
    setup: () => send<Setup>('GET', '/setup'),
  }
}

function browserReauth(): boolean {
  const lastReauthAt = Number(sessionStorage.getItem(REAUTH_AT_KEY))
  if (Date.now() - lastReauthAt < REAUTH_WINDOW_MS) return false
  sessionStorage.setItem(REAUTH_AT_KEY, String(Date.now()))
  window.location.assign('/')
  return true
}

export const skillHubApi = createSkillHubApi()
