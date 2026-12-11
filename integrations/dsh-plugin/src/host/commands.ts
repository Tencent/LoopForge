// DSH commands that act on DSH's own agent loop mean nothing to a LoopForge
// conversation. In the LoopForge folder they are shadowed per agent and point
// to what LoopForge offers instead; DSH's own commands elsewhere are untouched.

import { msg } from './i18n.js'

interface Shadow { name: 'goal' | 'plan' | 'compact' | 'permission'; description: () => string; text: () => string }

export const LOOPFORGE_COMMAND_SHADOWS: Shadow[] = (['goal', 'plan', 'compact', 'permission'] as const).map(name => ({
  name,
  description: () => msg(`command.${name}.description`),
  text: () => msg(`command.${name}.text`),
}))

/** Registers the shadows on one LoopForge agent's own context. */
export function shadowCommands(commands: { register(definition: unknown): () => void }) {
  for (const shadow of LOOPFORGE_COMMAND_SHADOWS) {
    commands.register({
      name: shadow.name,
      description: shadow.description(),
      // Claiming input and attachments keeps an argued call (`/goal ship it`)
      // a command here; refusing it hands the draft back to the composer.
      input: { hint: msg('command.hint'), attachments: true },
      recordInput: false,
      handler: () => ({ kind: 'error', text: shadow.text() }),
    })
  }
}
