import { useCallback, useRef, useSyncExternalStore } from 'react'

export interface Store<T> {
  get(): T
  set(next: T | ((previous: T) => T)): void
  subscribe(listener: () => void): () => void
}

export function createStore<T>(initial: T): Store<T> {
  let value = initial
  const listeners = new Set<() => void>()
  return {
    get: () => value,
    set(next) {
      const resolved = typeof next === 'function' ? (next as (previous: T) => T)(value) : next
      if (Object.is(resolved, value)) return
      value = resolved
      for (const listener of [...listeners]) listener()
    },
    subscribe(listener) {
      listeners.add(listener)
      return () => listeners.delete(listener)
    },
  }
}

/** Subscribes to the smallest slice a component needs; re-renders only when it changes. */
export function useStore<T, S = T>(store: Store<T>, select: (value: T) => S = value => value as unknown as S, equal: (a: S, b: S) => boolean = Object.is): S {
  const last = useRef<{ source: T; selected: S }>()
  // Selectors are read through a ref so inline lambdas don't resubscribe; a
  // selector that depends on props must be paired with a keyed store.
  const latest = useRef({ select, equal })
  latest.current = { select, equal }
  const getSnapshot = useCallback(() => {
    const source = store.get()
    if (last.current && last.current.source === source) return last.current.selected
    const selected = latest.current.select(source)
    if (last.current && latest.current.equal(last.current.selected, selected)) {
      last.current = { source, selected: last.current.selected }
      return last.current.selected
    }
    last.current = { source, selected }
    return selected
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [store])
  return useSyncExternalStore(store.subscribe, getSnapshot, getSnapshot)
}
