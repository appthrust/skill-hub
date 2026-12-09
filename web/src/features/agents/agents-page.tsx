// `/agents`: the agents that publish and fetch here, each with the person
// accountable for it, when it was last seen and how many skills it publishes.
// An agent registers itself with its key and claims an owner; Admins correct
// the owner and disable or enable an agent (a disabled agent's key is refused).
import { useQuery } from '@tanstack/react-query'
import { Bot, Plug, Power, PowerOff, UserRoundPen } from 'lucide-react'
import { useState } from 'react'
import { agentsQuery, peopleQuery, useAgentMutations } from '../../api/queries'
import type { Agent } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { paths } from '../../routes/paths'
import { useSession } from '../../shell/use-session'
import { ActionError, Avatar, Badge, Button, ConfirmDialog, EmptyState, formatDateTime, formatRelative, LinkButton, LoadFailed, Loading, PageHeader, Picker, Section, showToast, useDocumentTitle } from '../../ui'
import { ActorLine } from '../actors/actor'

export function AgentsPage() {
  const { t } = useText()
  useDocumentTitle(t('skill-hub.agents.title'))
  const query = useQuery(agentsQuery)
  const { update } = useAgentMutations()
  const [disabling, setDisabling] = useState<Agent | null>(null)
  const active = query.data?.filter((agent) => !agent.disabled) ?? []
  const disabled = query.data?.filter((agent) => agent.disabled) ?? []
  return (
    <div className="mx-auto max-w-4xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader
        title={t('skill-hub.agents.title')}
        lead={t('skill-hub.agents.lead')}
        actions={
          <LinkButton href={paths.setup()} icon={<Plug />}>
            {t('skill-hub.nav.setup')}
          </LinkButton>
        }
      />
      {update.error && !disabling ? <ActionError error={update.error} className="mb-4" /> : null}
      {query.isPending ? (
        <Loading />
      ) : query.isError ? (
        <LoadFailed error={query.error} onRetry={() => void query.refetch()} />
      ) : active.length === 0 && disabled.length === 0 ? (
        <EmptyState
          icon={<Bot />}
          title={t('skill-hub.agents.emptyTitle')}
          body={t('skill-hub.agents.emptyBody')}
          action={
            <LinkButton href={paths.setup()} tone="primary" icon={<Plug />}>
              {t('skill-hub.nav.setup')}
            </LinkButton>
          }
        />
      ) : (
        <>
          {active.length > 0 ? (
            <ul className="divide-y divide-stone-100 rounded-lg border border-line bg-white">
              {active.map((agent) => (
                <AgentRow key={agent.id} agent={agent} onDisable={() => (update.reset(), setDisabling(agent))} />
              ))}
            </ul>
          ) : (
            <p className="rounded-lg border border-dashed border-stone-300 px-4 py-6 text-center text-sm text-stone-500">{t('skill-hub.agents.noActive')}</p>
          )}
          {disabled.length > 0 ? (
            <Section title={t('skill-hub.agents.disabledTitle')} lead={t('skill-hub.agents.disabledLead')}>
              <ul className="divide-y divide-stone-100 rounded-lg border border-line bg-stone-50/60">
                {disabled.map((agent) => (
                  <AgentRow key={agent.id} agent={agent} onDisable={() => undefined} />
                ))}
              </ul>
            </Section>
          ) : null}
        </>
      )}
      <ConfirmDialog
        open={disabling !== null}
        onOpenChange={(open) => !open && setDisabling(null)}
        title={t('skill-hub.agents.disableTitle', { name: disabling?.name ?? '' })}
        body={t('skill-hub.agents.disableBody', { handle: disabling?.handle ?? '' })}
        confirmLabel={t('skill-hub.agents.disable')}
        tone="danger"
        pending={update.isPending}
        error={update.error}
        onConfirm={() =>
          disabling &&
          update.mutate(
            { id: disabling.id, input: { disabled: true } },
            {
              onSuccess: () => {
                showToast({ tone: 'success', title: t('skill-hub.agents.disabledToast', { name: disabling.name }) })
                setDisabling(null)
              },
            }
          )
        }
      />
    </div>
  )
}

function AgentRow({ agent, onDisable }: { agent: Agent; onDisable: () => void }) {
  const { t, locale } = useText()
  const { isAdmin } = useSession()
  const { update } = useAgentMutations()
  return (
    <li className="px-4 py-3.5 sm:px-5">
      <div className="flex flex-wrap items-start gap-3">
        <Avatar person={{ name: agent.name, kind: 'agent' }} size="md" />
        <div className="min-w-0 flex-1">
          <p className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span className="text-sm font-semibold text-stone-900">{agent.name}</span>
            <span className="font-mono text-xs text-stone-500">@{agent.handle}</span>
            {agent.disabled ? <Badge tone="bad">{t('skill-hub.agents.disabled')}</Badge> : null}
            {agent.registeredByKey !== null ? (
              <Badge title={t('skill-hub.agents.selfRegisteredHint', { key: agent.registeredByKey })}>{t('skill-hub.agents.selfRegistered')}</Badge>
            ) : null}
          </p>
          <p className="mt-1 flex flex-wrap items-center gap-1.5 text-xs text-stone-600">
            <span>{agent.registeredByKey !== null ? t('skill-hub.agents.ownerClaimed') : t('skill-hub.agents.owner')}</span>
            <ActorLine person={agent.owner} />
          </p>
          {agent.description ? <p className="mt-1.5 max-w-prose text-[13px] leading-relaxed text-stone-700">{agent.description}</p> : null}
          <p className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs text-stone-500">
            {agent.lastSeenAt ? (
              <time dateTime={agent.lastSeenAt} title={formatDateTime(agent.lastSeenAt, locale)}>
                {t('skill-hub.agents.lastSeen', { time: formatRelative(agent.lastSeenAt, locale) })}
              </time>
            ) : (
              <span>{t('skill-hub.agents.neverSeen')}</span>
            )}
            <span>{t('skill-hub.agents.published', { count: agent.publishedSkills })}</span>
          </p>
        </div>
        {isAdmin ? (
          <div className="flex flex-wrap items-center gap-1">
            <OwnerPicker agent={agent} />
            {agent.disabled ? (
              <Button
                size="sm"
                tone="ghost"
                icon={<Power />}
                loading={update.isPending}
                onClick={() => update.mutate({ id: agent.id, input: { disabled: false } }, { onSuccess: () => showToast({ tone: 'success', title: t('skill-hub.agents.enabledToast', { name: agent.name }) }) })}
              >
                {t('skill-hub.agents.enable')}
              </Button>
            ) : (
              <Button size="sm" tone="ghost" icon={<PowerOff />} onClick={onDisable}>
                {t('skill-hub.agents.disable')}
              </Button>
            )}
          </div>
        ) : null}
      </div>
    </li>
  )
}

/** Admin: pick the person accountable for the agent from the people who have signed in. */
function OwnerPicker({ agent }: { agent: Agent }) {
  const { t } = useText()
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState(false)
  const people = useQuery({ ...peopleQuery(query), enabled: open })
  const { update } = useAgentMutations()
  return (
    <Picker
      label={t('skill-hub.agents.changeOwner')}
      open={open}
      onOpenChange={setOpen}
      options={(people.data ?? []).map((person) => ({ value: person.sub, label: person.name, keywords: person.sub }))}
      selected={[agent.owner.sub]}
      onQueryChange={setQuery}
      placeholder={t('skill-hub.agents.searchPeople')}
      empty={people.isPending ? t('skill-hub.common.loading') : t('skill-hub.agents.noPeople')}
      align="end"
      onPick={(sub) => {
        if (sub === agent.owner.sub) return
        update.mutate(
          { id: agent.id, input: { ownerSub: sub } },
          { onSuccess: (next) => showToast({ tone: 'success', title: t('skill-hub.agents.ownerChanged', { name: agent.name, owner: next.owner.name }) }), onError: () => showToast({ tone: 'error', title: t('skill-hub.agents.ownerFailed') }) }
        )
      }}
    >
      <Button size="sm" tone="ghost" icon={<UserRoundPen />} loading={update.isPending}>
        {t('skill-hub.agents.changeOwner')}
      </Button>
    </Picker>
  )
}
