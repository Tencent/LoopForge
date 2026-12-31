export const inject = ["tools"];

export function apply(ctx, config) {
  const mainBotOnly = new Set(config.subagentBlockedTools);
  ctx.tools.guard(({ name, agent }) => {
    if (!mainBotOnly.has(name)) return;
    // The Harness supplies the executing agent to the tool pipeline. The
    // session header preserves child identity across presets and resumes.
    const session = agent?.session?.header;
    if (!session || session.origin === "subagent" || session.delegationDepth > 0) {
      return "Only Main Bot can use this tool. Report the requested action to Main Bot.";
    }
  });
}
