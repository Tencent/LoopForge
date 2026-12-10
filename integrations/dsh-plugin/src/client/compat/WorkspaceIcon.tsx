import { useStore } from '../core/store'
import type { LfCore } from '../core/core'

// DSH has no extension point for a workspace's icon, so the LoopForge folder
// gets its mark here: the host's folder <svg> keeps its box and alignment, its
// paths are hidden, and the mark is painted as the element's background.

const MARK = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><defs><linearGradient id="g" x1="0" y1="8" x2="0" y2="58" gradientUnits="userSpaceOnUse"><stop offset="0" stop-color="#3b8eea"/><stop offset="1" stop-color="#8b5cf6"/></linearGradient></defs><g fill="none" stroke="url(#g)" stroke-width="7" stroke-linecap="round" stroke-linejoin="round"><path d="M10.5 27 A11.5 11.5 0 0 1 33.5 27 V45"/><circle cx="43.5" cy="45" r="10"/></g></svg>`
const MARK_URL = `url("data:image/svg+xml,${encodeURIComponent(MARK)}")`

// DSH's folder glyphs (sidebar/button and menu), identified by their path data
// rather than hashed class names.
const FOLDER = 'svg:has(> path[d^="M2.55912 7.93683"])'
const MENU_FOLDER = 'svg:has(> path[d^="M1.50439 3.11059"])'
const paint = (selector: string) => `${selector} { background: ${MARK_URL} center / 13px 13px no-repeat; } ${selector} > * { visibility: hidden; }`

/** Sidebar rows of the LoopForge workspace, everywhere in the app. */
export function SidebarWorkspaceIcon({ core }: { core: LfCore }) {
  const id = useStore(core.status.store, state => state.data?.workspace?.id ?? '')
  if (!id) return null
  return <style data-lf-compat="workspace-icon">{paint(`[data-row-key="workspace:${id}"] ${FOLDER}`)}</style>
}

/**
 * Inside a LoopForge conversation, the new-conversation workspace button and
 * the selected entry of the workspace menu both name the LoopForge folder.
 */
export const LOOPFORGE_SESSION_ICON_CSS = [
  paint(`button[aria-haspopup="menu"] > ${FOLDER}`),
  paint(`[role="menu"] [role="menuitem"][class*="_selected"] ${MENU_FOLDER}`),
].join('\n')
