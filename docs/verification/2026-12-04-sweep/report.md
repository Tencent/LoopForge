# LoopForge 全量走查 / 回归 / 实测报告（2026-12-04）

基线：`Tencent/LoopForge` main `87e0b5c`（`fix(dispatch): carry clarification agreed in a conversation into the LOOP run (#1777)`）。
测试部署：本机真实平台（MariaDB + 平台进程 + 独立 runner `sweep-local`）+ 私有仓库 `Robert0622/loopforge-sweep-20261204-1400`，真实 LLM。

![修复前](shots/03-publish-preflight.png)
![修复后](shots/after-publish-preflight.png)
![运行列表](shots/after-runs-zh.png)

## 1. 发现并修复的问题

### 问题 A：共享定时任务发布预检与实际发布不一致（#1773 回归）

**现象**：发布「共享定时任务」前的预检把某个私有角色列为「随本次发布自动共享」，
但该角色引用的私有规则没有被列出；实际发布后该规则同样被设为全局共享（`ShareAgent` 内联依赖时无提示）。
真实平台复现记录：同一角色的预检面板修复前只有 1 行「角色 · 带私有规则的角色（直接引用）」，
修复后为「角色 · 带私有规则的角色（直接引用）」+「规则 · 私有规则（来自「角色「带私有规则的角色」」）」。
私有 SOP 引用私有 agent 时同样静默共享。另外 UI 预填的 `baseVersion` 来自缓存的共享任务目录副本，
与预检检查的版本可能不同，发布偶发 409「版本已变化」。

**复现**：真实平台，`sweep-1400` 项目下建「共享预览探针」：角色「带私有规则的角色」（rule=带私有规则）。
修复前预检只列 1 条（角色），修复后列 2 条（角色 + 来自该角色的规则）。
截图：`docs/verification/2026-12-04-sweep/shots/03-publish-preflight.png`（修复前） / `docs/verification/2026-12-04-sweep/shots/after-publish-preflight.png`（修复后）。

**修复**：
- 服务端在发布事务内重新解析引用并固化清单（`internal/repo/shared_schedule_assets.go`），预检与发布共用 `prepareSharedSchedulePublish`；
- 发布请求携带的资产清单与重新解析结果不一致时返回 409 重新发布（`internal/repo/shared_schedules.go`）；
- 预检响应新增 `baseVersion`（`internal/domain/shared_schedule.go`、`internal/httpapi/shared_schedules.go`）；
- UI 用预检返回的 `baseVersion` 预填并显示 `发布 v{n+1}`，冲突后自动刷新目录（`web/app/shared-schedules.js`）。

### 问题 B：项目「自动分配」模式下 LOOP 入队后永不提升执行

**现象**：项目执行机器选择设为「自动分配」时，新 LOOP 直接入队（`project-auto:<project>`），
即使有空闲的在线执行机器，等多久也不开始，也不报错。

**复现**：`sweep-1400` 项目执行机器设为自动分配，一个在线 runner、并发 2、0 个运行中；从 Issue 触发 LOOP，运行记录一直显示「运行中 0/6」。
根因：`submitAutoAssignRun` 把**未绑定**的执行上下文写进队列（`executionPool=project-auto`、`executionMode=""`），
而提升时所用的 `ResetExecutionTarget`/计划要求候选的可执行上下文，导致 `planAutoRuns` 对所有候选都判定不兼容，永远不会被提升。

**修复**：入队前先记录候选的绑定上下文与 executorDefaults（`internal/engine/runner_auto_assign.go`），
新增测试 `TestAutoAssignQueuedRunKeepsACandidatePoolAndPromotes`（无修复时失败，修复后通过）。

## 2. 回归测试结果（修复分支）

| 套件 | 结果 |
| --- | --- |
| `go vet`（engine/repo/httpapi/domain） | 通过 |
| `go test ./internal/repo ./internal/domain` | 通过 |
| `go test ./internal/engine` | 通过；3 个失败用例在基线同样失败（环境：Chromium、外部 git、HOME 无关） |
| `go test ./internal/httpapi` | 10 个失败用例在基线同样失败（沙箱/浏览器/CLI 环境），其余全部通过 |
| `webtest`（node --test） | 609 个用例：608 通过、1 跳过 |
| `e2e/api/*`（真实平台） | 162 通过、1 跳过；runner-mode 3 例需 /tmp 可执行，改用可执行 TMPDIR 后全部通过 |
| `e2e/public/*`（Playwright，真实浏览器） | 3 通过、25 跳过、3 失败：均为测试账号/首次运行前置条件（密码账号、未配置用户）未满足，与本修复无关 |
| UI 双语全视图爬走 | zh 25 视图/76 次点击、en 25 视图/77 次点击，0 JS 错误、0 控制台错误、0 5xx |

## 3. 真实 LLM 全流程实测

私有仓库 `Robert0622/loopforge-sweep-20261204-1400`（slugkit 工具库），两个真实需求（#2 reverse/isSlug、#3 clampNumber/ensureArray），
6 节点 LOOP：需求定型(codebuddy deepseek-v4.1-flash) → 方案设计(opencode/glm-5.3-flash，本沙箱以 codebuddy deepseek-v4.1-flash 运行)
→ 开发实现(codebuddy deepseek-v4.1-flash) → 独立评审(cursor grok-4.7 high) → 测试验收(pi) → 交付汇总(codebuddy)。
结果见 `shots/after-runs-zh.png`。

实测记录（可复现的观察，非产品缺陷，均已在本报告「其他观察」说明）：

1. **问题 B 现场复现**：项目执行机器设为「自动分配」、一台在线机器并发 2、0 个运行时，从需求触发 LOOP，
   运行一直 `queued`（`project-auto:<project>`），平台日志 `planAutoRuns` 对所有候选返回不兼容；应用修复后同一操作立即提升为 `running`。
2. **评审节点在纯文本网关替身下无法真实执行**：本机没有 Cursor 订阅与 `cursor-agent` 原生账户，评审节点以
   本地网关替身（deepseek-flash，仅纯文本）代替 cursor-agent；该替身不能调用门禁 MCP 的 `submit_gate_result`，
   运行在评审节点停在 `waiting_approval`（「未调用 submit_gate_result」），属环境限制。上游 clarify/design/implement
   均以真实 LLM 完成：`implement` 节点在私有仓库工作分支上完成代码、测试与 README 修改，`npm test` 13/13 通过（节点的设计/实现输出记录在运行详情里）。
3. **失败运行的运行名额**：中途失败的运行在工作区清理完成前继续占用平台名额（`admission_state=held`），
   清理旧运行后排队运行被正常提升；排查时建议先删除已结束运行（见「其他观察」）。

## 4. 其他观察（未修改）

- 失败运行的运行名额在开启自动分配的项目里只有在工作区清理完成后才释放（`ReleaseCleanedRunAdmission`），工作区未清理或任务被删除前的失败运行会继续占住平台名额，长时间观察建议删除已结束运行。
- 处于「等待人工确认」（`waiting_approval`，恢复态 `missing_node_result`）的运行没有服务端「人工通过」出口：`Approve` 对 `missing_node_result` 恢复态直接返回「节点执行失败，请先恢复执行」，
  `Pass` 只接受 failed 节点，前端「放弃重试」会把整条 LOOP 记为失败。真实场景里（门禁未提交结果、需人工核对产物后放行）运维只能重新派发。
  建议为 `missing_node_result` + `waiting_approval` 增加「人工核对后通过」动作，或在 UI 中给出等价入口。
- 本地登录（`AGENTFLOW_LOCAL_LOGIN_USER`）只对回环地址 + 同源请求生效，与部署文档一致；实测带 `Staffname` 等身份头在未启用 `AGENTFLOW_TRUST_IDENTITY_HEADERS` 时仍是访客，未发现越权。
- 修复分支 `fix/shared-schedule-publish-preview` 的提交：`3cb85f5`；报告与截图位于 `files/loopforge-sweep-1204-1400/`。
- `e2e/api/35` 依赖 /tmp 可执行（tmpfs noexec 环境需 `TMPDIR` 指向可执行目录），属环境约束，建议在 README 中注明。
