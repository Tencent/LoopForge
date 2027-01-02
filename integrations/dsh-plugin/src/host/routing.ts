import { mkdir } from 'node:fs/promises'
import { resolve } from 'node:path'

// "The LoopForge folder is LoopForge": a DSH session belongs to LoopForge when
// it lives in the plugin's own workspace. The Host decides this from the
// session's workspace, so no agent preset, mode menu entry or page script is
// involved.

export const WORKSPACE_TITLE = 'LoopForge'

export interface WorkspaceEntity { id: string; path: string; sessionIds: readonly string[] }
export interface WorkspaceRegistry {
  resolveByPath(path: string): Promise<WorkspaceEntity | undefined>
  create(path: string, title: string): Promise<WorkspaceEntity>
  insertBefore(id: string, before?: string): Promise<unknown>
}
export interface SessionLike { id: string; header?: { cwd?: string } }

/** Creates the LoopForge workspace once; it is placed after the person's own folders. */
export async function ensureWorkspace(registry: WorkspaceRegistry, directory: string): Promise<WorkspaceEntity> {
  await mkdir(directory, { recursive: true })
  const existing = await registry.resolveByPath(directory)
  if (existing) return existing
  const created = await registry.create(directory, WORKSPACE_TITLE)
  await registry.insertBefore(created.id)
  return created
}

export class LoopForgeWorkspace {
  private entity: WorkspaceEntity | undefined

  constructor(readonly directory: string) {}

  attach(entity: WorkspaceEntity) {
    this.entity = entity
  }

  get id() {
    return this.entity?.id
  }

  /** Whether a session is a LoopForge conversation. */
  owns(session: SessionLike | undefined): boolean {
    if (!session) return false
    const cwd = session.header?.cwd
    if (cwd && resolve(cwd) === resolve(this.directory)) return true
    return !!this.entity?.sessionIds.includes(session.id)
  }

  ownsId(sessionId: string): boolean {
    return !!this.entity?.sessionIds.includes(sessionId)
  }
}
