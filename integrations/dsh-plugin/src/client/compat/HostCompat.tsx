import { LOOPFORGE_SESSION_ICON_CSS } from './WorkspaceIcon'

// The only place the plugin affects host-rendered elements. Rendered by a
// LoopForge-only slot entry, so the rules exist exactly while a LoopForge
// conversation is on screen and disappear with it. Slot wrappers are
// `display: contents`; their children are what can be hidden.
//
// Hidden in LoopForge conversations, because LoopForge provides or ignores them:
// - DSH's model and access-mode controls (replaced by the LoopForge model button)
// - the mode button on the new-conversation page (the LoopForge project takes its seat) and the mode label in the header (the folder is the mode)
// - "open in file manager" (the LoopForge folder is an empty directory)
// - answer feedback and "branch into a new conversation" (they act on DSH's copy only)
export const HOST_RULES: { slot: string; selector: string }[] = [
  { slot: 'conversation.input.model', selector: '[data-slot="conversation.input.model"]>*' },
  { slot: 'conversation.input.permission', selector: '[data-slot="conversation.input.permission"]>*:not(.lf)' },
  { slot: 'conversation.hero.agentPreset', selector: '[data-slot="conversation.hero.agentPreset"]>*:not(.lf)' },
  // The agent-preset label ("标准模式") beside the title: the folder is the mode.
  { slot: 'conversation.session.header.actions', selector: '[data-slot="conversation.session.header.actions"]>span[class$="_label"]:not(.lf)' },
  { slot: 'conversation.session.header.utilities', selector: '[data-slot="conversation.session.header.utilities"]>:has([class*="_split"])' },
  { slot: 'conversation.chat.assistant-actions', selector: '[data-slot="conversation.chat.assistant-actions"]>*' },
  { slot: 'conversation.chat.assistant-actions', selector: '[data-slot="conversation.chat.assistant-actions"]~button' },
]

// The new-conversation options list sits right after the workspace (where the
// hidden mode button was) instead of being pushed to the far right.
const HERO_OPTIONS = '[class*="_heroOptions"]:has(> [data-slot="conversation.hero.options"] .lf) { margin-left: 0 !important; }'

// Files attached to a message: the same height and corners as the image tiles
// beside them, as wide as the name needs, with the type glyph on a tinted tile.
const FILE = '[data-message-attachments] > [class*="_fileCard"]'
const ATTACHMENTS = `
${FILE} { flex: 0 1 auto !important; width: auto !important; min-width: 168px; max-width: 280px; min-height: 64px; padding: 10px 14px 10px 10px !important; gap: 10px !important; border-radius: var(--dsw-radius-xl) !important; border: .5px solid var(--dsw-alias-border-l2) !important; background: var(--dsw-alias-bg-layer-1, transparent) !important; transition: border-color 120ms ease, box-shadow 180ms ease; }
${FILE}:hover { border-color: var(--dsw-alias-border-l3) !important; box-shadow: 0 2px 10px color-mix(in srgb, var(--dsw-alias-label-primary) 6%, transparent); }
${FILE} [class*="_fileIcon"] { width: 44px !important; height: 44px !important; padding: 11px; box-sizing: border-box; border-radius: var(--dsw-radius-lg); background: color-mix(in srgb, var(--dsw-alias-state-business-primary) 10%, transparent); color: var(--dsw-alias-state-business-primary); }
${FILE} [class*="_fileName"] { font-size: 13px !important; line-height: 20px !important; }
${FILE} [class*="_fileMeta"] { font-size: 11.5px !important; line-height: 16px !important; letter-spacing: .02em; }
`

// DSH's own `@` source offers DSH sessions and local files, which LoopForge
// cannot use; DSH has no per-session switch for it, so its rows, their section
// headings and its loading rows are hidden. The LoopForge source always answers
// a typed query with at least one row and settles first, so the keyboard
// highlight starts on a visible row; a hidden row reached by arrowing down is
// still refused when the message is sent. A drill into a LoopForge kind (`@角色/`)
// also reads to DSH as a folder, and it adds a "工作区 › 角色" breadcrumb row
// after the LoopForge one; breadcrumb rows carry no source, but the LoopForge
// source is ordered first, so every row after the first is DSH's.
const DSH_REFERENCES = `
[data-trigger-menu] [id^="dsh-slash-option-reference-"],
[data-trigger-menu] [class*="_sectionTitle"]:has(+ [id^="dsh-slash-option-reference-"]),
[data-trigger-menu] [data-source="reference"],
[data-trigger-menu] > nav ~ nav { display: none !important; }
`

// `/` commands LoopForge does not use: the four DSH loop commands the Host
// shadows (registered without a built-in face, so they are the icon-less
// command rows), DSH's model picker (the LoopForge model button replaces it)
// and DSH's feedback (it reports on DSH's copy). Rows carry no command name,
// so the last two are told apart by their glyphs. File and Export stay. The
// group heading of a typed query goes too; the LoopForge `/` source answers a
// query that only hidden commands match, so the menu is never an empty box.
const COMMAND = '[data-trigger-menu] [id^="dsh-slash-option-command-"]'
const UNUSED_COMMANDS = `
${COMMAND}:not(:has([class*="_itemIcon"])),
${COMMAND}:has([class*="_itemIcon"] path[d^="M7.8667 0.349609"]),
${COMMAND}:has([class*="_itemIcon"] path[d^="M4.74024 9.11029"]),
[data-trigger-menu] [data-source="command"] { display: none !important; }
`

// DSH's own 轨迹 (its system prompt and tools, which LoopForge never receives)
// gives way to the LoopForge one, the last tab: the tab before it, unless that
// is the first, and its content if it was left open.
const TRAJECTORY = `
[data-slot="conversation.session.header"] [role="tablist"] > [role="tab"]:nth-last-child(2):not(:first-child),
[class*="_viewArea"] > [data-slot="conversation.view"] > :not(.lf):not(:has([data-slot="conversation.chat.flow"])) { display: none !important; }
`

// The right sidebar's 开始 page offers DSH's workspace files and a terminal in
// the conversation's folder; the LoopForge folder is an empty directory and
// LoopForge runs nothing there, so only the LoopForge entry stays.
const GUIDE = `
[data-sidebar-right-guide] > :has([data-sidebar-right-guide-entry="files"]),
[data-sidebar-right-guide] > :has([data-sidebar-right-guide-entry="terminal"]) { display: none !important; }
`

const CSS = `${HOST_RULES.map(rule => rule.selector).join(',\n')} { display: none !important; }\n${HERO_OPTIONS}\n${ATTACHMENTS}\n${DSH_REFERENCES}\n${UNUSED_COMMANDS}\n${TRAJECTORY}\n${GUIDE}\n${LOOPFORGE_SESSION_ICON_CSS}`

export function HostCompat() {
  return <style data-lf-compat="">{CSS}</style>
}

/** Which host slots the rules expect but the page does not have (reported in diagnostics). */
export function missingHostSlots(): string[] {
  const slots = new Set(HOST_RULES.map(rule => rule.slot))
  return [...slots].filter(slot => !document.querySelector(`[data-slot="${slot}"]`))
}
