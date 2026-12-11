import { HostCompat } from '../../compat/HostCompat'
import { StandardGuard } from '../../compat/StandardGuard'
import type { LfCore } from '../../core/core'
import { NS, type T } from '../../core/locale'
import { LfRoot } from '../../ui/root'
import { APPROVAL_CSS, ApprovalButton } from '../composer/ApprovalButton'
import { ModelButton } from '../composer/ModelButton'
import { PlaceRow } from '../place/PlaceRow'
import { useEffect } from 'react'
import { useStore } from '../../core/store'
import { composerResource, useIsLoopForge } from './hooks'
import { SESSION_CSS } from './styles'

/* eslint-disable @typescript-eslint/no-explicit-any */

// Entries render no element until their data is ready: slot rows are spaced
// flex containers, so an empty element still moves the host's own controls.
function entry(core: LfCore, area: string, render: (sessionId: string) => React.ReactNode) {
  return function Entry({ sessionId, t }: { sessionId: string; t?: T }) {
    const loopforge = useIsLoopForge(core, sessionId)
    const ready = useStore(composerResource(core, sessionId).store, state => !!state.data)
    if (!loopforge) return null
    return ready
      ? <LfRoot core={core} t={t} area={area} as="span" className="lf-inline">{render(sessionId)}</LfRoot>
      : <><WarmUp core={core} sessionId={sessionId} /><HostCompatOnly /></>
  }
}

/** Starts loading the composer state without rendering anything. */
function WarmUp({ core, sessionId }: { core: LfCore; sessionId: string }) {
  useEffect(() => composerResource(core, sessionId).watch(), [core, sessionId])
  return null
}

/** Hides the host controls LoopForge replaces even before the plugin's own controls appear. */
function HostCompatOnly() {
  return <HostCompat />
}

/** The conversation's own LoopForge controls: model button, "machine › project", host compatibility. */
export function sessionFeature(core: LfCore) {
  core.extraStyles.push({ id: 'session', css: SESSION_CSS }, { id: 'approval', css: APPROVAL_CSS })
  const Composer = entry(core, 'composer', sessionId => <><HostCompat /><ModelButton sessionId={sessionId} /></>)
  const Hero = entry(core, 'place-hero', sessionId => <><HostCompat /><PlaceRow sessionId={sessionId} variant="seat" /></>)
  const Approval = entry(core, 'approval', sessionId => <ApprovalButton sessionId={sessionId} />)
  const Header = entry(core, 'place-header', sessionId => <><HostCompat /><CallLogTab /><PlaceRow sessionId={sessionId} variant="header" /></>)
  // The header exists only for an open LoopForge conversation: while it is mounted, so is the call-log view.
  function CallLogTab() {
    useEffect(() => core.showCallLog(), [])
    return null
  }
  // Outside the LoopForge folder: style-only, keeps DSH's model menu free of LoopForge.
  function Standard({ sessionId }: { sessionId: string }) {
    const loopforge = useIsLoopForge(core, sessionId)
    return loopforge ? null : <StandardGuard core={core} sessionId={sessionId} />
  }
  const props = (sessionId: string) => ({ sessionId })
  return {
    id: 'session',
    inject: ['slots'],
    apply(ctx: any) {
      const register = (name: string, id: string, order: number, label: string, component: unknown) =>
        ctx.effect(() => ctx.slots.inject(name, () => ctx.slots.register({ name, id, order, label, locale: NS, inject: props }, component)), `loopforge-dsh.${id}`)
      // Sits where DSH's own (hidden) model button is: the seat right before it.
      register('conversation.input.right', 'loopforge/model', 1000, 'LoopForge', Composer)
      register('conversation.input.right', 'loopforge/standard', 1001, 'LoopForge', Standard)
      // conversation.input.permission is a single slot; input.left directly
      // follows it, so the first entry there sits where the hidden button was.
      register('conversation.input.left', 'loopforge/approval', -1000, 'LoopForge', Approval)
      // hero.agentPreset is a single slot (it would replace DSH's mode button in
      // every session), so the project uses the options list and the compat
      // layer moves that list beside the workspace in LoopForge conversations.
      register('conversation.hero.options', 'loopforge/place', -100, 'LoopForge', Hero)
      register('conversation.session.header.actions', 'loopforge/place', 10, 'LoopForge', Header)
    },
  }
}
