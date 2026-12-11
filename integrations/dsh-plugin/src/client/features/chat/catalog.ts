// What the `@` menu offers, decided without the network: the conversation's
// whole reference catalog is loaded ahead of time and filtered locally the way
// LoopForge filters, so LoopForge rows are ready as soon as DSH's own rows.

export interface Reference { type: string; id: string; name: string; projectId?: string; projectName?: string }
export interface KnowledgeOption { id: string; name: string; kind: string }
export interface Catalog { projectId: string; items: Reference[]; complete: boolean }

/** The LoopForge chat's mention kinds, in its order and words (chatbot/src/mentions.js). */
export const REFERENCE_KINDS = [
  { type: 'agent', label: '角色', hint: '派给角色去做' },
  { type: 'skill', label: '技能', hint: '用这个技能来做' },
  { type: 'issue', label: '需求', hint: '查找需求与验收条件' },
  { type: 'sop', label: 'LOOP', hint: '引用工作流程' },
  { type: 'run', label: '运行', hint: '查看任务执行情况' },
  { type: 'repository', label: '仓库', hint: '添加代码仓库上下文' },
] as const
export const KINDS: Record<string, string> = Object.fromEntries(REFERENCE_KINDS.map(kind => [kind.type, kind.label]))
export const KNOWLEDGE = 'knowledge'
export const KNOWLEDGE_LABEL = '知识库'
const KNOWLEDGE_HINT = '关联项目知识库，只读检索'
/** Rows per kind in the mixed view before a "show all" row. */
export const SECTION_LIMIT = 5
/** Rows in one kind's own view. */
export const KIND_LIMIT = 200

const ORDER = Object.keys(KINDS)
// LoopForge lists every LOOP for these queries; keep in sync with workflowKindQuery.
const LOOP_WORDS = new Set(['sop', 'sops', 'loop', 'loops', '流程', '工作流程'])

const labelOf = (kind: string) => (kind === KNOWLEDGE ? KNOWLEDGE_LABEL : KINDS[kind] ?? kind)

/** `LOOP/平台` narrows to one kind; anything else searches every kind. */
export function parseQuery(query: string): { kind: string; text: string } {
  const found = /^([^/\s]+)\/(.*)$/su.exec(query)
  if (found) {
    const label = found[1]!.toLowerCase()
    const kind = [...ORDER, KNOWLEDGE].find(key => labelOf(key).toLowerCase() === label)
    if (kind) return { kind, text: found[2]!.trim() }
  }
  return { kind: '', text: query.trim() }
}

/** The draft text that opens `kind`'s view (or the mixed view) keeping the typed words. */
export const viewText = (kind: string, text: string) => `@${kind ? `${labelOf(kind)}/` : ''}${text}`

/** LoopForge's own match: name, id and project name contain the query, case-insensitively. */
export function matches(item: Reference, text: string) {
  const q = text.trim().toLowerCase()
  if (!q) return true
  if (item.type === 'sop' && LOOP_WORDS.has(q)) return true
  return `${item.name} ${item.id} ${item.projectName ?? ''}`.toLowerCase().includes(q)
}

/** A row's second line, as the LoopForge chat writes it: project (or 共享) and id. */
export const referenceDetail = (item: Reference) =>
  item.type === 'run' ? item.projectName || '共享' : `${item.projectName || '共享'} · ${item.id}`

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
export function mentionRows(input: { query: string; items: Reference[]; knowledge: KnowledgeOption[]; linked: Set<string>; projectId: string }): Row[] {
  const { kind, text } = parseQuery(input.query)
  if (!kind && !text) {
    const kinds: Row[] = REFERENCE_KINDS.map(entry => ({ type: 'category', kind: entry.type, label: entry.label, hint: entry.hint }))
    return input.projectId ? [...kinds, { type: 'category', kind: KNOWLEDGE, label: KNOWLEDGE_LABEL, hint: KNOWLEDGE_HINT }] : kinds
  }
  const q = text.toLowerCase()
  const groups = new Map<string, Row[]>()
  for (const item of input.items) {
    if ((kind && kind !== item.type) || !matches(item, text)) continue
    const rows = groups.get(item.type) ?? []
    rows.push({ type: 'reference', section: labelOf(item.type), item })
    groups.set(item.type, rows)
  }
  if (!kind || kind === KNOWLEDGE) {
    const books = input.knowledge
      .filter(option => !q || `${option.name} ${option.kind} ${KNOWLEDGE_LABEL}`.toLowerCase().includes(q))
      .map((option): Row => ({ type: 'knowledge', section: KNOWLEDGE_LABEL, option, linked: input.linked.has(option.id) }))
    if (books.length) groups.set(KNOWLEDGE, books)
  }
  const out: Row[] = []
  for (const key of [...ORDER, KNOWLEDGE]) {
    const rows = groups.get(key)
    if (!rows) continue
    if (kind) {
      out.push(...rows.slice(0, KIND_LIMIT))
      continue
    }
    out.push(...rows.slice(0, SECTION_LIMIT))
    if (rows.length > SECTION_LIMIT) out.push({ type: 'more', section: labelOf(key), kind: key, count: rows.length, text })
  }
  return out
}

/** The header of a kind's view: back to everything, then the kind itself. */
export function viewCrumbs(query: string, scope: string) {
  const { kind, text } = parseQuery(query)
  if (!kind) return undefined
  return [
    { label: scope, value: JSON.stringify({ kind: 'view', view: '', text }) },
    { label: labelOf(kind), value: JSON.stringify({ kind: 'view', view: kind, text }), current: true },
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
