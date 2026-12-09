// `/skills/$name/versions/$rev`: the review surface. Who published it and
// what they say changed, the decision (approve / reject with a comment for a
// pending version, yank with a reason for an approved one) with what that
// decision does to every agent, the lint findings, and the diff against the
// previous approved revision (`?from=` compares with another).
import { useInfiniteQuery, useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Check, CircleCheck, FileText, Undo2, X } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import { diffQuery, newIdempotencyKey, skillQuery, useReview, useYank, versionQuery, versionsQuery } from '../../api/queries'
import type { Skill, Version } from '../../api/skill-hub'
import { useText, type Translate } from '../../i18n'
import { diffAnchor, findingsByPath, sortFindings, unchangedFiles } from '../../model/diff'
import { formatBytes, isImagePath } from '../../model/skills'
import { paths } from '../../routes/paths'
import { useSession } from '../../shell/use-session'
import {
  ActionError,
  Badge,
  Button,
  cn,
  CopyButton,
  Dialog,
  Field,
  formatDateTime,
  formatRelative,
  HrefLink,
  LinkButton,
  LoadFailed,
  Loading,
  Notice,
  PageHeader,
  Section,
  SelectInput,
  showToast,
  TextArea,
  useDocumentTitle,
} from '../../ui'
import { ActorLine } from '../actors/actor'
import { ReviewBadge, Rev } from '../skills/review-state'
import { FileDiffBlock, FindingLine } from './diff-view'

export type VersionSearch = { from?: number }

export function validateVersionSearch(raw: Record<string, unknown>): VersionSearch {
  const from = Number(raw.from)
  return Number.isInteger(from) && from > 0 ? { from } : {}
}

export function VersionPage({ name, revision, search }: { name: string; revision: number; search: VersionSearch }) {
  const { t, locale } = useText()
  const version = useSuspenseQuery(versionQuery(name, revision)).data
  const skill = useQuery(skillQuery(name)).data
  useDocumentTitle(`${name} r${revision}`)
  return (
    <div className="mx-auto max-w-5xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader
        breadcrumbs={[
          { label: t('skill-hub.skills.title'), href: paths.home },
          { label: name, href: paths.skill(name) },
        ]}
        title={
          <span className="flex flex-wrap items-center gap-2">
            <span className="break-all">{name}</span>
            <Rev revision={revision} className="font-mono text-stone-500" />
            <ReviewBadge state={version.review.state} />
            {skill?.stable?.revision === revision ? <Badge tone="accent">{t('skill-hub.versions.stable')}</Badge> : null}
          </span>
        }
        actions={
          <LinkButton size="sm" tone="ghost" href={paths.skill(name, { rev: revision })} icon={<FileText />}>
            {t('skill-hub.version.viewFiles')}
          </LinkButton>
        }
      />
      <dl className="grid grid-cols-1 gap-x-8 gap-y-3 rounded-lg border border-line bg-white px-4 py-4 text-sm sm:grid-cols-2 sm:px-5">
        <div className="min-w-0">
          <dt className="text-xs text-stone-500">{t('skill-hub.version.publisher')}</dt>
          <dd className="mt-1">
            <ActorLine person={version.publisher} stacked size="sm" />
          </dd>
        </div>
        <div>
          <dt className="text-xs text-stone-500">{t('skill-hub.version.published')}</dt>
          <dd className="mt-1 text-stone-800">
            <time dateTime={version.publishedAt}>{formatDateTime(version.publishedAt, locale)}</time>
            <span className="ml-1.5 text-xs text-stone-500">({formatRelative(version.publishedAt, locale)})</span>
          </dd>
        </div>
        <div>
          <dt className="text-xs text-stone-500">{t('skill-hub.version.basedOn')}</dt>
          <dd className="mt-1 text-stone-800">
            {version.parent === null ? (
              t('skill-hub.version.firstVersion')
            ) : (
              <HrefLink href={paths.version(name, version.parent)} className="font-mono text-accent-strong hover:underline">
                r{version.parent}
              </HrefLink>
            )}
          </dd>
        </div>
        <div>
          <dt className="text-xs text-stone-500">{t('skill-hub.version.contents')}</dt>
          <dd className="mt-1 text-stone-800">{t('skill-hub.version.fileCount', { count: version.fileCount, size: formatBytes(version.size, locale) })}</dd>
        </div>
        <div className="min-w-0 sm:col-span-2">
          <dt className="text-xs text-stone-500">{t('skill-hub.version.digest')}</dt>
          <dd className="mt-1 flex items-center gap-2">
            <code className="min-w-0 truncate font-mono text-xs text-stone-700" title={version.digest}>
              {version.digest}
            </code>
            <CopyButton text={version.digest} tone="ghost" label={t('skill-hub.version.copyDigest')} />
          </dd>
        </div>
        <div className="sm:col-span-2">
          <dt className="text-xs text-stone-500">{t('skill-hub.version.note')}</dt>
          <dd className="mt-1 text-sm leading-relaxed whitespace-pre-wrap text-stone-800">{version.note || <span className="text-stone-500">{t('skill-hub.version.noNote')}</span>}</dd>
        </div>
      </dl>
      <div className="mt-6">
        <ReviewStatus skill={skill} version={version} />
      </div>
      <Section title={t('skill-hub.findings.title')} lead={t('skill-hub.findings.lead')} className="mt-10">
        <Findings version={version} />
      </Section>
      <Section title={t('skill-hub.diff.title')} className="mt-10">
        <DiffSection name={name} version={version} search={search} />
      </Section>
      <Decision skill={skill} version={version} />
    </div>
  )
}

/** The reach of approving: a pending version replaces stable for every agent, or becomes the first stable one. */
function reachText(t: Translate, skill: Skill | undefined, version: Version): string {
  const stable = skill?.stable
  return stable && stable.revision < version.revision
    ? t('skill-hub.decision.pendingReachUpdate', { revision: version.revision, stable: stable.revision })
    : t('skill-hub.decision.pendingReachFirst', { revision: version.revision })
}

/** Who decided, when, and the comment or reason. */
function DecidedBy({ version }: { version: Version }) {
  const { t, locale } = useText()
  const review = version.review
  if (!review.by || !review.at || review.state === 'pending') return null
  return (
    <p className="text-sm">
      {t(`skill-hub.decision.by.${review.state}`, { name: review.by.name, time: formatDateTime(review.at, locale) })}
      {review.comment ? <span className="mt-1 block whitespace-pre-wrap text-stone-700">「{review.comment}」</span> : null}
    </p>
  )
}

/**
 * The state at the top of the page, read-only: what approving would do for a
 * pending version, else the decision already taken. The actions come after
 * the findings and the diff, so a reviewer reads before deciding.
 */
function ReviewStatus({ skill, version }: { skill: Skill | undefined; version: Version }) {
  const { t } = useText()
  const { canReview } = useSession()
  const review = version.review
  const warnings = (version.findings ?? []).length
  if (review.state === 'pending')
    return (
      <Notice tone="warning" title={t('skill-hub.decision.pendingTitle')}>
        <span className="block max-w-prose leading-relaxed">{reachText(t, skill, version)}</span>
        <span className="mt-2 flex flex-wrap gap-x-4 gap-y-1 font-medium">
          {warnings > 0 ? (
            <a href="#findings" className="underline underline-offset-2">
              {t('skill-hub.decision.checkFindings', { count: warnings })}
            </a>
          ) : null}
          {canReview ? (
            <a href="#decision" className="underline underline-offset-2">
              {t('skill-hub.decision.goDecide')}
            </a>
          ) : (
            <span>{t('skill-hub.decision.noPermission')}</span>
          )}
        </span>
      </Notice>
    )
  if (review.state === 'approved')
    return (
      <Notice tone="success" title={skill?.stable?.revision === version.revision ? t('skill-hub.decision.approvedStable') : t('skill-hub.decision.approvedOlder')}>
        <DecidedBy version={version} />
      </Notice>
    )
  return (
    <Notice tone="error" title={t(review.state === 'rejected' ? 'skill-hub.decision.rejectedTitle' : 'skill-hub.decision.yankedTitle')}>
      <DecidedBy version={version} />
    </Notice>
  )
}

/** The actions, after the diff: approve or reject a pending version, yank an approved one. Nothing for a reader without review permission. */
function Decision({ skill, version }: { skill: Skill | undefined; version: Version }) {
  const { t } = useText()
  const { canReview } = useSession()
  const [open, setOpen] = useState<'approve' | 'reject' | 'yank' | null>(null)
  const state = version.review.state
  if (!canReview || (state !== 'pending' && state !== 'approved')) return null
  return (
    <section
      id="decision"
      aria-labelledby="decision-title"
      className={cn('mt-10 scroll-mt-6 rounded-lg px-4 py-4 sm:px-5', state === 'pending' ? 'border-2 border-amber-300 bg-busy-soft' : 'border border-line bg-white')}
    >
      <h2 id="decision-title" className="text-base font-semibold text-stone-900">
        {t('skill-hub.decision.title')}
      </h2>
      {state === 'pending' ? (
        <>
          <p className="mt-1.5 max-w-prose text-sm leading-relaxed text-stone-800">{reachText(t, skill, version)}</p>
          <div className="mt-4 flex flex-col gap-2 sm:flex-row">
            <Button tone="primary" icon={<Check />} onClick={() => setOpen('approve')}>
              {t('skill-hub.decision.approve')}
            </Button>
            <Button icon={<X />} onClick={() => setOpen('reject')}>
              {t('skill-hub.decision.reject')}
            </Button>
          </div>
          <ReviewDialog kind={open === 'approve' || open === 'reject' ? open : null} version={version} skill={skill} onClose={() => setOpen(null)} />
        </>
      ) : (
        <>
          <p className="mt-1.5 max-w-prose text-sm leading-relaxed text-stone-600">{t('skill-hub.decision.yankLead')}</p>
          <Button tone="secondary" icon={<Undo2 />} onClick={() => setOpen('yank')} className="mt-4 text-bad-ink">
            {t('skill-hub.decision.yank')}
          </Button>
          <YankDialog open={open === 'yank'} version={version} skill={skill} onClose={() => setOpen(null)} />
        </>
      )}
    </section>
  )
}

function ReviewDialog({ kind, version, skill, onClose }: { kind: 'approve' | 'reject' | null; version: Version; skill: Skill | undefined; onClose: () => void }) {
  const { t } = useText()
  const review = useReview(version.skill, version.revision)
  const [comment, setComment] = useState('')
  const [missing, setMissing] = useState(false)
  const commentId = useId()
  const idempotency = useRef(newIdempotencyKey())
  const [lastKind, setLastKind] = useState(kind)
  if (kind !== lastKind) {
    setLastKind(kind)
    if (kind) {
      setComment('')
      setMissing(false)
      review.reset()
      idempotency.current = newIdempotencyKey()
    }
  }
  const approve = kind === 'approve'
  const close = (next: boolean) => {
    if (!next && !review.isPending) onClose()
  }
  const submit = () => {
    if (!kind) return
    if (!approve && !comment.trim()) {
      setMissing(true)
      return
    }
    review.mutate(
      { input: { decision: kind, ...(comment.trim() ? { comment: comment.trim() } : {}) }, idempotencyKey: idempotency.current },
      {
        onSuccess: () => {
          onClose()
          showToast({ tone: 'success', title: t(approve ? 'skill-hub.decision.approvedToast' : 'skill-hub.decision.rejectedToast', { name: version.skill, revision: version.revision }) })
        },
      }
    )
  }
  const reach = skill ? t('skill-hub.decision.reachCount', { count: skill.stats.actors30d }) : null
  return (
    <Dialog
      open={kind !== null}
      onOpenChange={close}
      title={approve ? t('skill-hub.decision.approveTitle', { name: version.skill, revision: version.revision }) : t('skill-hub.decision.rejectTitle', { name: version.skill, revision: version.revision })}
      footer={
        <>
          <Button onClick={() => close(false)} disabled={review.isPending}>
            {t('skill-hub.common.cancel')}
          </Button>
          <Button tone={approve ? 'primary' : 'danger'} icon={approve ? <Check /> : <X />} loading={review.isPending} onClick={submit}>
            {approve ? t('skill-hub.decision.approve') : t('skill-hub.decision.reject')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        {approve ? (
          <Notice tone="warning" title={t('skill-hub.decision.approveWarnTitle')}>
            <span className="block">{t('skill-hub.decision.approveWarnBody')}</span>
            {reach ? <span className="mt-1 block">{reach}</span> : null}
          </Notice>
        ) : (
          <p className="text-sm text-stone-600">{t('skill-hub.decision.rejectBody')}</p>
        )}
        <Field
          id={commentId}
          label={approve ? t('skill-hub.decision.commentOptional') : t('skill-hub.decision.commentReason')}
          required={!approve}
          hint={t('skill-hub.decision.commentHint')}
          error={missing ? t('skill-hub.form.required') : undefined}
        >
          <TextArea
            id={commentId}
            value={comment}
            invalid={missing}
            onChange={(event) => {
              setComment(event.target.value)
              if (event.target.value.trim()) setMissing(false)
            }}
            autoFocus={!approve}
          />
        </Field>
        {review.error ? <ActionError error={review.error} /> : null}
      </div>
    </Dialog>
  )
}

function YankDialog({ open, version, skill, onClose }: { open: boolean; version: Version; skill: Skill | undefined; onClose: () => void }) {
  const { t } = useText()
  const yank = useYank(version.skill, version.revision)
  const versions = useInfiniteQuery({ ...versionsQuery(version.skill), enabled: open }).data?.pages.flatMap((page) => page.items) ?? []
  const [reason, setReason] = useState('')
  const [missing, setMissing] = useState(false)
  const reasonId = useId()
  const idempotency = useRef(newIdempotencyKey())
  const isStable = skill?.stable?.revision === version.revision
  const fallback = versions.filter((candidate) => candidate.revision < version.revision && candidate.review.state === 'approved').sort((a, b) => b.revision - a.revision)[0]
  const close = (next: boolean) => {
    if (!next && !yank.isPending) {
      setReason('')
      setMissing(false)
      yank.reset()
      onClose()
    }
  }
  const submit = () => {
    const trimmed = reason.trim()
    if (!trimmed) {
      setMissing(true)
      return
    }
    yank.mutate(
      { reason: trimmed, idempotencyKey: idempotency.current },
      {
        onSuccess: () => {
          idempotency.current = newIdempotencyKey()
          close(false)
          showToast({ tone: 'success', title: t('skill-hub.decision.yankedToast', { name: version.skill, revision: version.revision }) })
        },
      }
    )
  }
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      title={t('skill-hub.decision.yankTitle', { name: version.skill, revision: version.revision })}
      footer={
        <>
          <Button onClick={() => close(false)} disabled={yank.isPending}>
            {t('skill-hub.common.cancel')}
          </Button>
          <Button tone="danger" icon={<Undo2 />} loading={yank.isPending} onClick={submit}>
            {t('skill-hub.decision.yank')}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Notice tone="warning">
          <span className="block">{t('skill-hub.decision.yankBody')}</span>
          {isStable ? (
            <span className="mt-1 block font-medium">
              {fallback ? t('skill-hub.decision.yankFallback', { revision: fallback.revision }) : t('skill-hub.decision.yankNoFallback')}
            </span>
          ) : null}
        </Notice>
        <Field id={reasonId} label={t('skill-hub.decision.yankReason')} required hint={t('skill-hub.decision.yankReasonHint')} error={missing ? t('skill-hub.form.required') : undefined}>
          <TextArea
            id={reasonId}
            value={reason}
            maxLength={2048}
            invalid={missing}
            onChange={(event) => {
              setReason(event.target.value)
              if (event.target.value.trim()) setMissing(false)
            }}
            autoFocus
          />
        </Field>
        {yank.error ? <ActionError error={yank.error} /> : null}
      </div>
    </Dialog>
  )
}

function Findings({ version }: { version: Version }) {
  const { t } = useText()
  const findings = sortFindings(version.findings ?? [])
  if (findings.length === 0)
    return (
      <p id="findings" className="flex items-center gap-2 rounded-lg border border-line bg-white px-4 py-3 text-sm text-stone-600">
        <CircleCheck aria-hidden className="size-4 text-accent" />
        {t('skill-hub.findings.none')}
      </p>
    )
  return (
    <ul id="findings" className="scroll-mt-6 divide-y divide-amber-200/70 rounded-lg border border-amber-200 bg-busy-soft/60">
      {findings.map((finding, index) => (
        <li key={index} className="flex flex-col gap-1 px-4 py-2.5 sm:flex-row sm:items-start sm:gap-4">
          <a href={`#${diffAnchor(finding.path)}`} className="shrink-0 font-mono text-xs text-accent-strong underline decoration-accent-line underline-offset-2 sm:w-56 sm:truncate" title={finding.path}>
            {finding.line > 0 ? `${finding.path}:${finding.line}` : finding.path}
          </a>
          <FindingLine finding={finding} />
        </li>
      ))}
    </ul>
  )
}

function DiffSection({ name, version, search }: { name: string; version: Version; search: VersionSearch }) {
  const { t } = useText()
  const navigate = useNavigate()
  const fromId = useId()
  const diff = useQuery(diffQuery(name, version.revision, search.from))
  const earlier = (useInfiniteQuery(versionsQuery(name)).data?.pages.flatMap((page) => page.items) ?? []).filter((candidate) => candidate.revision < version.revision)
  const byPath = findingsByPath(version.findings ?? [])
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <label htmlFor={fromId} className="text-sm text-stone-600">
          {t('skill-hub.diff.compareWith')}
        </label>
        <SelectInput
          id={fromId}
          value={search.from ?? ''}
          onChange={(event) =>
            void navigate({ to: '/skills/$name/versions/$rev', params: { name, rev: String(version.revision) }, search: event.target.value ? { from: Number(event.target.value) } : {}, replace: true, resetScroll: false })
          }
          className="w-auto"
        >
          <option value="">{t('skill-hub.diff.previousApproved')}</option>
          {earlier.map((candidate) => (
            <option key={candidate.revision} value={candidate.revision}>
              {`r${candidate.revision} · ${t(`skill-hub.review.state.${candidate.review.state}`)}`}
            </option>
          ))}
        </SelectInput>
        {diff.data ? (
          <p className="text-sm text-stone-600 sm:ml-auto">
            {diff.data.from === null ? t('skill-hub.diff.againstNothing', { count: diff.data.files.length }) : t('skill-hub.diff.summary', { from: diff.data.from, to: diff.data.to, count: diff.data.files.length })}
          </p>
        ) : null}
      </div>
      {diff.isPending ? (
        <Loading />
      ) : diff.isError ? (
        <LoadFailed error={diff.error} onRetry={() => void diff.refetch()} />
      ) : diff.data.files.length === 0 ? (
        <p className="rounded-lg border border-dashed border-stone-300 px-4 py-6 text-center text-sm text-stone-500">{t('skill-hub.diff.noChanges')}</p>
      ) : (
        diff.data.files.map((file) => <FileDiffBlock key={file.path} file={file} findings={byPath.get(file.path) ?? []} />)
      )}
      {diff.data ? <Unchanged version={version} changed={diff.data.files} /> : null}
    </div>
  )
}

function Unchanged({ version, changed }: { version: Version; changed: readonly { path: string }[] }) {
  const { t, locale } = useText()
  const files = unchangedFiles(version.files ?? [], changed)
  if (files.length === 0) return null
  return (
    <details className="group rounded-lg border border-line bg-white">
      <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2 px-3 py-2 text-sm text-stone-600 hover:bg-stone-50 [&::-webkit-details-marker]:hidden">
        <span aria-hidden className="text-stone-400 transition-transform group-open:rotate-90">›</span>
        {t('skill-hub.diff.unchanged', { count: files.length })}
      </summary>
      <ul className="border-t border-line px-3 py-2">
        {files.map((file) => (
          <li key={file.path} className="flex items-center gap-3 py-1 text-xs">
            <HrefLink href={paths.skill(version.skill, { rev: version.revision, file: file.path })} className="min-w-0 flex-1 truncate font-mono text-stone-700 hover:underline">
              {file.path}
            </HrefLink>
            {isImagePath(file.path) ? <Badge>{t('skill-hub.files.image')}</Badge> : null}
            <span className="text-stone-500 tabular-nums">{formatBytes(file.size, locale)}</span>
          </li>
        ))}
      </ul>
    </details>
  )
}
