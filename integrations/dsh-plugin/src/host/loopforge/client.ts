import { createHash, randomBytes } from 'node:crypto'
import type { Settings } from '../config.js'
import { fromLoopForge, PluginError } from '../errors.js'
import type { TraceStore } from '../trace.js'
import type { Attachment, Generation, McpResult } from './types.js'
import { msg } from '../i18n.js'

const ERROR_TEXT_LIMIT = 500

type Query = Record<string, string | number | boolean | undefined | null>

interface RequestOptions {
  query?: Query
  body?: unknown
  /** Multipart body; fetch sets its own content type. */
  form?: FormData
  headers?: Record<string, string>
  signal?: AbortSignal
  timeoutMs?: number
}

/**
 * The Host's only door to LoopForge. Every call carries the personal token,
 * a timeout, and the current trace id; every failure becomes a PluginError;
 * every call is recorded as a span of the current trace.
 */
export class LoopForgeClient {
  constructor(
    readonly settings: Settings,
    private readonly traces: TraceStore,
    private readonly fetchImpl: typeof fetch = globalThis.fetch,
  ) {}

  assertConfigured() {
    const { baseUrl, token, tokenRef } = this.settings
    if (!baseUrl) throw new PluginError('config.missing_url', msg('error.missingUrl'))
    if (!/^https?:\/\//u.test(baseUrl)) throw new PluginError('config.invalid_url', msg('error.invalidUrl', { url: baseUrl }))
    if (!token) throw new PluginError('config.missing_token', msg('error.missingToken', { ref: tokenRef }))
  }

  url(path: string, query?: Query): URL {
    const url = new URL(path.replace(/^\/+/u, ''), `${this.settings.baseUrl}/`)
    for (const [key, value] of Object.entries(query ?? {})) {
      if (value !== undefined && value !== null && value !== '') url.searchParams.set(key, String(value))
    }
    return url
  }

  /** Raw response; throws a PluginError for transport failures and non-2xx answers. */
  async send(method: string, path: string, options: RequestOptions = {}): Promise<Response> {
    this.assertConfigured()
    const url = this.url(path, options.query)
    const timeout = AbortSignal.timeout(options.timeoutMs ?? this.settings.timeoutMs)
    const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout
    const traceId = this.traces.current()?.traceId
    const headers: Record<string, string> = {
      Accept: 'application/json',
      Authorization: `Bearer ${this.settings.token}`,
      ...(traceId ? { 'x-request-id': traceId, traceparent: traceparent(traceId) } : {}),
      ...(options.body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      ...options.headers,
    }
    const started = Date.now()
    const spanPath = `${url.pathname}${url.search}`
    const origin = url.origin
    let response: Response
    try {
      response = await this.fetchImpl(url, {
        method,
        headers,
        body: options.form ?? (options.body === undefined ? undefined : JSON.stringify(options.body)),
        signal,
      })
    } catch (error) {
      if (options.signal?.aborted) throw error
      const timedOut = timeout.aborted
      this.traces.span({ method, origin, path: spanPath, status: 0, ms: Date.now() - started, note: timedOut ? 'timeout' : causeOf(error) })
      if (timedOut) throw new PluginError('net.timeout', msg('error.timeout', { method, path: url.pathname }))
      throw new PluginError('net.unreachable', msg('error.unreachable', { url: this.settings.baseUrl, cause: causeOf(error) }), { cause: error })
    }
    if (!response.ok) {
      const text = await errorText(response)
      this.traces.span({ method, origin, path: spanPath, status: response.status, ms: Date.now() - started, note: text })
      throw fromLoopForge(response.status, text, this.settings.baseUrl)
    }
    this.traces.span({ method, origin, path: spanPath, status: response.status, ms: Date.now() - started })
    return response
  }

  async request<T = unknown>(method: string, path: string, options: RequestOptions = {}): Promise<T> {
    const response = await this.send(method, path, options)
    const text = await response.text()
    if (!text) return undefined as T
    if (!(response.headers.get('content-type') ?? '').includes('json')) return text as T
    try {
      return JSON.parse(text) as T
    } catch {
      return text as T
    }
  }

  get<T = unknown>(path: string, query?: Query, signal?: AbortSignal) {
    return this.request<T>('GET', path, { query, signal })
  }

  post<T = unknown>(path: string, body: unknown = {}, signal?: AbortSignal, query?: Query) {
    return this.request<T>('POST', path, { body, signal, query })
  }

  put<T = unknown>(path: string, body: unknown, signal?: AbortSignal) {
    return this.request<T>('PUT', path, { body, signal })
  }

  /** Uploads one conversation attachment the way LoopForge's chat does; LoopForge checks the project. */
  upload(file: { name: string; mimeType: string; bytes: Uint8Array }, projectId: string, signal?: AbortSignal) {
    const form = new FormData()
    if (projectId) form.set('projectId', projectId)
    form.set('file', new Blob([new Uint8Array(file.bytes)], { type: file.mimeType }), file.name)
    return this.request<Attachment>('POST', '/api/assistant/attachments', { form, signal })
  }

  /** The resource, or undefined when LoopForge answers 404. */
  async find<T = unknown>(path: string, query?: Query, signal?: AbortSignal): Promise<T | undefined> {
    try {
      return await this.get<T>(path, query, signal)
    } catch (error) {
      if (error instanceof PluginError && error.code === 'lf.not_found') return undefined
      throw error
    }
  }

  /** One LoopForge platform tool, run in a conversation's context as LoopForge's own chat does. */
  async callTool(sessionId: string, name: string, args: Record<string, unknown>, signal?: AbortSignal): Promise<unknown> {
    const reply = await this.request<McpResult>('POST', '/mcp', {
      body: { jsonrpc: '2.0', id: Date.now(), method: 'tools/call', params: { name, arguments: args } },
      headers: { 'x-agentflow-chat-session': sessionId },
      signal,
    })
    if (reply?.error || reply?.result?.isError || !reply?.result) {
      const text = reply?.error?.message || reply?.result?.content?.[0]?.text || msg('error.notExecuted')
      throw new PluginError('lf.bad_request', text)
    }
    return reply.result.structuredContent?.data ?? null
  }

  /**
   * Follows a generation over SSE. LoopForge sends `event: generation`; the
   * first frame is a summary (`stream`, `events: null`), later frames carry
   * one increment each in `events`, and the last frames carry the final status.
   */
  async *followGeneration(sessionId: string, signal: AbortSignal): AsyncGenerator<Generation> {
    const response = await this.send('GET', `/api/assistant/sessions/${encodeURIComponent(sessionId)}/generation`, {
      query: { stream: 1 },
      headers: { Accept: 'text/event-stream' },
      signal,
      timeoutMs: this.settings.chatTimeoutMs,
    })
    if (!response.body) return
    for await (const data of readEvents(response.body)) {
      if (data && typeof data === 'object') yield data as Generation
    }
  }
}

/** Parses a server-sent event stream into the JSON payload of each event. */
export async function* readEvents(body: AsyncIterable<Uint8Array> | ReadableStream<Uint8Array>): AsyncGenerator<unknown> {
  const decoder = new TextDecoder()
  let buffer = ''
  for await (const chunk of body as AsyncIterable<Uint8Array>) {
    buffer += decoder.decode(chunk, { stream: true }).replace(/\r\n/gu, '\n')
    let boundary: number
    while ((boundary = buffer.indexOf('\n\n')) >= 0) {
      const raw = buffer.slice(0, boundary)
      buffer = buffer.slice(boundary + 2)
      const data = raw.split('\n').filter(line => line.startsWith('data:')).map(line => line.slice(5).trimStart())
      if (!data.length) continue
      const text = data.join('\n')
      try {
        yield JSON.parse(text)
      } catch {
        yield text
      }
    }
  }
}

/** W3C trace context: one trace id per plugin trace, one span id per request. */
export function traceparent(traceId: string): string {
  const trace = createHash('sha256').update(traceId).digest('hex').slice(0, 32)
  return `00-${trace}-${randomBytes(8).toString('hex')}-01`
}

function causeOf(error: unknown): string {
  const anyError = error as { cause?: { code?: string; message?: string; errors?: { code?: string }[] }; message?: string }
  return anyError?.cause?.code ?? anyError?.cause?.errors?.[0]?.code ?? anyError?.cause?.message ?? anyError?.message ?? String(error)
}

async function errorText(response: Response): Promise<string> {
  const text = (await response.text().catch(() => '')).trim()
  try {
    const parsed = JSON.parse(text)
    if (parsed && typeof parsed.error === 'string') return parsed.error.slice(0, ERROR_TEXT_LIMIT)
    if (parsed?.error?.message) return String(parsed.error.message).slice(0, ERROR_TEXT_LIMIT)
  } catch { /* plain text */ }
  return text.slice(0, ERROR_TEXT_LIMIT)
}
