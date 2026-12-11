import { request } from './api'
import { Resource } from './resource'
import { createStore, type Store } from './store'

declare const __PACKAGE_NAME__: string

export interface Registry<T extends { id: string; order: number }> {
  register(item: T): () => void
  list(): T[]
  store: Store<T[]>
}

function createRegistry<T extends { id: string; order: number }>(): Registry<T> {
  const store = createStore<T[]>([])
  return {
    store,
    register(item) {
      store.set(items => [...items.filter(entry => entry.id !== item.id), item].sort((a, b) => a.order - b.order))
      return () => store.set(items => items.filter(entry => entry !== item))
    },
    list: () => store.get(),
  }
}

export interface Status {
  version: string
  dsh: string
  baseUrl: string
  studioUrl: string
  tokenRef: string
  hasToken: boolean
  configured: boolean
  ok: boolean
  projects?: number
  workspace: { id?: string; path: string }
  capabilities: { executeDraft: boolean; sessionVersioning: boolean }
  error?: { code: string; message: string; traceId?: string }
}

interface WorkspaceItem { workspaceId: string; path?: string; sessionIds?: readonly string[] }

/* eslint-disable @typescript-eslint/no-explicit-any */
type Ctx = any

/**
 * Shared by every feature: connection status, per-session remote state, the
 * extension registries, and which sessions live in the LoopForge folder.
 */
export class LfCore {
  readonly packageName = __PACKAGE_NAME__
  readonly status = new Resource<Status>({ load: signal => request<Status>('/status', { signal, op: 'settings.status' }), interval: 60_000, persistKey: 'loopforge.v2.status' })
  readonly panelTabs = createRegistry<{ id: string; order: number; [key: string]: unknown }>()
  readonly pendingKinds = createRegistry<{ id: string; order: number; [key: string]: unknown }>()
  readonly settingsSections = createRegistry<{ id: string; order: number; [key: string]: unknown }>()
  /** Which DSH sessions are LoopForge conversations, derived from the LoopForge workspace. */
  readonly membership = createStore<{ workspaceId?: string; index: number; sessions: ReadonlySet<string> }>({ index: -1, sessions: new Set() })
  readonly extraStyles: { id: string; css: string }[] = []
  /** Shows the LoopForge call-log view while the returned release has not run (set by the calls feature). */
  showCallLog: () => () => void = () => () => {}
  private readonly resources = new Map<string, Resource<unknown>>()

  constructor(readonly ctx: Ctx) {}

  openSettings = () => {
    try {
      this.ctx.get('pluginNavigation')?.openBundle(this.packageName)
    } catch { /* navigation unavailable in this composition */ }
  }

  openStudio = () => {
    const url = this.status.get().data?.studioUrl
    if (url) window.open(url, '_blank', 'noopener')
  }

  /** One shared resource per key (e.g. `composer:<session>`). */
  resource<T>(key: string, create: () => Resource<T>): Resource<T> {
    let resource = this.resources.get(key) as Resource<T> | undefined
    if (!resource) {
      resource = create()
      this.resources.set(key, resource as Resource<unknown>)
    }
    return resource
  }

  /** Refreshes everything read from LoopForge, e.g. after the connection changed. */
  refreshAll() {
    void this.status.refresh()
    for (const resource of this.resources.values()) if (resource.watched) void resource.refresh()
  }

  isLoopForge(sessionId: string | undefined): boolean {
    return !!sessionId && this.membership.get().sessions.has(sessionId)
  }

  /** Follows DSH's workspace list; returns its disposer. */
  followWorkspaces(workspaces: any): () => void {
    const list = workspaces?.list
    if (!list?.getSnapshot) return () => {}
    const update = () => {
      const workspaceId = this.status.get().data?.workspace?.id
      const path = this.status.get().data?.workspace?.path
      const items: WorkspaceItem[] = list.getSnapshot()?.items ?? []
      const index = items.findIndex(item => item.workspaceId === workspaceId || (!!path && item.path === path))
      const workspace = index >= 0 ? items[index] : undefined
      const sessions = new Set(workspace?.sessionIds ?? [])
      const current = this.membership.get()
      const same = current.workspaceId === workspace?.workspaceId && current.index === index && current.sessions.size === sessions.size && [...sessions].every(id => current.sessions.has(id))
      if (!same) this.membership.set({ workspaceId: workspace?.workspaceId, index, sessions })
    }
    update()
    const offList = list.subscribe?.(update) ?? (() => {})
    const offStatus = this.status.store.subscribe(update)
    return () => {
      offList()
      offStatus()
    }
  }
}
