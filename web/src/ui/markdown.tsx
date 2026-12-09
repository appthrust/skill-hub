// Skill content is untrusted input. Every render goes through marked (GFM)
// and then DOMPurify, so a SKILL.md can never inject script, event handlers or
// `javascript:` URLs into the page. External links open in a new tab without
// `window.opener`; a relative link or image may be resolved to a file of the
// skill (`resolve`), which then stays inside the app.
import { useNavigate } from '@tanstack/react-router'
import DOMPurify, { type WindowLike } from 'dompurify'
import { marked } from 'marked'
import { useMemo, type MouseEvent } from 'react'
import { cn } from './cn'

/** Maps a link `href` or image `src` written in the Markdown to an app URL, or null to leave it as written. */
export type UrlResolver = (url: string, kind: 'link' | 'image') => string | null

export type MarkdownRenderer = (markdown: string, resolve?: UrlResolver) => string

/** Markdown → sanitized HTML against `window`'s DOM (a test passes a jsdom window). */
export function createMarkdownRenderer(window: WindowLike): MarkdownRenderer {
  const purify = DOMPurify(window)
  let current: UrlResolver | undefined
  purify.addHook('afterSanitizeAttributes', (node) => {
    if (node.tagName === 'A' && node.hasAttribute('href')) {
      const internal = current?.(node.getAttribute('href') ?? '', 'link')
      if (internal) {
        node.setAttribute('href', internal)
        node.setAttribute('data-internal', '')
        return
      }
      node.setAttribute('target', '_blank')
      node.setAttribute('rel', 'noopener noreferrer')
    }
    if (node.tagName === 'IMG') {
      const resolved = node.hasAttribute('src') ? current?.(node.getAttribute('src') ?? '', 'image') : null
      if (resolved) node.setAttribute('src', resolved)
      node.setAttribute('loading', 'lazy')
    }
  })
  return (markdown, resolve) => {
    current = resolve
    try {
      return purify.sanitize(marked.parse(markdown, { gfm: true, async: false }))
    } finally {
      current = undefined
    }
  }
}

let browserRenderer: MarkdownRenderer | undefined

/** Rendered, sanitized Markdown. Pass a stable `resolve` (memoized) so the HTML is not rebuilt on every render. */
export function Markdown({ source, resolve, className }: { source: string; resolve?: UrlResolver; className?: string }) {
  const navigate = useNavigate()
  const html = useMemo(() => {
    browserRenderer ??= createMarkdownRenderer(window)
    return browserRenderer(source, resolve)
  }, [source, resolve])
  // Resolved links are app URLs: follow them with the router instead of reloading the page.
  const onClick = (event: MouseEvent<HTMLDivElement>) => {
    if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    const anchor = event.target instanceof Element ? event.target.closest('a[data-internal]') : null
    const href = anchor?.getAttribute('href')
    if (!href) return
    event.preventDefault()
    void navigate({ href })
  }
  // The handler only forwards activations of links the sanitizer marked; the links stay keyboard-operable (Enter fires click).
  return <div className={cn('skill-hub-prose', className)} onClick={onClick} dangerouslySetInnerHTML={{ __html: html }} />
}
