// DSH commands that act on DSH's own agent loop mean nothing to a LoopForge
// conversation. In the LoopForge folder they are shadowed per agent and point
// to what LoopForge offers instead; DSH's own commands elsewhere are untouched.

interface Shadow { name: string; description: string; text: string }

export const LOOPFORGE_COMMAND_SHADOWS: Shadow[] = [
  {
    name: 'goal',
    description: 'LoopForge 会话不使用：长期任务交给 LOOP',
    text: 'LoopForge 会话不支持 /goal。长期、多步的任务请交给 LOOP：在 @ 菜单的 LOOP 里选一个，或者让助手为你起草并启动一次运行。',
  },
  {
    name: 'plan',
    description: 'LoopForge 会话不使用：写操作都会先起草等你确认',
    text: 'LoopForge 会话不使用 DSH 的计划模式。LoopForge 助手的平台写操作都会先起草，在输入框上方或右侧「待处理」里确认后才执行。',
  },
  {
    name: 'compact',
    description: 'LoopForge 会话不使用：上下文由 LoopForge 管理',
    text: 'LoopForge 会话的上下文由 LoopForge 保存和管理，DSH 的压缩不会作用到它，所以这里不提供 /compact。',
  },
  {
    name: 'permission',
    description: 'LoopForge 会话不使用：在输入框左下角切换审批方式',
    text: 'LoopForge 会话的权限由 LoopForge 的审批方式决定：在输入框左下角切换「请求批准 / 帮我批准 / 完全权限」。',
  },
]

/** Registers the shadows on one LoopForge agent's own context. */
export function shadowCommands(commands: { register(definition: unknown): () => void }) {
  for (const shadow of LOOPFORGE_COMMAND_SHADOWS) {
    commands.register({
      name: shadow.name,
      description: shadow.description,
      // Claiming input and attachments keeps an argued call (`/goal ship it`)
      // a command here; refusing it hands the draft back to the composer.
      input: { hint: '（LoopForge 会话不可用）', attachments: true },
      recordInput: false,
      handler: () => ({ kind: 'error', text: shadow.text }),
    })
  }
}
