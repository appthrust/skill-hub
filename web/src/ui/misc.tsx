import { Bot, Rss } from 'lucide-react'
import type { ActorKind } from '../api/skill-hub'
import type { ReactNode } from 'react'
import { cn } from './cn'

const AVATAR_SIZE = { xs: 'size-5 text-[9px]', sm: 'size-6 text-[10px]', md: 'size-8 text-xs', lg: 'size-16 text-xl' } as const
const AGENT_GLYPH = { xs: 'size-3', sm: 'size-3.5', md: 'size-4.5', lg: 'size-9' } as const

/**
 * Up to two initials: the first letters of the first two words of a Latin name
 * ("Ada Lovelace" → "AL"), else the first character ("山田 太郎" → "山").
 */
export function initialsOf(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean)
  const first = Array.from(words[0] ?? '')[0]
  if (!first) return '?'
  const second = Array.from(words[1] ?? '')[0]
  return /^[A-Za-z]$/.test(first) && second && /^[A-Za-z]$/.test(second) ? `${first}${second}`.toUpperCase() : first.toUpperCase()
}

/**
 * Initials badge for a person. An agent (`kind: 'agent'`) is a dark rounded
 * square with a robot glyph and a feed a link glyph, so neither reads as a
 * person at any size. `label` names the badge for tooltips and screen readers
 * where no name sits beside it.
 */
export function Avatar({ person, size = 'md', label }: { person: { name: string; kind?: ActorKind }; size?: keyof typeof AVATAR_SIZE; label?: string }) {
  if (person.kind === 'agent' || person.kind === 'feed') {
    const Glyph = person.kind === 'agent' ? Bot : Rss
    return (
      <span
        role={label ? 'img' : undefined}
        aria-label={label}
        aria-hidden={label ? undefined : true}
        title={label}
        className={cn(
          'inline-flex shrink-0 items-center justify-center rounded-[28%] ring-1 ring-inset',
          person.kind === 'agent' ? 'bg-stone-800 text-white ring-stone-900/10' : 'bg-amber-100 text-busy-ink ring-amber-200',
          AVATAR_SIZE[size]
        )}
      >
        <Glyph aria-hidden className={AGENT_GLYPH[size]} strokeWidth={2.25} />
      </span>
    )
  }
  return (
    <span
      aria-hidden={label ? undefined : true}
      role={label ? 'img' : undefined}
      aria-label={label}
      title={label}
      className={cn('inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-accent-soft font-semibold text-accent-strong ring-1 ring-accent-line ring-inset', AVATAR_SIZE[size])}
    >
      {initialsOf(person.name)}
    </span>
  )
}

export type BadgeTone = 'neutral' | 'accent' | 'busy' | 'bad' | 'dark'

const BADGE_TONE: Record<BadgeTone, string> = {
  neutral: 'bg-stone-100 text-stone-600 ring-stone-200',
  accent: 'bg-accent-soft text-accent-strong ring-accent-line',
  busy: 'bg-busy-soft text-busy-ink ring-amber-200',
  bad: 'bg-bad-soft text-bad-ink ring-red-200',
  dark: 'bg-stone-800 text-white ring-stone-900',
}

/** Small label next to a title or name (「エージェント」, 「承認待ち」); an optional leading 12px icon. */
export function Badge({ children, tone = 'neutral', icon, title }: { children: ReactNode; tone?: BadgeTone; icon?: ReactNode; title?: string }) {
  return (
    <span
      title={title}
      className={cn('inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium whitespace-nowrap ring-1 ring-inset [&_svg]:size-3 [&_svg]:shrink-0', BADGE_TONE[tone])}
    >
      {icon ? <span aria-hidden className="contents">{icon}</span> : null}
      {children}
    </span>
  )
}

/** A keyboard hint (`C`, `⌘K`); decorative next to a labelled control, so screen readers skip it. */
export function Kbd({ children, className }: { children: string; className?: string }) {
  return (
    <kbd
      aria-hidden
      className={cn('inline-flex h-5 min-w-5 items-center justify-center rounded border border-stone-200 bg-stone-50 px-1 font-sans text-[11px] leading-none font-medium text-stone-500', className)}
    >
      {children}
    </kbd>
  )
}

/** "2026年10月16日" / "Oct 16, 2026" for an ISO timestamp, in the reader's time zone. */
export function formatDate(iso: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(new Date(iso))
}

/** "2026/10/16 9:30" / "Oct 16, 2026, 9:30 AM" for tooltips next to a relative time. */
export function formatDateTime(iso: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(iso))
}

/** Largest unit first, in seconds. */
const RELATIVE_UNITS: readonly [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 31_536_000],
  ['month', 2_629_800],
  ['week', 604_800],
  ['day', 86_400],
  ['hour', 3_600],
  ['minute', 60],
]

/** "3 時間前" / "3 hours ago" in the largest whole unit; under a minute is "今" / "now". `now` is a test seam. */
export function formatRelative(iso: string, locale: string, now = Date.now()): string {
  const format = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
  const seconds = (Date.parse(iso) - now) / 1000
  for (const [unit, size] of RELATIVE_UNITS) {
    if (Math.abs(seconds) >= size) return format.format(Math.trunc(seconds / size), unit)
  }
  return format.format(0, 'second')
}

