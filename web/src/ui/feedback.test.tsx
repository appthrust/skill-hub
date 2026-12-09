import { describe, expect, test } from 'bun:test'
import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { SkillHubApiError } from '../api/skill-hub'
import { I18nProvider } from '../i18n'
import { ActionError, errorMessageId, LoadFailed } from './feedback'

const render = (node: ReactNode, language: 'ja' | 'en' = 'ja') => renderToStaticMarkup(<I18nProvider language={language}>{node}</I18nProvider>)
const envelope = (code: string, message: string, details?: Record<string, unknown>) => ({ error: { code, message, ...(details ? { details } : {}) } })

describe('Skill Hub error feedback', () => {
  test('a 409 conflict explains itself and keeps the server reason as a hint', () => {
    const error = new SkillHubApiError(409, envelope('conflict', 'version is approved, not pending'))
    const html = render(<ActionError error={error} />)
    expect(html).toContain('role="alert"')
    expect(html).toContain('その間にほかの人が変更しました。いまの状態を表示しています。')
    expect(html).toContain('version is approved, not pending')
    expect(render(<ActionError error={error} />, 'en')).toContain('Someone changed this in the meantime.')
  })

  test('a 400 names the refused field after the localized summary; unknown errors stay generic', () => {
    const invalid = render(<ActionError error={new SkillHubApiError(400, envelope('invalid_request', 'reason must be 1..2048 characters', { path: 'reason' }))} />)
    expect(invalid).toContain('入力内容を確認してください。')
    expect(invalid).toContain('reason: reason must be 1..2048 characters')
    expect(render(<ActionError error={new Error('boom')} />)).toContain('操作を完了できませんでした')
  })

  test('a specific code wins over its status: feeds_disabled is a 409 that says feeds are off', () => {
    const error = new SkillHubApiError(409, envelope('feeds_disabled', 'feeds are disabled'))
    expect(errorMessageId(error)).toBe('skill-hub.errors.feedsDisabled')
    expect(render(<ActionError error={error} />)).toContain('管理者がフィードを無効にしています')
    expect(errorMessageId(new SkillHubApiError(403, envelope('forbidden', 'no')))).toBe('skill-hub.errors.forbidden')
    expect(errorMessageId(new SkillHubApiError(503, envelope('platform_unavailable', 'relay')))).toBe('skill-hub.errors.platformUnavailable')
  })

  test('a 401 load failure offers no retry; a store outage explains itself and offers one', () => {
    const denied = render(<LoadFailed error={new SkillHubApiError(401, envelope('unauthenticated', ''))} onRetry={() => {}} />)
    expect(denied).toContain('このアカウントでは Skill Hub を使えません')
    expect(denied).not.toContain('<button')
    const store = render(<LoadFailed error={new SkillHubApiError(503, envelope('skill_hub_store_unavailable', 'database unreachable'))} onRetry={() => {}} />)
    expect(store).toContain('もう一度読み込む')
    expect(store).toContain('データベースに一時的につながりません')
  })
})
