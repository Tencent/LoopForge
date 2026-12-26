# LoopForge for DeepSeek Harness

A DeepSeek Harness (DSH) plugin. Conversations in the **LoopForge** folder of the DSH sidebar are answered by the LoopForge platform assistant, using the CLIs and models configured in LoopForge. Each conversation's runs, artifacts, changes and pending approvals are shown in a panel beside it.

The plugin adds Host and browser parts only. It does not modify DSH or the LoopForge server.

## Install

Requires Node ≥ 22 and DSH 0.2.1-rc.2.

```bash
dsh plugin --profile web add loopforge-dsh@rc
```

From a checkout:

```bash
cd integrations/dsh-plugin
npm install
npm run build
dsh plugin --profile web add -w "$PWD"
```

Restart `dsh web`. Afterwards, browser-side changes need only a page refresh; Host-side changes need another restart.

## Connect

Open **Plugins → LoopForge** in DSH:

| Field | Stored in | Notes |
|---|---|---|
| LoopForge URL | the profile's `cordis.patch.yml` | Must start with `http(s)://`. Falls back to `LOOPFORGE_URL` when empty. |
| Access key | DSH credential store `$DSH_HOME/.credentials.yaml` (0600) | A personal `afp_…` key from LoopForge Studio → 访问密钥 (`<studio>/#access`). The page only ever shows whether a key is configured. Falls back to `LOOPFORGE_TOKEN`. |
| Execution machine | `cordis.patch.yml` | LoopForge cloud, or one of your runners. Applies to conversations created afterwards. If the machine is offline or not allowed in the project, the conversation's first message is not sent. |
| Default project, approval mode | `cordis.patch.yml` | Starting values for new conversations. Both can be changed inside a conversation. |

Saved values take effect immediately, with no restart. After each save the page tests the connection again.

## Use

- Start a conversation from the **LoopForge** folder in the sidebar.
- The model button combines four choices: CLI › model › reasoning effort › approval mode. The row above the composer shows *machine › project*.
- `@` searches LoopForge roles, skills, issues, Loops, runs and repositories. In a project conversation it also lists knowledge bases you can attach. DSH conversations, files and plugins stay in other chats' `@` menus.
- When something needs your decision (a write outside the workspace, a Loop gate, or a platform write to confirm), a reminder appears above the composer. Click **去处理** to open the right panel at **待处理**.

## When something fails

Every error the plugin shows has a **复制诊断信息** button. It copies plain text containing:

- the error code and message
- the trace id
- each LoopForge call made for the operation, with method, path template, status and duration

Access keys, cookies and conversation text are never included. The **Diagnostics** section of the plugin page lists recent failures and has **复制全部诊断信息**.

Traces are kept in Host memory only (the latest 200) and are cleared when DSH restarts.

## Uninstall

```bash
dsh plugin --profile web remove loopforge-dsh
```

To delete stored credentials as well, remove `LOOPFORGE_TOKEN` from `$DSH_HOME/.credentials.yaml` and the `loopforge-dsh` row from the profile's `cordis.patch.yml`. The empty folder `$DSH_HOME/loopforge/workspace` can also be deleted, as can `$DSH_HOME/loopforge/receipts.json`, which keeps the results of confirmed operations that have not been written back to LoopForge yet.

## Architecture

```
src/host/                    Node, loaded by DSH
  index.ts                   wiring: LLM adapter, folder routing, workspace, routes, credentials
  config.ts / token.ts       settings (volatile Config) and the access key from DSH credentials
  routing.ts                 a session belongs to LoopForge when it lives in the LoopForge workspace
  errors.ts / trace.ts       one error vocabulary; in-memory traces with redaction
  loopforge/                 the only HTTP client for LoopForge (Bearer, timeouts, SSE)
  llm/                       DSH model provider `loopforge`; one turn = one LoopForge generation
  services/                  composer, conversation panel, drafts, machines, catalog (SWR caches)
  http/routes.ts, api.ts     /api/loopforge/v1/* with one error envelope and x-lf-trace
src/client/                  browser, registered with the page's module loader
  core/                      api (trace ids), errors, resources (SWR + visibility-aware polling), locale
  ui/                        lf- controls styled with DSH theme tokens only; overlays, listbox, ErrorNotice
  features/                  settings · session (model button, machine › project) · panel · pending · chat
  compat/HostCompat.tsx      the only rules that touch host-rendered elements, present only in LoopForge conversations
```

The plugin follows the DSH plugin guide (`cordis-plugin-development`):

- it imports no DSH client package;
- it writes no DOM outside its own components, except overlays portaled to the page so DSH's transformed composer cannot trap them;
- every visible string goes through the locale service;
- every registration is owned by a Cordis effect.

Panel tabs, pending kinds and settings sections are registries in `LfCore`, so a new tab or a new kind of pending item is one registration away.

Interface contracts are in the hand-off package (`LoopForge-接口契约-v1.1`). Known LoopForge-side issues are tracked in [Tencent/LoopForge#2032](https://github.com/Tencent/LoopForge/issues/2032).

## Develop

```bash
npm run build      # dist/host.js, dist/client.js (+ dist/internal.js for tests)
npm run typecheck
npm test           # Host tests against a fake LoopForge
```
