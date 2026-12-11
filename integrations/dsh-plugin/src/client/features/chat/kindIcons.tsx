import type { SVGProps } from 'react'

// The LoopForge chat's own mention glyphs (chatbot harness-icon-definitions:
// user, skills, doc, branch, play, folder), so `@` reads the same in both.
type Props = SVGProps<SVGSVGElement> & { size?: number }

function Glyph({ size = 14, children }: { size?: number; children: React.ReactNode }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.7}
      strokeLinecap="round" strokeLinejoin="round" aria-hidden focusable="false">
      {children}
    </svg>
  )
}

const Agent = ({ size }: Props) => <Glyph size={size}><circle cx="12" cy="8" r="4" /><path d="M4 21a8 8 0 0 1 16 0" /></Glyph>
const Skill = ({ size }: Props) => <Glyph size={size}><path d="M9 4V3a2 2 0 0 1 4 0v1h5a2 2 0 0 1 2 2v4h-1a2 2 0 0 0 0 4h1v4a2 2 0 0 1-2 2h-4v-1a2 2 0 0 0-4 0v1H6a2 2 0 0 1-2-2v-4H3a2 2 0 0 1 0-4h1V6a2 2 0 0 1 2-2h3Z" /></Glyph>
const Issue = ({ size }: Props) => <Glyph size={size}><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" /><path d="M14 3v5h5" /><path d="M9 13h6" /><path d="M9 17h6" /></Glyph>
const Loop = ({ size }: Props) => <Glyph size={size}><circle cx="12" cy="19" r="2" /><circle cx="5" cy="5" r="2" /><circle cx="19" cy="5" r="2" /><path d="M12 17v-5a5 5 0 0 0-5-5H5M12 12a5 5 0 0 1 5-5h2" /></Glyph>
const Run = ({ size }: Props) => <Glyph size={size}><path d="M7 5l12 7-12 7z" /></Glyph>
const Repository = ({ size }: Props) => <Glyph size={size}><path d="M3 17V7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8" /><path d="M3 10h18v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" /></Glyph>
const Knowledge = ({ size }: Props) => <Glyph size={size}><path d="M4 5.5c2.85-.9 5.5-.6 8 1.1v13c-2.5-1.7-5.15-2-8-1.1zM20 5.5c-2.85-.9-5.5-.6-8 1.1v13c2.5-1.7 5.15-2 8-1.1z" /></Glyph>
const More = ({ size }: Props) => <Glyph size={size}><path d="M5 12h14M13 6l6 6-6 6" /></Glyph>

export const KIND_ICONS: Record<string, (props: Props) => React.ReactElement> = {
  agent: Agent, skill: Skill, issue: Issue, sop: Loop, run: Run, repository: Repository, knowledge: Knowledge, more: More,
}
