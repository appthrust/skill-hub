// `/settings`: the workspace's name and its two policies, for Admins. Whether
// an agent's publish waits for a person (review, the default) or reaches
// agents at once (direct), and whether feeds work at all.
import { Save } from 'lucide-react'
import { useId, useState, type FormEvent, type ReactNode } from 'react'
import { useUpdateWorkspace } from '../../api/queries'
import type { AgentPublish, FeedsSetting, Workspace } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { useSession } from '../../shell/use-session'
import { ActionError, Button, cn, Field, Notice, PageHeader, showToast, TextInput, useDocumentTitle } from '../../ui'

const NAME_MAX = 80

export function SettingsPage() {
  const { t } = useText()
  useDocumentTitle(t('skill-hub.settings.title'))
  const { workspace, isAdmin } = useSession()
  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader title={t('skill-hub.settings.title')} lead={t('skill-hub.settings.lead')} />
      {isAdmin ? <SettingsForm key={JSON.stringify(workspace)} workspace={workspace} /> : <Notice tone="warning" title={t('skill-hub.settings.adminOnly')} />}
    </div>
  )
}

function Choice<T extends string>({ name, value, current, title, body, onChange }: { name: string; value: T; current: T; title: string; body: ReactNode; onChange: (value: T) => void }) {
  return (
    <label
      className={cn(
        'flex cursor-pointer items-start gap-3 rounded-lg border px-4 py-3 has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-accent',
        current === value ? 'border-accent bg-accent-soft/60' : 'border-line bg-white hover:border-stone-300'
      )}
    >
      <input type="radio" name={name} value={value} checked={current === value} onChange={() => onChange(value)} className="mt-1 accent-[var(--color-accent)]" />
      <span>
        <span className="block text-sm font-medium text-stone-900">{title}</span>
        <span className="mt-0.5 block text-[13px] leading-relaxed text-stone-600">{body}</span>
      </span>
    </label>
  )
}

function SettingsForm({ workspace }: { workspace: Workspace }) {
  const { t } = useText()
  const update = useUpdateWorkspace()
  const ids = { name: useId(), publish: useId(), feeds: useId() }
  const [name, setName] = useState(workspace.name)
  const [agentPublish, setAgentPublish] = useState<AgentPublish>(workspace.agentPublish)
  const [feeds, setFeeds] = useState<FeedsSetting>(workspace.feeds)
  const trimmed = name.trim()
  const nameError = !trimmed ? t('skill-hub.form.required') : Array.from(trimmed).length > NAME_MAX ? t('skill-hub.form.tooLong', { max: NAME_MAX }) : undefined
  const changed = trimmed !== workspace.name || agentPublish !== workspace.agentPublish || feeds !== workspace.feeds
  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (nameError || !changed) return
    update.mutate(
      {
        ...(trimmed !== workspace.name ? { name: trimmed } : {}),
        ...(agentPublish !== workspace.agentPublish ? { agentPublish } : {}),
        ...(feeds !== workspace.feeds ? { feeds } : {}),
      },
      { onSuccess: () => showToast({ tone: 'success', title: t('skill-hub.settings.saved') }) }
    )
  }
  return (
    <form noValidate onSubmit={submit} className="space-y-8">
      <Field id={ids.name} label={t('skill-hub.settings.name')} hint={t('skill-hub.settings.nameHint')} error={nameError} required>
        <TextInput id={ids.name} value={name} invalid={Boolean(nameError)} onChange={(event) => setName(event.target.value)} className="sm:max-w-sm" />
      </Field>
      <fieldset>
        <legend className="text-sm font-medium text-stone-800">{t('skill-hub.settings.agentPublish')}</legend>
        <div className="mt-2 space-y-2">
          <Choice name={ids.publish} value="review" current={agentPublish} onChange={setAgentPublish} title={t('skill-hub.settings.publish.review')} body={t('skill-hub.settings.publish.reviewBody')} />
          <Choice name={ids.publish} value="direct" current={agentPublish} onChange={setAgentPublish} title={t('skill-hub.settings.publish.direct')} body={t('skill-hub.settings.publish.directBody')} />
        </div>
        {agentPublish === 'direct' && workspace.agentPublish !== 'direct' ? (
          <Notice tone="warning" className="mt-3">
            {t('skill-hub.settings.publish.directWarn')}
          </Notice>
        ) : null}
      </fieldset>
      <fieldset>
        <legend className="text-sm font-medium text-stone-800">{t('skill-hub.settings.feeds')}</legend>
        <div className="mt-2 space-y-2">
          <Choice name={ids.feeds} value="enabled" current={feeds} onChange={setFeeds} title={t('skill-hub.settings.feedsOn')} body={t('skill-hub.settings.feedsOnBody')} />
          <Choice name={ids.feeds} value="disabled" current={feeds} onChange={setFeeds} title={t('skill-hub.settings.feedsOff')} body={t('skill-hub.settings.feedsOffBody')} />
        </div>
      </fieldset>
      {update.error ? <ActionError error={update.error} /> : null}
      <div className="flex justify-end border-t border-line pt-4">
        <Button type="submit" tone="primary" icon={<Save />} loading={update.isPending} disabled={!changed || Boolean(nameError)}>
          {t('skill-hub.common.save')}
        </Button>
      </div>
    </form>
  )
}
