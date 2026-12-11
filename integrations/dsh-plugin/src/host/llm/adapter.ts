import { asPluginError, PluginError } from '../errors.js'
import type { LoopForgeClient } from '../loopforge/client.js'
import type { Activity, ExecutionTarget, KnowledgeRef, Message } from '../loopforge/types.js'
import { extractReferences } from '../references.js'
import { DEFAULT_MODEL, defaultEffort, type CatalogService } from '../services/catalog.js'
import type { Drafts } from '../services/drafts.js'
import { newTraceId, type TraceStore } from '../trace.js'
import { readFile } from 'node:fs/promises'
import { chatTurn, type LocalFile } from './turn.js'
import { msg } from '../i18n.js'

export const PROVIDER = 'loopforge'
const TITLE_LIMIT = 30
const CONTEXT_WINDOW = 200_000
const EFFORT_NAMES: Record<string, string> = { low: 'Low', medium: 'Medium', high: 'High', xhigh: 'Extra high', max: 'Max' }

/** One activity item as reasoning text: thinking arrives as fragments, status and tools as lines. */
export function thoughtText(activity: Activity, written: boolean): string {
  const line = (text: string) => `${written ? '\n' : ''}${text}\n`
  switch (activity.kind) {
    case 'thinking': return activity.text ?? ''
    case 'thinkingStart': return written ? '\n' : ''
    case 'status': return activity.text ? line(`· ${activity.text}`) : ''
    case 'tool': return activity.tool ? line(`· ${[activity.tool, activity.detail].filter(Boolean).join(': ')}`) : ''
    default: return ''
  }
}

interface DshMessage { role: string; content: unknown; source?: { kind?: string } }

// DSH hands every attached file to adapters as this handle text naming its
// stored copy (dsh-llm fileHandleText); names and paths are JSON strings.
const FILE_HANDLE = /\[File ("(?:[^"\\]|\\.)*") \((\d+) bytes, sha256:[0-9a-f]+\)(?:: verbatim read-only copy saved at ("(?:[^"\\]|\\.)*")\.[^\]]*| was uploaded[^\]]*)\]/gu
// LoopForge's own limit for one conversation attachment.
const ATTACHMENT_LIMIT = 10 * 1024 * 1024
const MIME_TYPES: Record<string, string> = {
  txt: 'text/plain', md: 'text/markdown', csv: 'text/csv', json: 'application/json', yaml: 'text/yaml', yml: 'text/yaml', log: 'text/plain',
  pdf: 'application/pdf', zip: 'application/zip', png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif', webp: 'image/webp',
}

function messageText(message: DshMessage): string {
  if (typeof message.content === 'string') return message.content
  if (!Array.isArray(message.content)) return ''
  return message.content.filter(block => block?.type === 'text').map(block => String(block.text).replace(FILE_HANDLE, '')).join('\n').trim()
}

export interface ImageRef { attachmentId: string; mediaType: string; bytes: number; name?: string }

/**
 * The files and images the person attached to the message being sent, ready
 * to upload to LoopForge. A file LoopForge could not take stops the turn: it
 * is never dropped silently.
 */
export function attachedFiles(messages: DshMessage[], imagePath: (ref: ImageRef) => string | undefined): LocalFile[] {
  const start = messages.findLastIndex(message => message.role === 'assistant') + 1
  const files: LocalFile[] = []
  const take = (name: string, bytes: number, path: string | undefined, mimeType: string) => {
    if (!path) throw new PluginError('plugin.invalid_input', msg('error.attachmentUnreadable', { name }), { detail: msg('error.attachmentUnreadable.detail') })
    if (bytes > ATTACHMENT_LIMIT) throw new PluginError('plugin.invalid_input', msg('error.attachmentTooLarge', { name }))
    files.push({ name, mimeType, read: () => readFile(path) })
  }
  for (const message of messages.slice(start)) {
    if (message.role !== 'user' || (message.source && message.source.kind !== 'user') || !Array.isArray(message.content)) continue
    for (const block of message.content) {
      if (block?.type === 'image' && block.attachment) {
        const ref = block.attachment as ImageRef
        take(ref.name || `image-${files.length + 1}.${ref.mediaType.split('/')[1] ?? 'png'}`, ref.bytes, imagePath(ref), ref.mediaType)
      }
      if (block?.type !== 'text') continue
      for (const found of String(block.text).matchAll(FILE_HANDLE)) {
        const name = JSON.parse(found[1]!) as string
        const extension = name.includes('.') ? name.split('.').pop()!.toLowerCase() : ''
        take(name, Number(found[2]), found[3] ? JSON.parse(found[3]) as string : undefined, MIME_TYPES[extension] ?? 'application/octet-stream')
      }
    }
  }
  return files
}

/** What the person typed and what LoopForge answered; DSH's runtime notices stay in DSH. */
export function conversationMessages(messages: DshMessage[]): Message[] {
  return messages
    .filter(message => (message.role === 'user' && (!message.source || message.source.kind === 'user')) || message.role === 'assistant')
    .map(message => ({ role: message.role as Message['role'], content: messageText(message) }))
    .filter(message => message.content)
}

// DSH appends a snapshot of each `@` cited DSH session after the citing message.
const SESSION_SNAPSHOT = '<referenced-sessions>'

/** Whether the turn being sent cites DSH sessions, which LoopForge has no notion of. */
export function citesDshSessions(messages: DshMessage[]): boolean {
  const start = messages.findLastIndex(message => message.role === 'assistant') + 1
  return messages.slice(start).some(message => message.role === 'user' && messageText(message).includes(SESSION_SNAPSHOT))
}

function titleFrom(messages: DshMessage[]): string {
  const prompt = messages.filter(message => message.role === 'user').map(messageText).find(Boolean) ?? ''
  let text = prompt
  const start = prompt.indexOf('[')
  if (start >= 0) {
    try {
      const items = JSON.parse(prompt.slice(start))
      const first = Array.isArray(items) ? items.find(Boolean) : undefined
      const value = typeof first === 'string' ? first : first?.text ?? first?.content
      if (typeof value === 'string' && value.trim()) text = value
    } catch { /* not the JSON framing */ }
  }
  const line = extractReferences(text).content.split('\n').map(part => part.trim()).find(Boolean) ?? ''
  return line.length > TITLE_LIMIT ? `${line.slice(0, TITLE_LIMIT - 1)}…` : line || 'LoopForge'
}

function* textReply(text: string, index = 0) {
  yield { type: 'block-start', index, blockType: 'text' }
  yield { type: 'text-delta', index, text }
  yield { type: 'block-end', index, block: { type: 'text', text } }
  yield { type: 'finish', reason: { kind: 'stop' } }
}

export interface AdapterDeps {
  client: () => LoopForgeClient
  catalog: CatalogService
  drafts: Drafts
  traces: TraceStore
  approvalOf: (dshSessionId: string) => Promise<string>
  placeOf: (dshSessionId: string, signal?: AbortSignal) => Promise<{ projectId: string; knowledgeRefs: KnowledgeRef[]; execution: ExecutionTarget }>
  onTurn: (dshSessionId: string) => void
  /** Where DSH keeps an attached image's bytes on this machine. */
  imagePath: (ref: ImageRef) => string | undefined
}

/**
 * LoopForge assistant models served as a DSH model provider. A turn on one of
 * these models is answered by the LoopForge assistant with its own platform
 * tools; DSH's tool schemas and system prompt are not forwarded.
 */
export class LoopForgeModels {
  constructor(private readonly deps: AdapterDeps) {}

  providerInfo(provider: string) { return { id: provider, name: 'LoopForge' } }
  providerRetryPolicy() { return undefined }
  imageRequestPricing() { return undefined }
  imageRequestTarget(_provider: string, _model: string, image: { width: number; height: number; bytes: number }) {
    return { width: image.width, height: image.height, maxBytes: image.bytes }
  }

  async listModels(provider: string) {
    try {
      const { models } = await this.deps.catalog.get()
      return models.map(model => ({ provider, id: model.id, name: model.name || model.id, ...(model.family ? { description: model.family } : {}) }))
    } catch {
      return []
    }
  }

  async resolveModel(provider: string, model: string, signal?: AbortSignal) {
    const entry = (await this.deps.catalog.get(signal).catch(() => undefined))?.models.find(candidate => candidate.id === model)
    const efforts = entry?.efforts ?? []
    return {
      provider,
      id: model,
      name: entry?.name || model,
      context: { contextWindow: CONTEXT_WINDOW },
      ...(efforts.length ? { reasoning: { efforts: efforts.map(id => ({ id, name: EFFORT_NAMES[id] ?? id })), defaultEffort: defaultEffort(efforts) } } : {}),
    }
  }

  async prepareCall(provider: string, model: string, signal?: AbortSignal) {
    return { model: await this.resolveModel(provider, model, signal), stream: (options: Record<string, unknown>) => this.stream(options) }
  }

  async *stream(options: Record<string, any>) {
    const messages = (options.messages ?? []) as DshMessage[]
    // DSH's own housekeeping calls are answered locally: sending them to
    // LoopForge would open extra conversations.
    if (options.purpose) {
      yield* textReply(options.purpose === 'session-title' ? titleFrom(messages) : msg('turn.compactionNote'))
      return
    }
    // Without the DSH session there is no conversation to bind to; a shared
    // fallback id would merge unrelated conversations into one.
    if (!options.sessionId) throw new PluginError('plugin.not_in_conversation', msg('error.noSession'))
    const dshSessionId = String(options.sessionId)
    const traceId = newTraceId()
    const record = this.deps.traces.open(traceId, 'llm.turn')
    this.deps.onTurn(dshSessionId)
    let reasoning = ''
    let reasoningOpen = false
    try {
      const steps = await this.deps.traces.run(traceId, 'llm.turn', async () => this.turn(options, messages, dshSessionId))
      for await (const step of steps) {
        const delta = 'activity' in step ? thoughtText(step.activity, reasoning !== '') : 'notice' in step ? thoughtText({ kind: 'status', text: step.notice }, reasoning !== '') : ''
        if ('result' in step) {
          if (reasoningOpen) yield { type: 'block-end', index: 0, block: { type: 'reasoning', text: reasoning } }
          const awaiting = step.result.awaiting ? `\n\n> ${msg('reply.awaiting', { count: step.result.awaiting })}` : ''
          yield* textReply(`${step.result.message || msg('reply.empty')}${awaiting}`, reasoningOpen ? 1 : 0)
          return
        }
        if (!delta) continue
        if (!reasoningOpen) {
          reasoningOpen = true
          yield { type: 'block-start', index: 0, blockType: 'reasoning' }
        }
        reasoning += delta
        yield { type: 'reasoning-delta', index: 0, text: delta }
      }
    } catch (error) {
      if (options.signal?.aborted) throw error
      const failure = asPluginError(error)
      this.deps.traces.fail(traceId, failure.code, failure.message)
      record.ms = Date.now() - Date.parse(record.at)
      throw new Error(`${failure.message}${failure.detail ? ` ${failure.detail}` : ''}${msg('error.traceSuffix', { trace: traceId })}`, { cause: error })
    } finally {
      this.deps.onTurn(dshSessionId)
    }
  }

  private async turn(options: Record<string, any>, messages: DshMessage[], dshSessionId: string) {
    if (citesDshSessions(messages)) {
      throw new PluginError('plugin.unsupported_reference', msg('error.dshReference'), { detail: msg('error.dshReference.detail') })
    }
    const files = attachedFiles(messages, this.deps.imagePath)
    const conversation = conversationMessages(messages)
    const latest = conversation.findLastIndex(message => message.role === 'user')
    const typed = extractReferences(latest >= 0 ? conversation[latest].content : '')
    const approvalMode = await this.deps.approvalOf(dshSessionId)
    const traceId = this.deps.traces.current()?.traceId
    const generator = chatTurn(this.deps.client(), this.deps.drafts, dshSessionId, {
      message: typed.content || msg(files.length ? 'turn.seeAttachments' : 'turn.emptyMessage'),
      references: typed.references,
      files,
      history: conversation.slice(0, Math.max(latest, 0)).map(message => ({ ...message, content: extractReferences(message.content).content })),
      model: options.model && options.model !== DEFAULT_MODEL ? String(options.model) : undefined,
      effort: options.reasoningEffort ? String(options.reasoningEffort) : undefined,
      approvalMode,
      place: signal => this.deps.placeOf(dshSessionId, signal),
      onGeneration: generationId => { if (traceId) this.deps.traces.tag(traceId, generationId) },
    }, options.signal)
    // Keep every LoopForge call of this turn inside its trace.
    const traces = this.deps.traces
    return (async function* () {
      for (;;) {
        const next = await traces.run(traceId!, 'llm.turn', () => generator.next())
        if (next.done) return
        yield next.value
      }
    })()
  }
}
