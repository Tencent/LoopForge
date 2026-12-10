import { request } from './api'
import type { LfError } from './errors'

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

function spanLines(record: TraceRecord | undefined): string[] {
  if (!record?.spans.length) return ['  （这次操作没有调用 LoopForge）']
  const origins = [...new Set(record.spans.map(span => span.origin).filter(Boolean))]
  return [...origins.map(origin => `  LoopForge: ${origin}`), ...record.spans.map((span, index) =>
    `  ${String(index + 1).padStart(2)}  ${span.method.padEnd(5)} ${span.path.padEnd(52)} ${String(span.status || '—').padStart(3)}  ${String(span.ms).padStart(5)}ms${span.note ? `  ${span.note}` : ''}`)]
}

/** Diagnostics for one failure: the error, its trace, and where it happened. */
export async function errorReport(error: LfError, context: { op?: string; session?: string } = {}): Promise<string> {
  const record = error.traceId
    ? await request<TraceRecord>('/diagnostics/trace', { query: { id: error.traceId }, op: 'diagnostics.trace' }).catch(() => undefined)
    : undefined
  const lines = [
    'LoopForge 插件诊断',
    `trace: ${error.traceId ?? '（无）'}`,
    `时间: ${record?.at ?? new Date().toISOString()}`,
    `操作: ${context.op ?? error.op ?? record?.op ?? '未知'}`,
    `错误: ${error.code} — ${error.message}${error.detail ? ` ${error.detail}` : ''}`,
    `插件: ${__PACKAGE_NAME__} ${__PLUGIN_VERSION__} · 浏览器 ${browser()}`,
    ...(context.session ? [`会话: DSH ${context.session.slice(0, 4)}…${context.session.slice(-4)}`] : []),
    '调用链:',
    ...spanLines(record),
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
export async function fullReport(): Promise<string> {
  const report = await request<Report>('/diagnostics/report', { op: 'diagnostics.report' })
  const lines = [
    'LoopForge 插件诊断（完整）',
    `时间: ${new Date().toISOString()}`,
    `插件: ${__PACKAGE_NAME__} ${report.plugin} · DSH ${report.dsh || '未知'} · Node ${report.node} · 浏览器 ${browser()}`,
    `配置: ${Object.entries(report.settings).map(([key, value]) => `${key}=${value}`).join(' · ')}`,
    `LoopForge 文件夹: ${report.workspace.id ? '已注册' : '未注册'}`,
    `最近的错误（${report.errors.length}）:`,
    ...(report.errors.length
      ? report.errors.flatMap(record => [
        `- ${record.at} ${record.op} → ${record.error?.code}: ${record.error?.message}  [${record.traceId}]`,
        ...spanLines(record).map(line => `  ${line}`),
      ])
      : ['  （无）']),
  ]
  return scrub(lines.join('\n'))
}
