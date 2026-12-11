import { request } from '../../core/api'
import type { LfCore } from '../../core/core'
import { NS, type T } from '../../core/locale'
import { Check } from '../../ui/icons'
import { LfRoot } from '../../ui/root'
import { composerResource, type ComposerState } from '../session/hooks'
import { CatalogCache, KINDS, mentionRows, parseQuery, referenceDetail, viewCrumbs, viewText, type Catalog, type KnowledgeOption, type Reference } from './catalog'
import { KIND_ICONS } from './kindIcons'

/* eslint-disable @typescript-eslint/no-explicit-any */

const SOURCE = 'loopforge'

// The draft form of a LoopForge reference: readable, carrying what LoopForge needs.
const TOKEN = /@\[([^\]\n]*)\]\(loopforge:([a-z]+)\/([^/)\s]*)\/([^)\s]+)\)/gu
const tokenOf = (item: { type: string; id: string; name: string; projectId?: string }) =>
  `@[${item.name.replace(/[\]\n]/gu, ' ').trim() || item.id}](loopforge:${item.type}/${encodeURIComponent(item.projectId ?? '')}/${encodeURIComponent(item.id)})`

// The follow-up sent after a confirmed write, worded exactly as LoopForge prompts for it.
const CONTINUATION = /^已确认并执行 ([a-z_]+)。请核对这条草稿的保存回执，继续完成原始请求；不要重复刚才的写入，下一项需要确认时提交草稿，全部完成时总结实际结果。$/u
const VERBS: Record<string, string> = { save: '保存', approve: '批准', delete: '删除', dispatch: '派发', start: '启动', cancel: '取消', reject: '退回', run: '运行', restore: '恢复', pass: '通过', retry: '重试', pause: '暂停', resume: '继续', reopen: '重新打开', publish: '发布', clone: '复制' }
const RESOURCES: Record<string, string> = { issues: '需求', workflows: 'LOOP', agents: '角色', projects: '项目', rules: '规则', skills: '技能', runs: '运行', repositories: '仓库' }
const toolLabel = (tool: string) => {
  const at = tool.lastIndexOf('_')
  const verb = at > 0 ? VERBS[tool.slice(at + 1)] : undefined
  const resource = at > 0 ? RESOURCES[tool.slice(0, at)] : undefined
  return verb && resource ? `${verb}${resource}` : tool
}

const continuationRule = {
  id: 'loopforge-continuation',
  order: 5,
  match(text: string, from: number) {
    if (from !== 0) return undefined
    const found = CONTINUATION.exec(text.trim())
    if (!found) return undefined
    const start = text.indexOf(found[0])
    return { id: 'loopforge-continuation', start, end: start + found[0].length, data: { tool: found[1] } }
  },
}

const referenceRule = {
  id: 'loopforge-reference',
  order: 10,
  match(text: string, from: number) {
    TOKEN.lastIndex = from
    const found = TOKEN.exec(text)
    if (!found) return undefined
    return { id: 'loopforge-reference', start: found.index, end: found.index + found[0].length, data: { label: found[1] || decodeURIComponent(found[4]), type: found[2] } }
  },
}

/** Menu candidates for one query over the scope's objects and knowledge bases. */
function candidatesFor(query: string, projectId: string, place: ComposerState['place'] | undefined, items: Reference[], knowledge: KnowledgeOption[]) {
  const linked = new Set((place?.knowledgeRefs ?? []).map(ref => ref.connectorId))
  const rows = mentionRows({ query, items, knowledge, linked, projectId })
  // Always a visible row of our own: DSH's (hidden) rows must never be the only ones the highlight can land on.
  if (!rows.length) {
    return [{ name: '没有匹配的 LoopForge 对象', description: '换个关键词，或按类查找：@需求/、@LOOP/…', icon: KIND_ICONS.more, section: 'LoopForge', value: JSON.stringify({ kind: 'none' }) }]
  }
  // A kind's own view is one kind, already named by the breadcrumb above it.
  const inView = Boolean(parseQuery(query).kind)
  return rows.map(row => {
    if (row.type === 'category') {
      return { name: row.label, description: row.hint, icon: KIND_ICONS[row.kind], section: 'LoopForge', drill: true, value: JSON.stringify({ kind: 'view', view: row.kind, text: '' }) }
    }
    if (row.type === 'more') {
      return { name: `查看全部 ${row.count} 个${row.section}`, icon: KIND_ICONS.more, section: row.section, drill: true, value: JSON.stringify({ kind: 'view', view: row.kind, text: row.text }) }
    }
    if (row.type === 'knowledge') {
      return {
        name: row.option.name,
        icon: KIND_ICONS.knowledge,
        description: row.linked ? '已关联 · 再选取消' : row.option.kind || '只读检索',
        section: inView ? undefined : row.section,
        value: JSON.stringify({ kind: 'knowledge', id: row.option.id }),
      }
    }
    return {
      name: row.item.name,
      icon: KIND_ICONS[row.item.type],
      description: referenceDetail(row.item),
      section: inView ? undefined : row.section,
      value: JSON.stringify({ kind: 'reference', ...row.item }),
    }
  })
}

/**
 * LoopForge objects in the `@` menu, plus knowledge bases a project
 * conversation can attach. The scope's catalog is loaded when the session
 * opens and filtered locally, so these rows settle together with DSH's own
 * and keyboard selection does not land on a row that later moves.
 */
function referenceSource(core: LfCore) {
  const catalogs = new CatalogCache<Catalog>()
  const books = new CatalogCache<KnowledgeOption[]>()

  async function placeOf(sessionId: string) {
    const composer = composerResource(core, sessionId)
    if (!composer.get().data) await composer.refresh()
    return (composer.get().data as ComposerState | undefined)?.place
  }
  const scopeQuery = (session: string, projectId: string) => ({ session, ...(projectId ? { project: projectId } : { scope: 'personal' }) })
  const catalogOf = (sessionId: string, projectId: string) => catalogs.get(projectId, () =>
    request<Catalog>('/references/catalog', { query: scopeQuery(sessionId, projectId), op: 'composer.referenceCatalog' }))
  const knowledgeOf = (sessionId: string, projectId: string) => (projectId
    ? books.get(projectId, () => request<{ options: KnowledgeOption[] }>('/composer/knowledge-options', { query: scopeQuery(sessionId, projectId), op: 'composer.knowledgeOptions' }).then(reply => reply.options ?? []))
    : Promise.resolve([]))
  /** The conversation's scope first, then every scope it can switch to, so a switch finds its catalog warm. */
  async function prewarm(sessionId: string) {
    const place = await placeOf(sessionId)
    const current = place?.projectId ?? ''
    await Promise.all([catalogOf(sessionId, current), knowledgeOf(sessionId, current)])
    const projects = (composerResource(core, sessionId).get().data as ComposerState | undefined)?.projects ?? []
    for (const scope of ['', ...projects.map(project => project.id)].filter(scope => scope !== current)) {
      await Promise.all([catalogOf(sessionId, scope), knowledgeOf(sessionId, scope)]).catch(() => {})
    }
  }

  /** Personal scopes beyond the catalog's pages are searched on LoopForge as before. */
  async function searched(sessionId: string, catalog: Catalog, text: string, signal?: AbortSignal) {
    if (catalog.complete || !text) return catalog.items
    const reply = await request<{ items: Reference[] }>('/references', { query: { session: sessionId, q: text }, signal, op: 'composer.references' }).catch(() => ({ items: [] as Reference[] }))
    const seen = new Set(catalog.items.map(item => `${item.type}:${item.id}`))
    return [...catalog.items, ...(reply.items ?? []).filter(item => !seen.has(`${item.type}:${item.id}`))]
  }

  return {
    trigger: '@',
    name: SOURCE,
    order: -100,
    showGroupTitle: false,
    warm(session: { sessionId: string }) {
      if (core.isLoopForge(session.sessionId)) void prewarm(session.sessionId).catch(() => {})
    },
    header(session: { sessionId: string }, { query }: { query: string }) {
      return core.isLoopForge(session.sessionId) ? viewCrumbs(query, 'LoopForge') : undefined
    },
    candidates(session: { sessionId: string }, { query, signal }: { query: string; signal?: AbortSignal }) {
      const sessionId = session.sessionId
      if (!core.isLoopForge(sessionId)) return Promise.resolve([])
      // The menu highlights the first group to settle, so a warm answer must
      // already be settled when it is handed over, not a few awaits later.
      const place = (composerResource(core, sessionId).get().data as ComposerState | undefined)?.place
      const projectId = place?.projectId ?? ''
      if (!query.trim()) return Promise.resolve(candidatesFor(query, projectId, place, [], []))
      const catalog = place && catalogs.peek(projectId)
      const knowledge = projectId ? books.peek(projectId) : []
      if (place && catalog && knowledge && (catalog.complete || !parseQuery(query).text)) {
        void catalogOf(sessionId, projectId).catch(() => {})
        if (projectId) void knowledgeOf(sessionId, projectId).catch(() => {})
        return Promise.resolve(candidatesFor(query, projectId, place, catalog.items, knowledge))
      }
      return (async () => {
        const place = await placeOf(sessionId)
        const projectId = place?.projectId ?? ''
        const [catalog, knowledge] = await Promise.all([
          catalogOf(sessionId, projectId).catch(() => ({ projectId, items: [], complete: false })),
          knowledgeOf(sessionId, projectId).catch(() => []),
        ])
        return candidatesFor(query, projectId, place, await searched(sessionId, catalog, parseQuery(query).text, signal), knowledge)
      })()
    },
    onPick({ candidate, session }: { candidate: { value: string }; session: { sessionId: string } }) {
      const value = JSON.parse(candidate.value)
      if (value.kind === 'none') return 'handled'
      if (value.kind === 'view') return { text: viewText(value.view, value.text), continue: true }
      if (value.kind === 'knowledge') {
        const composer = composerResource(core, session.sessionId)
        const refs = (composer.get().data as ComposerState | undefined)?.place?.knowledgeRefs ?? []
        const next = refs.some(ref => ref.connectorId === value.id) ? refs.filter(ref => ref.connectorId !== value.id) : [...refs, { connectorId: value.id, mode: 'all' }]
        void request('/composer/knowledge', { body: { session: session.sessionId, knowledgeRefs: next }, op: 'composer.knowledge' }).then(() => composer.refresh(), () => composer.refresh())
        return 'handled'
      }
      const token = tokenOf(value)
      return { insert: { source: SOURCE, ref: token, label: value.name, clipboardText: `@${value.name}` } }
    },
    codec: { clipboardText: (ref: string) => ref, serialize: (ref: string) => Promise.resolve(ref) },
  }
}

// The `/` commands a LoopForge conversation keeps (see compat UNUSED_COMMANDS), by name and label.
const KEPT_COMMANDS = ['file', '文件', 'export', '下载日志']
const subsequence = (needle: string, text: string) => {
  let at = 0
  for (const char of text) if (char === needle[at]) at += 1
  return at === needle.length
}

/**
 * In a LoopForge conversation, answers a `/` query that only hidden DSH
 * commands match with one row of its own, so the menu is not an empty box and
 * Enter cannot pick a command the person does not see.
 */
function commandNotice(core: LfCore) {
  return {
    trigger: '/',
    name: 'loopforge-commands',
    order: 100,
    showGroupTitle: false,
    candidates(session: { sessionId: string }, { query }: { query: string }) {
      const q = query.trim().toLowerCase()
      if (!core.isLoopForge(session.sessionId) || !q || KEPT_COMMANDS.some(name => subsequence(q, name))) return Promise.resolve([])
      return Promise.resolve([{ name: 'LoopForge 会话里没有这个指令', description: '可用：文件（添加附件）、下载日志', icon: KIND_ICONS.more, value: 'none' }])
    },
    onPick: () => 'handled' as const,
  }
}

/** `@` references and the confirmed-write follow-up, shown as chips in the transcript. */
export function chatFeature(core: LfCore) {
  core.extraStyles.push({ id: 'chat', css: CHAT_CSS })
  function ContinuationChip({ node, raw, t }: { node: { data: { tool: string } }; raw: string; t?: T }) {
    return <LfRoot core={core} t={t} area="chip" as="span" className="lf-inline"><span className="lfm-done" title={raw}><Check size={12} />已确认并执行：{toolLabel(node.data.tool)}</span></LfRoot>
  }
  function ReferenceChip({ node, raw, t }: { node: { data: { label: string; type: string } }; raw: string; t?: T }) {
    return <LfRoot core={core} t={t} area="chip" as="span" className="lf-inline"><span className="lfm-ref" title={`${KINDS[node.data.type] ?? node.data.type} · ${node.data.label}`} data-raw={raw}>@{node.data.label}</span></LfRoot>
  }
  return {
    id: 'chat',
    inject: ['slots', 'uiConversation', 'inputTriggers'],
    apply(ctx: any) {
      ctx.effect(() => ctx.inputTriggers.registerSource(referenceSource(core)), 'loopforge-dsh.mentions')
      ctx.effect(() => ctx.inputTriggers.registerSource(commandNotice(core)), 'loopforge-dsh.command-notice')
      ctx.effect(() => ctx.uiConversation.userText.register(continuationRule), 'loopforge-dsh.continuation-text')
      ctx.effect(() => ctx.uiConversation.userText.register(referenceRule), 'loopforge-dsh.reference-text')
      ctx.effect(() => ctx.slots.inject('conversation.user.text.node', () => ctx.slots.register({ name: 'conversation.user.text.node', key: continuationRule.id, priority: 200, locale: NS }, ContinuationChip)), 'loopforge-dsh.continuation-chip')
      ctx.effect(() => ctx.slots.inject('conversation.user.text.node', () => ctx.slots.register({ name: 'conversation.user.text.node', key: referenceRule.id, priority: 200, locale: NS }, ReferenceChip)), 'loopforge-dsh.reference-chip')
    },
  }
}

const CHAT_CSS = String.raw`
.lfm-done { display: inline-flex; align-items: center; gap: 5px; height: 24px; padding: 0 10px 0 8px; border-radius: 12px; corner-shape: round; background: var(--lf-ok-soft); color: var(--lf-ok); font-weight: 500; animation: lf-rise var(--lf-base) var(--lf-ease-out); }
.lfm-ref { display: inline-flex; align-items: center; height: 20px; padding: 0 6px; margin: 0 1px; border-radius: 6px; background: var(--lf-accent-soft); color: var(--lf-accent); font-weight: 500; vertical-align: baseline; }
`
