import { APPROVAL_MODES, type ApprovalMode, type Settings } from '../config.js'
import type { LoopForgeClient } from '../loopforge/client.js'
import type { ExecutionTarget, KnowledgeRef, Project, Session } from '../loopforge/types.js'
import { REFERENCE_TYPES } from '../references.js'
import { assistantSessionId, sessionPath } from '../sessions.js'
import { lockedEngine, type CatalogService } from './catalog.js'
import { targetOf, type MachineService } from './machines.js'
import { Swr } from './swr.js'
import { msg } from '../i18n.js'

const PROJECTS_TTL_MS = 60_000
// A transcript only changes when a turn runs or the person re-places the
// conversation; both forget it, so the TTL is a safety net.
const TRANSCRIPT_TTL_MS = 30_000
// LoopForge pages the personal-scope picker 30 at a time.
const CATALOG_PAGES = 20

const referencesOf = (rows: Record<string, string>[]) => rows
  .filter(item => (REFERENCE_TYPES as readonly string[]).includes(item.type) && item.id)
  .map(({ type, id, name, projectId, projectName }) => ({ type, id, name: name || id, ...(projectId ? { projectId } : {}), ...(projectName ? { projectName } : {}) }))

export interface Place {
  started: boolean
  projectId: string
  projectEditable: boolean
  knowledgeRefs: KnowledgeRef[]
  execution: ExecutionTarget
  executionSource: 'settings' | 'conversation'
}

interface Draft { projectId?: string; knowledgeRefs?: KnowledgeRef[] }

/**
 * Where a conversation lives in LoopForge. Before its first turn the person
 * picks freely; afterwards LoopForge's rules apply: a personal conversation
 * that has not started work may still be bound to a project, and a project
 * conversation stays in its project. The execution machine comes from the
 * configuration page until LoopForge fixes it at the first message.
 */
export function placeOf(transcript: Session | undefined, draft: Draft | undefined, defaults: { projectId: string; runnerId: string }): Place {
  if (!transcript) {
    return {
      started: false,
      projectId: draft?.projectId ?? defaults.projectId,
      projectEditable: true,
      knowledgeRefs: draft?.knowledgeRefs ?? [],
      execution: targetOf(defaults.runnerId),
      executionSource: 'settings',
    }
  }
  const projectId = transcript.projectId ?? ''
  const bindable = !projectId && !transcript.shared && !transcript.runId && !transcript.workspaceRunId && !transcript.ownWorkspaceRunIds?.length
  return {
    started: true,
    projectId,
    projectEditable: bindable,
    knowledgeRefs: Array.isArray(transcript.knowledgeRefs) ? transcript.knowledgeRefs : [],
    execution: transcript.executionTarget ?? { pool: 'cloud' },
    executionSource: 'conversation',
  }
}

export class ComposerService {
  private readonly approvals = new Map<string, ApprovalMode>()
  private lastApproval: ApprovalMode | undefined
  private readonly drafts = new Map<string, Draft>()
  private lastProject: string | undefined
  private readonly changes = new Map<string, Promise<unknown>>()
  private projectsCache: { at: number; value: Promise<Project[]> } | undefined
  private readonly transcripts = new Map<string, { at: number; value: Promise<Session | undefined>; pending: boolean }>()
  readonly states: Swr<unknown>

  constructor(
    private readonly clientOf: () => LoopForgeClient,
    private readonly settings: () => Settings,
    private readonly catalog: CatalogService,
    private readonly machines: MachineService,
  ) {
    this.states = new Swr(dshSessionId => this.build(dshSessionId), { freshMs: 5_000, staleMs: 60_000 })
  }

  /** The session's pick, else the latest pick, the configured default, the person's LoopForge default, then LoopForge's. */
  async approvalMode(dshSessionId: string): Promise<ApprovalMode> {
    const chosen = this.approvals.get(dshSessionId) ?? this.lastApproval
    if (chosen) return chosen
    if (this.settings().approvalMode) return this.settings().approvalMode as ApprovalMode
    const preferred = (await this.catalog.get().catch(() => undefined))?.preferredApproval
    return (APPROVAL_MODES as readonly string[]).includes(preferred ?? '') ? (preferred as ApprovalMode) : 'confirm'
  }

  setApprovalMode(dshSessionId: string, mode: string): ApprovalMode {
    if (!(APPROVAL_MODES as readonly string[]).includes(mode)) throw new RangeError(msg('error.approvalMode', { modes: APPROVAL_MODES.join(' / ') }))
    this.approvals.set(dshSessionId, mode as ApprovalMode)
    this.lastApproval = mode as ApprovalMode
    this.states.clear()
    return mode as ApprovalMode
  }

  private defaults() {
    const settings = this.settings()
    return { projectId: this.lastProject ?? settings.projectId ?? '', runnerId: settings.runnerId }
  }

  /** Project and knowledge bases for a conversation LoopForge has not stored yet. */
  draftPlace(dshSessionId: string): Place {
    return placeOf(undefined, this.drafts.get(dshSessionId), this.defaults())
  }

  async place(dshSessionId: string): Promise<Place> {
    return placeOf(await this.transcript(dshSessionId), this.drafts.get(dshSessionId), this.defaults())
  }

  projects(signal?: AbortSignal): Promise<Project[]> {
    if (this.projectsCache && Date.now() - this.projectsCache.at < PROJECTS_TTL_MS) return this.projectsCache.value
    const value = this.clientOf().get<Project[] | { projects?: Project[] }>('/api/projects', undefined, signal)
      .then(reply => (Array.isArray(reply) ? reply : reply?.projects ?? []).map(({ id, name }) => ({ id, name: name || id })))
    const entry = { at: Date.now(), value }
    this.projectsCache = entry
    value.catch(() => { if (this.projectsCache === entry) this.projectsCache = undefined })
    return value
  }

  /**
   * Resolves once the conversation's project and knowledge changes have
   * landed. The picker shows a pick immediately while the change still needs a
   * LoopForge round trip, so a message sent right after it waits here.
   */
  async settled(dshSessionId: string): Promise<void> {
    await this.changes.get(dshSessionId)?.catch(() => {})
  }

  /** Runs a conversation's changes one at a time, in the order they were made. */
  private change<T>(dshSessionId: string, work: () => Promise<T>): Promise<T> {
    const result = (this.changes.get(dshSessionId) ?? Promise.resolve()).catch(() => {}).then(work)
    this.changes.set(dshSessionId, result)
    const clear = () => { if (this.changes.get(dshSessionId) === result) this.changes.delete(dshSessionId) }
    result.then(clear, clear)
    return result
  }

  setProject(dshSessionId: string, projectId: string, signal?: AbortSignal): Promise<Place> {
    return this.change(dshSessionId, () => this.applyProject(dshSessionId, projectId, signal))
  }

  private async applyProject(dshSessionId: string, projectId: string, signal?: AbortSignal): Promise<Place> {
    this.states.forget(dshSessionId)
    const projects = await this.projects(signal)
    if (projectId && !projects.some(project => project.id === projectId)) throw new RangeError(msg('error.noProject'))
    const place = await this.place(dshSessionId)
    if (place.projectId === projectId) return place
    if (!place.started) {
      this.drafts.set(dshSessionId, { projectId, knowledgeRefs: [] })
      this.lastProject = projectId
      return this.draftPlace(dshSessionId)
    }
    if (!place.projectEditable || !projectId) throw new RangeError(msg('error.projectLocked'))
    const client = this.clientOf()
    const path = sessionPath(assistantSessionId(dshSessionId))
    const full = await client.get<Session>(path, undefined, signal)
    const { messages: _m, messagesPartial: _p, messagesOffset: _o, title: _t, titleEdited: _e, titleGenerated: _g, ...metadata } = full
    const saved = await client.put<Session>(path, { ...metadata, projectId }, signal)
    this.lastProject = projectId
    this.forget(dshSessionId)
    return placeOf(saved, undefined, this.defaults())
  }

  async references(dshSessionId: string, query: string, type: string, signal?: AbortSignal) {
    const place = await this.place(dshSessionId)
    const reply = await this.clientOf().get<unknown>('/api/assistant/references', {
      projectId: place.projectId,
      ...(place.projectId ? {} : { scope: 'all' }),
      type: (REFERENCE_TYPES as readonly string[]).includes(type) ? type : '',
      q: query,
    }, signal)
    return referencesOf((Array.isArray(reply) ? reply : (reply as { items?: unknown[] })?.items ?? []) as Record<string, string>[])
  }

  /**
   * Everything the `@` menu can offer in the conversation's scope, so the
   * browser filters locally while the person types. A project answers in one
   * reply; the personal scope pages, up to CATALOG_PAGES, and says whether it
   * got everything.
   */
  async referenceCatalog(dshSessionId: string, projectId?: string, signal?: AbortSignal) {
    const scope = projectId ?? (await this.place(dshSessionId)).projectId
    const client = this.clientOf()
    if (scope) {
      const reply = await client.get<Record<string, string>[]>('/api/assistant/references', { projectId: scope }, signal)
      return { projectId: scope, items: referencesOf(Array.isArray(reply) ? reply : []), complete: true }
    }
    const rows: Record<string, string>[] = []
    let offset: number | undefined = 0
    for (let page = 0; page < CATALOG_PAGES && offset !== undefined; page++) {
      const reply: { items?: Record<string, string>[]; nextOffset?: number } | undefined = await client.get('/api/assistant/references', { scope: 'all', offset }, signal)
      rows.push(...(reply?.items ?? []))
      offset = typeof reply?.nextOffset === 'number' && reply.nextOffset > offset ? reply.nextOffset : undefined
    }
    return { projectId: '', items: referencesOf(rows), complete: offset === undefined }
  }

  async knowledgeOptions(dshSessionId: string, projectId?: string, signal?: AbortSignal) {
    const scope = projectId ?? (await this.place(dshSessionId)).projectId
    if (!scope) return []
    const options = await this.clientOf().get<Record<string, string>[]>('/api/knowledge/reference-options', { projectId: scope }, signal)
    return (Array.isArray(options) ? options : []).map(({ id, name, typeName, type }) => ({ id, name: name || id, kind: typeName || type || '' }))
  }

  setKnowledge(dshSessionId: string, refs: unknown, signal?: AbortSignal): Promise<Place> {
    return this.change(dshSessionId, () => this.applyKnowledge(dshSessionId, refs, signal))
  }

  private async applyKnowledge(dshSessionId: string, refs: unknown, signal?: AbortSignal): Promise<Place> {
    if (!Array.isArray(refs) || refs.some(ref => typeof ref?.connectorId !== 'string' || !ref.connectorId)) throw new RangeError(msg('error.knowledgeRef'))
    const knowledgeRefs: KnowledgeRef[] = refs.map(ref => ({
      connectorId: ref.connectorId,
      mode: ref.mode === 'allowlist' ? 'allowlist' : 'all',
      ...(ref.mode === 'allowlist' && Array.isArray(ref.sources) ? { sources: ref.sources.map(String) } : {}),
    }))
    this.forget(dshSessionId)
    const transcript = await this.transcript(dshSessionId)
    if (!transcript) {
      const draft = this.draftPlace(dshSessionId)
      if (!draft.projectId) throw new RangeError(msg('error.knowledgeNeedsProject'))
      this.drafts.set(dshSessionId, { projectId: draft.projectId, knowledgeRefs })
      return this.draftPlace(dshSessionId)
    }
    const saved = await this.clientOf().put<Session>(`${sessionPath(assistantSessionId(dshSessionId))}/knowledge`, { knowledgeRefs }, signal)
    this.forget(dshSessionId)
    return placeOf(saved, undefined, this.defaults())
  }

  /** Shared by concurrent readers, so it is not tied to one request's signal. */
  transcript(dshSessionId: string): Promise<Session | undefined> {
    const hit = this.transcripts.get(dshSessionId)
    if (hit && (hit.pending || Date.now() - hit.at < TRANSCRIPT_TTL_MS)) return hit.value
    const value = this.clientOf().find<Session>(sessionPath(assistantSessionId(dshSessionId)), { view: 'transcript' })
    const entry = { at: Date.now(), value, pending: true }
    this.transcripts.set(dshSessionId, entry)
    value.then(
      () => { entry.pending = false; entry.at = Date.now() },
      () => { if (this.transcripts.get(dshSessionId) === entry) this.transcripts.delete(dshSessionId) },
    )
    return value
  }

  forget(dshSessionId: string) {
    this.transcripts.delete(dshSessionId)
    this.states.forget(dshSessionId)
  }

  reset() {
    this.projectsCache = undefined
    this.lastProject = undefined
    this.transcripts.clear()
    this.drafts.clear()
    this.states.clear()
  }

  prewarm() {
    return Promise.allSettled([this.catalog.get(), this.projects()])
  }

  private async build(dshSessionId: string) {
    const [catalog, transcript, projects, approvalMode] = await Promise.all([
      this.catalog.get(),
      this.transcript(dshSessionId),
      this.projects(),
      this.approvalMode(dshSessionId),
    ])
    const place = placeOf(transcript, this.drafts.get(dshSessionId), this.defaults())
    const knowledge = place.knowledgeRefs.length && place.projectId
      ? await this.clientOf().get<Record<string, string>[]>('/api/knowledge/reference-options', { projectId: place.projectId }).catch(() => [])
      : []
    const names = new Map((Array.isArray(knowledge) ? knowledge : []).map(option => [option.id, option.name || option.id]))
    const machine = place.execution.pool === 'runner'
      ? (await this.machines.mine().catch(() => undefined))?.machines.find(entry => entry.id === (place.execution as { runnerId: string }).runnerId)
      : undefined
    const models = catalog.models.filter(model => model.concrete)
    return {
      engines: catalog.engines,
      models: models.map(({ id, name, family, engine, efforts }) => ({ id, name: name || id, family, engine, efforts })),
      preferred: catalog.preferred,
      lockedEngine: lockedEngine(transcript, catalog),
      approvalMode,
      approvalModes: APPROVAL_MODES,
      projects,
      defaultProjectId: this.defaults().projectId,
      place: {
        ...place,
        machineName: machine?.name ?? '',
        knowledgeRefs: place.knowledgeRefs.map(ref => ({ ...ref, name: names.get(ref.connectorId) ?? ref.connectorId, missing: !names.has(ref.connectorId) })),
      },
    }
  }
}
