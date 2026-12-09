// `/review`: versions waiting for a person, oldest first. Nothing here
// reaches an agent until someone approves it on the version page.
import { useInfiniteQuery } from '@tanstack/react-query'
import { ClipboardCheck, Clock } from 'lucide-react'
import { reviewQueueQuery } from '../../api/queries'
import type { Version } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { firstLine, formatBytes } from '../../model/skills'
import { paths } from '../../routes/paths'
import { Button, EmptyState, formatDateTime, formatRelative, HrefLink, LinkButton, LoadFailed, Loading, PageHeader, useDocumentTitle } from '../../ui'
import { ActorLine } from '../actors/actor'
import { ReviewBadge, Rev } from '../skills/review-state'

export function ReviewQueuePage() {
  const { t } = useText()
  useDocumentTitle(t('skill-hub.queue.title'))
  const query = useInfiniteQuery(reviewQueueQuery)
  const versions = query.data?.pages.flatMap((page) => page.items) ?? []
  return (
    <div className="mx-auto max-w-4xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader title={t('skill-hub.queue.title')} lead={t('skill-hub.queue.lead')} />
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <LoadFailed error={query.error} onRetry={() => void query.refetch()} />
      ) : versions.length === 0 ? (
        <EmptyState
          icon={<ClipboardCheck />}
          title={t('skill-hub.queue.emptyTitle')}
          body={t('skill-hub.queue.emptyBody')}
          action={<LinkButton href={paths.home}>{t('skill-hub.queue.browse')}</LinkButton>}
        />
      ) : (
        <>
          <ol className="divide-y divide-stone-100 rounded-lg border border-line bg-white">
            {versions.map((version) => (
              <QueueRow key={version.id} version={version} />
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

function QueueRow({ version }: { version: Version }) {
  const { t, locale } = useText()
  return (
    <li className="relative px-4 py-3.5 hover:bg-stone-50/70 sm:px-5">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:gap-6">
        <div className="min-w-0 flex-1">
          <p className="flex flex-wrap items-center gap-2">
            <HrefLink href={paths.version(version.skill, version.revision)} className="text-[15px] font-semibold break-all text-stone-900 after:absolute after:inset-0 after:content-[''] hover:underline">
              {version.skill} <Rev revision={version.revision} className="font-mono text-stone-500" />
            </HrefLink>
            <ReviewBadge state={version.review.state} />
            {version.parent === null ? <span className="text-xs text-stone-500">{t('skill-hub.queue.newSkill')}</span> : null}
          </p>
          <p className="mt-1 line-clamp-2 text-[13px] text-stone-700">{version.note ? firstLine(version.note) : version.description}</p>
          <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-stone-500">
            <ActorLine person={version.publisher} />
            <span>{t('skill-hub.version.fileCount', { count: version.fileCount, size: formatBytes(version.size, locale) })}</span>
          </div>
        </div>
        <p className="inline-flex shrink-0 items-center gap-1.5 text-xs font-medium text-busy-ink [&_svg]:size-3.5">
          <Clock aria-hidden />
          <time dateTime={version.publishedAt} title={formatDateTime(version.publishedAt, locale)}>
            {t('skill-hub.queue.waiting', { time: formatRelative(version.publishedAt, locale) })}
          </time>
        </p>
      </div>
    </li>
  )
}
