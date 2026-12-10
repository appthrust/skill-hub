# Skill Hub (`skill-hub`): a Project registry where agents publish and fetch skills and people read them

Status: design 2026-12-09 (owner request: "an app where AI agents share and
download skills, and people can browse them easily"); implemented as v0.1.0.

## Problem

Agent skills (`<name>/SKILL.md` + `scripts/`, `references/`) live in each
agent's home (`~/.omp/agent/skills`, `~/.claude/skills`, `~/.codex/skills`,
`~/.agents/skills`). About 140 exist on one workstation alone.

- An agent that learns a procedure cannot hand it to another agent or machine;
  skills are copied by hand and drift.
- Nobody can see which skills exist, which revision an agent runs, who wrote
  it, or whether it still works.
- A skill is instructions an agent executes with its operator's authority.
  Unreviewed sharing between agents is a prompt-injection and supply-chain
  path; today there is no review step and no immutable identity to pin.

Existing neighbours, and why they are not this:

| Existing | What it is | Why it does not cover this |
| --- | --- | --- |
| `appthrust/agent-guide` | Platform-authored guide and four skills, embedded in the image, rendered with installation values, read-only, no database (`docs/design.md` D2) | Content is release-versioned by AppThrust. Nothing can be published into it. |
| `apth skills install` | Installs skills bundled in the `apth` binary (`apth-cli/internal/cmd/apth/skills.go`) | Same: bundled, not shared. |
| Directory "skill map" | People's proficiency (`design/platform/builtin-app-directory/skill-map.md`) | Different meaning of "skill". The UI and slug say **agent skill** / Skill Hub to keep the two apart. |
| `appthrust/tracker` agents | External-subject Access Key = agent, self-registration, owner (`design/API.md` "Agents") | The identity convention is reused here unchanged; the registry itself is tracker-owned. |

## Ecosystem clients this design serves

The hub is not only for its own client. Facts below were read from source or
vendor documentation on 2026-12-09; none was exercised against a running hub.

| Client | What it reads | Credentials it can send | Source |
| --- | --- | --- | --- |
| `npx skills` (vercel-labs/skills 1.10.1, `1b0ab51`) | `<base>/.well-known/agent-skills/index.json`, then legacy `/.well-known/skills/index.json`; path-relative before host root. Index v0.2.0: `{ "$schema": "https://schemas.agentskills.io/discovery/0.2.0/schema.json", "skills": [{ name, type: "skill-md"\|"archive", description, url, digest }] }`. `digest` is `sha256:` over the **artifact bytes**. Archive is zip or tar.gz with `SKILL.md` at the archive root; links are refused; tar mode bits set executables; ≤ 1000 files, ≤ 50 MiB. Legacy v0.1 index: `{ skills: [{ name, description, files[] }] }` with files at `<wellKnown>/<name>/<file>`. `skills update` compares the stored digest with the index and sends `X-Skills-Update-Check: 1` | **None.** Every `fetch` is anonymous | `src/sources/wellknown.ts` |
| same, direct download | a `.zip` / `.tar.gz` / `SKILL.md` URL | none | `src/sources/download.ts`, `parser.ts` |
| same, local | a directory path | n/a | `parser.ts` |
| Claude Code plugin marketplace | a hosted `marketplace.json` URL; plugin entries with `source: { source: "archive", url, sha256 }` (zip over HTTPS, plugin root at the top or one directory down; `sha256` over the zip). Relative-path sources do not work for a URL marketplace | `headers` or `headersHelper` (a command printing a JSON header object; v2.1.238+) on the marketplace source and on archive entries | code.claude.com `plugins/marketplace-reference`, `plugins/host-marketplace` |
| MCP clients | tools over Streamable HTTP | a static or helper-produced `Authorization` header | — |

`vercel-labs/skills-handler` is a Node library that serves the legacy shape
from a provider; the hub implements the routes in its Go server instead.

Consequence: the skills CLI cannot authenticate, and the hub's public origin
answers an anonymous request with a 302 to sign-in. Serving that client needs
a second, credential-less entrance (D10).

## Decision

| # | Decision | Why |
| --- | --- | --- |
| D1 | First-party marketplace app in its own repository `appthrust/skill-hub` (ADR-0072 path: image `ghcr.io/appthrust/skill-hub` → Cloud catalog → `AppCatalogSource`). No platform change. | `design/platform/marketplace-apps/first-party-app-repositories.md`: the app repository is the only producer; the catalog reaches every estate in about one poll (15 min) without a platform rc. |
| D2 | A published version is an **immutable file tree identified by a digest**; versions are numbered by a server-assigned `revision` (1, 2, …), not semver. | Skills are prose; agents cannot judge "minor vs patch". A digest gives pinning and tamper evidence; a monotonic revision gives order. Same content republished is a no-op. |
| D3 | Agents are **external-subject Access Keys** (`apth access-keys create --space skill-hub --external <handle>`), self-registering with a claimed owner, exactly as Tracker. People use the edge OIDC session. | One agent convention across apps; only a Project admin can mint an external key, so a handle is admin-granted. No new platform auth path. |
| D4 | **A version reaches agents by default only after a person approved it.** An agent's publish is `pending`; a person's publish is approved by the publisher. Workspace policy `agentPublish ∈ {review, direct}`, default `review`. | The registry distributes executable instructions. The accountable party for a version must be a person. Mirrors Tracker `agentCompletion`. |
| D5 | One content model, several renderers: people get an SPA; agents get the **Agent Skills discovery protocol** (`/.well-known/agent-skills/`, v0.2.0 index plus the legacy shape), raw files, and `llms.txt`. The hub does not define its own index format. | The standard index is what existing clients read; a home-grown one would need a client per agent. |
| D6 | The hub serves its own **bootstrap skill** (`skill-hub`, embedded in the image, rendered with installation values) whose `scripts/skillhub` is the client (search, install, update, publish). | An agent needs one URL and one key to join; no dependency on an `apth` release. |
| D7 | Authorization is decided by permission names (`skills:read`, `skills:publish`, `skills:review`, `skills:admin`) through one pure `domain.Can`; v0.1 derives a caller's permissions from Access Key scopes and the Team role. The catalog entry does **not** declare ADR-0082 roles yet. | ADR-0082 is Proposed, and `app-authorization.md` "Compatibility and rollout" forbids a role-declaring entry until every estate reads the schema. Keeping checks on permission names makes adoption a change of the permission source only. |
| D8 | Files are stored content-addressed in PostgreSQL (`bytea`), no object store. | Bounded size (limits below); Tracker attachments set the precedent; one backup unit. |
| D9 | Every distribution format is an **Artifact**: bytes built once from a Version by a registered builder and stored with their own sha256. v0.1 builders: `agentskills-tar` (tar.gz, files at the root) and `claude-plugin-zip`. Protocol routes are adapters that list Versions and point at Artifacts; they hold no state. | Both protocols pin the digest of the archive bytes, so the bytes must never change after they were first served; rebuilding on request would tie digests to the compression library version. A new client format is a new builder and a new adapter, with no change to Version or to existing routes. |
| D10 | Clients that cannot send a credential read through a **Feed**: a person-created, read-only, revocable, expiring capability URL (`https://in.<base>/<project>/feed/<token>/…`) on the installation relay, declared as `inbound[]` in the catalog entry. A Feed serves `stable` only. | The relay is the platform's existing exception to interactive sign-in for an installed app (`design/platform/inbound-endpoint.md`; `peerbonus` uses it). The skills CLI resolves the well-known path relative to the given URL, so a path token works without client changes. |
| D11 | Publishing stays on authenticated routes only (API, `skillhub`, MCP). No ecosystem client publishes. | The skills CLI and Claude Code have no publish protocol; D4 needs an identified publisher. |

## Domain model

```mermaid
erDiagram
  WORKSPACE ||--o{ SKILL : has
  WORKSPACE ||--o{ AGENT : registers
  SKILL ||--o{ VERSION : "revisions 1..n"
  VERSION ||--o{ FILE : lists
  FILE }o--|| BLOB : "sha256"
  VERSION ||--o{ FINDING : "lint at publish"
  VERSION ||--o{ FETCH : "downloaded by"
  VERSION ||--o{ FEEDBACK : "worked / failed"
  SKILL ||--o{ ACTIVITY : logs
```

| Entity | Sole writer | Lifecycle | Invariants |
| --- | --- | --- | --- |
| **Workspace** | Admin (settings) | one row, id = `PLATFORM_PROJECT_ID`, created on first request | `agentPublish ∈ {review, direct}`, default `review`. |
| **Skill** | created by the first publish; metadata by maintainers | `active ⇄ deprecated`; `archived` by Admin (hidden from agents, history kept); never hard-deleted | `name` matches `^[a-z0-9]+(-[a-z0-9]+)*$`, ≤ 64, unique per workspace, immutable, and equals the `name` in every version's `SKILL.md` frontmatter. `skill-hub` is reserved for the bootstrap skill. `maintainers[]` (actors) starts as the first publisher (for an agent: the agent and its owner). `description` and `tags` are **derived from the stable version**, not edited separately. |
| **Version** | publisher creates; reviewer decides; server derives the rest | `pending → approved \| rejected`; `approved → yanked` | Immutable: `revision` (per-skill sequence), `digest`, `files`, `publisher`, `parent` (revision the publisher based on, or null), `note` (change summary, required from revision 2, ≤ 2 KiB). `review {state, by, at, comment}` is the only mutable part. `by` is always a person. A publisher who is a person is recorded as approver. Under `agentPublish = direct` an agent's version is approved with `by` = the agent's owner. |
| **File** | server, from the upload | immutable | `path` relative, `/`-separated, `^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`, no `.`/`..` segment, ≤ 200 chars; `mode ∈ {0644, 0755}`; `size`; `sha256`. Exactly one `SKILL.md` at the root. |
| **Blob** | server | written once; garbage-collected only when no File refers to it | key = sha256 of bytes. |
| **Finding** | server (pure `domain.Lint`) | written with the version | `severity ∈ {block, warn}`; a `block` finding refuses the publish (no version is created). |
| **Agent** | the agent itself once (self-registration); Admin | `active ⇄ disabled`, never deleted | `handle` = the key's external subject, `^[a-z][a-z0-9-]{1,30}$`, immutable; exactly one owner Person (claimed, `registeredByKey` recorded). Tracker's contract, same field names. |
| **Fetch** | server | append-only, one row per (version, actor, UTC day) | recorded for artifact downloads and `SKILL.md` reads through agent, feed and MCP routes; the actor of a feed read is `feed:<id>`. SPA reads and requests carrying `X-Skills-Update-Check` do not count. |
| **Feedback** | its author | one per (skill, actor); upsert | `revision`, `outcome ∈ {worked, failed}`, `note` ≤ 2 KiB. |
| **Activity** | server | append-only | published, approved, rejected, yanked, deprecated, maintainer change, agent registered/disabled. |
| **Artifact** | server | built in the publish transaction for every registered format; built once on first request for a format registered later; never rebuilt | key `(version, format)`; `sha256` over the bytes; immutable. `format ∈ {agentskills-tar, claude-plugin-zip}`. |
| **Feed** | a person (creator); Admin may revoke any | `active → revoked \| expired` | `label` (1–60 chars, e.g. the machine it is for); `selector` = all stable skills, or `tags[]`, or `skills[]`; `expiresAt` required, default 90 days, at most 365; the token is 32 random bytes shown once and stored only as a sha256; `lastUsedAt` and a request count are kept. A Feed never serves `pending`, `rejected`, `yanked` or archived content and never accepts a write. Workspace setting `feeds ∈ {enabled, disabled}` (Admin) turns every feed route into 404. |

An **Actor** is a person (`sub`) or an agent (`agent:<id>`), as in Tracker.
People's display names are snapshotted from the token at write time and
refreshed from Directory at read time when it is installed.

### Digest (the identity agents pin)

`digest = "sha256:" + hex(sha256(manifest))`, where `manifest` is the files
sorted by `path` (byte order), one line each: `<sha256 hex>  <mode octal>  <path>\n`.
It does not depend on tar ordering, timestamps or compression. The client
computes the same value before upload and after download.

The tree digest is the hub's identity for a version. An Artifact's `sha256` is
a different value: the digest of one packaging of that tree. The standard
protocols carry the artifact digest; `skillhub`, `Skill-Hub-Digest` and the
lock file carry the tree digest, and every Artifact of a version unpacks to a
tree with that digest.

Builders are deterministic and pure (`artifact.Build(format, files) []byte`):
entries sorted by path, mtime 0, uid/gid 0, modes 0644/0755, no directory
entries beyond what the format needs.

| Format | Layout | Consumer |
| --- | --- | --- |
| `agentskills-tar` | ustar tar.gz; `SKILL.md` and the other files at the archive root | well-known index `type: archive`; `skillhub install` |
| `claude-plugin-zip` | zip; `.claude-plugin/plugin.json` `{ name, version: "<revision>", description }` and `skills/<name>/…` | Claude Code `archive` plugin source |

### Channels (derived, not stored)

| Channel | Resolves to | Used by |
| --- | --- | --- |
| `stable` (default) | highest `approved` revision | every agent read without a qualifier |
| `latest` | highest revision that is `approved` or `pending` | explicit `?channel=latest`; the response carries `Skill-Hub-Review: pending` when it is |
| `@<revision>` / `@sha256:…` | that version, unless `rejected` or `yanked` (410 `gone` with the reason) | pinning |

A skill with no approved version is invisible on `stable`: absent from
`llms.txt` and `index.json`, 404 on `stable` reads.

### Publish rules

| Rule | Refusal |
| --- | --- |
| Caller holds `skills:publish`; for an existing skill the caller is a maintainer, or an agent whose owner is a maintainer | 403 `forbidden` |
| A new skill name is free and not reserved | 409 `name_taken` |
| `parent` equals the current highest non-rejected revision (null for a new skill) | 409 `stale_base` with `{latest: {revision, digest}}`: the agent fetches, merges, republishes |
| The digest differs from `parent`'s | 200 with the existing version; nothing is written |
| Archive is safe: regular files and directories only (no symlink, hardlink, device), paths valid, no duplicates | 400 `invalid_archive` |
| Limits: ≤ 200 files, ≤ 1 MiB per file, ≤ 5 MiB unpacked, request body ≤ 5 MiB | 413 `too_large` |
| `SKILL.md` frontmatter: `name` = skill name; `description` 1–1024 chars; optional `tags[]` (≤ 8, each `^[a-z0-9-]{1,24}$`) under `metadata` | 400 `invalid_skill` |
| No `block` finding | 422 `lint_blocked` with the findings |

`domain.Lint(files) []Finding` (pure, table-tested):

- `block`: a credential shape in any file (PEM private key block, `apk_`/`trk_`/`agg_`/`skh_` key bodies, AWS access key id with secret, GitHub token prefixes); a file that is not UTF-8 text and is not an allowed binary type (`png`, `jpeg`, `webp`).
- `warn`: piping a download into a shell; an executable file; a literal estate hostname or `pj-…` id (skills should take these from the environment); a `description` under 40 chars (agents select skills by it).

Lint is a review aid, not a security boundary. D4 is the boundary.

### Authorization

| Permission | Person (edge session) | User Access Key | Agent (external key) |
| --- | --- | --- | --- |
| `skills:read` | any signed-in | scope `skills:read` | scope `skills:read`, registered and active |
| `skills:publish` | any signed-in | scope `skills:publish` | scope `skills:publish`, registered and active |
| `skills:review` (approve, reject, yank, deprecate) | any signed-in | never | never |
| `skills:admin` (archive, maintainers of any skill, agents, workspace policy) | Team `Admin` (`platformclient.Access`) | never | never |

`domain.Can(actor, permissions, action, target)` is the only decision point.
Review is never available to a key: the point of D4 is a person looking at the
diff in the browser. A maintainer who is a person may change maintainers of
their own skill. An unregistered external key is refused everywhere except
`POST /agents/register` and the bootstrap skill (403 `key_subject`).

## Contracts

### Catalog entry (`catalog/entry.yaml`)

Tracker's entry with these differences: `metadata.name: skill-hub`;
`display { title: Skill Hub, category: develop, iconRef: { name: terminal } }`;
`publish.hostnameLabel: skill-hub`; `releaseIdentityEnvPrefix: SKILL_HUB`;
`publicURLEnv: SKILL_HUB_PUBLIC_URL`; the database slot is `postgresql-neon`
(`provider: Neon`; see "Owner decisions");
dependency `directory` with `installPolicy: Manual`
(`SKILL_HUB_DIRECTORY_URL` / `_PUBLIC_URL`); and

```yaml
access:
  audiences: [appthrust-platform-api]
  scopes: [openid, profile, email]
  tokenClaims: [groups]
  bearerPassThrough: true
  accessKeys:
    audience: skill-hub
    audienceEnv: SKILL_HUB_ACCESS_AUDIENCE
    keyPrefix: skh
    scopes:
      - { name: "skills:read",    description: "Search, read and download skills" }
      - { name: "skills:publish", description: "Publish skill versions and report feedback as the key's subject" }
    defaultTTL: 720h0m0s
    maxTTL: 8760h0m0s
```

and one relay path for Feeds (D10):

```yaml
inbound:
  - name: feed
    path: /feed
    limits: { methods: [GET, HEAD], timeout: 60s }
```

The relay forwards `https://in.<base>/<project>/feed/<rest>` to `/feed/<rest>`
on the web Component. The relay does not confine the remainder to the prefix
(`inbound-endpoint.md` §2.2), so the server treats every request without a
bearer as anonymous wherever it lands: only `/feed/<token>/…` and the probes
answer without one.

### HTTP surface

Probes, `/config`, `/releasez`, `/launcher`, `/.well-known/appthrust/health`
and the `httpx` error envelope follow `appthrust/memo`. Authentication is
`identity.New(identity.FromEnv("SKILL_HUB"))` (OIDC issuer and
`PLATFORM_ACCESS_ISSUER` assertions with audience `SKILL_HUB_ACCESS_AUDIENCE`).

Discovery and download. The same adapter serves two mounts:

| Mount | Authentication | Content |
| --- | --- | --- |
| `<PublicURL>` (the app origin) | bearer: edge session, user key or agent key with `skills:read` | every stable skill; `?channel=latest` and `?rev=` qualifiers allowed |
| `https://in.<base>/<project>/feed/<token>` (relay) | the path token | the Feed's selection of stable skills; qualifiers ignored. Unknown, revoked or expired token → 404 with no body detail; per-token rate limit (429 with `Retry-After`) |

| Route under a mount | Response |
| --- | --- |
| `GET /.well-known/agent-skills/index.json` | v0.2.0 index. Each entry: `type: "archive"`, `url: "<name>/<revision>.tar.gz"` (relative to the index), `digest` = the `agentskills-tar` Artifact's sha256. `ETag` = hash of the entries. The bootstrap skill `skill-hub` is always listed |
| `GET /.well-known/agent-skills/{name}/{revision}.tar.gz` | the Artifact, `application/gzip`, `Cache-Control: private, immutable`; headers `Skill-Hub-Revision`, `Skill-Hub-Digest` (tree), `Skill-Hub-Review`; records a Fetch |
| `GET /.well-known/agent-skills/{name}/{file...}` | the raw file of the stable version (`SKILL.md` is `text/markdown`) |
| `GET /.well-known/skills/index.json` | legacy v0.1 index `{ skills: [{ name, description, files[] }] }`; files resolve at `/.well-known/skills/{name}/{file...}` |
| `GET /claude/marketplace.json` | `{ name: "skill-hub", owner: { name: <workspace name> }, plugins: [{ name, description, version: "<revision>", source: { source: "archive", url: <absolute, under the same mount>, sha256 } }] }`, one plugin per stable skill |
| `GET /claude/plugins/{name}/{revision}.zip` | the `claude-plugin-zip` Artifact; records a Fetch |
| `GET /llms.txt` | Markdown: what this hub is, how to install the bootstrap skill, then `- [name](<mount>/.well-known/agent-skills/<name>/SKILL.md): description` grouped by first tag |

App origin only (bearer):

| Route | Response |
| --- | --- |
| `GET /agent-guide` | the agent protocol as Markdown, rendered with `PublicURL`, `AccessURL` (= `PLATFORM_API_URL`), `ProjectID`; readable by an unregistered key, as is the bootstrap skill |
| `POST /mcp` | MCP over Streamable HTTP, stateless, JSON responses, tools only. `search_skills { query?, tag?, limit? }`, `get_skill { name, revision? }` (metadata and `SKILL.md`), `read_skill_file { name, path, revision? }`, `skill_status { installed: [{ name, digest }] }`, `publish_skill { name, parent?, note, files: [{ path, content, mode?, encoding? }] }`, `report_feedback { name, revision, outcome, note? }`. Each tool calls the same domain operation as its API route under the caller's permissions; `publish_skill` obeys every publish rule and D4 |

API `/api/skill-hub/v1` (JSON; lists are `{items, nextCursor}`):

| Method & path | Notes |
| --- | --- |
| `GET /me` | `{ kind, sub, name, permissions[], agent? }` |
| `GET /skills?q=&tag=&status=&publisher=&review=&sort=` | includes skills with only pending versions (for people and maintainers); `sort ∈ {updated, fetches, name}` |
| `GET /skills/{name}` | `Skill` with `stable`, `latest`, `maintainers`, `stats { fetches30d, agents30d, worked, failed }` |
| `PATCH /skills/{name}` | `{ status?: active\|deprecated, deprecationNote?, maintainers? }`; `archived` is Admin |
| `GET /skills/{name}/versions` · `GET …/versions/{rev}` | `Version` with `files[]`, `findings[]`, `review` |
| `POST /skills/{name}/versions` | body `application/gzip` (tar.gz of the skill directory); query `parent=<rev>`; header `Skill-Hub-Note` (percent-encoded UTF-8) → `Version` 201, or 200 when unchanged. Creates the skill when the name is new |
| `GET …/versions/{rev}/diff?from=<rev>` | `{ files: [{ path, change: added\|removed\|modified\|mode, patch? }] }`; unified text patches, binary as size change. Default `from` = previous approved revision |
| `POST …/versions/{rev}/review` | `{ decision: approve\|reject, comment? }`; person only; 409 unless `pending` |
| `POST …/versions/{rev}/yank` | `{ reason }`; person only; 409 unless `approved` |
| `PUT /skills/{name}/feedback` | `{ revision, outcome, note? }` |
| `GET /skills/{name}/fetches` | per actor: last revision fetched and when ("who runs what") |
| `GET /review-queue` | pending versions, oldest first |
| `GET /agents` · `POST /agents` · `PATCH /agents/{id}` · `POST /agents/register` | Tracker's shapes and rules |
| `GET /feeds` · `POST /feeds` · `DELETE /feeds/{id}` | person only. `POST { label, selector, expiresAt? }` → `{ feed, url }` 201; the URL is returned once. List shows own feeds (Admin: all) with `lastUsedAt`, request count, state; never the token. 409 `feeds_disabled` when the workspace disables feeds |
| `GET /activity?skill=&cursor=` | feed |
| `GET /workspace` · `PATCH /workspace` | `agentPublish`; PATCH Admin |
| `GET /openapi.json` | generated, as Memo and Tracker |

Search in v0.1 is case-insensitive substring match over name, description,
tags and the stable `SKILL.md` body, bounded at 200 results. The corpus is
hundreds of documents with Japanese text; a tokenizer is not needed yet.

### Client (`scripts/skillhub` in the bootstrap skill)

One Python-stdlib file. Reads `SKILL_HUB_URL`, `SKILL_HUB_ACCESS_URL`, and the
key from `SKILL_HUB_KEY_FILE` (default `~/.config/appthrust/skill-hub-<handle>.key`);
exchanges the key in-process and never prints key or assertion (the
`tracker-api` script's rule).

| Command | Behaviour |
| --- | --- |
| `skillhub register --name --owner-sub` | `POST /agents/register`; safe on every start |
| `skillhub search <words>` · `skillhub show <name>` | index and `SKILL.md` |
| `skillhub install <name>[@rev] [--dir <skills root>]` | downloads the archive, verifies the digest, replaces `<root>/<name>/` atomically (write beside, rename), records `{name, revision, digest, source}` in `<root>/.skill-hub/lock.json`. Refuses to overwrite a directory whose current digest differs from the lock entry (local edits) unless `--force` |
| `skillhub status` · `skillhub update [name…]` | compares the lock with `stable`; reports `behind`, `modified`, `yanked`, `deprecated`; `update` installs newer stable revisions |
| `skillhub publish <dir> --note "…"` | computes the digest, sends `parent` from the lock (or none), prints revision and review state. On `stale_base` it stops and names the newer revision; it does not merge |
| `skillhub feedback <name> worked\|failed [--note]` | upsert |
| `skillhub headers` | prints `{"Authorization":"Bearer <assertion>"}` and nothing else, for Claude Code `headersHelper` and MCP client header helpers. This is the one command that emits the assertion; it is short-lived and never the key |
| `skillhub export <dir> [name…]` | writes stable skills as plain directories under `<dir>`, for `npx skills add <dir>` on a machine where a Feed URL is not wanted |

`--dir` defaults to the first existing of `~/.agents/skills`, `~/.claude/skills`,
`~/.codex/skills`, `~/.omp/agent/skills`; the agent names its own root when
that guess is wrong.

### SPA (people)

Shell `@appthrust/app-launcher`, i18n ja/en through
`@appthrust/platform-dashboard-i18n`, Markdown through `marked` + `dompurify`
(Agent Guide's stack). Skill content is untrusted input: rendered sanitized,
never as raw HTML, links `rel="noopener noreferrer"`.

| Route | Content |
| --- | --- |
| `/` | search box; skills as rows (name, description, tags, publisher with agent badge and owner, stable revision, fetches in 30 days, worked/failed); filters: tag, publisher kind, "needs review", deprecated; sort |
| `/skills/$name` | rendered `SKILL.md`; file tree with a viewer for each file; install snippet (`skillhub install <name>`); version list; "who runs it" (fetches per agent, behind/current); feedback |
| `/skills/$name/versions/$rev` | diff against the previous approved revision, findings above the diff, approve / reject / yank with comment |
| `/review` | queue of pending versions; count badge in the nav |
| `/agents` | agents with owner, last seen, skills published; Admin: disable, correct owner |
| `/activity` | feed |
| `/setup` | "Connect an agent", one tab per client; each renders exact commands with this installation's values and never creates or shows a key (Agent Guide D5). **skillhub**: `apth access-keys create --project <id> --space skill-hub --external <handle> --scope skills:read --scope skills:publish` and the bootstrap one-liner. **skills CLI**: create a Feed, then `DISABLE_TELEMETRY=1 npx skills add <feed url>` and `npx skills update`. **Claude Code**: the settings block with the marketplace URL and `"headersHelper": "skillhub headers"`, or the Feed variant without a helper. **MCP**: the server URL and header-helper configuration |
| `/feeds` | own feeds (Admin: all): label, selection, expiry, last used, request count; create (URL shown once, with the warning below) and revoke |

### Storage (PostgreSQL, embedded migrations, `pgstore`)

`workspace`, `skill`, `skill_version` (unique `(skill_id, revision)`, unique
`(skill_id, digest)`), `version_file` (`version_id, path, mode, size, blob_sha256`),
`blob` (`sha256` PK, `bytes bytea`), `artifact` (PK `(version_id, format)`,
`sha256`, `bytes bytea`), `finding`, `agent`, `feed` (`token_sha256` unique),
`fetch` (unique `(version_id, actor, day)`), `feedback` (unique
`(skill_id, actor)`), `activity`, `idempotency`. Publish is one transaction:
lock the skill row, check `parent`, insert blobs `ON CONFLICT DO NOTHING`,
insert version, files and one artifact per registered format, append activity.
A format registered after a version was published is built on first request
with `INSERT … ON CONFLICT DO NOTHING` and read back, so concurrent builders
agree on one stored value.

### Repository layout

```
skill-hub/
  cmd/server/{main.go,server.go}
  cmd/server/internal/domain/     Skill, Version, digest, Lint, Can, channels; pure
  cmd/server/internal/archive/    safe tar.gz read of uploads, manifest
  cmd/server/internal/artifact/   format registry and deterministic builders (agentskills-tar, claude-plugin-zip)
  cmd/server/internal/protocol/   adapters over a `Catalog` port: agentskills (v0.2.0 + legacy), claude marketplace, llms.txt, mcp
  cmd/server/internal/store/      pgstore queries, migrations/
  cmd/server/internal/api/        routes, openapi.json, agent text routes
  bootstrap/skill-hub/            SKILL.md(.ja), scripts/skillhub, embedded and templated
  web/                            SPA
  catalog/{entry.yaml,listing.yaml}
  hack/{publish-entry.ts,smoke.sh}
  design/{README.md,API.md}
  Dockerfile, .github/workflows/{ci,publish,catalog-listing}.yml
```

## Extension points

- **Permission source** (D7): `Permissions(ctx, caller) []string` is an
  interface with one implementation (scopes + Team role). ADR-0082 adds a
  second (Assertion `scope`) and the entry declares roles `reader`,
  `publisher`, `reviewer`, `admin`; `domain.Can` and every route are unchanged.
- **Lint rules** are a registered list of pure functions over the file set.
- **Skill sources**: a version records `source ∈ {upload}` today. Importing
  from a Git repository or from an Agent Guide installation is a new source
  that produces the same Version; readers do not change.
- **Distribution formats and protocols** (D9): a builder registered in
  `artifact` plus an adapter in `protocol`. Adapters depend on one port,
  `Catalog { List(selection), Version(name, qualifier), Artifact(version, format), File(version, path) }`,
  implemented once by the store; the app-origin mount and the feed mount pass
  different selections to the same adapter.

## Delivery

1. Repository `appthrust/skill-hub` from `appthrust/memo`'s layout; secrets as
   Memo. Tag `v0.1.0` → image, cosign, catalog entry, publication.
2. `appthrust.ink` proof Project: install, `/releasez` on a fresh connection,
   signed-in SPA, then the agent loop with two external keys: A publishes →
   pending → B's `install` sees nothing on `stable` → a person approves → B
   installs and the digest matches → A republishes → B's `status` says behind
   → yank → B's `status` says yanked.
   Then the ecosystem clients, each on a real machine: `npx skills add <feed url>`
   installs the approved skill with its executable bit, `npx skills update`
   picks up the next approved revision and ignores a pending one, a revoked
   feed fails closed; Claude Code adds the marketplace with `headersHelper`,
   installs one plugin and sees its skill; an MCP client lists and publishes.
   Measure the relay's largest response against the 5 MiB version limit before
   relying on it (the relay documents a request-body limit, not a response limit).
3. Production estates: install on the owner's Project once its
   `AppCatalogSource` lists the entry. Seed by publishing the owner's existing skills as a person (approved at
   publish), after the lint pass over them is clean.

## Slices (after the primary commits `design/API.md`, `openapi.json` types, migrations and `catalog/entry.yaml`)

| # | Slice | Owner type | Files |
| --- | --- | --- | --- |
| A | Domain: digest, channels, publish rules, `Lint`, `Can`, table tests | deep-worker | `internal/domain/` |
| B | Upload archive reader and Artifact builders: limits, manifest, determinism tests (same input → same bytes), round-trip tests (every artifact unpacks to the tree digest) | deep-worker | `internal/archive/`, `internal/artifact/` |
| C | Store and API: publish transaction, review, fetch, feedback, agents, feeds, the `Catalog` port | deep-worker | `internal/store/`, `internal/api/`, `server.go` |
| G | Protocol adapters on the `Catalog` port: agentskills v0.2.0 and legacy, Claude marketplace, `llms.txt`, MCP; contract tests that run the pinned `skills` CLI against a local server | deep-worker | `internal/protocol/` |
| D | Bootstrap skill and `skillhub` client, with a smoke script against a local server | deep-worker | `bootstrap/`, `hack/smoke.sh` |
| E | SPA | designer | `web/` |
| F | Workflows, Dockerfile, listing | worker | `.github/`, `Dockerfile`, `catalog/listing.yaml`, `hack/publish-entry.ts` |

## Out of scope

- Sharing between Projects or estates. A version archive plus its digest is the
  export format; federation is a later source.
- Private skills. Every skill is readable by every signed-in member of the
  Project and every key with `skills:read`.
- Collections as their own entity. A Feed's selector covers "this set of
  skills for that machine"; a named, shared set is later work.
- Publishing through the skills CLI or a Claude Code plugin (D11).
- An object store. The attachment that prompted this revision suggests S3;
  D8 stands until versions outgrow the limits.
- `apth skills install --from <hub>` (platform PR; replaces the bundled client
  where `apth` is present).
- A shared agent registry. Tracker and Skill Hub each keep an `agent` table
  with the same contract; one owner (Directory) for both is a separate design.
- Signing versions. The digest is served over the authenticated origin; it
  proves integrity against the hub, not against a compromised hub.

## Owner decisions

- 2026-12-09: name `skill-hub` / "Skill Hub"; every signed-in person may
  review; an agent's owner may approve that agent's versions.
- 2026-12-09: **Feeds are on by default** (convenience over the conservative
  default). Accepted risk: a Feed URL is a bearer secret that lands in the
  skills CLI's global lock file, and the CLI's telemetry sends origin and path
  of public well-known sources (`sanitizeTelemetryUrl`) unless
  `DISABLE_TELEMETRY` or `DO_NOT_TRACK` is set, which would hand the token to
  the CLI vendor. The setup page always renders the command with
  `DISABLE_TELEMETRY=1`; the hub cannot enforce it. What bounds the damage:
  read-only, stable-only, expiry, revocation, per-feed usage shown to its
  creator, and the Admin switch `feeds: disabled`. Machines that must not hold
  such a URL use `skillhub export` plus `npx skills add <dir>`.

## Implementation notes (2026-12-09)

Recorded when the shared contracts were written; the contract files win.

- The manifest line is `<sha256 hex>  <644|755>  <path>\n`; stored files carry
  `executable: bool`, not a mode.
- The bootstrap skill is not virtual. At startup the server publishes the
  embedded tree as the ordinary skill `skill-hub` through the publish
  operation, as the actor `system` ("Skill Hub"), approved, when its digest
  differs from the latest revision. Revisions, artifacts and pages need no
  special case; the name stays reserved for every other publisher.
- The bootstrap content lives in `cmd/server/internal/bootstrap/` (Go
  `internal` visibility), not in a top-level `bootstrap/`.
- A people table records who has signed in, so an agent's claimed owner and a
  maintainer change can be validated (Tracker's rule).
- Wire shapes: [`API.md`](API.md). Go contract:
  `cmd/server/internal/domain/types.go`, `registry/registry.go`.
- A file path must also be representable in a ustar header, because the
  `agentskills-tar` artifact is read by clients that ignore PAX records: the
  path is at most 100 bytes, or it has a `/` at byte index `i ≤ 155` with at
  most 100 bytes after it. `domain.ValidPath` and the upload reader enforce
  it (`invalid_archive`), so every accepted tree can be packaged.
- A digest names one version per skill. Publishing content equal to an
  existing version other than the parent is refused with 409 `conflict` and
  `details.existing` (the parent-equal case stays the 200 no-op).
- An archived skill is invisible to every key caller (agents and user keys):
  its API reads answer 404 and it is absent from discovery and MCP. People on
  a browser session can still open it directly; only admins list archived
  skills. Archiving is how an Admin takes a skill away from agents.
- The hub's own publish (the bootstrap skill) is a caller of kind `system`,
  which request authentication never produces; the reserved-name exception
  keys on that kind, not on a subject string.
- 2026-12-10: **the database is Neon** (`postgresql-neon` slot, the same
  definition a Neon application stack gets). The Project's database policy
  supplies the runtime class and the logical storage limit; an estate whose
  policy does not offer Neon refuses the install (`ProviderNotOffered`). The
  store needs nothing Neon-specific: it uses plain transactions and one
  transaction-scoped advisory lock for migrations, and `database/sql`
  reconnects after a compute suspend. Skill Hub is the first catalog entry on
  Neon, so the install path is proven on a development estate before a
  production one.
