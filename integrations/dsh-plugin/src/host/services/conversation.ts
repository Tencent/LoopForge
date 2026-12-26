import { PluginError } from '../errors.js'
import type { LoopForgeClient } from '../loopforge/client.js'
import type { Run, Session, Workflow } from '../loopforge/types.js'
import { assistantSessionId, sessionPath } from '../sessions.js'
import { pendingDrafts, replyOf, type Drafts } from './drafts.js'
import { Swr } from './swr.js'
import { msg } from '../i18n.js'

const WORKFLOW_TTL_MS = 60_000
const LOG_LIMIT = 200
const ARTIFACT_TEXT_LIMIT = 512 * 1024
const ACTIVE_RUN = new Set(['running', 'waiting', 'queued', 'pending'])
const ACTIONS = new Set(['approve', 'reject', 'retry'])
const enc = encodeURIComponent

const clip = (value: unknown, limit = 200) => {
  const text = String(value ?? '').replace(/\s+/gu, ' ').trim()
  return text.length > limit ? `${text.slice(0, limit - 1)}…` : text
}

function nodeRows(run: Run) {
  const states = run.nodes ?? {}
  const definitions = new Map((run.workflowSnapshot?.nodes ?? []).map(node => [node.id, node]))
  const ordered = [...definitions.keys()]
  const ids = [...ordered, ...Object.keys(states).filter(id => !definitions.has(id))]
  return ids.map(id => {
    const state = states[id] ?? { status: 'pending' }
    const status = state.status ?? 'pending'
    return {
      id,
      name: definitions.get(id)?.name ?? id,
      type: definitions.get(id)?.type ?? '',
      status,
      attempt: state.attempt ?? 0,
      startedAt: state.startedAt ?? '',
      finishedAt: state.finishedAt ?? '',
      error: status === 'succeeded' ? '' : clip(state.error, 400),
    }
  })
}

export function runDetail(run: Run) {
  const nodes = nodeRows(run)
  const states = run.nodes ?? {}
  return {
    id: run.id,
    status: run.status,
    workflowId: run.workflowId,
    workflowName: run.workflowSnapshot?.name || run.workflowId,
    input: clip(run.input),
    createdAt: run.createdAt ?? '',
    updatedAt: run.updatedAt ?? '',
    progress: { done: nodes.filter(node => node.status === 'succeeded' || node.status === 'skipped').length, total: nodes.length },
    waiting: nodes.filter(node => node.status === 'waiting_approval').map(node => node.id),
    failed: nodes.filter(node => node.status === 'failed').map(node => node.id),
    nodes: nodes.map(node => ({ ...node, output: clip(states[node.id]?.output, 4000) })),
    edges: (run.workflowSnapshot?.edges ?? []).map(edge => ({ source: edge.source, target: edge.target, when: edge.when ?? '' })),
    artifacts: (run.artifacts ?? []).map(artifact => ({
      id: artifact.id,
      name: artifact.name || artifact.path || artifact.id,
      path: artifact.path ?? '',
      mediaType: artifact.mediaType ?? '',
      size: artifact.size ?? 0,
      nodeId: artifact.nodeId ?? '',
    })),
  }
}
export type RunDetail = ReturnType<typeof runDetail>

export function workflowView(workflow: Workflow) {
  return {
    id: workflow.id,
    name: workflow.name || workflow.id,
    description: workflow.description ?? '',
    status: workflow.status ?? '',
    version: workflow.version ?? 0,
    projectId: workflow.projectId ?? '',
    generic: workflow.generic === true,
    nodes: (workflow.nodes ?? []).map(node => ({
      id: node.id, name: node.name || node.id, type: node.type ?? '', agentId: node.agentId ?? '',
      scriptLanguage: node.scriptLanguage ?? '', script: node.script ?? '', rejectTo: node.rejectTo ?? '',
    })),
    edges: (workflow.edges ?? []).map(edge => ({
      source: edge.source, target: edge.target, when: edge.when ?? '',
      condition: edge.condition?.values?.join(' / ') ?? edge.condition?.artifact ?? '',
    })),
  }
}

/** Everything a stored conversation points at: runs it started, Loops and roles it saved, files exchanged. */
export function conversationRefs(session: Session | undefined) {
  const runs = new Set<string>()
  const workflows = new Set<string>()
  const roles = new Map<string, { id: string; name: string }>()
  const attachments = new Map<string, { id: string; name: string; mimeType: string; size: number }>()
  for (const message of session?.messages ?? []) {
    for (const id of message.runIds ?? []) runs.add(id)
    for (const asset of message.assets ?? []) {
      if (asset.kind === 'run' && asset.id) runs.add(asset.id)
      if (asset.kind === 'sop' && asset.id) workflows.add(asset.id)
      if (asset.kind === 'role' && asset.id) roles.set(asset.id, { id: asset.id, name: asset.name || asset.id })
    }
    for (const file of message.attachments ?? []) {
      if (file.id) attachments.set(file.id, { id: file.id, name: file.name || file.id, mimeType: file.mimeType ?? '', size: file.size ?? 0 })
    }
    // A confirmed draft carries its receipt instead: the run or Loop it made.
    for (const draft of replyOf(message)?.drafts ?? []) {
      const receipt = draft?.saved ? (draft.savedResult as Record<string, unknown> | undefined) : undefined
      if (!receipt || typeof receipt !== 'object') continue
      if (typeof receipt.runId === 'string' && receipt.runId) runs.add(receipt.runId)
      if (typeof receipt.id === 'string' && receipt.id && draft.tool.startsWith('runs_')) runs.add(receipt.id)
      if (typeof receipt.id === 'string' && receipt.id && draft.tool.startsWith('workflows_')) workflows.add(receipt.id)
    }
  }
  return { runs: [...runs], workflows: [...workflows], roles: [...roles.values()], attachments: [...attachments.values()] }
}

/**
 * The panel's view of one DSH session. It answers only for runs, Loops, files
 * and workspace changes that belong to that session's conversation.
 */
export class ConversationService {
  readonly views: Swr<Awaited<ReturnType<ConversationService['build']>>>
  private readonly finishedRuns = new Map<string, RunDetail>()
  private readonly workflowCache = new Map<string, { at: number; value: Promise<{ id: string; name: string; status: string; version: number; nodes: number; error?: string }> }>()

  constructor(
    private readonly clientOf: () => LoopForgeClient,
    private readonly drafts: Drafts,
    private readonly studioUrl: () => string,
  ) {
    this.views = new Swr(dshSessionId => this.build(dshSessionId), { freshMs: 3_000, staleMs: 60_000 })
  }

  forget(dshSessionId: string) {
    this.views.forget(dshSessionId)
  }

  reset() {
    this.views.clear()
    this.finishedRuns.clear()
    this.workflowCache.clear()
  }

  private runSummary(id: string): Promise<RunDetail | { id: string; status: string; error: string }> {
    const finished = this.finishedRuns.get(id)
    if (finished) return Promise.resolve(finished)
    return this.clientOf().get<Run>(`/api/runs/${enc(id)}`).then(runDetail).then(detail => {
      if (!ACTIVE_RUN.has(detail.status)) this.finishedRuns.set(id, detail)
      return detail
    }, (error: Error) => ({ id, status: 'unknown', error: error.message }))
  }

  private workflowSummary(id: string) {
    const hit = this.workflowCache.get(id)
    if (hit && Date.now() - hit.at < WORKFLOW_TTL_MS) return hit.value
    const value = this.clientOf().get<Workflow>(`/api/workflows/${enc(id)}`).then(
      (workflow): { id: string; name: string; status: string; version: number; nodes: number; error?: string } => {
        const view = workflowView(workflow)
        return { id: view.id, name: view.name, status: view.status, version: view.version, nodes: view.nodes.length }
      },
      (error: Error) => ({ id, name: id, status: 'unknown', version: 0, nodes: 0, error: error.message }),
    )
    this.workflowCache.set(id, { at: Date.now(), value })
    value.then(summary => { if (summary.error) this.workflowCache.delete(id) })
    return value
  }

  private async build(dshSessionId: string) {
    const client = this.clientOf()
    const sessionId = assistantSessionId(dshSessionId)
    const base = { studioUrl: this.studioUrl(), sessionId }
    const session = await client.find<Session>(sessionPath(sessionId))
    const none = { drafts: [] as ReturnType<typeof pendingDrafts>, approvals: [] as Awaited<ReturnType<Drafts['nativeApprovals']>>, continuations: [] as ReturnType<Drafts['owedContinuations']> }
    if (!session) {
      return { ...base, exists: false, title: '', projectId: '', runs: [], workflows: [], roles: [], files: [], workspace: { available: false, runId: '', reason: '', changes: [] as { path: string; repository: string; status: string }[] }, pendingCount: 0, confirmations: none, generating: false, active: false }
    }
    const refs = conversationRefs(session)
    const known = Promise.all(refs.workflows.map(id => this.workflowSummary(id)))
    const [details, workspace, generation] = await Promise.all([
      Promise.all(refs.runs.map(id => this.runSummary(id))),
      this.workspace(session.workspaceRunId),
      client.find<{ status?: string }>(`${sessionPath(sessionId)}/generation`).catch(() => undefined),
    ])
    const generating = generation?.status === 'running'
    const confirmations = {
      drafts: generating ? [] : pendingDrafts(session).map(draft => {
        const receipt = this.drafts.receiptState(sessionId, draft.messageIndex, draft.draftIndex)
        return { ...draft, ...(receipt ? { receipt } : {}) }
      }),
      approvals: generating ? await this.drafts.nativeApprovals(sessionId).catch(() => []) : [],
      continuations: this.drafts.owedContinuations(sessionId),
    }
    const extra = [...new Set(details.map(run => ('workflowId' in run ? run.workflowId : '')).filter(id => id && !refs.workflows.includes(id)))]
    const workflows = [...await known, ...await Promise.all(extra.map(id => this.workflowSummary(id)))]
    const runs = details
      .map(run => ('nodes' in run
        ? { ...run, nodes: run.nodes.map(node => ({ id: node.id, name: node.name, status: node.status })), edges: undefined, artifacts: undefined, artifactCount: run.artifacts.length }
        : run))
      .sort((a, b) => String(('createdAt' in b && b.createdAt) || '').localeCompare(String(('createdAt' in a && a.createdAt) || '')))
    const files = [
      ...refs.attachments.map(file => ({ ...file, source: 'attachment' as const })),
      ...details.flatMap(run => ('artifacts' in run ? run.artifacts.map(artifact => ({ ...artifact, source: 'artifact' as const, runId: run.id, runName: run.workflowName })) : [])),
    ]
    const waiting = runs.reduce((count, run) => count + ('waiting' in run ? run.waiting.length : 0), 0)
    return {
      ...base,
      exists: true,
      title: session.title ?? '',
      projectId: session.projectId ?? '',
      runs,
      workflows,
      roles: refs.roles,
      files,
      workspace,
      pendingCount: waiting + confirmations.drafts.length + confirmations.approvals.length,
      active: generating || runs.some(run => ACTIVE_RUN.has(run.status)),
      confirmations,
      generating,
    }
  }

  private async workspace(runId: string | undefined) {
    if (!runId) return { available: false, runId: '', reason: '', changes: [] as { path: string; repository: string; status: string }[] }
    try {
      const info = await this.clientOf().get<{ available?: boolean; warning?: string; changes?: { path: string; repository?: string; index?: string; worktree?: string }[] }>(`/api/runs/${enc(runId)}/workspace`)
      return {
        runId,
        available: info?.available !== false,
        reason: info?.warning ?? '',
        changes: (info?.changes ?? []).map(change => ({ path: change.path, repository: change.repository ?? '', status: `${change.index ?? ''}${change.worktree ?? ''}`.trim() || 'M' })),
      }
    } catch (error) {
      return { runId, available: false, reason: error instanceof Error ? error.message : String(error), changes: [] }
    }
  }

  /**
   * A conversation only gains runs, Loops and files, so any cached view that
   * already contains the item proves membership; only a miss rebuilds.
   */
  private async owned<T extends Awaited<ReturnType<ConversationService['build']>>>(dshSessionId: string, predicate: (view: T) => boolean, what: string) {
    const cached = this.views.peek(dshSessionId) as T | undefined
    if (cached && predicate(cached)) return cached
    const view = (await this.views.rebuild(dshSessionId)) as T
    if (!predicate(view)) throw new PluginError('plugin.not_in_conversation', msg('error.notInConversation', { what }))
    return view
  }

  async run(dshSessionId: string, runId: string, signal?: AbortSignal) {
    await this.owned(dshSessionId, view => view.runs.some(run => run.id === runId), msg('error.what.run', { id: runId }))
    return runDetail(await this.clientOf().get<Run>(`/api/runs/${enc(runId)}`, undefined, signal))
  }

  async runLogs(dshSessionId: string, runId: string, nodeId: string, signal?: AbortSignal) {
    await this.owned(dshSessionId, view => view.runs.some(run => run.id === runId), msg('error.what.run', { id: runId }))
    const page = await this.clientOf().get<{ logs?: Record<string, unknown>[]; hasMore?: boolean }>(`/api/runs/${enc(runId)}/logs`, { nodeId, limit: LOG_LIMIT }, signal)
    return {
      logs: (page?.logs ?? []).map(log => ({
        sequence: log.sequence as number,
        time: (log.timestamp as string) ?? '',
        nodeId: ((log.context as Record<string, string> | undefined)?.nodeId) ?? '',
        stream: (log.stream as string) ?? '',
        level: (log.level as string) ?? '',
        body: (log.body as string) ?? '',
      })),
      hasMore: page?.hasMore === true,
    }
  }

  async artifact(dshSessionId: string, runId: string, artifactId: string, signal?: AbortSignal) {
    const view = await this.owned(dshSessionId, current => current.files.some(file => file.source === 'artifact' && 'runId' in file && file.runId === runId && file.id === artifactId), msg('error.what.artifact', { id: artifactId }))
    const file = view.files.find(entry => 'runId' in entry && entry.runId === runId && entry.id === artifactId)!
    const response = await this.clientOf().send('GET', `/api/runs/${enc(runId)}/artifacts/${enc(artifactId)}`, { signal })
    const content = await response.text()
    return {
      name: file.name,
      path: 'path' in file ? file.path : '',
      mediaType: ('mediaType' in file && file.mediaType) || response.headers.get('content-type') || 'text/plain',
      content: content.length > ARTIFACT_TEXT_LIMIT ? content.slice(0, ARTIFACT_TEXT_LIMIT) : content,
      truncated: content.length > ARTIFACT_TEXT_LIMIT,
    }
  }

  /** An artifact's bytes as LoopForge serves them, for previews that are not text. */
  async artifactRaw(dshSessionId: string, runId: string, artifactId: string, signal?: AbortSignal) {
    await this.owned(dshSessionId, current => current.files.some(file => file.source === 'artifact' && 'runId' in file && file.runId === runId && file.id === artifactId), msg('error.what.artifact', { id: artifactId }))
    return this.clientOf().send('GET', `/api/runs/${enc(runId)}/artifacts/${enc(artifactId)}`, { signal })
  }

  async attachment(dshSessionId: string, attachmentId: string, signal?: AbortSignal) {
    await this.owned(dshSessionId, view => view.files.some(file => file.source === 'attachment' && file.id === attachmentId), msg('error.what.attachment', { id: attachmentId }))
    return this.clientOf().send('GET', `/api/assistant/attachments/${enc(attachmentId)}`, { signal })
  }

  async workflow(dshSessionId: string, workflowId: string, signal?: AbortSignal) {
    await this.owned(dshSessionId, view => view.workflows.some(workflow => workflow.id === workflowId), `Loop ${workflowId} `)
    return workflowView(await this.clientOf().get<Workflow>(`/api/workflows/${enc(workflowId)}`, undefined, signal))
  }

  async diff(dshSessionId: string, path: string, signal?: AbortSignal) {
    const view = await this.owned(dshSessionId, current => current.workspace.changes.some(change => change.path === path), msg('error.what.file', { path }))
    const result = await this.clientOf().get<{ diff?: string; truncated?: boolean }>(`/api/runs/${enc(view.workspace.runId)}/workspace/diff`, { path }, signal)
    return { path, diff: result?.diff ?? '', truncated: result?.truncated === true }
  }

  async act(dshSessionId: string, input: { runId?: string; action?: string; nodeId?: string; reason?: string; targetId?: string }, signal?: AbortSignal) {
    const { runId, action, nodeId, reason, targetId } = input
    if (!runId || !action || !ACTIONS.has(action)) throw new RangeError(msg('error.runAction'))
    if (!nodeId) throw new RangeError(msg('error.missingNode'))
    if (action === 'reject' && !reason?.trim()) throw new RangeError(msg('error.rejectReason'))
    const detail = await this.run(dshSessionId, runId, signal)
    const node = detail.nodes.find(entry => entry.id === nodeId)
    const allowed = action === 'retry' ? node?.status === 'failed' : node?.status === 'waiting_approval'
    if (!allowed) throw new PluginError('lf.conflict.session_changed', msg('error.nodeBlocked', { name: node?.name ?? nodeId, action: msg(action === 'retry' ? 'error.nodeBlocked.retry' : 'error.nodeBlocked.approve'), status: node?.status ?? msg('error.unknownStatus') }))
    const body: Record<string, string> = { nodeId }
    if (reason?.trim()) body.reason = reason.trim()
    if (action === 'reject' && targetId) body.targetId = targetId
    await this.clientOf().post(`/api/runs/${enc(runId)}/${action}`, body, signal)
    this.forget(dshSessionId)
    return runDetail(await this.clientOf().get<Run>(`/api/runs/${enc(runId)}`, undefined, signal))
  }
}
