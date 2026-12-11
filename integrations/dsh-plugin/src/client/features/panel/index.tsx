import { useEffect, useMemo } from 'react'
import type { LfCore } from '../../core/core'
import { useResource } from '../../core/resource'
import { conversationResource, pendingItems } from '../conversation/model'
import { NS, tr, type T } from '../../core/locale'
import { LoopForgeMark } from '../../ui/icons'
import { LfRoot } from '../../ui/root'
import { useIsLoopForge } from '../session/hooks'
import { PendingDock, useContinuationRelay } from '../pending/Pending'
import { Panel, PanelTitle, registerBuiltinTabs } from './Panel'
import { PANEL_CSS } from './styles'

/* eslint-disable @typescript-eslint/no-explicit-any */

const PANEL_ID = 'loopforge-dsh.panel'
const PANEL_KIND = 'loopforge-dsh.panel'
// The card's cell holds nothing but this style, so the 开始 grid closes the gap.
const GUIDE_CELL_CSS = '[data-sidebar-right-guide] > :has(style[data-lf-guide]):not(:has([data-sidebar-right-guide-entry])) { display: none !important; }'

/** Opens (or focuses) this session's LoopForge panel on the right. */
export function openPanel(core: LfCore, sessionId: string) {
  const sidebar = core.ctx.get('sidebarRight')
  if (!sidebar) return
  const tab = sidebar.openTabs?.getSnapshot?.().find((entry: { sessionId?: string; kind?: string }) => entry.sessionId === sessionId && entry.kind === PANEL_KIND)
  if (!tab) return void sidebar.openTab(PANEL_KIND)
  if (!sidebar.isExpanded?.()) sidebar.toggleExpanded?.()
  sidebar.focus?.(tab.tabId)
}

/** The right-sidebar LoopForge panel and the pending dock above the composer. */
export function panelFeature(core: LfCore) {
  core.extraStyles.push({ id: 'panel', css: PANEL_CSS })
  registerBuiltinTabs(core)

  function PanelEntry({ sessionId, useTabInfo, t }: { sessionId: string; useTabInfo?: () => { tab?: { visible?: boolean } }; t?: T }) {
    const visible = useTabInfo?.().tab?.visible ?? true
    return <LfRoot core={core} t={t} area="panel" className="lfx-root"><Panel sessionId={sessionId} visible={visible} /></LfRoot>
  }
  function TitleEntry({ sessionId, t }: { sessionId: string; t?: T }) {
    return <LfRoot core={core} t={t} area="panel-title" as="span" className="lf-inline"><PanelTitle sessionId={sessionId} /></LfRoot>
  }
  // The dock slot is a spaced column: an entry with nothing to show must not
  // render an element at all, or the composer shifts by one gap.
  function DockEntry({ sessionId, t }: { sessionId: string; t?: T }) {
    const loopforge = useIsLoopForge(core, sessionId)
    return loopforge ? <PendingDockGate sessionId={sessionId} t={t} /> : null
  }
  function PendingDockGate({ sessionId, t }: { sessionId: string; t?: T }) {
    const resource = useMemo(() => conversationResource(core, sessionId), [sessionId])
    const { data } = useResource(resource)
    useContinuationRelay(core, sessionId, data, () => void resource.refresh())
    const items = pendingItems(data)
    if (!items.length) return null
    return <LfRoot core={core} t={t} area="pending-dock" className="lfq-dock-root"><PendingDock items={items} onOpen={() => openPanel(core, sessionId)} /></LfRoot>
  }

  // The LoopForge card on the right sidebar's 开始 page. In a LoopForge
  // conversation it is the only entry left, so it opens at once, the way
  // picking it would; elsewhere there is no LoopForge conversation to show, so
  // the card is left out and 开始 is DSH's own.
  function GuideEntry({ sessionId, kind, useTabInfo }: { sessionId: string; kind: string; useTabInfo?: () => { tab?: { visible?: boolean; actions?: { openTab(kind: string, options?: { replaceTab?: boolean }): void } } } }) {
    const loopforge = useIsLoopForge(core, sessionId)
    const tab = useTabInfo?.().tab
    useEffect(() => {
      if (loopforge && tab?.visible) tab.actions?.openTab(kind, { replaceTab: true })
    }, [loopforge, tab?.visible])
    return <style data-lf-guide="">{GUIDE_CELL_CSS}</style>
  }

  return {
    id: 'panel',
    inject: ['slots', 'sidebarRightTabs'],
    apply(ctx: any) {
      ctx.effect(() => ctx.sidebarRightTabs.register({
        id: PANEL_ID,
        kind: PANEL_KIND,
        title: () => 'LoopForge',
        keepMounted: true,
        guide: [{ id: 'panel', order: 5, title: () => 'LoopForge', description: () => tr('panel.guide.description'), icon: () => <LoopForgeMark size={24} /> }],
      }), 'loopforge-dsh.panel-type')
      const props = (sessionId: string) => ({ sessionId })
      ctx.effect(() => ctx.slots.inject('sidebar.right.pane.tab', () => ctx.slots.register({ name: 'sidebar.right.pane.tab', key: PANEL_ID, locale: NS, inject: props }, PanelEntry)), 'loopforge-dsh.panel')
      ctx.effect(() => ctx.slots.inject('sidebar.right.pane.tab.title', () => ctx.slots.register({ name: 'sidebar.right.pane.tab.title', key: PANEL_ID, locale: NS, inject: props }, TitleEntry)), 'loopforge-dsh.panel-title')
      ctx.effect(() => ctx.slots.inject('sidebar.right.tab.guide.entry', () => ctx.slots.register({ name: 'sidebar.right.tab.guide.entry', key: PANEL_ID, locale: NS, inject: props }, GuideEntry)), 'loopforge-dsh.panel-guide')
      ctx.effect(() => ctx.slots.inject('conversation.input.dock', () => ctx.slots.register({ name: 'conversation.input.dock', id: 'loopforge/pending', order: -100, label: 'LoopForge', locale: NS, inject: props }, DockEntry)), 'loopforge-dsh.pending-dock')
    },
  }
}
