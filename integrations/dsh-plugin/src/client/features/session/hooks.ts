import { useCallback, useEffect, useMemo, useState, useSyncExternalStore } from 'react'
import { request } from '../../core/api'
import type { LfCore } from '../../core/core'
import { Resource, useResource } from '../../core/resource'
import { useStore } from '../../core/store'

export const PROVIDER = 'loopforge'
export const DEFAULT_MODEL = 'default'

export interface Engine { id: string; name: string; configured: boolean }
export interface Model { id: string; name: string; family?: string; engine: string; efforts: string[] }
export interface Place {
  started: boolean
  projectId: string
  projectEditable: boolean
  knowledgeRefs: { connectorId: string; mode: string; name: string; missing: boolean }[]
  execution: { pool: 'cloud' } | { pool: 'runner'; runnerId: string }
  executionSource: 'settings' | 'conversation'
  machineName: string
}
export interface ComposerState {
  configured: boolean
  stale?: boolean
  studioUrl?: string
  engines: Engine[]
  models: Model[]
  preferred: { model: string; effort?: string }
  lockedEngine: string
  approvalMode: 'confirm' | 'assisted' | 'auto'
  approvalModes: string[]
  projects: { id: string; name: string }[]
  defaultProjectId: string
  place: Place
}

/** Whether a DSH session lives in the LoopForge folder (follows DSH's workspace list). */
export function useIsLoopForge(core: LfCore, sessionId: string | undefined): boolean {
  return useStore(core.membership, membership => !!sessionId && membership.sessions.has(sessionId))
}

export function composerResource(core: LfCore, sessionId: string): Resource<ComposerState> {
  return core.resource(`composer:${sessionId}`, () => new Resource<ComposerState>({
    load: signal => request<ComposerState>('/composer', { query: { session: sessionId }, signal, op: 'composer.read' }),
    persistKey: `loopforge.v2.composer:${sessionId}`,
    // A new conversation paints the last one's catalog and projects at once.
    sharedKey: 'loopforge.v2.composer:last',
    isStale: data => !!data.stale,
    interval: 30_000,
  }))
}

export function useComposer(core: LfCore, sessionId: string, enabled = true) {
  const resource = useMemo(() => (enabled ? composerResource(core, sessionId) : undefined), [core, sessionId, enabled])
  const state = useResource(resource)
  return { resource, ...state }
}

interface Selection { provider: string; model: string; reasoningEffort?: string }
interface DirectorySnapshot { current: Selection | null; pending?: Selection; status: string; groups?: unknown[] }
interface Directory { store: { getSnapshot(): DirectorySnapshot; subscribe(listener: () => void): () => void }; select(selection: Selection): Promise<unknown>; load?(): Promise<unknown> }
const NO_SELECTION: DirectorySnapshot = { current: null, status: 'idle' }

/**
 * The session's model selection through DSH's own model-selection service, so
 * the turn DSH starts carries the LoopForge model and effort the person picked.
 */
export function useModelSelection(core: LfCore, sessionId: string) {
  const lookup = useCallback((): Directory | undefined => {
    try { return core.ctx.get('modelDirectories')?.directoryFor(sessionId) } catch { return undefined }
  }, [core, sessionId])
  const [directory, setDirectory] = useState(lookup)
  useEffect(() => {
    const found = lookup()
    setDirectory(found)
    if (found) return undefined
    // A session just switched to may not have its directory yet.
    let tries = 0
    const timer = window.setInterval(() => {
      const later = lookup()
      if (later || ++tries > 40) {
        setDirectory(later)
        window.clearInterval(timer)
      }
    }, 250)
    return () => window.clearInterval(timer)
  }, [lookup])
  const snapshot = useSyncExternalStore(
    notify => (directory ? directory.store.subscribe(notify) : () => {}),
    () => (directory ? directory.store.getSnapshot() : NO_SELECTION),
  )
  useEffect(() => {
    if (directory && !directory.store.getSnapshot().groups?.length) directory.load?.().catch(() => {})
  }, [directory])
  const select = useCallback((selection: { model: string; reasoningEffort?: string }) =>
    directory ? directory.select({ provider: PROVIDER, ...selection }).then(() => undefined, error => { console.warn('[loopforge] model selection refused', selection, error) }) : Promise.resolve(), [directory])
  const shown = snapshot.status === 'selecting' && snapshot.pending?.provider === PROVIDER ? snapshot.pending : snapshot.current
  return { current: shown?.provider === PROVIDER ? shown : null, ready: !!directory, busy: snapshot.status === 'selecting', select }
}
