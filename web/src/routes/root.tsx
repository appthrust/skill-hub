import { useQueryErrorResetBoundary, type QueryClient } from '@tanstack/react-query'
import { createRootRouteWithContext, notFound, Outlet, useRouter, type ErrorComponentProps } from '@tanstack/react-router'
import { FileQuestion } from 'lucide-react'
import { useEffect } from 'react'
import { meQuery, reviewCountQuery, workspaceQuery } from '../api/queries'
import { isSkillHubError } from '../api/skill-hub'
import { useText } from '../i18n'
import { Shell } from '../shell/shell'
import { EmptyState, LinkButton, Loading, LoadFailed, useDocumentTitle } from '../ui'
import { paths } from './paths'

export type RouterContext = { queryClient: QueryClient }

/** Loader helper: an unknown skill or version renders the not-found page instead of an error. */
export function notFoundOn404(error: unknown): never {
  if (isSkillHubError(error, 'not_found')) throw notFound()
  throw error
}

export function NotFound() {
  const { t } = useText()
  useDocumentTitle(t('skill-hub.notFound.title'))
  return (
    <div className="mx-auto max-w-md px-4 py-12">
      <EmptyState
        icon={<FileQuestion />}
        heading="h1"
        title={t('skill-hub.notFound.title')}
        body={t('skill-hub.notFound.body')}
        action={
          <LinkButton href={paths.home} tone="primary">
            {t('skill-hub.notFound.home')}
          </LinkButton>
        }
      />
    </div>
  )
}

/** In-page load failure (inside the shell). Retry re-runs the loaders and resets failed suspense queries. */
export function RouteError({ error }: ErrorComponentProps) {
  const router = useRouter()
  const queryErrorResetBoundary = useQueryErrorResetBoundary()
  useEffect(() => queryErrorResetBoundary.reset(), [queryErrorResetBoundary])
  if (isSkillHubError(error, 'not_found')) return <NotFound />
  return (
    <div className="mx-auto max-w-xl px-4 py-8">
      <LoadFailed error={error} onRetry={() => void router.invalidate()} />
    </div>
  )
}

export function RoutePending() {
  return <Loading className="px-6" />
}

/** The caller could not be loaded: there is no shell yet. */
function RootError(props: ErrorComponentProps) {
  const { t } = useText()
  useDocumentTitle(t('skill-hub.common.loadFailed'))
  return (
    <div className="mx-auto max-w-xl px-6 py-16">
      <RouteError {...props} />
    </div>
  )
}

function RootPending() {
  return (
    <div className="mx-auto flex max-w-xl justify-center px-6 py-24">
      <Loading />
    </div>
  )
}

export const rootRoute = createRootRouteWithContext<RouterContext>()({
  // `GET /me` first (it proves the session and carries the permissions), then
  // the workspace every screen reads. The review count is prefetched, not
  // required: a failing queue leaves the navigation without its badge.
  beforeLoad: async ({ context }) => {
    await context.queryClient.ensureQueryData(meQuery)
    await Promise.all([context.queryClient.ensureQueryData(workspaceQuery), context.queryClient.prefetchQuery(reviewCountQuery)])
  },
  component: () => (
    <Shell>
      <Outlet />
    </Shell>
  ),
  errorComponent: RootError,
  pendingComponent: RootPending,
  notFoundComponent: NotFound,
})
