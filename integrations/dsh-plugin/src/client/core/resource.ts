import { useEffect } from 'react'
import { toLfError, type LfError } from './errors'
import { createStore, useStore, type Store } from './store'

export interface ResourceState<T> {
  data?: T
  error?: LfError
  loading: boolean
  /** When the current data arrived. */
  at: number
}

interface Options<T> {
  load: (signal: AbortSignal) => Promise<T>
  /** Poll interval while mounted and the page is visible; a function adapts to the latest data. */
  interval?: number | ((data: T | undefined) => number)
  /** Persist the last value so a reload paints at once. */
  persistKey?: string
  /** True when the Host answered with a cached value and is refreshing behind it. */
  isStale?: (data: T) => boolean
  /** Also kept under this key; a resource with nothing of its own paints that copy first. */
  sharedKey?: string
}

const STALE_RETRIES = [700, 1400, 2100, 2800]
const PERSIST_LIMIT = 30

function readPersisted<T>(key: string | undefined): T | undefined {
  if (!key) return undefined
  try {
    const raw = localStorage.getItem(key)
    return raw ? (JSON.parse(raw) as T) : undefined
  } catch {
    return undefined
  }
}

function writePersisted(key: string | undefined, value: unknown) {
  if (!key) return
  try {
    localStorage.setItem(key, JSON.stringify(value))
    const index = JSON.parse(localStorage.getItem('loopforge.v2.index') ?? '[]') as string[]
    const next = [key, ...index.filter(entry => entry !== key)]
    for (const old of next.slice(PERSIST_LIMIT)) localStorage.removeItem(old)
    localStorage.setItem('loopforge.v2.index', JSON.stringify(next.slice(0, PERSIST_LIMIT)))
  } catch { /* storage full or disabled */ }
}

/**
 * One remote value shared by every component that shows it: loaded once,
 * refreshed while someone watches and the page is visible, served from the
 * last known value while refreshing, and refetched shortly after the Host
 * answers with a stale copy.
 */
export class Resource<T> {
  readonly store: Store<ResourceState<T>>
  private watchers = 0
  private timer: ReturnType<typeof setTimeout> | undefined
  private controller: AbortController | undefined
  private staleAttempt = 0
  private readonly onVisibility = () => { if (document.visibilityState === 'visible') this.refresh() }

  constructor(private readonly options: Options<T>) {
    const persisted = readPersisted<T>(options.persistKey) ?? readPersisted<T>(options.sharedKey)
    this.store = createStore<ResourceState<T>>({ data: persisted, loading: false, at: 0 })
  }

  get(): ResourceState<T> {
    return this.store.get()
  }

  get watched(): boolean {
    return this.watchers > 0
  }

  watch(): () => void {
    this.watchers += 1
    if (this.watchers === 1) {
      document.addEventListener('visibilitychange', this.onVisibility)
      this.refresh()
    }
    return () => {
      this.watchers -= 1
      if (this.watchers === 0) {
        document.removeEventListener('visibilitychange', this.onVisibility)
        clearTimeout(this.timer)
        this.controller?.abort()
      }
    }
  }

  /**
   * Loads now; concurrent calls share the request in flight. `force` abandons
   * that request instead: an explicit check (e.g. "test connection") must
   * reflect the state after the click, not an answer started before it.
   */
  refresh(options: { force?: boolean } = {}): Promise<void> {
    if (!options.force && this.controller && !this.controller.signal.aborted && this.store.get().loading) return Promise.resolve()
    if (options.force) this.controller?.abort()
    clearTimeout(this.timer)
    const controller = new AbortController()
    this.controller = controller
    this.store.set(state => ({ ...state, loading: true }))
    return this.options.load(controller.signal).then(
      data => {
        if (controller.signal.aborted) return
        this.store.set({ data, loading: false, at: Date.now() })
        writePersisted(this.options.persistKey, data)
        if (this.options.sharedKey) {
          try { localStorage.setItem(this.options.sharedKey, JSON.stringify(data)) } catch { /* storage full or disabled */ }
        }
        const stale = this.options.isStale?.(data)
        this.staleAttempt = stale ? this.staleAttempt + 1 : 0
        this.schedule(stale && this.staleAttempt <= STALE_RETRIES.length ? STALE_RETRIES[this.staleAttempt - 1] : undefined)
      },
      error => {
        if (controller.signal.aborted) return
        this.store.set(state => ({ ...state, error: toLfError(error), loading: false }))
        this.schedule()
      },
    )
  }

  /** Replaces the data locally, e.g. after a write answered with the new value. */
  update(next: (data: T | undefined) => T | undefined) {
    this.store.set(state => ({ ...state, data: next(state.data), error: undefined }))
  }

  private schedule(override?: number) {
    clearTimeout(this.timer)
    if (this.watchers === 0 || document.visibilityState === 'hidden') return
    const interval = override ?? (typeof this.options.interval === 'function' ? this.options.interval(this.store.get().data) : this.options.interval)
    if (!interval) return
    this.timer = setTimeout(() => this.refresh(), interval)
  }
}

/** Watches a resource while the component is mounted and returns a selected slice of its state. */
export function useResource<T, S = ResourceState<T>>(resource: Resource<T> | undefined, select?: (state: ResourceState<T>) => S): S {
  useEffect(() => resource?.watch(), [resource])
  const empty = EMPTY as Store<ResourceState<T>>
  return useStore(resource?.store ?? empty, select ?? (state => state as unknown as S))
}

const EMPTY = createStore<ResourceState<unknown>>({ loading: false, at: 0 })
