// The skill page's side panels: the version history (each version links to
// its review page) and "who runs it" (who fetched which revision last, and
// whether that is the stable one).
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { fetchesQuery, versionsQuery } from '../../api/queries'
import type { Skill } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { fetchSummary, firstLine } from '../../model/skills'
import { paths } from '../../routes/paths'
import { Badge, Button, cn, formatDateTime, formatRelative, HrefLink, LoadFailed, Loading } from '../../ui'
import { ActorLine, KindBadge } from '../actors/actor'
import { ReviewBadge, Rev } from './review-state'

/** "Who runs it" shows this many rows before "Show all". */
const FETCH_ROWS = 6

export function VersionHistory({ skill, shown }: { skill: Skill; shown: number | null }) {
  const { t, locale } = useText()
  const query = useInfiniteQuery(versionsQuery(skill.name))
  if (query.isPending) return <Loading />
  if (query.isError) return <LoadFailed error={query.error} onRetry={() => void query.refetch()} />
  const versions = query.data.pages.flatMap((page) => page.items)
  return (
    <div>
      <ol className="divide-y divide-stone-100 rounded-lg border border-line bg-white">
        {versions.map((version) => (
          <li key={version.revision} className={cn('relative px-3 py-2.5 hover:bg-stone-50/70', version.revision === shown && 'bg-accent-soft/40')}>
            <div className="flex flex-wrap items-center gap-1.5">
              <HrefLink href={paths.version(skill.name, version.revision)} className="text-sm font-semibold text-stone-900 after:absolute after:inset-0 after:content-[''] hover:underline">
                <Rev revision={version.revision} />
              </HrefLink>
              <ReviewBadge state={version.review.state} />
              {version.revision === skill.stable?.revision ? <Badge tone="accent">{t('skill-hub.versions.stable')}</Badge> : null}
            </div>
            <p className="mt-1 flex flex-wrap items-center gap-x-1.5 text-xs text-stone-500">
              <span className="truncate">{version.publisher.name}</span>
              <KindBadge person={version.publisher} />
              <time dateTime={version.publishedAt} title={formatDateTime(version.publishedAt, locale)}>
                · {formatRelative(version.publishedAt, locale)}
              </time>
            </p>
            {version.note ? <p className="mt-1 line-clamp-2 text-xs text-stone-600">{firstLine(version.note)}</p> : null}
          </li>
        ))}
      </ol>
      {query.hasNextPage ? (
        <Button size="sm" tone="ghost" className="mt-2 w-full" loading={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>
          {t('skill-hub.common.loadMore')}
        </Button>
      ) : null}
    </div>
  )
}

export function WhoRunsIt({ skill }: { skill: Skill }) {
  const { t, locale } = useText()
  const query = useQuery(fetchesQuery(skill.name))
  const [all, setAll] = useState(false)
  if (query.isPending) return <Loading />
  if (query.isError) return <LoadFailed error={query.error} onRetry={() => void query.refetch()} />
  const rows = query.data
  if (rows.length === 0) return <p className="rounded-lg border border-dashed border-stone-300 px-3 py-5 text-center text-sm text-stone-500">{t('skill-hub.fetches.empty')}</p>
  const { current, behind } = fetchSummary(rows)
  const visible = all ? rows : rows.slice(0, FETCH_ROWS)
  return (
    <div>
      <p className="mb-2 flex flex-wrap gap-x-3 text-xs text-stone-600">
        <span>{t('skill-hub.fetches.current', { count: current })}</span>
        <span className={cn(behind > 0 && 'font-medium text-busy-ink')}>{t('skill-hub.fetches.behind', { count: behind })}</span>
      </p>
      <ul className="divide-y divide-stone-100 rounded-lg border border-line bg-white">
        {visible.map((row) => (
          <li key={row.actor.sub} className="px-3 py-2.5">
            <ActorLine person={row.actor} stacked className="text-[13px]" />
            <p className="mt-1 flex flex-wrap items-center gap-1.5 pl-6.5 text-xs text-stone-500">
              <Rev revision={row.revision} className="font-mono font-medium text-stone-800" />
              {row.current ? (
                <Badge tone="accent">{t('skill-hub.fetches.isCurrent')}</Badge>
              ) : (
                <Badge tone="busy" title={skill.stable ? t('skill-hub.fetches.stableIs', { revision: skill.stable.revision }) : undefined}>
                  {t('skill-hub.fetches.isBehind')}
                </Badge>
              )}
              <time dateTime={row.at} title={formatDateTime(row.at, locale)}>
                {formatRelative(row.at, locale)}
              </time>
            </p>
          </li>
        ))}
      </ul>
      {rows.length > FETCH_ROWS ? (
        <Button size="sm" tone="ghost" className="mt-2 w-full" aria-expanded={all} onClick={() => setAll((open) => !open)}>
          {all ? t('skill-hub.fetches.showFewer') : t('skill-hub.fetches.showAll', { count: rows.length })}
        </Button>
      ) : null}
    </div>
  )
}
