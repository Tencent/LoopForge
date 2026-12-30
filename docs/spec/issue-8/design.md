# Design: FR-003 对话与 AI 助手偏好支持 Microsandbox

> 关联需求：FR-003 · SPEC v0.2 精简版（2026-12-30 确认），平台工作项 `loop-forge-fr-003-microsandbox-conversation`。
> 代码基线：LoopForge `dev` HEAD `aa40908`（Merge PR #7，含 FR-001、FR-002 以及基线已合入的 Microsandbox 就绪上报/探测能力）；当前工作分支 `feature/requirement-8-20261230-0754`。

## Context

### 现状与基线缺口（已对照源码核实）

FR-001 已在资产层引入 `SandboxDriverMicrosandbox = "microsandbox"`、`ValidateSandboxAssets`（Dockerfile/构建上下文/受限开关/环境变量校验）、`ValidateSandboxQuotas`（Docker 与 Microsandbox 配额）与 `dependencyCache` 规则；资产表和前端资产页已支持 Microsandbox。`runner.go` 的 `RunnerSandboxSpec` 与 `WorkflowDefinition.SandboxSnapshot` 已存在。对话、偏好与快照链路仍有以下缺口：

1. **对话驱动识别折叠为 Docker/native**
   - `internal/domain/assets.go` 的 `ConversationSandboxDriver` 只接受 `docker`、`native`、`seatbelt`、`bwrap`；它被多处复用：
     - `internal/httpapi/assistant_execution.go:172`、`assistant_process.go:154`、`assistant_workspace_open.go:521`（工作区模式进入与绑定校验）；
     - `internal/runner/conversation.go:41`（Runner 会话工作区准备入口）；
     - `internal/domain/runner.go:719`（`RunnerSandboxSpec.UnmarshalJSON` 的旧环境资产变量合并分支，条件为 `ConversationSandboxDriver(driver) && driver != docker`，放开 microsandbox 后若不同时收紧，会误入 native 的历史环境变量合并分支）。
   - `internal/repo/conversation_sandbox.go` 的 `validateConversationSandbox` 只放行 Docker（且要求 Dockerfile 非空）与 native 家族，`default` 返回“对话工作区只支持 Docker 或 native 沙箱”。它同时被 `ConversationSandbox`、`ConversationSandboxes`、`ResolveConversationSandbox` 复用，导致 Microsandbox 既不能显式选择，也不在 Agent 可选列表中。
   - `internal/httpapi/assistant_workspace_open.go` 的 `conversationSandboxKind` 把非 Docker 一律归为 `native`。若只放开 `validateConversationSandbox` 而不改这里，`conversationSandboxChoices` 中的过滤条件 `kind == native && !nativeAvailable(profile.Driver)` 会对 `microsandbox` 调用 `runtime.NativeSandboxAvailable("microsandbox")`（该函数只识别 seatbelt/bwrap，返回 false），从而把 Microsandbox 从 Agent 候选里删掉。
2. **前端选择器与顶栏展示只区分 Docker / native**
   - `chatbot/src/SandboxPicker.jsx` 的 `SANDBOX_KINDS = ["docker", "native"]`、`sandboxKind`（非 docker 即 native）、`sandboxDriverPresentation` 均无 `microsandbox`；选择器扁平排序无分组标题、无「共享」标注；`menuOptions` 未透传 `section` 且把图标写死为 `terminal`。
   - `SelectMenu`（`chatbot/src/ui.jsx` 的 `SelectPopover`）**原生支持 `option.section`**：相邻项 `section` 变化时渲染 `.menu-separator` 与 `.menu-section-label`，并支持 `option.description` 与 `option.icon`，无需改动 `ui.jsx` 即可实现分组与驱动说明。
   - 顶栏执行机器组件 `chatbot/src/ExecutionMachinePicker.jsx` 已复用 `sandboxDriverPresentation(sandbox?.driver)`；`useChat.js` 的 `chat.workspaceSandbox` 取自 `loadedWorkspace.workflow.sandboxSnapshot.profile`（冻结快照），在无快照时回退目录 `sandboxes`。因此补齐 `sandboxDriverPresentation` 后，顶栏图标/驱动名即可按冻结驱动展示。
   - 现有入口开关 `showEnvironmentPicker`（`App.jsx:518`，`environmentVisibility[...] === true`，默认隐藏）、「＋ → 高级设置 → 显示运行环境选择」（`App.jsx:3358`）与「新增沙箱」action 均已存在；`SandboxPicker` 在 `!chat.projectId` 时已返回 `null`（个人对话天然隐藏手动选择器）。
   - 失效引用现状：`conversationSandboxOptions` 把不可访问/已删除的 `selected` 追加为 `{ value: selected, label: "环境已不可用 · <id>", disabled: true }`；组件 `selected` 在过滤前的 `options` 中查找，因此触发按钮正确显示 `环境已不可用 · <id>`，而 `menuOptions` 过滤掉 `disabled` 项（`ui.jsx` 的 `renderRow` 本身不支持禁用点击）。保留这一行为即可满足 R2.2，不静默替换为默认项。
3. **AI 助手偏好只认 docker/native/空**
   - `domain.ValidAssistantWorkspaceDriver`（`internal/domain/assistant_preferences.go`）只放行 `""`、`docker`、`native`。
   - `internal/httpapi/assistant_preferences.go` 的 PUT 已用 `WorkspaceDriver *string` 区分“省略字段（保留 `existing.WorkspaceDriver`）”与显式传值，并已有按 `user.ID` 读写与 `Sanitized()`；只需扩展合法值与 400 错误文案。`SaveAssistantPreferences`（`internal/repo/assistant_preferences.go:116`）的更新列已包含 `workspace_driver`。
   - `web/app/assistant-settings.js:5` 的 `ASSISTANT_WORKSPACE_DRIVERS` 只有三项；`<select id="assistantPrefsWorkspaceDriver">`（第 405–406 行）已按选项单行渲染、保存与回显。
   - 自动选型参考现状：`conversationSandboxChoices` 已按 `AssistantPreferences(s.UserID).WorkspaceDriver` 对候选做稳定排序，`workspaceSandboxGuide` 生成引导文案；`bindConversationWorkspace` 优先使用会话显式 `s.SandboxProfileID`（`wanted = s.SandboxProfileID`，为空才看 Agent 参数和 `conversationSandboxChoices`）。因此偏好天然不覆盖显式选择，也不会改动已有工作区或运行中 LOOP。
4. **新建个人对话携带 sandboxProfileId**
   - `internal/httpapi/assistant_session.go` 的 `session` PUT 中：已存在会话强制 `conv.SandboxProfileID = existing.SandboxProfileID`（服务端持有）；新建会话在 `if existing.ID == "" && conv.SandboxProfileID != ""` 分支调用 `h.repo.ConversationSandbox(conv.ProjectID, ...)`。当 `conv.ProjectID == ""`（个人对话）时，共享沙箱会通过公共校验并被保存，私有/非共享沙箱返回 400。该分支之前只有读取与校验操作，所有持久化写入（`PutAssistantSession` 等）均在其后，因此在进入写库前直接返回 403 即可保证“不创建会话”。
   - 已有个人对话调用 `PUT /api/assistant/sessions/:id/sandbox` 已被 `sessionSandbox` 拒绝（`s.ProjectID == ""` → 403 `仅普通项目会话可以选择运行环境`）；通用 PUT 用 `existing.SandboxProfileID` 覆盖请求值，原绑定不变。
5. **快照共享引用与 Microsandbox 配额/解析受阻**
   - `domain.RunnerSandbox(profile)`（`internal/domain/assets.go:314`）：`spec := &RunnerSandboxSpec{Profile: profile}` 为结构体浅拷贝，`spec.Profile.Environment` 与原资产共享同一 map；`spec.Dockerfile = &DockerfileDefinition{..., Files: d.Files}` 的 `Files` map 也与源资产共享。
   - `engine` 的 `resolvedSandboxSnapshot`（`internal/engine/run_environment.go:122`）同样浅拷贝 `Profile` 和 `resources.Dockerfile`（`dockerfile := resources.Dockerfile` 仅复制结构体，`Files` 仍共享）。`sandboxResourcesFromSnapshot` 亦按值浅拷 `Dockerfile`。
   - LOOP 与普通对话工作区冻结入口：`engine/run_start.go` 在 `startWorkflowDefinition` 中解析 `profile` 后调用 `resolveSandbox(profile)`（内部调用 `domain.RunnerSandbox`），并赋值 `wf.SandboxSnapshot = sandbox`。工作区创建（`StartConversationWorkspace` → `startWorkflowDefinition(..., workspace=true)`）生成 `Status: "waiting"` 的空节点工作区记录，不在创建时启动 VM。
   - `ValidateFrozenSandbox`（`internal/domain/assets.go:356`）除拒绝 `local` 外直接调用 `ValidateResourceLimits`，后者限制“只有 Docker 沙箱可以配置 CPU、内存和存储上限”，会拒绝合法的 Microsandbox 配额快照。`ValidateResourceLimits` 全仓只有两个调用点：`ValidateFrozenSandbox` 与 `readDockerSandboxLimits`（`internal/runtime/sandbox_docker_limits.go:137`，仅在 Docker 沙箱运行时路径调用），因此对 `ValidateResourceLimits` 放行 `microsandbox` 不影响 Docker 运行时行为，且能保留历史快照旧下限（`TestValidateFrozenSandboxKeepsHistoricalLimits` 要求 128 MiB 历史 Docker 内存快照仍可解冻）。
   - `RunnerSandbox` 会把内嵌 `profile.Dockerfile` 移到 `spec.Dockerfile`，并清空 `spec.Profile.Dockerfile = nil`、设置 `spec.Profile.DockerfileID = profile.ID`。所以校验“冻结 Microsandbox 快照缺少 Dockerfile”必须检查 `spec.Dockerfile`（必要时回退 `spec.Profile.Dockerfile`），不能只看 `profile.Dockerfile`。`resolveSandbox` 目前也只检查 Docker 的 Dockerfile。
6. **运行时执行边界（防止误按 native/local 执行）**
   - `internal/runtime/sandbox_manager.go` 的 `createDriverSandbox` 仅支持 `seatbelt`/`bwrap`/`docker`（及内部 `local`），对 `microsandbox` 返回 `unsupported sandbox driver "microsandbox"`；`internal/runtime/conversation_process.go:634` 仅放行 `docker`/`bwrap`/`seatbelt`；`ConfigureConversationSandbox` 与 `ensureConversationCLI` 仅接受 `*dockerSandbox` 或 native 的 `*processSandbox`。这些底层运行时不做改动，Microsandbox 绝不会被映射成 native/seatbelt/bwrap/local 执行；镜像构建与 VM 启动归 FR-007/FR-008。
   - 另有 `requireRunnerSandboxVersion`：仅当会话绑定了执行机器（`runnerID != ""`）且配置了 CPU/内存配额（或特权）时才检查 Runner 能力版本；未绑定具体 runner 或未配配额时直接通过。该既有检查保持不变。

### 其他约束与说明

- **原型缺失**：任务书提及的 `web.zip`（`05-workbench-frame-v2.html` 等）与 `microsandbox-product-prd-v0.2.md` 未随工作区提供；按已确认 SPEC 的声明，差异时以 SPEC v0.2 精简版正文及场景 R1–R7 为准。
- **NFR 编号口径**：完整 SPEC 中 `NFR-001=性能`、`NFR-002=安全与隐私`、`NFR-003=可用性与可靠性`、`NFR-004=兼容性/存储/工程约束`；任务书正文“按 NFR-001 保护访问权限”指安全权限保护，本文在非功能设计与追踪表中同时标注 `NFR-002（安全权限，任务书引作 NFR-001）`。
- **交付与分支约束**：本节点只交付工作区根目录 `docs/spec/design.md`，不改仓库代码。后续实现须在现有分支 `feature/requirement-8-20261230-0754` 上保留已有改动，遵循 `LoopForge/AGENTS.md` 的 repo/handler 分层、迁移与前端设计约定，验收后向 `dev` 发起 PR 且不自动合并。

## 设计范围与关键决策

### 设计范围

**Goals:**

- **FR-003-01（R1）项目对话选择**：沿用输入栏「＋ → 高级设置 → 显示运行环境选择」（默认隐藏）与「新增沙箱」入口；新建及已有普通项目对话可选择、保存、回显 Microsandbox。首项为「由 Agent 选择」（值 `""`），随后按 Microsandbox、Docker、系统轻量隔离分组，空组隐藏；仅列本项目或用户可见的共享沙箱，共享项标注「共享」，每项展示名称与驱动类型。选中 Microsandbox 后展示固定静态提示「仅支持已就绪的 Microsandbox 执行机器。」，不查询实时就绪数量/不探测、无轮询，无就绪机器仍可保存。
- **FR-003-02（R2）运行环境展示**：选择器回显会话所选沙箱名称与驱动类型；会话顶栏/活跃工作区按冻结快照展示实际环境（`Microsandbox` 驱动不显示为系统轻量隔离或 Docker）；任务对话锁定标识、环境不可用提示沿用现有规则；不新增待生效标识、切换确认弹窗或专项切换通知。
- **FR-003-03（R3）AI 助手偏好**：「设置 → AI 助手 → 对话工作区 → 倾向的沙箱」单行下拉依次展示「由 Agent 选择」「Microsandbox」「Docker」「系统轻量隔离」，默认仍为 `""`。按用户隔离保存、跨项目保留、可修改、重开回显；无可用 Microsandbox 可保存；非法值 400 且不覆盖原值，省略字段保留原值；不覆盖显式选择、不改变已有工作区与运行中 LOOP、不做跨页面即时同步。
- **FR-003-04（R6）服务端独立识别 Microsandbox**：对话资产识别、选择校验、保存、读取、偏好参数、Agent 候选引导、工作区打开配置与快照解析均独立识别 `microsandbox`，不再折叠为 native，不走 native OS 映射/可用性校验；严格沿用项目权限与共享规则并拒绝无效资产，保持既有安全限制。
- **FR-003-05（R4）新建个人对话接口校验**：仅在 `PUT /api/assistant/sessions/:id` 新建未绑定项目会话且 `sandboxProfileId` 非空时返回 HTTP 403 与精确文案「个人对话不支持手动指定沙箱，请使用 AI 助手中的沙箱偏好设置。」且不创建会话；省略或空字符串正常创建；个人对话继续隐藏手动选择器，已有对话编辑限制不变；公共资产校验不一概拒绝 `projectID == ""`，保留 Agent 自动选用有权共享沙箱与偏好参考能力。
- **FR-003-06（R5）快照深拷贝**：创建对话工作区或 LOOP 运行时按当时选定有效配置生成独立快照，覆盖三类驱动；完整保留驱动、Dockerfile 正文、构建上下文文件及内容、环境变量、CPU/内存/磁盘配额及依赖缓存等其他运行配置；`Environment`、`Files` 等 map 与嵌套集合独立复制，源资产/偏好/对话选择后续修改不影响历史实例，副本修改也不反向污染源资产；沿用现有运行/会话访问控制，不向无权用户、错误响应或日志泄露敏感配置。
- **回归（R7）**：保持任务锁定、共享只读、生成中禁止切换、历史工作区复用、连续切换、失败取消新工作区并保留原绑定、恢复「由 Agent 选择」等机制不变；Docker 与系统轻量隔离全链路行为兼容。

**Non-Goals:**

- 不实现 Microsandbox 镜像构建、VM 启动/运行、执行机器就绪数量查询或选择联动（归 FR-007/FR-008；就绪探测基础设施归 FR-004，但本需求不调用、不展示计数）；不以虚拟机实际启动作为验收前提。
- 不实现 FR-005 的完整自动选型算法、偏好优先级策略或候选过滤重构；仅在既有偏好提示排序与工具描述中正确识别 `microsandbox` 类型。
- 不实现 FR-006 启动准入与排队；不做普通对话 LOOP 接管锁、退出按钮、解绑接口或自然语言退出（归 FR-013）。
- 不新增数据库表或字段、不写迁移脚本；不新增快照管理页面或虚拟机快照机制；不新增跨页面偏好即时同步（WebSocket/轮询）。

### 关键决策

| 决策 | 理由与取舍 | 备选方案 | 风险与应对 |
| --- | --- | --- | --- |
| D1. 扩展 `ConversationSandboxDriver` 纳入 `microsandbox`，并在 `conversationSandboxKind` / 前端 `sandboxKind` 中显式三分支识别，禁止“非 docker 即 native” | 一处领域判断覆盖会话切换校验、工作区模式/绑定校验、Runner 会话准备入口；显式三分支保证 Microsandbox 不进入 native 可用性过滤、OS 映射和候选折叠 | 在对话各 handler 单独写 `driver == "microsandbox"` 判断 | 风险：放开 `ConversationSandboxDriver` 后 `RunnerSandboxSpec.UnmarshalJSON` 会把 microsandbox 纳入旧环境资产变量合并。应对：同步收紧 `UnmarshalJSON` 条件，仅 native 家族合并旧变量 |
| D2. 选择器分组复用 `SelectMenu` 已有 `option.section` / `description` / `icon` 能力，不修改 `chatbot/src/ui.jsx` | `SelectPopover` 已按相邻 `section` 渲染分组标题与分隔线，空组自然不产生任何项即自动隐藏；`section` 列表保持紧凑、键盘导航与搜索逻辑零回归 | 在 `ui.jsx` 新增 `type: "header"` 选项类型；或自绘分组弹层 | 风险：分组 label 重复出现在行 description 中。应对：`section` 用驱动名，`label` 用名称（共享项加 `（共享）`），`description` 放驱动类型标签，兼顾可读性与测试定位 |
| D3. Microsandbox 静态提示由本地选中项派生，纯前端静态渲染，零接口、零定时器 | 满足「无就绪机器仍可选择并保存」「不查询实时就绪数量、不发起就绪探测或轮询请求」，符合 NFR-001 性能与 NFR-002 边界 | 进入会话即查询就绪机器并动态提示 | 无探测失败/闪烁风险；注意选中项回显（重开对话后 `sandboxProfileId` 对应 Microsandbox）时同样展示该提示 |
| D4. 服务端选择校验收口于 `validateConversationSandbox`：权限规则不变，Microsandbox 分支校验 Dockerfile 与 `ValidateSandboxAssets` | SSOT：`ConversationSandbox`、`ConversationSandboxes` 与保存接口共用同一校验；拒绝私有/不存在（统一“请选择本项目或共享的沙箱配置”，不泄露私有资产存在性）及配置无效（缺 Dockerfile、特权、只读根 FS、非法配额等）资产；不在公共校验中按 `projectID == ""` 拒绝共享沙箱 | 仅查 ID 和 driver 白名单，不查配置 | 风险：库存数据若历史绕过保存校验会有额外字段问题。应对：Microsandbox 是 FR-001 新驱动，存量均经 `ValidateSandboxAssets` 保存校验，重复校验成本为本地纯函数、无 I/O |
| D5. 新建个人对话 403 仅加在 `PUT /api/assistant/sessions/:id` 的 `existing.ID == "" && conv.SandboxProfileID != ""` 分支内，置于所有持久化写入之前 | 严格对应 FR-003-05“仅补充新建会话入口”。对 R4.3 中“已有对话尝试改写”的解读：已有会话的 `/sandbox` 保持现有 403，通用 PUT 继续以服务端 `existing.SandboxProfileID` 覆盖（原配置不变且不返回破坏转录保存的新错误），不改变既有编辑限制 | 在通用 PUT 中对已有个人对话的 `sandboxProfileId` 差异也返回 403；或在公共 `ConversationSandbox` 拒绝 `projectID == ""` | 后者会阻断个人对话 Agent 自动打开共享环境工作区（违反 FR-003-05）；前者可能打断客户端带旧字段的全量会话保存。维持最小侵入并在接口契约中写明语义 |
| D6. 偏好只扩合法值集合与中英错误文案，不改存储与兼容语义；`conversationSandboxKind` 为 `microsandbox` 时补对应引导文案 | `workspace_driver varchar(16)` 足够容纳 12 字符 `microsandbox`，无迁移；保留 `*string` 省略兼容和按 `user_id` 隔离；补 `workspaceSandboxGuide` 分支避免 `microsandbox` 偏好落到现有 Docker 文案分支 | 把 `microsandbox` 并入 `native` 偏好值存储 | 并入 native 违反“独立识别、不折叠为系统轻量隔离”；按既有偏好排序逻辑，`prefer="microsandbox"` 只会优先推荐 Microsandbox，不覆盖会话显式选择 |
| D7. 快照深拷贝收口在领域构造函数与引擎快照构造函数：`RunnerSandbox` 与 `resolvedSandboxSnapshot` 统一深拷贝 `Environment` 和 `Dockerfile.Files`，`sandboxResourcesFromSnapshot` 同步复制 `Files` | 纯 Go map 逐项复制，复杂度 O(n)、无序列化开销、无外部调用；消除源资产↔快照双向共享引用（AC-14）；覆盖 `run_start.go` 的 LOOP/工作区冻结与 `runnerSandboxSpec` 派发规格 | JSON marshal/unmarshal 深拷贝；或在读取时每次拷贝 | JSON round-trip 可接受但分配与耗时更高；仅读取时拷贝不能阻止持有期间被源资产并发修改，必须在“创建时”脱钩。深拷贝 helper 以 nil/空 map 语义保持一致（nil 仍为 nil，非 nil 复制为新 map） |
| D8. 冻结校验与保存校验分离：`ValidateResourceLimits` 放行 microsandbox 但保留旧下限；`ValidateFrozenSandbox` 拒绝 `local` 及 Microsandbox 的特权/只读根 FS；配方存在性在 `resolveSandbox` 与 `workspaceSandboxProfile`（完整 `spec` 处）检查 `spec.Dockerfile.Content` | 既让合法 Microsandbox 配额快照与历史低配额快照正常解冻，又守住“禁止 local、Microsandbox 禁特权/只读根 FS、快照必须含有效 Dockerfile”的安全边界，不触发旧快照因新语法规则变严而无法读取 | `ValidateFrozenSandbox` 直接调 `ValidateSandboxAssets` | 后者会引入新 Dockerfile 语法/构建上下文规则，破坏 FR-001 D9“历史冻结数据不变”与既有测试，故明确不采用 |
| D9. 展示数据源分离：选择器回显读会话 `sandboxProfileId` 对应目录资产；顶栏活跃工作区环境读冻结 `workflowSnapshot.sandboxSnapshot.profile`；锁定/只读/生成中规则不动 | 符合 R2.1“活跃工作区以冻结快照中的环境为准，即使源资产后续改名或改驱动”；`ExecutionMachinePicker` 已消费 `sandboxDriverPresentation(chat.workspaceSandbox?.driver)`，无需改组件结构 | 顶栏始终显示会话 `sandboxProfileId` 对应资产 | 会导致“改了选择尚未切换工作区”时顶栏误报实际运行环境，违背 AC-07 与现有生效时机约定 |
| D10. 底层 runtime 沙箱驱动工厂与 native 进程沙箱守卫不放宽 | `createDriverSandbox` 等对未实现驱动显式报错，保证 Microsandbox 绝不落入 native/local 执行；本需求只验收到配置冻结与解析 | 临时把 microsandbox 映射到 docker 或 processSandbox | 严重违反“不得把 Microsandbox 识别为系统轻量隔离或按 native 执行”，明确禁止 |

### 未决问题

| 问题 | 影响或阻塞项 | 决策方 | 状态 |
| --- | --- | --- | --- |
| 任务书引用的 `web.zip` 原型文件未在工作区提供 | 仅影响按钮/分组的视觉细节布局；SPEC 已声明“存在差异时以本版正文为准” | 需求方（已在 SPEC 中裁定） | 已关闭（按 SPEC v0.2 正文实施） |
| 其余业务规则（分组顺序、403 文案、偏好兼容、快照字段范围） | 无阻塞 | — | 无未决问题 |

## 方案概览

整体沿既有四层结构扩展：资产目录（`CatalogRepo`）→ 领域模型与规则（`internal/domain`）→ 会话/偏好/工作区 HTTP 与 Agent 工具（`internal/httpapi`）→ 工作区与运行快照（`internal/engine`），前端落在 `chatbot`（选择器、顶栏）与 `web/app/assistant-settings.js`（偏好表单）。不新增表、不新增独立页面、不调用执行机器探测接口。

### 关键流程

```mermaid
flowchart TD
    U[用户在项目对话开启 显示运行环境选择] --> P[SandboxPicker 分组列表]
    P --> P0[首项: 由 Agent 选择 value='']
    P --> P1[Microsandbox 组 / Docker 组 / 系统轻量隔离组<br/>空组无 section 自动隐藏, 共享项标注共享]
    P1 --> S{保存路径}
    S -->|已有会话 PUT /sessions/:id/sandbox| V[sessionSandbox 权限/锁定预检<br/>+ CatalogRepo.ConversationSandbox]
    S -->|新草稿首条消息 PUT /sessions/:id| C{新建且 projectId 为空?}
    C -->|否: 项目会话| V
    C -->|是: 个人对话| G{"sandboxProfileId 非空?"}
    G -->|是| R403[返回 403 约定文案<br/>不写 assistant_sessions]
    G -->|否/省略| OK[正常创建个人会话]
    V -->|本项目或共享且配置有效| DB[(更新 assistant_sessions.payload<br/>sandboxProfileId)]
    V -->|私有/不存在/无效| E400[返回 400, 原绑定不变]
    DB --> H[静态提示: 仅支持已就绪的 Microsandbox 执行机器。]
    H --> W[workbench_workspace_open / 首条消息进入工作区<br/>按现有复用与切换逻辑处理]
    W --> F[startWorkflowDefinition: resolveSandbox → RunnerSandbox<br/>深拷贝 Environment 与 Dockerfile.Files<br/>写入 wf.SandboxSnapshot]
    F --> RUN[(runs.snapshot 持久化冻结 JSON)]
    RUN --> RD[历史读取 workspaceSandboxProfile<br/>ValidateFrozenSandbox + spec.Dockerfile 检查]
    RD --> TOP[useChat workspaceSandbox → 顶栏展示 Microsandbox 实际环境]
```

1. **选择器列表构建与分组（前端）**
   - `SANDBOX_KINDS = ["microsandbox", "docker", "native"]`；`SANDBOX_KIND_LABELS = { microsandbox: "Microsandbox", docker: "Docker", native: "系统轻量隔离" }`。
   - `sandboxKindOf(driver)`：空串或 `docker` → `"docker"`；`microsandbox` → `"microsandbox"`；`native`/`seatbelt`/`bwrap` → `"native"`；未知驱动 → 原驱动串（不在 `SANDBOX_KINDS` 内的项在列表排序时归为末位或不入组，正常目录资产经服务端保存校验不会出现未知值）。`sandboxKind(sandbox)` 直接调用该函数，不再返回非 docker 即 native。
   - `sandboxDriverPresentation(driver)` 新增 `microsandbox` → `{ label: "Microsandbox", icon: "layers" }`（复用 `harness-icon-definitions.json` 已有图标，不引入新图标资产）；Docker 仍为 `sandbox-container`，native 家族仍为 `sandbox-shield`。
   - `conversationSandboxOptions(sandboxes, project, selected = "")`：
     - 过滤 `s.projectId === project?.id || s.shared`（沿用现有前端可见范围；服务端仍独立鉴权）。
     - 按 `SANDBOX_KINDS.indexOf(sandboxKind(s))` 稳定排序（同组保持原有顺序，避免不必要重排）。
     - 生成首项 `{ value: "", label: "由 Agent 选择", kind: "auto" }`；其后各沙箱项 `{ value: s.id, label: sharedLabel, driver: s.driver, kind: sandboxKind(s), section: SANDBOX_KIND_LABELS[sandboxKind(s)] }`，其中共享项（`s.shared === true`）`sharedLabel = `${sandboxDisplayName(s)}（共享）``，非共享项为 `sandboxDisplayName(s)`；若选项本身带 `driver` 字段便于测试与图标计算。
     - 失效 `selected` 追加 `{ value: selected, label: uiText("环境已不可用 · ..."), disabled: true }`（不带 `section` 或放在末尾不参与分组）。实现时建议将不可用项放在分组项之后且不赋 `section`，这样它在 `options` 中可被 `find` 命中以回显触发按钮文案，且不干扰分组标题顺序。
   - `SandboxPicker` 的 `menuOptions`：将 `options.filter(o => !o.disabled)` 映射为 `{ id: o.value, label: o.label, section: o.section, icon: o.value ? sandboxDriverPresentation(o.driver).icon : "folder", description: o.value ? SANDBOX_KIND_LABELS[o.kind] : "按 AI 助手设置里倾向的沙箱和任务需要自动选择", system: !o.value }`。
   - 静态提示：当 `selected?.kind === "microsandbox"` 时，在选择器容器内渲染固定文本节点（例如 `<span className="sandbox-static-hint" role="note">仅支持已就绪的 Microsandbox 执行机器。</span>`，英文文案通过 `uiText` 提供对应翻译，中文环境精确输出上述中文句号版本）。为避免在顶栏挤占布局，`sandbox-picker.css` 将该提示设为轻量次级样式（小字号、`white-space: nowrap`，窄屏可收入 `title` 但仍保留 DOM 文本或采用 `max-width` 截断且 `title` 为完整文案；更稳妥做法是完整文案常驻 DOM 且不隐藏，外层 `flex` 收缩由沙箱名省略承担）。`SandboxPicker` 不 import、不调用任何 readiness/machine probe 函数，无 `useEffect` 定时器。

2. **服务端会话选择与保存（后端）**
   - `domain.ConversationSandboxDriver`：switch 增加 `SandboxDriverMicrosandbox`。
   - `validateConversationSandbox(projectID, profile)`：
     - 权限判断保持原样：`profile.ID == "" || !(profile.Shared || projectID != "" && profile.ProjectID == projectID)` → 若 `projectID == ""` 返回 `请选择共享的沙箱配置`，否则返回 `请选择本项目或共享的沙箱配置`。这两个文案都不包含被请求 ID，天然不泄露其他项目私有资产是否存在。
     - switch 增加 `case domain.SandboxDriverMicrosandbox:`：校验 `profile.Dockerfile != nil && strings.TrimSpace(profile.Dockerfile.Content) != ""`（不满足时报 `Microsandbox 沙箱 <id> 没有 Dockerfile，请联系项目 Owner 更新沙箱配置`），再调用 `domain.ValidateSandboxAssets(profile)` 兜底受限开关、配额、依赖缓存、Dockerfile 语法、构建上下文与环境变量；错误信息只含 ID/字段名与规则，不回显环境变量值或文件内容。原有 `docker`、`native`/`seatbelt`/`bwrap` 分支保持不动。
     - 不支持驱动的兜底文案更新为 `"对话工作区只支持 Microsandbox、Docker 或系统轻量隔离沙箱"`（同步更新 `assistant_workspace_open.go`、`assistant_execution.go`、`assistant_process.go` 中同名错误文案，保持一致）。
   - `sessionSandbox`（`PUT /sessions/:id/sandbox`）现有流程不变：401 未登录 → 403 `conversationScope` 失败 → 403 非项目会话/`Shared`/`RunID` 非空 → 400 缺 `sandboxProfileId` → `id != ""` 时 `ConversationSandbox` 失败返回 400（原配置不变）→ `SetAssistantSessionSandbox`（事务内 `SELECT ... FOR UPDATE` 锁 session 再锁 generation，校验非 Shared/RunID 且 generation 非 `running`，仅更新 `payload` 中的 `sandboxProfileId`）→ 成功返回 200。

3. **新建个人对话 403（后端，`internal/httpapi/assistant_session.go`）**
   将现有第 497–503 行附近的逻辑改为：

   ```go
   if existing.ID == "" && conv.SandboxProfileID != "" {
       if conv.ProjectID == "" {
           c.JSON(403, gin.H{"error": "个人对话不支持手动指定沙箱，请使用 AI 助手中的沙箱偏好设置。"})
           return
       }
       profile, err := h.repo.ConversationSandbox(conv.ProjectID, conv.SandboxProfileID)
       if err != nil {
           c.JSON(400, gin.H{"error": err.Error()})
           return
       }
       conv.SandboxProfileID = profile.ID
   }
   ```

   说明：`conv.ProjectID` 在前文已经执行 `if conv.ProjectID == "" { conv.ProjectID = existing.ProjectID }`，新建会话 `existing.ID == ""` 时 `existing.ProjectID` 也为空，因此此判断准确覆盖“新建且未绑定项目的个人对话”。`conv.SandboxProfileID` 省略或 JSON `""` 时均为空字符串，走正常流程；任何非空字符串（Microsandbox、Docker、native/seatbelt/bwrap、共享、私有、甚至不存在的 ID）一律在查询沙箱与写库前返回 403，且文案与状态码与 SPEC 完全一致。`sessionSandbox` 与公共 `ConversationSandbox` 均不改动个人对话可访问共享沙箱的能力。

4. **AI 助手偏好（前后端）**
   - `ValidAssistantWorkspaceDriver`：`case "", SandboxDriverMicrosandbox, SandboxDriverDocker, SandboxDriverNative: return true`（不含 `seatbelt`/`bwrap`，R3.5 要求 `seatbelt` 返回 400）。
   - `assistant_preferences.go` PUT：错误文案改为 `lang.Text("对话工作区倾向只能是 microsandbox、docker、native 或留空", "Workspace preference must be microsandbox, docker, native, or empty.")`。保留 `WorkspaceDriver == nil` 时使用 `existing.WorkspaceDriver` 的兼容逻辑。GET/PUT 返回 `Sanitized()`（保留 `WorkspaceDriver` 原值），无可用 Microsandbox 时不做任何资产或就绪查询，偏好保存不影响会话 `sandboxProfileId`、工作区 run 或运行中 LOOP。
   - `web/app/assistant-settings.js`：`ASSISTANT_WORKSPACE_DRIVERS = [['', '由 Agent 选择'], ['microsandbox', 'Microsandbox'], ['docker', 'Docker'], ['native', '系统轻量隔离']]`。模板现有的 `(p.workspaceDriver || '') === value ? 'selected' : ''` 自动回显；`<select>` 每项单行展示且整体单行表单项。

5. **Agent 工作区候选与快照解析（后端 `assistant_workspace_open.go`）**
   - `conversationSandboxKind(profile)`：

     ```go
     switch strings.TrimSpace(profile.Driver) {
     case "", domain.SandboxDriverDocker:
         return domain.SandboxDriverDocker
     case domain.SandboxDriverMicrosandbox:
         return domain.SandboxDriverMicrosandbox
     case domain.SandboxDriverNative, domain.SandboxDriverSeatbelt, domain.SandboxDriverBwrap:
         return domain.SandboxDriverNative
     default:
         return strings.TrimSpace(profile.Driver)
     }
     ```

     这样 `conversationSandboxChoices` 中已有的 `kind == native && !nativeAvailable(...)` 只过滤 native 家族，Microsandbox 不受 `nativeAvailable` 影响、不发起任何 Microsandbox 就绪探测。
   - `workspaceSandboxGuide` 增加分支：当匹配到 `preferred` 且 `conversationSandboxKind(profile) == domain.SandboxDriverMicrosandbox` 时返回 `"用户在 AI 助手设置里倾向 Microsandbox 沙箱：新开工作区且没有特殊要求时用 %s，任务需要的语言或工具链只有其他环境具备时再换"`，避免落入末尾 Docker 文案。
   - `workspaceOpenDescriptorFor` 中候选名称后缀对 `profile.Driver != "" && profile.Driver != domain.SandboxDriverDocker` 拼 `profile.Driver` 的逻辑保持兼容（`microsandbox` 会显示 `microsandbox 沙箱`，如需友好展示可用 `Microsandbox`，不影响契约）。`bindConversationWorkspace` 的优先级（`s.SandboxProfileID` 显式选择 > 工具参数 `choice.SandboxID` > 复用 `workspaceRunID` / `ownConversationWorkspace` > `conversationSandboxChoices` 默认推荐）完全不改；末尾 `ConversationSandboxDriver(snapshot.Profile.Driver)` 自动放行 `microsandbox` 快照。
   - `workbench_workspace_open` 打开流程：`startConversationWorkspace` → `ResolveConversationSandbox(s.ProjectID, sandboxID)`（个人对话未指定时取共享默认 `generic-docker`；个人对话显式传 ID 时 `ConversationSandbox("", id)` 只接受共享资产）→ `StartConversationWorkspace` → 冻结快照。若新建工作区在准备/绑定阶段失败，沿用 `cancelUnpreparedConversationWorkspace` 并保留 `Previous` 原绑定（R7.2），不新增回滚流程。

6. **深拷贝与快照校验（`internal/domain` 与 `internal/engine`）**
   - 在 `internal/domain/assets.go` 增加内部深拷贝函数并复用（或导出 `CloneSandboxProfile` 供 engine 调用）：

     ```go
     func cloneStringMap(m map[string]string) map[string]string {
         if m == nil { return nil }
         out := make(map[string]string, len(m))
         for k, v := range m { out[k] = v }
         return out
     }

     // CloneSandboxProfile 深拷贝环境变量与内嵌 Dockerfile 构建上下文。
     func CloneSandboxProfile(p SandboxProfile) SandboxProfile {
         out := p
         out.Environment = cloneStringMap(p.Environment)
         if p.Dockerfile != nil {
             d := *p.Dockerfile
             d.Files = cloneStringMap(p.Dockerfile.Files)
             out.Dockerfile = &d
         }
         return out
     }
     ```

   - `domain.RunnerSandbox(profile)`：`spec := &RunnerSandboxSpec{Profile: CloneSandboxProfile(profile)}`，`spec.Profile.Description = ""`、`spec.Profile.Dockerfile = nil`；构造 `spec.Dockerfile` 时 `Files: cloneStringMap(d.Files)`，`Content` 为值类型字符串天然不可变共享安全。
   - `internal/engine/run_environment.go`：
     - `resolveSandbox(profile)`：Dockerfile 必填判断由 `profile.Driver == docker` 扩展为 `(driver == docker || driver == microsandbox)`，缺失时报错且不返回 nil 配方快照。
     - `resolvedSandboxSnapshot(profile, resources)`：`snapshot := &domain.RunnerSandboxSpec{Profile: domain.CloneSandboxProfile(profile)}`；拷贝 `dockerfile := resources.Dockerfile` 时同时深拷 `dockerfile.Files`（可用导出的小工具或从 profile 逻辑统一，确保 `resources.Dockerfile.Files` 与快照不共享 map）。
     - `sandboxResourcesFromSnapshot(snapshot)`：返回 `runtime.SandboxResources` 前对 `snapshot.Dockerfile.Files` 做独立 map 拷贝，防止调用方修改 resources 时污染快照对象。
   - `RunnerSandboxSpec` 其余字段：`Requirements` 在创建时为 nil，在 `runnerSandboxSpec` 中逐字段新建（其中 `CLIStates.Files` 已用 `append([]string(nil), state.Files...)` 独立复制）；`Domain.RunnerSandboxSpec` 值类型字段（`CPUMillicores`、`MemoryMiB`、`StorageMiB`、`DependencyCache`、`NetworkDisabled`、`Privileged`、`ReadOnlyRootFS` 等）随结构体拷贝完整保留。
   - 快照校验：
     - `ValidateResourceLimits`：驱动判断改为 `switch strings.TrimSpace(p.Driver) { case SandboxDriverDocker, SandboxDriverMicrosandbox: default: return fmt.Errorf("只有 Docker 或 Microsandbox 沙箱可以配置 CPU、内存和存储上限") }`，其余下限常量与数值范围逻辑保持不变。
     - `ValidateFrozenSandbox(profile)`：保留 `local` 拒绝；新增 `if strings.TrimSpace(profile.Driver) == SandboxDriverMicrosandbox && (profile.Privileged || profile.ReadOnlyRootFS)` 拒绝；然后调用 `profile.ValidateResourceLimits()`。
     - `internal/engine/workspace_preparation.go` 的 `workspaceSandboxProfile`：在 `ValidateFrozenSandbox(spec.Profile)` 通过后，对 `spec.Profile.Driver == microsandbox` 检查配方存在性：`spec.Dockerfile == nil || strings.TrimSpace(spec.Dockerfile.Content) == ""` 时报错（如 `Microsandbox 沙箱 %s 的快照缺少 Dockerfile`，可回退检查 `spec.Profile.Dockerfile != nil && strings.TrimSpace(spec.Profile.Dockerfile.Content) != ""` 兼容早期形态）；拒绝无效 Microsandbox 快照，不静默降级为 Docker 或 native。同样地，`RunnerSandboxSpec.UnmarshalJSON` 中旧 `environment.variables` 合并条件收紧为仅 native 家族驱动（`native`/`seatbelt`/`bwrap`）才进入，Microsandbox 直接跳过。

## 组件与依赖

| 组件 | 职责与数据归属 | 对外能力 | 依赖 | 代码位置 |
| --- | --- | --- | --- | --- |
| 沙箱领域模型与校验 | `SandboxProfile` 驱动、Dockerfile、配额、环境变量；对话可用驱动与冻结快照校验规则；深拷贝原语 | `ConversationSandboxDriver`、`ValidateSandboxAssets`、`ValidateSandboxQuotas`、`ValidateResourceLimits`、`ValidateFrozenSandbox`、`CloneSandboxProfile`、`RunnerSandbox` | 纯领域标准库，无 I/O | `internal/domain/assets.go` |
| Runner 沙箱规格序列化 | `RunnerSandboxSpec` JSON 反序列化兼容历史运行数据 | `UnmarshalJSON`（仅 native 家族合并旧环境资产变量） | `ConversationSandboxDriver` 或显式 native 判断 | `internal/domain/runner.go` |
| 助手偏好领域模型 | `AssistantPreferences.WorkspaceDriver` 与合法值约束 | `ValidAssistantWorkspaceDriver` | 领域驱动常量 | `internal/domain/assistant_preferences.go` |
| 目录沙箱校验与列表 | 校验对话沙箱归属/共享权限与配置有效性；输出可选沙箱集合 | `CatalogRepo.ConversationSandbox`、`ResolveConversationSandbox`、`ConversationSandboxes` | `CatalogRepo.Sandbox`、`Sandboxes` | `internal/repo/conversation_sandbox.go` |
| 会话持久化与切换锁 | `assistant_sessions` 读写；`SetAssistantSessionSandbox` 行锁 + 生成状态校验；`SaveAssistantPreferences` | `AssistantRepo` 既有方法（不新增 `Store` 方法） | GORM `deps` | `internal/repo/assistant_sandbox.go`、`internal/repo/assistant_preferences.go` |
| 助手会话 HTTP | `session` GET/PUT、`sessionSandbox` PUT；新建个人会话参数拒绝 | HTTP `/api/assistant/sessions/:id[/sandbox]` | `CatalogRepo.ConversationSandbox`、`AssistantRepo` | `internal/httpapi/assistant_session.go`、`internal/httpapi/assistant_sandbox.go` |
| 助手偏好 HTTP | `GET`/`PUT /api/assistant/preferences` 参数解析、校验与按用户持久化 | `assistantHandlers.preferences` | `domain.ValidAssistantWorkspaceDriver`、`repo.SaveAssistantPreferences` | `internal/httpapi/assistant_preferences.go` |
| 工作区打开与 Agent 工具契约 | `conversationSandboxKind`、候选排序/过滤、偏好引导文案、`workbench_workspace_open` 参数校验与工作区绑定 | `workspaceOpenDescriptorFor`、`conversationSandboxChoices`、`bindConversationWorkspace` | `repo.ConversationSandboxes`、`ResolveConversationSandbox`、`runtime.NativeSandboxAvailable`（仅 native 家族） | `internal/httpapi/assistant_workspace_open.go`（及 `assistant_execution.go`、`assistant_process.go` 文案） |
| 运行与工作区快照 | `resolveSandbox`、`resolvedSandboxSnapshot`、`workspaceSandboxProfile` 与运行启动冻结 | `Engine.StartConversationWorkspace`、`startWorkflowDefinition`、`TrustedWorkspaceRequest` | `domain.RunnerSandbox`、`CloneSandboxProfile`、`ValidateFrozenSandbox` | `internal/engine/chat_workspace.go`、`internal/engine/run_start.go`、`internal/engine/run_environment.go`、`internal/engine/workspace_preparation.go` |
| 对话运行环境选择器（前端） | 分组选项、共享标注、驱动图标与标签、静态提示、锁定/不可用展示、触发 `selectSandbox` | `SandboxPicker`、`conversationSandboxOptions`、`sandboxDriverPresentation` | `SelectMenu`（`section` 支持）、`HarnessIcon`、`useChat.selectSandbox` | `chatbot/src/SandboxPicker.jsx`、`chatbot/src/sandbox-picker.css` |
| 会话顶栏与工作区状态（前端） | 会话状态、保存沙箱选择、拉取冻结工作区快照并计算 `workspaceSandbox`、执行机器与环境展示 | `useChat`、`ExecutionMachinePicker` | `/api/runs/:id`（既有）、`sandboxDriverPresentation` | `chatbot/src/useChat.js`、`chatbot/src/ExecutionMachinePicker.jsx`（无需改逻辑） |
| AI 助手设置页（前端） | 「倾向的沙箱」下拉渲染、表单提交与回显 | `ASSISTANT_WORKSPACE_DRIVERS` | `/api/assistant/preferences` | `web/app/assistant-settings.js` |

## 实现方案

### DDD 建模

#### 限界上下文与模型归属

```mermaid
flowchart LR
    Catalog[沙箱资产上下文<br/>CatalogRepo / SandboxProfile] -->|ConversationSandbox 校验<br/>返回 profile 副本| Conv[对话会话上下文<br/>AssistantSession.SandboxProfileID]
    Prefs[用户偏好上下文<br/>AssistantPreferences.WorkspaceDriver] -->|仅作候选提示参考| Conv
    Conv -->|显式 sandboxProfileId<br/>或偏好候选推荐| WS[工作区/运行上下文<br/>Run.WorkflowSnapshot.SandboxSnapshot]
    Catalog -->|创建瞬间按选定 profile 深拷贝冻结| WS
```

| 上下文或组件 | 拥有的概念与数据 | 对外能力 | 依赖 |
| --- | --- | --- | --- |
| 沙箱资产上下文 | `SandboxProfile`（ID、Name、ProjectID、Shared、Driver、Dockerfile、Environment、配额等）；驱动常量 | 按 ID 读取与列出沙箱、`ConversationSandbox` 归属/配置校验 | 项目成员权限（HTTP 层 `conversationScope` / `workbenchProjectAllowed`） |
| AI 助手偏好上下文 | `AssistantPreferences`（含 `WorkspaceDriver`），按 `user_id` 唯一归属 | 按用户读/写偏好、合法驱动值判断 | `UsersRepo`/登录用户身份（HTTP 层 `requestUser`） |
| AI 助手会话上下文 | `AssistantSession`（`ProjectID`、`SandboxProfileID`、`RunID`、`Shared`、`WorkspaceRunID` 等） | 会话新建/读取/保存；`sessionSandbox` 专用改环境入口；工作区绑定 `SetAssistantSessionWorkspaceRun` | 偏好上下文（只读参考）、沙箱资产上下文（校验所选 ID） |
| 运行与工作区上下文 | `Run` / `WorkflowDefinition.SandboxSnapshot`（`*RunnerSandboxSpec`：Profile、Dockerfile、Requirements） | 冻结配置创建、复用与读取冻结规格 | 沙箱资产上下文（仅创建瞬间读取源配置并深拷贝；历史读取不依赖源资产） |

跨上下文规则：`SandboxProfile` 在会话中只以 ID 引用（`assistant_sessions.payload.sandboxProfileId`），在工作区/LOOP 运行中以深拷贝快照嵌入（`runs.snapshot` JSON 的 `sandboxSnapshot`），两者生命周期解耦；用户偏好永不写入会话 `sandboxProfileId` 覆盖显式选择。

#### 领域模型与不变量

| 领域元素 | 类型 | 职责与关键属性 | 不变量或业务规则 |
| --- | --- | --- | --- |
| `SandboxProfile.Driver` 对话合法集 | 领域值对象规则 | 对话工作区可配置的驱动集合 | `ConversationSandboxDriver` 对 `microsandbox`、`docker`、`native`、`seatbelt`、`bwrap` 为 true，其余（含 `local`）为 false；`microsandbox` 绝不等于 `native` |
| `validateConversationSandbox` | 领域服务（repo 内纯函数） | 校验项目归属或共享、驱动与配置有效性 | 非本项目且非共享一律拒绝；`microsandbox` 必须有非空 Dockerfile 且通过 `ValidateSandboxAssets`；`projectID == ""` 时允许共享资产（供个人对话自动选型），拒绝非共享资产；失败不返回部分 profile 供保存 |
| `AssistantPreferences.WorkspaceDriver` | 聚合内值属性 | 用户倾向的对话沙箱驱动 | 取值仅 `""`、`microsandbox`、`docker`、`native`；空串为默认「由 Agent 选择」；按 `user_id` 隔离；PUT 省略字段保留原值，非法值整体拒绝不落库 |
| `AssistantSession.SandboxProfileID` | 聚合属性 | 会话显式选择的沙箱 ID（空串表示由 Agent 选择） | 仅普通项目对话（非个人、非 `Shared`、非任务 `RunID`）可通过 `/sandbox` 修改；新建个人对话不得携带非空值创建；通用转录 PUT 不得覆盖已有会话的该字段 |
| `RunnerSandboxSpec` / `SandboxSnapshot` | 不可变值快照（创建后视为只读值对象） | 冻结 `Profile` 全部执行字段 + 内嵌配方 `Dockerfile`（Content + Files）+ `Requirements` | 创建时 `Profile.Environment` 与 `Dockerfile.Files` 必须为新分配的独立 map（源 map 为 nil 则快照为 nil，非 nil 则复制）；`Driver` 原样保留 `microsandbox`/`docker`/`native`；`local` 快照禁止解冻；Microsandbox 快照禁止特权/只读根 FS 且必须具备非空 Dockerfile 内容 |

#### 应用用例与事务边界

| 用例或命令 | 执行顺序 | 事务或一致性边界 | 失败与恢复 |
| --- | --- | --- | --- |
| 改选普通项目对话沙箱（`PUT /sessions/:id/sandbox`） | 鉴权 → 读会话预检（项目、非 Shared、非 RunID）→ 参数非 nil 检查 → `ConversationSandbox` 校验权限与配置 → `SetAssistantSessionSandbox`（事务：锁 session 行 → 再锁 generation 行 → 复查非 Shared/RunID 且 generation 非 running → 更新 `payload.sandboxProfileId`） | 单条 `assistant_sessions` 记录的事务内更新；`session → generation` 加锁顺序与 `BeginAssistantGeneration` 一致，避免与首条消息并发竞态 | 校验失败返回 400 且零写入；生成中返回 409；无权限/锁定返回 403；存储失败事务回滚，原 `sandboxProfileId` 与既有工作区绑定保持不变 |
| 新建会话保存（`PUT /sessions/:id`，`existing.ID == ""`） | 鉴权与 scope → 绑定与版本校验 → `conv.ProjectID` 回填 → `existing.ID == "" && conv.SandboxProfileID != ""`：若 `conv.ProjectID == ""` 直接 403 返回，否则 `ConversationSandbox` 校验 → 后续项目权限校验与 `PutAssistantSession` | 在首次持久化调用前完成 403/400 短路；创建写入与现有会话仓储保存边界一致 | 403 时 `assistant_sessions` 无该 ID 行、无工作区 run 创建；省略或 `""` 按既有流程 200 创建；项目会话选合法 Microsandbox 正常落库并回显 |
| 保存 AI 助手偏好（`PUT /preferences`） | 登录校验 → JSON 绑定（`WorkspaceDriver *string`）→ 若指针非 nil 则 TrimSpace + `ValidAssistantWorkspaceDriver` → 其他字段规范化 → `SaveAssistantPreferences(user.ID, ...)` → 返回 `Sanitized()` | 单行 `assistant_preferences` upsert（按 `user_id`）；偏好保存与会话/运行表无耦合事务 | 非法值 400 不写库（原偏好不变）；省略字段沿用 `existing.WorkspaceDriver`；存储失败 500 原值不变；绝不修改会话或运行记录 |
| 创建对话工作区 / LOOP 冻结快照 | 解析选定 `profile`（工作区：`ConversationSandbox`；LOOP：沿用现有工作流沙箱解析）→ 既有 runner 能力/版本检查 → `resolveSandbox(profile)` 构造深拷贝 `RunnerSandboxSpec` → `wf.SandboxSnapshot = sandbox` → 持久化 `Run` | 快照作为 `runs.snapshot` JSON 的一部分随 `Run` 记录写入；冻结后与源资产解耦 | 无 Dockerfile、权限不足、版本不满足等在创建运行记录前报错；准备失败时沿用 `cancelUnpreparedConversationWorkspace`，不留下半成品绑定 |
| 打开/复用/切换工作区（`bindConversationWorkspace`） | 加 `workspaceMu`（及 `workspaceTurn.operations`）→ 读取最新 `conv` → 解析优先级 `s.SandboxProfileID` > `choice.SandboxID` > 复用当前/历史同环境工作区 → `startConversationWorkspace` → 校验权限与执行机器一致 → `ConversationSandboxDriver(snapshot.Profile.Driver)` 校验 → checkpoint 旧工作区 → `SetAssistantSessionWorkspaceRun` 绑定新工作区 | 会话级互斥锁串行化切换；`SetAssistantSessionWorkspaceRun` 原子更新绑定 | 打开新环境失败时新建工作区被取消、会话保留原绑定并返回真实错误；历史环境命中 `ownConversationWorkspace` 直接复用既有工作区（保留已克隆仓库与冻结配置） |
| 读取/执行历史工作区配置（`workspaceSandboxProfile`） | 优先取 `run.WorkflowSnapshot.SandboxSnapshot`（仅无快照的旧记录回退按 ID 查目录）→ `ValidateFrozenSandbox(spec.Profile)` → Microsandbox 检查 `spec.Dockerfile` 内容非空 → 返回 `spec.Profile` 与复制后的 `SandboxResources` | 纯读，不访问或改写源沙箱资产 | 快照非法（含 `local`、非法配额、Microsandbox 缺配方）返回错误，不降级为 native/docker；有权限校验的上游接口负责拦截无权用户 |

### 数据库表结构

**本次不新增、不变更任何表或列，不需要迁移脚本与数据回填。** 所有数据复用现有字段：

| 表 | 字段与类型 | 约束与索引 | 读写及关联 |
| --- | --- | --- | --- |
| `assistant_sessions` | `id` varchar(64)；`user_id` bigint；`project_id` varchar(64)；`payload` json（内含 `"sandboxProfileId": "..."`） | PK(`id`)；索引 `idx_assistant_sessions_user_updated(user_id, updated_at)`；逻辑关联 `user_id`（属主） | 读：`AssistantSession` 解码 JSON payload；写：`SetAssistantSessionSandbox` 在事务内行锁后仅 `Update("payload", ...)`，`PutAssistantSession` 保存新建会话 |
| `assistant_preferences` | `workspace_driver` `varchar(16) not null default ''`；`user_id` bigint | PK(`user_id`)，按用户隔离、天然跨项目生效 | 读：`AssistantPreferences(userID)`；写：`SaveAssistantPreferences` 更新列已包含 `workspace_driver`（`varchar(16)` 可容纳 12 字符 `microsandbox`） |
| `runs` | `snapshot` `type:json`（`WorkflowDefinition` JSON，含 `sandboxSnapshot` 字段：`profile` 与 `dockerfile`）；`sandbox_id` varchar(64) | PK(`id`)；无新增索引需求 | 读：`RunState`/`Runs` 反序列化（走 `RunnerSandboxSpec.UnmarshalJSON`）；写：`startWorkflowDefinition` 创建运行时冻结写入，历史重读不重新查源沙箱（有快照时） |
| `sandboxes`（只读复用） | `payload` json（`driver`、`projectId`、`shared`、`dockerfile`、`environment`、配额等） | PK(`id`)（沿用现有） | 读：`CatalogRepo.Sandbox`/`Sandboxes`；FR-001 已保证 Microsandbox 资产写入结构，本需求不改写 |

回滚说明：由于无 DDL 与数据迁移，代码回滚无需数据库回滚脚本。若实现阶段确实发现必须新增列，须按 `AGENTS.md` 手写递增序号的 `migrations/NNN_描述.sql` 脚本并在 PR 中说明兼容与回填方案，不得在 `Open()` 中加入业务数据 seed/迁移逻辑（当前方案预期为零迁移）。

### 接口与集成契约

| 契约 | 调用方 → 提供方 | 输入与输出 | 错误、兼容与安全要求 | 定义或代码位置 |
| --- | --- | --- | --- | --- |
| `GET /api/sandboxes` | chatbot 选择器 → `catalogHandlers.sandboxes` | 返回沙箱数组（含 `id`、`name`、`driver`、`projectId`、`shared`）；前端筛 `projectId == 当前项目 || shared` | 复用现有接口，无新增查询参数与轮询；服务端选择接口独立鉴权，不能只靠前端隐藏防越权 | `internal/httpapi/catalog.go:1085`、`internal/httpapi/server.go:556` |
| `PUT /api/assistant/sessions/:id/sandbox` | chatbot `selectSandbox` → `assistantHandlers.sessionSandbox` | 入 `{ "sandboxProfileId": "<id 或空串>" }`；成功 200 返回会话 JSON（`sandboxProfileId` 已更新） | 400：字段缺失，或沙箱私有/不存在/配置无效（文案为通用 `请选择本项目或共享的沙箱配置` / 配置错误说明，不泄露私有资产存在性）；403：未登录后的 scope 拒绝、个人对话、共享只读、任务会话（`RunID` 非空）；409：生成中切换或写冲突。任何失败原 `sandboxProfileId` 与工作区绑定不变 | `internal/httpapi/assistant_sandbox.go`、`internal/repo/assistant_sandbox.go` |
| `PUT /api/assistant/sessions/:id`（新建分支） | chatbot `useChat` 首条消息创建 / 直调 API → `assistantHandlers.session` | 入会话 JSON（可含 `projectId`、`sandboxProfileId`）；成功 200 返回已创建会话 | **新建且最终 `projectId` 为空且请求 `sandboxProfileId` 为非空字符串**（不区分驱动/共享/ID 有效性）→ **HTTP 403**，body `{"error":"个人对话不支持手动指定沙箱，请使用 AI 助手中的沙箱偏好设置。"}`，且不创建会话/工作区/绑定。省略或 `""` → 正常 200。`projectId` 非空 → 走 `ConversationSandbox` 校验（无效 400）。已有会话保持 `existing.SandboxProfileID` 服务端覆盖语义与 `/sandbox` 403 限制 | `internal/httpapi/assistant_session.go:497` 附近 |
| `GET /api/assistant/preferences` | web 设置页 → `assistantHandlers.preferences` | 200 返回 `AssistantPreferences`（含 `workspaceDriver`） | 未登录 401；返回值按 `user_id` 隔离，`workspaceDriver` 原样回读（`""` 表示「由 Agent 选择」） | `internal/httpapi/assistant_preferences.go` |
| `PUT /api/assistant/preferences` | web 设置页 → `assistantHandlers.preferences` | 入含 `workspaceDriver`（`"microsandbox"` / `"docker"` / `"native"` / `""`）；200 返回保存后 JSON | 非法值（`seatbelt`、`bwrap`、`invalid` 等）→ 400，文案提示合法集合，不覆盖原偏好；省略 `workspaceDriver` 字段 → 保留原保存值（兼容旧客户端）；`null` 指针同样按省略处理；无可用 Microsandbox 时不探测、照常保存；不改动会话沙箱选择、工作区或运行中 LOOP | `internal/httpapi/assistant_preferences.go`、`internal/domain/assistant_preferences.go` |
| `workbench_workspace_open` Agent 工具（`sandboxProfileId`） | Main Bot / Agent 工具网关 → `agentToolGateway` | 入 `{ sandboxProfileId?, workspaceRunId? }`；返回工作区 handoff/绑定结果；描述中列出可选环境并带偏好提示 | 显式 `s.SandboxProfileID`（会话设置）优先于工具参数；私有/不存在/已取消共享/无效配置 Microsandbox ID 返回工具错误，不创建工作区、不改变原绑定，错误不含私有资产详情；个人对话未指定环境时可用共享环境（`ConversationSandboxes("")`）；合法 Microsandbox 冻结进 `SandboxSnapshot` 并保持 `driver="microsandbox"` | `internal/httpapi/assistant_workspace_open.go` |
| `ConversationSandboxDriver(driver string) bool`（内部 Go 契约） | domain / httpapi / runner 调用 → domain | 输入驱动字符串，输出对话工作区是否允许该驱动 | `microsandbox`、`docker`、`native`、`seatbelt`、`bwrap` 为 true；`local`、未知值 false | `internal/domain/assets.go:345` |
| `RunnerSandbox(profile)` / `CloneSandboxProfile(profile)`（内部 Go 契约） | engine 快照构造 → domain | 输入源 `SandboxProfile`，输出独立 `*RunnerSandboxSpec` / 深拷贝 profile | 返回值的 `Profile.Environment`、`Profile.Dockerfile.Files`、`Dockerfile.Files` 与输入源无共享引用；`Driver`、配额、环境变量键值与 Dockerfile 正文完全一致 | `internal/domain/assets.go` |
| `ValidateFrozenSandbox` / `workspaceSandboxProfile`（内部 Go 契约） | engine 工作区打开/节点执行 → domain / engine | 输入冻结 `Profile` / `Run` | 拒绝 `local`、Microsandbox 特权或只读根 FS、非法配额，以及冻结快照缺失 Microsandbox Dockerfile 内容；允许合法 Microsandbox 配额与历史低配额 Docker 快照；不把 `microsandbox` 经 `ResolveSandboxDriver` 转成其他类型 | `internal/domain/assets.go`、`internal/engine/workspace_preparation.go` |

### 分层与代码落点

遵循 `LoopForge/AGENTS.md`：不在 `Store` 上新增领域方法、不在代码内写迁移或 seed、不给 `Server` 挂新 handler 方法、不为其他领域 handler 定义跨域方法。前端实现前先阅读仓库根目录 `design.md` 的设计约定。

| 层或模块 | 本次职责 | 代码位置 |
| --- | --- | --- |
| Domain — 沙箱规则 | `ConversationSandboxDriver` 增加 `microsandbox`；`RunnerSandbox` 改用深拷贝；`ValidateResourceLimits` 放行 microsandbox 配额（保留旧下限与错误文案同步）；`ValidateFrozenSandbox` 拒绝 microsandbox 特权/只读根 FS；新增 `CloneSandboxProfile` / 内部 `cloneStringMap` | `internal/domain/assets.go` |
| Domain — Runner 规格兼容 | `RunnerSandboxSpec.UnmarshalJSON` 中旧 `environment.variables` 合并条件从“非 docker 的对话驱动”收紧为仅 native 家族（`native`/`seatbelt`/`bwrap`），排除 microsandbox | `internal/domain/runner.go` |
| Domain — 偏好校验 | `ValidAssistantWorkspaceDriver` 增加 `SandboxDriverMicrosandbox` | `internal/domain/assistant_preferences.go` |
| Repo — 对话沙箱校验 | `validateConversationSandbox` 增加 `case domain.SandboxDriverMicrosandbox`（Dockerfile 非空 + `ValidateSandboxAssets`），更新不支持驱动兜底文案；权限判断保持不变 | `internal/repo/conversation_sandbox.go` |
| HTTP — 会话创建与切换 | `session` PUT 新建分支中增加个人对话非空 `sandboxProfileId` 的 403 短路及精确文案；`sessionSandbox` 逻辑不变 | `internal/httpapi/assistant_session.go`（`internal/httpapi/assistant_sandbox.go` 不改逻辑） |
| HTTP — 偏好接口 | 更新 `workspaceDriver` 非法值的 400 中英文错误文案以包含 `microsandbox`；保留 `*string` 省略兼容 | `internal/httpapi/assistant_preferences.go` |
| HTTP — 工作区候选与工具 | `conversationSandboxKind` 显式三分支；`workspaceSandboxGuide` 增加 Microsandbox 偏好文案；第 522 行不支持驱动错误文案同步更新 | `internal/httpapi/assistant_workspace_open.go` |
| HTTP — 其他驱动文案对齐 | 仅把错误提示中的“Docker 或 native 沙箱”更新为含 Microsandbox 的表述（判断函数本身因 `ConversationSandboxDriver` 扩展自动生效，逻辑不改） | `internal/httpapi/assistant_execution.go:173`、`internal/httpapi/assistant_process.go:155`（以及 `internal/runner/conversation.go:42` 文案，可选） |
| Engine — 快照构造与深拷贝 | `resolveSandbox` 对 microsandbox 同样要求 Dockerfile 非空；`resolvedSandboxSnapshot` 深拷 `profile.Environment` 与 `dockerfile.Files`；`sandboxResourcesFromSnapshot` 复制 `Files` map | `internal/engine/run_environment.go` |
| Engine — 冻结快照读取校验 | `workspaceSandboxProfile` 在 `ValidateFrozenSandbox` 后增加 microsandbox `spec.Dockerfile` 内容非空检查 | `internal/engine/workspace_preparation.go` |
| Frontend — 选择器组件 | `SANDBOX_KINDS`、`SANDBOX_KIND_LABELS`、`sandboxDriverPresentation`、`sandboxKind`、`conversationSandboxOptions`（`section`、共享标注、稳定排序、失效项保留触发器提示）；`menuOptions` 透传 `section`/驱动图标/描述；选中 Microsandbox 渲染静态提示 | `chatbot/src/SandboxPicker.jsx` |
| Frontend — 选择器样式 | 静态提示的轻量布局样式（不改变现有 pill 交互尺寸、不遮挡顶栏） | `chatbot/src/sandbox-picker.css` |
| Frontend — 顶栏与状态 | 无需修改逻辑：`ExecutionMachinePicker` 自动获得 `Microsandbox` 驱动 label 与 `layers` 图标；确认 `useChat` 中 `workspaceSandbox` 与 `selectSandbox` 行为不变 | `chatbot/src/ExecutionMachinePicker.jsx`、`chatbot/src/useChat.js`、`chatbot/src/App.jsx`（核对即可） |
| Frontend — 设置页 | `ASSISTANT_WORKSPACE_DRIVERS` 改为 `['', '由 Agent 选择']`、`['microsandbox', 'Microsandbox']`、`['docker', 'Docker']`、`['native', '系统轻量隔离']` | `web/app/assistant-settings.js` |

**专项测试落点（新增或扩展，均沿用现有测试框架，不删除/跳过既有断言）：**

| 测试层 | 目标文件 | 覆盖要点 |
| --- | --- | --- |
| Go domain 单测 | `internal/domain/sandbox_microsandbox_test.go`、`internal/domain/assets_test.go`（或新增 `conversation_microsandbox_test.go`） | `ConversationSandboxDriver` 对 microsandbox true、local false；`ValidAssistantWorkspaceDriver` 四合法值 + `seatbelt`/`invalid` false；`RunnerSandbox`/`CloneSandboxProfile` 深拷贝双向隔离（改源 map 与改快照 map 互不影响，覆盖 nil/空 map）；`ValidateFrozenSandbox` 接受 microsandbox 配额、拒绝 microsandbox 特权/只读根 FS 与 `local`，保持 `TestValidateFrozenSandboxKeepsHistoricalLimits` 通过；`RunnerSandboxSpec.UnmarshalJSON` 对 microsandbox 不合并旧环境变量 |
| Go repo 单测 | `internal/repo/conversation_sandbox_test.go`（新增或并入既有测试文件） | `ConversationSandbox`/`ConversationSandboxes`：本项目与共享 Microsandbox 可见可选，`driver` 保持 `microsandbox`；私有其他项目沙箱拒绝且错误不含资产详情；缺 Dockerfile、特权等无效 Microsandbox 拒绝；`ConversationSandboxes("", ...)` 仍包含共享 Microsandbox（供个人对话自动选型） |
| Go httpapi 集成单测 | `internal/httpapi/assistant_sandbox_test.go`、`internal/httpapi/assistant_proposals_test.go`（或新增 `assistant_microsandbox_test.go`） | 基于 `chatSandboxFixture` 增加 Microsandbox 资产：新建项目会话经 `PUT /sessions/:id` 保存并 `GET` 回显；已有普通项目会话 `PUT /sandbox` 改选成功；共享 Microsandbox 可保存；私有/不存在/缺 Dockerfile ID 返回非 2xx 且原 `sandboxProfileId` 不变；新建个人会话对 Microsandbox/Docker/native/共享沙箱/不存在 ID 均返回 **403 + 精确文案** 且随后 GET 该 ID 404/列表无记录，省略或 `""` 200 正常创建；已有个人对话 `/sandbox` 403、通用 PUT 不改原绑定；偏好 PUT `microsandbox`/`docker`/`native`/`""` 200 且 GET 原样回读，`seatbelt`/`invalid` 400 原值不变，省略字段保留原值，用户 A/B 互不影响；`workbench_workspace_open` 提交私有/不存在 Microsandbox 失败且不创建工作区 |
| Go engine 单测 | `internal/engine/workspace_preparation_test.go`、`internal/engine/runner_sandbox_test.go`（或新增 `snapshot_deepcopy_test.go`） | `StartConversationWorkspace` / LOOP `startWorkflowDefinition` 生成 `SandboxSnapshot` 后修改源资产（名称、Dockerfile 正文、Files 键值增删改、Environment 增删改、配额）与偏好/会话选择，重新读取 run/复用工作区后快照逐字段不变；修改快照副本 `Environment`/`Dockerfile.Files` 不影响源资产；合法 microsandbox 冻结规格 `driver=="microsandbox"` 且通过 `workspaceSandboxProfile` 解冻；缺 `spec.Dockerfile` 的 microsandbox 快照被拒绝；Docker/native 快照回归不变 |
| chatbot Vitest | `chatbot/tests/sandbox-picker.test.jsx`（更新原 native 顺序断言以包含新顺序，并追加 microsandbox 用例）、`chatbot/tests/execution-machine-picker.test.jsx` | 开启入口前不可见（App 层已有 `environmentVisibility` 默认 false，可用组件/已有 App 测试验证）、首项「由 Agent 选择」、`section` 依次为 Microsandbox→Docker→系统轻量隔离且空组无 section 项、共享项含「共享」、驱动 `description` 正确；选中 microsandbox 出现精确文案「仅支持已就绪的 Microsandbox 执行机器。」并断言无额外 `fetch`/api 调用与定时器；重开回显 `sandboxProfileId` 对应名称与驱动；失效 ID 触发按钮显示「环境已不可用 · ID」；`projectId` 为空渲染为 null；`sandboxBusy`/`busy`/`readOnly`/`sandboxLocked` 禁用或锁定展示不变；`workspaceSandbox` 驱动为 microsandbox 时 `ExecutionMachinePicker` 使用 Microsandbox 展示 |
| webtest node:test | 新增 `webtest/tests/assistant-settings-microsandbox.test.mjs`（使用 `webtest/lib/load-app.mjs` 的 `loadApp` + `app.router.get/put` mock `/api/assistant/preferences`） | 「倾向的沙箱」`#assistantPrefsWorkspaceDriver` 四个 option 顺序为 `""`/`microsandbox`/`docker`/`native` 且文案精确；默认 `""`；选择 `microsandbox` 提交保存、重开回显，再改回 Docker 与「由 Agent 选择」均正确；mock 返回其他用户/不同值互不串扰；保存偏好过程不触发 probe/readiness 请求 |

### 非功能需求设计

| 需求 ID | 质量目标 | 设计响应 | 验证方式 |
| --- | --- | --- | --- |
| NFR-001（性能） | 选择与保存不查询机器状态/就绪数量、不新增轮询或定时器；偏好单次请求；快照深拷贝 O(n) 且无外部调用 | 选择器复用 `useChat` 已有的 `chat.sandboxes`（来自 `/api/sandboxes`），Microsandbox 静态提示纯本地条件渲染；保存走既有单次 `PUT`；偏好 GET/PUT 各一次请求且不查沙箱表、不探测机器；`cloneStringMap` 为线性内存拷贝，不访问 DB/网络 | 前端测试 spy 全局 `fetch`/api 与 `vi.useFakeTimers` 断言选中和保存前后无新增请求与定时器；Go 测试用 fixture 记录或包装验证 `ConversationSandbox`/偏好保存/快照创建不调用 readiness probe 函数 |
| NFR-002（安全与隐私；任务书正文引作“NFR-001 保护访问权限”） | 权限服务端独立校验；私有资产不可见不可选且错误不泄露其存在性；个人对话新建拦截；不误按 native/local 执行；快照访问受控且不泄露敏感配置到日志 | 1. `validateConversationSandbox` 与 `ConversationSandboxDriver` 服务端强制鉴权，不依赖前端 `s.projectId === project.id || s.shared`。<br/>2. 私有或不存在沙箱统一报 `请选择本项目或共享的沙箱配置`（不含 ID 与存在性差异）；Microsandbox 配置错误文案只含沙箱 ID/规则，不含环境变量值、Dockerfile 或构建上下文内容。<br/>3. 个人对话 403 短路发生在所有写库前；公共 `validateConversationSandbox` 允许共享资产保证个人对话 Agent 自动选型不被一刀切拒绝。<br/>4. `conversationSandboxKind` 独立 `microsandbox`、`ResolveSandboxDriver` 对非 native 原样返回、`createDriverSandbox`/`conversation_process.go` 保持白名单拒绝未知运行时驱动、无 Dockerfile 或配方缺失直接报错，杜绝折叠为 native/local。<br/>5. 会话、运行与工作区快照读取沿用 `conversationReadScope`、`SetAssistantSessionWorkspaceRun`、Run 读取既有权限守卫（不在本需求放宽）。 | Go httpapi 测试分别以项目成员、只读成员、非项目成员/跨项目用户直调 `/sandbox`、`PUT /sessions/:id`、`workbench_workspace_open`，断言 4xx 与零状态变更；构造带敏感环境变量/文件的资产，断言错误响应不包含敏感值，并检查测试日志无敏感输出 |
| NFR-003（可用性与可靠性） | 保存原子性（失败原选择不变、不建工作区）；快照与源双向独立；复用/连续切换/失败回滚/省略参数保留原值等既有机制可靠延续；无就绪机器可选择保存 | 选择先校验后写库，写库走 `updateAssistantWorkspaceSettings` 事务与行锁；快照在创建瞬间完成 map 深拷贝（SSOT），不依赖源资产热更新；`bindConversationWorkspace` 的复用、`ownConversationWorkspace`、失败 `cancelUnpreparedConversationWorkspace` 与原绑定保留逻辑零改动；偏好 `WorkspaceDriver *string` 保留语义零改动 | Go 测试注入存储写失败（只读事务/错误 DB）、资产删除/取消共享、权限撤销，断言原配置不变；并发 `SetAssistantSessionSandbox` 与生成开启测试沿用既有测试并补 microsandbox 用例；AC-13/14 双向 map 修改测试 |
| NFR-004（兼容性、存储与工程约束） | Docker/native 全链路兼容；旧偏好值与省略字段兼容；历史快照正常读取；零迁移、遵循 `AGENTS.md` 分层；在指定分支实施并按 AC 记录真实证据 | 不动 Docker/native 分支校验与 `ValidateResourceLimits` 旧下限；偏好默认 `""` 不变；`UnmarshalJSON` 旧逻辑仅保留给 native 家族；无表结构变更；代码变更点严格归属 `domain`/`CatalogRepo`/`assistantHandlers`/`web`/`chatbot` 既有文件；分支 `feature/requirement-8-20261230-0754` 基于 `dev` `aa40908` | `make test`、`npm --prefix chatbot test`、`npm --prefix webtest test` 全量/定向执行并如实记录通过/失败/受限项；按 AC-01～AC-15 逐项记录测试名、断言与证据；PR 目标分支 `dev`，不自动合并 |

## 需求追踪与实施约束

### 需求追踪与验证

| 需求 ID | 设计位置 | 验证方式 | 状态 |
| --- | --- | --- | --- |
| FR-003-01（R1 / US-001） | 方案概览流程 1；D2、D3；`chatbot/src/SandboxPicker.jsx`、`sandbox-picker.css` | chatbot Vitest 分组/空组/共享标注/静态提示与零探测测试 + 服务端会话回显测试 | 已覆盖 |
| FR-003-02（R2 / US-001） | D9；`sandboxDriverPresentation` 与既有 `ExecutionMachinePicker` / `workspaceSandbox` 数据源；锁定与失效引用分支 | `chatbot/tests/sandbox-picker.test.jsx`、`execution-machine-picker.test.jsx` 验证冻结驱动展示、不可用提示与无新增提示组件 | 已覆盖 |
| FR-003-03（R3 / US-002） | 方案概览流程 4；D6；`assistant_preferences` 领域/HTTP、`assistant-settings.js` | Go 偏好接口表驱动测试（含合法/非法/省略值、A/B 用户隔离）+ webtest `loadApp` 下拉选项与保存回显测试 | 已覆盖 |
| FR-003-04（R6 / US-003） | 方案概览流程 2、5；D1、D4、D8；`domain`、`repo`、`httpapi`、`engine` 对应函数 | domain/repo/httpapi/engine 测试：独立识别 `microsandbox`、拒绝私有与无效资产、候选不被 nativeAvailable 过滤、`UnmarshalJSON` 不合并旧环境变量 | 已覆盖 |
| FR-003-05（R4 / US-004） | 方案概览流程与代码片段（流程 3）；D4、D5；`internal/httpapi/assistant_session.go` | Go httpapi 测试：四类及共享/无效 ID 新建个人对话 403 + 精确文案且不建会话，空串/省略正常创建，个人对话无选择器，自动选型仍可用共享环境 | 已覆盖 |
| FR-003-06（R5 / US-005） | 方案概览流程与代码片段（流程 6）；D7、D8；`RunnerSandbox`、`CloneSandboxProfile`、`resolvedSandboxSnapshot`、`ValidateFrozenSandbox`、`workspaceSandboxProfile` | domain 深拷贝单测 + engine 快照冻结/重读逐字段比对与双向 map 修改测试 + 无权访问/敏感值不外泄测试 | 已覆盖 |
| AC-01 | D2；`SANDBOX_KINDS` 顺序与 `section` | chatbot 测试：选择器默认隐藏（现有开关逻辑）→ 开启后首项 `""`「由 Agent 选择」，section 顺序 `Microsandbox`→`Docker`→`系统轻量隔离`，仅 Microsandbox 时仅 1 个分组 section | 已覆盖 |
| AC-02 | 流程 2、3；`session` PUT 新建项目分支 | Go httpapi 测试 + chatbot 测试：新建项目对话选 Microsandbox 保存并重新打开，会话 `sandboxProfileId` 与选择器显示一致 | 已覆盖 |
| AC-03 | 流程 2、`bindConversationWorkspace` 既有生效时机；`sessionSandbox` | Go httpapi 测试改选成功；既有工作区复用/切换测试回归确认不强制立即切换、无待生效标识/弹窗 | 已覆盖 |
| AC-04 | `conversationSandboxOptions` 过滤与共享标注；`validateConversationSandbox` 权限 | chatbot 测试共享项出现在 Microsandbox 组且含「共享」；Go 测试共享沙箱选择保存成功 | 已覆盖 |
| AC-05 | D4；`validateConversationSandbox` 权限与配置校验 | Go httpapi 测试：前端列表无私有项（组件层验证），直调提交其他项目私有 ID、不存在 ID、缺 Dockerfile ID 均被拒绝（非 2xx），原 `sandboxProfileId` 与工作区绑定不变，错误不含私有资产详情 | 已覆盖 |
| AC-06 | D3；静态提示本地渲染 | chatbot 测试：无就绪机器 mock 下选择并保存成功，展示「仅支持已就绪的 Microsandbox 执行机器。」，网络 spy 断言无就绪/探测请求或轮询；Go 测试保存路径不查 Runner | 已覆盖 |
| AC-07 | D9；`sandboxDriverPresentation("microsandbox")` 与 `workspaceSandbox` 冻结源 | chatbot `ExecutionMachinePicker`/`SandboxPicker` 测试 + Go 测试冻结快照 `driver=microsandbox`，源资产改名后活跃工作区顶栏仍显示冻结名称与 Microsandbox | 已覆盖 |
| AC-08 | D6；偏好下拉与接口 | webtest 下拉顺序、默认与修改/重开回显测试 + Go `PUT`/`GET` 测试 | 已覆盖 |
| AC-09 | D6；`assistant_preferences.user_id` PK 与按 `user.ID` 读写 | Go 测试用户 A 存 `microsandbox`、用户 B 存 `native`/`""` 互不影响，A 跨项目读取保持 `microsandbox` | 已覆盖 |
| AC-10 | 既有 `SandboxPicker` `!chat.projectId` 返回 null；D5 公共校验不一刀切 | chatbot 测试个人对话（开启显示开关后）不渲染选择器；Go 测试个人对话未指定沙箱正常创建并可通过 Agent 打开共享环境 | 已覆盖 |
| AC-11 | D5；新建个人会话 403 短路 | Go 表驱动 httpapi 测试：microsandbox、docker、native、共享资产（另加不存在 ID）新建个人对话均 403、body error 精确等于约定文案、GET 404/列表无记录 | 已覆盖 |
| AC-12 | 既有锁定机制（`sessionSandbox` 403 预检、`updateAssistantWorkspaceSettings` 409 生成锁、`SandboxPicker` disabled/locked） | 既有锁定测试回归 + 补充以 Microsandbox 为目标 ID 的任务会话（`runId` 非空）、共享只读、生成中对话切换拒绝测试，拒绝后原绑定不变 | 已覆盖 |
| AC-13 | D7、D8；快照深拷贝与冻结读取 | Go engine/domain 测试：分别基于三类驱动创建工作区与 LOOP run，修改源名称、驱动、Dockerfile、Files、Environment、CPU/内存/存储、依赖缓存，修改偏好与对话选择，重读快照逐字段不变 | 已覆盖 |
| AC-14 | D7；`cloneStringMap` 双向隔离 | Go domain/engine 测试分别修改源与快照的 `Environment` 与 `Dockerfile.Files`（增/删/改键值），断言另一方完全不变（覆盖 microsandbox、docker、native Environment） | 已覆盖 |
| AC-15 | D1、D8；保留 Docker/native 既有分支 | 全量回归 `make test`、`npm --prefix chatbot test`、`npm --prefix webtest test` 及 Docker/native 选择、切换、复用、历史快照解冻专项用例 | 已覆盖 |
| NFR-001 | 非功能设计表 NFR-001 | 前端零额外请求/零定时器断言；Go 测试无 readiness 调用断言 | 已覆盖 |
| NFR-002（安全权限，含任务书“NFR-001”引用） | 非功能设计表 NFR-002；D4、D5、D10 | 越权矩阵 httpapi 测试、敏感字段不出现在错误/日志的断言、无 native/local 降级路径代码审查 | 已覆盖 |
| NFR-003 | 非功能设计表 NFR-003；事务边界表 | 存储失败/资产失效/权限撤销/并发测试与故障注入测试 | 已覆盖 |
| NFR-004 | 非功能设计表 NFR-004；实施约束 | 全量测试命令执行与分支 diff 检查、迁移零变更检查 | 已覆盖 |

### 实施约束

1. **分支与工作区约束**
   - 仓库目录为 `./LoopForge`，当前已检出分支 `feature/requirement-8-20261230-0754`，HEAD 为 `dev` 基线 `aa40908` 且工作区干净。实现阶段直接在该分支开发，保留任何已有未提交改动；不得强推或未经任务授权合并主分支。
   - 验收完成后向 `dev` 发起 PR，PR 描述附 `Co-Authored-By` 与 `🤖 Generated with [Claude Code](https://claude.com/claude-code)` 等平台约定尾注（遵循会话系统提示），不自动合并。
   - 本设计文档只放运行工作区根目录 `docs/spec/design.md`，不写入 `LoopForge/docs/spec/`；实现阶段若 LOOP 要求将仓库内 `plan.md` 等文档归档到 `LoopForge/docs/spec/issue-N/`，按后续节点任务书约定执行。

2. **实施顺序建议（供 `plan.md` 拆任务，非任务清单替代）**
   - **第 1 步（领域原语与不变量）**：先落 `internal/domain` 中的 `ConversationSandboxDriver`、`ValidAssistantWorkspaceDriver`、`CloneSandboxProfile` + `RunnerSandbox` 深拷贝、`ValidateResourceLimits`/`ValidateFrozenSandbox` 调整、`RunnerSandboxSpec.UnmarshalJSON` native 限定。
     → 验证：domain 定向单测（含既有 `TestValidateFrozenSandboxKeepsHistoricalLimits`、`TestRunnerSandbox...` 与新增深拷贝/驱动用例）通过。
   - **第 2 步（存储与 HTTP 校验链路）**：落 `CatalogRepo.validateConversationSandbox`、会话 PUT 新建个人 403 短路、偏好 PUT 文案、`conversationSandboxKind`/`workspaceSandboxGuide` 及相关错误文案对齐。
     → 验证：`internal/repo` 与 `internal/httpapi` 定向测试通过（私有拒绝不改原绑定、个人 403 不建会话、偏好兼容）。
   - **第 3 步（引擎快照生成与解冻）**：落 `internal/engine/run_environment.go`（`resolveSandbox`、深拷贝 `resolvedSandboxSnapshot`/`sandboxResourcesFromSnapshot`）与 `workspace_preparation.go` 的 microsandbox 冻结配方校验。
     → 验证：`internal/engine` 快照与工作区复用测试通过，确认改源资产不影响已冻结实例。
   - **第 4 步（前端）**：落 `chatbot/src/SandboxPicker.jsx` + `sandbox-picker.css` 与 `web/app/assistant-settings.js`。注意先读仓库根 `design.md`，沿用 `SelectMenu` 的 `section` 和既有 HarnessIcon；不修改 `useChat`/`ui.jsx` 的核心结构。
     → 验证：`npm --prefix chatbot test`（如缺少 `node_modules` 按 Makefile 先 `npm --prefix chatbot ci --include=dev --no-audit --no-fund`）、`npm --prefix webtest test`。
   - **第 5 步（集成回归与证据归档）**：运行 `make test`（Go 全量，`GOCACHE=/tmp/agentflow-gocache`）与上述前端测试命令；核对 `internal/httpapi/assistant_workspace_open_test.go`、`assistant_sandbox_test.go`、`assistant_proposals_test.go` 等既有测试中若有断言旧扁平顺序或旧文案的地方，按新需求语义审慎更新断言而非跳过测试。按 AC-01～AC-15 逐项登记证据与受阻项；明确标注“Microsandbox 虚拟机实际构建/启动”不在本次验证范围（FR-007/008）。

3. **兼容与安全红线（评审检查清单）**
   - 全局搜索确认没有遗留“非 docker 即 native”的对话沙箱判断（重点 grep `sandboxKind`、`conversationSandboxKind`、`!= domain.SandboxDriverDocker`、`ConversationSandboxDriver` 的所有调用点）。
   - 确认 `runnerSandboxSpec`（`runner_dispatch.go`）和 `node_execute.go` 中冻结读取链路对合法 Microsandbox 快照不会因 `ValidateFrozenSandbox` 拒绝配额；同时绝不调用 `ResolveSandboxDriver` 把 `microsandbox` 改成其他值。
   - 日志和错误信息禁止打印 `profile.Environment` map 值、`Dockerfile.Content` 或 `Dockerfile.Files` 内容；私有沙箱拒绝文案不得包含私有沙箱名称、ID 或项目信息。
   - 不改动 `AGENTS.md` 禁止的事项：不在 `Store` 加方法、不在 `Open()` 加 seed/业务迁移、不给 `Server` 挂 handler、不为多个领域在一个文件混挂 receiver。
