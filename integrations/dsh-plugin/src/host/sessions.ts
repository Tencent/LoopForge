import { createHash } from 'node:crypto'

// Each DSH session talks to one LoopForge assistant conversation. The id is
// derived from the DSH session id, so the binding survives restarts without
// stored state, and every part of the plugin agrees on it.
export function assistantSessionId(dshSessionId: string): string {
  return `afdsh${createHash('sha256').update(String(dshSessionId)).digest('hex').slice(0, 20)}`
}

export const sessionPath = (id: string) => `/api/assistant/sessions/${encodeURIComponent(id)}`
