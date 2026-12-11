import { request } from '../../core/api'
import type { LfCore } from '../../core/core'
import { isMessageKey, tr, type T } from '../../core/locale'
import { Resource } from '../../core/resource'

export interface RunSummary {
  id: string
  status: string
  workflowId: string
  workflowName: string
  input: string
  createdAt: string
  updatedAt: string
  progress: { done: number; total: number }
  waiting: string[]
  failed: string[]
  nodes: { id: string; name: string; status: string }[]
  artifactCount: number
  error?: string
}
export interface RunNode { id: string; name: string; type: string; status: string; attempt: number; startedAt: string; finishedAt: string; error: string; output: string }
export interface RunDetail extends Omit<RunSummary, 'nodes' | 'artifactCount'> {
  nodes: RunNode[]
  edges: { source: string; target: string; when: string }[]
  artifacts: { id: string; name: string; path: string; mediaType: string; size: number; nodeId: string }[]
}
export interface Draft {
  messageIndex: number
  draftIndex: number
  label: string
  tool: string
  path?: Record<string, unknown>
  query?: Record<string, unknown>
  body?: Record<string, unknown>
  warnings?: string[]
  saveError?: string
  review?: string
  proposal?: { timing: string; expiresAt: string }
  decision?: string
  /** The operation ran; its result is being written back, or writing it back gave up. */
  receipt?: 'syncing' | 'failed'
}
/** A confirmed write whose result is now stored: its continuation can be sent. */
export interface OwedContinuation { messageIndex: number; draftIndex: number; tool: string; label: string }
export interface NativeApproval { id: string; tool: string; summary: string; input: unknown; createdAt: string }
export interface FileItem { id: string; name: string; path?: string; mediaType?: string; mimeType?: string; size?: number; nodeId?: string; source: 'attachment' | 'artifact'; runId?: string; runName?: string }
export interface ConversationView {
  configured: boolean
  stale?: boolean
  studioUrl?: string
  sessionId?: string
  exists?: boolean
  title?: string
  projectId?: string
  generating?: boolean
  active?: boolean
  pendingCount?: number
  runs?: RunSummary[]
  workflows?: { id: string; name: string; status: string; version: number; nodes: number }[]
  roles?: { id: string; name: string }[]
  files?: FileItem[]
  workspace?: { available: boolean; runId: string; reason: string; changes: { path: string; repository: string; status: string }[] }
  confirmations?: { drafts: Draft[]; approvals: NativeApproval[]; continuations?: OwedContinuation[] }
}

const POLL_GENERATING_MS = 2_500
const POLL_ACTIVE_MS = 4_000
// A reply that drafts a write must surface its reminder soon after the turn
// ends; the Host answers repeated reads from a 3s cache.
const POLL_IDLE_MS = 8_000

export function conversationResource(core: LfCore, sessionId: string): Resource<ConversationView> {
  return core.resource(`conversation:${sessionId}`, () => new Resource<ConversationView>({
    load: signal => request<ConversationView>('/conversation', { query: { session: sessionId }, signal, op: 'conversation.read' }),
    persistKey: `loopforge.v2.conversation:${sessionId}`,
    isStale: data => !!data.stale,
    interval: data => (data?.generating ? POLL_GENERATING_MS : data?.active ? POLL_ACTIVE_MS : POLL_IDLE_MS),
  }))
}

export type PendingItem =
  | { kind: 'native'; key: string; approval: NativeApproval }
  | { kind: 'gate'; key: string; run: RunSummary; nodeId: string; nodeName: string; step: number; draft?: Draft }
  | { kind: 'draft'; key: string; draft: Draft }

/**
 * Everything waiting on the person, most urgent first: a write this turn is
 * paused on, then Loop gates, then platform writes to confirm. A drafted
 * `runs_approve` for a waiting gate is the same decision and joins its card;
 * one for a gate no longer waiting is stale and is dropped.
 */
export function pendingItems(view: ConversationView | undefined): PendingItem[] {
  if (!view?.exists) return []
  const drafts = view.confirmations?.drafts ?? []
  const approvals = view.confirmations?.approvals ?? []
  const used = new Set<Draft>()
  const isApproveFor = (draft: Draft, runId: string, nodeId: string) =>
    draft.tool === 'runs_approve' && (draft.path?.id === runId || draft.path?.runId === runId) && (!draft.body?.nodeId || draft.body.nodeId === nodeId)
  const gates: PendingItem[] = (view.runs ?? []).flatMap(run => run.waiting.map(nodeId => {
    // A draft that already ran keeps its own card: it offers the write-back, not approval.
    const draft = drafts.find(entry => !entry.receipt && isApproveFor(entry, run.id, nodeId))
    if (draft) used.add(draft)
    const index = run.nodes.findIndex(node => node.id === nodeId)
    return { kind: 'gate' as const, key: `gate:${run.id}:${nodeId}`, run, nodeId, nodeName: run.nodes[index]?.name ?? nodeId, step: index + 1, draft }
  }))
  const waitingRuns = new Set((view.runs ?? []).filter(run => run.waiting.length).map(run => run.id))
  const rest = drafts.filter(draft => !used.has(draft) && !(draft.tool === 'runs_approve' && !waitingRuns.has(String(draft.path?.id ?? draft.path?.runId ?? ''))))
  return [
    ...approvals.map(approval => ({ kind: 'native' as const, key: `native:${approval.id}`, approval })),
    ...gates,
    ...rest.map(draft => ({ kind: 'draft' as const, key: `draft:${draft.messageIndex}:${draft.draftIndex}`, draft })),
  ]
}

export function pendingSummary(item: PendingItem, t: T): string {
  switch (item.kind) {
    case 'native': return t('pending.summary.native', { text: item.approval.summary || item.approval.tool })
    case 'gate': return t('pending.summary.gate', { text: item.nodeName })
    case 'draft': return t('pending.summary.draft', { text: item.draft.label })
  }
}

// —— actions (each is one Host operation; the UI only calls it) ——

export const operationOf = (draft: Draft) => ({ tool: draft.tool, path: draft.path, query: draft.query, body: draft.body })

export function confirmDraft(sessionId: string, draft: Draft) {
  return request<{ tool: string; label?: string; continuation?: string; receipt?: 'saved' | 'pending'; alreadyDone?: boolean }>('/confirm', {
    body: { session: sessionId, kind: 'draft', messageIndex: draft.messageIndex, draftIndex: draft.draftIndex, expected: operationOf(draft) },
    op: 'confirm',
  })
}

/** Writes back the result of an operation that already ran, after automatic retries gave up. */
export function retryReceipt(sessionId: string, draft: Draft) {
  return request<{ receipt: 'saved' }>('/confirm', { body: { session: sessionId, kind: 'receipt', messageIndex: draft.messageIndex, draftIndex: draft.draftIndex }, op: 'confirm' })
}

/** Takes an owed continuation; empty when another page already took it. */
export function claimContinuation(sessionId: string, owed: OwedContinuation) {
  return request<{ continuation?: string }>('/confirm', { body: { session: sessionId, kind: 'continue', messageIndex: owed.messageIndex, draftIndex: owed.draftIndex }, op: 'confirm' })
}

export function decideProposal(sessionId: string, draft: Draft, decision: 'declined' | 'muted') {
  return request('/confirm', { body: { session: sessionId, kind: 'proposal', messageIndex: draft.messageIndex, draftIndex: draft.draftIndex, decision }, op: 'confirm' })
}

export function decideNative(sessionId: string, approvalId: string, decision: 'allow' | 'deny') {
  return request('/confirm', { body: { session: sessionId, kind: 'native', approvalId, decision }, op: 'confirm' })
}

export function runAction(sessionId: string, input: { runId: string; action: 'approve' | 'reject' | 'retry'; nodeId: string; reason?: string; targetId?: string }) {
  return request<RunDetail>('/run/action', { body: { session: sessionId, ...input }, op: 'run.action' })
}

export function fetchRun(sessionId: string, runId: string, signal?: AbortSignal) {
  return request<RunDetail>('/run', { query: { session: sessionId, id: runId }, signal, op: 'run.read' })
}

/** Sends LoopForge's continuation as the person, so the assistant carries on after a confirmed write. */
export async function sendAsPerson(core: LfCore, sessionId: string, text: string) {
  const live = core.ctx.get('sessions')?.binding(sessionId)?.session
  if (!live) throw new Error(tr('error.sessionClosed'))
  const result = await live.prompt([{ type: 'text', text }], 'queue')
  if (result && result.ok === false) throw new Error(result.error?.message ?? tr('error.continuationFailed'))
}

export const STATUS_TONE: Record<string, 'ok' | 'warn' | 'err' | 'busy' | 'idle'> = {
  succeeded: 'ok', completed: 'ok', skipped: 'idle', waiting: 'warn', waiting_approval: 'warn', failed: 'err', cancelled: 'idle',
  running: 'busy', queued: 'idle', pending: 'idle', unknown: 'idle',
}
/** A run or node status in words; an unknown status shows as it is. */
export function statusText(status: string, t: T): string {
  const key = `status.${status}`
  return isMessageKey(key) ? t(key) : status
}

export function relativeTime(iso: string | undefined, t: T): string {
  if (!iso) return ''
  const seconds = Math.round((Date.now() - Date.parse(iso)) / 1000)
  if (!Number.isFinite(seconds)) return ''
  if (seconds < 45) return t('time.now')
  if (seconds < 3600) return t('time.minutes', { n: Math.round(seconds / 60) })
  if (seconds < 86_400) return t('time.hours', { n: Math.round(seconds / 3600) })
  return t('time.days', { n: Math.round(seconds / 86_400) })
}
