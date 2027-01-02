import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'

// Anchored overlays. They portal to document.body: DSH 0.3's composer seat
// uses `will-change: transform`, which turns `position: fixed` into
// coordinates relative to that seat and lets the conversation clip the menu.
// The portal host carries `.lf` so theme tokens still apply.

function OverlayHost({ children }: { children: ReactNode }) {
  return createPortal(<div className="lf lf-overlay">{children}</div>, document.body)
}

type Placement = 'bottom-start' | 'bottom-end' | 'top-start' | 'top-end'
const GAP = 6
const MARGIN = 8

export function usePopover() {
  const [open, setOpen] = useState(false)
  const [leaving, setLeaving] = useState(false)
  const anchor = useRef<HTMLButtonElement>(null)
  const close = useCallback((restoreFocus = true) => {
    setLeaving(true)
    window.setTimeout(() => {
      setOpen(false)
      setLeaving(false)
      if (restoreFocus) anchor.current?.focus()
    }, 110)
  }, [])
  const toggle = useCallback(() => (open ? close() : setOpen(true)), [open, close])
  return { open, leaving, anchor, setOpen, close, toggle }
}

export function Popover({ anchor, open, leaving, onClose, placement = 'bottom-start', minWidth, children, label, className }: {
  anchor: RefObject<HTMLElement>
  open: boolean
  leaving?: boolean
  onClose: (restoreFocus?: boolean) => void
  placement?: Placement
  minWidth?: number | 'anchor'
  children: ReactNode
  label?: string
  className?: string
}) {
  const ref = useRef<HTMLDivElement>(null)
  const [style, setStyle] = useState<React.CSSProperties>({ visibility: 'hidden' })

  const place = useCallback(() => {
    const target = anchor.current
    const pop = ref.current
    if (!target || !pop) return
    const a = target.getBoundingClientRect()
    const width = Math.max(pop.offsetWidth, minWidth === 'anchor' ? a.width : minWidth ?? 0)
    const height = pop.offsetHeight
    const roomBelow = window.innerHeight - a.bottom - MARGIN
    const roomAbove = a.top - MARGIN
    const wantTop = placement.startsWith('top')
    const top = (wantTop && roomAbove >= height) || (!wantTop && roomBelow < height && roomAbove > roomBelow)
    const alignEnd = placement.endsWith('end')
    let left = alignEnd ? a.right - width : a.left
    left = Math.min(Math.max(MARGIN, left), window.innerWidth - width - MARGIN)
    setStyle({
      left,
      top: top ? Math.max(MARGIN, a.top - GAP - height) : Math.min(a.bottom + GAP, window.innerHeight - height - MARGIN),
      minWidth: minWidth === 'anchor' ? a.width : minWidth,
      ['--lf-origin' as string]: `${top ? 'bottom' : 'top'} ${alignEnd ? 'right' : 'left'}`,
      ['--lf-shift' as string]: top ? '4px' : '-4px',
    })
  }, [anchor, placement, minWidth])

  useLayoutEffect(() => {
    if (!open) return
    place()
    const observer = new ResizeObserver(place)
    if (ref.current) observer.observe(ref.current)
    window.addEventListener('resize', place)
    window.addEventListener('scroll', place, true)
    return () => {
      observer.disconnect()
      window.removeEventListener('resize', place)
      window.removeEventListener('scroll', place, true)
    }
  }, [open, place])

  useEffect(() => {
    if (!open) return
    const onPointer = (event: PointerEvent) => {
      const target = event.target as Node
      if (ref.current?.contains(target) || anchor.current?.contains(target)) return
      onClose(false)
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.stopPropagation()
        onClose(true)
      }
    }
    document.addEventListener('pointerdown', onPointer, true)
    document.addEventListener('keydown', onKey, true)
    return () => {
      document.removeEventListener('pointerdown', onPointer, true)
      document.removeEventListener('keydown', onKey, true)
    }
  }, [open, onClose, anchor])

  if (!open) return null
  return (
    <OverlayHost>
      <div ref={ref} className={`lf-pop${leaving ? ' is-leaving' : ''}${className ? ` ${className}` : ''}`} style={style} role="dialog" aria-label={label}>
        {children}
      </div>
    </OverlayHost>
  )
}

/** Shows `children` only after `delay` ms, so fast loads never flash a spinner. */
export function Delayed({ delay = 400, children }: { delay?: number; children: ReactNode }) {
  const [shown, setShown] = useState(false)
  useEffect(() => {
    const timer = window.setTimeout(() => setShown(true), delay)
    return () => window.clearTimeout(timer)
  }, [delay])
  return shown ? <>{children}</> : null
}

export function Tooltip({ text, children }: { text?: string; children: ReactNode }) {
  const host = useRef<HTMLSpanElement>(null)
  const [at, setAt] = useState<{ left: number; top: number } | undefined>()
  const timer = useRef<number>()
  const show = () => {
    if (!text) return
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => {
      const rect = host.current?.getBoundingClientRect()
      if (rect) setAt({ left: Math.min(rect.left, window.innerWidth - 290), top: rect.bottom + 6 })
    }, 350)
  }
  const hide = () => {
    window.clearTimeout(timer.current)
    setAt(undefined)
  }
  useEffect(() => () => window.clearTimeout(timer.current), [])
  return (
    <span ref={host} className="lf-tip-host" onPointerEnter={show} onPointerLeave={hide} onFocus={show} onBlur={hide}>
      {children}
      {at && text ? <OverlayHost><span className="lf-tip" role="tooltip" style={at}>{text}</span></OverlayHost> : null}
    </span>
  )
}
