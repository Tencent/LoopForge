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

const CSS = `${HOST_RULES.map(rule => rule.selector).join(',\n')} { display: none !important; }\n${HERO_OPTIONS}\n${LOOPFORGE_SESSION_ICON_CSS}`

export function HostCompat() {
  return <style data-lf-compat="">{CSS}</style>
}

/** Which host slots the rules expect but the page does not have (reported in diagnostics). */
export function missingHostSlots(): string[] {
  const slots = new Set(HOST_RULES.map(rule => rule.slot))
  return [...slots].filter(slot => !document.querySelector(`[data-slot="${slot}"]`))
}
