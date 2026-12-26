import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { Check, ChevronDown, Search } from './icons'
import { Popover, usePopover } from './overlay'

export interface Option<V extends string = string> {
  value: V
  label: string
  description?: string
  meta?: ReactNode
  icon?: ReactNode
  disabled?: boolean
  group?: string
}

/** Keyboard-complete listbox: arrows, Home/End, type-ahead, Enter/Space, Escape; focus returns to the trigger. */
export function Select<V extends string>({ value, options, onChange, disabled, placeholder, searchable, searchPlaceholder, emptyText, label, renderValue, id }: {
  value: V | undefined
  options: Option<V>[]
  onChange: (value: V) => void
  disabled?: boolean
  placeholder?: string
  searchable?: boolean
  searchPlaceholder?: string
  emptyText?: string
  label: string
  renderValue?: (option: Option<V> | undefined) => ReactNode
  id?: string
}) {
  const popover = usePopover()
  const selected = options.find(option => option.value === value)
  return (
    <>
      <button
        id={id}
        ref={popover.anchor}
        type="button"
        className="lf-select"
        aria-haspopup="listbox"
        aria-expanded={popover.open && !popover.leaving}
        aria-label={`${label}${selected ? `：${selected.label}` : ''}`}
        disabled={disabled}
        onClick={popover.toggle}
        onKeyDown={event => {
          if (!popover.open && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
            event.preventDefault()
            popover.setOpen(true)
          }
        }}
      >
        <span className="lf-select-value">
          {renderValue ? renderValue(selected) : selected ? <>{selected.icon}<span>{selected.label}</span>{selected.meta ? <span className="lf-select-meta">{selected.meta}</span> : null}</> : <span style={{ color: 'var(--lf-fg4)' }}>{placeholder}</span>}
        </span>
        <ChevronDown className="lf-chevron" />
      </button>
      <Popover anchor={popover.anchor} open={popover.open} leaving={popover.leaving} onClose={popover.close} minWidth="anchor" label={label}>
        <Listbox
          options={options}
          value={value}
          searchable={searchable}
          searchPlaceholder={searchPlaceholder}
          emptyText={emptyText}
          label={label}
          onPick={next => {
            onChange(next)
            popover.close()
          }}
        />
      </Popover>
    </>
  )
}

export function Listbox<V extends string>({ options, value, onPick, searchable, searchPlaceholder, emptyText, label }: {
  options: Option<V>[]
  value: V | undefined
  onPick: (value: V) => void
  searchable?: boolean
  searchPlaceholder?: string
  emptyText?: string
  label: string
}) {
  const listId = useId()
  const [query, setQuery] = useState('')
  const visible = useMemo(() => {
    const q = query.trim().toLowerCase()
    return q ? options.filter(option => `${option.label} ${option.description ?? ''} ${option.value}`.toLowerCase().includes(q)) : options
  }, [options, query])
  const enabled = visible.filter(option => !option.disabled)
  const [active, setActive] = useState<V | undefined>(() => (value && options.some(o => o.value === value && !o.disabled) ? value : options.find(o => !o.disabled)?.value))
  const list = useRef<HTMLDivElement>(null)
  const search = useRef<HTMLInputElement>(null)
  const typed = useRef({ text: '', at: 0 })

  useEffect(() => {
    if (searchable) search.current?.focus()
    else list.current?.focus()
  }, [searchable])
  useEffect(() => {
    if (!enabled.some(option => option.value === active)) setActive(enabled[0]?.value)
  }, [enabled, active])
  useEffect(() => {
    list.current?.querySelector<HTMLElement>('[data-active="true"]')?.scrollIntoView({ block: 'nearest' })
  }, [active])

  const move = (delta: number) => {
    if (!enabled.length) return
    const index = enabled.findIndex(option => option.value === active)
    setActive(enabled[(index + delta + enabled.length) % enabled.length].value)
  }
  const onKeyDown = (event: React.KeyboardEvent) => {
    switch (event.key) {
      case 'ArrowDown': event.preventDefault(); move(1); break
      case 'ArrowUp': event.preventDefault(); move(-1); break
      case 'Home': event.preventDefault(); setActive(enabled[0]?.value); break
      case 'End': event.preventDefault(); setActive(enabled.at(-1)?.value); break
      case 'Enter':
      case ' ':
        if (event.key === ' ' && searchable) return
        event.preventDefault()
        if (active) onPick(active)
        break
      default:
        if (!searchable && event.key.length === 1) {
          const now = Date.now()
          typed.current = { text: now - typed.current.at < 600 ? typed.current.text + event.key : event.key, at: now }
          const hit = enabled.find(option => option.label.toLowerCase().startsWith(typed.current.text.toLowerCase()))
          if (hit) setActive(hit.value)
        }
    }
  }

  let lastGroup: string | undefined
  return (
    <div onKeyDown={onKeyDown}>
      {searchable ? (
        <div className="lf-pop-search">
          <div className="lf-input-wrap">
            <input ref={search} className="lf-input" value={query} onChange={event => setQuery(event.target.value)} placeholder={searchPlaceholder}
              aria-controls={listId} aria-activedescendant={active ? `${listId}-${active}` : undefined} role="combobox" aria-expanded aria-autocomplete="list" />
            <span className="lf-input-tail" style={{ color: 'var(--lf-fg4)', display: 'inline-flex', padding: '0 6px' }}><Search size={14} /></span>
          </div>
        </div>
      ) : null}
      <div ref={list} id={listId} className="lf-pop-list" role="listbox" aria-label={label} tabIndex={searchable ? -1 : 0}
        aria-activedescendant={active ? `${listId}-${active}` : undefined}>
        {visible.length === 0 ? <div className="lf-opt-empty">{emptyText}</div> : null}
        {visible.map(option => {
          const header = option.group && option.group !== lastGroup ? <div className="lf-pop-group" key={`g-${option.group}`}>{option.group}</div> : null
          lastGroup = option.group
          return [
            header,
            <div
              key={option.value}
              id={`${listId}-${option.value}`}
              role="option"
              className="lf-opt"
              aria-selected={option.value === value}
              aria-disabled={option.disabled || undefined}
              data-active={option.value === active}
              onPointerMove={() => !option.disabled && setActive(option.value)}
              onClick={() => !option.disabled && onPick(option.value)}
            >
              {option.icon}
              <span className="lf-opt-main">
                <span className="lf-opt-label">{option.label}</span>
                {option.description ? <span className="lf-opt-desc">{option.description}</span> : null}
              </span>
              {option.meta ? <span className="lf-opt-meta">{option.meta}</span> : null}
              <Check className="lf-opt-check" size={14} />
            </div>,
          ]
        })}
      </div>
    </div>
  )
}
