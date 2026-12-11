import { LfError, toLfError, type ErrorBody } from './errors'
import { currentLanguage, tr } from './locale'

const PREFIX = 'api/loopforge/v1'
const TIMEOUT_MS = 30_000

/** A plugin route under the page's mount, so DSH served behind a path prefix still reaches its Host. */
export function routeUrl(path: string, query: Record<string, string | number | undefined> = {}): URL {
  const url = new URL(`${PREFIX}${path}`, document.baseURI)
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== '') url.searchParams.set(key, String(value))
  }
  return url
}

/** One id per person-visible operation; the Host records every LoopForge call under it. */
export function newTraceId(): string {
  const random = Array.from(crypto.getRandomValues(new Uint8Array(3)), byte => byte.toString(16).padStart(2, '0')).join('')
  return `lf-${Date.now().toString(36)}-${random}`
}

export interface RequestOptions {
  method?: 'GET' | 'POST'
  query?: Record<string, string | number | undefined>
  body?: unknown
  signal?: AbortSignal
  traceId?: string
  /** Name of the operation, kept with any error for diagnostics. */
  op?: string
}

/** Calls the plugin's own Host routes (same origin, authenticated by DSH Web). */
export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const url = routeUrl(path, options.query)
  const traceId = options.traceId ?? newTraceId()
  const timeout = AbortSignal.timeout(TIMEOUT_MS)
  const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout
  let response: Response
  try {
    response = await fetch(url, {
      method: options.method ?? (options.body === undefined ? 'GET' : 'POST'),
      headers: { Accept: 'application/json', 'x-lf-trace': traceId, 'x-lf-language': currentLanguage(), ...(options.body !== undefined ? { 'Content-Type': 'application/json' } : {}) },
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      credentials: 'same-origin',
      signal,
    })
  } catch (error) {
    if (options.signal?.aborted) throw error
    throw toLfError(error, options.op)
  }
  const text = await response.text()
  let parsed: unknown
  try {
    parsed = text ? JSON.parse(text) : undefined
  } catch {
    parsed = text
  }
  if (!response.ok) {
    const body = (parsed as { error?: ErrorBody } | undefined)?.error
    if (body && typeof body === 'object' && body.code) throw new LfError({ ...body, traceId: body.traceId ?? traceId }, options.op)
    throw new LfError({ code: 'unknown', message: typeof parsed === 'string' && parsed ? parsed.slice(0, 300) : tr('error.http', { status: response.status }), retryable: true, actions: ['retry'], traceId }, options.op)
  }
  return parsed as T
}

export const logoUrl = (name: string) => routeUrl('/logo', { name }).href
export const attachmentUrl = (session: string, id: string) => routeUrl('/attachment', { session, id }).href
