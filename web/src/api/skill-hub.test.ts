import { beforeEach, describe, expect, test } from 'bun:test'
import { skillHubRoutes } from '../dev/mock-skill-hub'
import { retryQuery } from './queries'
import { createSkillHubApi, encodePath, fileUrl, isSkillHubError, skillSearch, SkillHubApiError } from './skill-hub'

type Call = { input: string; init: RequestInit }

/** The client wired to the in-repo mock, recording every request it sends. */
function mockApi() {
  const calls: Call[] = []
  const api = createSkillHubApi(
    async (input, init) => {
      calls.push({ input, init })
      const url = new URL(input, 'http://skill-hub.test')
      return (await skillHubRoutes(new Request(url, init), url)) ?? new Response(null, { status: 404 })
    },
    () => false
  )
  return { api, calls }
}

async function rejection(promise: Promise<unknown>): Promise<SkillHubApiError> {
  try {
    await promise
  } catch (error) {
    if (error instanceof SkillHubApiError) return error
    throw error
  }
  throw new Error('expected the call to fail')
}

beforeEach(async () => {
  const url = new URL('http://skill-hub.test/api/skill-hub/v1/__mock/reset')
  await skillHubRoutes(new Request(url, { method: 'POST' }), url)
})

describe('Skill Hub API client', () => {
  test('reads go to same-origin /api/skill-hub/v1 without a token; list filters travel as query parameters', async () => {
    const { api, calls } = mockApi()
    await api.me()
    const pending = await api.skills.list({ review: 'pending', publisher: 'agent', sort: 'name' })
    expect(pending.items.map((skill) => skill.name)).toEqual(['k8s-debug', 'pr-review'])
    const page = await api.skills.list({ limit: 3 })
    expect(page.items).toHaveLength(3)
    const next = await api.skills.list({ limit: 3, cursor: page.nextCursor })
    expect(next.items.map((skill) => skill.name)).not.toContain(page.items[0]?.name)
    expect(calls.map((call) => call.input)).toEqual([
      '/api/skill-hub/v1/me',
      '/api/skill-hub/v1/skills?publisher=agent&review=pending&sort=name',
      '/api/skill-hub/v1/skills?limit=3',
      `/api/skill-hub/v1/skills?cursor=${page.nextCursor}&limit=3`,
    ])
    for (const call of calls) {
      expect(call.init.credentials).toBe('same-origin')
      expect(new Headers(call.init.headers).has('Authorization')).toBe(false)
    }
    expect(skillSearch({ q: '  ', tag: '' })).toBe('')
  })

  test('search matches the SKILL.md body, not only the name', async () => {
    const { api } = mockApi()
    expect((await api.skills.list({ q: 'crashloopbackoff' })).items.map((skill) => skill.name)).toEqual(['k8s-debug'])
  })

  test('file paths keep their slashes and encode each segment', async () => {
    expect(encodePath('references/a b#1.md')).toBe('references/a%20b%231.md')
    expect(fileUrl('k8s-debug', 3, 'scripts/collect.sh')).toBe('/api/skill-hub/v1/skills/k8s-debug/versions/3/files/scripts/collect.sh')
    const { api } = mockApi()
    const script = await api.versions.file('k8s-debug', 3, 'scripts/collect.sh')
    expect(script.contentType).toStartWith('text/plain')
    expect(script.text).toContain('stern')
    const image = await api.versions.file('k8s-debug', 3, 'assets/flow.png')
    expect(image).toEqual({ contentType: 'image/png', text: null })
  })

  test('writes send JSON with an Idempotency-Key; a decided version answers 409 conflict', async () => {
    const { api, calls } = mockApi()
    const approved = await api.versions.review('k8s-debug', 3, { decision: 'approve', comment: 'ok' }, 'key-1')
    expect(approved.review).toMatchObject({ state: 'approved', comment: 'ok', by: { sub: 'dev-hina', kind: 'person' } })
    const headers = new Headers(calls.at(-1)?.init.headers)
    expect(headers.get('Content-Type')).toBe('application/json')
    expect(headers.get('Idempotency-Key')).toBe('key-1')
    expect(calls.at(-1)?.init.body).toBe(JSON.stringify({ decision: 'approve', comment: 'ok' }))
    expect((await api.skills.get('k8s-debug')).stable?.revision).toBe(3)
    const again = await rejection(api.versions.review('k8s-debug', 3, { decision: 'reject' }))
    expect(again).toMatchObject({ status: 409, code: 'conflict', transient: false })
    expect((await api.reviewQueue()).items.map((version) => `${version.skill}@${version.revision}`)).toEqual(['pr-review@1'])
  })

  test('errors keep code, message and the refused field; unanswered calls are transient and retried, answers are final', async () => {
    const { api } = mockApi()
    const invalid = await rejection(api.versions.yank('release-notes', 2, { reason: ' ' }))
    expect(invalid).toMatchObject({ status: 400, code: 'invalid_request', path: 'reason', transient: false })
    expect(isSkillHubError(await rejection(api.skills.get('nope')), 'not_found')).toBe(true)
    expect(retryQuery(0, invalid)).toBe(false)

    const offline = createSkillHubApi(() => Promise.reject(new Error('offline')), () => false)
    const unanswered = await rejection(offline.me())
    expect(unanswered).toMatchObject({ status: 0, code: 'unknown', transient: true })
    expect(retryQuery(0, unanswered)).toBe(true)
    const proxy = createSkillHubApi(async () => new Response('<html>bad gateway</html>', { status: 502 }), () => false)
    expect(await rejection(proxy.me())).toMatchObject({ status: 502, code: 'unknown', transient: true })
    const store = createSkillHubApi(async () => Response.json({ error: { code: 'skill_hub_store_unavailable', message: 'database unreachable' } }, { status: 503 }), () => false)
    expect(await rejection(store.me())).toMatchObject({ status: 503, code: 'skill_hub_store_unavailable', transient: false, message: 'database unreachable' })
  })

  test('a 401 hands over to sign-in once and never resolves; a second one within the window reaches the screen', async () => {
    let redirects = 0
    const api = createSkillHubApi(async () => Response.json({ error: { code: 'unauthenticated', message: '' } }, { status: 401 }), () => ++redirects === 1)
    let firstSettled = false
    void api.me().then(
      () => (firstSettled = true),
      () => (firstSettled = true)
    )
    // The second call runs the same chain after the first started, so the first would have settled by now if it ever did.
    expect(await rejection(api.me())).toMatchObject({ status: 401, code: 'unauthenticated' })
    expect(firstSettled).toBe(false)
    expect(redirects).toBe(2)
  })

  test('a feed is created once with its URL and revoked with 204; a list never carries the token', async () => {
    const { api } = mockApi()
    const created = await api.feeds.create({ label: 'ci-runner', selector: { all: false, tags: ['docs'], skills: [] } }, 'key-2')
    expect(created.url).toMatch(/^https:\/\/in\.appthrust\.ink\/pj-[0-9a-f]+\/feed\/[A-Za-z0-9_-]{40,}$/)
    expect(created.feed).toMatchObject({ label: 'ci-runner', state: 'active', requests: 0 })
    const listed = await api.feeds.list()
    expect(JSON.stringify(listed)).not.toContain(created.url.split('/').at(-1) ?? '')
    expect(await api.feeds.revoke(created.feed.id)).toBeUndefined()
    expect((await api.feeds.list()).find((feed) => feed.id === created.feed.id)?.state).toBe('revoked')
    const both = await rejection(api.feeds.create({ label: 'x', selector: { all: true, tags: ['docs'], skills: [] } }))
    expect(both).toMatchObject({ status: 400, path: 'selector' })
    await api.workspace.update({ feeds: 'disabled' })
    expect(await rejection(api.feeds.create({ label: 'x', selector: { all: true, tags: [], skills: [] } }))).toMatchObject({ status: 409, code: 'feeds_disabled' })
  })
})
