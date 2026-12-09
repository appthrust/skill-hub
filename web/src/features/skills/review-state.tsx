// The review state of a version as a badge, the same on every screen. Pending
// is amber (it waits for a person), rejected and yanked red, approved quiet.
import { CircleCheck, CircleSlash, Clock, Undo2 } from 'lucide-react'
import type { ReactNode } from 'react'
import type { ReviewState } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { Badge, type BadgeTone } from '../../ui'

const STATE: Record<ReviewState, { tone: BadgeTone; icon: ReactNode }> = {
  pending: { tone: 'busy', icon: <Clock /> },
  approved: { tone: 'accent', icon: <CircleCheck /> },
  rejected: { tone: 'bad', icon: <CircleSlash /> },
  yanked: { tone: 'bad', icon: <Undo2 /> },
}

export function ReviewBadge({ state }: { state: ReviewState }) {
  const { t } = useText()
  return (
    <Badge tone={STATE[state].tone} icon={STATE[state].icon}>
      {t(`skill-hub.review.state.${state}`)}
    </Badge>
  )
}

/** "r3": a revision as people read it. */
export function Rev({ revision, className }: { revision: number; className?: string }) {
  return <span className={className ?? 'font-mono tabular-nums'}>r{revision}</span>
}
