// The shell executor accepts a trusted, per-command environment after
// Harness filters inherited variables. Only send the current project's bindings.
export const inject = ['shell'];

export function apply(ctx) {
  const keys = process.env.AGENTFLOW_PROJECT_CREDENTIAL_ENV_KEYS;
  if (!keys) return;

  const env = Object.fromEntries(
    keys.split(',')
      .filter(key => Object.hasOwn(process.env, key))
      .map(key => [key, process.env[key]]),
  );
  const shell = ctx.shell;
  const execute = shell.execute;
  shell.execute = function (spec) {
    return execute.call(this, { ...spec, env: { ...env, ...spec.env } });
  };
  ctx.on('dispose', () => { shell.execute = execute; });
}
