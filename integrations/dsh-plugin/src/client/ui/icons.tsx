import { useId, type SVGProps } from 'react'

// Line icons on a 16px grid, 1.5px strokes, matching the Harness icon weight.
type IconProps = SVGProps<SVGSVGElement> & { size?: number }

function Icon({ size = 16, children, className, ...rest }: IconProps & { children: React.ReactNode }) {
  return (
    <svg className={`lf-icon${className ? ` ${className}` : ''}`} width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor"
      strokeWidth={1.5} strokeLinecap="round" strokeLinejoin="round" aria-hidden focusable="false" {...rest}>
      {children}
    </svg>
  )
}

export const ChevronDown = (p: IconProps) => <Icon {...p}><path d="M4.5 6.25 8 9.75l3.5-3.5" /></Icon>
export const ChevronRight = (p: IconProps) => <Icon {...p}><path d="M6.25 4.5 9.75 8l-3.5 3.5" /></Icon>
export const Check = (p: IconProps) => <Icon {...p}><path d="m3.5 8.25 3 3 6-6.5" /></Icon>
export const Copy = (p: IconProps) => <Icon {...p}><rect x="5.25" y="5.25" width="7.5" height="7.5" rx="1.75" /><path d="M10.75 5.25v-1A1.75 1.75 0 0 0 9 2.5H4.25A1.75 1.75 0 0 0 2.5 4.25V9c0 .97.78 1.75 1.75 1.75h1" /></Icon>
export const Refresh = (p: IconProps) => <Icon {...p}><path d="M13 8a5 5 0 1 1-1.46-3.54M13 2.75v2.5h-2.5" /></Icon>
export const Cloud = (p: IconProps) => <Icon {...p}><path d="M4.75 12.25h6.5a2.75 2.75 0 0 0 .3-5.48A4 4 0 0 0 3.8 7.6a2.35 2.35 0 0 0 .95 4.65Z" /></Icon>
export const Machine = (p: IconProps) => <Icon {...p}><rect x="2.25" y="3" width="11.5" height="7.75" rx="1.5" /><path d="M5.75 13.25h4.5M8 10.75v2.5" /></Icon>
export const Project = (p: IconProps) => <Icon {...p}><path d="M2.5 5.25c0-.97.78-1.75 1.75-1.75h2.2l1.3 1.5h4c.97 0 1.75.78 1.75 1.75v4.75c0 .97-.78 1.75-1.75 1.75h-7.5c-.97 0-1.75-.78-1.75-1.75v-6.25Z" /></Icon>
export const Person = (p: IconProps) => <Icon {...p}><circle cx="8" cy="5.5" r="2.5" /><path d="M3.25 13.25a4.75 4.75 0 0 1 9.5 0" /></Icon>
export const Alert = (p: IconProps) => <Icon {...p}><circle cx="8" cy="8" r="5.75" /><path d="M8 5v3.5M8 10.9v.1" /></Icon>
export const Warn = (p: IconProps) => <Icon {...p}><path d="M7.13 2.75a1 1 0 0 1 1.74 0l5.13 9a1 1 0 0 1-.87 1.5H2.87a1 1 0 0 1-.87-1.5l5.13-9Z" /><path d="M8 6.25v3M8 11.25v.1" /></Icon>
export const Close = (p: IconProps) => <Icon {...p}><path d="m4.5 4.5 7 7m0-7-7 7" /></Icon>
export const Search = (p: IconProps) => <Icon {...p}><circle cx="7.25" cy="7.25" r="4.25" /><path d="m13 13-2.75-2.75" /></Icon>
export const External = (p: IconProps) => <Icon {...p}><path d="M9.5 2.75h3.75V6.5M13.25 2.75 7.5 8.5M11.5 9.25v3c0 .55-.45 1-1 1h-6.75c-.55 0-1-.45-1-1V5.5c0-.55.45-1 1-1h3" /></Icon>
export const Eye = (p: IconProps) => <Icon {...p}><path d="M1.75 8s2.25-4.25 6.25-4.25S14.25 8 14.25 8 12 12.25 8 12.25 1.75 8 1.75 8Z" /><circle cx="8" cy="8" r="1.75" /></Icon>
export const EyeOff = (p: IconProps) => <Icon {...p}><path d="M6.4 3.95A6 6 0 0 1 8 3.75C12 3.75 14.25 8 14.25 8a10.6 10.6 0 0 1-1.6 2.13M4.1 5.05A10.4 10.4 0 0 0 1.75 8S4 12.25 8 12.25c1.1 0 2.08-.32 2.92-.8M2.5 2.5l11 11" /></Icon>
export const Lock = (p: IconProps) => <Icon {...p}><rect x="3.25" y="7.25" width="9.5" height="6.5" rx="1.5" /><path d="M5.25 7.25V5.5a2.75 2.75 0 0 1 5.5 0v1.75" /></Icon>
export const Shield = (p: IconProps) => <Icon {...p}><path d="M8 2.25 3.25 4v3.75c0 2.9 2 4.95 4.75 6 2.75-1.05 4.75-3.1 4.75-6V4L8 2.25Z" /></Icon>
export const Box = (p: IconProps) => <Icon {...p}><path d="M8 1.75 13.75 4.75v6.5L8 14.25l-5.75-3v-6.5z" /><path d="M2.25 4.75 8 7.75l5.75-3M8 7.75v6.5" /></Icon>
export const Flow = (p: IconProps) => <Icon {...p}><rect x="1.75" y="2.25" width="4.5" height="4.5" rx="1.25" /><rect x="9.75" y="9.25" width="4.5" height="4.5" rx="1.25" /><path d="M6.25 4.5h2.5a3.25 3.25 0 0 1 3.25 3.25v1.5" /></Icon>
export const Branch = (p: IconProps) => <Icon {...p}><circle cx="4.5" cy="3.75" r="1.5" /><circle cx="4.5" cy="12.25" r="1.5" /><circle cx="11.5" cy="5.25" r="1.5" /><path d="M4.5 5.25v5.5M11.5 6.75c0 2.75-2.25 3.5-5.5 4.25" /></Icon>
export const Pulse = (p: IconProps) => <Icon {...p}><path d="M1.75 8h2.5l1.5-3.5 2.5 7 1.5-3.5h4.5" /></Icon>

export function Spinner({ size = 14 }: { size?: number }) {
  return (
    <svg className="lf-spin" width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden focusable="false">
      <circle cx="8" cy="8" r="6" stroke="currentColor" strokeOpacity=".18" strokeWidth="2" />
      <path d="M14 8a6 6 0 0 0-6-6" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
    </svg>
  )
}

/** LoopForge's own mark (web/favicon.svg): the hook and the ring. */
export function LoopForgeMark({ size = 16 }: { size?: number }) {
  const id = `lf-mark-${useId().replace(/:/gu, '')}`
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden focusable="false" className="lf-mark">
      <defs>
        <linearGradient id={id} x1="0" y1="8" x2="0" y2="58" gradientUnits="userSpaceOnUse">
          <stop offset="0" stopColor="#3b8eea" />
          <stop offset="1" stopColor="#8b5cf6" />
        </linearGradient>
      </defs>
      <g fill="none" stroke={`url(#${id})`} strokeWidth="7" strokeLinecap="round" strokeLinejoin="round">
        <path d="M10.5 27 A11.5 11.5 0 0 1 33.5 27 V45" />
        <circle cx="43.5" cy="45" r="10" />
      </g>
    </svg>
  )
}
