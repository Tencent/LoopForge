// What the `@` menu offers, decided without the network: the conversation's
// whole reference catalog is loaded ahead of time and filtered locally the way
// LoopForge filters, so LoopForge rows are ready as soon as DSH's own rows.

import { en, fallbackT, zh, type T } from '../../core/locale'

export interface Reference { type: string; id: string; name: string; projectId?: string; projectName?: string }
export interface KnowledgeOption { id: string; name: string; kind: string }
export interface Catalog { projectId: string; items: Reference[]; complete: boolean }

/** The LoopForge chat's mention kinds, in its order (chatbot/src/mentions.js). */
export const REFERENCE_KINDS = ['agent', 'skill', 'issue', 'sop', 'run', 'repository'] as const
export const KNOWLEDGE = 'knowledge'
type Kind = (typeof REFERENCE_KINDS)[number] | typeof KNOWLEDGE
const isKind = (kind: string): kind is Kind => kind === KNOWLEDGE || (REFERENCE_KINDS as readonly string[]).includes(kind)
/** The words of the LoopForge chat; tests and plain callers read them in Chinese. */
const ZH = fallbackT('zh')
/** Rows per kind in the mixed view before a "show all" row. */
export const SECTION_LIMIT = 5
/** Rows in one kind's own view. */
export const KIND_LIMIT = 200

const ORDER: Kind[] = [...REFERENCE_KINDS, KNOWLEDGE]
// LoopForge lists every LOOP for these queries; keep in sync with workflowKindQuery.
const LOOP_WORDS = new Set(['sop', 'sops', 'loop', 'loops', '流程', '工作流程'])

export const labelOf = (kind: string, t: T = ZH) => (isKind(kind) ? t(`kind.${kind}`) : kind)
const hintOf = (kind: Kind, t: T) => t(`kind.${kind}.hint`)

/** `LOOP/平台` narrows to one kind, named in either language; anything else searches every kind. */
export function parseQuery(query: string): { kind: string; text: string } {
  const found = /^([^/\s]+)\/(.*)$/su.exec(query)
  if (found) {
    const label = found[1]!.toLowerCase()
    const kind = ORDER.find(key => [zh, en].some(words => words[`kind.${key}`].toLowerCase() === label))
    if (kind) return { kind, text: found[2]!.trim() }
  }
  return { kind: '', text: query.trim() }
}

/** The draft text that opens `kind`'s view (or the mixed view) keeping the typed words. */
export const viewText = (kind: string, text: string, t: T = ZH) => `@${kind ? `${labelOf(kind, t)}/` : ''}${text}`

/** LoopForge's own match: name, id and project name contain the query, case-insensitively. */
export function matches(item: Reference, text: string) {
  const q = text.trim().toLowerCase()
  if (!q) return true
  if (item.type === 'sop' && LOOP_WORDS.has(q)) return true
  return `${item.name} ${item.id} ${item.projectName ?? ''}`.toLowerCase().includes(q)
}

/** A row's second line, as the LoopForge chat writes it: project (or 共享) and id. */
export const referenceDetail = (item: Reference, t: T = ZH) =>
  item.type === 'run' ? item.projectName || t('mention.shared') : `${item.projectName || t('mention.shared')} · ${item.id}`

export type Row =
  | { type: 'category'; kind: string; label: string; hint: string }
  | { type: 'reference'; section: string; item: Reference }
  | { type: 'knowledge'; section: string; option: KnowledgeOption; linked: boolean }
  | { type: 'more'; section: string; kind: string; count: number; text: string }

/**
 * The menu rows for one query. A bare `@` lists the kinds, as the LoopForge
 * chat does; words search every kind, SECTION_LIMIT rows each with a row into
 * the rest; a kind's own view lists all of it.
 */
export function mentionRows(input: { query: string; items: Reference[]; knowledge: KnowledgeOption[]; linked: Set<string>; projectId: string }, t: T = ZH): Row[] {
  const { kind, text } = parseQuery(input.query)
  if (!kind && !text) {
    return ORDER.filter(key => key !== KNOWLEDGE || input.projectId).map(key => ({ type: 'category', kind: key, label: labelOf(key, t), hint: hintOf(key, t) }))
  }
  const q = text.toLowerCase()
  const groups = new Map<string, Row[]>()
  for (const item of input.items) {
    if ((kind && kind !== item.type) || !matches(item, text)) continue
    const rows = groups.get(item.type) ?? []
    rows.push({ type: 'reference', section: labelOf(item.type, t), item })
    groups.set(item.type, rows)
  }
  if (!kind || kind === KNOWLEDGE) {
    const books = input.knowledge
      .filter(option => !q || `${option.name} ${option.kind} ${zh['kind.knowledge']} ${en['kind.knowledge']}`.toLowerCase().includes(q))
      .map((option): Row => ({ type: 'knowledge', section: labelOf(KNOWLEDGE, t), option, linked: input.linked.has(option.id) }))
    if (books.length) groups.set(KNOWLEDGE, books)
  }
  const out: Row[] = []
  for (const key of ORDER) {
    const rows = groups.get(key)
    if (!rows) continue
    if (kind) {
      out.push(...rows.slice(0, KIND_LIMIT))
      continue
    }
    out.push(...rows.slice(0, SECTION_LIMIT))
    if (rows.length > SECTION_LIMIT) out.push({ type: 'more', section: labelOf(key, t), kind: key, count: rows.length, text })
  }
  return out
}

/** The header of a kind's view: back to everything, then the kind itself. */
export function viewCrumbs(query: string, scope: string, t: T = ZH) {
  const { kind, text } = parseQuery(query)
  if (!kind) return undefined
  return [
    { label: scope, value: JSON.stringify({ kind: 'view', view: '', text }) },
    { label: labelOf(kind, t), value: JSON.stringify({ kind: 'view', view: kind, text }), current: true },
  ]
}

/**
 * Catalogs per scope, served stale while a refresh runs: fresh for FRESH_MS,
 * then answered from memory and refreshed in the background until STALE_MS.
 */
export class CatalogCache<T> {
  private readonly entries = new Map<string, { at: number; value?: T; pending?: Promise<T> }>()

  constructor(private readonly ttl = { freshMs: 60_000, staleMs: 5 * 60_000 }, private readonly now = () => Date.now()) {}

  /** The cached value when one is usable without waiting. */
  peek(key: string): T | undefined {
    const entry = this.entries.get(key)
    return entry?.value !== undefined && this.now() - entry.at < this.ttl.staleMs ? entry.value : undefined
  }

  get(key: string, load: () => Promise<T>): Promise<T> {
    const entry = this.entries.get(key)
    const age = entry ? this.now() - entry.at : Infinity
    if (entry?.value !== undefined && age < this.ttl.freshMs) return Promise.resolve(entry.value)
    const pending = entry?.pending ?? this.load(key, load)
    if (entry?.value === undefined || age >= this.ttl.staleMs) return pending
    pending.catch(() => {})
    return Promise.resolve(entry.value)
  }

  private load(key: string, load: () => Promise<T>) {
    const current = this.entries.get(key)
    const pending = load().then(value => {
      this.entries.set(key, { at: this.now(), value })
      return value
    }, error => {
      const entry = this.entries.get(key)
      if (entry?.pending === pending) this.entries.set(key, { at: entry.at, ...(entry.value !== undefined ? { value: entry.value } : {}) })
      throw error
    })
    this.entries.set(key, { at: current?.at ?? 0, ...(current?.value !== undefined ? { value: current.value } : {}), pending })
    return pending
  }
}
