import { readFileSync } from 'node:fs'
import { asPluginError, errorBody, PluginError } from '../errors.js'
import { newTraceId, validTraceId, type TraceStore } from '../trace.js'
import { followLanguage, msg } from '../i18n.js'

export const ROUTE_PREFIX = '/api/loopforge/v1'

export interface RouteContext {
  request: Request
  params: URLSearchParams
  signal: AbortSignal
  body: <T = Record<string, unknown>>() => Promise<T>
  /** The DSH session the call is scoped to (query `session` or body `session`). */
  session: () => Promise<string>
}

export interface Route {
  method: 'GET' | 'POST'
  path: string
  op: string
  handle: (context: RouteContext) => Promise<Response | unknown>
}

const NO_STORE = { 'cache-control': 'no-store' }

export function json(body: unknown, status = 200, traceId?: string): Response {
  return Response.json(body, { status, headers: { ...NO_STORE, ...(traceId ? { 'x-lf-trace': traceId } : {}) } })
}

export function required(params: URLSearchParams, name: string): string {
  const value = params.get(name)?.trim()
  if (!value) throw new PluginError('plugin.invalid_input', msg('error.missingParam', { name }))
  return value
}

export const textField = (value: unknown) => (typeof value === 'string' ? value.trim() : '')
export const indexField = (value: unknown) => (Number.isInteger(value) && (value as number) >= 0 ? (value as number) : -1)

/**
 * Turns plugin routes into DSH `connection.fetch` registrations. Every call
 * runs inside a trace (the browser's `x-lf-trace` id, or a new one); every
 * failure answers `{ error: ErrorBody }` with that trace id.
 */
export function registrations(routes: Route[], traces: TraceStore, ready: () => Promise<unknown>) {
  return routes.map(route => ({
    path: `${ROUTE_PREFIX}${route.path}`,
    methods: [route.method],
    requestBody: 'buffered' as const,
    fetch: async (request: Request) => {
      followLanguage(request.headers.get('x-lf-language'))
      const header = request.headers.get('x-lf-trace')
      const traceId = validTraceId(header) ? header : newTraceId()
      const params = new URL(request.url).searchParams
      let parsed: Promise<Record<string, unknown>> | undefined
      const body = <T,>() => {
        parsed ??= request.json().then(
          value => (value && typeof value === 'object' ? value : {}),
          () => { throw new PluginError('plugin.invalid_input', msg('error.invalidJson')) },
        )
        return parsed as Promise<T>
      }
      const session = async () => {
        const value = params.get('session')?.trim() || textField((await body().catch(() => ({})) as Record<string, unknown>).session)
        if (!value) throw new PluginError('plugin.invalid_input', msg('error.missingParam', { name: 'session' }))
        return value
      }
      try {
        return await traces.run(traceId, route.op, async () => {
          await ready()
          const result = await route.handle({ request, params, signal: request.signal, body, session })
          if (result instanceof Response) {
            result.headers.set('x-lf-trace', traceId)
            return result
          }
          return json(result, 200, traceId)
        })
      } catch (error) {
        const failure = asPluginError(error)
        traces.fail(traceId, failure.code, failure.message)
        return json({ error: errorBody(failure, traceId) }, failure.status, traceId)
      }
    },
  }))
}

const LOGO_NAMES = new Set(['openai', 'codex', 'bytedance', 'kimi', 'kimi-dark', 'claude', 'zhipu', 'xai', 'gemini', 'moonshot', 'qwen', 'doubao', 'opencode', 'minimax', 'cursor', 'codebuddy', 'hunyuan', 'deepseek'])
const logoCache = new Map<string, string>()

/** A CLI or model brand mark shipped with the plugin. */
export function logoResponse(name: string): Response {
  if (!LOGO_NAMES.has(name)) throw new PluginError('lf.not_found', msg('error.noLogo'))
  let svg = logoCache.get(name)
  if (!svg) {
    svg = readFileSync(new URL(`../assets/logos/${name}.svg`, import.meta.url), 'utf8')
    logoCache.set(name, svg)
  }
  return new Response(svg, { headers: { 'content-type': 'image/svg+xml', 'cache-control': 'public, max-age=86400' } })
}
