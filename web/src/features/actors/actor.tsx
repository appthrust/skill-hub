// How an actor reads everywhere: avatar, name, and for an agent a dark
// "Agent" badge plus the person who owns it; for a feed a "Feed" badge.
// A version published by an agent must never look like a person's.
import { Bot, Rss } from 'lucide-react'
import type { Person } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { Avatar, Badge, cn } from '../../ui'

export function KindBadge({ person }: { person: Pick<Person, 'kind'> }) {
  const { t } = useText()
  if (person.kind === 'agent')
    return (
      <Badge tone="dark" icon={<Bot />}>
        {t('skill-hub.actor.agent')}
      </Badge>
    )
  if (person.kind === 'feed')
    return (
      <Badge tone="busy" icon={<Rss />}>
        {t('skill-hub.actor.feed')}
      </Badge>
    )
  return null
}

/** One line: avatar, name, kind badge; `owner` adds the agent's owner after it (inline) or below it (`stacked`). */
export function ActorLine({ person, owner = true, stacked = false, size = 'xs', className }: { person: Person; owner?: boolean; stacked?: boolean; size?: 'xs' | 'sm' | 'md'; className?: string }) {
  const { t } = useText()
  const agentOwner = owner ? person.agent?.owner : undefined
  return (
    <span className={cn('inline-flex min-w-0 max-w-full items-center gap-1.5', className)}>
      <Avatar person={person} size={size} />
      <span className={cn('min-w-0', stacked ? 'flex flex-col' : 'inline-flex flex-wrap items-center gap-x-1.5 gap-y-0.5')}>
        <span className="inline-flex min-w-0 items-center gap-1.5">
          <span className="truncate font-medium text-stone-800">{person.name}</span>
          <KindBadge person={person} />
        </span>
        {agentOwner ? <span className="truncate text-xs text-stone-500">{t('skill-hub.actor.ownedBy', { name: agentOwner.name })}</span> : null}
      </span>
    </span>
  )
}
