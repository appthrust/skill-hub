# Skill Hub API contract

Companion of [`README.md`](README.md) (the design). This file fixes the wire
shapes. The Go source of truth for every JSON type is
`cmd/server/internal/domain/types.go`; the TypeScript below mirrors it. Where
this file and the design disagree, this file wins for shapes and the design
wins for rules.

## Conventions

- Base path `/api/skill-hub/v1`. JSON, UTF-8. Timestamps RFC 3339 UTC.
- Lists answer `{ "items": T[], "nextCursor": string | null }`. `limit` defaults
  to 50, at most 200. `cursor` is opaque.
- Single resources answer the object itself.
- Errors answer the `appserver/httpx` envelope
  `{ "error": { "code": string, "message": string, "details"?: object } }`.
- Mutating JSON routes accept `Idempotency-Key` (Tracker's rule: same key and
  same body replays the stored response; same key and another body is 409
  `conflict`). The publish route is idempotent by digest and ignores the header. `POST /feeds` and `POST /agents/register` ignore it too: a feed URL is returned once and never stored, so a retried create makes a second feed.
- Every route needs an authenticated caller unless stated. A request without a
  valid bearer is 401 `unauthenticated`.

## Callers and permissions

| Caller | How it authenticates | Permissions |
| --- | --- | --- |
| Person | edge OIDC session (the edge attaches the bearer) | `skills:read`, `skills:publish`, `skills:review`; plus `skills:admin` when `platformclient.Access` reports Team role `Admin` |
| User Access Key | assertion with subject kind `user`, audience `SKILL_HUB_ACCESS_AUDIENCE` | the key's scopes among `skills:read`, `skills:publish`. Acts as that person. Never review or admin |
| Agent | assertion with subject kind `external`; the external subject is the handle | the key's scopes among `skills:read`, `skills:publish`, only while a registered, active agent has that handle. Otherwise 403 `key_subject` on every route except `POST /agents/register`, `GET /agent-guide` and reads of the bootstrap skill through the discovery routes |
| Component / cluster keys | — | 403 `key_subject` |
| Feed | path token on the relay mount | reads of its selection through the discovery routes only |

Every person who makes an authenticated browser request is upserted into the
people table (subject, display name), so an agent can name them as owner.

## Errors

| HTTP | `code` | When | `details` |
| --- | --- | --- | --- |
| 400 | `invalid_request` | malformed body, query, name, note, selector | `{ "path"?: string }` |
| 400 | `invalid_archive` | upload is not a safe tar.gz of one skill tree | `{ "reason": string }` |
| 400 | `invalid_skill` | SKILL.md missing or its frontmatter breaks a rule | `{ "reason": string }` |
| 401 | `unauthenticated` | no valid bearer | |
| 403 | `forbidden` | the caller lacks the permission or the relationship | |
| 403 | `key_subject` | key subject is not usable here (see table above) | |
| 404 | `not_found` | unknown skill, version, file, agent, feed; a feed token that is unknown, revoked or expired (no details) | |
| 409 | `name_taken` | reserved or archived name | |
| 409 | `stale_base` | `parent` is not the highest non-rejected revision | `{ "latest": VersionRef \| null }` |
| 409 | `conflict` | invalid state transition; duplicate handle; idempotency mismatch; published content equals an existing version other than the parent | `{ "existing"?: VersionRef }` |
| 409 | `feeds_disabled` | feed route while the workspace disables feeds | |
| 410 | `gone` | a rejected or yanked version was named explicitly | `{ "state": "rejected" \| "yanked", "comment": string }` |
| 413 | `too_large` | upload exceeds a limit | `{ "limit": string }` |
| 422 | `lint_blocked` | a `block` finding | `{ "findings": Finding[] }` |
| 429 | `rate_limited` | feed token over its rate; `Retry-After` set | |
| 503 | `skill_hub_store_unavailable` | database not connected yet | |
| 503 | `identity_unavailable`, `platform_unavailable` | upstream not reachable | |

## Types

```ts
type ActorKind = 'person' | 'agent' | 'feed'
type Person = { sub: string; name: string; kind: ActorKind; agent?: AgentIdentity }
// person: sub = OIDC subject. agent: sub = 'agent:<id>'. feed: sub = 'feed:<id>', name = label.
type AgentIdentity = { id: string; handle: string; owner: Person; disabled: boolean }
type Agent = { id: string; handle: string; name: string; description: string; owner: Person; disabled: boolean
  registeredByKey: string | null; publishedSkills: number; lastSeenAt: string | null; createdAt: string; updatedAt: string }

type Permission = 'skills:read' | 'skills:publish' | 'skills:review' | 'skills:admin'
type Me = { kind: 'person' | 'agent'; sub: string; name: string; permissions: Permission[]; agent?: AgentIdentity }

type ReviewState = 'pending' | 'approved' | 'rejected' | 'yanked'
type Review = { state: ReviewState; by: Person | null; at: string | null; comment: string }
type FileEntry = { path: string; executable: boolean; size: number; sha256: string }
type Finding = { rule: string; severity: 'block' | 'warn'; path: string; line: number /* 0 = whole file */; message: string }
type ArtifactFormat = 'agentskills-tar' | 'claude-plugin-zip'
type ArtifactRef = { format: ArtifactFormat; sha256: string; size: number }
type VersionRef = { revision: number; digest: string; reviewState: ReviewState; publisher: Person; publishedAt: string }
type Version = { id: string; skill: string; revision: number; digest: string /* 'sha256:<hex>' tree digest */
  parent: number | null; note: string; description: string; tags: string[]; publisher: Person; publishedAt: string
  review: Review; size: number; fileCount: number; artifacts: ArtifactRef[]
  files?: FileEntry[]; findings?: Finding[] /* both present on single-version reads only */ }

type SkillStatus = 'active' | 'deprecated' | 'archived'
type SkillStats = { fetches30d: number; actors30d: number; worked: number; failed: number }
type Skill = { name: string; description: string; tags: string[]; status: SkillStatus; deprecationNote: string
  maintainers: Person[]; stable: VersionRef | null; latest: VersionRef | null; pendingCount: number
  stats: SkillStats; createdAt: string; updatedAt: string }

type Feedback = { actor: Person; revision: number; outcome: 'worked' | 'failed'; note: string; updatedAt: string }
type FetchRow = { actor: Person; revision: number; digest: string; at: string; current: boolean }

type FeedSelector = { all: boolean; tags: string[]; skills: string[] } // exactly one is used
type Feed = { id: string; label: string; selector: FeedSelector; createdBy: Person; createdAt: string; expiresAt: string
  revokedAt: string | null; lastUsedAt: string | null; requests: number; state: 'active' | 'revoked' | 'expired' }

type Workspace = { id: string; name: string; agentPublish: 'review' | 'direct'; feeds: 'enabled' | 'disabled'; relayUrl: string | null }
type ActivityKind = 'published' | 'approved' | 'rejected' | 'yanked' | 'deprecated' | 'reactivated' | 'archived'
  | 'maintainers_changed' | 'agent_registered' | 'agent_disabled' | 'agent_enabled' | 'feed_created' | 'feed_revoked' | 'workspace_settings'
type Activity = { id: string; kind: ActivityKind; skill: string | null; revision: number | null; actor: Person; at: string; detail: string }

type FileDiff = { path: string; change: 'added' | 'removed' | 'modified' | 'mode'; binary: boolean
  oldSize: number; newSize: number; patch: string | null /* unified diff; null for binary, mode-only, or > 256 KiB */ }
type Diff = { skill: string; from: number | null; to: number; files: FileDiff[] }
```

## Routes (`/api/skill-hub/v1`)

`{name}` is a skill name. `{rev}` is a revision number.

| Method & path | Needs | Request | Response |
| --- | --- | --- | --- |
| `GET /me` | any caller | | `Me` |
| `GET /workspace` | read | | `Workspace` |
| `PATCH /workspace` | admin | `{ name?, agentPublish?, feeds? }` | `Workspace` |
| `GET /skills` | read | query `q`, `tag`, `status` (default: `active,deprecated`; `archived` only with admin), `publisher` (`person`\|`agent`), `review` (`pending` = skills with a pending version), `sort` (`updated` default \| `fetches` \| `name`), `cursor`, `limit` | list of `Skill`. Includes skills that have no approved version yet |
| `GET /skills/{name}` | read | | `Skill` |
| `PATCH /skills/{name}` | see design "Authorization" | `{ status?: 'active'\|'deprecated'\|'archived', deprecationNote?, maintainers?: string[] /* subjects */ }` | `Skill`. `archived` and leaving `archived` need admin; a maintainer who is a person may set `deprecated`/`active` and maintainers; a reviewer may set `deprecated`/`active`. Maintainers: 1..20, each a known person subject or `agent:<id>` |
| `GET /skills/{name}/versions` | read | `cursor`, `limit` | list of `Version` (newest first, without `files`/`findings`) |
| `GET /skills/{name}/versions/{rev}` | read | | `Version` with `files` and `findings` |
| `POST /skills/{name}/versions` | publish | body: tar.gz of the skill directory, `Content-Type: application/gzip`; query `parent=<rev>` (omit for a new skill); header `Skill-Hub-Note` (percent-encoded UTF-8) | 201 `Version` (with `files`, `findings`) when created; 200 `Version` when the digest equals the parent's |
| `GET /skills/{name}/versions/{rev}/files/{path...}` | read | | raw bytes. `text/plain; charset=utf-8` for UTF-8 text (`text/markdown` for `.md`), the image type for png/jpeg/webp, else `application/octet-stream`; always `X-Content-Type-Options: nosniff` and `Content-Disposition: attachment` unless text or image. Readable for any review state |
| `GET /skills/{name}/versions/{rev}/diff` | read | query `from=<rev>` (default: the highest approved revision below `rev`; none → null) | `Diff` |
| `POST /skills/{name}/versions/{rev}/review` | review (person) | `{ decision: 'approve'\|'reject', comment? }` | `Version` |
| `POST /skills/{name}/versions/{rev}/yank` | review (person) | `{ reason: string /* 1..2048 */ }` | `Version` |
| `GET /skills/{name}/feedback` | read | | `{ items: Feedback[] }` (newest first, at most 200) |
| `PUT /skills/{name}/feedback` | publish | `{ revision, outcome, note? }` | `Feedback` |
| `GET /skills/{name}/fetches` | read | | `{ items: FetchRow[] }` (most recent first, at most 200) |
| `GET /review-queue` | read | `cursor`, `limit` | list of `Version` in state `pending`, oldest first |
| `GET /tags` | read | | `{ items: { tag: string; skills: number }[] }` over stable versions |
| `GET /agents` | read | `includeDisabled=true` | `{ items: Agent[] }` |
| `POST /agents` | admin | `{ handle, name, description?, ownerSub }` | 201 `Agent`; duplicate handle 409 `conflict` |
| `PATCH /agents/{id}` | admin | `{ name?, description?, ownerSub?, disabled? }` | `Agent` |
| `POST /agents/register` | external key with `skills:publish` or `skills:read` | `{ name, description?, ownerSub }` | 201 `Agent`; already registered and active → 200 with the existing agent, body not applied; disabled → 403 `key_subject`; `ownerSub` unknown → 400 `invalid_request` (`path: "ownerSub"`) |
| `GET /people?q=` | read (person) | | `{ items: Person[] }` known people, for owner and maintainer pickers; at most 50 |
| `GET /feeds` | person | | `{ items: Feed[] }`: own feeds; all feeds with admin |
| `POST /feeds` | person | `{ label, selector, expiresAt? }` | 201 `{ feed: Feed, url: string }`. `url` is the mount base, shown only here. 409 `feeds_disabled`; 503 `platform_unavailable` when the relay URL cannot be discovered |
| `DELETE /feeds/{id}` | creator or admin | | 204 |
| `GET /activity` | read | `skill`, `cursor`, `limit` | list of `Activity`, newest first |
| `GET /setup` | person | | `{ projectId, publicUrl, accessUrl, relayUrl: string \| null, accessKeySpace: 'skill-hub', scopes: ['skills:read','skills:publish'], bootstrapUrl: string }` |
| `GET /openapi.json` | none | | OpenAPI 3.1 document of this table |

Relay URL discovery: on `POST /feeds`, `GET /setup` and `GET /workspace` by a
person, when `workspace.relayUrl` is null the server reads
`GET {PLATFORM_API_URL}/api/v1/projects/{projectId}/inbound-endpoints/skill-hub-feed`
with the caller's bearer (peerbonus `slack_admin.go` pattern) and stores its
`url` when `ready` is true.

## Discovery routes

Served by `internal/protocol` under two mounts (design "HTTP surface"):

- App origin: the routes below at the root of `SKILL_HUB_PUBLIC_URL`, bearer
  required (`skills:read`).
- Feed: `/feed/{token}` + the routes below, no bearer. On the relay this is
  `{relayUrl}/{token}/…`.

| Route | Response |
| --- | --- |
| `GET /.well-known/agent-skills/index.json` | `{ "$schema": "https://schemas.agentskills.io/discovery/0.2.0/schema.json", "skills": [{ "name", "type": "archive", "description", "url": "<name>/<revision>.tar.gz", "digest": "sha256:<artifact sha256>" }] }`; `Content-Type: application/json`; `ETag`; `Cache-Control: no-cache` |
| `GET /.well-known/agent-skills/{name}/{revision}.tar.gz` | the `agentskills-tar` artifact; `Content-Type: application/gzip`; `Cache-Control: private, max-age=31536000, immutable`; `Skill-Hub-Revision`, `Skill-Hub-Digest`, `Skill-Hub-Review` headers. Only versions the mount may serve (feed: the stable revision of a selected skill, else 404) |
| `GET /.well-known/agent-skills/{name}/{file...}` | raw file of the version the mount resolves (stable; with qualifiers `?channel=latest` or `?rev=<n>` on the app origin) |
| `GET /.well-known/skills/index.json` | `{ "skills": [{ "name", "description", "files": string[] }] }` (no `$schema`) |
| `GET /.well-known/skills/{name}/{file...}` | raw file of the stable version |
| `GET /claude/marketplace.json` | `{ "name": "skill-hub", "owner": { "name": <workspace name> }, "plugins": [{ "name", "description", "version": "<revision>", "source": { "source": "archive", "url": "<mount base>/claude/plugins/<name>/<revision>.zip", "sha256": "<hex>" } }] }` |
| `GET /claude/plugins/{name}/{revision}.zip` | the `claude-plugin-zip` artifact; `Content-Type: application/zip` |
| `GET /llms.txt` | `text/markdown; charset=utf-8` |

A fetch is recorded for artifact downloads and for `SKILL.md` reads, unless the
request carries `X-Skills-Update-Check`.

App origin only:

| Route | Response |
| --- | --- |
| `GET /agent-guide` | `text/markdown`: the agent protocol (`bootstrap/agent-guide.md`, rendered) |
| `POST /mcp` | MCP, below |

## MCP (`POST /mcp`)

JSON-RPC 2.0 over Streamable HTTP, stateless: one request object per POST, one
JSON response (`Content-Type: application/json`), no SSE, no session id.
Methods: `initialize` (protocol version `2025-06-18`, capabilities
`{ "tools": {} }`, `serverInfo { name: "skill-hub", version }`),
`notifications/initialized` (202, empty body), `ping`, `tools/list`,
`tools/call`. `GET /mcp` is 405. Tool failures that are rule refusals answer a
tool result with `isError: true` and the error envelope as text; protocol
errors use JSON-RPC error codes.

| Tool | Input | Result (`structuredContent`, also as JSON text) | Needs |
| --- | --- | --- | --- |
| `search_skills` | `{ query?: string, tag?: string, limit?: number /* ≤ 50, default 20 */ }` | `{ skills: [{ name, description, tags, revision, digest, deprecated }] }` | read |
| `get_skill` | `{ name, revision?: number }` | `{ name, description, tags, revision, digest, review, files: FileEntry[], skillMd: string }` | read |
| `read_skill_file` | `{ name, path, revision?: number }` | `{ path, executable, encoding: 'utf-8' \| 'base64', content }` | read |
| `skill_status` | `{ installed: [{ name, digest }] }` | `{ skills: InstalledStatus[] }`, `state ∈ current \| behind \| modified \| yanked \| deprecated \| unknown` | read |
| `publish_skill` | `{ name, parent?: number, note?: string, files: [{ path, content, executable?: boolean, encoding?: 'utf-8' \| 'base64' }] }` | `{ created: boolean, version: Version }` | publish |
| `report_feedback` | `{ name, revision, outcome: 'worked' \| 'failed', note?: string }` | `Feedback` | publish |

## Client environment (`scripts/skillhub`)

| Variable | Meaning |
| --- | --- |
| `SKILL_HUB_URL` | app origin |
| `SKILL_HUB_ACCESS_URL` | origin of `POST /api/v1/access/token` (the Platform API; what `apth access-keys create --env` prints as `SKILL_HUB_ACCESS_URL`) |
| `SKILL_HUB_KEY_FILE` | file holding the Access Key; default `~/.config/appthrust/skill-hub-<SKILL_HUB_AGENT>.key`, or `skill-hub.key` when `SKILL_HUB_AGENT` is unset |
| `SKILL_HUB_AGENT` | agent handle, for the default key file name |
| `SKILL_HUB_SKILLS_DIR` | default `--dir` |
| `SKILL_HUB_TOKEN` | development only: a bearer used as is, skipping the exchange |

The exchange is Tracker's (`appserver-go/accesskey`, the `tracker-api` script):
`POST {SKILL_HUB_ACCESS_URL}/api/v1/access/token` with the key; the assertion is
cached in memory for the process only.

Lock file `<skills root>/.skill-hub/lock.json`:

```json
{ "version": 1, "source": "https://skill-hub.example", "skills": { "<name>": { "revision": 3, "digest": "sha256:…", "installedAt": "…" } } }
```
