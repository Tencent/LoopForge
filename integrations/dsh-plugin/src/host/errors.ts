// One error vocabulary for the whole plugin. Every failure that reaches the
// browser carries a stable code, a sentence the person can act on, the next
// steps the UI may offer, and the trace that explains it.

import { msg } from './i18n.js'

export type ErrorAction = 'open_settings' | 'retry' | 'refresh' | 'open_studio' | 'new_session'

export type ErrorCode =
  | 'config.missing_url'
  | 'config.invalid_url'
  | 'config.missing_token'
  | 'auth.rejected'
  | 'auth.forbidden'
  | 'net.unreachable'
  | 'net.timeout'
  | 'lf.conflict.session_changed'
  | 'lf.conflict.generation_running'
  | 'lf.conflict.draft_changed'
  | 'lf.conflict.proposal_done'
  | 'lf.receipt_pending'
  | 'lf.not_found'
  | 'lf.bad_request'
  | 'lf.server'
  | 'runner.unavailable'
  | 'plugin.not_in_conversation'
  | 'plugin.invalid_input'
  | 'plugin.unsupported_reference'
  | 'unknown'

interface Kind { status: number; retryable: boolean; actions: ErrorAction[] }

const KINDS: Record<ErrorCode, Kind> = {
  'config.missing_url': { status: 400, retryable: false, actions: ['open_settings'] },
  'config.invalid_url': { status: 400, retryable: false, actions: ['open_settings'] },
  'config.missing_token': { status: 400, retryable: false, actions: ['open_settings'] },
  'auth.rejected': { status: 401, retryable: false, actions: ['open_settings', 'open_studio'] },
  'auth.forbidden': { status: 403, retryable: false, actions: [] },
  'net.unreachable': { status: 502, retryable: true, actions: ['retry', 'open_settings'] },
  'net.timeout': { status: 504, retryable: true, actions: ['retry'] },
  'lf.conflict.session_changed': { status: 409, retryable: true, actions: ['refresh'] },
  'lf.conflict.generation_running': { status: 409, retryable: true, actions: [] },
  'lf.conflict.draft_changed': { status: 409, retryable: false, actions: ['refresh'] },
  'lf.conflict.proposal_done': { status: 409, retryable: false, actions: ['refresh'] },
  'lf.receipt_pending': { status: 202, retryable: false, actions: [] },
  'lf.not_found': { status: 404, retryable: false, actions: ['refresh'] },
  'lf.bad_request': { status: 400, retryable: false, actions: [] },
  'lf.server': { status: 502, retryable: true, actions: ['retry'] },
  'runner.unavailable': { status: 409, retryable: false, actions: ['open_settings'] },
  'plugin.not_in_conversation': { status: 403, retryable: false, actions: [] },
  'plugin.invalid_input': { status: 400, retryable: false, actions: [] },
  'plugin.unsupported_reference': { status: 400, retryable: false, actions: [] },
  unknown: { status: 500, retryable: true, actions: ['retry'] },
}

export class PluginError extends Error {
  readonly code: ErrorCode
  readonly detail?: string
  /** HTTP status LoopForge answered with, when it did. */
  readonly upstream?: number
  constructor(code: ErrorCode, message: string, options: { detail?: string; upstream?: number; cause?: unknown } = {}) {
    super(message, { cause: options.cause })
    this.name = 'PluginError'
    this.code = code
    this.detail = options.detail
    this.upstream = options.upstream
  }
  get status() { return KINDS[this.code].status }
  get retryable() { return KINDS[this.code].retryable }
  get actions() { return KINDS[this.code].actions }
}

export interface ErrorBody {
  code: ErrorCode
  message: string
  detail?: string
  retryable: boolean
  actions: ErrorAction[]
  traceId: string
}

export function asPluginError(error: unknown): PluginError {
  if (error instanceof PluginError) return error
  if (error instanceof RangeError) return new PluginError('plugin.invalid_input', error.message)
  const message = error instanceof Error ? error.message : String(error)
  return new PluginError('unknown', message || msg('error.unexpected'), { cause: error })
}

export function errorBody(error: PluginError, traceId: string): ErrorBody {
  return {
    code: error.code,
    message: error.message,
    ...(error.detail ? { detail: error.detail } : {}),
    retryable: error.retryable,
    actions: error.actions,
    traceId,
  }
}

const CONFLICTS: [RegExp, ErrorCode][] = [
  [/生成期间|generation.*running|请等待回复结束/u, 'lf.conflict.generation_running'],
  [/会话已更新|session.*(changed|updated)/iu, 'lf.conflict.session_changed'],
  [/已经处理过|already/iu, 'lf.conflict.proposal_done'],
]

/** Maps one LoopForge HTTP failure onto the plugin's vocabulary. */
export function fromLoopForge(status: number, text: string, baseUrl: string): PluginError {
  if (status === 401) {
    return new PluginError('auth.rejected', msg('error.auth.rejected'), { upstream: status })
  }
  if (status === 403) return new PluginError('auth.forbidden', text || msg('error.auth.forbidden'), { upstream: status })
  if (status === 404) return new PluginError('lf.not_found', text || msg('error.notFound'), { upstream: status })
  if (status === 409) {
    const code = CONFLICTS.find(([pattern]) => pattern.test(text))?.[1] ?? 'lf.conflict.session_changed'
    return new PluginError(code, text || msg('error.conflict'), { upstream: status })
  }
  if (status >= 400 && status < 500) return new PluginError('lf.bad_request', text || msg('error.badRequest', { status }), { upstream: status })
  return new PluginError('lf.server', text || msg('error.server', { status }), { upstream: status, detail: baseUrl })
}
