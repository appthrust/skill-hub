// `/setup`: "Connect an agent", one tab per client. Each tab renders the
// exact commands with this installation's values (`GET /setup`). The page
// never creates or shows a key: `apth` prints the key once in the person's
// own terminal. The skills CLI cannot send a credential, so its tab leads to a
// feed and always keeps the CLI's telemetry off (the feed URL is a secret).
import { useSuspenseQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Bot, Rss, Server, SquareTerminal } from 'lucide-react'
import { useId, useState, type ReactNode } from 'react'
import { setupQuery } from '../../api/queries'
import type { Setup } from '../../api/skill-hub'
import { useText } from '../../i18n'
import {
  accessKeyCommand,
  AGENT_HANDLE_PATTERN,
  bootstrapCommand,
  claudeInstallCommand,
  claudeSettings,
  clientEnvironment,
  exportCommands,
  keyFile,
  mcpSettings,
  mcpUrl,
  registerCommand,
  SKILLS_UPDATE_COMMAND,
  skillsAddCommand,
} from '../../model/setup'
import { paths, SETUP_TABS, type SetupTab } from '../../routes/paths'
import { useSession } from '../../shell/use-session'
import { Button, CodeBlock, Field, HrefLink, Notice, PageHeader, Tabs, TextInput, useDocumentTitle } from '../../ui'
import { CreateFeedDialog } from '../feeds/feed-dialog'

export function validateSetupSearch(raw: Record<string, unknown>): { tab?: SetupTab } {
  const tab = SETUP_TABS.find((value) => value === raw.tab)
  return tab && tab !== 'skillhub' ? { tab } : {}
}

const LINK = 'font-medium text-accent-strong underline decoration-accent-line underline-offset-2 hover:decoration-accent'

export function SetupPage({ tab = 'skillhub' }: { tab?: SetupTab }) {
  const { t } = useText()
  useDocumentTitle(t('skill-hub.setup.title'))
  const setup = useSuspenseQuery(setupQuery).data
  const navigate = useNavigate()
  const icon: Record<SetupTab, ReactNode> = { skillhub: <SquareTerminal aria-hidden />, 'skills-cli': <Rss aria-hidden />, 'claude-code': <Bot aria-hidden />, mcp: <Server aria-hidden /> }
  const content: Record<SetupTab, ReactNode> = {
    skillhub: <SkillhubTab setup={setup} />,
    'skills-cli': <SkillsCliTab />,
    'claude-code': <ClaudeTab setup={setup} />,
    mcp: <McpTab setup={setup} />,
  }
  return (
    <div className="mx-auto max-w-4xl px-4 py-6 sm:px-6 sm:py-8">
      <PageHeader title={t('skill-hub.setup.title')} lead={t('skill-hub.setup.lead')} />
      <dl className="mb-6 grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 rounded-lg border border-line bg-stone-50/60 px-4 py-3 text-xs">
        <dt className="text-stone-500">{t('skill-hub.setup.project')}</dt>
        <dd className="truncate font-mono text-stone-800">{setup.projectId}</dd>
        <dt className="text-stone-500">{t('skill-hub.setup.publicUrl')}</dt>
        <dd className="truncate font-mono text-stone-800">{setup.publicUrl}</dd>
        <dt className="text-stone-500">{t('skill-hub.setup.accessUrl')}</dt>
        <dd className="truncate font-mono text-stone-800">{setup.accessUrl}</dd>
      </dl>
      <Tabs
        label={t('skill-hub.setup.clients')}
        value={tab}
        onValueChange={(next) => {
          const value = SETUP_TABS.find((candidate) => candidate === next)
          if (value) void navigate({ to: '/setup', search: value === 'skillhub' ? {} : { tab: value }, replace: true, resetScroll: false })
        }}
        items={SETUP_TABS.map((value) => ({
          value,
          label: (
            <>
              {icon[value]}
              {t(`skill-hub.setup.tab.${value}`)}
            </>
          ),
          content: content[value],
        }))}
      />
    </div>
  )
}

function Steps({ children }: { children: ReactNode }) {
  return <ol className="space-y-6">{children}</ol>
}

function Step({ number, title, body, children }: { number: number; title: string; body?: ReactNode; children?: ReactNode }) {
  return (
    <li className="flex gap-3">
      <span aria-hidden className="mt-0.5 grid size-6 shrink-0 place-items-center rounded-full bg-accent-soft text-xs font-semibold text-accent-strong ring-1 ring-accent-line ring-inset">
        {number}
      </span>
      <div className="min-w-0 flex-1">
        <h3 className="text-sm font-semibold text-stone-900">{title}</h3>
        {body ? <div className="mt-0.5 max-w-prose text-sm leading-relaxed text-stone-600">{body}</div> : null}
        {children ? <div className="mt-3 space-y-2">{children}</div> : null}
      </div>
    </li>
  )
}

function SkillhubTab({ setup }: { setup: Setup }) {
  const { t } = useText()
  const { me } = useSession()
  const ids = { handle: useId(), name: useId() }
  const [handle, setHandle] = useState('my-agent')
  const [name, setName] = useState('')
  const valid = AGENT_HANDLE_PATTERN.test(handle)
  const shown = valid ? handle : 'my-agent'
  return (
    <Steps>
      <Step number={1} title={t('skill-hub.setup.skillhub.handleTitle')} body={t('skill-hub.setup.skillhub.handleBody')}>
        <div className="grid gap-3 sm:grid-cols-2">
          <Field id={ids.handle} label={t('skill-hub.setup.skillhub.handle')} hint={t('skill-hub.setup.skillhub.handleHint')} error={valid ? undefined : t('skill-hub.setup.skillhub.handleInvalid')}>
            <TextInput id={ids.handle} value={handle} invalid={!valid} autoComplete="off" spellCheck={false} className="font-mono" onChange={(event) => setHandle(event.target.value.trim())} />
          </Field>
          <Field id={ids.name} label={t('skill-hub.setup.skillhub.name')} hint={t('skill-hub.setup.skillhub.nameHint')}>
            <TextInput id={ids.name} value={name} placeholder={shown} autoComplete="off" onChange={(event) => setName(event.target.value)} />
          </Field>
        </div>
      </Step>
      <Step number={2} title={t('skill-hub.setup.skillhub.keyTitle')} body={t('skill-hub.setup.skillhub.keyBody', { file: keyFile(shown) })}>
        <CodeBlock code={`mkdir -p ~/.config/appthrust && chmod 700 ~/.config/appthrust\n${accessKeyCommand(setup, shown)}`} caption="bash" />
        <p className="text-xs text-stone-500">{t('skill-hub.setup.skillhub.keyNever')}</p>
      </Step>
      <Step number={3} title={t('skill-hub.setup.skillhub.envTitle')} body={t('skill-hub.setup.skillhub.envBody')}>
        <CodeBlock code={clientEnvironment(setup, shown)} caption="bash" />
      </Step>
      <Step number={4} title={t('skill-hub.setup.skillhub.bootstrapTitle')} body={t('skill-hub.setup.skillhub.bootstrapBody')}>
        <CodeBlock code={bootstrapCommand(setup, shown)} caption="bash" />
      </Step>
      <Step number={5} title={t('skill-hub.setup.skillhub.registerTitle')} body={t('skill-hub.setup.skillhub.registerBody', { name: me.name })}>
        <CodeBlock code={registerCommand(name.trim() || shown, me.sub)} caption="bash" />
        <p className="text-xs text-stone-500">
          {t('skill-hub.setup.skillhub.afterRegister')}{' '}
          <HrefLink href={paths.agents} className={LINK}>
            {t('skill-hub.setup.skillhub.seeAgents')}
          </HrefLink>
        </p>
      </Step>
    </Steps>
  )
}

function SkillsCliTab() {
  const { t } = useText()
  const { workspace } = useSession()
  const [creating, setCreating] = useState(false)
  if (workspace.feeds === 'disabled')
    return (
      <div className="space-y-4">
        <Notice tone="warning" title={t('skill-hub.feeds.disabledTitle')}>
          {t('skill-hub.setup.cli.disabledBody')}
        </Notice>
        <CodeBlock code={exportCommands()} caption="bash" />
      </div>
    )
  return (
    <div className="space-y-6">
      <Notice tone="warning" title={t('skill-hub.setup.cli.secretTitle')}>
        {t('skill-hub.setup.cli.secretBody')}
      </Notice>
      <Steps>
        <Step number={1} title={t('skill-hub.setup.cli.feedTitle')} body={t('skill-hub.setup.cli.feedBody')}>
          <div className="flex flex-wrap items-center gap-2">
            <Button tone="primary" icon={<Rss />} onClick={() => setCreating(true)}>
              {t('skill-hub.feeds.create')}
            </Button>
            <HrefLink href={paths.feeds()} className={`text-sm ${LINK}`}>
              {t('skill-hub.setup.cli.manageFeeds')}
            </HrefLink>
          </div>
        </Step>
        <Step number={2} title={t('skill-hub.setup.cli.addTitle')} body={t('skill-hub.setup.cli.addBody')}>
          <CodeBlock code={skillsAddCommand(t('skill-hub.install.feedPlaceholder'))} caption="bash" />
        </Step>
        <Step number={3} title={t('skill-hub.setup.cli.updateTitle')} body={t('skill-hub.setup.cli.updateBody')}>
          <CodeBlock code={SKILLS_UPDATE_COMMAND} caption="bash" />
        </Step>
        <Step number={4} title={t('skill-hub.setup.cli.exportTitle')} body={t('skill-hub.setup.cli.exportBody')}>
          <CodeBlock code={exportCommands()} caption="bash" />
        </Step>
      </Steps>
      <CreateFeedDialog open={creating} onOpenChange={setCreating} />
    </div>
  )
}

function ClaudeTab({ setup }: { setup: Setup }) {
  const { t } = useText()
  const { workspace } = useSession()
  return (
    <Steps>
      <Step number={1} title={t('skill-hub.setup.claude.settingsTitle')} body={t('skill-hub.setup.claude.settingsBody')}>
        <CodeBlock code={claudeSettings({ publicUrl: setup.publicUrl })} caption="~/.claude/settings.json" />
        <p className="text-xs leading-relaxed text-stone-500">
          {t('skill-hub.setup.claude.helperHint')}{' '}
          <HrefLink href={paths.setup()} className={LINK}>
            {t('skill-hub.setup.tab.skillhub')}
          </HrefLink>
        </p>
      </Step>
      <Step number={2} title={t('skill-hub.setup.claude.installTitle')} body={t('skill-hub.setup.claude.installBody')}>
        <CodeBlock code={claudeInstallCommand('<skill>')} caption="Claude Code" />
      </Step>
      {workspace.feeds === 'enabled' ? (
        <Step number={3} title={t('skill-hub.setup.claude.feedTitle')} body={t('skill-hub.setup.claude.feedBody')}>
          <CodeBlock code={claudeSettings({ feedUrl: t('skill-hub.install.feedPlaceholder') })} caption="~/.claude/settings.json" />
          <HrefLink href={paths.feeds({ create: true })} className={`text-sm ${LINK}`}>
            {t('skill-hub.install.createFeed')}
          </HrefLink>
        </Step>
      ) : null}
    </Steps>
  )
}

function McpTab({ setup }: { setup: Setup }) {
  const { t } = useText()
  return (
    <Steps>
      <Step number={1} title={t('skill-hub.setup.mcp.urlTitle')} body={t('skill-hub.setup.mcp.urlBody')}>
        <CodeBlock code={mcpUrl(setup)} />
      </Step>
      <Step number={2} title={t('skill-hub.setup.mcp.configTitle')} body={t('skill-hub.setup.mcp.configBody')}>
        <CodeBlock code={mcpSettings(setup)} caption=".mcp.json" />
        <p className="text-xs leading-relaxed text-stone-500">{t('skill-hub.setup.mcp.helperHint')}</p>
      </Step>
      <Step number={3} title={t('skill-hub.setup.mcp.toolsTitle')}>
        <ul className="grid gap-1.5 text-sm sm:grid-cols-2">
          {(['search_skills', 'get_skill', 'read_skill_file', 'skill_status', 'publish_skill', 'report_feedback'] as const).map((tool) => (
            <li key={tool} className="flex items-baseline gap-2">
              <code className="font-mono text-xs text-stone-800">{tool}</code>
              <span className="text-xs text-stone-500">{t(`skill-hub.setup.mcp.tool.${tool}`)}</span>
            </li>
          ))}
        </ul>
        <p className="text-xs text-stone-500">{t('skill-hub.setup.mcp.publishNote')}</p>
      </Step>
    </Steps>
  )
}

