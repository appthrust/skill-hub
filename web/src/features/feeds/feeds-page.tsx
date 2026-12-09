// `/feeds`: the caller's feeds (an Admin sees everyone's) with what each
// serves, until when, when it was last used and how often; create one (the
// URL is shown once) and revoke one. When an Admin turned feeds off, every
// feed URL stops working and nothing can be created.
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Plus, Rss, Settings } from 'lucide-react'
import { useState } from 'react'
import { feedsQuery, useFeedMutations } from '../../api/queries'
import { isSkillHubError, type Feed, type FeedState } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { selectorKind } from '../../model/setup'
import { paths } from '../../routes/paths'
import { useSession } from '../../shell/use-session'
import { Badge, Button, ConfirmDialog, EmptyState, formatDate, formatDateTime, formatRelative, LinkButton, LoadFailed, Loading, Notice, PageHeader, showToast, useDocumentTitle, type BadgeTone } from '../../ui'
import { ActorLine } from '../actors/actor'
import { CreateFeedDialog } from './feed-dialog'

const STATE_TONE: Record<FeedState, BadgeTone> = { active: 'accent', revoked: 'bad', expired: 'neutral' }

export function FeedsPage({ create }: { create: boolean }) {
  const { t } = useText()
  useDocumentTitle(t('skill-hub.feeds.title'))
  const navigate = useNavigate()
  const { workspace, isAdmin } = useSession()
  const query = useQuery(feedsQuery)
  const { revoke } = useFeedMutations()
  const [revoking, setRevoking] = useState<Feed | null>(null)
  // The workspace read may be older than an Admin's switch; the server's `feeds_disabled` answer wins.
  const disabled = workspace.feeds === 'disabled' || isSkillHubError(query.error, 'feeds_disabled')
  const setCreating = (open: boolean) => void navigate({ to: '/feeds', search: open ? { create: '1' } : {}, replace: true })
  const feeds = query.data ?? []
  return (
    <div className="mx-auto max-w-4xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader
        title={t('skill-hub.feeds.title')}
        lead={t('skill-hub.feeds.lead')}
        actions={
          <Button tone="primary" icon={<Plus />} disabled={disabled} onClick={() => setCreating(true)}>
            {t('skill-hub.feeds.create')}
          </Button>
        }
      />
      {disabled ? (
        <Notice
          tone="warning"
          title={t('skill-hub.feeds.disabledTitle')}
          className="mb-4"
          actions={
            isAdmin ? (
              <LinkButton size="sm" href={paths.settings} icon={<Settings />}>
                {t('skill-hub.feeds.openSettings')}
              </LinkButton>
            ) : undefined
          }
        >
          {t('skill-hub.feeds.disabledBody')}
        </Notice>
      ) : null}
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        disabled ? null : <LoadFailed error={query.error} onRetry={() => void query.refetch()} />
      ) : feeds.length === 0 ? (
        <EmptyState
          icon={<Rss />}
          title={t('skill-hub.feeds.emptyTitle')}
          body={t('skill-hub.feeds.emptyBody')}
          action={
            disabled ? undefined : (
              <Button tone="primary" icon={<Plus />} onClick={() => setCreating(true)}>
                {t('skill-hub.feeds.create')}
              </Button>
            )
          }
        />
      ) : (
        <ul className="divide-y divide-stone-100 rounded-lg border border-line bg-white">
          {feeds.map((feed) => (
            <FeedRow key={feed.id} feed={feed} onRevoke={() => (revoke.reset(), setRevoking(feed))} />
          ))}
        </ul>
      )}
      <CreateFeedDialog open={create && !disabled} onOpenChange={setCreating} />
      <ConfirmDialog
        open={revoking !== null}
        onOpenChange={(open) => !open && setRevoking(null)}
        title={t('skill-hub.feeds.revokeTitle', { label: revoking?.label ?? '' })}
        body={t('skill-hub.feeds.revokeBody')}
        confirmLabel={t('skill-hub.feeds.revoke')}
        tone="danger"
        pending={revoke.isPending}
        error={revoke.error}
        onConfirm={() =>
          revoking &&
          revoke.mutate(revoking.id, {
            onSuccess: () => {
              showToast({ tone: 'success', title: t('skill-hub.feeds.revokedToast', { label: revoking.label }) })
              setRevoking(null)
            },
          })
        }
      />
    </div>
  )
}

function FeedRow({ feed, onRevoke }: { feed: Feed; onRevoke: () => void }) {
  const { t, locale } = useText()
  const { me } = useSession()
  const kind = selectorKind(feed.selector)
  const selection =
    kind === 'all'
      ? t('skill-hub.feeds.kind.all')
      : kind === 'tags'
        ? t('skill-hub.feeds.selectionTags', { tags: feed.selector.tags.map((tag) => `#${tag}`).join(' ') })
        : t('skill-hub.feeds.selectionSkills', { skills: feed.selector.skills.join(', ') })
  const number = new Intl.NumberFormat(locale)
  return (
    <li className="px-4 py-3.5 sm:px-5">
      <div className="flex flex-wrap items-start gap-3">
        <div className="min-w-0 flex-1">
          <p className="flex flex-wrap items-center gap-2">
            <span className="text-sm font-semibold break-all text-stone-900">{feed.label}</span>
            <Badge tone={STATE_TONE[feed.state]}>{t(`skill-hub.feeds.state.${feed.state}`)}</Badge>
            {feed.createdBy.sub !== me.sub ? <ActorLine person={feed.createdBy} className="text-xs" /> : null}
          </p>
          <p className="mt-1 text-[13px] text-stone-700">{selection}</p>
          <dl className="mt-2 grid grid-cols-2 gap-x-4 gap-y-1.5 text-xs sm:grid-cols-4">
            <div>
              <dt className="text-stone-400">{feed.state === 'revoked' ? t('skill-hub.feeds.revokedAt') : t('skill-hub.feeds.expires')}</dt>
              <dd className="text-stone-700">
                {feed.state === 'revoked' && feed.revokedAt ? (
                  <time dateTime={feed.revokedAt} title={formatDateTime(feed.revokedAt, locale)}>
                    {formatDate(feed.revokedAt, locale)}
                  </time>
                ) : (
                  <time dateTime={feed.expiresAt} title={formatDateTime(feed.expiresAt, locale)}>
                    {formatDate(feed.expiresAt, locale)} <span className="text-stone-500">({formatRelative(feed.expiresAt, locale)})</span>
                  </time>
                )}
              </dd>
            </div>
            <div>
              <dt className="text-stone-400">{t('skill-hub.feeds.lastUsed')}</dt>
              <dd className="text-stone-700">
                {feed.lastUsedAt ? (
                  <time dateTime={feed.lastUsedAt} title={formatDateTime(feed.lastUsedAt, locale)}>
                    {formatRelative(feed.lastUsedAt, locale)}
                  </time>
                ) : (
                  t('skill-hub.feeds.neverUsed')
                )}
              </dd>
            </div>
            <div>
              <dt className="text-stone-400">{t('skill-hub.feeds.requests')}</dt>
              <dd className="text-stone-700 tabular-nums">{number.format(feed.requests)}</dd>
            </div>
            <div>
              <dt className="text-stone-400">{t('skill-hub.feeds.created')}</dt>
              <dd className="text-stone-700">
                <time dateTime={feed.createdAt} title={formatDateTime(feed.createdAt, locale)}>
                  {formatDate(feed.createdAt, locale)}
                </time>
              </dd>
            </div>
          </dl>
        </div>
        {feed.state === 'active' ? (
          <Button size="sm" tone="ghost" onClick={onRevoke} className="text-bad-ink hover:bg-bad-soft">
            {t('skill-hub.feeds.revoke')}
          </Button>
        ) : null}
      </div>
    </li>
  )
}
