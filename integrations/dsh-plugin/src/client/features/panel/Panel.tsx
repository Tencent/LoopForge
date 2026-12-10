import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { request } from '../../core/api'
import type { LfCore } from '../../core/core'
import { isConnectionError, toLfError, type LfError } from '../../core/errors'
import { useResource } from '../../core/resource'
import { useStore } from '../../core/store'
import { ErrorNotice } from '../../ui/ErrorNotice'
import { ChevronRight, External, LoopForgeMark, Refresh, Search, Spinner } from '../../ui/icons'
import { useLf } from '../../ui/root'
import {
  STATUS_TEXT, STATUS_TONE, conversationResource, pendingItems, relativeTime, runAction,
  type ConversationView, type FileItem, type PendingItem, type RunSummary,
} from '../conversation/model'
import { PendingList } from '../pending/Pending'

export interface PanelTab {
  id: string
  order: number
  title: string
  badge?: (view: ConversationView, pending: PendingItem[]) => number | undefined
  visible?: (view: ConversationView, pending: PendingItem[]) => boolean
  render: (props: { sessionId: string; view: ConversationView; pending: PendingItem[]; refresh: () => void }) => ReactNode
}

/** Built-in tabs; other features add theirs to `core.panelTabs` the same way. */
export function registerBuiltinTabs(core: LfCore) {
  const tabs: PanelTab[] = [
    {
      id: 'pending', order: 0, title: '待处理',
      visible: (_view, pending) => pending.length > 0,
      badge: (_view, pending) => pending.length,
      render: ({ sessionId, pending, refresh }) => <PendingList sessionId={sessionId} items={pending} onChanged={refresh} />,
    },
    { id: 'artifacts', order: 10, title: '产物', badge: view => (view.runs?.length ?? 0) + (view.files?.length ?? 0) || undefined, render: props => <ArtifactsTab {...props} /> },
    { id: 'loops', order: 20, title: 'LOOP', badge: view => view.workflows?.length || undefined, render: props => <LoopsTab {...props} /> },
    { id: 'changes', order: 30, title: '改动', badge: view => view.workspace?.changes.length || undefined, render: props => <ChangesTab {...props} /> },
  ]
  return tabs.map(tab => core.panelTabs.register(tab as never))
}

export function Panel({ sessionId, visible }: { sessionId: string; visible: boolean }) {
  const { core } = useLf()
  const resource = useMemo(() => (visible ? conversationResource(core, sessionId) : undefined), [core, sessionId, visible])
  const { data, error, loading } = useResource(resource)
  const tabs = useStore(core.panelTabs.store) as unknown as PanelTab[]
  const pending = pendingItems(data)
  const shown = data ? tabs.filter(tab => !tab.visible || tab.visible(data, pending)) : []
  const [selected, setSelected] = useState('artifacts')
  const previous = useRef('artifacts')
  const hadPending = useRef(false)

  // 待处理 comes forward when something new waits, and the panel returns to
  // where the person was once everything is handled.
  useEffect(() => {
    const has = pending.length > 0
    if (has && !hadPending.current) {
      if (selected !== 'pending') previous.current = selected
      setSelected('pending')
    }
    if (!has && hadPending.current && selected === 'pending') setSelected(previous.current)
    hadPending.current = has
  }, [pending.length, selected])

  const current = shown.find(tab => tab.id === selected) ?? shown.find(tab => tab.id === 'artifacts') ?? shown[0]
  const refresh = () => { void resource?.refresh() }

  if (data && !data.configured) {
    return (
      <div className="lfx-empty">
        <LoopForgeMark size={28} />
        <p className="lfx-empty-title">尚未连接 LoopForge</p>
        <p className="lfx-empty-text">在插件配置里填写地址和访问密钥后，这里会显示本对话的运行、产物和等你处理的事。</p>
        <button type="button" className="lf-btn is-primary" onClick={core.openSettings}>去设置</button>
      </div>
    )
  }
  return (
    <div className="lfx">
      <div className="lfx-tabs" role="tablist" aria-label="LoopForge">
        {shown.map(tab => {
          const badge = data ? tab.badge?.(data, pending) : undefined
          return (
            <button key={tab.id} type="button" role="tab" aria-selected={tab.id === current?.id} className={`lfx-tab${tab.id === 'pending' ? ' is-pending' : ''}`}
              onClick={() => setSelected(tab.id)}>
              {tab.title}{badge ? <span className={`lfx-tab-badge${tab.id === 'pending' ? ' is-hot' : ''}`}>{badge}</span> : null}
            </button>
          )
        })}
        <span className="lfx-tabs-spacer" />
        <button type="button" className="lf-btn is-ghost is-sm" aria-label="刷新" onClick={refresh} disabled={loading}>{loading ? <Spinner size={12} /> : <Refresh size={13} />}</button>
      </div>
      {error && (!data || isConnectionError(error)) ? <div className="lfx-error"><ErrorNotice error={error} op="conversation.read" session={sessionId} onRetry={refresh} /></div> : null}
      {data?.stale ? <span className="lf-sr">数据可能不是最新的，正在刷新</span> : null}
      <div className="lfx-body" key={current?.id} role="tabpanel">
        {!data ? <PanelSkeleton /> : !data.exists ? (
          <div className="lfx-empty is-quiet"><p className="lfx-empty-text">发送第一条消息后，这里会显示 LoopForge 为这个对话做的事：运行、产物、改动和等你处理的审批。</p></div>
        ) : current?.render({ sessionId, view: data, pending, refresh })}
      </div>
    </div>
  )
}

function PanelSkeleton() {
  return <div className="lfx-skeleton">{[70, 92, 56].map(width => <span key={width} className="lf-skeleton" style={{ width: `${width}%` }} />)}</div>
}

function StatusPill({ status }: { status: string }) {
  const tone = STATUS_TONE[status] ?? 'idle'
  return <span className={`lfx-pill is-${tone}`}><span className={`lf-dot is-${tone === 'busy' ? 'busy' : tone}`} />{STATUS_TEXT[status] ?? status}</span>
}

function ArtifactsTab({ sessionId, view, refresh }: { sessionId: string; view: ConversationView; refresh: () => void }) {
  const [query, setQuery] = useState('')
  const [preview, setPreview] = useState<FileItem>()
  const q = query.trim().toLowerCase()
  const runs = (view.runs ?? []).filter(run => !q || `${run.workflowName} ${run.input}`.toLowerCase().includes(q))
  const files = (view.files ?? []).filter(file => !q || `${file.name} ${file.path ?? ''}`.toLowerCase().includes(q))
  if (preview) return <FilePreview sessionId={sessionId} file={preview} onBack={() => setPreview(undefined)} />
  return (
    <div className="lfx-section-list">
      {(view.runs?.length ?? 0) + (view.files?.length ?? 0) > 4 ? (
        <div className="lf-input-wrap lfx-search">
          <input className="lf-input" value={query} onChange={event => setQuery(event.target.value)} placeholder="搜索运行和文件" />
          <span className="lf-input-tail" style={{ color: 'var(--lf-fg4)', display: 'inline-flex', padding: '0 6px' }}><Search size={14} /></span>
        </div>
      ) : null}
      {runs.length ? <h3 className="lfx-h">运行</h3> : null}
      {runs.map(run => <RunRow key={run.id} sessionId={sessionId} run={run} studioUrl={view.studioUrl} onChanged={refresh} />)}
      {files.length ? <h3 className="lfx-h">文件</h3> : null}
      {files.map(file => (
        <button key={`${file.source}:${file.runId ?? ''}:${file.id}`} type="button" className="lfx-file" onClick={() => setPreview(file)}>
          <span className="lfx-file-icon" aria-hidden>{fileBadge(file)}</span>
          <span className="lfx-file-main"><span className="lfx-file-name">{file.name}</span><span className="lfx-file-meta">{file.source === 'artifact' ? `${file.runName ?? ''}${file.path ? ` · ${file.path}` : ''}` : '对话附件'}</span></span>
          <ChevronRight size={14} className="lfx-file-go" />
        </button>
      ))}
      {!runs.length && !files.length ? <p className="lfx-none">{q ? '没有匹配的内容。' : '这个对话还没有运行或文件。'}</p> : null}
    </div>
  )
}

function RunRow({ sessionId, run, studioUrl, onChanged }: { sessionId: string; run: RunSummary; studioUrl?: string; onChanged: () => void }) {
  const [open, setOpen] = useState(false)
  const [busy, setBusy] = useState<string>()
  const [error, setError] = useState<LfError>()
  const ratio = run.progress.total ? run.progress.done / run.progress.total : 0
  const retry = async (nodeId: string) => {
    setBusy(nodeId)
    setError(undefined)
    try { await runAction(sessionId, { runId: run.id, action: 'retry', nodeId }); onChanged() } catch (failure) { setError(toLfError(failure, 'run.action')) } finally { setBusy(undefined) }
  }
  return (
    <div className={`lfx-run${open ? ' is-open' : ''}`}>
      <button type="button" className="lfx-run-head" aria-expanded={open} onClick={() => setOpen(value => !value)}>
        <ChevronRight size={14} className="lfx-run-chevron" />
        <span className="lfx-run-main">
          <span className="lfx-run-name">{run.workflowName}</span>
          <span className="lfx-run-meta">{run.input ? `${run.input} · ` : ''}{relativeTime(run.updatedAt || run.createdAt)}</span>
        </span>
        <StatusPill status={run.status} />
      </button>
      <div className="lfx-progress" aria-hidden><span style={{ transform: `scaleX(${ratio})` }} className={`is-${STATUS_TONE[run.status] ?? 'idle'}`} /></div>
      <div className="lfx-run-body"><div>
        <ol className="lfx-steps">
          {run.nodes.map(node => (
            <li key={node.id} className={`lfx-step is-${STATUS_TONE[node.status] ?? 'idle'}`}>
              <span className="lfx-step-dot" />
              <span className="lfx-step-name">{node.name}</span>
              <span className="lfx-step-status">{STATUS_TEXT[node.status] ?? node.status}</span>
              {node.status === 'failed' ? <button type="button" className="lf-btn is-sm" onClick={() => retry(node.id)} disabled={!!busy}>{busy === node.id ? <Spinner size={11} /> : null}重试</button> : null}
            </li>
          ))}
        </ol>
        {error ? <ErrorNotice compact error={error} op="run.action" session={sessionId} /> : null}
        {studioUrl ? <a className="lfs-link lfx-studio" href={`${studioUrl}/#/runs/${encodeURIComponent(run.id)}`} target="_blank" rel="noopener noreferrer">在 LoopForge 中查看<External size={12} /></a> : null}
      </div></div>
    </div>
  )
}

function FilePreview({ sessionId, file, onBack }: { sessionId: string; file: FileItem; onBack: () => void }) {
  const [state, setState] = useState<{ content?: string; truncated?: boolean; error?: LfError }>({})
  useEffect(() => {
    const controller = new AbortController()
    const load = file.source === 'artifact'
      ? request<{ content: string; truncated: boolean }>('/run/artifact', { query: { session: sessionId, id: file.runId, artifact: file.id }, signal: controller.signal, op: 'run.artifact' })
      : fetch(`/api/loopforge/v1/attachment?session=${encodeURIComponent(sessionId)}&id=${encodeURIComponent(file.id)}`, { signal: controller.signal }).then(response => response.text()).then(content => ({ content, truncated: false }))
    load.then(value => setState(value), failure => { if (!controller.signal.aborted) setState({ error: toLfError(failure, 'run.artifact') }) })
    return () => controller.abort()
  }, [sessionId, file])
  return (
    <div className="lfx-preview">
      <button type="button" className="lfc-back" onClick={onBack}><ChevronRight size={12} style={{ transform: 'rotate(180deg)' }} />返回</button>
      <h3 className="lfx-preview-title">{file.name}</h3>
      {file.path ? <p className="lfx-file-meta">{file.path}</p> : null}
      {state.error ? <ErrorNotice error={state.error} op="run.artifact" session={sessionId} /> : state.content === undefined ? <PanelSkeleton /> : (
        <pre className="lfx-pre">{state.content}{state.truncated ? '\n\n…（内容较长，只显示前 512KB）' : ''}</pre>
      )}
    </div>
  )
}

const fileBadge = (file: FileItem) => {
  const source = file.path || file.name
  const dot = source.lastIndexOf('.')
  return dot > 0 && dot > source.lastIndexOf('/') ? source.slice(dot + 1, dot + 5).toUpperCase() : 'FILE'
}

function LoopsTab({ view }: { view: ConversationView }) {
  const loops = view.workflows ?? []
  if (!loops.length) return <p className="lfx-none">这个对话还没有涉及 LOOP。</p>
  return (
    <div className="lfx-section-list">
      {loops.map(loop => (
        <a key={loop.id} className="lfx-file" href={view.studioUrl ? `${view.studioUrl}/#/flow/${encodeURIComponent(loop.id)}` : undefined} target="_blank" rel="noopener noreferrer">
          <span className="lfx-file-icon is-loop" aria-hidden><LoopForgeMark size={14} /></span>
          <span className="lfx-file-main"><span className="lfx-file-name">{loop.name}</span><span className="lfx-file-meta">{loop.nodes} 个节点 · v{loop.version} · {loop.status}</span></span>
          <External size={13} className="lfx-file-go" />
        </a>
      ))}
    </div>
  )
}

function ChangesTab({ sessionId, view }: { sessionId: string; view: ConversationView }) {
  const [open, setOpen] = useState<string>()
  const [diff, setDiff] = useState<{ path: string; diff?: string; error?: LfError }>()
  const changes = view.workspace?.changes ?? []
  useEffect(() => {
    if (!open) return
    const controller = new AbortController()
    setDiff({ path: open })
    request<{ diff: string }>('/changes/diff', { query: { session: sessionId, path: open }, signal: controller.signal, op: 'changes.diff' })
      .then(result => setDiff({ path: open, diff: result.diff }), failure => { if (!controller.signal.aborted) setDiff({ path: open, error: toLfError(failure, 'changes.diff') }) })
    return () => controller.abort()
  }, [open, sessionId])
  if (!changes.length) return <p className="lfx-none">{view.workspace?.reason || '对话工作区里还没有未提交的改动。'}</p>
  return (
    <div className="lfx-section-list">
      {changes.map(change => (
        <div key={change.path} className={`lfx-change${open === change.path ? ' is-open' : ''}`}>
          <button type="button" className="lfx-file" onClick={() => setOpen(current => (current === change.path ? undefined : change.path))} aria-expanded={open === change.path}>
            <span className={`lfx-change-status is-${change.status.trim().charAt(0)}`}>{change.status}</span>
            <span className="lfx-file-main"><span className="lfx-file-name">{change.path}</span>{change.repository ? <span className="lfx-file-meta">{change.repository}</span> : null}</span>
            <ChevronRight size={14} className="lfx-run-chevron" />
          </button>
          {open === change.path ? (
            diff?.error ? <ErrorNotice compact error={diff.error} op="changes.diff" session={sessionId} /> : diff?.diff === undefined ? <PanelSkeleton /> : (
              <pre className="lfx-pre lfx-diff">{diff.diff.split('\n').map((line, index) => <span key={index} className={line.startsWith('+') && !line.startsWith('+++') ? 'is-add' : line.startsWith('-') && !line.startsWith('---') ? 'is-del' : line.startsWith('@@') ? 'is-hunk' : ''}>{line}{'\n'}</span>)}</pre>
            )
          ) : null}
        </div>
      ))}
    </div>
  )
}

export function PanelTitle({ sessionId }: { sessionId: string }) {
  const { core } = useLf()
  const resource = useMemo(() => conversationResource(core, sessionId), [core, sessionId])
  const { data } = useResource(resource)
  const count = pendingItems(data).length
  return <span className="lfx-title"><LoopForgeMark size={14} />LoopForge{count ? <span className="lfx-tab-badge is-hot" aria-label={`${count} 项等你处理`}>{count}</span> : null}</span>
}
