import { compatIssues } from '../compat/HostCompat'
import { request } from './api'
import type { LfError } from './errors'
import type { T } from './locale'

// What "copy diagnostics" puts on the clipboard: plain text a person can read
// and paste into an issue. The Host already removed tokens and conversation
// text; the same patterns are scrubbed again here.

declare const __PLUGIN_VERSION__: string
declare const __PACKAGE_NAME__: string

interface TraceRecord { traceId: string; at: string; op: string; ms?: number; error?: { code: string; message: string }; spans: { method: string; origin?: string; path: string; status: number; ms: number; note?: string }[] }

export const scrub = (text: string) => text.replace(/afp_[A-Za-z0-9_-]+/gu, 'afp_…').replace(/bearer\s+\S+/giu, 'Bearer …')

const browser = () => {
  const match = /(Edg|Chrome|Firefox|Version)\/(\d+)/u.exec(navigator.userAgent)
  return match ? `${match[1] === 'Version' ? 'Safari' : match[1]} ${match[2]}` : navigator.userAgent.slice(0, 60)
}

function spanLines(record: TraceRecord | undefined, t: T): string[] {
  if (!record?.spans.length) return [`  ${t('diag.noCalls')}`]
  const origins = [...new Set(record.spans.map(span => span.origin).filter(Boolean))]
  return [...origins.map(origin => `  LoopForge: ${origin}`), ...record.spans.map((span, index) =>
    `  ${String(index + 1).padStart(2)}  ${span.method.padEnd(5)} ${span.path.padEnd(52)} ${String(span.status || '—').padStart(3)}  ${String(span.ms).padStart(5)}ms${span.note ? `  ${span.note}` : ''}`)]
}

/** Diagnostics for one failure: the error, its trace, and where it happened. */
export async function errorReport(t: T, error: LfError, context: { op?: string; session?: string } = {}): Promise<string> {
  const record = error.traceId
    ? await request<TraceRecord>('/diagnostics/trace', { query: { id: error.traceId }, op: 'diagnostics.trace' }).catch(() => undefined)
    : undefined
  const lines = [
    t('diag.title'),
    `trace: ${error.traceId ?? t('diag.none')}`,
    `${t('diag.time')}: ${record?.at ?? new Date().toISOString()}`,
    `${t('diag.op')}: ${context.op ?? error.op ?? record?.op ?? t('diag.unknown')}`,
    `${t('diag.error')}: ${error.code} — ${error.message}${error.detail ? ` ${error.detail}` : ''}`,
    `${t('diag.plugin')}: ${__PACKAGE_NAME__} ${__PLUGIN_VERSION__} · ${t('diag.browser')} ${browser()}`,
    ...(context.session ? [`${t('diag.session')}: DSH ${context.session.slice(0, 4)}…${context.session.slice(-4)}`] : []),
    `${t('diag.calls')}:`,
    ...spanLines(record, t),
  ]
  return scrub(lines.join('\n'))
}

interface Report {
  plugin: string
  dsh: string
  node: string
  settings: Record<string, string>
  workspace: { id?: string; path: string }
  errors: TraceRecord[]
}

/** Everything the configuration page's "copy all diagnostics" shares. */
export async function fullReport(t: T): Promise<string> {
  const report = await request<Report>('/diagnostics/report', { op: 'diagnostics.report' })
  const compat = compatIssues()
  const lines = [
    t('diag.titleFull'),
    `${t('diag.time')}: ${new Date().toISOString()}`,
    `${t('diag.plugin')}: ${__PACKAGE_NAME__} ${report.plugin} · DSH ${report.dsh || t('diag.unknown')} · Node ${report.node} · ${t('diag.browser')} ${browser()}`,
    `${t('diag.settings')}: ${Object.entries(report.settings).map(([key, value]) => `${key}=${value}`).join(' · ')}`,
    `${t('diag.folder')}: ${report.workspace.id ? t('diag.registered') : t('diag.unregistered')}`,
    `${t('diag.compat')}: ${compat.length ? t('diag.compatIssues', { list: compat.join(', ') }) : t('diag.compatOk')}`,
    `${t('diag.recent', { count: report.errors.length })}:`,
    ...(report.errors.length
      ? report.errors.flatMap(record => [
        `- ${record.at} ${record.op} → ${record.error?.code}: ${record.error?.message}  [${record.traceId}]`,
        ...spanLines(record, t).map(line => `  ${line}`),
      ])
      : [`  ${t('diag.none')}`]),
  ]
  return scrub(lines.join('\n'))
}
