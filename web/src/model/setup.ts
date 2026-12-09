// The exact commands and settings blocks the setup page, the feed dialog and
// the install snippets render, built from this installation's values
// (`GET /setup`). Nothing here creates or holds a key.
import type { FeedSelector, Setup } from '../api/skill-hub'

/** An agent's handle = its key's external subject (design "Agent"). */
export const AGENT_HANDLE_PATTERN = /^[a-z][a-z0-9-]{1,30}$/
/** Name of the Claude Code marketplace (`marketplace.json` `name`). */
export const MARKETPLACE_NAME = 'skill-hub'
export const FEED_LABEL_MAX = 60
export const FEED_DEFAULT_DAYS = 90
export const FEED_MAX_DAYS = 365
export const TAG_PATTERN = /^[a-z0-9-]{1,24}$/

/** POSIX single quotes when a value needs them; plain words stay readable. */
export function shellQuote(value: string): string {
  return /^[A-Za-z0-9_./:@=+-]+$/.test(value) ? value : `'${value.replaceAll("'", `'"'"'`)}'`
}

/** Where `skillhub` reads an agent's key by default (API.md "Client environment"). */
export function keyFile(handle: string): string {
  return `~/.config/appthrust/skill-hub-${handle}.key`
}

/** `apth access-keys create` for one agent, exactly as the design names it. */
export function accessKeyCommand(setup: Pick<Setup, 'projectId' | 'accessKeySpace' | 'scopes'>, handle: string): string {
  return [
    'apth access-keys create',
    `--project ${shellQuote(setup.projectId)}`,
    `--space ${shellQuote(setup.accessKeySpace)}`,
    `--external ${shellQuote(handle)}`,
    ...setup.scopes.map((scope) => `--scope ${shellQuote(scope)}`),
  ].join(' ')
}

/** The environment `skillhub` reads (API.md "Client environment"). */
export function clientEnvironment(setup: Pick<Setup, 'publicUrl' | 'accessUrl'>, handle: string): string {
  return [`export SKILL_HUB_URL=${shellQuote(setup.publicUrl)}`, `export SKILL_HUB_ACCESS_URL=${shellQuote(setup.accessUrl)}`, `export SKILL_HUB_AGENT=${shellQuote(handle)}`].join('\n')
}

/**
 * The bootstrap one-liner: exchange the saved key for a short-lived assertion
 * in a subshell and read the agent protocol (`bootstrapUrl`), which tells the
 * agent how to install the `skill-hub` skill and register. The key and the
 * assertion never appear on screen or in shell history.
 */
export function bootstrapCommand(setup: Pick<Setup, 'bootstrapUrl'>, handle: string): string {
  return `curl -fsS -H "Authorization: Bearer $(apth access-keys exchange --access-url "$SKILL_HUB_ACCESS_URL" < ${keyFile(handle)})" ${shellQuote(setup.bootstrapUrl)}`
}

/** The registration the agent runs once `skillhub` is installed; `ownerSub` is the person setting it up. */
export function registerCommand(name: string, ownerSub: string): string {
  return `skillhub register --name ${shellQuote(name)} --owner-sub ${shellQuote(ownerSub)}`
}

/** Telemetry stays off: the skills CLI would otherwise send the feed URL (a secret) to its vendor. */
export function skillsAddCommand(source: string, skill?: string): string {
  return `DISABLE_TELEMETRY=1 npx skills add ${shellQuote(source)}${skill ? ` --skill ${shellQuote(skill)}` : ''}`
}

export const SKILLS_UPDATE_COMMAND = 'DISABLE_TELEMETRY=1 npx skills update'

export function skillhubInstallCommand(name: string, revision?: number): string {
  return `skillhub install ${shellQuote(revision === undefined ? name : `${name}@${revision}`)}`
}

export function claudeInstallCommand(name: string): string {
  return `/plugin install ${name}@${MARKETPLACE_NAME}`
}

/** `~/.claude/settings.json` block: the hub's marketplace; with `skillhub headers` on the app origin, or a feed URL without a helper. */
export function claudeSettings(source: { publicUrl: string } | { feedUrl: string }): string {
  const marketplace =
    'publicUrl' in source
      ? { source: 'url', url: `${trimSlash(source.publicUrl)}/claude/marketplace.json`, headersHelper: 'skillhub headers' }
      : { source: 'url', url: `${trimSlash(source.feedUrl)}/claude/marketplace.json` }
  return JSON.stringify({ extraKnownMarketplaces: { [MARKETPLACE_NAME]: { source: marketplace } } }, null, 2)
}

/** MCP client configuration (`.mcp.json` / Claude Code): the hub's Streamable HTTP endpoint with the header helper. */
export function mcpSettings(setup: Pick<Setup, 'publicUrl'>): string {
  return JSON.stringify({ mcpServers: { [MARKETPLACE_NAME]: { type: 'http', url: mcpUrl(setup), headersHelper: 'skillhub headers' } } }, null, 2)
}

export function mcpUrl(setup: Pick<Setup, 'publicUrl'>): string {
  return `${trimSlash(setup.publicUrl)}/mcp`
}

/** For a machine that must not hold a feed URL: plain directories, then the local path. */
export function exportCommands(): string {
  return ['skillhub export ~/skill-hub-export', 'DISABLE_TELEMETRY=1 npx skills add ~/skill-hub-export'].join('\n')
}

function trimSlash(url: string): string {
  return url.replace(/\/+$/, '')
}

// --- Feeds -------------------------------------------------------------------------

export type SelectorKind = 'all' | 'tags' | 'skills'

export function selectorKind(selector: FeedSelector): SelectorKind {
  if (selector.all) return 'all'
  return selector.tags.length > 0 ? 'tags' : 'skills'
}

export function makeSelector(kind: SelectorKind, values: readonly string[]): FeedSelector {
  return { all: kind === 'all', tags: kind === 'tags' ? [...values] : [], skills: kind === 'skills' ? [...values] : [] }
}

/** `YYYY-MM-DD` of `now` + `days` in local time, for the expiry date input. */
export function dateInputValue(now: Date, days: number): string {
  const date = new Date(now.getFullYear(), now.getMonth(), now.getDate() + days)
  const pad = (value: number) => String(value).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
}

/** The end of the chosen local day as RFC 3339 UTC, or null for a malformed date. */
export function expiryFromDate(value: string): string | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
  if (!match) return null
  const [year, month, day] = [Number(match[1]), Number(match[2]), Number(match[3])]
  const date = new Date(year, month - 1, day, 23, 59, 59)
  // `Date` rolls 2027-13-40 over into 2028; such a value is not a date.
  return date.getFullYear() === year && date.getMonth() === month - 1 && date.getDate() === day ? date.toISOString() : null
}

export type FeedFormErrors = { label?: 'required' | 'tooLong'; values?: 'required'; expiry?: 'invalid' | 'past' | 'tooFar' }

/** Mirrors the server's rules (design "Feed") so the dialog explains them before sending. */
export function validateFeedForm(form: { label: string; kind: SelectorKind; values: readonly string[]; expiry: string }, now: Date): FeedFormErrors {
  const errors: FeedFormErrors = {}
  const label = form.label.trim()
  if (!label) errors.label = 'required'
  else if (Array.from(label).length > FEED_LABEL_MAX) errors.label = 'tooLong'
  if (form.kind !== 'all' && form.values.length === 0) errors.values = 'required'
  const expiry = expiryFromDate(form.expiry)
  if (!expiry) errors.expiry = 'invalid'
  else if (Date.parse(expiry) <= now.getTime()) errors.expiry = 'past'
  else if (form.expiry > dateInputValue(now, FEED_MAX_DAYS)) errors.expiry = 'tooFar'
  return errors
}
