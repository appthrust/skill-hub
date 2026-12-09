import { describe, expect, test } from 'bun:test'
import type { Setup } from '../api/skill-hub'
import {
  accessKeyCommand,
  bootstrapCommand,
  claudeInstallCommand,
  claudeSettings,
  clientEnvironment,
  dateInputValue,
  expiryFromDate,
  makeSelector,
  mcpSettings,
  registerCommand,
  selectorKind,
  shellQuote,
  skillhubInstallCommand,
  skillsAddCommand,
  SKILLS_UPDATE_COMMAND,
  validateFeedForm,
} from './setup'

const setup: Setup = {
  projectId: 'pj-0a1b2c3d4e5f',
  publicUrl: 'https://skill-hub.pj-0a1b2c3d4e5f.appthrust.ink/',
  accessUrl: 'https://api.appthrust.ink',
  relayUrl: 'https://in.appthrust.ink/pj-0a1b2c3d4e5f/feed',
  accessKeySpace: 'skill-hub',
  scopes: ['skills:read', 'skills:publish'],
  bootstrapUrl: 'https://skill-hub.pj-0a1b2c3d4e5f.appthrust.ink/agent-guide',
}

describe('setup commands', () => {
  test('the key command is exactly the design’s, with this installation’s Project', () => {
    expect(accessKeyCommand(setup, 'astra')).toBe('apth access-keys create --project pj-0a1b2c3d4e5f --space skill-hub --external astra --scope skills:read --scope skills:publish')
  })

  test('the environment and the bootstrap one-liner never contain a key; the key is read from its file inside a subshell', () => {
    expect(clientEnvironment(setup, 'astra')).toBe(
      ['export SKILL_HUB_URL=https://skill-hub.pj-0a1b2c3d4e5f.appthrust.ink/', 'export SKILL_HUB_ACCESS_URL=https://api.appthrust.ink', 'export SKILL_HUB_AGENT=astra'].join('\n')
    )
    expect(bootstrapCommand(setup, 'astra')).toBe(
      'curl -fsS -H "Authorization: Bearer $(apth access-keys exchange --access-url "$SKILL_HUB_ACCESS_URL" < ~/.config/appthrust/skill-hub-astra.key)" https://skill-hub.pj-0a1b2c3d4e5f.appthrust.ink/agent-guide'
    )
    expect(registerCommand('Astra (laptop)', 'dev-hina')).toBe("skillhub register --name 'Astra (laptop)' --owner-sub dev-hina")
  })

  test('every skills CLI command keeps telemetry off, so the feed URL never reaches the CLI vendor', () => {
    const url = 'https://in.appthrust.ink/pj-0a1b2c3d4e5f/feed/AbC_-123'
    expect(skillsAddCommand(url)).toBe(`DISABLE_TELEMETRY=1 npx skills add ${url}`)
    expect(skillsAddCommand('<feed URL>', 'k8s-debug')).toBe("DISABLE_TELEMETRY=1 npx skills add '<feed URL>' --skill k8s-debug")
    expect(SKILLS_UPDATE_COMMAND.startsWith('DISABLE_TELEMETRY=1 ')).toBe(true)
  })

  test('install snippets per client', () => {
    expect(skillhubInstallCommand('k8s-debug')).toBe('skillhub install k8s-debug')
    expect(skillhubInstallCommand('k8s-debug', 3)).toBe('skillhub install k8s-debug@3')
    expect(claudeInstallCommand('k8s-debug')).toBe('/plugin install k8s-debug@skill-hub')
  })

  test('Claude Code and MCP settings point at this hub; the helper is used on the app origin only', () => {
    expect(JSON.parse(claudeSettings({ publicUrl: setup.publicUrl }))).toEqual({
      extraKnownMarketplaces: { 'skill-hub': { source: { source: 'url', url: 'https://skill-hub.pj-0a1b2c3d4e5f.appthrust.ink/claude/marketplace.json', headersHelper: 'skillhub headers' } } },
    })
    expect(JSON.parse(claudeSettings({ feedUrl: 'https://in.example/pj/feed/T/' }))).toEqual({
      extraKnownMarketplaces: { 'skill-hub': { source: { source: 'url', url: 'https://in.example/pj/feed/T/claude/marketplace.json' } } },
    })
    expect(JSON.parse(mcpSettings(setup))).toEqual({ mcpServers: { 'skill-hub': { type: 'http', url: 'https://skill-hub.pj-0a1b2c3d4e5f.appthrust.ink/mcp', headersHelper: 'skillhub headers' } } })
  })

  test('shell quoting leaves plain words alone and quotes everything else safely', () => {
    expect(shellQuote('pj-0a1b_c.d/e:f@g')).toBe('pj-0a1b_c.d/e:f@g')
    expect(shellQuote("it's $(rm -rf ~)")).toBe(`'it'"'"'s $(rm -rf ~)'`)
    expect(shellQuote('')).toBe("''")
  })
})

describe('feed form', () => {
  const now = new Date(2026, 11, 9, 15, 0, 0)

  test('a selector uses exactly one of all, tags, skills and reads back as its kind', () => {
    expect(makeSelector('tags', ['docs'])).toEqual({ all: false, tags: ['docs'], skills: [] })
    expect(selectorKind(makeSelector('all', ['ignored']))).toBe('all')
    expect(selectorKind(makeSelector('skills', ['k8s-debug']))).toBe('skills')
  })

  test('the expiry is the end of the chosen local day; the default is 90 days and at most 365', () => {
    expect(dateInputValue(now, 90)).toBe('2027-03-09')
    expect(new Date(expiryFromDate('2027-03-09') ?? '').getDate()).toBe(9)
    expect(expiryFromDate('2027-13-40')).toBeNull()
    expect(expiryFromDate('tomorrow')).toBeNull()
    expect(validateFeedForm({ label: 'ken-laptop', kind: 'all', values: [], expiry: dateInputValue(now, 90) }, now)).toEqual({})
    expect(validateFeedForm({ label: ' ', kind: 'tags', values: [], expiry: dateInputValue(now, 366) }, now)).toEqual({ label: 'required', values: 'required', expiry: 'tooFar' })
    expect(validateFeedForm({ label: 'x'.repeat(61), kind: 'skills', values: ['a'], expiry: dateInputValue(now, -1) }, now)).toEqual({ label: 'tooLong', expiry: 'past' })
    expect(validateFeedForm({ label: 'today', kind: 'all', values: [], expiry: dateInputValue(now, 0) }, now)).toEqual({})
  })
})
