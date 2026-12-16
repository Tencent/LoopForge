import z from '@deepseek-ai/schemastery'
import { readFileSync, realpathSync } from 'node:fs'
import { homedir } from 'node:os'
import { dirname, join } from 'node:path'

export const DEFAULT_TOKEN_REF = 'LOOPFORGE_TOKEN'
export const APPROVAL_MODES = ['confirm', 'assisted', 'auto'] as const
export type ApprovalMode = (typeof APPROVAL_MODES)[number]

// Volatile fields are what the plugin's configuration page edits; they apply
// without a restart. The token itself never lives here: `tokenEnv` names the
// credential that holds it.
export const Config = z.object({
  baseUrl: z.string().volatile(),
  studioUrl: z.string().volatile(),
  tokenEnv: z.string().role('credential-ref').default(DEFAULT_TOKEN_REF).volatile(),
  runnerId: z.string().volatile(),
  projectId: z.string().volatile(),
  approvalMode: z.string().volatile(),
  timeoutMs: z.natural(),
  chatTimeoutMs: z.natural(),
  workspaceDirectory: z.string(),
})

export interface Settings {
  baseUrl: string
  studioUrl: string
  token?: string
  tokenRef: string
  runnerId: string
  projectId: string
  approvalMode: ApprovalMode | ''
  timeoutMs: number
  chatTimeoutMs: number
}

const DEFAULT_TIMEOUT_MS = 30_000
const DEFAULT_CHAT_TIMEOUT_MS = 11 * 60_000

// Plugin-page fields arrive as live references with `.get()`; tests pass plain values.
export const configValue = (value: unknown): unknown =>
  value && typeof value === 'object' && typeof (value as { get?: unknown }).get === 'function' ? (value as { get(): unknown }).get() : value

const text = (value: unknown) => (typeof configValue(value) === 'string' ? (configValue(value) as string).trim() : '')
const envText = (env: NodeJS.ProcessEnv, key: string) => env[key]?.trim() ?? ''
const trimSlash = (value: string) => value.replace(/\/+$/u, '')

export function tokenRefOf(config: Record<string, unknown>): string {
  return text(config.tokenEnv) || DEFAULT_TOKEN_REF
}

/** What the plugin uses right now: page values first, then the environment. */
export function resolveSettings(config: Record<string, unknown>, env: NodeJS.ProcessEnv, token: string | undefined): Settings {
  const baseUrl = trimSlash(text(config.baseUrl) || envText(env, 'LOOPFORGE_URL'))
  const approval = text(config.approvalMode)
  const positive = (value: unknown, fallback: number) => {
    const number = configValue(value)
    return typeof number === 'number' && Number.isInteger(number) && number > 0 ? number : fallback
  }
  return {
    baseUrl,
    studioUrl: trimSlash(text(config.studioUrl) || envText(env, 'LOOPFORGE_STUDIO_URL')) || baseUrl,
    token: token?.trim() || undefined,
    tokenRef: tokenRefOf(config),
    runnerId: text(config.runnerId),
    projectId: text(config.projectId) || envText(env, 'LOOPFORGE_PROJECT'),
    approvalMode: (APPROVAL_MODES as readonly string[]).includes(approval) ? (approval as ApprovalMode) : '',
    timeoutMs: positive(config.timeoutMs, DEFAULT_TIMEOUT_MS),
    chatTimeoutMs: positive(config.chatTimeoutMs, DEFAULT_CHAT_TIMEOUT_MS),
  }
}

export function dshHome(env: NodeJS.ProcessEnv = process.env): string {
  return env.DSH_HOME?.trim() || join(homedir(), '.dsh')
}

export function workspaceDirectory(config: Record<string, unknown>, env: NodeJS.ProcessEnv = process.env): string {
  const configured = text(config.workspaceDirectory)
  if (configured) return configured.replace(/^~(?=\/|$)/u, homedir())
  return join(dshHome(env), 'loopforge', 'workspace')
}

let cachedVersion: string | undefined
/** The running DSH version, read from the launcher's own package. */
export function dshVersion(): string {
  if (cachedVersion !== undefined) return cachedVersion
  cachedVersion = ''
  try {
    let dir = dirname(realpathSync(process.argv[1] ?? ''))
    for (let depth = 0; depth < 6; depth++) {
      try {
        const pkg = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
        if (pkg?.name === '@deepseek-ai/dsh') { cachedVersion = String(pkg.version ?? ''); break }
      } catch { /* keep walking up */ }
      dir = dirname(dir)
    }
  } catch { /* unknown launcher */ }
  return cachedVersion
}
