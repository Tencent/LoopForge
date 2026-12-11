import { PluginError } from '../errors.js'
import type { LoopForgeClient } from '../loopforge/client.js'
import type { Session } from '../loopforge/types.js'
import { assistantSessionId, sessionPath } from '../sessions.js'
import type { TraceStore } from '../trace.js'
import { msg } from '../i18n.js'

const SNIPPET = 140

interface StoredMessage {
  role?: string
  content?: unknown
  generationId?: string
  model?: string
  startedAt?: string
  createdAt?: string
  unfinished?: boolean
  usage?: Record<string, number>
}

export interface CallTurn {
  generationId: string
  prompt: string
  reply: string
  model: string
  status: 'completed' | 'unfinished' | 'running'
  startedAt?: string
  finishedAt?: string
  usage?: Record<string, number>
}

// Older turns stored DSH's handle text for an attached file; show its name only.
const FILE_HANDLE = /\[File "((?:[^"\\]|\\.)*)" \(\d+ bytes[^\]]*\]/gu

const snippet = (value: unknown) => {
  const text = (typeof value === 'string' ? value : JSON.stringify(value ?? ''))
    .replace(FILE_HANDLE, (_match, name: string) => msg('calls.attachment', { name }))
    .replace(/\s+/gu, ' ')
    .trim()
  return text.length > SNIPPET ? `${text.slice(0, SNIPPET - 1)}…` : text
}

/**
 * The call log of a LoopForge conversation: one entry per turn, read from the
 * conversation LoopForge keeps, and for one turn LoopForge's own diagnostics
 * of that generation next to the Host's requests while running it.
 */
export class CallLogService {
  constructor(private readonly clientOf: () => LoopForgeClient, private readonly traces: TraceStore) {}

  async turns(dshSessionId: string, signal?: AbortSignal) {
    const client = this.clientOf()
    const sessionId = assistantSessionId(dshSessionId)
    const [session, current] = await Promise.all([
      client.find<Session>(sessionPath(sessionId), undefined, signal),
      client.find<{ id?: string; status?: string; startedAt?: string }>(`${sessionPath(sessionId)}/generation`, undefined, signal).catch(() => undefined),
    ])
    if (!session) return { exists: false, sessionId, turns: [] as CallTurn[] }
    const messages = (session.messages ?? []) as StoredMessage[]
    const turns: CallTurn[] = []
    messages.forEach((message, index) => {
      if (message.role !== 'assistant' || !message.generationId) return
      const prompt = messages.slice(0, index).reverse().find(entry => entry.role === 'user')
      turns.push({
        generationId: message.generationId,
        prompt: snippet(prompt?.content),
        reply: snippet(message.content),
        model: message.model ?? '',
        status: message.unfinished ? 'unfinished' : 'completed',
        ...(message.startedAt ? { startedAt: message.startedAt } : {}),
        ...(message.createdAt ? { finishedAt: message.createdAt } : {}),
        ...(message.usage ? { usage: message.usage } : {}),
      })
    })
    if (current?.id && current.status === 'running' && !turns.some(turn => turn.generationId === current.id)) {
      const prompt = [...messages].reverse().find(entry => entry.role === 'user')
      turns.push({ generationId: current.id, prompt: snippet(prompt?.content), reply: '', model: '', status: 'running', ...(current.startedAt ? { startedAt: current.startedAt } : {}) })
    }
    return {
      exists: true,
      sessionId,
      projectId: session.projectId ?? '',
      executionTarget: session.executionTarget,
      runtimeMode: (session as { runtimeMode?: string }).runtimeMode ?? '',
      turns: turns.reverse(),
    }
  }

  /** LoopForge's diagnostics of one generation of this conversation, with the Host's own requests. */
  async turn(dshSessionId: string, generationId: string, signal?: AbortSignal) {
    const { turns, sessionId } = await this.turns(dshSessionId, signal)
    if (!turns.some(turn => turn.generationId === generationId)) {
      throw new PluginError('plugin.not_in_conversation', msg('error.turnNotHere', { id: generationId }))
    }
    const diagnostics = await this.clientOf().get<Record<string, unknown>>(`${sessionPath(sessionId)}/generations/${encodeURIComponent(generationId)}/diagnostics`, undefined, signal)
    return { generationId, diagnostics, traces: this.traces.ofGeneration(generationId) }
  }
}
