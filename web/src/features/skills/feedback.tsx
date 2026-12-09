// Feedback on a skill: whether it worked, per actor (one entry each, the
// newest first), and the signed-in person's own entry as a form. Sending again
// replaces the earlier entry (`PUT`, an upsert).
import { useQuery } from '@tanstack/react-query'
import { MessageSquare, ThumbsDown, ThumbsUp } from 'lucide-react'
import { useId, useRef, useState, type FormEvent } from 'react'
import { feedbackQuery, newIdempotencyKey, useFeedback } from '../../api/queries'
import type { Feedback, Skill, Version } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { useSession } from '../../shell/use-session'
import { ActionError, Button, cn, Field, formatDateTime, formatRelative, LoadFailed, Loading, SelectInput, showToast, TextArea } from '../../ui'
import { ActorLine } from '../actors/actor'

const NOTE_MAX_BYTES = 2048

export function FeedbackSection({ skill, versions }: { skill: Skill; versions: readonly Pick<Version, 'revision' | 'review'>[] }) {
  const { t } = useText()
  const { me, canPublish } = useSession()
  const query = useQuery(feedbackQuery(skill.name))
  if (query.isPending) return <Loading />
  if (query.isError) return <LoadFailed error={query.error} onRetry={() => void query.refetch()} />
  const entries = query.data
  const mine = entries.find((entry) => entry.actor.sub === me.sub)
  return (
    <div className="space-y-4">
      {canPublish ? <FeedbackForm key={mine?.updatedAt ?? 'new'} skill={skill} versions={versions} mine={mine} /> : null}
      {entries.length === 0 ? (
        <p className="rounded-lg border border-dashed border-stone-300 px-4 py-6 text-center text-sm text-stone-500">{t('skill-hub.feedback.empty')}</p>
      ) : (
        <ul className="divide-y divide-stone-100 rounded-lg border border-line bg-white">
          {entries.map((entry) => (
            <FeedbackRow key={entry.actor.sub} entry={entry} />
          ))}
        </ul>
      )}
    </div>
  )
}

function FeedbackRow({ entry }: { entry: Feedback }) {
  const { t, locale } = useText()
  const worked = entry.outcome === 'worked'
  return (
    <li className="flex gap-3 px-4 py-3">
      <span
        className={cn('mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-full [&_svg]:size-3.5', worked ? 'bg-accent-soft text-accent-strong' : 'bg-bad-soft text-bad-ink')}
        role="img"
        aria-label={t(worked ? 'skill-hub.feedback.worked' : 'skill-hub.feedback.failed')}
      >
        {worked ? <ThumbsUp aria-hidden /> : <ThumbsDown aria-hidden />}
      </span>
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[13px]">
          <ActorLine person={entry.actor} />
          <span className={cn('text-xs font-medium', worked ? 'text-accent-strong' : 'text-bad-ink')}>
            {t(worked ? 'skill-hub.feedback.workedOn' : 'skill-hub.feedback.failedOn', { revision: entry.revision })}
          </span>
          <time dateTime={entry.updatedAt} title={formatDateTime(entry.updatedAt, locale)} className="text-xs text-stone-500">
            {formatRelative(entry.updatedAt, locale)}
          </time>
        </p>
        {entry.note ? <p className="mt-1 text-sm leading-relaxed whitespace-pre-wrap text-stone-700">{entry.note}</p> : null}
      </div>
    </li>
  )
}

function FeedbackForm({ skill, versions, mine }: { skill: Skill; versions: readonly Pick<Version, 'revision' | 'review'>[]; mine: Feedback | undefined }) {
  const { t } = useText()
  const ids = { revision: useId(), note: useId(), outcome: useId() }
  const save = useFeedback(skill.name)
  const usable = versions.filter((version) => version.review.state === 'approved' || version.review.state === 'pending' || version.revision === mine?.revision)
  const [revision, setRevision] = useState(mine?.revision ?? skill.stable?.revision ?? usable[0]?.revision ?? 0)
  const [outcome, setOutcome] = useState<'worked' | 'failed' | null>(mine?.outcome ?? null)
  const [note, setNote] = useState(mine?.note ?? '')
  const [missingOutcome, setMissingOutcome] = useState(false)
  const idempotency = useRef(newIdempotencyKey())
  const tooLong = new TextEncoder().encode(note).length > NOTE_MAX_BYTES
  if (usable.length === 0) return null

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (!outcome) {
      setMissingOutcome(true)
      return
    }
    if (tooLong) return
    save.mutate(
      { input: { revision, outcome, ...(note.trim() ? { note: note.trim() } : {}) }, idempotencyKey: idempotency.current },
      {
        onSuccess: () => {
          idempotency.current = newIdempotencyKey()
          showToast({ tone: 'success', title: t('skill-hub.feedback.saved') })
        },
      }
    )
  }

  const choice = (value: 'worked' | 'failed') => (
    <label
      className={cn(
        'flex h-10 cursor-pointer items-center gap-2 rounded-md border px-3 text-sm has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-accent md:h-9 [&_svg]:size-4',
        outcome === value ? (value === 'worked' ? 'border-accent bg-accent-soft font-medium text-accent-strong' : 'border-bad bg-bad-soft font-medium text-bad-ink') : 'border-stone-300 bg-white text-stone-700 hover:border-stone-400'
      )}
    >
      <input
        type="radio"
        name={ids.outcome}
        value={value}
        checked={outcome === value}
        onChange={() => {
          setOutcome(value)
          setMissingOutcome(false)
        }}
        className="sr-only"
      />
      {value === 'worked' ? <ThumbsUp aria-hidden /> : <ThumbsDown aria-hidden />}
      {t(value === 'worked' ? 'skill-hub.feedback.worked' : 'skill-hub.feedback.failed')}
    </label>
  )

  return (
    <form noValidate onSubmit={submit} className="space-y-3 rounded-lg border border-line bg-stone-50/60 p-4">
      <p className="flex items-center gap-2 text-sm font-medium text-stone-800 [&_svg]:size-4 [&_svg]:text-stone-400">
        <MessageSquare aria-hidden />
        {mine ? t('skill-hub.feedback.yours') : t('skill-hub.feedback.ask')}
      </p>
      <div className="flex flex-wrap items-end gap-3">
        <fieldset aria-describedby={missingOutcome ? `${ids.outcome}-error` : undefined}>
          <legend className="sr-only">{t('skill-hub.feedback.outcome')}</legend>
          <div className="flex gap-2">
            {choice('worked')}
            {choice('failed')}
          </div>
        </fieldset>
        <div className="flex items-center gap-2">
          <label htmlFor={ids.revision} className="text-xs text-stone-500">
            {t('skill-hub.feedback.revision')}
          </label>
          <SelectInput id={ids.revision} value={revision} onChange={(event) => setRevision(Number(event.target.value))} className="w-auto">
            {usable.map((version) => (
              <option key={version.revision} value={version.revision}>
                {`r${version.revision}`}
                {version.revision === skill.stable?.revision ? ` · ${t('skill-hub.versions.stable')}` : version.review.state === 'pending' ? ` · ${t('skill-hub.review.state.pending')}` : ''}
              </option>
            ))}
          </SelectInput>
        </div>
      </div>
      {missingOutcome ? (
        <p id={`${ids.outcome}-error`} className="text-xs text-bad-ink">
          {t('skill-hub.feedback.pickOutcome')}
        </p>
      ) : null}
      <Field id={ids.note} label={t('skill-hub.feedback.note')} hint={t('skill-hub.feedback.noteHint')} error={tooLong ? t('skill-hub.form.tooLongBytes') : undefined}>
        <TextArea id={ids.note} value={note} invalid={tooLong} onChange={(event) => setNote(event.target.value)} className="min-h-20" />
      </Field>
      {save.error ? <ActionError error={save.error} /> : null}
      <div className="flex justify-end">
        <Button type="submit" tone="primary" loading={save.isPending}>
          {mine ? t('skill-hub.feedback.update') : t('skill-hub.feedback.send')}
        </Button>
      </div>
    </form>
  )
}

