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

export type DraftOutcome =
  | { tool: string; label: string; continuation: string; receipt: 'saved' | 'pending' }
  | { tool: string; alreadyDone: true }

const RECEIPT_RETRY_MS = [1_000, 3_000, 10_000, 30_000]

export class Drafts {
  /** Executed drafts whose receipt LoopForge has not stored yet, by session. */
  private readonly unsaved = new Map<string, Receipt[]>()

  constructor(private readonly clientOf: () => LoopForgeClient) {}

  isPending(sessionId: string, messageIndex: number, draftIndex: number) {
    return !!this.unsaved.get(sessionId)?.some(item => item.messageIndex === messageIndex && item.draftIndex === draftIndex)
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
    await this.clientOf().post(`${sessionPath(sessionId)}/proposals`, { messageIndex, draftIndex, decision }, signal)
    return { decision }
  }

  /**
   * Executes one confirmed draft: accept a proposal first, refuse when the
   * draft changed since the person saw it, run it through MCP in this
   * conversation, then store the receipt on the draft. The receipt is merged
   * into a freshly read session, so writes made meanwhile elsewhere survive;
   * when storing it fails the receipt is kept and retried, and the draft
   * cannot be confirmed again.
   */
  async apply(sessionId: string, messageIndex: number, draftIndex: number, expected: Operation | undefined, signal?: AbortSignal): Promise<DraftOutcome> {
    const client = this.clientOf()
    const path = sessionPath(sessionId)
    if (this.isPending(sessionId, messageIndex, draftIndex)) {
      throw new PluginError('lf.receipt_pending', msg('error.receiptPending'))
    }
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
      stored = (await client.post<{ session: Session }>(`${path}/proposals`, { messageIndex, draftIndex, decision: 'accepted' }, signal)).session
      draft = replyOf(stored?.messages?.[messageIndex])?.drafts?.[draftIndex]
      if (!draft || draft.decision !== 'accepted') throw new PluginError('lf.conflict.proposal_done', msg('error.proposalDone'))
    }
    if (expected && !sameOperation(operation(draft), expected)) {
      throw new PluginError('lf.conflict.draft_changed', msg('error.draftChanged'))
    }
    const args = {
      ...(draft.path ? { path: draft.path } : {}),
      ...(draft.query ? { query: draft.query } : {}),
      ...(draft.body ? { body: draft.body } : {}),
    }
    const result = await client.callTool(sessionId, draft.tool, args, signal)
    const receipt: Receipt = { messageIndex, draftIndex, tool: draft.tool, result }
    const base = { tool: draft.tool, label: draftLabel(draft.tool), continuation: continuationText(draft.tool) }
    try {
      await this.storeReceipt(sessionId, receipt)
      return { ...base, receipt: 'saved' }
    } catch {
      this.keepForRetry(sessionId, receipt)
      return { ...base, receipt: 'pending' }
    }
  }

  /** Writes one receipt onto the latest stored session, touching nothing else. */
  private async storeReceipt(sessionId: string, receipt: Receipt) {
    const client = this.clientOf()
    const path = sessionPath(sessionId)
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
    const list = this.unsaved.get(sessionId) ?? []
    list.push(receipt)
    this.unsaved.set(sessionId, list)
    const attempt = (index: number) => {
      const delay = RECEIPT_RETRY_MS[index]
      if (delay === undefined) return
      const timer = setTimeout(() => {
        this.storeReceipt(sessionId, receipt).then(
          () => this.settle(sessionId, receipt),
          () => attempt(index + 1),
        )
      }, delay)
      timer.unref?.()
    }
    attempt(0)
  }

  private settle(sessionId: string, receipt: Receipt) {
    const rest = (this.unsaved.get(sessionId) ?? []).filter(item => item !== receipt)
    if (rest.length) this.unsaved.set(sessionId, rest)
    else this.unsaved.delete(sessionId)
  }
}
