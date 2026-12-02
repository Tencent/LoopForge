# Grok ACP workspace and terminal — rollout gate

Status: **opt-in candidate**. Default execution remains text-only. The
candidate adds a typed, owner-only conversation transport into a stopped LOOP
workspace; it is not general autonomous Grok workflow-node execution and has
not been deployed or verified on main.

## Verified release and account

- The installed unified Grok 2.0.6 (945b2101f8a1, public 1.0.97) supported
  OAuth text chat and ACP negotiation but did not delegate filesystem or
  terminal operations. A negative probe demonstrated native file access in a
  disposable cwd. Do not use that build for ACP workspace dispatch.
- Separately downloaded public Linux x86-64 Grok Build **1.0.98**
  (11c359439e88), size 210447232 bytes, SHA-256
  `60e9ae9afbe0f06ed154877593a31a26460b6bc61374ebab1ec1009261c5b0aa`.
  The owner separately authorized its dedicated private OAuth profile.
  No unified binary was replaced; no OAuth data was copied or extracted.
- The public release honors delegated fs read/write and terminal methods
  with strict sandbox mode and the fixed allow/deny tool set. A real positive
  probe exercised read, write, permission allow-once, create/wait/output/release.
  A real negative probe denied RPCs with a random native-cwd sentinel and
  verified no native read/write fallback. This is evidence for this exact
  pinned release, not a compatibility promise for later versions.
- The CLI flag for system prompt files was ignored in ACP stdio. Use
  `_meta.systemPromptOverride` on session/new and session/load; the live
  test verifies fresh policy behavior and distinct resumed system-role
  journal metadata.

## Supported scope and activation

The control plane must authorize a private conversation owned by the personal
Runner's user, locally authenticated Grok, a writable project, and a stopped
or ended top-level LOOP in its original shared native workspace. The API
takes the existing workspace lease and uses the frozen run envelope;
no caller-supplied filesystem path, binary, OAuth state or generic argv.
There is no project credential or MCP forwarding. Docker, custom environment,
privileged/resource-limited or network-disabled profiles, borrowed checkouts,
active LOOPs and unsupported platforms are refused.

The Runner reports the distinct `grok_acp_workspace` capability only with:

- An existing compatible Grok text runtime and explicit local paths
  `LOOPFORGE_GROK_ACP_BIN` and `LOOPFORGE_GROK_ACP_PROFILE` pointing to
  the separately pinned, owner-executable read-only binary (mode 0500) and its
  canonical owner-private authorized profile, distinct from the unified and
  text OAuth homes.
- Linux amd64, a non-root Runner, fixed bwrap/prlimit/systemd tools, and
  cgroup v2 user app.slice prerequisites.
- `-reuse-run-sandbox=false` and `AGENTFLOW_BROWSER=off`.
  These prevent sibling persistent sandboxes/browser tasks from sharing the
  workspace. Existing browsers or terminals must be closed before ACP.

The capability is a prerequisite check, not proof of OAuth login. Actual
launch rehashes the binary and verifies scope membership. No version-only
activation, upgrade to an unverified binary, or generic host-shell fallback.

## Isolation and lifecycle

- The pinned CLI runs in a private cwd with a dedicated OAuth profile, a
  minimal environment and native strict sandbox mode. The real workspace is
  never mounted or passed to the CLI. Outer bwrap nesting was refused by
  this Runner kernel; do not disable strict mode. The launcher trusts the
  pinned local CLI and uses a separate verified systemd user scope to reap
  descendants. This is not whole-CLI filesystem isolation from the Runner UID.
- ACP filesystem broker confines paths, pins roots and inodes, checks mount
  IDs, rejects hidden files, symlinks, hardlinks, special files and stale
  edits, and bounds data. Native permission requests are cancelled except the
  exact checked Write schema with a unique allow-once option. The actual fs
  write still enforces the independent broker restrictions.
- Terminal runs in a fresh bounded sanitized snapshot (128 MiB, 8192
  entries), without network, host workspace, OAuth HOME, Git metadata,
  Docker socket, symlinks, hidden files, hardlinks, special files or known
  private-key filenames. Its bwrap+systemd cgroup enforces actual aggregate
  memory, pids, CPU and swap limits. It does not persist terminal writes,
  dependency installs or build outputs; durable changes use ACP Write.
  Arbitrary visible secret names are not detected: use trusted scoped trees.
- API and Runner namespace session IDs; resume mapping binds the canonical
  workspace device/inode and model. Switching chat mode or workspace or model starts
  a new native journal from the transcript. If checkout reclamation changes
  the inode, resume fails closed: explicitly start a new native session. Uncertain ACP execution is not
  automatically replayed.
- Outer admission and execution fences run from before file access until
  verified terminal and launcher scope teardown. A durable marker outside
  the checkout survives Runner failure: subsequent workspace/control/task
  access is rejected if cleanup is uncertain. A clean turn removes the
  marker before the success result is published. Poll/stop remain available.
  An operator may clear an abandoned marker only after verifying all
  associated ACP scopes are absent or kernel-confirmed empty; do not reset
  it just to make a task proceed.

## Verification (2026-12-02)

- Live positive Go runtime test using the authenticated, pinned CLI through
  ConversationProcessPool: broker writes a synthetic nonce, the real
  isolated terminal reads it, fresh system policy wins against the conflicting
  user marker, resume reads the file, distinct resumed system policy appears
  in the actual test journal, and cross-workspace resume is rejected.
- Live Runner typed request test: real workspace creation/edit on a synthetic
  native LOOP checkout, poll result, and lease removal. No platform user data.
- HTTP API test: frozen run envelope, typed start and poll, lease preparation,
  and rejection of text-only Runner capability (mock authenticated control
  connection). An ordinary project Grok chat can select a stopped LOOP from
  its same personal Runner; mode and workspace bind atomically. Wrong project,
  Runner, running or child LOOP are rejected. The chat hook exercises the
  selection and return to text. Shared project chat checkpoints are separated
  by ACP mode, workspace and model. The opt-in authenticated HTTP-to-Runner integration fixture executed a real
  read, write and terminal command successfully, with verified lease cleanup.
  Other live attempts were correctly denied and cancelled when the CLI requested
  an unsupported permission kind. There is no automatic replay or native
  fallback. Full deployed UI smoke, repeatability and checkpoint recovery remain
  rollout gates. Registration/heartbeat tests verify dedicated Grok chat local
  auth without enabling workflow dispatch. Offline journal/child teardown tests
  cover verified binary rejection, ownership, resume lock, mapping integrity,
  permission diagnostics, and suppression of a result on uncertain teardown.
- Race tests cover broker paths, real terminal cancellation, mount and inode
  hardening, terminal teardown poisoning and typed conversation pool.
  Regression test verifies active and quarantined Runner lease fencing,
  including across restart.

Rerun on the supported Runner with the owner-authorized test profile:

```sh
LOOPFORGE_GROK_ACP_LIVE_TEST=1 \
LOOPFORGE_GROK_ACP_TEST_BIN=/absolute/private/grok \
LOOPFORGE_GROK_ACP_TEST_PROFILE=/absolute/private/profile \
go test -p 1 ./internal/runtime ./internal/runner \
  -run '^(TestRunnerGrokWorkspaceACPRealCLI|TestGrokACPRealCLIWorkspaceLive)$' \
  -count=1 -v -timeout=3m
LOOPFORGE_ACP_TERMINAL_LIVE_TEST=1 go test -race ./internal/runtime \
  -run 'TestACPWorkspace|TestACPTerminal|TestGrokACP|TestConversationGrok' -count=1
```

## Remaining rollout gates / risk register

| Severity | Risk/limitation | Mitigation and follow-up |
| --- | --- | --- |
| High | Whole CLI host isolation is limited by nested user namespace support | Trust only the pinned verified binary and local Runner owner; maintain strict mode, private cwd/profile and no real workspace mapping. Re-evaluate a separately verified outer container before broader multi-tenant use. |
| Medium | Local same-UID modification can change an owner-writable binary/profile or workspace independently of LoopForge | Owner-private paths and pinned inode/digest; no untrusted local mutators are supported. Require trusted personal Runner administration. |
| High | Deployed API/UI and real LOOP adoption | Verify complete live UI/API-to-Runner flow on a disposable, stopped native LOOP, including cancellation and checkpoint recovery, before production rollout. Do not claim general workflow-agent support. |
| Medium | Compatibility and behavior | Linux amd64, fixed toolchain only, no browser/sandbox reuse, disposable terminal output. Document limitations in UI and retain fail-closed behavior. |
| High | Merge and delivery | Required CI, independent review, final verification on main, and branch cleanup. Do not erase unmerged unrelated branches. |
