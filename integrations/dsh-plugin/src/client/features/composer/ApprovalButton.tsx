import { useState } from 'react'
import { request } from '../../core/api'
import { toLfError, type LfError } from '../../core/errors'
import { ErrorNotice } from '../../ui/ErrorNotice'
import { Popover, usePopover } from '../../ui/overlay'
import { useLf } from '../../ui/root'
import { useComposer, type ComposerState } from '../session/hooks'

// LoopForge's approval mode in the seat of DSH's access-mode button
// (conversation.input.permission), with that button's markup, metrics and
// shield glyphs: from the strictest (ask me) to full access.

type Mode = ComposerState['approvalMode']
const MODES: Mode[] = ['confirm', 'assisted', 'auto']

const svg = (paths: string) => <svg width="16" height="16" viewBox="0 0 16 16" fill="none" aria-hidden focusable="false" dangerouslySetInnerHTML={{ __html: paths }} />
const SHIELD = 'M6.59624 2.14853C7.50155 1.80917 8.49914 1.80919 9.40444 2.14859L13.9245 3.84317V7.11961C13.9245 11.6089 10.5565 13.5975 8.00035 14.5779C5.44423 13.5975 2.07544 11.6089 2.07544 7.11961V3.84317L6.59624 2.14853Z'
const ICONS: Record<Mode, JSX.Element> = {
  confirm: svg(`<path d="M5.08545 8.13775L7.18455 10.2368C7.26636 10.3187 7.4003 10.3142 7.47649 10.2271L11.5148 5.61194" stroke="currentColor"/><path d="${SHIELD}" stroke="currentColor" stroke-linejoin="round"/>`),
  assisted: svg(`<path d="${SHIELD}" stroke="currentColor" stroke-linejoin="round"/><path d="M5.26392 6.60339H10.7361" stroke="currentColor"/><path d="M5.26392 9.86902H8.32833" stroke="currentColor"/>`),
  auto: svg(`<path d="${SHIELD}" stroke="currentColor" stroke-linejoin="round"/><path d="M8 4.39209V9.89209" stroke="currentColor"/><path d="M8 10.8081V11.8081" stroke="currentColor"/>`),
}
const CHEVRON = svg('<path d="M4 6L7.29289 9.29289C7.68342 9.68342 8.31658 9.68342 8.70711 9.29289L12 6" stroke="currentColor"/>')
const CHECK = svg('<path d="M2.25 8.5L5.49732 11.7473C5.90519 12.1552 6.57263 12.1344 6.95426 11.7018L13.75 4" stroke="currentColor"/>')

export function ApprovalButton({ sessionId }: { sessionId: string }) {
  const { t, core } = useLf()
  const { resource, data } = useComposer(core, sessionId)
  const popover = usePopover()
  const [error, setError] = useState<LfError>()
  if (!data?.configured) return null
  const mode = data.approvalMode
  const pick = async (next: Mode) => {
    popover.close()
    if (next === mode) return
    setError(undefined)
    const previous = resource?.get().data
    resource?.update(state => (state ? { ...state, approvalMode: next } : state))
    try {
      await request('/composer/approval', { body: { session: sessionId, mode: next }, op: 'composer.approval' })
    } catch (failure) {
      resource?.update(() => previous)
      setError(toLfError(failure, 'composer.approval'))
    }
  }
  return (
    <>
      <button ref={popover.anchor} type="button" className="lfa-trigger" aria-haspopup="menu" aria-expanded={popover.open && !popover.leaving}
        aria-label={t('composer.approvalCurrent', { label: t('composer.approval'), mode: t(`approval.${mode}`) })} title={t(`approval.${mode}.desc`)} onClick={popover.toggle}>
        <span className="lfa-icon">{ICONS[mode]}</span>
        <span className="lfa-label">{t(`approval.${mode}`)}</span>
        <span className="lfa-chevron">{CHEVRON}</span>
      </button>
      <Popover anchor={popover.anchor} open={popover.open} leaving={popover.leaving} onClose={popover.close} placement="top-start" label={t('composer.approval')} className="lfa-menu">
        <div role="menu" aria-label={t('composer.approval')}>
          {MODES.map(entry => (
            <button key={entry} type="button" role="menuitemradio" aria-checked={entry === mode} className={`lfa-item${entry === mode ? ' is-selected' : ''}`}
              title={t(`approval.${entry}.desc`)} onClick={() => pick(entry)}>
              <span className="lfa-item-icon">{ICONS[entry]}</span>
              <span className="lfa-item-label">{t(`approval.${entry}`)}</span>
              {entry === mode ? <span className="lfa-check">{CHECK}</span> : null}
            </button>
          ))}
        </div>
      </Popover>
      {error ? <span className="lfa-error"><ErrorNotice compact error={error} op="composer.approval" session={sessionId} /></span> : null}
    </>
  )
}

export const APPROVAL_CSS = String.raw`
.lfa-trigger { display: flex; align-items: center; gap: 4px; height: 28px; padding: 0 4px 0 8px; border: 0; border-radius: var(--lf-r-sm); background: transparent; color: var(--lf-fg2); font: var(--dsw-font-xs-strong-13, 500 13px/20px system-ui); white-space: nowrap; cursor: pointer; transition: background var(--lf-fast) var(--lf-ease), color var(--lf-fast) var(--lf-ease); }
.lfa-trigger:hover, .lfa-trigger[aria-expanded="true"] { background: var(--lf-hover); color: var(--lf-fg); }
.lfa-icon, .lfa-chevron { display: inline-flex; flex: none; }
.lfa-icon svg { width: 14px; height: 14px; }
.lfa-chevron { color: var(--lf-fg4); transition: transform var(--lf-base) var(--lf-ease); }
.lfa-chevron svg { width: 14px; height: 14px; }
.lfa-trigger[aria-expanded="true"] .lfa-chevron { transform: rotate(180deg); }
.lf-pop.lfa-menu { min-width: 144px; padding: 4px; border-radius: var(--lf-r-lg); }
.lfa-item { display: flex; align-items: center; gap: 8px; width: 100%; height: 34px; padding: 6px 8px; border: 0; border-radius: var(--lf-r-md); background: none; color: var(--lf-fg); font: var(--dsw-font-xs-13, 400 13px/20px system-ui); text-align: left; cursor: pointer; transition: background var(--lf-fast) var(--lf-ease); }
.lfa-item:hover, .lfa-item:focus-visible { background: var(--lf-hover); outline: none; }
.lfa-item-icon { display: inline-flex; flex: none; color: var(--dsw-alias-menu-icon, var(--lf-fg)); }
.lfa-item-icon svg, .lfa-check svg { width: 14px; height: 14px; }
.lfa-item-label { flex: 1; white-space: nowrap; }
.lfa-check { display: inline-flex; flex: none; margin-left: 8px; color: var(--lf-fg); }
.lfa-error { position: absolute; bottom: 40px; left: 8px; z-index: 1; }
`
