# Implementation Record

## implement
- review fixed point: `aa4090819340dc06bfa6a8b40953980957443f3d`（平台准备的工作分支起点，`dev` 当时的 HEAD `aa40908` Merge PR #7；实现前工作区干净、HEAD 全程未动直到首次提交）
- commit:
  - 实现提交：`945d1a59ef152b9f88ea9151750b80dab321d543`（feat(fr-003): support Microsandbox in conversation and assistant sandbox preferences）
  - 审查修复提交（最终 HEAD）：`676dbc09f03b4fbc07c8066d126c8bad789e60f7`（fix(fr-003): address standards and spec review findings）
- code-review: findings 已修复（Standards 2 个 important + 2 个 nit 中已处理 2 项重复原语，其余 nit 说明如下；Spec `pass` 并补强其 3 项非阻断证据建议，详见「代码审查」章节）
- 分支: `feature/requirement-8-20261230-0754`（已推送远端并跟踪 `origin/feature/requirement-8-20261230-0754`）
- PR: https://github.com/manzusaka/LoopForge/pull/10 （OPEN，目标分支 `dev`，**未自动合并**）
- 需求身份: 平台工作项 `loop-forge-fr-003-microsandbox-conversation`（FR-003 · SPEC v0.2 精简版，2026-12-30 确认）

### 迭代过程（TDD RED → GREEN）

- **1. 领域规则与快照深拷贝原语（internal/domain，plan 1.2–1.6）**
  - 实现：`ConversationSandboxDriver` 纳入 `microsandbox`（`local` 与未知值仍 false）；`ValidateResourceLimits` 放行 `docker`/`microsandbox` 并保留历史数值下限、错误文案同步为「只有 Docker 或 Microsandbox 沙箱可以配置 CPU、内存和存储上限」；`ValidateFrozenSandbox` 拒绝 `local` 及 Microsandbox 的 `Privileged`/`ReadOnlyRootFS`（不直接调 `ValidateSandboxAssets`，保留历史快照兼容）；新增 `CloneStringMap`（评审后导出共用）/`CloneSandboxProfile` 深拷贝 `Environment`、内嵌 `Dockerfile` 指针与 `Files`；`RunnerSandbox` 改用深拷贝并复制 `spec.Dockerfile.Files`；`RunnerSandboxSpec.UnmarshalJSON` 旧 `environment.variables` 合并收紧为仅 native/seatbelt/bwrap；`ValidAssistantWorkspaceDriver` 放行 `""`/`microsandbox`/`docker`/`native`；评审后新增 `domain.NativeSandboxDriver` 供 `runner.go` 与 `runtime.NativeSandboxDriver` 复用。
  - RED → GREEN：新增 `internal/domain/conversation_microsandbox_test.go` 先运行报 `undefined: CloneSandboxProfile`（及后续 `undefined: NativeSandboxDriver`）；实现后 `GOCACHE=/tmp/agentflow-gocache go test ./internal/domain -count=1` 全量 `ok`，既有 `TestValidateFrozenSandboxKeepsHistoricalLimits`（128 MiB 历史 Docker 快照）、`TestFrozenNativeSandboxCarriesLegacyEnvironmentVariables` 通过。
- **2. 对话沙箱校验、会话接口与偏好/候选链路（internal/repo、internal/httpapi，plan 2.1–2.5）**
  - 实现：`validateConversationSandbox` 保持归属/共享权限与通用拒绝文案（不泄露私有资产名称/ID/存在性，`projectID == ""` 仍允许共享资产供个人对话 Agent 自动选型），新增 `case domain.SandboxDriverMicrosandbox` 校验 Dockerfile 非空并调用 `domain.ValidateSandboxAssets`（错误只含 ID 与规则，不回显环境变量值/文件内容），不支持驱动文案改为「对话工作区只支持 Microsandbox、Docker 或系统轻量隔离沙箱」；`session` PUT 新建分支在 `existing.ID == "" && conv.SandboxProfileID != ""` 内先判 `conv.ProjectID == ""`，于所有持久化写入前返回 HTTP 403 `{"error":"个人对话不支持手动指定沙箱，请使用 AI 助手中的沙箱偏好设置。"}`；偏好 400 中英文文案纳入 `microsandbox`；`conversationSandboxKind` 显式三分支使 Microsandbox 不被 `nativeAvailable` 过滤也不触发探测；`workspaceSandboxGuide` 增加 Microsandbox 专属中文引导；`assistant_execution.go`、`assistant_process.go`、`assistant_workspace_open.go`、`internal/runner/conversation.go` 文案同步更新。`sessionSandbox` 与 `SetAssistantSessionSandbox` 锁定机制原样保留。
  - RED → GREEN：repo 测试 RED 报 `own microsandbox rejected ... 对话工作区只支持 Docker 或 native 沙箱`；httpapi RED 报新建个人对话 docker `expected 403, got 400` 等；实现后定向全通过。既有 `assistant_workspace_resume_test.go` 与 `conversation_process_guard_test.go` 中两处旧文案断言按新需求语义更新（未跳过/弱化拒绝断言）。
- **3. 工作区与 LOOP 快照冻结、深拷贝和解冻校验（internal/engine + internal/runtime 边界测试，plan 3.1–3.4）**
  - 实现：`resolveSandbox` 对 docker 与 microsandbox 均强制要求 Dockerfile 非空；`resolvedSandboxSnapshot` 用 `CloneSandboxProfile` 并复制 `resources.Dockerfile.Files`；`sandboxResourcesFromSnapshot` 复制 `Files`；`workspaceSandboxProfile` 在 `ValidateFrozenSandbox` 后检查 microsandbox `spec.Dockerfile`（回退 `spec.Profile.Dockerfile`）内容非空，缺失报错不降级；红线审查额外发现并修复 `run_start.go`（`WorkflowRunnerPinned`）与 `run_preflight.go`（runner/本地 native 可用性检查）的「非 docker 即 native」误判，改为 `runtime.NativeSandboxDriver(profile.Driver)` 仅对 native 家族做可用性过滤/检查。底层 `createDriverSandbox`、`conversation_process.go` 驱动白名单未放宽。
  - RED → GREEN：`snapshot_deepcopy_test.go` 首轮 RED 复现 microsandbox 缺配方快照被接受、`resolvedSandboxSnapshot`/`runnerSandboxSpec` 共享 `Dockerfile.Files`；修复 helper 共享后另发现 RED：`StartConversationWorkspace` 绑定 `NativeSandboxAvailable=false` 的 Runner 时报「绑定的执行机器不支持沙箱「pin-msb」」，收窄为 `NativeSandboxDriver` 后 GREEN。新增 `internal/runtime` 测试确认 microsandbox 运行时显式报 `unsupported sandbox driver "microsandbox"`。
- **4. 前端选择器与顶栏展示（chatbot，plan 4.1–4.5）**
  - 实现：`SANDBOX_KINDS=["microsandbox","docker","native"]` 与对应标签；`sandboxDriverPresentation` 为 microsandbox 返回 `{ label: "Microsandbox", icon: "layers" }`（复用既有 Harness 图标）；`sandboxKind` 显式映射（空/docker→docker、microsandbox→microsandbox、native/seatbelt/bwrap→native、未知原样）；`conversationSandboxOptions` 过滤本项目或共享并稳定排序，首项 `{ value: "", label: "由 Agent 选择", kind: "auto" }`，分组项带 `section`、跨项目共享项（`s.shared && s.projectId && s.projectId !== project.id`）标注 `（共享）`（避免把平台默认 `generic-docker` 误标共享而保持既有测试语义），失效 `selected` 末尾追加无 `section` 的禁用项；`menuOptions` 透传 `section`/驱动 icon/`description` 驱动标签/`system`，未改 `ui.jsx`；选中 Microsandbox 渲染 `uiText` 双语静态提示。评审后按 Standards 意见将静态提示移到 `.sandbox-context` 外层包裹器 `.sandbox-picker-wrap` 内，消除 260px/200px 容器挤压与溢出问题。`ExecutionMachinePicker.jsx`、`useChat.js`、`App.jsx` 逻辑未改，顶栏继续读冻结快照。
  - RED → GREEN：新增 4 个 microsandbox 用例先失败（缺分组 section/缺静态提示/native 展示不符）→ 实现后通过；静态提示布局修正前新增断言 `hint.closest(".sandbox-context")` 非空失败（RED）→ 调整后通过（GREEN）。
- **5. 前端 AI 助手偏好（web、webtest，plan 5.1–5.2）**
  - 实现：`ASSISTANT_WORKSPACE_DRIVERS` 改为按序 `['','由 Agent 选择']`、`['microsandbox','Microsandbox']`、`['docker','Docker']`、`['native','系统轻量隔离']`，复用既有 `<select>`、提交与 `selected` 回显，默认 `""`。
  - RED → GREEN：临时还原旧三项数组验证新测试 2 fail（RED）→ 恢复四项后 2 pass（GREEN）；测试侧针对 jsdom 29 无 `HTMLFormElement` 命名字段 getter 做了仅测试内的 `form.elements.namedItem` Proxy 桥接（不改生产代码）。
- **6. 安全红线核查、回归与 PR 交付（plan 6.1–6.4）**
  - `ConversationSandboxDriver` 5 个调用点、`ResolveSandboxDriver` 行为、无 DDL/迁移、未在 `Store`/`Server` 新增违规方法、日志与错误不输出敏感值均核查通过。分支提交两个 commit 并推送，向 `dev` 发起 PR #10（未自动合并）；与最新 `origin/dev`（`0391ea9`）执行 `git merge-tree --write-tree HEAD origin/dev` 干净通过（无冲突）。`docs/spec/plan.md` 已按实际完成勾选。

### 代码审查

按 `loop-implement` 内部代码审查指引，以 `aa40908` 为 fixed point（`git diff aa40908...HEAD`、commit 列表 `945d1a59`），并行运行独立 Standards 与 Spec 子代理完成一轮审查，随后修复并复跑完整测试套件后再次提交。

## Standards

审查报告摘要（原报告见子代理结论）：
- 合规确认：未新增 `Store` 领域方法、无代码迁移/seed、handler 归属 `assistantHandlers`、图标 `layers` 已存在于 Harness 图标集、无凭据泄露。定向验证 `go test ./internal/domain -run 'Microsandbox|ConversationSandbox' -count=1` → `ok`。
- Findings 与处理：
  1. **[important] `design.md` 未同步（`AGENTS.md` 前端设计参考第 1 条）** → **已修复**：同步更新 `LoopForge/design.md` 顶栏沙箱图标说明（`layers` 图层图标表示 Microsandbox）与 AI 助手「倾向的沙箱」选项说明（Microsandbox、Docker、系统轻量隔离）。
  2. **[important] `.sandbox-static-hint` 在 `.sandbox-context`（max-width 260/200/170px）内 `flex:none; nowrap` 挤压/溢出触发按钮** → **已修复**：按 TDD 将提示移出 `.sandbox-context` 行放入外层 `.sandbox-picker-wrap` 纵向容器，允许换行与 `overflow-wrap: anywhere`，不再挤压 pill 按钮也不遮挡顶栏；测试断言 `hint.closest(".sandbox-context") == null` 通过。
  3. **[nit] `cloneStringMap` 与 engine `copyStringMap` 重复** → **已修复**：导出 `domain.CloneStringMap` 供 domain 与 engine 共用，删除 engine 重复实现（保留 `CloneSandboxProfile` 收口 `SandboxProfile` 深拷贝）。
  4. **[nit] native 三值集合在多处 switch 重复** → **已修复核心重复**：新增 `domain.NativeSandboxDriver`（domain 不反向依赖 runtime），`domain/runner.go` 使用之，`runtime.NativeSandboxDriver` 委托给它，全部既有 runtime 调用点行为不变。前端 `sandboxKind` 的三分支映射属展示层驱动归类，不抽公共包。不同数据结构上的 Dockerfile 非空检查（保存前 profile vs 快照 spec 回退兼容）语义不同，不做强行合并。

## Spec

审查报告摘要（原报告见子代理结论）：
- 结论：**`结论: pass`**。逐项核对 R1–R7、FR-003-01..06、AC-01～AC-15、NFR-001..004 均已落实，无遗漏、部分实现或越界行为。
- 子代理已执行定向验证（全部通过）：chatbot `sandbox-picker`/`execution-machine-picker` 26/26；webtest `assistant-settings-microsandbox` 2/2；Go `domain`/`repo`/`engine`/`httpapi`/`runtime` 相关 `-run` 测试全部 ok。
- 3 项非阻断证据薄弱点及补强（均已补入测试并复测通过）：
  1. **NFR-002 日志不泄露** → 在 httpapi 拒绝用例中捕获 `log.Writer()` 服务端日志，断言不含环境变量敏感值 `SECRET_TOKEN_VALUE_999` 与私有沙箱名 `FOREIGN_SECRET_MS_B_NAME`（同时断言错误响应不含）。
  2. **R6.4 `workbench_workspace_open` 工具入口直传非法 `sandboxProfileId`** → 补充调用 `gw.openConversationWorkspace(ctx, sess, map[string]any{"sandboxProfileId": ...})` 提交私有/不存在/无 Dockerfile Microsandbox，断言返回错误、不创建 run、原 `WorkspaceRunID` 不变。
  3. **R7.2 复用与失败保留原绑定 / R5.4 越权** → 补充同一 Microsandbox 二次打开返回 `Reused=true` 且同一 run ID、失败切换后 `AssistantSession.WorkspaceRunID` 保持首次工作区不变；补充开启 `AGENTFLOW_AUTH_REQUIRED=true` 后非项目成员请求含敏感环境变量/构建上下文文件的运行快照接口（`GET /api/runs/:id` 等）被拒（403）且不返回敏感值、项目 Owner 可读且 `driver` 为 `microsandbox`（`TestMicrosandboxSnapshotAccessProtectedHTTP`）。

### 代码变更

| 模块 | 类型 | 文件 | 变更摘要 |
| --- | --- | --- | --- |
| domain | 修改 | `internal/domain/assets.go` | `ConversationSandboxDriver` 纳入 microsandbox；`ValidateResourceLimits` 放行 microsandbox 配额并保留历史下限；`ValidateFrozenSandbox` 拒绝 microsandbox 特权/只读根 FS；新增 `CloneStringMap`/`CloneSandboxProfile`/`NativeSandboxDriver`；`RunnerSandbox` 深拷贝 `Environment` 与 `Dockerfile.Files` |
| domain | 修改 | `internal/domain/assistant_preferences.go` | `ValidAssistantWorkspaceDriver` 放行 `microsandbox` |
| domain | 修改 | `internal/domain/runner.go` | `RunnerSandboxSpec.UnmarshalJSON` 旧环境变量合并仅限 native 家族（使用 `NativeSandboxDriver`） |
| repo | 修改 | `internal/repo/conversation_sandbox.go` | `validateConversationSandbox` 新增 microsandbox Dockerfile + `ValidateSandboxAssets` 校验，权限/共享规则与私有信息隐藏保持，兜底文案更新 |
| httpapi | 修改 | `internal/httpapi/assistant_session.go` | 新建未绑定项目会话携带非空 `sandboxProfileId` 在写库前返回 403 与精确约定提示 |
| httpapi | 修改 | `internal/httpapi/assistant_preferences.go` | `workspaceDriver` 非法值 400 中英文文案纳入 `microsandbox`（`null`/省略兼容不变） |
| httpapi | 修改 | `internal/httpapi/assistant_workspace_open.go` | `conversationSandboxKind` 显式三分支；`workspaceSandboxGuide` 新增 Microsandbox 引导；不支持驱动文案更新 |
| httpapi / runner | 修改 | `internal/httpapi/assistant_execution.go`、`internal/httpapi/assistant_process.go`、`internal/runner/conversation.go` | 不支持驱动错误文案同步为 Microsandbox/Docker/系统轻量隔离（逻辑未变） |
| engine | 修改 | `internal/engine/run_environment.go` | `resolveSandbox` 对 microsandbox 强制 Dockerfile；`resolvedSandboxSnapshot`/`sandboxResourcesFromSnapshot` 深拷贝 `Files` 与 `Environment` |
| engine | 修改 | `internal/engine/workspace_preparation.go` | `workspaceSandboxProfile` 校验 microsandbox 冻结快照具备非空 Dockerfile 内容 |
| engine | 修改 | `internal/engine/run_start.go`、`internal/engine/run_preflight.go` | native 可用性/支持检查收窄到 `runtime.NativeSandboxDriver` 家族，避免 Microsandbox 被当作 native 拒绝 |
| runtime | 修改 | `internal/runtime/repository_cache.go` | `NativeSandboxDriver` 委托 `domain.NativeSandboxDriver`（签名与行为不变） |
| 前端 chatbot | 修改 | `chatbot/src/SandboxPicker.jsx`、`chatbot/src/sandbox-picker.css` | 三类分组（`section` 复用 `SelectMenu`）、首项「由 Agent 选择」、跨项目共享标注、Microsandbox `layers` 图标与驱动标签、外层 `.sandbox-picker-wrap` 内静态提示、失效引用与锁定规则保持 |
| 前端 web | 修改 | `web/app/assistant-settings.js` | `ASSISTANT_WORKSPACE_DRIVERS` 扩展为四选项（Microsandbox 第二位） |
| 文档 | 修改 | `design.md` | 同步顶栏 Microsandbox `layers` 图标约定与「倾向的沙箱」四项约定 |

### 测试情况

| 测试文件 | 覆盖行为 | 变更 |
| --- | --- | --- |
| `internal/domain/conversation_microsandbox_test.go` | `ConversationSandboxDriver`/`NativeSandboxDriver`/`ValidAssistantWorkspaceDriver` 取值；`CloneSandboxProfile`/`RunnerSandbox` 双向深拷贝隔离（含 nil/空 map、native 环境）；Microsandbox 配额/特权/只读根 FS 冻结校验；`UnmarshalJSON` 不合并 legacy 环境变量 | 新增 |
| `internal/domain/sandbox_microsandbox_test.go` | 历史快照注释口径更新（断言未改） | 修改 |
| `internal/repo/conversation_sandbox_test.go` | 本项目/共享 Microsandbox 可见可选且 driver 不折叠；私有/不存在/个人私有拒绝文案不含私有详情；无 Dockerfile/特权/坏配额拒绝且不泄露 env 值；`ConversationSandboxes("")` 保留共享 Microsandbox；兜底文案 | 新增 |
| `internal/httpapi/assistant_microsandbox_test.go` | AC-02/03/04/05 保存/改选/回显/拒绝且原配置不变；AC-11 五类非空 ID 新建个人对话 403 精确文案不建会话、空串/省略 200；已有个人对话限制；AC-08/09 偏好合法/非法/省略/null/用户隔离；AC-12 任务/共享/非成员/生成中锁定；R6.4 工具入口与复用及失败保留 `WorkspaceRunID`；日志与响应敏感值不泄露；开启鉴权后非成员快照读取 403（NFR-002） | 新增 |
| `internal/httpapi/assistant_workspace_resume_test.go` | 旧拒绝文案断言同步为新文案（非跳过） | 修改 |
| `internal/engine/snapshot_deepcopy_test.go` | 三类驱动经 `StartConversationWorkspace` 与 LOOP 启动冻结后改源配置/偏好/会话选择重读快照逐字段不变；双向改 map 互不影响；thaw 与 `runnerSandboxSpec` 保留驱动与 `Files` 隔离；缺 Dockerfile 快照拒绝；runner 无 native 支持时不误拒 Microsandbox | 新增 |
| `internal/runtime/sandbox_driver_ctor_test.go` | `createDriverSandbox` 对 microsandbox 显式报不支持，不按 native/local 执行 | 修改 |
| `internal/runner/conversation_process_guard_test.go` | 拒绝文案断言同步为新文案（仍拒绝非支持驱动） | 修改 |
| `chatbot/tests/sandbox-picker.test.jsx` | 首项与分组顺序、空组 section 隐藏、共享标注、Microsandbox 静态提示零 fetch/零定时器及重开回显、提示不挤压容器、个人对话隐藏、失效引用不替换、既有锁定/新增沙箱回归 | 修改 |
| `chatbot/tests/execution-machine-picker.test.jsx` | 冻结 Microsandbox 工作区在顶栏呈现 Microsandbox 驱动而非系统轻量隔离 | 修改 |
| `webtest/tests/assistant-settings-microsandbox.test.mjs` | 四项下拉顺序与文案、默认 `""`、Microsandbox→Docker→`""` 保存重开回显、无探测请求、不同用户偏好互不影响 | 新增 |

| 验证命令 | 结果 | 说明 |
| --- | --- | --- |
| `GOCACHE=/tmp/agentflow-gocache go test ./internal/domain ./internal/repo -count=1` | 通过 | domain 与 repo 整包全部通过 |
| `GOCACHE=/tmp/agentflow-gocache go test -p=8 ./... -count=1 -timeout=15m`（等价 `make test` 的底层 Go 命令，环境未安装 `make`；为跑完 httpapi 整包将 4m 提至 15m） | 部分失败（均为基线既有失败，无新增） | 30 个有测试包 `ok`（另 5 个包无测试文件）；仅 5 个包 11 个测试失败，均已在干净 `aa40908` worktree 复现（见「受阻与基线既有失败」）。修复后已再跑一次完整套件确认清单完全一致 |
| `GOCACHE=/tmp/agentflow-gocache go test -p=16 ./... -count=1 -timeout=4m`（Makefile `test` 原参数） | 部分失败 | 上述 11 个基线失败外，`internal/httpapi` 在 240s 触发 `panic: test timed out after 4m0s`（当时正在运行无关的 `TestSkillhubErrorMapping`）；改用 15m 后 httpapi 在 286–346s 内完整跑完，仅剩 2 个 Chromium 环境失败 |
| `npm --prefix chatbot test` | 通过 | 67 个测试文件 / 705 用例全部通过（评审修复后最终代码亦完整复跑通过） |
| `npm --prefix webtest test` | 通过 | 765 个用例：764 pass、1 个既有 skipped、0 fail（`exit=0`）；其中新增 microsandbox 用例单独复跑亦 2/2 通过 |
| `npm --prefix chatbot run build` | 通过 | 生成 `web/native-chat`（gitignore 忽略），满足 Go `web/embed.go` 编译嵌入需要 |

#### 受阻与基线既有失败（均非本次引入）

环境说明：容器内无 `make` 可执行文件（`make: 未找到命令`），已直接执行 Makefile 对应的底层命令并记录；无 Chromium 二进制，涉及浏览器启动的 3 个测试在基线与当前分支均失败；git index.lock / 远端引用相关 8 个测试在基线同样失败。基线验证方式：`git worktree add /tmp/loopforge-baseline-check aa40908` 后运行同名测试（仅复现核对，不修改生产逻辑）：

1. 浏览器/Chromium 缺失（3 个，报错 `当前运行环境不支持，或 Chromium 不可用`）：
   - `internal/httpapi`：`TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands`（基线均失败）。
   - `internal/runner`：`TestRunnerStartsPanelBrowserInRunSandbox`（基线同样失败）。
2. Git 行为差异（8 个，在干净 `aa40908` 全部复现失败）：
   - `internal/engine`：`TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock`（测试自建的 `.git/index.lock` 未被清理，`git update-index` 报锁文件已存在）。
   - `internal/gitwork`：`TestCIncludesOutputOnFailure`（临时目录非 git 仓库）、`TestDefaultWorkBranchMayStillBeCreated`（本地 git 远端引用读取报错）。
   - `internal/runtime`：`TestRestoreProjectAgentGitIndexKeepsAlternatePathLock`、`TestBwrapUsesCanonicalManagedPathWhenTemporarySymlinkIsHidden`、`TestRestoreProjectAgentGitIndexRemovesStaleIndexLock`、`TestRestoreProjectAgentGitIndexKeepsLiveIndexLock`、`TestProjectAgentGitIndexWaitsForBriefLiveLock`、`TestProjectAgentGitIndexLockWaitStopsOnCancel`（基线定向运行 6/6 全部同样失败）。
3. 范围边界（非受阻，属计划外后续需求）：Microsandbox 镜像构建与虚拟机实际启动归 FR-007/FR-008，本期不以 VM 启动作为验收前提；底层运行时对 `microsandbox` 显式报未支持而非回退 native/docker 正是本需求的安全红线要求。工作区引用的原型 `web.zip` 与 `microsandbox-product-prd-v0.2.md` 未随环境提供，按已批准 SPEC v0.2 正文与设计决策实施（design.md 已记录关闭）。
4. PR 基线说明：平台准备的分支基线为 `aa40908`，远端 `dev` 后续推进到 `0391ea9`（Merge PR #9，FR-004-A）。按仓库上下文要求保持平台基线并推送分支，目标分支为 `dev`；`git merge-tree --write-tree HEAD origin/dev` 检查干净无冲突。

### AC-01 ～ AC-15 验收证据对照

| 验收项 | 关键证据（测试/断言） | 结论 |
| --- | --- | --- |
| AC-01 | `sandbox-picker.test.jsx`：首项 `{value:"", label:"由 Agent 选择", kind:"auto"}`，section 依次 Microsandbox→Docker→系统轻量隔离；仅 Microsandbox 时 `.menu-section-label` 仅 `["Microsandbox"]`（空组隐藏）；`App.jsx:518` 与「隐藏（默认）」开关未改，「新增沙箱」入口用例通过 | 通过 |
| AC-02 | Go `PUT /api/assistant/sessions/:id` 新建项目会话选 Microsandbox → 200，`GET` 与仓储 `sandboxProfileId` 均为所选 ID；chatbot 回显沙箱名称 | 通过 |
| AC-03 | Go 已有普通项目会话 `PUT /sandbox` 改选 `sharedMSB`/`msbB` 200 且回读正确；恢复 `""` 200；未改 `bindConversationWorkspace` 生效时机与复用逻辑，无待生效标识/确认弹窗 | 通过 |
| AC-04 | chatbot 跨项目 `msb-shared` label 含「共享」且位于 Microsandbox 组；Go 共享 Microsandbox 保存成功 | 通过 |
| AC-05 | chatbot 选项不含其他项目私有项；Go 直调私有/不存在/缺 Dockerfile ID 返回非 2xx、原 `sandboxProfileId` 不变、错误与日志不含私有名称/ID 或 env 值 | 通过 |
| AC-06 | chatbot 静态提示精确文案，选中/重开均显示，`fetch` spy 0 次、`advanceTimersByTime(60000)` 后 `vi.getTimerCount()==0`，切 Docker 消失；Go 保存链路不查 Runner | 通过 |
| AC-07 | `sandboxDriverPresentation("microsandbox")` = `Microsandbox`/`layers`；`ExecutionMachinePicker` 冻结沙箱 title 含 `Microsandbox` 不含系统轻量隔离；Go 源资产改名后快照 Name/Driver 不变 | 通过 |
| AC-08 | webtest 四选项精确顺序文案、默认 `""`、三次保存重开回显正确、无 probe 请求；Go 四合法值回读、非法值 400 不覆盖、省略/`null` 保留原值 | 通过 |
| AC-09 | Go 用户 A/B 按 `user_id` 存储互不影响；webtest u1/u2 切换互不串扰；偏好表无项目维度故跨项目保留 | 通过 |
| AC-10 | chatbot `projectId:""` 时组件返回 `null`；Go 省略/空串新建个人对话 200 且沙箱为空；`ConversationSandboxes("")` 保留共享 Microsandbox | 通过 |
| AC-11 | Go 表驱动覆盖 microsandbox/docker/native/共享/不存在 ID 新建个人对话均 HTTP 403 + `error` 精确等于「个人对话不支持手动指定沙箱，请使用 AI 助手中的沙箱偏好设置。」，仓储与 `GET` 均查不到会话 | 通过 |
| AC-12 | Go 任务会话（`RunID`）403、共享会话（`EnsureRunAssistantSession`）403、非项目成员 403、生成中（running）409，拒绝后原绑定均不变；chatbot `sandboxBusy`/锁定用例通过；失败切换保持 `WorkspaceRunID` | 通过 |
| AC-13 | engine 三类驱动对话工作区 + LOOP 运行快照在改源名称/配额/Dockerfile/Files/Environment、偏好、对话选择后重读逐字段不变，`driver` 保持原值 | 通过 |
| AC-14 | domain 与 engine 测试分别对源与快照 `Environment`/`Files` 增删改，双向互不影响（含 `native` 环境变量与 nil/空 map） | 通过 |
| AC-15 | chatbot 705/705、webtest 764 通过 1 跳过；Go 全量除基线 11 个既有失败外全通过；Docker/native 选择、保存、切换、复用、锁定与快照测试全绿；旧客户端省略偏好字段与 docker/native 偏好兼容用例通过 | 通过（环境既有失败已注明） |

### 功能影响范围

#### 直接变更的功能
- **项目对话运行环境选择器与顶栏（FR-003-01/02）**：新增 Microsandbox 分组、共享标注、驱动图标与静态提示；Docker/native 分组顺序调整为 Microsandbox 之后：chatbot 全量 705 通过、Go 会话保存/回显/锁定测试通过。
- **AI 助手沙箱类型偏好（FR-003-03）**：前后端合法值扩展 `microsandbox` 与 400 文案；默认与旧客户端省略/`null` 语义不变：webtest 全量与 Go 偏好测试通过。
- **服务端对话资产/候选/工具校验（FR-003-04/05）**：`ConversationSandbox`、`ConversationSandboxes`、偏好引导、会话新建 PUT 与工作区打开校验扩展 Microsandbox，新建个人对话拦截非空沙箱：repo 与 httpapi 专项测试通过；个人对话 Agent 共享沙箱候选保留。
- **配置快照生成、解析与预检（FR-003-06）**：深拷贝 `Environment`/`Files`、Microsandbox 配额/冻结配方校验、native 可用性检查不再误伤 Microsandbox：domain/engine/runtime 测试通过。
- **其他调用 `ConversationSandboxDriver` 的入口**：`assistant_execution.go:172`、`assistant_process.go:154`、`assistant_workspace_open.go:529`、`runner/conversation.go:41` 自动放行 `microsandbox` 快照进入工作区后续处理，随后进入既有运行时守卫明确报不支持（不会按 native 执行）：已有定向/回归测试与 `internal/runner` 全包（除 Chromium 环境测试）验证。

#### 可能受影响的关联功能
- **LOOP 运行的 preflight 与 Runner 绑定启动（`PreflightSOPDefinition` / `run_start.go`）**：native 可用性检查条件收窄为 native 家族，对 Docker 与 native 行为完全不变，对 Microsandbox 不再误判为 native：engine 既有 `TestPreflight*` 与 LOOP 快照测试通过。
- **历史运行 `RunnerSandboxSpec` 反序列化（含旧 `environment.variables` 资产字段）**：native/seatbelt/bwrap 合并逻辑不变，docker/local/未知与 microsandbox 均不合并；`TestFrozenNativeSandboxCarriesLegacyEnvironmentVariables` 通过，历史 Docker/native 快照回归通过。
- **Microsandbox 实际启动执行**：本期刻意未实现（FR-007/008），显式选择 Microsandbox 并真正进入环境执行时会在底层运行时收到明确的 unsupported driver 错误（D10 设计预期），不会被静默当成 native/local 执行：运行时工厂测试已验证。
