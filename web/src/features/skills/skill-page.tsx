// `/skills/$name`: what a person reads first is the rendered SKILL.md of the
// revision agents receive (stable; else the newest pending one, marked as
// such), then its files. Beside it: how to install, the version history and
// who runs which revision; below: feedback. `?rev=` shows another revision,
// `?file=` opens a file in the viewer.
import { useInfiniteQuery, useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Activity, CircleOff, Clock, Download, ThumbsDown, ThumbsUp, Users } from 'lucide-react'
import { useCallback, useMemo, type ReactNode } from 'react'
import { fileQuery, skillQuery, versionQuery, versionsQuery } from '../../api/queries'
import { fileUrl, type Skill } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { channelOf, initialFile, resolveSkillPath, shownRevision, splitFrontmatter } from '../../model/skills'
import { paths } from '../../routes/paths'
import { Badge, HrefLink, LinkButton, LoadFailed, Loading, Markdown, Notice, PageHeader, Section, useDocumentTitle, type UrlResolver } from '../../ui'
import { ActorLine } from '../actors/actor'
import { FeedbackSection } from './feedback'
import { FileBrowser } from './file-browser'
import { InstallPanel } from './install-panel'
import { ReviewBadge, Rev } from './review-state'
import { VersionHistory, WhoRunsIt } from './skill-side'
import { StatusActions } from './skill-status'

export type SkillSearch = { rev?: number; file?: string }

export function validateSkillSearch(raw: Record<string, unknown>): SkillSearch {
  const search: SkillSearch = {}
  const rev = Number(raw.rev)
  if (Number.isInteger(rev) && rev > 0) search.rev = rev
  if (typeof raw.file === 'string' && raw.file) search.file = raw.file
  return search
}

export function SkillPage({ name, search }: { name: string; search: SkillSearch }) {
  const { t } = useText()
  const skill = useSuspenseQuery(skillQuery(name)).data
  useDocumentTitle(skill.name)
  const revision = shownRevision(skill, search.rev)
  const versions = useInfiniteQuery(versionsQuery(name)).data?.pages.flatMap((page) => page.items) ?? []
  return (
    <div className="mx-auto max-w-6xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader
        breadcrumbs={[{ label: t('skill-hub.skills.title'), href: paths.home }]}
        title={
          <span className="flex flex-wrap items-center gap-2">
            <span className="break-all">{skill.name}</span>
            {skill.status !== 'active' ? <Badge icon={<CircleOff />}>{t(`skill-hub.skill.status.${skill.status}`)}</Badge> : null}
          </span>
        }
        lead={skill.description}
        actions={
          <>
            <LinkButton size="sm" tone="ghost" href={paths.activity(skill.name)} icon={<Activity />}>
              {t('skill-hub.skill.activity')}
            </LinkButton>
            <StatusActions skill={skill} />
          </>
        }
      >
        <SkillFacts skill={skill} />
      </PageHeader>
      <ChannelNotice skill={skill} revision={revision} requested={search.rev} />
      {revision === null ? (
        <Notice tone="warning" className="mt-4">
          {t('skill-hub.skill.noVersions')}
        </Notice>
      ) : (
        <div className="mt-6 gap-8 lg:grid lg:grid-cols-[minmax(0,1fr)_20rem]">
          <div className="min-w-0">
            <SkillContent name={name} revision={revision} file={search.file} rev={search.rev} />
            <Section title={t('skill-hub.feedback.title')} lead={t('skill-hub.feedback.lead')} className="mt-10">
              <FeedbackSection skill={skill} versions={versions} />
            </Section>
          </div>
          <aside aria-label={t('skill-hub.skill.aside')} className="mt-10 min-w-0 space-y-8 lg:mt-0">
            <Section title={t('skill-hub.install.title')}>
              <InstallPanel skill={skill} />
            </Section>
            <Section title={t('skill-hub.versions.title')}>
              <VersionHistory skill={skill} shown={revision} />
            </Section>
            <Section title={t('skill-hub.fetches.title')} lead={t('skill-hub.fetches.lead')}>
              <WhoRunsIt skill={skill} />
            </Section>
          </aside>
        </div>
      )}
    </div>
  )
}

function SkillFacts({ skill }: { skill: Skill }) {
  const { t, locale } = useText()
  const number = new Intl.NumberFormat(locale)
  const fact = (icon: ReactNode, text: string) => (
    <span className="inline-flex items-center gap-1.5 [&_svg]:size-3.5 [&_svg]:text-stone-400">
      {icon}
      {text}
    </span>
  )
  return (
    <div className="space-y-2.5">
      {skill.tags.length > 0 ? (
        <ul className="flex flex-wrap gap-1" aria-label={t('skill-hub.skills.tags')}>
          {skill.tags.map((tag) => (
            <li key={tag}>
              <HrefLink href={paths.skills({ tag })} className="inline-flex h-7 items-center rounded-md bg-stone-50 px-1.5 font-mono text-[11px] text-stone-600 ring-1 ring-stone-200 ring-inset hover:bg-stone-100 md:h-6">
                #{tag}
              </HrefLink>
            </li>
          ))}
        </ul>
      ) : null}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1.5 text-xs text-stone-600">
        {fact(<Download aria-hidden />, t('skill-hub.skill.fetches30d', { count: number.format(skill.stats.fetches30d) }))}
        {fact(<Users aria-hidden />, t('skill-hub.skill.actors30d', { count: skill.stats.actors30d }))}
        {fact(<ThumbsUp aria-hidden />, t('skill-hub.feedback.workedCount', { count: skill.stats.worked }))}
        {fact(<ThumbsDown aria-hidden />, t('skill-hub.feedback.failedCount', { count: skill.stats.failed }))}
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-xs text-stone-500">
        <span>{t('skill-hub.skill.maintainers')}</span>
        {skill.maintainers.map((person) => (
          <ActorLine key={person.sub} person={person} owner={false} />
        ))}
      </div>
    </div>
  )
}

/** Which revision agents receive, and what is shown here when that differs. */
function ChannelNotice({ skill, revision, requested }: { skill: Skill; revision: number | null; requested: number | undefined }) {
  const { t } = useText()
  const channel = channelOf(skill)
  const notices: ReactNode[] = []
  if (skill.status === 'deprecated')
    notices.push(
      <Notice key="deprecated" tone="warning" title={t('skill-hub.skill.deprecatedTitle')}>
        {skill.deprecationNote || t('skill-hub.skill.deprecatedNoNote')}
      </Notice>
    )
  if (skill.status === 'archived') notices.push(<Notice key="archived" tone="warning" title={t('skill-hub.skill.archivedTitle')} />)
  if (channel === 'pendingUpdate' && skill.latest && skill.stable)
    notices.push(
      <Notice
        key="pending"
        tone="warning"
        title={t('skill-hub.skill.pendingUpdate', { revision: skill.latest.revision, stable: skill.stable.revision })}
        actions={
          <LinkButton size="sm" tone="primary" href={paths.version(skill.name, skill.latest.revision)} icon={<Clock />}>
            {t('skill-hub.skill.reviewIt', { revision: skill.latest.revision })}
          </LinkButton>
        }
      >
        {t('skill-hub.skill.pendingUpdateBody', { stable: skill.stable.revision })}
      </Notice>
    )
  if (channel === 'pendingOnly' && skill.latest)
    notices.push(
      <Notice
        key="pendingOnly"
        tone="warning"
        title={t('skill-hub.skill.pendingOnly', { revision: skill.latest.revision })}
        actions={
          <LinkButton size="sm" tone="primary" href={paths.version(skill.name, skill.latest.revision)} icon={<Clock />}>
            {t('skill-hub.skill.reviewIt', { revision: skill.latest.revision })}
          </LinkButton>
        }
      >
        {t('skill-hub.skill.pendingOnlyBody')}
      </Notice>
    )
  if (requested !== undefined && revision !== skill.stable?.revision)
    notices.push(
      <Notice key="other" tone="info" actions={<LinkButton size="sm" href={paths.skill(skill.name)}>{t('skill-hub.skill.backToStable')}</LinkButton>}>
        {skill.stable ? t('skill-hub.skill.showingOther', { revision: requested, stable: skill.stable.revision }) : t('skill-hub.skill.showingOtherNoStable', { revision: requested })}
      </Notice>
    )
  return notices.length > 0 ? <div className="space-y-3">{notices}</div> : null
}

function SkillContent({ name, revision, file, rev }: { name: string; revision: number; file: string | undefined; rev: number | undefined }) {
  const { t } = useText()
  const navigate = useNavigate()
  const version = useQuery(versionQuery(name, revision))
  const skillMd = useQuery(fileQuery(name, revision, 'SKILL.md'))
  const files = version.data?.files
  const known = useMemo(() => new Set((files ?? []).map((entry) => entry.path)), [files])
  // Relative links and images in SKILL.md point at files of this version: images load from the file route, links open the file below.
  const resolve = useCallback<UrlResolver>(
    (url, kind) => {
      const path = resolveSkillPath('SKILL.md', url)
      if (!path || !known.has(path)) return null
      return kind === 'image' ? fileUrl(name, revision, path) : `${paths.skill(name, { rev, file: path })}#files`
    },
    [known, name, revision, rev]
  )
  if (version.isPending) return <Loading />
  if (version.isError) return <LoadFailed error={version.error} onRetry={() => void version.refetch()} />
  const body = skillMd.data?.text ? splitFrontmatter(skillMd.data.text).body : null
  const selected = initialFile(version.data.files ?? [], file)
  return (
    <>
      <section aria-label={t('skill-hub.skill.rendered')} className="rounded-lg border border-line bg-white">
        <header className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2.5 text-xs text-stone-500 sm:px-6">
          <span className="font-mono font-medium text-stone-700">SKILL.md</span>
          <span aria-hidden>·</span>
          <HrefLink href={paths.version(name, revision)} className="font-medium text-stone-700 hover:underline">
            <Rev revision={revision} />
          </HrefLink>
          <ReviewBadge state={version.data.review.state} />
          <span className="ml-auto">
            <ActorLine person={version.data.publisher} />
          </span>
        </header>
        <div className="px-4 py-5 sm:px-6 sm:py-6">
          {skillMd.isPending ? <Loading /> : skillMd.isError ? <LoadFailed error={skillMd.error} onRetry={() => void skillMd.refetch()} /> : body !== null ? <Markdown source={body} resolve={resolve} /> : null}
        </div>
      </section>
      <Section title={t('skill-hub.files.title')} lead={t('skill-hub.files.lead', { count: version.data.fileCount })} className="mt-10">
        <div id="files" className="scroll-mt-6">
          <FileBrowser
            name={name}
            revision={revision}
            files={version.data.files ?? []}
            findings={version.data.findings}
            selected={selected}
            onSelect={(path) => void navigate({ to: '/skills/$name', params: { name }, search: { ...(rev ? { rev } : {}), file: path }, replace: true, resetScroll: false })}
          />
        </div>
      </Section>
    </>
  )
}
