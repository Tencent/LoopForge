import { useEffect } from 'react'
import type { LfCore } from '../core/core'

// Outside the LoopForge folder DSH behaves exactly as without the plugin:
// LoopForge models are not offered in DSH's model menu, and a session that
// inherited a LoopForge model (DSH keeps the last pick for new sessions) is
// moved back to the first model DSH itself offers.

// The summary cell (it holds the current-model label seat) stays, so a session
// still on a LoopForge model can open the list and pick another.
const HIDE_LOOPFORGE_MODELS = `[role="menu"] [role="menuitem"]:has([data-provider-id="loopforge"]):not(:has([data-slot="conversation.input.model.label"])),
[role="menu"] [role="menuitemradio"]:has([data-provider-id="loopforge"]),
[role="menu"] [role="option"]:has([data-provider-id="loopforge"]),
[role="menu"] [data-provider-group="loopforge"] { display: none !important; }`

interface Group { id: string; models?: { id: string }[] }
interface Snapshot { current?: { provider: string } | null; groups?: Group[]; status?: string }

export function StandardGuard({ core, sessionId }: { core: LfCore; sessionId: string }) {
  useEffect(() => {
    let directory: { store: { getSnapshot(): Snapshot; subscribe(listener: () => void): () => void }; select(selection: { provider: string; model: string }): Promise<unknown>; load?(): Promise<unknown> } | undefined
    try { directory = core.ctx.get('modelDirectories')?.directoryFor(sessionId) } catch { directory = undefined }
    if (!directory) return undefined
    // One correction per session: a refused selection or a menu without other
    // providers must not turn into a select/load loop.
    let loaded = false
    let done = false
    const settle = () => {
      if (done) return
      const snapshot = directory!.store.getSnapshot()
      if (snapshot.status === 'selecting' || snapshot.status === 'loading') return
      if (snapshot.current?.provider !== 'loopforge') return
      const group = snapshot.groups?.find(entry => entry.id !== 'loopforge' && entry.models?.length)
      if (group) {
        done = true
        void directory!.select({ provider: group.id, model: group.models![0].id }).catch(() => {})
      } else if (!loaded) {
        loaded = true
        void directory!.load?.().catch(() => {})
      }
    }
    settle()
    return directory.store.subscribe(() => queueMicrotask(settle))
  }, [core, sessionId])
  return <style data-lf-compat="standard">{HIDE_LOOPFORGE_MODELS}</style>
}
