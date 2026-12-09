// `/`: every skill as one scannable row (name, one-line description, tags,
// who publishes it, stable revision, fetches in 30 days, worked / failed),
// searchable and filterable by tag, publisher kind, "needs review" and status,
// sortable. The state lives in the URL so a filtered list can be shared.
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Clock, Download, Library, Plug, Search, SearchX, ThumbsDown, ThumbsUp } from 'lucide-react'
import { useEffect, useId, useState } from 'react'
import { skillsQuery, tagsQuery } from '../../api/queries'
import type { Skill } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { channelOf, hasFilters, listParams, PUBLISHER_KINDS, publisherOf, SKILL_SORTS, STATUS_FILTERS, withSearch, type ListSearch } from '../../model/skills'
import { paths } from '../../routes/paths'
import { SEARCH_INPUT_ID } from '../../shell/shell'
import { useSession } from '../../shell/use-session'
import { Badge, Button, cn, controlClasses, EmptyState, HrefLink, LinkButton, LoadFailed, Loading, PageHeader, SelectInput, useDocumentTitle } from '../../ui'
import { ActorLine } from '../actors/actor'
import { Rev } from './review-state'

const SEARCH_DEBOUNCE_MS = 250

export function SkillsPage({ search }: { search: ListSearch }) {
  const { t } = useText()
  const navigate = useNavigate()
  useDocumentTitle(t('skill-hub.skills.title'))
  const query = useInfiniteQuery(skillsQuery(listParams(search)))
  const skills = query.data?.pages.flatMap((page) => page.items) ?? []
  const more = query.hasNextPage
  const go = (next: ListSearch) => void navigate({ to: '/', search: next, replace: true })

  return (
    <div className="mx-auto max-w-5xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader
        title={t('skill-hub.skills.title')}
        lead={t('skill-hub.skills.lead')}
        actions={
          <LinkButton href={paths.setup()} icon={<Plug />}>
            {t('skill-hub.nav.setup')}
          </LinkButton>
        }
      />
      <Filters search={search} onChange={go} />
      <div className="mt-4">
        {query.isPending ? (
          <Loading />
        ) : query.isError ? (
          <LoadFailed error={query.error} onRetry={() => void query.refetch()} />
        ) : skills.length === 0 ? (
          hasFilters(search) ? (
            <EmptyState
              icon={<SearchX />}
              title={t('skill-hub.skills.noMatchTitle')}
              body={search.q ? t('skill-hub.skills.noMatchQuery', { q: search.q }) : t('skill-hub.skills.noMatchBody')}
              action={<Button onClick={() => go(search.sort ? { sort: search.sort } : {})}>{t('skill-hub.skills.clearFilters')}</Button>}
            />
          ) : (
            <EmptyState
              icon={<Library />}
              title={t('skill-hub.skills.emptyTitle')}
              body={t('skill-hub.skills.emptyBody')}
              action={
                <LinkButton href={paths.setup()} tone="primary" icon={<Plug />}>
                  {t('skill-hub.nav.setup')}
                </LinkButton>
              }
            />
          )
        ) : (
          <>
            <p className="mb-2 text-xs text-stone-500" aria-live="polite">
              {t('skill-hub.skills.count', { count: more ? `${skills.length}+` : skills.length })}
            </p>
            <ul className="divide-y divide-stone-100 rounded-lg border border-line bg-white">
              {skills.map((skill) => (
                <SkillRow key={skill.name} skill={skill} search={search} onTag={(tag) => go(withSearch(search, 'tag', tag))} />
              ))}
            </ul>
            {more ? (
              <div className="mt-4 flex justify-center">
                <Button loading={query.isFetchingNextPage} onClick={() => void query.fetchNextPage()}>
                  {t('skill-hub.common.loadMore')}
                </Button>
              </div>
            ) : null}
          </>
        )}
      </div>
    </div>
  )
}

function Filters({ search, onChange }: { search: ListSearch; onChange: (next: ListSearch) => void }) {
  const { t } = useText()
  const { isAdmin } = useSession()
  const tags = useQuery(tagsQuery).data ?? []
  const [text, setText] = useState(search.q ?? '')
  const ids = { tag: useId(), publisher: useId(), status: useId(), sort: useId() }
  // Follow the URL when it changes from outside (back/forward, "clear filters").
  useEffect(() => setText(search.q ?? ''), [search.q])
  useEffect(() => {
    if (text === (search.q ?? '')) return
    const timer = setTimeout(() => onChange(withSearch(search, 'q', text)), SEARCH_DEBOUNCE_MS)
    return () => clearTimeout(timer)
  }, [text, search, onChange])
  const statuses = STATUS_FILTERS.filter((status) => status !== 'archived' || isAdmin)
  // A tag in the URL that no stable skill carries any more still shows as selected.
  const tagOptions = search.tag && !tags.some((entry) => entry.tag === search.tag) ? [...tags, { tag: search.tag, skills: 0 }] : tags
  const label = 'sr-only'
  return (
    <div role="search" className="space-y-2.5">
      <div className="relative">
        <Search aria-hidden className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-stone-400" />
        <label htmlFor={SEARCH_INPUT_ID} className="sr-only">
          {t('skill-hub.skills.search')}
        </label>
        <input
          id={SEARCH_INPUT_ID}
          type="search"
          value={text}
          onChange={(event) => setText(event.target.value)}
          placeholder={t('skill-hub.skills.searchPlaceholder')}
          autoComplete="off"
          spellCheck={false}
          className={cn(controlClasses, 'h-11 w-full pl-9 text-[15px] md:h-10 md:text-sm')}
        />
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <label htmlFor={ids.tag} className={label}>
          {t('skill-hub.skills.filterTag')}
        </label>
        <SelectInput id={ids.tag} value={search.tag ?? ''} onChange={(event) => onChange(withSearch(search, 'tag', event.target.value || undefined))} className="w-auto min-w-36 flex-1 sm:flex-none">
          <option value="">{t('skill-hub.skills.allTags')}</option>
          {tagOptions.map((entry) => (
            <option key={entry.tag} value={entry.tag}>
              {t('skill-hub.skills.tagOption', { tag: entry.tag, count: entry.skills })}
            </option>
          ))}
        </SelectInput>
        <label htmlFor={ids.publisher} className={label}>
          {t('skill-hub.skills.filterPublisher')}
        </label>
        <SelectInput
          id={ids.publisher}
          value={search.publisher ?? ''}
          onChange={(event) => onChange(withSearch(search, 'publisher', PUBLISHER_KINDS.find((kind) => kind === event.target.value)))}
          className="w-auto min-w-36 flex-1 sm:flex-none"
        >
          <option value="">{t('skill-hub.skills.anyPublisher')}</option>
          {PUBLISHER_KINDS.map((kind) => (
            <option key={kind} value={kind}>
              {t(`skill-hub.skills.publisher.${kind}`)}
            </option>
          ))}
        </SelectInput>
        <label htmlFor={ids.status} className={label}>
          {t('skill-hub.skills.filterStatus')}
        </label>
        <SelectInput
          id={ids.status}
          value={search.status ?? 'all'}
          onChange={(event) => onChange(withSearch(search, 'status', STATUS_FILTERS.find((status) => status === event.target.value)))}
          className="w-auto min-w-36 flex-1 sm:flex-none"
        >
          {statuses.map((status) => (
            <option key={status} value={status}>
              {t(`skill-hub.skills.status.${status}`)}
            </option>
          ))}
        </SelectInput>
        <button
          type="button"
          aria-pressed={search.review === 'pending'}
          onClick={() => onChange(withSearch(search, 'review', search.review ? undefined : 'pending'))}
          className={cn(
            'inline-flex h-10 items-center gap-1.5 rounded-md border px-3 text-sm shadow-xs transition-colors md:h-9 [&_svg]:size-4',
            search.review ? 'border-amber-300 bg-busy-soft font-medium text-busy-ink' : 'border-stone-300 bg-white text-stone-700 hover:border-stone-400'
          )}
        >
          <Clock aria-hidden />
          {t('skill-hub.skills.needsReview')}
        </button>
        <div className="flex items-center gap-2 sm:ml-auto">
          <label htmlFor={ids.sort} className="text-xs whitespace-nowrap text-stone-500">
            {t('skill-hub.skills.sort')}
          </label>
          <SelectInput id={ids.sort} value={search.sort ?? 'updated'} onChange={(event) => onChange(withSearch(search, 'sort', SKILL_SORTS.find((sort) => sort === event.target.value)))} className="w-auto">
            {SKILL_SORTS.map((sort) => (
              <option key={sort} value={sort}>
                {t(`skill-hub.skills.sortBy.${sort}`)}
              </option>
            ))}
          </SelectInput>
        </div>
      </div>
    </div>
  )
}

function SkillRow({ skill, search, onTag }: { skill: Skill; search: ListSearch; onTag: (tag: string) => void }) {
  const { t, locale } = useText()
  const publisher = publisherOf(skill)
  const channel = channelOf(skill)
  const number = new Intl.NumberFormat(locale)
  return (
    <li className="relative px-4 py-3.5 transition-colors hover:bg-stone-50/70 sm:px-5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:gap-6">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <HrefLink
              href={paths.skill(skill.name)}
              className="text-[15px] font-semibold break-all text-stone-900 after:absolute after:inset-0 after:content-[''] hover:underline focus-visible:outline-offset-4"
            >
              {skill.name}
            </HrefLink>
            {skill.status === 'deprecated' ? <Badge>{t('skill-hub.skill.status.deprecated')}</Badge> : null}
            {skill.status === 'archived' ? <Badge>{t('skill-hub.skill.status.archived')}</Badge> : null}
            {skill.pendingCount > 0 ? (
              <Badge tone="busy" icon={<Clock />}>
                {t('skill-hub.skills.pending', { count: skill.pendingCount })}
              </Badge>
            ) : null}
            {channel === 'pendingOnly' || channel === 'none' ? <Badge tone="bad">{t('skill-hub.skills.notDelivered')}</Badge> : null}
          </div>
          <p className="mt-0.5 line-clamp-2 text-[13px] leading-relaxed text-stone-600 sm:line-clamp-1" title={skill.description}>
            {skill.description || t('skill-hub.skills.noDescription')}
          </p>
          <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1.5">
            {skill.tags.length > 0 ? (
              <ul className="relative z-10 flex flex-wrap gap-1" aria-label={t('skill-hub.skills.tags')}>
                {skill.tags.map((tag) => (
                  <li key={tag}>
                    <button
                      type="button"
                      onClick={() => onTag(tag)}
                      aria-pressed={search.tag === tag}
                      title={t('skill-hub.skills.filterByTag', { tag })}
                      className={cn(
                        'inline-flex h-7 items-center rounded-md px-1.5 font-mono text-[11px] ring-1 ring-inset md:h-6',
                        search.tag === tag ? 'bg-accent-soft text-accent-strong ring-accent-line' : 'bg-stone-50 text-stone-600 ring-stone-200 hover:bg-stone-100'
                      )}
                    >
                      #{tag}
                    </button>
                  </li>
                ))}
              </ul>
            ) : null}
            {publisher ? <ActorLine person={publisher} className="text-xs" /> : null}
          </div>
        </div>
        <dl className="grid shrink-0 grid-cols-3 gap-x-4 text-xs text-stone-500 sm:w-64 sm:text-right">
          <div>
            <dt className="text-[11px] text-stone-400">{t('skill-hub.skills.stable')}</dt>
            <dd className="mt-0.5 font-medium text-stone-800">{skill.stable ? <Rev revision={skill.stable.revision} /> : '—'}</dd>
          </div>
          <div>
            <dt className="text-[11px] text-stone-400">{t('skill-hub.skills.fetches')}</dt>
            <dd className="mt-0.5 inline-flex items-center gap-1 font-medium text-stone-800 tabular-nums sm:justify-end">
              <Download aria-hidden className="size-3.5 text-stone-400" />
              {number.format(skill.stats.fetches30d)}
            </dd>
          </div>
          <div>
            <dt className="text-[11px] text-stone-400">{t('skill-hub.skills.outcomes')}</dt>
            <dd className="mt-0.5 inline-flex items-center gap-2 tabular-nums sm:justify-end">
              <span className="inline-flex items-center gap-0.5 text-accent-strong" title={t('skill-hub.feedback.workedCount', { count: skill.stats.worked })}>
                <ThumbsUp aria-hidden className="size-3.5" />
                <span className="sr-only">{t('skill-hub.feedback.workedCount', { count: skill.stats.worked })}</span>
                <span aria-hidden>{skill.stats.worked}</span>
              </span>
              <span className={cn('inline-flex items-center gap-0.5', skill.stats.failed > 0 ? 'text-bad-ink' : 'text-stone-400')} title={t('skill-hub.feedback.failedCount', { count: skill.stats.failed })}>
                <ThumbsDown aria-hidden className="size-3.5" />
                <span className="sr-only">{t('skill-hub.feedback.failedCount', { count: skill.stats.failed })}</span>
                <span aria-hidden>{skill.stats.failed}</span>
              </span>
            </dd>
          </div>
        </dl>
      </div>
    </li>
  )
}
