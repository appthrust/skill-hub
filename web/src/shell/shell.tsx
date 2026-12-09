// App frame: a sidebar (product, app switcher, skills, the review queue with
// its count, agents, activity, connect an agent, feeds, settings for admins,
// language, the signed-in person) beside the page, and the toasts every page
// shares. On a phone the sidebar is a menu under a top bar. `/` focuses the
// skill search when the page has one.
import { AppSwitcher } from '@appthrust/app-launcher'
import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { Activity, Bot, ClipboardCheck, Languages, Library, Menu, Plug, Rss, Settings, X } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { reviewCountQuery } from '../api/queries'
import { setLanguage, useText } from '../i18n'
import { paths } from '../routes/paths'
import { Avatar, cn, HrefLink, Kbd, Toaster } from '../ui'
import { useSession } from './use-session'

/** The skill list's search box; `/` focuses it. */
export const SEARCH_INPUT_ID = 'skill-search'

const NAV_LINK = 'flex h-10 items-center gap-2 rounded-md px-2 text-[13px] text-stone-600 hover:bg-stone-200/50 hover:text-stone-900 md:h-8 [&_svg]:size-4 [&_svg]:shrink-0 [&_svg]:text-stone-400'
const NAV_ACTIVE = { className: 'bg-stone-200/70 font-medium text-stone-900 [&_svg]:text-stone-600' }

function isTypingTarget(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
}

function useSearchKey() {
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== '/' || event.metaKey || event.ctrlKey || event.altKey || event.defaultPrevented || isTypingTarget(event.target)) return
      if (document.querySelector('[role="dialog"]')) return
      const input = document.getElementById(SEARCH_INPUT_ID)
      if (!input) return
      event.preventDefault()
      input.focus()
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [])
}

export function Shell({ children }: { children: ReactNode }) {
  const { t, language } = useText()
  const { me, workspace, isAdmin, isPerson } = useSession()
  const [menuOpen, setMenuOpen] = useState(false)
  const reviewCount = useQuery(reviewCountQuery).data
  const pathname = useRouterState({ select: (state) => state.location.pathname })
  useSearchKey()
  // Close the phone menu whenever the page changes (a link, back/forward).
  useEffect(() => setMenuOpen(false), [pathname])
  const onSkills = pathname === paths.home || pathname.startsWith('/skills/')

  const sidebar = (
    <div className="flex h-full flex-col gap-4 px-2.5 py-3">
      <div className="flex items-center gap-2 px-1.5">
        <span aria-hidden className="grid size-6 place-items-center rounded-md bg-accent text-white">
          <Library className="size-3.5" />
        </span>
        <span className="min-w-0 flex-1 truncate text-[13px] font-semibold text-stone-900" title={workspace.name}>
          {t('skill-hub.product')}
        </span>
        <AppSwitcher language={language} />
      </div>
      <nav aria-label={t('skill-hub.nav.label')} className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto">
        <div className="space-y-0.5">
          <HrefLink href={paths.home} className={cn(NAV_LINK, onSkills && NAV_ACTIVE.className)} aria-current={onSkills ? 'page' : undefined}>
            <Library aria-hidden />
            <span className="truncate">{t('skill-hub.nav.skills')}</span>
            <Kbd className="ml-auto">/</Kbd>
          </HrefLink>
          <HrefLink href={paths.review} className={NAV_LINK} activeProps={NAV_ACTIVE} activeOptions={{ includeSearch: false }}>
            <ClipboardCheck aria-hidden />
            <span className="truncate">{t('skill-hub.nav.review')}</span>
            {reviewCount ? (
              <span className="ml-auto min-w-5 rounded-full bg-busy px-1.5 text-center text-[11px] leading-5 font-semibold text-stone-900 tabular-nums">
                <span className="sr-only">{t('skill-hub.nav.reviewCount', { count: reviewCount })}</span>
                <span aria-hidden>{reviewCount}</span>
              </span>
            ) : null}
          </HrefLink>
          <HrefLink href={paths.agents} className={NAV_LINK} activeProps={NAV_ACTIVE} activeOptions={{ includeSearch: false }}>
            <Bot aria-hidden />
            <span className="truncate">{t('skill-hub.nav.agents')}</span>
          </HrefLink>
          <HrefLink href={paths.activity()} className={NAV_LINK} activeProps={NAV_ACTIVE} activeOptions={{ includeSearch: false }}>
            <Activity aria-hidden />
            <span className="truncate">{t('skill-hub.nav.activity')}</span>
          </HrefLink>
        </div>
        {isPerson ? (
          <div>
            <p className="px-2 pb-1 text-[11px] font-medium text-stone-400">{t('skill-hub.nav.connect')}</p>
            <div className="space-y-0.5">
              <HrefLink href={paths.setup()} className={NAV_LINK} activeProps={NAV_ACTIVE} activeOptions={{ includeSearch: false }}>
                <Plug aria-hidden />
                <span className="truncate">{t('skill-hub.nav.setup')}</span>
              </HrefLink>
              <HrefLink href={paths.feeds()} className={NAV_LINK} activeProps={NAV_ACTIVE} activeOptions={{ includeSearch: false }}>
                <Rss aria-hidden />
                <span className="truncate">{t('skill-hub.nav.feeds')}</span>
              </HrefLink>
            </div>
          </div>
        ) : null}
      </nav>
      <div className="space-y-0.5 border-t border-line pt-2">
        {isAdmin ? (
          <HrefLink href={paths.settings} className={NAV_LINK} activeProps={NAV_ACTIVE} activeOptions={{ includeSearch: false }}>
            <Settings aria-hidden />
            {t('skill-hub.nav.settings')}
          </HrefLink>
        ) : null}
        <button
          type="button"
          className={cn(NAV_LINK, 'w-full')}
          aria-label={`${t('skill-hub.nav.language')}: ${t(language === 'ja' ? 'skill-hub.language.en' : 'skill-hub.language.ja')}`}
          onClick={() => setLanguage(language === 'ja' ? 'en' : 'ja')}
        >
          <Languages aria-hidden />
          <span lang={language === 'ja' ? 'en' : 'ja'}>{t(language === 'ja' ? 'skill-hub.language.en' : 'skill-hub.language.ja')}</span>
        </button>
        <div className="flex h-9 items-center gap-2 px-2 text-[13px] text-stone-700">
          <Avatar person={{ name: me.name, kind: me.kind }} size="xs" />
          <span className="min-w-0 flex-1 truncate">
            <span className="sr-only">{t('skill-hub.nav.you')}: </span>
            {me.name}
          </span>
          {isAdmin ? <span className="rounded bg-stone-200/70 px-1.5 text-[10px] text-stone-500">{t('skill-hub.nav.admin')}</span> : null}
        </div>
      </div>
    </div>
  )

  return (
    <div className="min-h-dvh md:flex">
      <a
        href="#main"
        className="sr-only z-50 min-h-10 content-center rounded-md bg-white px-3 py-2 text-sm font-medium shadow focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
      >
        {t('skill-hub.nav.skipToMain')}
      </a>
      <header className="sticky top-0 z-30 flex h-12 shrink-0 items-center gap-2 border-b border-line bg-stone-50 px-3 md:hidden">
        <button
          type="button"
          aria-label={menuOpen ? t('skill-hub.common.close') : t('skill-hub.nav.menu')}
          aria-expanded={menuOpen}
          aria-controls="skill-hub-sidebar"
          onClick={() => setMenuOpen((open) => !open)}
          className="flex size-10 items-center justify-center rounded-md text-stone-600 hover:bg-stone-200/60"
        >
          {menuOpen ? <X aria-hidden className="size-5" /> : <Menu aria-hidden className="size-5" />}
        </button>
        <span className="text-sm font-semibold text-stone-900">{t('skill-hub.product')}</span>
        {reviewCount ? (
          <HrefLink href={paths.review} className="ml-auto flex h-8 items-center gap-1.5 rounded-full bg-busy-soft px-2.5 text-xs font-medium text-busy-ink ring-1 ring-amber-200 ring-inset">
            <ClipboardCheck aria-hidden className="size-3.5" />
            {t('skill-hub.nav.reviewCount', { count: reviewCount })}
          </HrefLink>
        ) : null}
      </header>
      <aside
        id="skill-hub-sidebar"
        aria-label={t('skill-hub.nav.label')}
        className={cn(
          'shrink-0 border-line bg-stone-50 md:sticky md:top-0 md:block md:h-dvh md:w-56 md:overflow-y-auto',
          menuOpen ? 'fixed inset-x-0 top-12 bottom-0 z-40 block overflow-y-auto border-t' : 'hidden'
        )}
      >
        {sidebar}
      </aside>
      <main id="main" tabIndex={-1} className="min-w-0 flex-1 border-line bg-white focus:outline-none md:min-h-dvh md:border-l">
        {children}
      </main>
      <Toaster />
    </div>
  )
}
