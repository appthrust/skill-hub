// `/activity`: what happened in the hub, newest first: what (Published
// k8s-debug r3), its detail (a note, a reason, a feed label), who and when.
// `?skill=` narrows it to one skill.
import { useInfiniteQuery } from '@tanstack/react-query'
import { Activity as ActivityIcon, Archive, Bot, CircleCheck, CircleOff, CircleSlash, Power, PowerOff, Rss, Settings, Undo2, Upload, Users, X } from 'lucide-react'
import type { ReactNode } from 'react'
import { activityQuery } from '../../api/queries'
import type { Activity, ActivityKind } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { paths } from '../../routes/paths'
import { Button, cn, EmptyState, formatDateTime, formatRelative, HrefLink, LoadFailed, Loading, PageHeader, useDocumentTitle } from '../../ui'
import { ActorLine } from '../actors/actor'

const KIND: Record<ActivityKind, { icon: ReactNode; tone: string }> = {
  published: { icon: <Upload />, tone: 'bg-stone-100 text-stone-600' },
  approved: { icon: <CircleCheck />, tone: 'bg-accent-soft text-accent-strong' },
  rejected: { icon: <CircleSlash />, tone: 'bg-bad-soft text-bad-ink' },
  yanked: { icon: <Undo2 />, tone: 'bg-bad-soft text-bad-ink' },
  deprecated: { icon: <CircleOff />, tone: 'bg-busy-soft text-busy-ink' },
  reactivated: { icon: <CircleCheck />, tone: 'bg-stone-100 text-stone-600' },
  archived: { icon: <Archive />, tone: 'bg-stone-100 text-stone-600' },
  maintainers_changed: { icon: <Users />, tone: 'bg-stone-100 text-stone-600' },
  agent_registered: { icon: <Bot />, tone: 'bg-stone-800 text-white' },
  agent_disabled: { icon: <PowerOff />, tone: 'bg-bad-soft text-bad-ink' },
  agent_enabled: { icon: <Power />, tone: 'bg-stone-100 text-stone-600' },
  feed_created: { icon: <Rss />, tone: 'bg-busy-soft text-busy-ink' },
  feed_revoked: { icon: <Rss />, tone: 'bg-bad-soft text-bad-ink' },
  workspace_settings: { icon: <Settings />, tone: 'bg-stone-100 text-stone-600' },
}

export function ActivityPage({ skill }: { skill?: string }) {
  const { t } = useText()
  useDocumentTitle(t('skill-hub.activity.title'))
  const query = useInfiniteQuery(activityQuery({ skill }))
  const items = query.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader title={t('skill-hub.activity.title')} lead={t('skill-hub.activity.lead')}>
        {skill ? (
          <p className="flex flex-wrap items-center gap-2 text-sm text-stone-600">
            {t('skill-hub.activity.onlySkill')}
            <HrefLink href={paths.skill(skill)} className="font-mono font-medium text-accent-strong hover:underline">
              {skill}
            </HrefLink>
            <HrefLink href={paths.activity()} className="inline-flex h-8 items-center gap-1 rounded-md px-2 text-xs text-stone-500 hover:bg-stone-100 hover:text-stone-800 [&_svg]:size-3.5">
              <X aria-hidden />
              {t('skill-hub.activity.showAll')}
            </HrefLink>
          </p>
        ) : null}
      </PageHeader>
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <LoadFailed error={query.error} onRetry={() => void query.refetch()} />
      ) : items.length === 0 ? (
        <EmptyState icon={<ActivityIcon />} title={t('skill-hub.activity.empty')} />
      ) : (
        <>
          <ol className="space-y-0">
            {items.map((item) => (
              <ActivityRow key={item.id} item={item} />
            ))}
          </ol>
          {query.hasNextPage ? (
            <div className="mt-4 flex justify-center">
              <Button loading={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>
                {t('skill-hub.common.loadMore')}
              </Button>
            </div>
          ) : null}
        </>
      )}
    </div>
  )
}

function ActivityRow({ item }: { item: Activity }) {
  const { t, locale } = useText()
  const style = KIND[item.kind]
  const target = item.skill ? (
    <HrefLink href={item.revision !== null ? paths.version(item.skill, item.revision) : paths.skill(item.skill)} className="font-mono font-medium text-stone-900 hover:underline">
      {item.skill}
      {item.revision !== null ? ` r${item.revision}` : ''}
    </HrefLink>
  ) : null
  return (
    <li className="flex gap-3 border-b border-stone-100 py-3 last:border-b-0">
      <span aria-hidden className={cn('mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full [&_svg]:size-3.5', style.tone)}>
        {style.icon}
      </span>
      <div className="min-w-0 flex-1 text-sm">
        <p className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
          <span className="font-medium text-stone-800">{t(`skill-hub.activity.kind.${item.kind}`)}</span>
          {target}
        </p>
        {item.detail ? <p className="mt-0.5 text-[13px] whitespace-pre-wrap text-stone-600">{item.detail}</p> : null}
        <p className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-stone-500">
          <ActorLine person={item.actor} owner={false} />
          <time dateTime={item.at} title={formatDateTime(item.at, locale)}>
            {formatRelative(item.at, locale)}
          </time>
        </p>
      </div>
    </li>
  )
}
