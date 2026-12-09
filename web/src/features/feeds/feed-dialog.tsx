// Create a feed: a read-only, expiring URL for a client that cannot send a
// credential (the skills CLI). The URL is a secret and the server returns it
// once; this dialog shows it with a plain warning and the ready-to-copy
// command, and forgets it when closed.
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { ChevronDown, Rss, TriangleAlert, X } from 'lucide-react'
import { useId, useRef, useState, type FormEvent } from 'react'
import { newIdempotencyKey, skillsQuery, tagsQuery, useFeedMutations } from '../../api/queries'
import type { CreatedFeed, CreateFeedInput } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { dateInputValue, expiryFromDate, FEED_DEFAULT_DAYS, FEED_LABEL_MAX, FEED_MAX_DAYS, makeSelector, skillsAddCommand, validateFeedForm, type FeedFormErrors, type SelectorKind } from '../../model/setup'
import { ActionError, Button, CodeBlock, Dialog, Field, Notice, Picker, TextInput } from '../../ui'

const KINDS: readonly SelectorKind[] = ['all', 'tags', 'skills']

export function CreateFeedDialog({ open, onOpenChange, onCreated }: { open: boolean; onOpenChange: (open: boolean) => void; onCreated?: (created: CreatedFeed) => void }) {
  const { t } = useText()
  const { create } = useFeedMutations()
  const [created, setCreated] = useState<CreatedFeed | null>(null)
  const [wasOpen, setWasOpen] = useState(open)
  if (open !== wasOpen) {
    setWasOpen(open)
    if (open) {
      setCreated(null)
      create.reset()
    }
  }
  const close = (next: boolean) => {
    if (!next && create.isPending) return
    if (!next) setCreated(null)
    onOpenChange(next)
  }
  return (
    <Dialog
      open={open}
      onOpenChange={close}
      size="lg"
      title={created ? t('skill-hub.feeds.createdTitle', { label: created.feed.label }) : t('skill-hub.feeds.createTitle')}
      description={created ? undefined : t('skill-hub.feeds.createLead')}
      footer={
        created ? (
          <Button tone="primary" onClick={() => close(false)}>
            {t('skill-hub.feeds.done')}
          </Button>
        ) : undefined
      }
    >
      {created ? (
        <CreatedView created={created} />
      ) : (
        <CreateForm
          pending={create.isPending}
          error={create.error}
          onCancel={() => close(false)}
          onSubmit={(input, idempotencyKey) =>
            create.mutate(
              { input, idempotencyKey },
              {
                onSuccess: (result) => {
                  setCreated(result)
                  onCreated?.(result)
                },
              }
            )
          }
        />
      )}
    </Dialog>
  )
}

function CreatedView({ created }: { created: CreatedFeed }) {
  const { t } = useText()
  return (
    <div className="space-y-4">
      <Notice tone="warning" title={t('skill-hub.feeds.secretTitle')}>
        {t('skill-hub.feeds.secretBody')}
      </Notice>
      <div>
        <h3 className="mb-1.5 text-sm font-medium text-stone-800">{t('skill-hub.feeds.url')}</h3>
        <CodeBlock code={created.url} label={t('skill-hub.feeds.copyUrl')} />
      </div>
      <div>
        <h3 className="mb-1.5 text-sm font-medium text-stone-800">{t('skill-hub.feeds.command')}</h3>
        <CodeBlock code={skillsAddCommand(created.url)} caption="bash" label={t('skill-hub.feeds.copyCommand')} />
        <p className="mt-1.5 text-xs leading-relaxed text-stone-500">{t('skill-hub.feeds.telemetry')}</p>
      </div>
    </div>
  )
}

function CreateForm({
  pending,
  error,
  onCancel,
  onSubmit,
}: {
  pending: boolean
  error: unknown
  onCancel: () => void
  onSubmit: (input: CreateFeedInput, idempotencyKey: string) => void
}) {
  const { t } = useText()
  const ids = { label: useId(), kind: useId(), values: useId(), expiry: useId() }
  const [label, setLabel] = useState('')
  const [kind, setKind] = useState<SelectorKind>('all')
  const [values, setValues] = useState<string[]>([])
  const [expiry, setExpiry] = useState(() => dateInputValue(new Date(), FEED_DEFAULT_DAYS))
  const [errors, setErrors] = useState<FeedFormErrors>({})
  const [shown, setShown] = useState(false)
  const idempotency = useRef(newIdempotencyKey())

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const found = validateFeedForm({ label, kind, values, expiry }, new Date())
    setErrors(found)
    setShown(true)
    if (Object.keys(found).length > 0) return
    const expiresAt = expiryFromDate(expiry) ?? undefined
    onSubmit({ label: label.trim(), selector: makeSelector(kind, values), expiresAt }, idempotency.current)
  }
  const revalidate = (next: { label?: string; kind?: SelectorKind; values?: string[]; expiry?: string }) => {
    if (shown) setErrors(validateFeedForm({ label, kind, values, expiry, ...next }, new Date()))
  }
  const labelError = errors.label === 'required' ? t('skill-hub.form.required') : errors.label === 'tooLong' ? t('skill-hub.form.tooLong', { max: FEED_LABEL_MAX }) : undefined
  const expiryError = errors.expiry ? t(`skill-hub.feeds.expiryError.${errors.expiry}`, { max: FEED_MAX_DAYS }) : undefined
  return (
    <form id="create-feed" noValidate onSubmit={submit} className="space-y-5">
      <Field id={ids.label} label={t('skill-hub.feeds.label')} hint={t('skill-hub.feeds.labelHint')} error={labelError} required>
        <TextInput
          id={ids.label}
          value={label}
          invalid={Boolean(labelError)}
          autoComplete="off"
          placeholder={t('skill-hub.feeds.labelPlaceholder')}
          onChange={(event) => {
            setLabel(event.target.value)
            revalidate({ label: event.target.value })
          }}
          autoFocus
        />
      </Field>
      <fieldset aria-describedby={errors.values ? `${ids.values}-error` : undefined}>
        <legend className="text-sm font-medium text-stone-800">{t('skill-hub.feeds.selection')}</legend>
        <div className="mt-2 grid gap-2 sm:grid-cols-3">
          {KINDS.map((option) => (
            <label
              key={option}
              className="flex cursor-pointer items-start gap-2 rounded-md border border-stone-300 bg-white px-3 py-2.5 text-sm has-checked:border-accent has-checked:bg-accent-soft has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-accent"
            >
              <input
                type="radio"
                name={ids.kind}
                value={option}
                checked={kind === option}
                onChange={() => {
                  setKind(option)
                  setValues([])
                  revalidate({ kind: option, values: [] })
                }}
                className="mt-1 accent-[var(--color-accent)]"
              />
              <span>
                <span className="block font-medium text-stone-900">{t(`skill-hub.feeds.kind.${option}`)}</span>
                <span className="block text-xs text-stone-500">{t(`skill-hub.feeds.kindHint.${option}`)}</span>
              </span>
            </label>
          ))}
        </div>
        {kind !== 'all' ? (
          <div className="mt-3">
            <SelectionPicker
              kind={kind}
              values={values}
              onChange={(next) => {
                setValues(next)
                revalidate({ values: next })
              }}
            />
          </div>
        ) : null}
        {errors.values ? (
          <p id={`${ids.values}-error`} className="mt-1.5 text-xs text-bad-ink">
            {t(kind === 'tags' ? 'skill-hub.feeds.pickTags' : 'skill-hub.feeds.pickSkills')}
          </p>
        ) : null}
      </fieldset>
      <Field id={ids.expiry} label={t('skill-hub.feeds.expiry')} hint={t('skill-hub.feeds.expiryHint', { max: FEED_MAX_DAYS })} error={expiryError} required>
        <TextInput
          id={ids.expiry}
          type="date"
          value={expiry}
          min={dateInputValue(new Date(), 0)}
          max={dateInputValue(new Date(), FEED_MAX_DAYS)}
          invalid={Boolean(expiryError)}
          onChange={(event) => {
            setExpiry(event.target.value)
            revalidate({ expiry: event.target.value })
          }}
          className="w-auto"
        />
      </Field>
      {error ? <ActionError error={error} /> : null}
      <div className="flex flex-col-reverse gap-2 border-t border-stone-100 pt-4 sm:flex-row sm:justify-end">
        <Button onClick={onCancel} disabled={pending}>
          {t('skill-hub.common.cancel')}
        </Button>
        <Button type="submit" tone="primary" icon={<Rss />} loading={pending}>
          {t('skill-hub.feeds.create')}
        </Button>
      </div>
      <p className="flex items-start gap-1.5 text-xs text-stone-500 [&_svg]:mt-0.5 [&_svg]:size-3.5 [&_svg]:shrink-0">
        <TriangleAlert aria-hidden />
        {t('skill-hub.feeds.stableOnly')}
      </p>
    </form>
  )
}

/** Tags (from stable skills) or skills to include, picked from a searchable list and shown as removable chips. */
function SelectionPicker({ kind, values, onChange }: { kind: 'tags' | 'skills'; values: string[]; onChange: (values: string[]) => void }) {
  const { t } = useText()
  const [query, setQuery] = useState('')
  const tags = useQuery({ ...tagsQuery, enabled: kind === 'tags' }).data ?? []
  const skills = useInfiniteQuery({ ...skillsQuery({ q: query, sort: 'name' }), enabled: kind === 'skills' }).data?.pages[0]?.items
  const options =
    kind === 'tags'
      ? tags.map((entry) => ({ value: entry.tag, label: `#${entry.tag}`, detail: String(entry.skills) }))
      : (skills ?? []).filter((skill) => skill.stable).map((skill) => ({ value: skill.name, label: skill.name, description: skill.description }))
  const toggle = (value: string) => onChange(values.includes(value) ? values.filter((entry) => entry !== value) : [...values, value])
  return (
    <div className="flex flex-wrap items-center gap-1.5">
      {values.map((value) => (
        <span key={value} className="inline-flex h-8 items-center gap-1 rounded-md bg-accent-soft pr-1 pl-2 font-mono text-xs text-accent-strong ring-1 ring-accent-line ring-inset">
          {kind === 'tags' ? `#${value}` : value}
          <button type="button" onClick={() => toggle(value)} aria-label={t('skill-hub.feeds.remove', { value })} className="flex size-6 items-center justify-center rounded hover:bg-accent-line/40">
            <X aria-hidden className="size-3.5" />
          </button>
        </span>
      ))}
      <Picker
        label={t(kind === 'tags' ? 'skill-hub.feeds.addTags' : 'skill-hub.feeds.addSkills')}
        options={options}
        selected={values}
        multiple
        onPick={toggle}
        onQueryChange={kind === 'skills' ? setQuery : undefined}
        placeholder={t('skill-hub.feeds.filter')}
        empty={t('skill-hub.feeds.noOptions')}
      >
        <Button size="sm" icon={<ChevronDown />}>
          {t(kind === 'tags' ? 'skill-hub.feeds.addTags' : 'skill-hub.feeds.addSkills')}
        </Button>
      </Picker>
    </div>
  )
}

