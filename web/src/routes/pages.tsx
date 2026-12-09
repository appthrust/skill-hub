// Page routes. List-like state (filters, the open file, the compared revision,
// the setup tab) lives in the query string.
import { createRoute } from '@tanstack/react-router'
import { setupQuery, skillQuery, versionQuery } from '../api/queries'
import { ActivityPage } from '../features/activity/activity-page'
import { AgentsPage } from '../features/agents/agents-page'
import { FeedsPage } from '../features/feeds/feeds-page'
import { ReviewQueuePage } from '../features/review/review-queue'
import { validateVersionSearch, VersionPage } from '../features/review/version-page'
import { SettingsPage } from '../features/settings/settings-page'
import { SetupPage, validateSetupSearch } from '../features/setup/setup-page'
import { SkillPage, validateSkillSearch } from '../features/skills/skill-page'
import { SkillsPage } from '../features/skills/skills-page'
import { validateListSearch } from '../model/skills'
import { notFoundOn404, rootRoute } from './root'

const skillsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  validateSearch: validateListSearch,
  component: function SkillsRoute() {
    return <SkillsPage search={skillsRoute.useSearch()} />
  },
})

const skillRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/skills/$name',
  validateSearch: validateSkillSearch,
  loader: ({ context, params }) => context.queryClient.ensureQueryData(skillQuery(params.name)).catch(notFoundOn404),
  component: function SkillRoute() {
    const { name } = skillRoute.useParams()
    // Remount per skill so the selected file and open dialogs never leak between skills.
    return <SkillPage key={name} name={name} search={skillRoute.useSearch()} />
  },
})

/** A revision in the URL is a positive integer; anything else is not a page. */
function revisionParam(raw: string): number {
  const revision = Number(raw)
  return Number.isInteger(revision) && revision > 0 ? revision : 0
}

const versionRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/skills/$name/versions/$rev',
  validateSearch: validateVersionSearch,
  loader: ({ context, params }) => context.queryClient.ensureQueryData(versionQuery(params.name, revisionParam(params.rev))).catch(notFoundOn404),
  component: function VersionRoute() {
    const { name, rev } = versionRoute.useParams()
    return <VersionPage key={`${name}:${rev}`} name={name} revision={revisionParam(rev)} search={versionRoute.useSearch()} />
  },
})

const reviewRoute = createRoute({ getParentRoute: () => rootRoute, path: '/review', component: ReviewQueuePage })
const agentsRoute = createRoute({ getParentRoute: () => rootRoute, path: '/agents', component: AgentsPage })

const activityRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/activity',
  validateSearch: (search: Record<string, unknown>): { skill?: string } => (typeof search.skill === 'string' && search.skill ? { skill: search.skill } : {}),
  component: function ActivityRoute() {
    return <ActivityPage skill={activityRoute.useSearch().skill} />
  },
})

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/setup',
  validateSearch: validateSetupSearch,
  loader: ({ context }) => context.queryClient.ensureQueryData(setupQuery),
  component: function SetupRoute() {
    return <SetupPage tab={setupRoute.useSearch().tab} />
  },
})

const feedsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/feeds',
  validateSearch: (search: Record<string, unknown>): { create?: '1' } => (search.create === '1' ? { create: '1' } : {}),
  component: function FeedsRoute() {
    return <FeedsPage create={feedsRoute.useSearch().create === '1'} />
  },
})

const settingsRoute = createRoute({ getParentRoute: () => rootRoute, path: '/settings', component: SettingsPage })

export const routeTree = rootRoute.addChildren([skillsRoute, skillRoute, versionRoute, reviewRoute, agentsRoute, activityRoute, setupRoute, feedsRoute, settingsRoute])
