import { PluginError } from '../errors.js'
import type { LoopForgeClient } from '../loopforge/client.js'
import type { ExecutionTarget, Runner, RunnerDefaults } from '../loopforge/types.js'
import { msg } from '../i18n.js'

const TTL_MS = 30_000

export interface Machine { id: string; name: string; online: boolean; lastSeenAt?: string }
export interface MachineChoices {
  cloud: { configured: boolean; online: number }
  machines: Machine[]
}

const machineOf = (row: Runner): Machine => ({
  id: row.id,
  name: row.name || row.id,
  online: row.status === 'online',
  ...(row.lastSeenAt ? { lastSeenAt: row.lastSeenAt } : {}),
})

export const targetOf = (runnerId: string): ExecutionTarget => (runnerId ? { pool: 'runner', runnerId } : { pool: 'cloud' })

/**
 * Execution machines. The person picks one on the configuration page for
 * every new conversation; before a conversation's first message the pick is
 * checked against the project it starts in.
 */
export class MachineService {
  private readonly cache = new Map<string, { at: number; value: Promise<MachineChoices> }>()

  constructor(private readonly clientOf: () => LoopForgeClient) {}

  /** The person's own machines that can host conversations (configuration page). */
  mine(signal?: AbortSignal) {
    return this.load('', signal)
  }

  /** Machines usable for conversations in `projectId`. */
  forProject(projectId: string, signal?: AbortSignal) {
    return this.load(projectId, signal)
  }

  private load(projectId: string, signal?: AbortSignal): Promise<MachineChoices> {
    const hit = this.cache.get(projectId)
    if (hit && Date.now() - hit.at < TTL_MS) return hit.value
    const client = this.clientOf()
    const value = Promise.all([
      client.get<Runner[]>('/api/runners', projectId ? { projectId } : { mine: 1 }, signal),
      client.get<RunnerDefaults>('/api/runners/default', { ...(projectId ? { projectId } : {}), conversation: 1 }, signal),
    ]).then(([rows, defaults]) => ({
      cloud: { configured: !!defaults?.cloudPool?.configured, online: defaults?.cloudPool?.online ?? 0 },
      machines: (Array.isArray(rows) ? rows : [])
        .filter(row => row.supportsConversation !== false && (!projectId || row.canUseInConversation))
        .map(machineOf),
    }))
    const entry = { at: Date.now(), value }
    this.cache.set(projectId, entry)
    value.catch(() => { if (this.cache.get(projectId) === entry) this.cache.delete(projectId) })
    return value
  }

  /**
   * The target for a conversation's first message. A configured machine that
   * is offline or not allowed in the project stops the send: falling back to
   * the cloud silently could run the work somewhere the person did not choose.
   */
  async targetFor(runnerId: string, projectId: string, signal?: AbortSignal): Promise<ExecutionTarget> {
    if (!runnerId) return { pool: 'cloud' }
    const choices = await this.forProject(projectId, signal)
    const machine = choices.machines.find(entry => entry.id === runnerId)
    if (!machine) {
      const own = (await this.mine(signal).catch(() => undefined))?.machines.find(entry => entry.id === runnerId)
      const name = own?.name ?? runnerId
      throw new PluginError('runner.unavailable', projectId
        ? msg('error.machineNotForProject', { name })
        : msg('error.machineMissing', { name }), { detail: msg('error.machine.detail') })
    }
    if (!machine.online) {
      throw new PluginError('runner.unavailable', msg('error.machineOffline', { name: machine.name }), { detail: msg('error.machine.detail') })
    }
    return { pool: 'runner', runnerId }
  }

  reset() {
    this.cache.clear()
  }
}
