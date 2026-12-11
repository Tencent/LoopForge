import { useMemo, useState } from 'react'
import { request } from '../../core/api'
import type { LfCore } from '../../core/core'
import { Resource, useResource } from '../../core/resource'
import { CopyButton, ErrorNotice } from '../../ui/ErrorNotice'
import { ChevronRight, Refresh, Spinner } from '../../ui/icons'
import { relativeTime } from '../conversation/model'

/* eslint-disable @typescript-eslint/no-explicit-any */

interface Turn {
  generationId: string
  prompt: string
  reply: string
  model: string
  status: 'completed' | 'unfinished' | 'running'
  startedAt?: string
  finishedAt?: string
  usage?: { inputTokens?: number; outputTokens?: number; totalTokens?: number; costUsd?: number }
}
interface CallList {
  exists: boolean
  sessionId: string
  projectId?: string
  executionTarget?: { pool: string; runnerId?: string }
  runtimeMode?: string
  turns: Turn[]
}
interface TurnDetail { generationId: string; diagnostics: Record<string, any>; traces: { traceId: string; op: string; ms?: number; spans: { method: string; path: string; status: number; ms: number; note?: string }[] }[] }

// LoopForge's timeline codes in the words its chat uses; unknown codes show as they are.
const EVENT_TEXT: Record<string, string> = {
  'generation.started': '开始生成', 'generation.completed': '生成完成', 'generation.failed': '生成失败', 'generation.cancelled': '生成已停止',
  'cli.preparing': '准备 CLI', 'cli.initialized': 'CLI 已启动', 'cli.completed': 'CLI 完成', 'cli.failed': 'CLI 失败', 'cli.workspace_failed': '工作区启动失败',
  'mcp.gateway_initialized': '连接平台网关', 'mcp.tools_listed': '列出平台工具', 'model.first_output_delta': '模型开始输出',
  'tool.started': '调用工具', 'tool.completed': '工具完成', 'tool.failed': '工具失败', 'protocol.result_received': '收到结果',
  'approval.requested': '等待授权', 'approval.decided': '授权已决定',
}
const STATUS: Record<string, { text: string; tone: string }> = {
  completed: { text: '已完成', tone: 'ok' }, succeeded: { text: '已完成', tone: 'ok' }, running: { text: '进行中', tone: 'run' },
  unfinished: { text: '未完成', tone: 'warn' }, failed: { text: '失败', tone: 'err' }, error: { text: '失败', tone: 'err' }, cancelled: { text: '已停止', tone: 'idle' },
}
const statusOf = (value: string | undefined) => STATUS[value ?? ''] ?? { text: value || '—', tone: 'idle' }

const seconds = (from?: string, to?: string) => {
  const ms = from && to ? Date.parse(to) - Date.parse(from) : NaN
  return Number.isFinite(ms) && ms >= 0 ? (ms < 10_000 ? `${(ms / 1000).toFixed(1)} 秒` : `${Math.round(ms / 1000)} 秒`) : ''
}
const offset = (start: string | undefined, at: string | undefined) => {
  const ms = start && at ? Date.parse(at) - Date.parse(start) : NaN
  return Number.isFinite(ms) ? `+${(ms / 1000).toFixed(ms < 10_000 ? 2 : 1)}s` : ''
}
const tokens = (usage: Turn['usage']) => {
  if (!usage) return ''
  const format = (n?: number) => (n === undefined ? '' : n >= 1000 ? `${(n / 1000).toFixed(1)}k` : String(n))
  return usage.inputTokens !== undefined ? `输入 ${format(usage.inputTokens)} · 输出 ${format(usage.outputTokens)}` : format(usage.totalTokens)
}

function Pill({ status }: { status?: string }) {
  const { text, tone } = statusOf(status)
  return <span className={`lfl-pill is-${tone}`}>{tone === 'run' ? <span className="lfl-pulse" aria-hidden /> : null}{text}</span>
}

/** The LoopForge call log of one conversation: every turn, and LoopForge's own record of how it ran. */
export function CallLogView({ core, sessionId }: { core: LfCore; sessionId: string }) {
  const resource = useMemo(() => core.resource(`calls:${sessionId}`, () => new Resource<CallList>({
    load: signal => request<CallList>('/calls', { query: { session: sessionId }, signal, op: 'calls.list' }),
    interval: data => (data?.turns.some(turn => turn.status === 'running') ? 3_000 : 30_000),
  })), [core, sessionId])
  const { data, error, loading } = useResource(resource)
  const [open, setOpen] = useState<string | undefined>()
  const target = data?.executionTarget?.pool === 'runner' ? `执行机器 ${data.executionTarget.runnerId}` : data?.executionTarget ? 'LoopForge 云端' : ''

  return (
    <div className="lfl-root">
      <header className="lfl-head">
        <div className="lfl-title">
          <h2>调用日志</h2>
          <p>LoopForge 记录的每一轮：CLI 调用、工具调用与事件时间线</p>
        </div>
        <button type="button" className="lf-btn is-ghost" onClick={() => resource.refresh({ force: true })} disabled={loading} aria-label="刷新">
          {loading ? <Spinner size={13} /> : <Refresh size={14} />}刷新
        </button>
      </header>
      {data?.exists ? (
        <div className="lfl-facts">
          <span className="lfl-fact"><b>会话</b><code>{data.sessionId}</code><CopyButton text={() => data.sessionId} label="复制" className="lf-btn is-link lfl-copy" /></span>
          <span className="lfl-fact"><b>项目</b>{data.projectId || '个人对话'}</span>
          {target ? <span className="lfl-fact"><b>执行</b>{target}</span> : null}
          {data.runtimeMode ? <span className="lfl-fact"><b>模式</b>{data.runtimeMode === 'workspace' ? '工作区' : '平台'}</span> : null}
        </div>
      ) : null}
      {error && !data ? <ErrorNotice error={error} op="calls.list" session={sessionId} onRetry={() => resource.refresh({ force: true })} /> : null}
      {data && !data.exists ? <p className="lfl-empty">这个会话还没有发到 LoopForge。发出第一条消息后，这里会列出每一轮的调用记录。</p> : null}
      {data?.exists && !data.turns.length ? <p className="lfl-empty">还没有调用记录。</p> : null}
      <ol className="lfl-turns">
        {data?.turns.map((turn, index) => {
          const expanded = open === turn.generationId
          return (
            <li key={turn.generationId} className={`lfl-turn${expanded ? ' is-open' : ''}`}>
              <button type="button" className="lfl-turn-head" aria-expanded={expanded} onClick={() => setOpen(expanded ? undefined : turn.generationId)}>
                <span className="lfl-index">#{data.turns.length - index}</span>
                <span className="lfl-turn-main">
                  <span className="lfl-prompt">{turn.prompt || '（无文字）'}</span>
                  <span className="lfl-meta">
                    {[turn.model, seconds(turn.startedAt, turn.finishedAt), tokens(turn.usage), relativeTime(turn.finishedAt ?? turn.startedAt)].filter(Boolean).join(' · ')}
                  </span>
                </span>
                <Pill status={turn.status} />
                <ChevronRight size={14} className="lfl-chevron" />
              </button>
              {expanded ? <TurnDetailView core={core} sessionId={sessionId} turn={turn} /> : null}
            </li>
          )
        })}
      </ol>
    </div>
  )
}

function TurnDetailView({ core, sessionId, turn }: { core: LfCore; sessionId: string; turn: Turn }) {
  const resource = useMemo(() => core.resource(`calls:${sessionId}:${turn.generationId}`, () => new Resource<TurnDetail>({
    load: signal => request<TurnDetail>('/calls/turn', { query: { session: sessionId, generation: turn.generationId }, signal, op: 'calls.turn' }),
    interval: data => (data?.diagnostics?.status === 'running' ? 3_000 : 0),
  })), [core, sessionId, turn.generationId])
  const { data, error } = useResource(resource)
  const [allEvents, setAllEvents] = useState(false)
  if (error && !data) return <div className="lfl-detail"><ErrorNotice compact error={error} op="calls.turn" session={sessionId} onRetry={() => resource.refresh({ force: true })} /></div>
  if (!data) return <div className="lfl-detail lfl-loading"><Spinner size={13} />正在读取 LoopForge 的记录…</div>
  const d = data.diagnostics ?? {}
  const attempts: any[] = d.attempts ?? []
  const tools: any[] = d.tools ?? []
  const timeline: any[] = d.timeline ?? []
  const shown = allEvents ? timeline : timeline.slice(0, 12)
  const outcome = d.assessment?.outcome as string | undefined
  return (
    <div className="lfl-detail">
      {d.assessment ? (
        <div className={`lfl-verdict is-${statusOf(outcome).tone}`}>
          <b>{d.assessment.summary}</b>
          {(d.assessment.evidence ?? []).map((line: string) => <span key={line}>{line}</span>)}
        </div>
      ) : null}

      <section>
        <h3>CLI 调用<span>{attempts.length}</span></h3>
        {attempts.map(attempt => (
          <div key={attempt.id} className="lfl-row">
            <span className="lfl-row-main">
              <b>{attempt.engine}</b><span className="lfl-dim">{[attempt.model, attempt.effort, attempt.cliVersion && `CLI ${attempt.cliVersion}`, attempt.resume ? '续接' : ''].filter(Boolean).join(' · ')}</span>
              {attempt.error ? <span className="lfl-error">{attempt.error}</span> : null}
            </span>
            <span className="lfl-dim">{seconds(attempt.startedAt, attempt.finishedAt)}{attempt.exitCode !== undefined ? ` · 退出码 ${attempt.exitCode}` : ''}</span>
            <Pill status={attempt.status} />
          </div>
        ))}
      </section>

      {tools.length ? (
        <section>
          <h3>工具调用<span>{tools.length}</span></h3>
          {tools.map(tool => (
            <div key={tool.id} className="lfl-row">
              <span className="lfl-row-main">
                <code>{tool.name}</code><span className="lfl-tag">{tool.source === 'gateway' ? '平台' : tool.source === 'cli' ? 'CLI' : tool.source}</span>
                {tool.error ? <span className="lfl-error">{tool.error}</span> : null}
              </span>
              <span className="lfl-dim">{seconds(tool.startedAt, tool.finishedAt)}</span>
              <Pill status={tool.status} />
            </div>
          ))}
        </section>
      ) : null}

      <section>
        <h3>时间线<span>{timeline.length}</span></h3>
        <ol className="lfl-timeline">
          {shown.map(event => (
            <li key={event.sequence} className={/failed|error/u.test(event.kind) ? 'is-err' : ''}>
              <span className="lfl-offset">{offset(d.startedAt, event.at)}</span>
              <span className="lfl-event">{EVENT_TEXT[event.kind] ?? <code>{event.kind}</code>}{event.tool ? <code>{event.tool}</code> : null}</span>
              {event.message ? <span className="lfl-dim lfl-message">{event.message}</span> : null}
            </li>
          ))}
        </ol>
        {timeline.length > shown.length ? <button type="button" className="lf-btn is-link" onClick={() => setAllEvents(true)}>展开全部 {timeline.length} 个事件</button> : null}
      </section>

      <section>
        <h3>插件请求<span>{data.traces.reduce((n, trace) => n + trace.spans.length, 0)}</span></h3>
        {data.traces.length ? data.traces.flatMap(trace => trace.spans.map((span, index) => (
          <div key={`${trace.traceId}:${index}`} className="lfl-row lfl-span">
            <span className="lfl-method">{span.method}</span>
            <code className="lfl-path">{span.path}</code>
            <span className={`lfl-code${span.status >= 400 || span.status === 0 ? ' is-err' : ''}`}>{span.status || '—'}</span>
            <span className="lfl-dim">{span.ms} ms</span>
          </div>
        ))) : <p className="lfl-dim">插件只在内存里保留最近的请求记录，DSH 重启后这一轮的请求已不可查。</p>}
      </section>

      <footer className="lfl-foot">
        <code>{turn.generationId}</code>
        {data.traces[0] ? <code>{data.traces[0].traceId}</code> : null}
        <CopyButton text={() => JSON.stringify({ generationId: turn.generationId, diagnostics: d, traces: data.traces }, null, 2)} label="复制诊断信息" />
      </footer>
    </div>
  )
}
