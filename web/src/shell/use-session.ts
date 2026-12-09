import { useSuspenseQuery } from '@tanstack/react-query'
import { can, meQuery, workspaceQuery } from '../api/queries'

/**
 * The signed-in caller with what it may do (`GET /me` permissions) and the
 * workspace. The root route loads both before any page renders, so this never
 * suspends there; the live queries keep the shell current.
 */
export function useSession() {
  const me = useSuspenseQuery(meQuery).data
  const workspace = useSuspenseQuery(workspaceQuery).data
  return {
    me,
    workspace,
    canPublish: can(me, 'skills:publish'),
    canReview: can(me, 'skills:review'),
    isAdmin: can(me, 'skills:admin'),
    /** Feeds and setup are person routes (API.md); keys never reach this SPA, but the shape allows it. */
    isPerson: me.kind === 'person',
  }
}
