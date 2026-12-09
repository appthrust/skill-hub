// Dev-only API mock: `bun src/dev/mock-server.ts` (or `bun run mock`). Serves
// the Skill Hub contract (`/api/skill-hub/v1/*`, ./mock-skill-hub) and the app
// switcher's `GET /launcher` on one port; Vite proxies both here (vite.config.ts).
import { createMockLauncherHandler, mockLauncherEntries } from '@appthrust/app-launcher'
import { skillHubRoutes } from './mock-skill-hub'

const port = Number(process.env.SKILL_HUB_MOCK_PORT ?? 5246)
const launcher = createMockLauncherHandler(mockLauncherEntries('skill-hub'))

const server = Bun.serve({
  port,
  hostname: '127.0.0.1',
  async fetch(request) {
    const url = new URL(request.url)
    return (
      launcher(request) ??
      (await skillHubRoutes(request, url)) ??
      Response.json({ error: { code: 'not_found', message: `no mock for ${request.method} ${url.pathname}` } }, { status: 404 })
    )
  },
})

console.log(`skill-hub mock API on http://${server.hostname}:${server.port} (MOCK_ROLE=${process.env.MOCK_ROLE ?? 'Admin'}, MOCK_FEEDS=${process.env.MOCK_FEEDS ?? 'enabled'})`)
