# Runner task hooks

Runner task hooks let an operator check host resources before a task command runs and clean up when the task ends. Configure them on each runner that needs them. Task hooks are available in runner 0.13.10.

**Hooks run on the host as the runner user.** They inherit the runner’s environment and can read `state.json`. Keep hook executables and their parent directories under operator control. Never execute hook code from a task checkout.

## Quick start

This example refuses a task when the filesystem containing its workspace is at least 90% full. Otherwise, it records the usage in a task event. The check runs after checkout, so it cannot prevent checkout failures.

### 1. Install the hook

Save this script as `/etc/loopforge/hooks/disk-gate` and make it executable by the runner user. It requires a POSIX shell, `df`, and `awk`.

```sh
#!/bin/sh
set -eu
export LC_ALL=C

workspace=${AGENTFLOW_TASK_WORKSPACE:?}
output=${AGENTFLOW_TASK_HOOK_OUTPUT:?}

report=$(df -P "$workspace")
used=$(printf '%s\n' "$report" | awk '
  NR == 2 && $5 ~ /^[0-9]+%$/ { print $5 + 0 }
')
[ -n "$used" ] || exit 1

if [ "$used" -ge 90 ]; then
  printf '{"decision":"refuse","reason":"workspace filesystem %s%% full"}\n' "$used" > "$output"
else
  printf '{"annotations":{"disk.used":"%s%%"}}\n' "$used" > "$output"
fi
```

The script exits successfully for both policy decisions. A failure to measure disk usage returns a nonzero exit code and fails the task.

### 2. Test the script before enabling it

Run this check as the runner user. It exercises the script against the current filesystem without starting a task.

```sh
(
  set -eu
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  AGENTFLOW_TASK_EVENT=TaskStart \
  AGENTFLOW_TASK_WORKSPACE="$PWD" \
  AGENTFLOW_TASK_HOOK_OUTPUT="$tmp/response.json" \
    /etc/loopforge/hooks/disk-gate
  cat "$tmp/response.json"
)
```

At 71% usage, expect `{"annotations":{"disk.used":"71%"}}`. At 90%, expect `{"decision":"refuse","reason":"workspace filesystem 90% full"}`.

### 3. Enable the hook

Place `task-hooks.json` beside the runner’s `state.json`: by default `~/.agentflow-runner/task-hooks.json`. A runner started with `--state` or `AGENTFLOW_RUNNER_STATE_PATH` reads it from that state file’s directory. If the file already exists, add the entry to its `TaskStart` array and preserve the other hooks.

```json
{
  "TaskStart": [
    {"command": ["/etc/loopforge/hooks/disk-gate"], "timeoutSec": 5}
  ]
}
```

**A configuration error fails every task on this runner.** Before installing the file, check all four requirements.

- The runner must be able to read the file. Neither the group nor other users may have write permission. Mode `0600` works when the runner user owns the file.
- Each `command` is an argument array. Its first element must be an absolute path to the executable.
- If supplied, `timeoutSec` must be zero or greater. Omit it to use the 30-second default.
- The file holds only `TaskStart` and `TaskEnd`, and each hook only `command` and `timeoutSec`. Any other field is an error.

The runner rereads the configuration for each task. To avoid exposing a partial edit, prepare a replacement file in the same directory, set its permissions, then rename it into place. The next task picks up the change without a restart.

Run a test task and check its events for `disk.used` or its log for the refusal reason. To roll back, restore the previous configuration. Removing the file disables all hooks for subsequent tasks.

## Execution order and failures

Hooks for each event run in the order listed in the configuration.

| Event | When it runs | If the hook fails |
| --- | --- | --- |
| `TaskStart` | After checkout, before the task command | A nonzero exit, timeout, or invalid response fails the task before the command runs. |
| `TaskEnd` | After the task command, or after a start hook stops the task. Each end hook runs once per task, including after refusal, cancellation, lease loss, or shutdown. | The runner logs `task hook TaskEnd[i] ignored: …` and preserves the task outcome. |

A refusal skips the remaining start hooks and the task command. It fails the task without requeuing it. A start hook can wait for a resource within its timeout while the runner renews the lease. A start hook's `timeoutSec` has no upper bound.

All end hooks still run after a refusal. If one start hook reserves a device and a later hook refuses the task, cleanup can release the device. If refusal occurs before reservation, the same cleanup code still runs. Check ownership against `AGENTFLOW_TASK_ID` before releasing a resource, and handle missing reservations gracefully.

End hooks need a running runner process. A runner that is killed, or a host that loses power, runs none, and a reservation outlives its task. A start hook that reserves a resource should reclaim any reservation whose task no longer runs.

Each end hook has a 30-second ceiling. A smaller `timeoutSec` shortens the timeout. Larger values have no effect. On timeout or platform cancellation, the runner terminates the hook’s process group. A descendant that starts a separate session with `setsid()` can survive.

## Hook environment

Hooks start in a temporary working directory. Use the workspace variable to locate the checkout.

| Variable | Meaning |
| --- | --- |
| `AGENTFLOW_TASK_EVENT` | `TaskStart` or `TaskEnd` |
| `AGENTFLOW_RUN_ID`, `AGENTFLOW_NODE_ID`, `AGENTFLOW_TASK_ID`, `AGENTFLOW_AGENT_ID` | The same IDs supplied to task commands. An inapplicable ID is an empty string. |
| `AGENTFLOW_TASK_WORKSPACE` | Workspace path on the runner |
| `AGENTFLOW_TASK_PROVIDER` | Agent provider, or `terminal` for command tasks |
| `AGENTFLOW_TASK_SANDBOX` | Sandbox driver, such as `local` or `bwrap` |
| `AGENTFLOW_TASK_KIND` | `agent` for an agent session, `script` for a script node, `command` for a bare terminal command such as a verification gate |
| `AGENTFLOW_TASK_HOOK_OUTPUT` | Path where this hook can write its JSON response |
| `AGENTFLOW_TASK_STATUS` | End only. One of `success`, `failed`, `refused`, `canceled`, `lease_lost`, or `shutdown`. |
| `AGENTFLOW_TASK_EXIT_CODE` | End only. Use the status to determine the outcome. A refused task can report exit code zero even though its command never ran. |

Task identity variables are available to task commands even when hooks are disabled. Runner-provided IDs override inherited, profile, telemetry, and command values.

## Response format

The runner discards stdout and stderr from every hook. Write at most one JSON object to the path in `AGENTFLOW_TASK_HOOK_OUTPUT`. The complete file, including whitespace, must fit within 64 KiB.

A successful start hook allows execution to proceed if it creates no file, leaves it empty, or returns a valid response without `decision`. To supply a variable and record an annotation, write a response like this one.

```json
{"env":{"ANDROID_SERIAL":"R5CT21ABCDE"},"annotations":{"disk.used":"71%"}}
```

| Field | Event | Behavior and limits |
| --- | --- | --- |
| `decision`, `reason` | Start | Set `decision` to `"refuse"` to block the command; `"allow"` and an omitted `decision` let it run. The logged reason is one printable line of up to 256 bytes. |
| `env` | Start | Up to 16 entries. Each value may contain up to 4,096 bytes and no NUL byte. |
| `annotations` | Both | Up to 16 entries recorded in task events. Each key matches `^[a-z0-9][a-z0-9_.-]{0,63}$`, so `disk.used` works and `Disk Used` does not. Each value is one printable line of up to 256 bytes. |

A response that breaks any of these rules, or holds a field the table does not list, is invalid: a start hook’s invalid response fails the task. An end hook’s `decision` and `env` are ignored.

Hook responses cannot change the prompt, command arguments, or sandbox. An end hook cannot change the task result.

### Environment variables and redaction

**Reserved names invalidate the entire start response.** The runner applies `ValidateProjectCredentialVariable` to each key. Examples of prohibited names include `AGENTFLOW_RUN_ID`, `ANTHROPIC_API_KEY`, `https_proxy`, `LD_PRELOAD`, `PATH`, and `HOME`.

**An existing valid name keeps its value.** Both execution paths compare names case-insensitively. Sandboxed commands check the command environment, project credentials, and sandbox profile. Host commands also check the environment inherited by the runner.

The runner masks all injected values in task output, results, events, and refusal reasons. Short values can obscure unrelated text. For example, injecting `LAB_HOLD=1` turns `run-1` into `run-[redacted]`. Keep sensitive values out of annotations and reasons. The Docker driver uses the project credential layer and passes only variable names in Docker arguments (`-e NAME`).

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Every task fails with `task hooks: …` | Restore a known-good configuration. Check readability, JSON structure, write permissions, executable paths, and timeout values. |
| The log says `is writable by group or others` | Remove group and other write permissions from `task-hooks.json`. |
| The hook prints JSON but the task runs anyway | Write the response to `"$AGENTFLOW_TASK_HOOK_OUTPUT"`. The runner discards printed output. |
| A variable is missing or unchanged | Check for an existing name with different casing. For host commands, inspect the runner’s inherited variable names without logging values. |
| A cleanup hook failed but the task succeeded | Look for `task hook TaskEnd[i] ignored: …` in the runner log and check whether the resource still needs to be released. |
