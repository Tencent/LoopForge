import { useEffect, useMemo, useRef, useState } from 'react'
import { request } from '../../core/api'
import { toLfError, type LfError } from '../../core/errors'
import { ErrorNotice } from '../../ui/ErrorNotice'
import { Check, ChevronDown, ChevronRight, Search } from '../../ui/icons'
import { Popover, usePopover } from '../../ui/overlay'
import { useLf } from '../../ui/root'
import { BrandMark, engineLogo, modelBrand } from '../session/brand'
import { DEFAULT_MODEL, useComposer, useModelSelection, type ComposerState, type Model } from '../session/hooks'

const EFFORT_KEYS = ['low', 'medium', 'high', 'xhigh', 'max'] as const
// The names DSH's own model button shows for reasoning effort.
const EFFORT_NAMES: Record<string, string> = { low: 'Low', medium: 'Medium', high: 'High', xhigh: 'Extra high', max: 'Max' }
const APPROVALS = ['confirm', 'assisted', 'auto'] as const

const pickEffort = (efforts: string[], wanted?: string) => (wanted && efforts.includes(wanted) ? wanted : efforts.includes('high') ? 'high' : efforts.at(-1))

/**
 * One button for everything LoopForge lets a turn choose: the CLI, its model,
 * the reasoning effort and the approval mode. CLIs sit in a rail on the left,
 * the CLI's models on the right; effort opens a second pane with a slider.
 */
export function ModelButton({ sessionId }: { sessionId: string }) {
  const { t, core } = useLf()
  const { resource, data, error } = useComposer(core, sessionId)
  const selection = useModelSelection(core, sessionId)
  const popover = usePopover()

  const models = data?.models ?? []
  const current = selection.current
  const model = models.find(entry => entry.id === current?.model)
  const effort = model?.efforts.length ? pickEffort(model.efforts, current?.reasoningEffort) : undefined

  // A LoopForge conversation starts on the person's LoopForge default model.
  const seeded = useRef(false)
  useEffect(() => {
    if (seeded.current || !selection.ready || !data?.configured || !models.length) return
    if (current && current.model !== DEFAULT_MODEL && models.some(entry => entry.id === current.model)) {
      seeded.current = true
      return
    }
    const locked = data.lockedEngine
    const preferred = models.find(entry => entry.id === data.preferred.model && (!locked || entry.engine === locked))
      ?? models.find(entry => entry.engine === locked) ?? models[0]
    seeded.current = true
    void selection.select({ model: preferred.id, reasoningEffort: pickEffort(preferred.efforts, data.preferred.effort) })
  }, [selection, data, models, current])

  if (!data && error) return <span className="lfc-native is-error"><ErrorNotice compact error={error} op="composer.read" session={sessionId} onRetry={() => resource?.refresh()} /></span>
  if (data && !data.configured) {
    return (
      <button type="button" className="lfc-native" onClick={core.openSettings} title={t('error.action.open_settings')}>
        <span className="lf-dot is-warn" /><span className="lfc-native-label">{t('composer.notConnected')}</span><ChevronDown size={14} className="lfc-native-chevron" />
      </button>
    )
  }
  if (!data) return null

  const engine = data.engines.find(entry => entry.id === model?.engine)
  const label = model?.name ?? t('composer.model')
  const effortText = effort ? EFFORT_NAMES[effort] ?? effort : ''
  // Same markup, metrics and colors as DSH's own model button; opening it shows the LoopForge picker.
  return (
    <>
      <button ref={popover.anchor} type="button" className="lfc-native" aria-haspopup="dialog" aria-expanded={popover.open && !popover.leaving}
        aria-label={t('composer.label', { engine: engine?.name ?? '', model: label, effort: effortText ? `，${t('composer.effort')} ${effortText}` : '' })}
        title={effortText ? `${label} · ${effortText}` : label}
        onClick={popover.toggle} disabled={selection.busy && !popover.open}>
        <span className="lfc-native-label">{label}</span>
        {effortText ? <span className="lfc-native-effort">{effortText}</span> : null}
        <ChevronDown size={14} className="lfc-native-chevron" />
      </button>
      <Popover anchor={popover.anchor} open={popover.open} leaving={popover.leaving} onClose={popover.close} placement="top-end" label={t('composer.model')} className="lfc-pop">
        <Picker data={data} sessionId={sessionId} current={current} onSelect={next => selection.select(next)} onDone={() => popover.close()}
          onApproval={mode => setApproval(resource, sessionId, mode)} />
      </Popover>
    </>
  )
}

async function setApproval(resource: ReturnType<typeof useComposer>['resource'], sessionId: string, mode: string): Promise<LfError | undefined> {
  const previous = resource?.get().data
  resource?.update(state => (state ? { ...state, approvalMode: mode as ComposerState['approvalMode'] } : state))
  try {
    await request('/composer/approval', { body: { session: sessionId, mode }, op: 'composer.approval' })
    return undefined
  } catch (error) {
    resource?.update(() => previous)
    return toLfError(error, 'composer.approval')
  }
}

function Picker({ data, sessionId, current, onSelect, onDone, onApproval }: {
  data: ComposerState
  sessionId: string
  current: { model: string; reasoningEffort?: string } | null
  onSelect: (selection: { model: string; reasoningEffort?: string }) => Promise<void>
  onDone: () => void
  onApproval: (mode: string) => Promise<LfError | undefined>
}) {
  const { t } = useLf()
  const currentModel = data.models.find(entry => entry.id === current?.model)
  const [engineId, setEngineId] = useState(currentModel?.engine ?? data.lockedEngine ?? data.engines.find(e => e.configured)?.id ?? '')
  const [query, setQuery] = useState('')
  const [pane, setPane] = useState<'models' | 'effort'>('models')
  const [error, setError] = useState<LfError>()
  const search = useRef<HTMLInputElement>(null)
  useEffect(() => { if (pane === 'models') search.current?.focus() }, [pane, engineId])

  const engines = data.engines.filter(engine => data.models.some(model => model.engine === engine.id))
  const list = useMemo(() => {
    const q = query.trim().toLowerCase()
    return data.models.filter(model => model.engine === engineId && (!q || `${model.name} ${model.id} ${model.family ?? ''}`.toLowerCase().includes(q)))
  }, [data.models, engineId, query])
  const [active, setActive] = useState(0)
  useEffect(() => setActive(Math.max(0, list.findIndex(model => model.id === current?.model))), [list, current?.model])

  const pick = (model: Model) => {
    void onSelect({ model: model.id, reasoningEffort: pickEffort(model.efforts, current?.reasoningEffort) })
    onDone()
  }

  if (pane === 'effort' && currentModel?.efforts.length) {
    return <EffortPane model={currentModel} effort={pickEffort(currentModel.efforts, current?.reasoningEffort)!} onBack={() => setPane('models')}
      onPick={reasoningEffort => void onSelect({ model: currentModel.id, reasoningEffort })} />
  }

  return (
    <div className="lfc-picker">
      <div className="lfc-body">
        <nav className="lfc-rail" aria-label="CLI">
          {engines.map(engine => {
            const locked = !!data.lockedEngine && data.lockedEngine !== engine.id
            const disabled = !engine.configured || locked
            return (
              <button key={engine.id} type="button" className={`lfc-engine${engine.id === engineId ? ' is-active' : ''}`} aria-pressed={engine.id === engineId}
                disabled={disabled} title={locked ? t('composer.locked', { engine: data.engines.find(e => e.id === data.lockedEngine)?.name ?? data.lockedEngine }) : !engine.configured ? t('composer.unconfigured') : engine.name}
                onClick={() => { setEngineId(engine.id); setQuery('') }}>
                <BrandMark name={engineLogo(engine.id)} label={engine.name} size={18} />
                <span className="lfc-engine-name">{engine.name}</span>
              </button>
            )
          })}
        </nav>
        <div className="lfc-models">
          <div className="lf-pop-search">
            <div className="lf-input-wrap">
              <input ref={search} className="lf-input" value={query} placeholder={t('composer.search')} onChange={event => setQuery(event.target.value)}
                onKeyDown={event => {
                  if (event.key === 'ArrowDown') { event.preventDefault(); setActive(index => Math.min(list.length - 1, index + 1)) }
                  if (event.key === 'ArrowUp') { event.preventDefault(); setActive(index => Math.max(0, index - 1)) }
                  if (event.key === 'Enter' && list[active]) { event.preventDefault(); pick(list[active]) }
                }} />
              <span className="lf-input-tail" style={{ color: 'var(--lf-fg4)', display: 'inline-flex', padding: '0 6px' }}><Search size={14} /></span>
            </div>
          </div>
          <div className="lf-pop-list lfc-model-list" role="listbox" aria-label={t('composer.model')}>
            {list.length === 0 ? <div className="lf-opt-empty">{t('composer.noModels')}</div> : null}
            {list.map((model, index) => (
              <div key={model.id} role="option" className="lf-opt" aria-selected={model.id === current?.model} data-active={index === active}
                onPointerMove={() => setActive(index)} onClick={() => pick(model)}>
                <BrandMark name={modelBrand(model)} label={model.name} size={16} />
                <span className="lf-opt-main"><span className="lf-opt-label">{model.name}</span>{model.family && !model.name.toLowerCase().includes(model.family.toLowerCase()) ? <span className="lf-opt-desc">{model.family}</span> : null}</span>
                <Check className="lf-opt-check" size={14} />
              </div>
            ))}
          </div>
        </div>
      </div>
      <div className="lfc-foot">
        {currentModel?.efforts.length ? (
          <button type="button" className="lfc-row" onClick={() => setPane('effort')}>
            <span className="lfc-row-label">{t('composer.effort')}</span>
            <span className="lfc-row-value">{EFFORT_NAMES[pickEffort(currentModel.efforts, current?.reasoningEffort) ?? ''] ?? ''}<ChevronRight size={12} /></span>
          </button>
        ) : null}
        <div className="lfc-approval" role="radiogroup" aria-label={t('composer.approval')}>
          <span className="lfc-row-label">{t('composer.approval')}</span>
          <div className="lfc-segment">
            {APPROVALS.map(mode => (
              <button key={mode} type="button" role="radio" aria-checked={data.approvalMode === mode} className={`lfc-segment-item${data.approvalMode === mode ? ' is-on' : ''}`}
                title={t(`approval.${mode}.desc`)} onClick={async () => setError(await onApproval(mode))}>
                {t(`approval.${mode}`)}
              </button>
            ))}
          </div>
        </div>
        {error ? <ErrorNotice compact error={error} op="composer.approval" session={sessionId} /> : null}
      </div>
    </div>
  )
}

function EffortPane({ model, effort, onPick, onBack }: { model: Model; effort: string; onPick: (effort: string) => void; onBack: () => void }) {
  const { t } = useLf()
  const efforts = model.efforts
  const max = Math.max(1, efforts.length - 1)
  const index = Math.max(0, efforts.indexOf(effort))
  const [drag, setDrag] = useState<number | null>(null)
  const position = drag ?? index
  const shown = efforts[Math.round(position)] ?? effort
  const slider = useRef<HTMLInputElement>(null)
  useEffect(() => slider.current?.focus(), [])
  const label = (value: string) => ((EFFORT_KEYS as readonly string[]).includes(value) ? EFFORT_NAMES[value] : value)
  return (
    <div className="lfc-effort" style={{ ['--lfc-ratio' as string]: position / max }}>
      <button type="button" className="lfc-back" onClick={onBack}><ChevronRight size={12} style={{ transform: 'rotate(180deg)' }} />{model.name}</button>
      <div className="lfc-effort-head">
        <span className="lfc-row-label">{t('composer.effort')}</span>
        <strong className="lfc-effort-value" aria-live="polite">{label(shown)}</strong>
      </div>
      <div className="lfc-effort-control">
        <input ref={slider} className="lfc-effort-input" type="range" min={0} max={efforts.length - 1} step={0.01} value={position}
          aria-label={t('composer.effort')} aria-valuetext={label(shown)}
          onPointerDown={() => setDrag(index)}
          onChange={event => setDrag(Number(event.target.value))}
          onPointerUp={event => { const next = Math.round(Number((event.target as HTMLInputElement).value)); setDrag(null); onPick(efforts[next]) }}
          onKeyDown={event => {
            const delta = event.key === 'ArrowRight' || event.key === 'ArrowUp' ? 1 : event.key === 'ArrowLeft' || event.key === 'ArrowDown' ? -1 : 0
            if (!delta) return
            event.preventDefault()
            const next = Math.min(efforts.length - 1, Math.max(0, index + delta))
            onPick(efforts[next])
          }} />
        <div className="lfc-effort-track" aria-hidden>
          <span className="lfc-effort-fill" />
          {efforts.map((level, step) => <span key={level} className={`lfc-effort-tick${step <= position + 0.02 ? ' is-on' : ''}`} style={{ left: `${(step / max) * 100}%` }} />)}
          <span className="lfc-effort-thumb" />
        </div>
        <div className="lfc-effort-labels" aria-hidden>
          {efforts.map((level, step) => <span key={level} style={{ left: `${(step / max) * 100}%` }} className={level === shown ? 'is-on' : ''}>{label(level)}</span>)}
        </div>
      </div>
    </div>
  )
}
