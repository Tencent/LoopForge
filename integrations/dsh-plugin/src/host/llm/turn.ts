import { randomUUID } from 'node:crypto'
import { PluginError } from '../errors.js'
import type { LoopForgeClient } from '../loopforge/client.js'
import type { Activity, Attachment, ExecutionTarget, Generation, KnowledgeRef, Message, Reference, Session } from '../loopforge/types.js'
import { pendingDrafts, type Drafts } from '../services/drafts.js'
import { assistantSessionId, sessionPath } from '../sessions.js'
import { msg } from '../i18n.js'

const IDLE_RECONNECT_MS = 20_000
const RECONNECT_DELAY_MS = 500
const APPROVAL_POLL_MS = 2_500
const TITLE_LENGTH = 36
const TERMINAL = new Set(['completed', 'succeeded', 'cancelled', 'failed', 'error'])

export interface TurnInput {
  message: string
  references: Reference[]
  /** Files the person attached to this message, uploaded to LoopForge into the conversation's project. */
  files?: LocalFile[]
  /** DSH's history, used only when LoopForge has not stored the conversation yet. */
  history: Message[]
  model?: string
  effort?: string
  approvalMode: string
  /** Told the id of the LoopForge generation this turn started. */
  onGeneration?: (generationId: string) => void
  /** Where a new conversation starts; resolved only for the first message. */
  place: (signal?: AbortSignal) => Promise<{ projectId: string; knowledgeRefs: KnowledgeRef[]; execution: ExecutionTarget }>
}

export interface LocalFile { name: string; mimeType: string; read: () => Promise<Uint8Array> }

export type TurnStep =
  | { activity: Activity }
  | { notice: string }
  | { result: { message: string; awaiting: number } }

/**
 * Follows a generation until it ends. The first frame of every connection is
 * a summary of all activity so far, later frames carry one increment each, so
 * a reconnect after silence or a dropped stream loses nothing.
 */
async function* activityOf(client: LoopForgeClient, sessionId: string, generationId: string, signal: AbortSignal | undefined, idleMs: number): AsyncGenerator<Activity | Generation> {
  let seen = 0
  for (;;) {
    const idle = new AbortController()
    let timer: NodeJS.Timeout | undefined
    const arm = () => {
      clearTimeout(timer)
      timer = setTimeout(() => idle.abort(), idleMs)
    }
    arm()
    try {
      const combined = signal ? AbortSignal.any([signal, idle.signal]) : idle.signal
      for await (const frame of client.followGeneration(sessionId, combined)) {
        arm()
        if (frame.id && frame.id !== generationId) continue
        if (frame.stream) {
          const summary = frame.stream.activity ?? []
          for (const [index, item] of summary.entries()) {
            if (index + 1 > seen) yield item
          }
          seen = Math.max(seen, frame.stream.sequence ?? summary.length)
        }
        for (const event of frame.events ?? []) {
          if (event.sequence <= seen) continue
          seen = event.sequence
          yield event.data
        }
        if (TERMINAL.has(frame.status)) {
          yield frame
          return
        }
      }
    } catch (error) {
      if (signal?.aborted || !idle.signal.aborted) throw error
    } finally {
      clearTimeout(timer)
    }
    await new Promise(resolve => setTimeout(resolve, RECONNECT_DELAY_MS))
  }
}

/** Interleaves `source` with a check every `ms`, so a turn that waits on the person still says so. */
async function* withChecks<T>(source: AsyncGenerator<T>, ms: number, check: () => Promise<string[]>): AsyncGenerator<{ item: T } | { notice: string }> {
  let next = source.next()
  try {
    for (;;) {
      let timer: NodeJS.Timeout | undefined
      const tick = new Promise<'tick'>(resolve => { timer = setTimeout(() => resolve('tick'), ms) })
      const winner = await Promise.race([next, tick])
      clearTimeout(timer)
      if (winner === 'tick') {
        for (const notice of await check().catch(() => [])) yield { notice }
        continue
      }
      if (winner.done) return
      yield { item: winner.value }
      next = source.next()
    }
  } finally {
    await source.return?.(undefined)
  }
}

async function start(client: LoopForgeClient, body: Record<string, unknown>, sessionId: string, signal?: AbortSignal): Promise<string> {
  try {
    const started = await client.post<{ id: string }>('/api/assistant/generations', body, signal)
    return started.id
  } catch (error) {
    // A retried request after a lost response finds its own generation running.
    if (error instanceof PluginError && error.code.startsWith('lf.conflict')) {
      const current = await client.find<Generation>(`${sessionPath(sessionId)}/generation`, undefined, signal).catch(() => undefined)
      if (current?.status === 'running' && current.clientRequestId === body.clientRequestId) return current.id
    }
    throw error
  }
}

/**
 * Runs one LoopForge assistant turn for a DSH session, the same way LoopForge's
 * web client does, yielding activity while the assistant works and one result.
 */
export async function* chatTurn(client: LoopForgeClient, drafts: Drafts, dshSessionId: string, input: TurnInput, signal?: AbortSignal, idleMs = IDLE_RECONNECT_MS): AsyncGenerator<TurnStep> {
  const sessionId = assistantSessionId(dshSessionId)
  const stored = await client.find<Session>(sessionPath(sessionId), { view: 'transcript' }, signal)
  const place = stored ? undefined : await input.place(signal)
  const messages = stored ? (Array.isArray(stored.messages) ? stored.messages : []) : input.history
  const projectId = stored ? stored.projectId ?? '' : place?.projectId ?? ''
  if (!stored && place?.knowledgeRefs.length) {
    // Knowledge bases attach to a stored conversation, so create it first.
    await client.put(sessionPath(sessionId), {
      id: sessionId,
      projectId,
      knowledgeRefs: place.knowledgeRefs,
      executionTarget: place.execution,
      title: input.message.trim().slice(0, TITLE_LENGTH) || 'LoopForge',
      messages,
    }, signal)
  }
  const attachments: Attachment[] = []
  for (const file of input.files ?? []) attachments.push(await client.upload({ name: file.name, mimeType: file.mimeType, bytes: await file.read() }, projectId, signal))
  const body: Record<string, unknown> = {
    sessionId,
    clientRequestId: randomUUID().replaceAll('-', ''),
    messages: [...messages, {
      role: 'user',
      content: input.message,
      ...(input.references.length ? { references: input.references } : {}),
      ...(attachments.length ? { attachments } : {}),
    }],
    approvalMode: input.approvalMode,
    ...(projectId ? { projectId } : {}),
    ...(place ? { executionTarget: place.execution } : {}),
    ...(input.model ? { model: input.model } : {}),
    ...(input.effort ? { effort: input.effort } : {}),
  }
  const generationId = await start(client, body, sessionId, signal)
  input.onGeneration?.(generationId)
  const cancel = () => { client.post(`${sessionPath(sessionId)}/generation/cancel`, {}, undefined, { generationId }).catch(() => {}) }
  signal?.addEventListener('abort', cancel, { once: true })
  const asked = new Set<string>()
  const checkApprovals = async () => {
    if (input.approvalMode !== 'confirm') return []
    const waiting = await drafts.nativeApprovals(sessionId, signal)
    return waiting.filter(item => !asked.has(item.id)).map(item => {
      asked.add(item.id)
      return msg('reply.authorize', { text: item.summary || item.tool })
    })
  }
  try {
    for await (const step of withChecks(activityOf(client, sessionId, generationId, signal, idleMs), APPROVAL_POLL_MS, checkApprovals)) {
      if ('notice' in step) {
        yield { notice: step.notice }
        continue
      }
      const item = step.item
      if (!('status' in item)) {
        yield { activity: item }
        continue
      }
      const generation = item as Generation
      if (generation.status === 'cancelled') throw new PluginError('lf.bad_request', generation.error || msg('error.generationStopped'))
      if (generation.error || !generation.reply) throw new PluginError('lf.server', generation.error || msg('error.noReply', { status: generation.status }))
      const awaiting = pendingDrafts({ messages: [{ role: 'assistant', content: JSON.stringify(generation.reply) }] }).length
      yield { result: { message: generation.reply.message ?? '', awaiting } }
      return
    }
    throw new PluginError('net.unreachable', msg('error.streamEnded'))
  } finally {
    signal?.removeEventListener('abort', cancel)
  }
}
