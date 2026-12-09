// "Install": one tab per client with the exact command for this skill. Only
// the stable revision reaches agents, so a skill without one says so instead.
// The skills CLI reads through a feed, whose URL is a secret shown once when
// it is created; the snippet names where to get it and keeps telemetry off.
import { useState } from 'react'
import type { Skill } from '../../api/skill-hub'
import { useText } from '../../i18n'
import { claudeInstallCommand, skillhubInstallCommand, skillsAddCommand } from '../../model/setup'
import { paths } from '../../routes/paths'
import { useSession } from '../../shell/use-session'
import { CodeBlock, HrefLink, Notice, Tabs } from '../../ui'

const LINK = 'font-medium text-accent-strong underline decoration-accent-line underline-offset-2 hover:decoration-accent'

export function InstallPanel({ skill }: { skill: Skill }) {
  const { t } = useText()
  const { workspace } = useSession()
  const [tab, setTab] = useState('skillhub')
  if (!skill.stable) return <Notice tone="warning">{t('skill-hub.install.noStable')}</Notice>
  const name = skill.name
  return (
    <Tabs
      compact
      label={t('skill-hub.install.clients')}
      value={tab}
      onValueChange={setTab}
      items={[
        {
          value: 'skillhub',
          label: 'skillhub',
          content: (
            <div className="space-y-2">
              <CodeBlock code={skillhubInstallCommand(name)} label={t('skill-hub.install.copyCommand')} />
              <p className="text-xs text-stone-500">{t('skill-hub.install.pin', { command: skillhubInstallCommand(name, skill.stable.revision) })}</p>
            </div>
          ),
        },
        {
          value: 'skills-cli',
          label: 'npx skills',
          content:
            workspace.feeds === 'disabled' ? (
              <Notice tone="warning">{t('skill-hub.install.feedsOff')}</Notice>
            ) : (
              <div className="space-y-2">
                <CodeBlock code={skillsAddCommand(t('skill-hub.install.feedPlaceholder'), name)} label={t('skill-hub.install.copyCommand')} />
                <p className="text-xs leading-relaxed text-stone-500">
                  {t('skill-hub.install.feedHint')}{' '}
                  <HrefLink href={paths.feeds({ create: true })} className={LINK}>
                    {t('skill-hub.install.createFeed')}
                  </HrefLink>
                </p>
              </div>
            ),
        },
        {
          value: 'claude-code',
          label: 'Claude Code',
          content: (
            <div className="space-y-2">
              <CodeBlock code={claudeInstallCommand(name)} label={t('skill-hub.install.copyCommand')} />
              <p className="text-xs leading-relaxed text-stone-500">
                {t('skill-hub.install.claudeHint')}{' '}
                <HrefLink href={paths.setup('claude-code')} className={LINK}>
                  {t('skill-hub.install.claudeSetup')}
                </HrefLink>
              </p>
            </div>
          ),
        },
      ]}
    />
  )
}
