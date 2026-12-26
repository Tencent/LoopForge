// The browser side of the plugin's error vocabulary. Every failure shown to
// the person is an LfError: a stable code, a sentence to act on, the next
// steps the UI may offer, and the trace id that explains it.

import { tr } from './locale'

export type ErrorAction = 'open_settings' | 'retry' | 'refresh' | 'open_studio' | 'new_session'

export interface ErrorBody {
  code: string
  message: string
  detail?: string
  retryable?: boolean
  actions?: ErrorAction[]
  traceId?: string
}

export class LfError extends Error {
  readonly code: string
  readonly detail?: string
  readonly retryable: boolean
  readonly actions: ErrorAction[]
  readonly traceId?: string
  readonly op?: string

  constructor(body: ErrorBody, op?: string) {
    super(body.message)
    this.name = 'LfError'
    this.code = body.code
    this.detail = body.detail
    this.retryable = body.retryable ?? false
    this.actions = body.actions ?? []
    this.traceId = body.traceId
    this.op = op
  }
}

export function toLfError(error: unknown, op?: string): LfError {
  if (error instanceof LfError) return error
  if (error instanceof DOMException && error.name === 'TimeoutError') {
    return new LfError({ code: 'net.timeout', message: tr('error.timeout'), retryable: true, actions: ['retry'] }, op)
  }
  const message = error instanceof Error ? error.message : String(error)
  return new LfError({ code: 'unknown', message: message || tr('error.unexpected'), retryable: true, actions: ['retry'] }, op)
}

export const isConnectionError = (error: LfError | undefined) =>
  !!error && (error.code.startsWith('config.') || error.code === 'auth.rejected' || error.code === 'net.unreachable')
