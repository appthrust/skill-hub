import { AlertTriangle, CheckCircle2, Info, Loader2, RotateCw, XCircle } from 'lucide-react'
import type { ReactNode } from 'react'
import { isSkillHubError } from '../api/skill-hub'
import type { MessageId } from '../copy'
import { useText } from '../i18n'
import { Button } from './button'
import { cn } from './cn'

export type NoticeTone = 'info' | 'success' | 'warning' | 'error'

const NOTICE: Record<NoticeTone, { box: string; icon: ReactNode }> = {
  info: { box: 'border-stone-200 bg-white text-stone-700', icon: <Info className="text-accent" /> },
  success: { box: 'border-accent-line bg-accent-soft text-accent-strong', icon: <CheckCircle2 /> },
  warning: { box: 'border-amber-200 bg-busy-soft text-busy-ink', icon: <AlertTriangle /> },
  error: { box: 'border-red-200 bg-bad-soft text-bad-ink', icon: <XCircle /> },
}

export function Notice({
  tone = 'info',
  title,
  children,
  actions,
  className,
}: {
  tone?: NoticeTone
  title?: ReactNode
  children?: ReactNode
  actions?: ReactNode
  className?: string
}) {
  const style = NOTICE[tone]
  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      className={cn('flex gap-3 rounded-lg border px-4 py-3 text-sm [&>svg]:mt-0.5 [&>svg]:size-4 [&>svg]:shrink-0', style.box, className)}
    >
      {style.icon}
      <div className="min-w-0 flex-1">
        {title ? <p className="font-medium">{title}</p> : null}
        {children ? <div className={cn(title ? 'mt-0.5 opacity-90' : undefined)}>{children}</div> : null}
        {actions ? <div className="mt-3 flex flex-wrap items-center gap-2">{actions}</div> : null}
      </div>
    </div>
  )
}

export function EmptyState({ icon, title, body, action, heading = 'p' }: { icon?: ReactNode; title: ReactNode; body?: ReactNode; action?: ReactNode; heading?: 'p' | 'h1' }) {
  const Heading = heading
  return (
    <div className="flex flex-col items-center rounded-lg border border-dashed border-stone-300 bg-white px-6 py-12 text-center">
      {icon ? (
        <span aria-hidden className="mb-3 flex size-10 items-center justify-center rounded-full bg-stone-100 text-stone-500 [&_svg]:size-5">
          {icon}
        </span>
      ) : null}
      <Heading className={cn('font-medium text-stone-800', heading === 'h1' ? 'text-xl' : 'text-sm')}>{title}</Heading>
      {body ? <div className="mt-1 max-w-sm text-sm text-stone-500">{body}</div> : null}
      {action ? <div className="mt-5">{action}</div> : null}
    </div>
  )
}

export function Loading({ className }: { className?: string }) {
  const { t } = useText()
  return (
    <p role="status" className={cn('flex items-center gap-2 py-6 text-sm text-stone-500', className)}>
      <Loader2 aria-hidden className="size-4 animate-spin text-accent" />
      {t('skill-hub.common.loading')}
    </p>
  )
}

/** A 401 cannot be fixed by retrying, so it gets the access-denied text and no retry button. */
export function LoadFailed({ error, onRetry }: { error?: unknown; onRetry: () => void }) {
  const { t } = useText()
  if (isSkillHubError(error) && error.status === 401) return <Notice tone="error">{t('skill-hub.common.accessDenied')}</Notice>
  const known = errorMessageId(error)
  return (
    <Notice
      tone="error"
      title={t('skill-hub.common.loadFailed')}
      actions={
        <Button size="sm" icon={<RotateCw />} onClick={onRetry}>
          {t('skill-hub.common.retry')}
        </Button>
      }
    >
      {known ? t(known) : null}
    </Notice>
  )
}

const CODE_MESSAGE: Partial<Record<string, MessageId>> = {
  skill_hub_store_unavailable: 'skill-hub.errors.storeUnavailable',
  identity_unavailable: 'skill-hub.errors.identityUnavailable',
  platform_unavailable: 'skill-hub.errors.platformUnavailable',
  feeds_disabled: 'skill-hub.errors.feedsDisabled',
  key_subject: 'skill-hub.errors.keySubject',
  gone: 'skill-hub.errors.gone',
  rate_limited: 'skill-hub.errors.rateLimited',
  invalid_request: 'skill-hub.errors.invalid',
}

const STATUS_MESSAGE: Partial<Record<number, MessageId>> = {
  401: 'skill-hub.common.accessDenied',
  403: 'skill-hub.errors.forbidden',
  404: 'skill-hub.errors.notFound',
  409: 'skill-hub.errors.conflict',
  400: 'skill-hub.errors.invalid',
}

/** The localized explanation for a known Skill Hub error, else undefined. A specific code wins over its status. */
export function errorMessageId(error: unknown): MessageId | undefined {
  if (!isSkillHubError(error)) return undefined
  if (error.transient) return 'skill-hub.errors.transient'
  return CODE_MESSAGE[error.code] ?? STATUS_MESSAGE[error.status]
}

/** The server's own (not localized) reason for a 400/409, which the localized summary cannot name: the field and the message. */
export function errorDetail(error: unknown): string | undefined {
  if (!isSkillHubError(error) || (error.status !== 400 && error.status !== 409) || !error.message) return undefined
  return error.path ? `${error.path}: ${error.message}` : error.message
}

/** Failed mutation: the localized explanation first; the server's reason as a secondary hint for 400/409. */
export function ActionError({ error, className }: { error: unknown; className?: string }) {
  const { t } = useText()
  const known = errorMessageId(error)
  const detail = errorDetail(error)
  return (
    <Notice tone="error" title={known ? undefined : t('skill-hub.common.actionFailed')} className={className}>
      {known ? t(known) : null}
      {detail ? <span className="mt-0.5 block text-xs opacity-80">{detail}</span> : null}
    </Notice>
  )
}
