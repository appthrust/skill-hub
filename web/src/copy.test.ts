import { createDashboardTranslator } from '@appthrust/platform-dashboard-i18n'
import { describe, expect, test } from 'bun:test'
import type { ActivityKind, FeedState, FileChange, ReviewState, SkillStatus } from './api/skill-hub'
import { catalogs } from './copy'
import { STATUS_FILTERS, PUBLISHER_KINDS, SKILL_SORTS } from './model/skills'
import { SETUP_TABS } from './routes/paths'

const placeholders = (text: string) => [...text.matchAll(/\{([A-Za-z][A-Za-z0-9_]*)\}/g)].map((match) => match[1]).sort()

// Every value the API can return, listed here so adding one to the API without wording fails this test.
const REVIEW_STATES: readonly ReviewState[] = ['pending', 'approved', 'rejected', 'yanked']
const SKILL_STATUSES: readonly SkillStatus[] = ['active', 'deprecated', 'archived']
const FEED_STATES: readonly FeedState[] = ['active', 'revoked', 'expired']
const FILE_CHANGES: readonly FileChange[] = ['added', 'removed', 'modified', 'mode']
const ACTIVITY_KINDS: readonly ActivityKind[] = [
  'published',
  'approved',
  'rejected',
  'yanked',
  'deprecated',
  'reactivated',
  'archived',
  'maintainers_changed',
  'agent_registered',
  'agent_disabled',
  'agent_enabled',
  'feed_created',
  'feed_revoked',
  'workspace_settings',
]

describe('Skill Hub copy catalogs', () => {
  const messages = catalogs.flatMap((catalog) => Object.entries(catalog))
  const ids = new Set(messages.map(([id]) => id))

  test('every message is namespaced, has English and Japanese, and keeps its placeholders in both', () => {
    for (const [id, message] of messages) {
      expect(id.startsWith('skill-hub.')).toBe(true)
      expect(message.defaultMessage.trim(), id).not.toBe('')
      const ja = message.translations.ja
      expect(ja?.trim(), id).toBeTruthy()
      expect(placeholders(ja ?? ''), id).toEqual(placeholders(message.defaultMessage))
    }
  })

  test('Japanese is written for Japanese readers, not left in English', () => {
    // Product names, client names and symbols may stay as they are; anything else needs Japanese text.
    const keepAsIs = /^(Skill Hub|日本語|English|Project|skills CLI|Claude Code|MCP|#\{tag\} \(\{count\}\))$/
    for (const [id, message] of messages) {
      const ja = message.translations.ja ?? ''
      if (keepAsIs.test(ja)) continue
      expect(/[\u3040-\u30ff\u4e00-\u9fff]/.test(ja), `${id}: ${ja}`).toBe(true)
    }
  })

  test('every enum value the API or the URL can carry has a name in both languages', () => {
    const expected = [
      ...REVIEW_STATES.map((value) => `skill-hub.review.state.${value}`),
      ...SKILL_STATUSES.map((value) => `skill-hub.skill.status.${value}`),
      ...SKILL_STATUSES.map((value) => `skill-hub.skill.changed.${value}`),
      ...FEED_STATES.map((value) => `skill-hub.feeds.state.${value}`),
      ...FILE_CHANGES.map((value) => `skill-hub.diff.change.${value}`),
      ...ACTIVITY_KINDS.map((value) => `skill-hub.activity.kind.${value}`),
      ...STATUS_FILTERS.map((value) => `skill-hub.skills.status.${value}`),
      ...PUBLISHER_KINDS.map((value) => `skill-hub.skills.publisher.${value}`),
      ...SKILL_SORTS.map((value) => `skill-hub.skills.sortBy.${value}`),
      ...SETUP_TABS.map((value) => `skill-hub.setup.tab.${value}`),
      ...(['all', 'tags', 'skills'] as const).flatMap((value) => [`skill-hub.feeds.kind.${value}`, `skill-hub.feeds.kindHint.${value}`]),
      ...(['invalid', 'past', 'tooFar'] as const).map((value) => `skill-hub.feeds.expiryError.${value}`),
    ]
    for (const id of expected) expect(ids.has(id), id).toBe(true)
  })

  test('every English source text is used by one id only (the dashboard catalogs key on it)', () => {
    const sources = messages.map(([, message]) => message.defaultMessage)
    expect(sources.filter((text, index) => sources.indexOf(text) !== index)).toEqual([])
  })

  test('ids are unique, so both languages build a translator', () => {
    expect(ids.size).toBe(messages.length)
    const ja = createDashboardTranslator('ja', catalogs)
    const en = createDashboardTranslator('en', catalogs)
    expect(ja.t('skill-hub.decision.approve')).toBe('承認して配信する')
    expect(en.t('skill-hub.decision.approve')).toBe('Approve and deliver')
    expect(ja.t('skill-hub.skill.pendingUpdate', { revision: 4 })).toBe('r4 がレビューを待っています')
    expect(en.t('skill-hub.form.tooLong', { max: 60 })).toBe('Use at most 60 characters.')
  })
})
