import { SidebarWorkspaceIcon } from './compat/WorkspaceIcon'
import { LfCore } from './core/core'
import { en, NS, attachLocale, zh } from './core/locale'
import { callsFeature } from './features/calls'
import { chatFeature } from './features/chat'
import { panelFeature } from './features/panel'
import { sessionFeature } from './features/session'
import { settingsFeature } from './features/settings'

/* eslint-disable @typescript-eslint/no-explicit-any */

interface Feature { id: string; inject: string[]; apply(ctx: any): void }

/**
 * Client entry. Each feature declares the DSH services it needs and activates
 * on its own: a composition that lacks one of them disables only that
 * feature. Every registration is owned by a Cordis effect, so unloading the
 * plugin removes it.
 */
function apply(ctx: any) {
  const core = new LfCore(ctx)
  ctx.inject(['locale'], (scoped: any) => {
    scoped.effect(() => scoped.locale.register(NS, { zh, en }), 'loopforge-dsh.locale')
    scoped.effect(() => attachLocale(scoped.locale), 'loopforge-dsh.locale-service')
  })
  ctx.inject(['workspaces'], (scoped: any) => scoped.effect(() => core.followWorkspaces(scoped.workspaces), 'loopforge-dsh.workspaces'))
  ctx.effect(() => core.status.watch(), 'loopforge-dsh.status')

  // An always-present, style-only entry: it renders no box, only the rule
  // that gives the LoopForge folder its mark in the sidebar.
  ctx.inject(['slots'], (scoped: any) => scoped.effect(() => scoped.slots.inject('shell.overlay', () => scoped.slots.register({
    name: 'shell.overlay', id: 'loopforge/workspace-icon', order: 0,
  }, () => <SidebarWorkspaceIcon core={core} />)), 'loopforge-dsh.workspace-icon'))

  const features: Feature[] = [settingsFeature(core), sessionFeature(core), panelFeature(core), chatFeature(core), callsFeature(core)]
  for (const feature of features) {
    ctx.inject(feature.inject, (scoped: any) => feature.apply(scoped))
  }
}

export default { inject: [], apply }
