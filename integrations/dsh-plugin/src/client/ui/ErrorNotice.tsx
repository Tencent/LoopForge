import { useState } from 'react'
import { errorReport } from '../core/diagnostics'
import type { ErrorAction, LfError } from '../core/errors'
import { Alert, Check, Copy, Warn } from './icons'
import { useLf } from './root'

/** Copies text; when the clipboard is unavailable, hands the text back for a manual copy. */
export function CopyButton({ text, label, className = 'lf-btn is-link' }: { text: () => Promise<string> | string; label: string; className?: string }) {
  const { t } = useLf()
  const [done, setDone] = useState(false)
  const [fallback, setFallback] = useState<string>()
  const copy = async () => {
    const value = await text()
    try {
      await navigator.clipboard.writeText(value)
      setDone(true)
      window.setTimeout(() => setDone(false), 2000)
    } catch {
      setFallback(value)
    }
  }
  return (
    <>
      <button type="button" className={`${className} lf-copy${done ? ' is-done' : ''}`} onClick={copy} aria-live="polite">
        <span className="lf-copy-face lf-copy-idle"><Copy size={13} />{label}</span>
        <span className="lf-copy-face lf-copy-done"><Check size={13} />{t('copy.copied')}</span>
      </button>
      {fallback ? (
        <textarea className="lf-copy-fallback" readOnly value={fallback} aria-label={t('copy.failed')} autoFocus onFocus={event => event.currentTarget.select()} />
      ) : null}
    </>
  )
}

/**
 * The one way the plugin shows a failure: what happened, what to do next,
 * and the trace that explains it, copyable as plain text for an issue.
 */
export function ErrorNotice({ error, op, session, onRetry, onRefresh, retryLabel, compact, tone = 'error' }: {
  error: LfError
  op?: string
  session?: string
  onRetry?: () => void
  onRefresh?: () => void
  retryLabel?: string
  compact?: boolean
  tone?: 'error' | 'warn'
}) {
  const { t, core } = useLf()
  const handlers: Partial<Record<ErrorAction, (() => void) | undefined>> = {
    open_settings: core.openSettings,
    retry: onRetry,
    refresh: onRefresh ?? onRetry,
    open_studio: core.openStudio,
  }
  const actions = (error.actions.length ? error.actions : onRetry ? ['retry' as const] : []).filter(action => handlers[action])
  if (onRetry && !actions.includes('retry') && error.retryable) actions.unshift('retry')
  const report = () => errorReport(t, error, { op, session })
  return (
    <div className={`lf-error${compact ? ' is-compact' : ''}${tone === 'warn' ? ' is-warn' : ''}`} role="alert">
      {tone === 'warn' ? <Warn size={compact ? 14 : 16} /> : <Alert size={compact ? 14 : 16} />}
      <span className="lf-error-title">{error.message}</span>
      {!compact && error.detail ? <span className="lf-error-detail">{error.detail}</span> : null}
      <span className="lf-error-actions">
        {actions.map(action => (
          <button key={action} type="button" className="lf-btn is-link" onClick={handlers[action]}>
            {action === 'retry' && retryLabel ? retryLabel : t(`error.action.${action}`)}
          </button>
        ))}
        <CopyButton text={report} label={compact ? '' : t('copy.diagnostics')} />
      </span>
      {!compact && error.traceId ? <span className="lf-error-trace" aria-label="trace id">{error.traceId}</span> : null}
    </div>
  )
}
