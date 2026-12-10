import { HostCompat } from '../../compat/HostCompat'
import type { LfCore } from '../../core/core'
import { NS, type T } from '../../core/locale'
import { LfRoot } from '../../ui/root'
import { ModelButton } from '../composer/ModelButton'
import { PlaceRow } from '../place/PlaceRow'
import { useIsLoopForge } from './hooks'
import { SESSION_CSS } from './styles'

/* eslint-disable @typescript-eslint/no-explicit-any */

function entry(core: LfCore, area: string, render: (sessionId: string) => React.ReactNode) {
  return function Entry({ sessionId, t }: { sessionId: string; t?: T }) {
    const loopforge = useIsLoopForge(core, sessionId)
    if (!loopforge) return null
    return <LfRoot core={core} t={t} area={area} as="span" className="lf-inline">{render(sessionId)}</LfRoot>
  }
}

/** The conversation's own LoopForge controls: model button, "machine › project", host compatibility. */
export function sessionFeature(core: LfCore) {
  core.extraStyles.push({ id: 'session', css: SESSION_CSS })
  const Composer = entry(core, 'composer', sessionId => <><HostCompat /><ModelButton sessionId={sessionId} /></>)
  const Hero = entry(core, 'place-hero', sessionId => <><HostCompat /><PlaceRow sessionId={sessionId} variant="hero" /></>)
  const Header = entry(core, 'place-header', sessionId => <><HostCompat /><PlaceRow sessionId={sessionId} variant="header" /></>)
  const props = (sessionId: string) => ({ sessionId })
  return {
    id: 'session',
    inject: ['slots'],
    apply(ctx: any) {
      const register = (name: string, id: string, order: number, label: string, component: unknown) =>
        ctx.effect(() => ctx.slots.inject(name, () => ctx.slots.register({ name, id, order, label, locale: NS, inject: props }, component)), `loopforge-dsh.${id}`)
      register('conversation.input.left', 'loopforge/model', -100, 'LoopForge', Composer)
      register('conversation.hero.options', 'loopforge/place', -100, 'LoopForge', Hero)
      register('conversation.session.header.actions', 'loopforge/place', 10, 'LoopForge', Header)
    },
  }
}
