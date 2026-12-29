import type { LfCore } from '../../core/core'
import { NS, tr, type T } from '../../core/locale'
import { LfRoot } from '../../ui/root'
import { CallLogView } from './CallLog'
import { CALLS_CSS } from './styles'

/* eslint-disable @typescript-eslint/no-explicit-any */

/**
 * The 轨迹 of a LoopForge conversation: LoopForge's record of each turn. DSH's
 * views are shared by every session, so this one is registered only while a
 * LoopForge conversation is on screen (its header mounts `core.showCallLog`);
 * it sorts after DSH's own 轨迹, which the compatibility rules hide there.
 */
export function callsFeature(core: LfCore) {
  core.extraStyles.push({ id: 'calls', css: CALLS_CSS })
  let ctx: any
  let mounted = 0
  let dispose: (() => void) | undefined

  function View({ sessionId, t }: { sessionId: string; t?: T }) {
    return <LfRoot core={core} t={t} area="calls"><CallLogView core={core} sessionId={sessionId} /></LfRoot>
  }
  const show = () => {
    if (dispose || !ctx) return
    dispose = ctx.slots.inject('conversation.view', () => ctx.slots.register({
      name: 'conversation.view',
      id: 'loopforge-calls',
      order: 11,
      label: () => tr('view.trajectory'),
      locale: NS,
      inject: (sessionId: string) => ({ sessionId }),
    }, View))
  }
  const hide = () => {
    dispose?.()
    dispose = undefined
  }
  core.showCallLog = () => {
    mounted += 1
    show()
    return () => {
      mounted -= 1
      // A switch between two LoopForge conversations remounts the header; keep the view through it.
      queueMicrotask(() => { if (mounted === 0) hide() })
    }
  }

  return {
    id: 'calls',
    inject: ['slots'],
    apply(scoped: any) {
      ctx = scoped
      if (mounted > 0) show()
      scoped.effect(() => () => {
        hide()
        ctx = undefined
      }, 'loopforge-dsh.calls')
    },
  }
}
