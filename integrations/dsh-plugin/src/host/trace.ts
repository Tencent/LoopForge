import { randomBytes } from 'node:crypto'
import { AsyncLocalStorage } from 'node:async_hooks'

// A trace is one person-visible operation: a settings save, a confirmation, a
// conversation turn. Each LoopForge call made on its behalf is a span. Traces
// live only in memory, hold no secrets or conversation text, and are what the
// "copy diagnostics" button hands to the person.

export interface Span {
  method: string
  /** Scheme and host of the LoopForge the call went to. */
  origin?: string
  path: string
  status: number
  ms: number
  note?: string
}

export interface TraceRecord {
  traceId: string
  at: string
  op: string
  spans: Span[]
  error?: { code: string; message: string }
  ms?: number
  /** The LoopForge generation a conversation turn started. */
  generationId?: string
}

const TRACE_LIMIT = 200
const SPAN_LIMIT = 50
const TEXT_LIMIT = 500

export function newTraceId(): string {
  return `lf-${Date.now().toString(36)}-${randomBytes(3).toString('hex')}`
}

const TRACE_ID = /^lf-[0-9a-z]{6,12}-[0-9a-f]{6}$/u
export const validTraceId = (value: unknown): value is string => typeof value === 'string' && TRACE_ID.test(value)

/** Removes what must never leave the Host: tokens, cookies and bearer values. */
export function redact(text: string): string {
  return String(text)
    .replace(/afp_[A-Za-z0-9_-]+/gu, 'afp_…')
    .replace(/(authorization)\s*[:=]\s*(?:bearer\s+)?\S+/giu, '$1: …')
    .replace(/(set-cookie|cookie)\s*[:=]\s*[^\n]+/giu, '$1: …')
    .replace(/bearer\s+[A-Za-z0-9._~+/=-]+/giu, 'Bearer …')
    .slice(0, TEXT_LIMIT)
}

/** A request path with ids and query values replaced by placeholders. */
export function pathTemplate(path: string): string {
  const [pathname, query] = path.split('?', 2)
  const template = pathname
    .split('/')
    .map(segment => (/^(afdsh[0-9a-z]+|run-[\w-]+|artifact-[\w-]+|tok-[\w-]+|[0-9a-f]{8,}|\d{3,})$/u.test(segment) ? '{id}' : segment))
    .join('/')
  if (!query) return template
  const names = [...new URLSearchParams(query).keys()]
  return `${template}?${names.map(name => `${name}={…}`).join('&')}`
}

export class TraceStore {
  private readonly records = new Map<string, TraceRecord>()
  private readonly storage = new AsyncLocalStorage<TraceRecord>()

  /** Runs `work` inside the trace `traceId` (created when unknown). */
  run<T>(traceId: string, op: string, work: () => Promise<T>): Promise<T> {
    const record = this.open(traceId, op)
    const started = Date.now()
    return this.storage.run(record, async () => {
      try {
        return await work()
      } finally {
        record.ms = Date.now() - started
      }
    })
  }

  current(): TraceRecord | undefined {
    return this.storage.getStore()
  }

  open(traceId: string, op: string): TraceRecord {
    let record = this.records.get(traceId)
    if (!record) {
      record = { traceId, at: new Date().toISOString(), op, spans: [] }
      this.records.set(traceId, record)
      while (this.records.size > TRACE_LIMIT) this.records.delete(this.records.keys().next().value!)
    }
    return record
  }

  span(span: Span) {
    const record = this.current()
    if (!record || record.spans.length >= SPAN_LIMIT) return
    record.spans.push({ ...span, path: pathTemplate(span.path), ...(span.note ? { note: redact(span.note) } : {}) })
  }

  fail(traceId: string, code: string, message: string) {
    const record = this.records.get(traceId)
    if (record) record.error = { code, message: redact(message) }
  }

  /** Marks the trace with the LoopForge generation its turn started. */
  tag(traceId: string, generationId: string) {
    const record = this.records.get(traceId)
    if (record) record.generationId = generationId
  }

  /** The Host's own traces of one LoopForge generation (empty after a restart). */
  ofGeneration(generationId: string): TraceRecord[] {
    return [...this.records.values()].filter(record => record.generationId === generationId)
  }

  get(traceId: string): TraceRecord | undefined {
    return this.records.get(traceId)
  }

  recent(limit: number, errorsOnly: boolean): TraceRecord[] {
    const all = [...this.records.values()].reverse()
    return (errorsOnly ? all.filter(record => record.error) : all).slice(0, limit)
  }
}
