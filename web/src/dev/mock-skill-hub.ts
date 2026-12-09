// In-memory Skill Hub API for development and tests: the routes of
// design/API.md the SPA uses, with the rules a person can run into (review
// states, permissions, feeds disabled, validation). Not the server: no
// archive upload, no discovery routes, no MCP.
//
// MOCK_ROLE=Member drops `skills:admin`; MOCK_FEEDS=disabled turns feeds off.
// `POST /api/skill-hub/v1/__mock/reset` restores the seed (tests).
import { createHash, randomBytes } from 'node:crypto'
import type {
  Activity,
  ActivityKind,
  Agent,
  Diff,
  Feed,
  FeedSelector,
  Feedback,
  FetchRow,
  FileDiff,
  FileEntry,
  Finding,
  Me,
  Permission,
  Person,
  ReviewState,
  Skill,
  SkillStatus,
  Version,
  VersionRef,
  Workspace,
} from '../api/skill-hub'
import { AGENTS, FEEDBACK, FEEDS, FETCH_COUNTS, FETCHES, ME_SUB, PEOPLE, SKILLS, type SeedFile } from './mock-data'

const BASE = '/api/skill-hub/v1'
export const MOCK_PROJECT_ID = 'pj-0a1b2c3d4e5f'
const PUBLIC_URL = `https://skill-hub.${MOCK_PROJECT_ID}.appthrust.ink`
const RELAY_URL = `https://in.appthrust.ink/${MOCK_PROJECT_ID}/feed`
const HOUR = 3_600_000
const PAGE_DEFAULT = 50
const PAGE_MAX = 200

type StoredFile = { path: string; bytes: Uint8Array<ArrayBuffer>; executable: boolean; sha256: string }
type StoredVersion = Omit<Version, 'files' | 'findings'> & { stored: StoredFile[]; findings: Finding[] }
type StoredSkill = { name: string; status: SkillStatus; deprecationNote: string; maintainers: string[]; versions: StoredVersion[]; createdAt: string; updatedAt: string; fetches30d: number }

type State = {
  now: number
  workspace: Workspace
  people: Map<string, string>
  agents: Agent[]
  skills: Map<string, StoredSkill>
  feedback: Map<string, Feedback[]>
  fetches: Map<string, { actor: string; revision: number; at: string }[]>
  feeds: (Feed & { createdBySub: string })[]
  activity: Activity[]
  nextId: number
}

let state: State

const hex = (bytes: Uint8Array | string) => createHash('sha256').update(bytes).digest('hex')
const iso = (time: number) => new Date(time).toISOString()
const encoder = new TextEncoder()
const decoder = new TextDecoder('utf-8', { fatal: true })

function decodeText(bytes: Uint8Array): string | null {
  try {
    return decoder.decode(bytes)
  } catch {
    return null
  }
}

function permissions(): Permission[] {
  const base: Permission[] = ['skills:read', 'skills:publish', 'skills:review']
  return (process.env.MOCK_ROLE ?? 'Admin') === 'Admin' ? [...base, 'skills:admin'] : base
}

const isAdmin = () => permissions().includes('skills:admin')

function person(sub: string): Person {
  if (sub.startsWith('agent:')) {
    const agent = state.agents.find((candidate) => `agent:${candidate.id}` === sub)
    if (agent) return { sub, name: agent.name, kind: 'agent', agent: { id: agent.id, handle: agent.handle, owner: agent.owner, disabled: agent.disabled } }
    return { sub, name: sub, kind: 'agent' }
  }
  if (sub.startsWith('feed:')) {
    const feed = state.feeds.find((candidate) => `feed:${candidate.id}` === sub)
    return { sub, name: feed?.label ?? sub, kind: 'feed' }
  }
  return { sub, name: state.people.get(sub) ?? sub, kind: 'person' }
}

/** design "Digest": sha256 over the sorted manifest. */
function treeDigest(files: StoredFile[]): string {
  const manifest = [...files]
    .sort((a, b) => (a.path < b.path ? -1 : a.path > b.path ? 1 : 0))
    .map((file) => `${file.sha256}  ${file.executable ? '755' : '644'}  ${file.path}\n`)
    .join('')
  return `sha256:${hex(manifest)}`
}

/** The `warn` rules of design "Lint" a reviewer sees most (the mock never stores a `block`). */
function lint(files: StoredFile[], description: string): Finding[] {
  const findings: Finding[] = []
  for (const file of files) {
    if (file.executable) findings.push({ rule: 'executable', severity: 'warn', path: file.path, line: 0, message: 'The file is executable; agents may run it.' })
    const text = decodeText(file.bytes)
    if (text === null) continue
    text.split('\n').forEach((line, index) => {
      if (/\b(curl|wget)\b[^|]*\|\s*(ba|z)?sh\b/.test(line)) findings.push({ rule: 'pipe-to-shell', severity: 'warn', path: file.path, line: index + 1, message: 'A download is piped into a shell.' })
      if (/\bpj-[0-9a-f]{12}\b/.test(line)) findings.push({ rule: 'estate-id', severity: 'warn', path: file.path, line: index + 1, message: 'A literal Project id; take it from the environment.' })
    })
  }
  if (Array.from(description).length < 40) findings.push({ rule: 'short-description', severity: 'warn', path: 'SKILL.md', line: 0, message: 'The description is under 40 characters; agents select skills by it.' })
  return findings
}

function frontmatter(files: StoredFile[]): { description: string; tags: string[] } {
  const skillMd = files.find((file) => file.path === 'SKILL.md')
  const text = skillMd ? (decodeText(skillMd.bytes) ?? '') : ''
  const description = /^description:\s*(.+)$/m.exec(text)?.[1]?.trim() ?? ''
  const tags = /^\s*tags:\s*\[(.*)\]\s*$/m.exec(text)?.[1]?.split(',').map((tag) => tag.trim()).filter(Boolean) ?? []
  return { description, tags }
}

function storeFiles(files: SeedFile[]): StoredFile[] {
  return files.map((file) => {
    const bytes: Uint8Array<ArrayBuffer> = typeof file.content === 'string' ? Uint8Array.from(encoder.encode(file.content)) : file.content
    return { path: file.path, bytes, executable: file.executable ?? false, sha256: hex(bytes) }
  })
}

function seed(): State {
  const now = Date.now()
  const at = (hoursAgo: number) => iso(now - hoursAgo * HOUR)
  const people = new Map(PEOPLE.map((entry) => [entry.sub, entry.name]))
  const draft: State = { now, workspace: { id: MOCK_PROJECT_ID, name: 'Platform team', agentPublish: 'review', feeds: process.env.MOCK_FEEDS === 'disabled' ? 'disabled' : 'enabled', relayUrl: RELAY_URL }, people, agents: [], skills: new Map(), feedback: new Map(), fetches: new Map(), feeds: [], activity: [], nextId: 1 }
  state = draft
  const owner = (sub: string): Person => ({ sub, name: people.get(sub) ?? sub, kind: 'person' })
  draft.agents = AGENTS.map((agent) => ({
    id: agent.id,
    handle: agent.handle,
    name: agent.name,
    description: agent.description,
    owner: owner(agent.owner),
    disabled: agent.disabled,
    registeredByKey: agent.registeredByKey,
    publishedSkills: 0,
    lastSeenAt: at(agent.lastSeenHoursAgo),
    createdAt: at(24 * 45),
    updatedAt: at(24 * 10),
  }))
  draft.feeds = FEEDS.map((feed) => {
    const expiresAt = iso(now + feed.expiresInHours * HOUR)
    const revokedAt = feed.revokedHoursAgo === null ? null : at(feed.revokedHoursAgo)
    return {
      id: feed.id,
      label: feed.label,
      selector: feed.selector,
      createdBy: owner(feed.createdBy),
      createdBySub: feed.createdBy,
      createdAt: at(feed.createdHoursAgo),
      expiresAt,
      revokedAt,
      lastUsedAt: feed.lastUsedHoursAgo === null ? null : at(feed.lastUsedHoursAgo),
      requests: feed.requests,
      state: revokedAt ? 'revoked' : Date.parse(expiresAt) <= now ? 'expired' : 'active',
    }
  })
  const events: Omit<Activity, 'id'>[] = []
  for (const seedSkill of SKILLS) {
    const versions: StoredVersion[] = []
    seedSkill.versions.forEach((seedVersion, index) => {
      const stored = storeFiles(seedVersion.files)
      const { description, tags } = frontmatter(stored)
      const parent = index === 0 ? null : index
      const publishedAt = at(seedVersion.hoursAgo)
      const review = seedVersion.review
      versions.push({
        id: `V-${seedSkill.name}-${index + 1}`,
        skill: seedSkill.name,
        revision: index + 1,
        digest: treeDigest(stored),
        parent,
        note: seedVersion.note,
        description,
        tags,
        publisher: person(seedVersion.publisher),
        publishedAt,
        review: { state: review.state, by: review.by ? person(review.by) : null, at: review.hoursAgo === undefined ? null : at(review.hoursAgo), comment: review.comment ?? '' },
        size: stored.reduce((total, file) => total + file.bytes.length, 0),
        fileCount: stored.length,
        artifacts: [
          { format: 'agentskills-tar', sha256: hex(`tar:${seedSkill.name}:${index}`), size: 900 + index * 120 },
          { format: 'claude-plugin-zip', sha256: hex(`zip:${seedSkill.name}:${index}`), size: 1200 + index * 140 },
        ],
        stored,
        findings: lint(stored, description),
      })
      events.push({ kind: 'published', skill: seedSkill.name, revision: index + 1, actor: person(seedVersion.publisher), at: publishedAt, detail: seedVersion.note })
      if (review.state !== 'pending' && review.by && review.hoursAgo !== undefined && review.by !== seedVersion.publisher) {
        const kind: ActivityKind = review.state === 'approved' ? 'approved' : review.state === 'rejected' ? 'rejected' : 'approved'
        events.push({ kind, skill: seedSkill.name, revision: index + 1, actor: person(review.by), at: at(review.hoursAgo + (review.state === 'yanked' ? 2 : 0)), detail: kind === 'rejected' ? (review.comment ?? '') : '' })
      }
      if (review.state === 'yanked' && review.by && review.hoursAgo !== undefined) events.push({ kind: 'yanked', skill: seedSkill.name, revision: index + 1, actor: person(review.by), at: at(review.hoursAgo), detail: review.comment ?? '' })
    })
    const first = versions[0]
    const last = versions.at(-1)
    draft.skills.set(seedSkill.name, {
      name: seedSkill.name,
      status: seedSkill.status ?? 'active',
      deprecationNote: seedSkill.deprecationNote ?? '',
      maintainers: seedSkill.maintainers,
      versions,
      createdAt: first?.publishedAt ?? at(0),
      updatedAt: last?.review.at && last.review.at > last.publishedAt ? last.review.at : (last?.publishedAt ?? at(0)),
      fetches30d: FETCH_COUNTS[seedSkill.name] ?? 0,
    })
    if (seedSkill.status === 'deprecated') events.push({ kind: 'deprecated', skill: seedSkill.name, revision: null, actor: person('dev-alex'), at: at(24 * 3), detail: seedSkill.deprecationNote ?? '' })
  }
  for (const agent of draft.agents) {
    agent.publishedSkills = [...draft.skills.values()].filter((skill) => skill.versions.some((version) => version.publisher.sub === `agent:${agent.id}`)).length
    events.push({ kind: 'agent_registered', skill: null, revision: null, actor: person(`agent:${agent.id}`), at: agent.createdAt, detail: '' })
    if (agent.disabled) events.push({ kind: 'agent_disabled', skill: null, revision: null, actor: person('dev-alex'), at: at(24 * 30), detail: agent.name })
  }
  for (const feed of draft.feeds) {
    events.push({ kind: 'feed_created', skill: null, revision: null, actor: person(feed.createdBySub), at: feed.createdAt, detail: feed.label })
    if (feed.revokedAt) events.push({ kind: 'feed_revoked', skill: null, revision: null, actor: person(feed.createdBySub), at: feed.revokedAt, detail: feed.label })
  }
  for (const [skill, actor, revision, outcome, note, hoursAgo] of FEEDBACK) {
    const list = draft.feedback.get(skill) ?? []
    list.push({ actor: person(actor), revision, outcome, note, updatedAt: at(hoursAgo) })
    draft.feedback.set(skill, list)
  }
  for (const [skill, actor, revision, hoursAgo] of FETCHES) {
    const list = draft.fetches.get(skill) ?? []
    list.push({ actor, revision, at: at(hoursAgo) })
    draft.fetches.set(skill, list)
  }
  draft.activity = events.sort((a, b) => (a.at < b.at ? 1 : a.at > b.at ? -1 : 0)).map((event, index) => ({ ...event, id: `E${events.length - index}` }))
  return draft
}

// --- Derived views ----------------------------------------------------------------

function versionRef(version: StoredVersion): VersionRef {
  return { revision: version.revision, digest: version.digest, reviewState: version.review.state, publisher: version.publisher, publishedAt: version.publishedAt }
}

const stableOf = (skill: StoredSkill) => skill.versions.filter((version) => version.review.state === 'approved').at(-1)
const latestOf = (skill: StoredSkill) => skill.versions.filter((version) => version.review.state === 'approved' || version.review.state === 'pending').at(-1)

function skillView(skill: StoredSkill): Skill {
  const stable = stableOf(skill)
  const latest = latestOf(skill)
  const shown = stable ?? latest
  const feedback = state.feedback.get(skill.name) ?? []
  const actors = new Set((state.fetches.get(skill.name) ?? []).filter((row) => Date.parse(row.at) > state.now - 30 * 24 * HOUR).map((row) => row.actor))
  return {
    name: skill.name,
    description: shown?.description ?? '',
    tags: shown?.tags ?? [],
    status: skill.status,
    deprecationNote: skill.deprecationNote,
    maintainers: skill.maintainers.map(person),
    stable: stable ? versionRef(stable) : null,
    latest: latest ? versionRef(latest) : null,
    pendingCount: skill.versions.filter((version) => version.review.state === 'pending').length,
    stats: {
      fetches30d: skill.fetches30d,
      actors30d: actors.size,
      worked: feedback.filter((entry) => entry.outcome === 'worked').length,
      failed: feedback.filter((entry) => entry.outcome === 'failed').length,
    },
    createdAt: skill.createdAt,
    updatedAt: skill.updatedAt,
  }
}

function versionView(version: StoredVersion, full: boolean): Version {
  const { stored, findings, ...rest } = version
  const base: Version = { ...rest, publisher: person(version.publisher.sub), review: { ...version.review, by: version.review.by ? person(version.review.by.sub) : null } }
  if (!full) return base
  return { ...base, files: stored.map((file): FileEntry => ({ path: file.path, executable: file.executable, size: file.bytes.length, sha256: file.sha256 })), findings }
}

// --- Diff ---------------------------------------------------------------------------

/** Line diff (LCS) → unified patch with 3 lines of context. */
export function unifiedPatch(path: string, before: string | null, after: string | null): string {
  const a = before === null ? [] : splitLines(before)
  const b = after === null ? [] : splitLines(after)
  const lcs: number[][] = Array.from({ length: a.length + 1 }, () => new Array<number>(b.length + 1).fill(0))
  for (let i = a.length - 1; i >= 0; i--) for (let j = b.length - 1; j >= 0; j--) lcs[i]![j] = a[i] === b[j] ? lcs[i + 1]![j + 1]! + 1 : Math.max(lcs[i + 1]![j]!, lcs[i]![j + 1]!)
  type Op = { kind: ' ' | '-' | '+'; text: string; oldLine: number; newLine: number }
  const ops: Op[] = []
  let i = 0
  let j = 0
  while (i < a.length || j < b.length) {
    if (i < a.length && j < b.length && a[i] === b[j]) ops.push({ kind: ' ', text: a[i++]!, oldLine: i, newLine: ++j })
    else if (i < a.length && (j >= b.length || lcs[i + 1]![j]! >= lcs[i]![j + 1]!)) ops.push({ kind: '-', text: a[i++]!, oldLine: i, newLine: j })
    else ops.push({ kind: '+', text: b[j++]!, oldLine: i, newLine: j })
  }
  const context = 3
  const changed = ops.map((op, index) => (op.kind !== ' ' ? index : -1)).filter((index) => index >= 0)
  if (changed.length === 0) return ''
  const groups: [number, number][] = []
  for (const index of changed) {
    const start = Math.max(0, index - context)
    const end = Math.min(ops.length - 1, index + context)
    const last = groups.at(-1)
    if (last && start <= last[1] + 1) last[1] = end
    else groups.push([start, end])
  }
  const lines = [`--- ${before === null ? '/dev/null' : `a/${path}`}`, `+++ ${after === null ? '/dev/null' : `b/${path}`}`]
  for (const [start, end] of groups) {
    const slice = ops.slice(start, end + 1)
    const oldCount = slice.filter((op) => op.kind !== '+').length
    const newCount = slice.filter((op) => op.kind !== '-').length
    const firstOld = slice.find((op) => op.kind !== '+')
    const firstNew = slice.find((op) => op.kind !== '-')
    const oldStart = oldCount === 0 ? (slice[0]?.oldLine ?? 0) : (firstOld?.oldLine ?? 1)
    const newStart = newCount === 0 ? (slice[0]?.newLine ?? 0) : (firstNew?.newLine ?? 1)
    lines.push(`@@ -${oldStart},${oldCount} +${newStart},${newCount} @@`)
    for (const op of slice) lines.push(`${op.kind}${op.text}`)
  }
  return `${lines.join('\n')}\n`
}

function splitLines(text: string): string[] {
  const lines = text.split('\n')
  if (lines.at(-1) === '') lines.pop()
  return lines
}

function diffVersions(skill: StoredSkill, to: StoredVersion, from: StoredVersion | undefined): Diff {
  const files: FileDiff[] = []
  const before = new Map((from?.stored ?? []).map((file) => [file.path, file]))
  const after = new Map(to.stored.map((file) => [file.path, file]))
  const paths = [...new Set([...before.keys(), ...after.keys()])].sort()
  for (const path of paths) {
    const old = before.get(path)
    const next = after.get(path)
    if (old && next && old.sha256 === next.sha256 && old.executable === next.executable) continue
    const oldText = old ? decodeText(old.bytes) : null
    const newText = next ? decodeText(next.bytes) : null
    const binary = (old !== undefined && oldText === null) || (next !== undefined && newText === null)
    const change = !old ? 'added' : !next ? 'removed' : old.sha256 === next.sha256 ? 'mode' : 'modified'
    const patch = binary || change === 'mode' ? null : unifiedPatch(path, old ? oldText : null, next ? newText : null)
    files.push({ path, change, binary, oldSize: old?.bytes.length ?? 0, newSize: next?.bytes.length ?? 0, patch })
  }
  return { skill: skill.name, from: from?.revision ?? null, to: to.revision, files }
}

// --- HTTP ------------------------------------------------------------------------------

type ErrorCode = string
const fail = (status: number, code: ErrorCode, message: string, details?: Record<string, unknown>) =>
  Response.json({ error: { code, message, ...(details ? { details } : {}) } }, { status })
const forbidden = () => fail(403, 'forbidden', 'the caller lacks the permission')
const notFound = (what = 'resource') => fail(404, 'not_found', `${what} not found`)
const invalid = (path: string, message: string) => fail(400, 'invalid_request', message, { path })

function page<T>(items: T[], url: URL): Response {
  const offset = Number(url.searchParams.get('cursor') ?? 0) || 0
  const limit = Math.min(Math.max(Number(url.searchParams.get('limit') ?? PAGE_DEFAULT) || PAGE_DEFAULT, 1), PAGE_MAX)
  const slice = items.slice(offset, offset + limit)
  return Response.json({ items: slice, nextCursor: offset + limit < items.length ? String(offset + limit) : null })
}

async function body(request: Request): Promise<Record<string, unknown> | undefined> {
  try {
    const parsed: unknown = await request.json()
    return typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed) ? Object.fromEntries(Object.entries(parsed)) : undefined
  } catch {
    return undefined
  }
}

function log(kind: ActivityKind, skill: string | null, revision: number | null, detail = '') {
  state.activity.unshift({ id: `E${1000 + state.nextId++}`, kind, skill, revision, actor: person(ME_SUB), at: iso(Date.now()), detail })
}

function me(): Me {
  return { kind: 'person', sub: ME_SUB, name: state.people.get(ME_SUB) ?? ME_SUB, permissions: permissions() }
}

function listSkills(url: URL): Response {
  const q = url.searchParams.get('q')?.trim().toLowerCase() ?? ''
  const tag = url.searchParams.get('tag')
  const statuses = (url.searchParams.get('status') ?? 'active,deprecated').split(',')
  if (statuses.includes('archived') && !isAdmin()) return forbidden()
  const publisher = url.searchParams.get('publisher')
  const review = url.searchParams.get('review')
  const sort = url.searchParams.get('sort') ?? 'updated'
  if (!['updated', 'fetches', 'name'].includes(sort)) return invalid('sort', 'sort must be updated, fetches or name')
  const items = [...state.skills.values()]
    .filter((skill) => statuses.includes(skill.status))
    .map((skill) => ({ skill, view: skillView(skill) }))
    .filter(({ skill, view }) => {
      if (tag && !view.tags.includes(tag)) return false
      const by = view.stable?.publisher ?? view.latest?.publisher
      if (publisher && by?.kind !== publisher) return false
      if (review === 'pending' && view.pendingCount === 0) return false
      if (!q) return true
      const shown = stableOf(skill) ?? latestOf(skill)
      const body = shown ? (decodeText(shown.stored.find((file) => file.path === 'SKILL.md')?.bytes ?? new Uint8Array()) ?? '') : ''
      return `${view.name}\n${view.description}\n${view.tags.join(' ')}\n${body}`.toLowerCase().includes(q)
    })
    .map(({ view }) => view)
  items.sort((a, b) => (sort === 'name' ? a.name.localeCompare(b.name) : sort === 'fetches' ? b.stats.fetches30d - a.stats.fetches30d : b.updatedAt.localeCompare(a.updatedAt)))
  return page(items, url)
}

function fileResponse(file: StoredFile): Response {
  const text = decodeText(file.bytes)
  const extension = file.path.slice(file.path.lastIndexOf('.') + 1).toLowerCase()
  const image = { png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', webp: 'image/webp' }[extension]
  const type = image ?? (text !== null ? (extension === 'md' ? 'text/markdown; charset=utf-8' : 'text/plain; charset=utf-8') : 'application/octet-stream')
  const headers: Record<string, string> = { 'Content-Type': type, 'X-Content-Type-Options': 'nosniff' }
  if (!image && text === null) headers['Content-Disposition'] = `attachment; filename="${file.path.split('/').at(-1)}"`
  return new Response(file.bytes, { headers })
}

async function versionRoutes(request: Request, url: URL, skill: StoredSkill, rest: string[]): Promise<Response> {
  const method = request.method
  if (rest.length === 0 && method === 'GET') return page([...skill.versions].reverse().map((version) => versionView(version, false)), url)
  const revision = Number(rest[0])
  const version = skill.versions.find((candidate) => candidate.revision === revision)
  if (!version) return notFound('version')
  const action = rest[1]
  if (action === undefined && method === 'GET') return Response.json(versionView(version, true))
  if (action === 'files' && method === 'GET') {
    const path = rest.slice(2).map(decodeURIComponent).join('/')
    const file = version.stored.find((candidate) => candidate.path === path)
    return file ? fileResponse(file) : notFound('file')
  }
  if (action === 'diff' && method === 'GET') {
    const fromParam = url.searchParams.get('from')
    const from = fromParam === null ? skill.versions.filter((candidate) => candidate.revision < revision && candidate.review.state === 'approved').at(-1) : skill.versions.find((candidate) => candidate.revision === Number(fromParam))
    if (fromParam !== null && !from) return invalid('from', 'unknown revision')
    return Response.json(diffVersions(skill, version, from))
  }
  if (action === 'review' && method === 'POST') {
    if (!permissions().includes('skills:review')) return forbidden()
    const input = await body(request)
    const decision = input?.decision
    if (decision !== 'approve' && decision !== 'reject') return invalid('decision', 'decision must be approve or reject')
    const comment = typeof input?.comment === 'string' ? input.comment : ''
    if (version.review.state !== 'pending') return fail(409, 'conflict', `version is ${version.review.state}, not pending`)
    const next: ReviewState = decision === 'approve' ? 'approved' : 'rejected'
    version.review = { state: next, by: person(ME_SUB), at: iso(Date.now()), comment }
    skill.updatedAt = iso(Date.now())
    log(decision === 'approve' ? 'approved' : 'rejected', skill.name, revision, comment)
    return Response.json(versionView(version, true))
  }
  if (action === 'yank' && method === 'POST') {
    if (!permissions().includes('skills:review')) return forbidden()
    const input = await body(request)
    const reason = typeof input?.reason === 'string' ? input.reason.trim() : ''
    if (!reason || reason.length > 2048) return invalid('reason', 'reason must be 1..2048 characters')
    if (version.review.state !== 'approved') return fail(409, 'conflict', `version is ${version.review.state}, not approved`)
    version.review = { state: 'yanked', by: person(ME_SUB), at: iso(Date.now()), comment: reason }
    skill.updatedAt = iso(Date.now())
    log('yanked', skill.name, revision, reason)
    return Response.json(versionView(version, true))
  }
  return fail(405, 'invalid_request', 'method not allowed')
}

async function skillRoutes(request: Request, url: URL, name: string, rest: string[]): Promise<Response> {
  const skill = state.skills.get(name)
  if (!skill || (skill.status === 'archived' && !isAdmin())) return notFound('skill')
  const method = request.method
  const [section, ...tail] = rest
  if (section === undefined) {
    if (method === 'GET') return Response.json(skillView(skill))
    if (method === 'PATCH') {
      const input = await body(request)
      const status = input?.status
      if (status !== undefined) {
        if (status !== 'active' && status !== 'deprecated' && status !== 'archived') return invalid('status', 'unknown status')
        if ((status === 'archived' || skill.status === 'archived') && !isAdmin()) return forbidden()
        if (!permissions().includes('skills:review')) return forbidden()
        if (status !== skill.status) log(status === 'deprecated' ? 'deprecated' : status === 'archived' ? 'archived' : 'reactivated', skill.name, null, typeof input?.deprecationNote === 'string' ? input.deprecationNote : '')
        skill.status = status
      }
      if (typeof input?.deprecationNote === 'string') skill.deprecationNote = input.deprecationNote
      if (skill.status === 'active') skill.deprecationNote = ''
      skill.updatedAt = iso(Date.now())
      return Response.json(skillView(skill))
    }
  }
  if (section === 'versions') return versionRoutes(request, url, skill, tail)
  if (section === 'feedback' && method === 'GET') {
    const items = [...(state.feedback.get(name) ?? [])].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt)).map((entry) => ({ ...entry, actor: person(entry.actor.sub) }))
    return Response.json({ items })
  }
  if (section === 'feedback' && method === 'PUT') {
    const input = await body(request)
    const revision = input?.revision
    if (typeof revision !== 'number' || !skill.versions.some((version) => version.revision === revision)) return invalid('revision', 'unknown revision')
    const outcome = input?.outcome
    if (outcome !== 'worked' && outcome !== 'failed') return invalid('outcome', 'outcome must be worked or failed')
    const note = typeof input?.note === 'string' ? input.note : ''
    if (encoder.encode(note).length > 2048) return invalid('note', 'note is at most 2 KiB')
    const entry: Feedback = { actor: person(ME_SUB), revision, outcome, note, updatedAt: iso(Date.now()) }
    state.feedback.set(name, [...(state.feedback.get(name) ?? []).filter((existing) => existing.actor.sub !== ME_SUB), entry])
    return Response.json(entry)
  }
  if (section === 'fetches' && method === 'GET') {
    const stable = stableOf(skill)
    const items: FetchRow[] = [...(state.fetches.get(name) ?? [])]
      .sort((a, b) => b.at.localeCompare(a.at))
      .map((row) => ({ actor: person(row.actor), revision: row.revision, digest: skill.versions.find((version) => version.revision === row.revision)?.digest ?? '', at: row.at, current: row.revision === stable?.revision }))
    return Response.json({ items })
  }
  return notFound()
}

function validSelector(value: unknown): FeedSelector | undefined {
  if (typeof value !== 'object' || value === null) return undefined
  const all = 'all' in value && value.all === true
  const tags = 'tags' in value && Array.isArray(value.tags) ? value.tags.filter((tag): tag is string => typeof tag === 'string') : []
  const skills = 'skills' in value && Array.isArray(value.skills) ? value.skills.filter((skill): skill is string => typeof skill === 'string') : []
  const used = [all, tags.length > 0, skills.length > 0].filter(Boolean).length
  return used === 1 ? { all, tags, skills } : undefined
}

async function feedRoutes(request: Request, rest: string[]): Promise<Response> {
  const method = request.method
  if (rest.length === 0 && method === 'GET') {
    const items = state.feeds.filter((feed) => isAdmin() || feed.createdBySub === ME_SUB).map(({ createdBySub: _creator, ...feed }) => feed)
    return Response.json({ items: items.sort((a, b) => b.createdAt.localeCompare(a.createdAt)) })
  }
  if (rest.length === 0 && method === 'POST') {
    if (state.workspace.feeds === 'disabled') return fail(409, 'feeds_disabled', 'feeds are disabled in this workspace')
    const input = await body(request)
    const label = typeof input?.label === 'string' ? input.label.trim() : ''
    if (!label || Array.from(label).length > 60) return invalid('label', 'label must be 1..60 characters')
    const selector = validSelector(input?.selector)
    if (!selector) return invalid('selector', 'use exactly one of all, tags, skills')
    const now = Date.now()
    const expiresAt = typeof input?.expiresAt === 'string' ? Date.parse(input.expiresAt) : now + 90 * 24 * HOUR
    if (Number.isNaN(expiresAt) || expiresAt <= now || expiresAt > now + 366 * 24 * HOUR) return invalid('expiresAt', 'expiry must be within 365 days')
    const feed = { id: `F${100 + state.nextId++}`, label, selector, createdBy: person(ME_SUB), createdBySub: ME_SUB, createdAt: iso(now), expiresAt: iso(expiresAt), revokedAt: null, lastUsedAt: null, requests: 0, state: 'active' as const }
    state.feeds.push(feed)
    log('feed_created', null, null, label)
    const { createdBySub: _creator, ...view } = feed
    return Response.json({ feed: view, url: `${state.workspace.relayUrl}/${randomBytes(32).toString('base64url')}` }, { status: 201 })
  }
  if (rest.length === 1 && method === 'DELETE') {
    const feed = state.feeds.find((candidate) => candidate.id === rest[0])
    if (!feed || !(isAdmin() || feed.createdBySub === ME_SUB)) return notFound('feed')
    if (feed.state === 'active') {
      feed.revokedAt = iso(Date.now())
      feed.state = 'revoked'
      log('feed_revoked', null, null, feed.label)
    }
    return new Response(null, { status: 204 })
  }
  return notFound()
}

async function agentRoutes(request: Request, url: URL, rest: string[]): Promise<Response> {
  const method = request.method
  if (rest.length === 0 && method === 'GET') {
    const includeDisabled = url.searchParams.get('includeDisabled') === 'true'
    return Response.json({ items: state.agents.filter((agent) => includeDisabled || !agent.disabled) })
  }
  if (!isAdmin()) return forbidden()
  if (rest.length === 0 && method === 'POST') {
    const input = await body(request)
    const handle = typeof input?.handle === 'string' ? input.handle : ''
    if (!/^[a-z][a-z0-9-]{1,30}$/.test(handle)) return invalid('handle', 'handle must match ^[a-z][a-z0-9-]{1,30}$')
    if (state.agents.some((agent) => agent.handle === handle)) return fail(409, 'conflict', 'handle is taken')
    const name = typeof input?.name === 'string' ? input.name.trim() : ''
    if (!name) return invalid('name', 'name is required')
    const ownerSub = typeof input?.ownerSub === 'string' ? input.ownerSub : ''
    if (!state.people.has(ownerSub)) return invalid('ownerSub', 'unknown person')
    const now = iso(Date.now())
    const agent: Agent = { id: `A${100 + state.nextId++}`, handle, name, description: typeof input?.description === 'string' ? input.description : '', owner: person(ownerSub), disabled: false, registeredByKey: null, publishedSkills: 0, lastSeenAt: null, createdAt: now, updatedAt: now }
    state.agents.push(agent)
    log('agent_registered', null, null, name)
    return Response.json(agent, { status: 201 })
  }
  if (rest.length === 1 && method === 'PATCH') {
    const agent = state.agents.find((candidate) => candidate.id === rest[0])
    if (!agent) return notFound('agent')
    const input = await body(request)
    if (typeof input?.ownerSub === 'string') {
      if (!state.people.has(input.ownerSub) || input.ownerSub === 'system') return invalid('ownerSub', 'unknown person')
      agent.owner = person(input.ownerSub)
      agent.registeredByKey = null
    }
    if (typeof input?.name === 'string' && input.name.trim()) agent.name = input.name.trim()
    if (typeof input?.description === 'string') agent.description = input.description
    if (typeof input?.disabled === 'boolean' && input.disabled !== agent.disabled) {
      agent.disabled = input.disabled
      log(input.disabled ? 'agent_disabled' : 'agent_enabled', null, null, agent.name)
    }
    agent.updatedAt = iso(Date.now())
    return Response.json(agent)
  }
  return notFound()
}

/** The `/api/skill-hub/v1/*` routes; `undefined` for any other path. */
export async function skillHubRoutes(request: Request, url: URL): Promise<Response | undefined> {
  if (!url.pathname.startsWith(`${BASE}/`)) return undefined
  const parts = url.pathname.slice(BASE.length + 1).split('/')
  const [head, ...rest] = parts
  const method = request.method
  const route = `${method} ${head}`
  if (route === 'POST __mock') {
    state = seed()
    return new Response(null, { status: 204 })
  }
  if (route === 'GET me') return Response.json(me())
  if (head === 'workspace' && rest.length === 0) {
    if (method === 'GET') return Response.json(state.workspace)
    if (method === 'PATCH') {
      if (!isAdmin()) return forbidden()
      const input = await body(request)
      const name = input?.name
      if (name !== undefined && (typeof name !== 'string' || !name.trim() || Array.from(name).length > 80)) return invalid('name', 'name must be 1..80 characters')
      if (input?.agentPublish !== undefined && input.agentPublish !== 'review' && input.agentPublish !== 'direct') return invalid('agentPublish', 'agentPublish must be review or direct')
      if (input?.feeds !== undefined && input.feeds !== 'enabled' && input.feeds !== 'disabled') return invalid('feeds', 'feeds must be enabled or disabled')
      state.workspace = {
        ...state.workspace,
        ...(typeof name === 'string' ? { name: name.trim() } : {}),
        ...(input?.agentPublish === 'review' || input?.agentPublish === 'direct' ? { agentPublish: input.agentPublish } : {}),
        ...(input?.feeds === 'enabled' || input?.feeds === 'disabled' ? { feeds: input.feeds } : {}),
      }
      log('workspace_settings', null, null)
      return Response.json(state.workspace)
    }
  }
  if (route === 'GET skills' && rest.length === 0) return listSkills(url)
  if (head === 'skills' && rest[0]) return skillRoutes(request, url, decodeURIComponent(rest[0]), rest.slice(1))
  if (route === 'GET review-queue') {
    const items = [...state.skills.values()]
      .filter((skill) => skill.status !== 'archived')
      .flatMap((skill) => skill.versions.filter((version) => version.review.state === 'pending'))
      .sort((a, b) => a.publishedAt.localeCompare(b.publishedAt))
      .map((version) => versionView(version, false))
    return page(items, url)
  }
  if (route === 'GET tags') {
    const counts = new Map<string, number>()
    for (const skill of state.skills.values()) {
      if (skill.status === 'archived') continue
      for (const tag of stableOf(skill)?.tags ?? []) counts.set(tag, (counts.get(tag) ?? 0) + 1)
    }
    return Response.json({ items: [...counts].map(([tag, skills]) => ({ tag, skills })).sort((a, b) => b.skills - a.skills || a.tag.localeCompare(b.tag)) })
  }
  if (head === 'agents') return agentRoutes(request, url, rest)
  if (route === 'GET people') {
    const q = url.searchParams.get('q')?.trim().toLowerCase() ?? ''
    const items = [...state.people.keys()]
      .filter((sub) => sub !== 'system')
      .map(person)
      .filter((entry) => !q || `${entry.name} ${entry.sub}`.toLowerCase().includes(q))
      .slice(0, 50)
    return Response.json({ items })
  }
  if (head === 'feeds') return feedRoutes(request, rest)
  if (route === 'GET activity') {
    const skill = url.searchParams.get('skill')
    return page(
      state.activity.filter((entry) => !skill || entry.skill === skill).map((entry) => ({ ...entry, actor: person(entry.actor.sub) })),
      url
    )
  }
  if (route === 'GET setup')
    return Response.json({ projectId: MOCK_PROJECT_ID, publicUrl: PUBLIC_URL, accessUrl: 'https://api.appthrust.ink', relayUrl: state.workspace.relayUrl, accessKeySpace: 'skill-hub', scopes: ['skills:read', 'skills:publish'], bootstrapUrl: `${PUBLIC_URL}/agent-guide` })
  return fail(404, 'not_found', `no mock for ${method} ${url.pathname}`)
}

state = seed()
