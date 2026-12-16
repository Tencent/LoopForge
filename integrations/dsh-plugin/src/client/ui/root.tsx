import { Component, createContext, useContext, type ReactNode } from 'react'
import type { LfCore } from '../core/core'
import { LfError } from '../core/errors'
import { fallbackT, type T } from '../core/locale'
import { ErrorNotice } from './ErrorNotice'
import { CSS } from './styles'

interface RootValue { t: T; core: LfCore }
const RootContext = createContext<RootValue | undefined>(undefined)

export function useLf(): RootValue {
  const value = useContext(RootContext)
  if (!value) throw new Error('LoopForge component rendered outside its root')
  return value
}

class Boundary extends Component<{ children: ReactNode; area: string }, { error?: LfError; key: number }> {
  state: { error?: LfError; key: number } = { key: 0 }
  static getDerivedStateFromError(error: unknown) {
    return { error: new LfError({ code: 'plugin.ui_crash', message: error instanceof Error ? error.message : String(error), retryable: true }) }
  }
  componentDidCatch(error: unknown) {
    console.error(`[loopforge] ${this.props.area} crashed`, error)
  }
  render() {
    if (this.state.error) {
      return <UiCrash error={this.state.error} area={this.props.area} onReload={() => this.setState(state => ({ error: undefined, key: state.key + 1 }))} />
    }
    return <div key={this.state.key} style={{ display: 'contents' }}>{this.props.children}</div>
  }
}

function UiCrash({ error, area, onReload }: { error: LfError; area: string; onReload: () => void }) {
  const { t } = useLf()
  return <ErrorNotice compact error={new LfError({ code: error.code, message: t('error.ui'), detail: error.message })} op={area} onRetry={onReload} retryLabel={t('error.ui.reload')} />
}

/**
 * Every slot entry renders through this root: it provides the translation
 * function and the plugin core, carries the plugin's own styles (removed with
 * the entry), and contains failures to this entry instead of blanking the slot.
 */
export function LfRoot({ core, t, area, className, children, as = 'div' }: { core: LfCore; t?: T; area: string; className?: string; children: ReactNode; as?: 'div' | 'span' }) {
  const translate = typeof t === 'function' ? t : fallbackT(document.documentElement.lang || navigator.language)
  const Tag = as
  return (
    <RootContext.Provider value={{ t: translate, core }}>
      <Tag className={`lf${className ? ` ${className}` : ''}`} data-lf-area={area}>
        <style>{CSS}</style>
        {core.extraStyles.map(style => <style key={style.id}>{style.css}</style>)}
        <Boundary area={area}>{children}</Boundary>
      </Tag>
    </RootContext.Provider>
  )
}
