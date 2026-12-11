import { useMemo, useState } from 'react'
import { request } from '../../core/api'
import type { LfCore } from '../../core/core'
import { Resource, useResource } from '../../core/resource'
import { CopyButton, ErrorNotice } from '../../ui/ErrorNotice'
import { ChevronRight, Refresh, Spinner } from '../../ui/icons'
import { isMessageKey, type T } from '../../core/locale'
import { useLf } from '../../ui/root'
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

const TONES: Record<string, string> = { completed: 'ok', succeeded: 'ok', running: 'run', unfinished: 'warn', failed: 'err', error: 'err', cancelled: 'idle' }
const statusOf = (value: string | undefined, t: T) => {
  const status = value === 'cancelled' ? 'stopped' : value ?? ''
  const key = `status.${status}`
  return { text: isMessageKey(key) && TONES[value ?? ''] ? t(key) : value || '—', tone: TONES[value ?? ''] ?? 'idle' }
}
// LoopForge's timeline codes in the words its chat uses; unknown codes show as they are.
const eventText = (kind: string, t: T) => {
  const key = `calls.event.${kind}`
  return isMessageKey(key) ? t(key) : undefined
}

const seconds = (t: T, from?: string, to?: string) => {
  const ms = from && to ? Date.parse(to) - Date.parse(from) : NaN
  return Number.isFinite(ms) && ms >= 0 ? t('time.seconds', { n: ms < 10_000 ? (ms / 1000).toFixed(1) : Math.round(ms / 1000) }) : ''
}
const offset = (start: string | undefined, at: string | undefined) => {
  const ms = start && at ? Date.parse(at) - Date.parse(start) : NaN
  return Number.isFinite(ms) ? `+${(ms / 1000).toFixed(ms < 10_000 ? 2 : 1)}s` : ''
}
const tokens = (usage: Turn['usage'], t: T) => {
  if (!usage) return ''
  const format = (n?: number) => (n === undefined ? '' : n >= 1000 ? `${(n / 1000).toFixed(1)}k` : String(n))
  return usage.inputTokens !== undefined ? t('calls.tokens', { input: format(usage.inputTokens), output: format(usage.outputTokens) }) : format(usage.totalTokens)
}

function Pill({ status }: { status?: string }) {
  const { t } = useLf()
  const { text, tone } = statusOf(status, t)
  return <span className={`lfl-pill is-${tone}`}>{tone === 'run' ? <span className="lfl-pulse" aria-hidden /> : null}{text}</span>
}

/** The LoopForge call log of one conversation: every turn, and LoopForge's own record of how it ran. */
export function CallLogView({ core, sessionId }: { core: LfCore; sessionId: string }) {
  const resource = useMemo(() => core.resource(`calls:${sessionId}`, () => new Resource<CallList>({
    load: signal => request<CallList>('/calls', { query: { session: sessionId }, signal, op: 'calls.list' }),
    interval: data => (data?.turns.some(turn => turn.status === 'running') ? 3_000 : 30_000),
  })), [core, sessionId])
  const { t } = useLf()
  const { data, error, loading } = useResource(resource)
  const [open, setOpen] = useState<string | undefined>()
  const target = data?.executionTarget?.pool === 'runner' ? t('calls.target.runner', { id: data.executionTarget.runnerId ?? '' }) : data?.executionTarget ? t('settings.machine.cloud') : ''

  return (
    <div className="lfl-root">
      <header className="lfl-head">
        <div className="lfl-title">
          <h2>{t('view.trajectory')}</h2>
          <p>{t('calls.subtitle')}</p>
        </div>
        <button type="button" className="lf-btn is-ghost" onClick={() => resource.refresh({ force: true })} disabled={loading} aria-label={t('common.refresh')}>
          {loading ? <Spinner size={13} /> : <Refresh size={14} />}{t('common.refresh')}
        </button>
      </header>
      {data?.exists ? (
        <div className="lfl-facts">
          <span className="lfl-fact"><b>{t('calls.fact.session')}</b><code>{data.sessionId}</code><CopyButton text={() => data.sessionId} label={t('common.copy')} className="lf-btn is-link lfl-copy" /></span>
          <span className="lfl-fact"><b>{t('calls.fact.project')}</b>{data.projectId || t('place.project.personal')}</span>
          {target ? <span className="lfl-fact"><b>{t('calls.fact.target')}</b>{target}</span> : null}
          {data.runtimeMode ? <span className="lfl-fact"><b>{t('calls.fact.mode')}</b>{data.runtimeMode === 'workspace' ? t('calls.mode.workspace') : t('calls.mode.platform')}</span> : null}
        </div>
      ) : null}
      {error && !data ? <ErrorNotice error={error} op="calls.list" session={sessionId} onRetry={() => resource.refresh({ force: true })} /> : null}
      {data && !data.exists ? <p className="lfl-empty">{t('calls.notSent')}</p> : null}
      {data?.exists && !data.turns.length ? <p className="lfl-empty">{t('calls.none')}</p> : null}
      <ol className="lfl-turns">
        {data?.turns.map((turn, index) => {
          const expanded = open === turn.generationId
          return (
            <li key={turn.generationId} className={`lfl-turn${expanded ? ' is-open' : ''}`}>
              <button type="button" className="lfl-turn-head" aria-expanded={expanded} onClick={() => setOpen(expanded ? undefined : turn.generationId)}>
                <span className="lfl-index">#{data.turns.length - index}</span>
                <span className="lfl-turn-main">
                  <span className="lfl-prompt">{turn.prompt || t('calls.noText')}</span>
                  <span className="lfl-meta">
                    {[turn.model, seconds(t, turn.startedAt, turn.finishedAt), tokens(turn.usage, t), relativeTime(turn.finishedAt ?? turn.startedAt, t)].filter(Boolean).join(' · ')}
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
  const { t } = useLf()
  const { data, error } = useResource(resource)
  const [allEvents, setAllEvents] = useState(false)
  if (error && !data) return <div className="lfl-detail"><ErrorNotice compact error={error} op="calls.turn" session={sessionId} onRetry={() => resource.refresh({ force: true })} /></div>
  if (!data) return <div className="lfl-detail lfl-loading"><Spinner size={13} />{t('calls.loading')}</div>
  const d = data.diagnostics ?? {}
  const attempts: any[] = d.attempts ?? []
  const tools: any[] = d.tools ?? []
  const timeline: any[] = d.timeline ?? []
  const shown = allEvents ? timeline : timeline.slice(0, 12)
  const outcome = d.assessment?.outcome as string | undefined
  return (
    <div className="lfl-detail">
      {d.assessment ? (
        <div className={`lfl-verdict is-${statusOf(outcome, t).tone}`}>
          <b>{d.assessment.summary}</b>
          {(d.assessment.evidence ?? []).map((line: string) => <span key={line}>{line}</span>)}
        </div>
      ) : null}

      <section>
        <h3>{t('calls.cli')}<span>{attempts.length}</span></h3>
        {attempts.map(attempt => (
          <div key={attempt.id} className="lfl-row">
            <span className="lfl-row-main">
              <b>{attempt.engine}</b><span className="lfl-dim">{[attempt.model, attempt.effort, attempt.cliVersion && `CLI ${attempt.cliVersion}`, attempt.resume ? t('calls.resumed') : ''].filter(Boolean).join(' · ')}</span>
              {attempt.error ? <span className="lfl-error">{attempt.error}</span> : null}
            </span>
            <span className="lfl-dim">{seconds(t, attempt.startedAt, attempt.finishedAt)}{attempt.exitCode !== undefined ? ` · ${t('calls.exitCode', { code: attempt.exitCode })}` : ''}</span>
            <Pill status={attempt.status} />
          </div>
        ))}
      </section>

      {tools.length ? (
        <section>
          <h3>{t('calls.tools')}<span>{tools.length}</span></h3>
          {tools.map(tool => (
            <div key={tool.id} className="lfl-row">
              <span className="lfl-row-main">
                <code>{tool.name}</code><span className="lfl-tag">{tool.source === 'gateway' ? t('calls.source.gateway') : tool.source === 'cli' ? 'CLI' : tool.source}</span>
                {tool.error ? <span className="lfl-error">{tool.error}</span> : null}
              </span>
              <span className="lfl-dim">{seconds(t, tool.startedAt, tool.finishedAt)}</span>
              <Pill status={tool.status} />
            </div>
          ))}
        </section>
      ) : null}

      <section>
        <h3>{t('calls.timeline')}<span>{timeline.length}</span></h3>
        <ol className="lfl-timeline">
          {shown.map(event => (
            <li key={event.sequence} className={/failed|error/u.test(event.kind) ? 'is-err' : ''}>
              <span className="lfl-offset">{offset(d.startedAt, event.at)}</span>
              <span className="lfl-event">{eventText(event.kind, t) ?? <code>{event.kind}</code>}{event.tool ? <code>{event.tool}</code> : null}</span>
              {event.message ? <span className="lfl-dim lfl-message">{event.message}</span> : null}
            </li>
          ))}
        </ol>
        {timeline.length > shown.length ? <button type="button" className="lf-btn is-link" onClick={() => setAllEvents(true)}>{t('calls.showAll', { count: timeline.length })}</button> : null}
      </section>

      <section>
        <h3>{t('calls.requests')}<span>{data.traces.reduce((n, trace) => n + trace.spans.length, 0)}</span></h3>
        {data.traces.length ? data.traces.flatMap(trace => trace.spans.map((span, index) => (
          <div key={`${trace.traceId}:${index}`} className="lfl-row lfl-span">
            <span className="lfl-method">{span.method}</span>
            <code className="lfl-path">{span.path}</code>
            <span className={`lfl-code${span.status >= 400 || span.status === 0 ? ' is-err' : ''}`}>{span.status || '—'}</span>
            <span className="lfl-dim">{span.ms} ms</span>
          </div>
        ))) : <p className="lfl-dim">{t('calls.requestsGone')}</p>}
      </section>

      <footer className="lfl-foot">
        <code>{turn.generationId}</code>
        {data.traces[0] ? <code>{data.traces[0].traceId}</code> : null}
        <CopyButton text={() => JSON.stringify({ generationId: turn.generationId, diagnostics: d, traces: data.traces }, null, 2)} label={t('copy.diagnostics')} />
      </footer>
    </div>
  )
}
