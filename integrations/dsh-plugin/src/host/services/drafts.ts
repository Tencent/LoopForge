import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname } from 'node:path'
import { PluginError } from '../errors.js'
import type { LoopForgeClient } from '../loopforge/client.js'
import type { Draft, NativeApproval, Reply, Session } from '../loopforge/types.js'
import { sessionPath } from '../sessions.js'
import { isHostMessageKey, msg } from '../i18n.js'

// 「请求批准」(confirm): LoopForge returns platform writes as drafts that the
// client confirms, executes and records, the way LoopForge's own chat does,
// and pauses a turn on writes outside the workspace (native approvals).

const DECLINED = new Set(['declined', 'muted', 'expired', 'rejected'])
const PROPOSAL_ANSWERS = new Set(['declined', 'muted'])
const NATIVE_ANSWERS = new Set(['allow', 'deny'])

/** Drafts that enterprise DB-backed sessions execute via `/sop-drafts/execute` instead of raw `/mcp`. */
function isSopDraft(draft: Draft): boolean {
  if (draft.tool === 'runs_start' || draft.tool === 'issues_dispatch') return true
  if (draft.tool !== 'issues_save' || !draft.proposal) return false
  const body = draft.body
  if (body?.id) return false
  const syncTarget = body?.syncTarget
  return syncTarget === undefined || syncTarget === null || (typeof syncTarget === 'string' && ['', 'local'].includes(syncTarget.trim().toLowerCase()))
}

/** Runner-backed enterprise sessions require `bodyVersion` on proposal decisions. */
function proposalBody(stored: Session | undefined, messageIndex: number, draftIndex: number, decision: string) {
  return {
    messageIndex,
    draftIndex,
    decision,
    ...(stored?.bodyLocation === 'runner' && stored.bodyVersion !== undefined ? { bodyVersion: stored.bodyVersion } : {}),
  }
}

// The assistant is prompted for exactly this wording after a confirmed write.
export const continuationText = (tool: string) =>
  `已确认并执行 ${tool}。请核对这条草稿的保存回执，继续完成原始请求；不要重复刚才的写入，下一项需要确认时提交草稿，全部完成时总结实际结果。`

/** "issues_save" → "保存需求" (or "Save issue"), as LoopForge names platform writes. */
export function draftLabel(tool: string): string {
  const at = tool.lastIndexOf('_')
  const verb = `draft.verb.${tool.slice(at + 1)}`
  const resource = `draft.resource.${tool.slice(0, at)}`
  return at > 0 && isHostMessageKey(verb) && isHostMessageKey(resource) ? msg('draft.label', { verb: msg(verb), resource: msg(resource) }) : tool
}

/** An assistant message's reply: LoopForge stores it as JSON with its drafts. */
export function replyOf(message: { role?: string; content?: unknown } | undefined): Reply | undefined {
  if (message?.role !== 'assistant' || typeof message.content !== 'string') return undefined
  try {
    const reply = JSON.parse(message.content)
    return reply && typeof reply === 'object' && Array.isArray(reply.drafts) ? reply : undefined
  } catch {
    return undefined
  }
}

export interface Operation { tool: string; path?: unknown; query?: unknown; body?: unknown }
const operation = (draft: Draft): Operation => ({ tool: draft.tool, path: draft.path, query: draft.query, body: draft.body })

function canonical(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(canonical)
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.keys(value).sort().filter(key => (value as Record<string, unknown>)[key] !== undefined).map(key => [key, canonical((value as Record<string, unknown>)[key])]))
  }
  return value
}
export const sameOperation = (a: unknown, b: unknown) => JSON.stringify(canonical(a)) === JSON.stringify(canonical(b))

export interface PendingDraft extends Operation {
  messageIndex: number
  draftIndex: number
  label: string
  warnings?: string[]
  saveError?: string
  review?: string
  proposal?: { timing: string; expiresAt: string }
  decision?: string
}

/** The drafts of the latest reply still waiting for the person. */
export function pendingDrafts(session: Pick<Session, 'messages'> | undefined): PendingDraft[] {
  const messages = session?.messages ?? []
  const messageIndex = messages.findLastIndex(message => message?.role === 'assistant')
  const reply = messageIndex >= 0 ? replyOf(messages[messageIndex]) : undefined
  if (!reply) return []
  return reply.drafts.flatMap((draft, draftIndex) => {
    if (!draft?.tool || draft.saved || draft.auto || (draft.decision && DECLINED.has(draft.decision))) return []
    return [{
      messageIndex,
      draftIndex,
      label: draftLabel(draft.tool),
      ...operation(draft),
      ...(draft.warnings?.length ? { warnings: draft.warnings } : {}),
      ...(draft.saveError ? { saveError: draft.saveError } : {}),
      ...(draft.review?.rationale ? { review: draft.review.rationale } : {}),
      ...(draft.proposal ? { proposal: { timing: draft.proposal.timing ?? '', expiresAt: draft.proposal.expiresAt ?? '' }, decision: draft.decision ?? '' } : {}),
    }]
  })
}

export interface Receipt { messageIndex: number; draftIndex: number; tool: string; result: unknown }
export type ReceiptState = 'syncing' | 'failed'
interface Unsaved extends Receipt { state: ReceiptState }
/** A continuation the person still owes the assistant: its receipt is stored now, so it can be sent. */
export interface OwedContinuation { messageIndex: number; draftIndex: number; tool: string; label: string }

/**
 * `saved`: the receipt is stored and the continuation may be sent now.
 * `pending`: the operation ran but its receipt is not stored yet; the Host
 * keeps retrying, and only once it is stored does the conversation offer the
 * continuation (sending it earlier would ask the assistant to check a receipt
 * that is not there, and it might run the write again).
 */
export type DraftOutcome =
  | { tool: string; label: string; continuation: string; receipt: 'saved' }
  | { tool: string; label: string; receipt: 'pending' }
  | { tool: string; alreadyDone: true }

const RECEIPT_RETRY_MS = [1_000, 3_000, 10_000, 30_000]
/** How long a retry waits while a generation is running before it looks again. */
const RECEIPT_BUSY_MS = 5_000

interface Ledger { unsaved: Record<string, Unsaved[]>; owed: Record<string, OwedContinuation[]> }

export interface DraftsOptions {
  /** Where executed-but-unrecorded receipts survive a restart; in memory only when absent. */
  file?: string
  retryMs?: number[]
  busyMs?: number
}

export class Drafts {
  /** Executed drafts whose receipt LoopForge has not stored yet, by session. */
  private readonly unsaved = new Map<string, Unsaved[]>()
  /** Stored receipts whose continuation has not been sent yet, by session. */
  private readonly owed = new Map<string, OwedContinuation[]>()
  private readonly retryMs: number[]
  private readonly busyMs: number

  constructor(private readonly clientOf: () => LoopForgeClient, private readonly options: DraftsOptions = {}) {
    this.retryMs = options.retryMs ?? RECEIPT_RETRY_MS
    this.busyMs = options.busyMs ?? RECEIPT_BUSY_MS
    this.load()
  }

  receiptState(sessionId: string, messageIndex: number, draftIndex: number): ReceiptState | undefined {
    return this.unsaved.get(sessionId)?.find(item => item.messageIndex === messageIndex && item.draftIndex === draftIndex)?.state
  }

  isPending(sessionId: string, messageIndex: number, draftIndex: number) {
    return this.receiptState(sessionId, messageIndex, draftIndex) !== undefined
  }

  owedContinuations(sessionId: string): OwedContinuation[] {
    return this.owed.get(sessionId) ?? []
  }

  /**
   * Hands out one owed continuation exactly once: the page that claims it
   * sends it, so two open pages never both send it.
   */
  claimContinuation(sessionId: string, messageIndex: number, draftIndex: number): { tool: string; continuation: string } | undefined {
    const list = this.owed.get(sessionId) ?? []
    const found = list.find(item => item.messageIndex === messageIndex && item.draftIndex === draftIndex)
    if (!found) return undefined
    this.setList(this.owed, sessionId, list.filter(item => item !== found))
    this.save()
    return { tool: found.tool, continuation: continuationText(found.tool) }
  }

  /** Stores a receipt whose automatic retries gave up, when the person asks. */
  async retryReceipt(sessionId: string, messageIndex: number, draftIndex: number): Promise<{ receipt: 'saved' }> {
    const item = this.unsaved.get(sessionId)?.find(entry => entry.messageIndex === messageIndex && entry.draftIndex === draftIndex)
    if (!item) throw new PluginError('lf.not_found', msg('error.noReceiptToRetry'))
    item.state = 'syncing'
    this.save()
    try {
      await this.storeReceipt(sessionId, item)
    } catch (error) {
      item.state = 'failed'
      this.save()
      throw error
    }
    this.settle(sessionId, item)
    return { receipt: 'saved' }
  }

  async nativeApprovals(sessionId: string, signal?: AbortSignal): Promise<NativeApproval[]> {
    const items = await this.clientOf().get<NativeApproval[]>(`${sessionPath(sessionId)}/native-approvals`, undefined, signal)
    return (Array.isArray(items) ? items : [])
      .filter(item => item?.decision === 'pending' || !item?.decision)
      .map(({ id, tool, summary, input, createdAt }) => ({ id, tool, summary: summary ?? '', input: input ?? null, createdAt }))
  }

  decideNative(sessionId: string, approvalId: string, decision: string, signal?: AbortSignal) {
    if (!NATIVE_ANSWERS.has(decision)) throw new RangeError(msg('error.nativeDecision'))
    return this.clientOf().post(`${sessionPath(sessionId)}/native-approvals/${encodeURIComponent(approvalId)}`, { decision }, signal)
  }

  async decideProposal(sessionId: string, messageIndex: number, draftIndex: number, decision: string, signal?: AbortSignal) {
    if (!PROPOSAL_ANSWERS.has(decision)) throw new RangeError(msg('error.proposalDecision'))
    const client = this.clientOf()
    const path = sessionPath(sessionId)
    const stored = await client.find<Session>(path, undefined, signal).catch(() => undefined)
    await client.post(`${path}/proposals`, proposalBody(stored, messageIndex, draftIndex, decision), signal)
    return { decision }
  }

  /**
   * Executes one confirmed draft: accept a proposal first, refuse when the
   * draft changed since the person saw it, then execute via the server's
   * protocol:
   * - enterprise runner-backed sessions (`bodyLocation === 'runner'`): call
   *   `/confirm-definition` (the server executes and stores the receipt);
   * - enterprise DB-backed SOP drafts (`historyRevision` present): call
   *   `/sop-drafts/execute`, falling back to `/mcp` on 404;
   * - open-source and other DB-backed drafts: call `/mcp` and store the
   *   receipt on a freshly read session (retried if storing fails).
   */
  async apply(sessionId: string, messageIndex: number, draftIndex: number, expected: Operation | undefined, signal?: AbortSignal): Promise<DraftOutcome> {
    const client = this.clientOf()
    const path = sessionPath(sessionId)
    const state = this.receiptState(sessionId, messageIndex, draftIndex)
    if (state) throw new PluginError('lf.receipt_pending', msg(state === 'failed' ? 'error.receiptFailed' : 'error.receiptPending'))
    const generation = await client.find<{ status?: string }>(`${path}/generation`, undefined, signal)
    if (generation?.status === 'running') throw new PluginError('lf.conflict.generation_running', msg('error.generationRunning'))
    let stored = await client.get<Session>(path, undefined, signal)
    let draft = replyOf(stored?.messages?.[messageIndex])?.drafts?.[draftIndex]
    if (!draft) throw new PluginError('lf.not_found', msg('error.draftGone'))
    if (draft.saved) return { tool: draft.tool, alreadyDone: true }
    if (draft.decision && DECLINED.has(draft.decision)) throw new PluginError('lf.conflict.proposal_done', msg('error.proposalDone'))
    if (draft.proposal && !draft.decision) {
      // Accept before running: once a timed-out proposal went back to the
      // assistant, accepting fails and the operation must not run.
      stored = (await client.post<{ session: Session }>(`${path}/proposals`, proposalBody(stored, messageIndex, draftIndex, 'accepted'), signal)).session
      draft = replyOf(stored?.messages?.[messageIndex])?.drafts?.[draftIndex]
      if (!draft || draft.decision !== 'accepted') throw new PluginError('lf.conflict.proposal_done', msg('error.proposalDone'))
    }
    if (expected && !sameOperation(operation(draft), expected)) {
      throw new PluginError('lf.conflict.draft_changed', msg('error.draftChanged'))
    }
    const label = draftLabel(draft.tool)
    if (stored.bodyLocation === 'runner') {
      const reply = await client.post<{ session?: Session; continue?: boolean }>(
        `${path}/confirm-definition`,
        { messageIndex, draftIndex, bodyVersion: stored.bodyVersion },
        signal,
      )
      if (reply?.continue === false) return { tool: draft.tool, alreadyDone: true }
      return { tool: draft.tool, label, continuation: continuationText(draft.tool), receipt: 'saved' }
    }
    const args = {
      ...(draft.path ? { path: draft.path } : {}),
      ...(draft.query ? { query: draft.query } : {}),
      ...(draft.body ? { body: draft.body } : {}),
    }
    const message = stored.messages?.[messageIndex]
    let result: unknown
    if (isSopDraft(draft) && typeof stored.historyRevision === 'number') {
      try {
        result = await client.post(`${path}/sop-drafts/execute`, {
          messageIndex,
          draftIndex,
          historyRevision: stored.historyRevision,
          ...(message?.generationId ? { generationId: message.generationId } : {}),
          ...(message?.createdAt ? { createdAt: message.createdAt } : {}),
        }, signal)
      } catch (error) {
        if (error instanceof PluginError && error.code === 'lf.not_found') {
          result = await client.callTool(sessionId, draft.tool, args, signal)
        } else {
          throw error
        }
      }
    } else {
      result = await client.callTool(sessionId, draft.tool, args, signal)
    }
    const receipt: Receipt = { messageIndex, draftIndex, tool: draft.tool, result }
    try {
      await this.storeReceipt(sessionId, receipt)
      return { tool: draft.tool, label, continuation: continuationText(draft.tool), receipt: 'saved' }
    } catch {
      this.keepForRetry(sessionId, receipt)
      return { tool: draft.tool, label, receipt: 'pending' }
    }
  }

  /**
   * Writes one receipt onto the latest stored session, touching nothing else.
   * LoopForge stores a session whole, so this never runs while a generation
   * is writing the same session.
   */
  private async storeReceipt(sessionId: string, receipt: Receipt) {
    const client = this.clientOf()
    const path = sessionPath(sessionId)
    const generation = await client.find<{ status?: string }>(`${path}/generation`)
    if (generation?.status === 'running') throw new PluginError('lf.conflict.generation_running', msg('error.generationRunning'))
    const latest = await client.get<Session>(path)
    const message = latest?.messages?.[receipt.messageIndex]
    const reply = replyOf(message)
    const draft = reply?.drafts?.[receipt.draftIndex]
    if (!message || !reply || !draft || draft.tool !== receipt.tool) throw new PluginError('lf.not_found', msg('error.noDraftForReceipt'))
    if (draft.saved) return
    draft.saved = true
    draft.savedResult = receipt.result
    message.content = JSON.stringify(reply)
    const { title: _title, titleEdited: _edited, titleGenerated: _generated, ...rest } = latest
    await client.put(path, rest)
  }

  private keepForRetry(sessionId: string, receipt: Receipt) {
    const item: Unsaved = { ...receipt, state: 'syncing' }
    this.setList(this.unsaved, sessionId, [...(this.unsaved.get(sessionId) ?? []), item])
    this.save()
    this.retry(sessionId, item, 0)
  }

  /** Automatic retries; a running generation postpones an attempt without using it up. */
  private retry(sessionId: string, item: Unsaved, index: number, delay = this.retryMs[index]) {
    if (delay === undefined) {
      item.state = 'failed'
      this.save()
      return
    }
    const timer = setTimeout(() => {
      if (item.state !== 'syncing' || !this.unsaved.get(sessionId)?.includes(item)) return
      this.storeReceipt(sessionId, item).then(
        () => this.settle(sessionId, item),
        error => {
          if (error instanceof PluginError && error.code === 'lf.conflict.generation_running') this.retry(sessionId, item, index, this.busyMs)
          else this.retry(sessionId, item, index + 1)
        },
      )
    }, delay)
    timer.unref?.()
  }

  /** The receipt is stored: the draft is done, and its continuation is now owed. */
  private settle(sessionId: string, item: Unsaved) {
    this.setList(this.unsaved, sessionId, (this.unsaved.get(sessionId) ?? []).filter(entry => entry !== item))
    const owed = { messageIndex: item.messageIndex, draftIndex: item.draftIndex, tool: item.tool, label: draftLabel(item.tool) }
    this.setList(this.owed, sessionId, [...(this.owed.get(sessionId) ?? []).filter(entry => entry.messageIndex !== item.messageIndex || entry.draftIndex !== item.draftIndex), owed])
    this.save()
  }

  private setList<T>(map: Map<string, T[]>, sessionId: string, list: T[]) {
    if (list.length) map.set(sessionId, list)
    else map.delete(sessionId)
  }

  private load() {
    if (!this.options.file || !existsSync(this.options.file)) return
    try {
      const ledger = JSON.parse(readFileSync(this.options.file, 'utf8')) as Partial<Ledger>
      for (const [sessionId, list] of Object.entries(ledger.owed ?? {})) this.setList(this.owed, sessionId, list)
      for (const [sessionId, list] of Object.entries(ledger.unsaved ?? {})) {
        this.setList(this.unsaved, sessionId, list)
        // A restart interrupted these retries: start them again.
        for (const item of list) if (item.state === 'syncing') this.retry(sessionId, item, 0)
      }
    } catch { /* an unreadable ledger starts empty */ }
  }

  private save() {
    if (!this.options.file) return
    const ledger: Ledger = { unsaved: Object.fromEntries(this.unsaved), owed: Object.fromEntries(this.owed) }
    try {
      mkdirSync(dirname(this.options.file), { recursive: true })
      writeFileSync(this.options.file, JSON.stringify(ledger), { mode: 0o600 })
    } catch { /* kept in memory for this run */ }
  }
}
