# Design: FR-002 在 LOOP 与项目仓库中选择 Microsandbox

- 平台工作项：`loop-forge-fr-002-microsandbox-selection`
- 仓库：LoopForge（github:manzusaka/LoopForge），基线分支 `dev`，工作分支 `feature/requirement-6-20261230-0235`（目标 PR 指向 `dev`，不自动合并）
- 依据：已审核通过的 `requirement.md`（SPEC v0.1，R1～R6、US-001～US-004、AC-01～AC-18、NFR-001～NFR-004）及人工审核批准记录；21 项澄清决定均已确认。原型 `microsandbox-product-prd-v0.2.md` 与 `web.zip` 未随工作区提供，以需求正文为准。
- 本次产物仅为开发方案 `design.md`，不修改 `LoopForge/` 源码；下述文件与行号均基于当前 `origin/dev`（`babb1887`）及 FR-001 分支（`bd3c96c9`）实读核对。

## Context

### 已核对的代码现状（`origin/dev` = `babb1887`）

- **数据形态（无需 schema 变更）**：`sandboxes`（`id/name/payload`）、`workflows`（`id/name/version/revision/status/payload/...`）、`repositories`（`id/project_id/name/payload/...`）的业务字段均序列化在 `payload` JSON 中（`internal/repo/catalog.go: putSandbox`、`putWorkflow`、`PutRepository`）。`WorkflowDefinition.SandboxProfileID` + `AutoSelectSandbox`（`internal/domain/workflow.go:211-213`）表示 LOOP 沙箱选择；`Repository.PreferredSandboxID`（`internal/domain/project.go:179`）表示仓库首选；`SandboxProfile.Shared` / `ProjectID` / `Driver` / `Privileged` 表示沙箱归属与共享。
- **LOOP 保存与共享链路**：
  - `PUT /api/workflows`（`internal/httpapi/catalog.go:1252`）已执行 `requireProjectWriter(c, v.ProjectID, previousProjectID)`（line 1283，同时校验目标项目与历史所属项目写权限）、`blockSharedScheduleUnshare`（line 1315，共享定时任务引用时阻止 LOOP 取消共享），并在 line 1374 调用 `h.repo.ValidateWorkflowSharing(v)`，最后 `h.repo.PutWorkflow(v)`（line 1404）。
  - `requireWorkflowSandbox`（line 1416）目前只在平台通用模板保存分支（line 1349）调用；普通 LOOP 仅靠 `ValidateWorkflowSharing` 与 `putWorkflow` 内存在性检查。
  - `ValidateWorkflowSharing`（`internal/repo/catalog_sharing.go:115`）当前校验：Auto 放行 → `sandboxProfileId` 必填 → 沙箱存在 → 非本项目且未共享拒绝 → `v.Shared && !profile.Shared` 直接报 `共享 LOOP 只能使用已共享的沙箱`。
  - `putWorkflow`（`internal/repo/catalog.go:745`）会调用 `normalizeWorkflowDefinition`（line 1264）：当 `!AutoSelectSandbox && SandboxProfileID == ""` 时**静默回填 `DefaultSandboxProfileID`（`generic-docker`）**，随后共享 LOOP 在 `putWorkflow` 中自动 `ShareAgent` 共享私有角色。`PutWorkflow`（line 671）在 `v.Shared` 时用 `r.DB.Transaction` + `catalog.deps = &deps{DB: tx}` 把共享 LOOP 与角色写入同一事务。
  - 其他 `PutWorkflow` 调用方：通用模板复制 `adoptGenericWorkflow`（`generic_workflows.go:64`，强制 `Shared=false`）、克隆 `clone`（`catalog.go:1694`，非通用强制 `v.Shared=false`，显式 `sandboxProfileId` 已用 `CatalogVisible` 校验，line 1666）、`ShareWorkflow`（`catalog_sharing.go:137`，被 `shareScheduleReference` 在共享定时任务发布事务中调用）、基线对齐 LOOP（`schedule.go:817`）、运行评估建议落地（`run_eval.go`）。定时任务发布预览还有既有阻塞提示（`internal/repo/shared_schedule_assets.go:275` 与 `shared_schedule_assets_test.go:419`、`webtest/tests/i18n-schedules.test.mjs:304` 锁定旧文案）。
- **沙箱目录与取消共享保护**：
  - `GET /api/sandboxes` 带 `projectId` 时用 `filterProjectCatalog`（`owner == projectID || shared`）过滤，不带 `projectId` 返回全部；`bootstrap` 返回全部 `sandboxes`。前端 `flows.js` 用 `catalogVisible(s.projectId, s.shared)`、`repo_drawer.js` 用 `profile.shared || profile.projectId === projectId` 做下拉过滤。
  - `PUT /api/sandboxes` 取消共享保护（`catalog.go:1065-1068`）调用 `sharedWorkflowUsesSandbox`（line 1107，检查 `workflow.Shared && !workflow.AutoSelectSandbox` 且 ID 匹配），旧提示为「该沙箱仍被共享 LOOP 引用，不能取消共享」。内置沙箱 `reserved` 始终禁止取消共享。前端沙箱页 `toggleAssetShare`（`web/app/assets.js:276`）直调该接口并在 `catch(e){toast(e.message)}` 展示后端错误。
- **仓库首选沙箱现状（含两个绕过缺口）**：
  - `repositories` 写接口（`catalog.go:117-128`）在 `body.PreferredSandboxID != nil || v.ProjectID != existing.ProjectID` 时才校验，且调用 `h.repo.ConversationSandbox` + `profile.Privileged` 检查。省略 `preferredSandboxId` 时直接继承 `existing.PreferredSandboxID` 且跳过校验（AC-13 绕过缺口 1）。
  - `ConversationSandbox`（`internal/repo/conversation_sandbox.go`）服务于对话工作区，驱动仅允许 `docker/native/seatbelt/bwrap`；把它扩展到 Microsandbox 会越界改变 FR-003 对话入口行为。
  - 仓库管理写权限为 `canManageProjectRepositories`（`catalog.go:29`，项目 Owner 或平台管理员），需求要求沿用既有安全限制，保持不变。
  - 前端 `web/app/repo_drawer.js`：`openRepoDrawer`（line 130）过滤 `['docker','native','seatbelt','bwrap']`，line 133 已插入「已不可用 · id」但**未加 `disabled`**；`repoDrawerPayload`（line 165-167）在未改动时 `delete payload.preferredSandboxId`；`saveRepoDrawer` 失败仅 toast 不关闭抽屉，输入天然保留。首选下拉旁已有 `.pa-fs-hint`（`web/index.html:1155`）。
- **前端 LOOP 两个入口现状**：
  - 下拉选项与值：`SOP_AUTO_SANDBOX = ' '`（空格哨兵）、`sopSandboxValue` / `sopSandboxLabel` / `sopSandboxOptionsHTML` / `sopSandboxChoices` / `setSOPSandboxChoice`（`web/app/flows.js:7-25, 1690-1697`）。选项文案目前只有名称（外加 `catalogForeign` 时的 `· 共享`），无驱动类型；`sandboxDriverLabel` / `sandboxDriverOption` 在 `web/app/assets.js:356-357`（FR-001 分支已扩展为支持 `microsandbox` → `Microsandbox`）。`hui-select`（`web/app/hui-select.js`）自动接管原生 `<select>` 并支持 `option.disabled`。
  - 流程设置：`#workflowSandbox`（`web/index.html:541`）在 `renderWorkflowMeta`（`flows.js:291-293`）填充，`.flow-field-hint`（`index.html:542`）为固定说明；`onchange` 在 `web/app.js:1271` 更新 `state.workflow`；保存入口 `#saveWorkflow` 与 `#flowSettingsQuickSave` 均调用 `saveWorkflow()`（`flows.js:1664`，`PUT /api/workflows`，失败仅 toast 并 rethrow，不重置 `state.workflow`）。
  - 创建向导：`#sopCreateSandbox` 与 `#sopSandboxHint`（`web/index.html:1026`）由 `syncSOPSandboxSelection`（`flows.js:1704`）渲染；当前默认取 `defaultSOPSandbox(choices, template?.sandboxProfileId)`（模板沙箱/本项目首个可用沙箱），无沙箱时禁用 select 和完成按钮；空白新建 `newWorkflow`（line 1734）也默认选 `defaultSOPSandbox()`；`createSOPFromWizard`（line 1800）对通用模板走 `POST /api/workflows/:id/clone`，其他走 `PUT /api/workflows`（强制 `shared:false`）。
  - 共享开关：目录卡片/菜单 `toggleShare('workflow', id, targetShared)`（`web/app/sops.js:26-55`）先弹通用「共享 LOOP / 撤回共享 LOOP」确认框，再直调 `PUT /api/workflows` `{...full, shared: !full.shared}`，成功后更新本地角色共享标识。
  - 前端请求工具 `api()`（`web/app.js:85-104`）在非 2xx 时抛出 `Error(body.error)` 并挂载 `err.code = body.code || ''`；`afConfirm({title, message, confirmText, cancelText})`（`web/app.js:288`）返回 `Promise<boolean>`；权限预检 `issueProjectWritable`（`web/app/issue-model.js:1`）区分非 viewer 成员。

### FR-001 / FR-004 依赖核对与缺口处理（2026-12-30 重新核对远端）

本节点再次执行 `git fetch origin` 与 `git ls-remote origin` 核对远端：

- 远端 `dev`（`refs/heads/dev`）仍为 `babb188766d38cae23a5f96eb09cf062e6ceaca9`，包含 FR-004 全部提交（`524e1ddc`…`ce45c68f`）与文档合并 `babb1887`。
- PR #3 远端引用 `refs/pull/3/head` 与分支 `origin/feature/requirement-2-20261228-1316` 均为 `bd3c96c9009c2f1b384fa71a34aae4edd89f207b`；`git merge-base --is-ancestor bd3c96c9 origin/dev` 不成立，`git branch -r --contains bd3c96c9` 仅命中需求 #2、#3 分支。**平台虽记录 PR #3 有合并记录，但 `origin/dev` 实际仍不含 FR-001 的 7 个提交（`c4401c90`…`bd3c96c9`）。**
- `origin/dev` 当前 `ValidateSandboxAssets` 只接受 `docker/native/seatbelt/bwrap`，`repo_drawer.js` 也只允许这四类驱动，直接基于 `dev` 无法实现本需求。
- 使用 `git merge-base`（`e66fbac1`）与 `git merge-tree --write-tree origin/dev origin/feature/requirement-2-20261228-1316` 实测：**合并退出码 0、零冲突文件**（生成树 `9cd54fab…`），FR-001 与 `dev` 上的 FR-004（主要在 runner 探测、`runner_microsandbox`、卡片展示）改动文件基本不重叠。
- FR-001 分支提供且本设计直接复用的能力：`SandboxDriverMicrosandbox = "microsandbox"`、`ValidateSandboxAssets` / `ValidateSandboxQuotas`（Microsandbox 需 Dockerfile、拒绝 `privileged:true` 与 `readOnlyRootFS:true`）、`SwitchSandboxProfile` / `SandboxDriverKey`、`SandboxReferences`（含 `Loop.Shared` 与 `Repository` 引用读模型）、`PutSandbox` 内部 `SwitchSandboxProfile` + `ValidateSandboxAssets` 校验链、`sandboxDriverLabel` 前端驱动名映射，以及 `GET /api/sandboxes/references`。
- FR-001 分支不包含 FR-002 的范围：仓库首选仍走 `ConversationSandbox`、共享 LOOP 绑定私有沙箱仍直接拒绝、取消共享提示仍是旧文案、无新建 LOOP 默认「由 Agent 选择」与失效引用服务端阻断。

处理方案（严格遵循需求「开发依赖核对与处理方案」）：在工作分支 `feature/requirement-6-20261230-0235`（基于最新 `origin/dev` 拉出）上先合并（或按既定顺序 cherry-pick）FR-001 的 7 个提交（`c4401c90`…`bd3c96c9`，实施前再次 fetch 复核远端 PR #3 是否已合入最新 `dev`；若已合入则直接用含 FR-001 的最新 `dev`），确认 FR-004 就绪探测代码与测试原样保留后再实现 FR-002。FR-002 不重复实现驱动、配额或 Dockerfile 校验，不改 `ConversationSandbox`，不在保存路径调用 FR-004 就绪探测。

## 设计范围与关键决策

### 设计范围

**Goals:**

- 在 LOOP 创建向导、流程设置「运行沙箱环境」与代码仓库编辑抽屉「首选沙箱」三个现有下拉中支持选择、修改、清空/回显本项目自有及其他项目已共享的 Microsandbox（同时保留 Docker、系统轻量隔离与已有有效选择）。下拉统一展示「名称 · 驱动类型（· 共享）」，新建 LOOP 默认「由 Agent 选择」，新建/未设置仓库默认「跟随 LOOP 的设置」，选中 Microsandbox 只展示静态提示「仅支持已就绪的 Microsandbox 执行机器。」（AC-01～AC-06、AC-15、AC-16）。
- 服务端在 LOOP 与仓库保存时独立校验最终生效沙箱引用、可见性（`CatalogVisible`）、权限与仓库非特权限制；覆盖仅改其他字段、直调 API、省略沙箱字段等路径，拒绝失效引用与他项目私有 ID，原配置不变（AC-05、AC-13、AC-14）。
- 实现所有支持共享沙箱类型通用的共享联动：三种共享场景弹指定确认框；确认后服务端重新校验权限并在**同一数据库事务**内完成私有沙箱共享与 LOOP 保存；未确认不自动共享；无共享权限返回指定文案；取消保留输入且不写入；任一写入失败整体回滚（AC-07～AC-10）。
- 更新取消共享引用保护文案并保留 LOOP 取消共享不改沙箱共享、内置资产与共享定时任务等既有保护；统一适用 Docker/native/Microsandbox 的失效引用禁用项展示与保存阻断；定时任务界面与保存逻辑零新增（AC-11、AC-12、AC-17、AC-18）。

**Non-Goals:**

- 不实现 FR-003 对话入口/对话工作区沙箱驱动放开（`ConversationSandboxDriver`、`validateConversationSandbox`、`ConversationSandboxes` 保持不变），不实现 FR-005 自动选型逻辑（仓库首选仍仅落库为软偏好，消费侧沿用既有逻辑/后续 FR 处理），不实现 FR-006 调度准入、排队、镜像构建或虚拟机执行变更。
- 不查询或新增 Microsandbox 就绪机器状态查询、就绪数量展示、轮询定时器或保存期探测（FR-004 就绪定义与探测代码零改动）。
- 不为定时任务新增沙箱配置字段、界面展示或专项校验；不放宽/收紧定时任务既有保存与共享发布保护。
- 不修改数据库表结构、迁移或 seed 脚本；不改变 `GET /api/sandboxes`、`GET /api/bootstrap` 的全量目录契约（下拉可见性由既有前端项目过滤 + 服务端保存强校验保证）；不修改非本需求入口（通用模板平台管理、版本回退、运行评估建议）的既有共享语义；不自动合并 PR。

### 关键决策

| 决策 | 理由与取舍 | 备选方案 | 风险与应对 |
| --- | --- | --- | --- |
| D1：先在工作分支合入 FR-001（`bd3c96c9`），复用其驱动与资产校验，再叠加 FR-002 | 远端 `origin/dev` 实测仍缺 Microsandbox 驱动；`merge-tree` 实测与 `dev` 零冲突。复用 FR-001 避免重写驱动/配额/Dockerfile 规则，同时保留 `dev` 的 FR-004 | 在 `dev` 上重写一份 Microsandbox 驱动校验（重复开发且违背需求约束）；rebase 改写 FR-001 已评审提交 | 风险：后续 PR #3 先合入 `dev` 导致提交号重复或历史分叉。应对：实施前重新 `fetch` 并用 `merge-base --is-ancestor` 判定；若已合入则仅基于最新 `dev`；PR 描述显式标注包含/依赖 PR #3，不自动合并 |
| D2：不复用 `ConversationSandbox` 校验仓库首选，新增独立的「项目可选沙箱引用」校验（可见性 + 驱动白名单 + 非特权） | `ConversationSandbox` 属于对话工作区（FR-003）契约，限制 docker/native 且检查 Dockerfile 文案面向对话；仓库首选需要允许 Microsandbox 且不能改动对话行为 | 在 `ConversationSandboxDriver` 中加入 microsandbox | 风险：误放开对话沙箱。应对：保留 `ConversationSandbox` 原样并加回归测试，仓库首选走独立校验函数 |
| D3：服务端最终引用校验放在写入事务内，且禁止服务端对空固定 `sandboxProfileId` 做默认值回填 | 消除「校验通过后沙箱被取消共享/删除」的 TOCTOU 窗口（AC-14）；`putWorkflow` 前的 `normalizeWorkflowDefinition` 会把空 ID 静默替换为 `generic-docker`，必须在进入写入前拦截（R3 禁止静默替换） | 只在 handler 事务外校验一次后调原 `PutWorkflow` | 风险：校验与写入间并发变更漏检。应对：在 `CatalogRepo` 新方法内用 `r.DB.Transaction` + `tx` 上的 `catalog` 副本重读沙箱并校验后再写 |
| D4：区分 LOOP 与仓库对「省略沙箱字段」的处理，但最终都必校验生效引用 | LOOP 有 `autoSelectSandbox` 布尔位：非 Auto 且省略/空 `sandboxProfileId` 一律拒绝（不继承、不回填），彻底堵住部分字段绕过；显式 `autoSelectSandbox:true` 视为明确改选「由 Agent 选择」（合法修复）。仓库是单值可选字段：省略时沿用 `existing.PreferredSandboxID`，但**不再跳过校验**，最终值无效即拒绝；显式 `""` 清空为「跟随 LOOP 的设置」合法 | 两者省略时都继承旧值 / 两者省略时都拒绝 | 风险：老客户端改 LOOP 名称时省略沙箱字段被拒。权衡：这正是 AC-13 R3.3 要求的防绕过语义；官方前端始终提交完整 LOOP 对象（仅后端新增 `confirmShareSandbox` 请求字段，不回填沙箱字段） |
| D5：`confirmShareSandbox` 作为请求级参数（原始 JSON 二次解析提取），不写入 `WorkflowDefinition` 持久化字段；原子共享与 LOOP 保存在同一 `CatalogRepo` 事务方法完成 | 前端确认后显式传 `confirmShareSandbox:true`；直调 API 未传则不自动共享（AC-07/AC-08/R2.8）。`WorkflowDefinition` 自带 `UnmarshalJSON`，若匿名嵌入外层 struct 会吞掉同级字段，因此先 `decode` 为 `json.RawMessage` 再分别反序列化。事务内先重读并共享沙箱再走 `putWorkflow`，失败整体回滚（含 `putWorkflow` 内角色自动共享） | 给 `WorkflowDefinition` 加 `confirmShareSandbox` 字段持久化；或先调 `PUT /api/sandboxes` 再调 `PUT /api/workflows` 两步请求 | 风险：持久化确认位会被后续保存误用；两步请求无法原子回滚。应对：请求字段不落库，事务内完成所有写入 |
| D6：保留 `ValidateWorkflowSharing` / `ShareWorkflow` 对未确认私有沙箱的拒绝语义，新方法封装「已授权确认」路径 | `ShareWorkflow` 被共享定时任务发布（`shareScheduleReference`）复用，`ValidateWorkflowSharing` 报错文案被 `shared_schedule_assets_test.go:419` 与 `i18n-schedules.test.mjs:304` 断言锁定；保留它们可保证 AC-18 定时任务零回归 | 直接改 `ValidateWorkflowSharing` 自动共享私有沙箱 | 风险：发布共享定时任务时未经沙箱确认自动共享沙箱。应对：`ValidateWorkflowSharing` 保留原契约（补齐统一可见性判定），仅 `workflows` PUT 走带确认与权限的新事务方法 |
| D7：沙箱共享权限判定沿用既有沙箱写权限语义（非内置沙箱 = 沙箱所属项目写权限；内置/reserved = 平台管理员），并限制只能联动共享本 LOOP 项目拥有的私有沙箱 | 与 `assetWriteGuard`/`allowAssetWrite` 对 `PUT /api/sandboxes` 的权限模型一致（SSOT）；避免跨项目沙箱被联动修改；无权限返回 `apperr.Forbidden` + 指定文案，前端直接 toast 该文案 | 用「拥有 LOOP 编辑权限即可共享任意绑定沙箱」 | 风险：测试场景「有 LOOP 编辑权但无沙箱共享权」需可独立触发。应对：权限判定抽为 handler 侧纯函数/闭包传入事务方法，可单测注入 false，也可用内置沙箱规则做集成覆盖 |
| D8：下拉统一用一个纯函数生成「名称 · 驱动类型（· 共享）」与禁用失效项；选中失效时保留原 ID 并在 `<option disabled selected>` 展示「已不可用 · 原沙箱ID」，不复用 `sopSandboxLabel` 改变摘要文案 | 原生 `<select>` 选中 disabled 选项会显示其文案但用户无法再次选回，`hui-select` 已支持 `option.disabled`；两入口共用同一 label/options 构造函数保证一致；不改 `sopSandboxLabel` 避免流程摘要/头部 chip 文案回归 | 失效时直接插入可选 option（现状）；或用独立弹窗展示失效 | 风险：hui-select 缓存未刷新。应对：沿用现有 `innerHTML` + `select.value` 赋值方式（hui-select 已有属性/value 同步与 MutationObserver），webtest 断言原生 option 的 `disabled` 与 `value` |
| D9：前端共享确认触发条件统一收敛为单一谓词 `wf.shared && !wf.autoSelectSandbox && sandbox && !sandbox.shared`，同时覆盖 `saveWorkflow`、`createSOPFromWizard` 与目录 `toggleShare` | 三种业务场景（新建共享选私有、私有转共享已绑私有、共享改选私有）在逻辑上完全等价于该谓词，无需写三个分支；目录 `toggleShare` 也是「私有 LOOP 转共享」入口，必须一并覆盖 | 分别在三种交互路径手写触发判断 | 风险：遗漏目录卡片/菜单共享入口导致弹窗被绕过（服务端仍会 409 拒绝）。应对：三处前端入口复用同一个 `confirmSandboxShareIfNeeded` helper，服务端做最终兜底 |
| D10：静态提示与失效提示复用现有 hint 区域（补齐元素 id），不新增请求与定时器；`err.code` 驱动并发失效后的选项刷新 | 需求明确文案与「不查询实时机器状态」；`api()` 已把响应 `code` 放到 `err.code`，后端用 `apperr.With("code", "sandbox-reference-unavailable")` 即可精确触发前端刷新沙箱列表而无需匹配多语言文案 | 正则匹配错误文案触发刷新；新增独立沙箱状态查询接口 | 风险：正则脆弱或误刷新覆盖用户输入。应对：只在刷新后重建 `<option>` 并尽量保持当前选择值，绝不改写表单其他字段或 `state.workflow` 的用户修改 |

### 未决问题

| 问题 | 影响或阻塞项 | 决策方 | 状态 |
| --- | --- | --- | --- |
| 无（需求 21 项澄清决定已全部确认；FR-001 未进 `origin/dev` 的依赖缺口按「开发依赖核对与处理方案」既定分支策略解决，实施前再 fetch 复核即可，无需产品决策） | 无阻塞项 | — | 已明确 |

## 方案概览

整体在既有四层结构（`web` → `internal/httpapi` → `internal/repo` → `internal/domain` + MySQL/SQLite `payload` JSON）内做最小改动：

1. **依赖整合**：基于最新 `origin/dev`（含 FR-004）的工作分支合入 FR-001 提交，使 `microsandbox` 成为合法驱动、沙箱资产具备配额/权限/构建上下文校验、`sandboxDriverLabel` 支持 `Microsandbox`。FR-004 的就绪探测模块与保存路径完全隔离。
2. **读取与展示（前端）**：两个入口从既有 `state.data.sandboxes`（刷新时调既有 `GET /api/sandboxes`）过滤可选沙箱：
   - LOOP：`sopSandboxChoices()` 维持 `s.id && catalogVisible(s.projectId, s.shared)`（本项目自有、他项目已共享及平台全局资产；他项目私有被过滤不可见）。
   - 仓库：过滤 `projectId` 本项目或 `shared` 的、驱动属于 `docker/native/seatbelt/bwrap/microsandbox` 且 `!privileged` 的沙箱。
   - 统一 label：`${name} · ${driverLabel}`，非本项目来源（`catalogForeign(s.projectId)`）追加 ` · 共享`；默认项分别为「由 Agent 选择」（`SOP_AUTO_SANDBOX`）与「跟随 LOOP 的设置」（`""`）。
   - 当前已选固定引用不在可选列表中时，追加并选中 `<option value="原ID" disabled>已不可用 · 原ID</option>`，绝不静默改选。
   - `onchange` / 渲染时按选中项驱动类型更新 hint：Microsandbox → 仅展示 `仅支持已就绪的 Microsandbox 执行机器。`；普通有效选择 → 原默认说明；失效引用 → 展示请重新选择提示。
3. **保存前交互与请求（前端）**：
   - 保存前先跑统一失效检查：LOOP 非 Auto 且选中项不在有效可选项中 → toast/inline 提示并 return（不发请求）；仓库首选非空且不在有效可选项中 → 同样阻止。仓库抽屉始终显式提交 `preferredSandboxId`（包括 `""`）。
   - 满足共享联动谓词时 `await afConfirm({title:'确认共享沙箱', message:'其他项目将可以使用该沙箱。', confirmText:'确认共享并保存', cancelText:'取消'})`；取消直接返回，保留全部编辑内容与后端原状态；确认在请求 JSON 顶层附带 `confirmShareSandbox:true`。
   - 保存失败（403/400/409）：保留表单/`state.workflow` 输入并 toast 服务端 `error` 文案；若 `err.code === 'sandbox-reference-unavailable'`，异步 `GET /api/sandboxes` 刷新 `state.data.sandboxes` 后仅重绘下拉选项（原失效值继续以禁用项展示）并提示重新选择。保存成功后若发生联动共享，本地同步 `sandbox.shared = true`（或刷新沙箱列表）避免重复弹窗。

关键后端流程（`PUT /api/workflows` 普通项目 LOOP 分支）：

```mermaid
sequenceDiagram
    participant U as 前端（向导/流程设置/共享入口）
    participant H as catalogHandlers.workflows
    participant R as CatalogRepo（事务方法）
    participant DB as DB（sandboxes / workflows 等）

    U->>U: 本地校验最终引用有效 + 共享联动谓词判断
    alt 触发共享联动
        U->>U: afConfirm（取消则终止，不发请求）
    end
    U->>H: PUT /api/workflows（含完整 LOOP JSON + 可选 confirmShareSandbox）
    H->>H: requireProjectWriter + 既有字段/凭据/角色/共享任务保护校验
    H->>R: PutWorkflowWithSandboxSharing(raw, v, confirmShare, canShare)
    R->>DB: BEGIN TRANSACTION
    R->>DB: tx 内重读沙箱 profile（MySQL 行锁）
    alt AutoSelectSandbox
        R->>R: SandboxProfileID = ""，无需沙箱校验
    else 固定沙箱
        alt 不存在 / !CatalogVisible / 空 ID（含省略字段）
            R->>DB: ROLLBACK
            R-->>H: apperr.Invalid + code=sandbox-reference-unavailable（不泄露私有详情）
            H-->>U: 400 拒绝，原数据不变
        else v.Shared && !profile.Shared
            alt !confirmShare
                R->>DB: ROLLBACK
                R-->>H: apperr.Conflict + code=sandbox-share-confirmation-required
                H-->>U: 409 拒绝，不自动共享
            else !canShare(profile)
                R->>DB: ROLLBACK
                R-->>H: apperr.Forbidden（指定无共享权限文案）
                H-->>U: 403 拒绝，两者不变
            else
                R->>DB: PutSandbox(profile.Shared=true)
            end
        end
        R->>DB: 复用 ValidateWorkflowSharing 可见性校验 + putWorkflow（含角色共享/版本检查）
        alt 任一步失败
            R->>DB: ROLLBACK（沙箱、LOOP、角色共享全部回滚）
            R-->>H: error
        else 全部成功
            R->>DB: COMMIT
            R-->>H: 成功
        end
    end
    H-->>U: 200 最新 LOOP（前端更新 state 并回显）
```

仓库保存（`POST|PUT /api/repositories`）走较轻的同类事务路径：解析最终 `PreferredSandboxID`（显式指针值优先；省略时取 `existing.PreferredSandboxID`；新建缺省为 `""`），在同一事务内调用仓库首选校验（非空时：存在、`CatalogVisible`、非特权、驱动属于 LOOP/仓库支持的类型）通过后 `PutRepository` 落库，无需任何确认字段或沙箱共享写操作。

## 组件与依赖

| 组件 | 职责与数据归属 | 对外能力 | 依赖 | 代码位置 |
| --- | --- | --- | --- | --- |
| 沙箱领域校验（复用 FR-001） | `SandboxProfile`、驱动常量 `SandboxDriverMicrosandbox`、`ValidateSandboxAssets`、`SwitchSandboxProfile` / `SandboxDriverKey`；驱动与配额规则唯一权威来源 | 纯函数校验与驱动归一化，不查 Runner/探测 | `internal/domain` | `internal/domain/assets.go`、`internal/domain/sandbox_switch.go`（FR-001 合入） |
| 目录可见性与引用领域规则 | `CatalogVisible` 可见性谓词（既有）；新增 LOOP/仓库沙箱引用校验纯函数（或在校验 helper 中组合） | 判定沙箱对目标项目是否可见、仓库首选是否合法（非特权 + 允许驱动） | `domain.SandboxProfile`、`domain.CatalogVisible` | `internal/domain/catalog.go`（只读复用）；新增纯函数建议放 `internal/domain/assets.go` 或独立小文件 `internal/domain/sandbox_selection.go` |
| `CatalogRepo` 沙箱/LOOP/仓库写入 | 拥有 `sandboxes`、`workflows`、`repositories` 表及 `payload` JSON；事务内重读引用、共享沙箱（复用 `PutSandbox`）、保存 LOOP（复用 `putWorkflow`）或仓库（`PutRepository`） | `ValidateProjectSandboxReference`（或等价 repo 校验方法）、`PutWorkflowWithSandboxSharing`、`PutRepositoryWithSandboxCheck`（命名可在实现时微调，职责不变） | gorm `*gorm.DB`（`r.locking`、`r.DB.Transaction`）、FR-001 `PutSandbox`、`putWorkflow` | `internal/repo/catalog.go`、`internal/repo/catalog_sharing.go`（`ValidateWorkflowSharing` / `ShareWorkflow` 保留） |
| 对话沙箱校验（不改） | 对话工作区沙箱契约 `ConversationSandbox` / `validateConversationSandbox` | 仅供对话相关链路使用；仓库首选改后不再调用它 | 无改动 | `internal/repo/conversation_sandbox.go`（本需求不改逻辑） |
| `catalogHandlers`（LOOP / 仓库 / 沙箱 HTTP） | 解析请求与确认位、执行既有项目写权限与资产保护、组装 `canShareSandbox` 权限闭包、映射统一错误响应与 `code`；取消共享文案更新 | `PUT /api/workflows`、`POST /api/workflows/:id/clone`（保持私有克隆）、`POST\|PUT /api/repositories`、`PUT /api/sandboxes` | `CatalogRepo` 新方法、`requireProjectWriter`、`canManageProjectRepositories`、`projectWriterAllowed` / `isPlatformAdmin`、`apperr` | `internal/httpapi/catalog.go`（`workflows` PUT 分支 line 1252+、`repositories` line 80-128/344、`sandboxes` PUT、`clone` line 1630+） |
| 共享权限守卫（复用） | `requireProjectWriter`、`projectWriterAllowed`、`isPlatformAdmin`、`canManageProjectRepositories`；与 `allowAssetWrite` 对沙箱共享权限的定义对齐 | HTTP 权限守卫与布尔判定（不依赖 UI 隐藏） | `deps.repo` | `internal/httpapi/project_write_access.go`、`internal/httpapi/catalog.go:27-40` |
| LOOP 下拉与提示共享 helper（前端） | 沙箱选项 label、有效选项列表、失效 `<option disabled>` 渲染、驱动类型静态提示文案、共享联动确认弹窗与请求字段包装；无持久数据 | 纯函数/DOM helper 供 `flows.js`、`repo_drawer.js`、`sops.js` 调用 | `state.data.sandboxes`、`catalogVisible` / `catalogForeign`、`sandboxDriverLabel`（FR-001）、`lfT`、`afConfirm` | 建议放 `web/app/sops.js` 或 `web/app.js`（加载早于 `repo_drawer.js` 与 `flows.js`），避免新增 `<script>` 标签与跨文件加载顺序问题；label 内部调用 `sandboxDriverLabel`（运行时已加载） |
| LOOP 创建向导与流程设置（前端） | `#sopCreateSandbox` / `#sopSandboxHint`（向导）与 `#workflowSandbox` / `#workflowSandboxHint`（流程设置）的默认值、回显、静态提示、保存拦截、确认与并发失效刷新 | 用户交互、`PUT /api/workflows`、`POST /api/workflows/:id/clone`、`GET /api/sandboxes` | 共享 helper、`api`、`afConfirm`、`state.workflow` | `web/app/flows.js`（`renderWorkflowMeta`、`saveWorkflow`、`sopSandboxOptions*`、`syncSOPSandboxSelection`、`newWorkflow`、`createSOPFromWizard`）、`web/app.js:1271`（`onchange`）、`web/index.html`（hint id） |
| LOOP 目录共享入口（前端） | `toggleShare('workflow', ...)` 在转共享且绑定私有沙箱时接入统一确认与 `confirmShareSandbox`，成功后同步本地沙箱/角色共享状态 | `PUT /api/workflows`（带 `confirmShareSandbox`）、`GET /api/sandboxes`（刷新后） | 共享 helper、`catalogItemFull` | `web/app/sops.js`（`toggleShare` line 26-55） |
| 代码仓库编辑抽屉（前端） | `preferredSandboxId` 选项过滤、label、失效禁用项、静态提示、保存必传 `preferredSandboxId`、本地阻断与并发失效选项刷新 | `POST\|PUT /api/repositories`、`GET /api/sandboxes`（失效刷新） | 共享 helper、`repoDrawerState`、`toast` | `web/app/repo_drawer.js`（`openRepoDrawer`、`repoDrawerPayload`、`saveRepoDrawer`、`bindRepoDrawer`）、`web/index.html:1155`（hint id） |
| 沙箱管理共享开关（复用，仅文案随服务端） | `toggleAssetShare` 直调 `PUT /api/sandboxes`，取消共享被拒时 `toast(e.message)` 展示新文案 | `PUT /api/sandboxes` | 服务端 409 错误文案 | `web/app/assets.js:276-290`（逻辑不改） |

## 实现方案

### DDD 建模

#### 限界上下文与模型归属

本需求位于既有「资产目录（Catalog）」限界上下文内，不新建子域或限界上下文；跨对象的一致性（沙箱共享 + LOOP 保存）由 `CatalogRepo`（同时拥有 `sandboxes`、`workflows`、`repositories`）在单一事务内保证，符合 AGENTS.md「领域 Repo 拥有 sandboxes/workflows/repositories，写方法归属 `CatalogRepo`」的规则。

| 上下文或组件 | 拥有的概念与数据 | 对外能力 | 依赖 |
| --- | --- | --- | --- |
| 沙箱资产（Catalog / SandboxProfile） | `SandboxProfile.ID/ProjectID/Shared/Driver/Privileged/ReadOnlyRootFS/Dockerfile/Quotas`；驱动合法性与 Microsandbox 限制（FR-001） | `Sandbox`/`Sandboxes` 查询、`PutSandbox`（含 `SwitchSandboxProfile` + `ValidateSandboxAssets`）、`ValidateSandboxAssets` | `internal/domain` 纯函数、`sandboxes` 表 |
| LOOP 定义（Catalog / WorkflowDefinition） | `SandboxProfileID`、`AutoSelectSandbox`、`Shared`、`ProjectID`、`Revision`；新建默认 Auto，共享 LOOP 只能绑定已共享沙箱（确认后同事务共享） | `PUT /api/workflows` 保存、`PUT /api/sandboxes` 取消共享引用保护、`sharedWorkflowUsesSandbox` 查询 | `SandboxProfile` 可见性、项目写权限、`CatalogRepo` 事务 |
| 项目代码仓库（Catalog / Repository） | `PreferredSandboxID`（空 = 跟随 LOOP；非空 = 有效非特权沙箱软偏好） | `POST\|PUT /api/repositories` 保存与清空首选 | `SandboxProfile` 可见性与驱动/非特权规则 |
| 前端选择视图（非持久） | 下拉可选项、默认项、`已不可用 · 原ID` 禁用项、静态 hint 文案、`confirmShareSandbox` 临时请求标记 | 纯渲染与交互状态协调，用户输入为唯一事实来源直至保存成功 | `state.data.sandboxes` / `state.workflow`、DOM `<select>` |

跨上下文/边界只读关系（禁止反向耦合）：
- 仓库首选校验与 LOOP 沙箱选择校验**不依赖**对话上下文的 `ConversationSandbox`（FR-003）。
- 配置保存**不依赖**执行机器上下文（`RunnersRepo`、FR-004 `microsandbox` 探测/就绪表）；就绪定义沿用 FR-004 SPEC v0.5，仅用于运行期/执行机器页，不进入本次配置保存条件。
- 定时任务上下文（`ScheduleJob` / `SharedScheduleVersion`）不持有新沙箱字段；仅沿用 `sharedWorkflowUsesSandbox`（LOOP 引用维度）和 FR-001 已有的 `SandboxReferences.ScheduleJobs`（共享定时任务取消共享维度）做既有保护。

#### 领域模型与不变量

| 领域元素 | 类型 | 职责与关键属性 | 不变量或业务规则 |
| --- | --- | --- | --- |
| `WorkflowSandboxChoice`（概念值对象，落库为 `AutoSelectSandbox` + `SandboxProfileID`） | 值对象（现有字段组合，不强制新建 struct） | 表示 LOOP 的沙箱绑定：Auto（`autoSelectSandbox=true, sandboxProfileId=""`）或固定沙箱 ID | 1) 互斥一致：Auto 时 `SandboxProfileID` 归一为空；非 Auto 时 `SandboxProfileID` trim 后非空，绝不回落到 `DefaultSandboxProfileID`。<br>2) 保存时服务端重校验：固定沙箱必须存在且 `CatalogVisible(profile.ProjectID, profile.Shared, wf.ProjectID)` 为真（原 `profile.ProjectID == ""` 平台全局资产按 `CatalogSharedWith` 规则可见）。<br>3) 已有有效绑定在仅修改其他字段时保持不变。<br>4) `wf.Shared == true` 且非 Auto 时，最终落库的 `profile.Shared` 必须为 true。 |
| `RepositoryPreferredSandbox`（概念值对象，落库 `PreferredSandboxID string`） | 值对象 | 空串表示「跟随 LOOP 的设置」；非空表示仓库软偏好沙箱 ID | 1) 空串永远合法且不影响任何 LOOP 绑定。<br>2) 非空必须存在、`CatalogVisible(..., repo.ProjectID)` 为真、`!Privileged`，且驱动 `SandboxDriverKey` 属于 `docker/native/microsandbox`（legacy `seatbelt/bwrap` 归一为 `native`）。<br>3) 每次保存都校验最终生效值（包括省略字段沿用旧值的情况）。 |
| 沙箱共享状态（`SandboxProfile.Shared`） | 聚合内状态属性 | 表示私有 / 已共享 | 1) 只能通过持有明确确认 + 沙箱共享权限的 LOOP 保存事务从 false → true；只改共享状态，不修改名称、Dockerfile、环境变量等其他字段。<br>2) LOOP 取消共享绝不把 `profile.Shared` 改回 false。<br>3) 取消共享（`Shared: true → false`）时若存在任一 `Shared && !AutoSelectSandbox` 且显式引用该沙箱的 LOOP，拒绝并返回新文案；内置沙箱、共享定时任务依赖等既有保护继续生效。 |
| 沙箱引用有效性（查询视图） | 派生判定 | 由「沙箱是否存在 + 对当前项目是否可见（含取消共享后失去可见性）+ 入口允许约束」实时推导，不落库标记 | 1) 失效时前端保留原 `sandboxProfileId`/`preferredSandboxId` 原值，以 `disabled` 选项展示 `已不可用 · 原ID`。<br>2) 只有改选有效沙箱或默认项（LOOP「由 Agent 选择」/ 仓库「跟随 LOOP 的设置」）才能通过保存。<br>3) 对他项目私有沙箱 ID 或不存在的 ID 返回统一错误文案，不泄露沙箱名称、归属项目或存在性差异。 |
| 共享联动命令参数（`confirmShareSandbox`） | 请求 DTO 字段（非领域持久属性） | 布尔值，仅 `PUT /api/workflows` 请求体有效 | 仅当次请求有效，不写入 `workflows.payload`；`confirmShareSandbox:true` 不豁免引用可见性、归属项目、LOOP 权限与沙箱共享权限校验。 |

#### 应用用例与事务边界

| 用例或命令 | 执行顺序 | 事务或一致性边界 | 失败与恢复 |
| --- | --- | --- | --- |
| 保存 LOOP（`PUT /api/workflows`，普通非通用 LOOP） | 1. `decode` 原始 body 为 `json.RawMessage`，分别 `json.Unmarshal` 到 `domain.WorkflowDefinition` 和 `struct{ ConfirmShareSandbox bool \`json:"confirmShareSandbox"\` }`（避免嵌入自定义 Unmarshaler 丢字段）。<br>2. 沿用 `requireProjectWriter(c, v.ProjectID, previousProjectID)`、通知/归档/共享定时任务 unshare 拦截、Preview/Preparation/Knowledge/Metric/Approvers/路由/凭据/Runner/角色作用域校验。<br>3. handler 计算 `canShareSandbox` 闭包（基于 `profile.ProjectID`、当前用户 `projectWriterAllowed` / `isPlatformAdmin` 及 LOOP 同项目限制）。<br>4. 调 `CatalogRepo` 事务方法（见下）。<br>5. 成功后读回 `h.repo.Workflow(v.ID)` 返回 200 | 单个 GORM 事务覆盖：`sandboxes` 行读取/锁定与 `shared=true` 写入 → `putWorkflow`（含 LOOP 行读取、revision 乐观锁、私有角色 `ShareAgent` 及角色资产共享、workflow upsert）全部写入。复用既有 `catalog := *r; catalog.deps = &deps{DB: tx}` 模式，所有读改走 `tx`。 | 任何步骤 error 触发整体 ROLLBACK。错误语义：<br>- 非 Auto 且 `sandboxProfileId` 键缺失或 trim 为空 → 400 `apperr.Invalid`，`code:"sandbox-reference-unavailable"`，文案如「所选运行沙箱不可用，请重新选择或选择由 Agent 选择」（不带私有资产详情）。<br>- 沙箱不存在或 `!CatalogVisible` → 同上 400 + `code:"sandbox-reference-unavailable"`。<br>- `v.Shared && !profile.Shared` 且 `!confirmShare` → 409 `apperr.Conflict` + `code:"sandbox-share-confirmation-required"`，文案「共享 LOOP 绑定私有沙箱需确认后一并共享」（禁止未确认自动共享）。<br>- 已确认但 `!canShare(profile)` 或私有沙箱不属于 LOOP 项目 → 403 `apperr.Forbidden`，文案精确为「你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。」。<br>- DB / revision 冲突 → 沿用 `respondWorkflowSaveError`（revision conflict → 409，其余 `respond`）。<br>前端收到任何失败均保留输入。 |
| 共享私有沙箱（在上一用例事务内调用） | 1. 事务内用 `catalog.Sandbox(id)`（需要时配合 `r.locking(tx.Table("sandboxes"))` 锁定读取）重读最新 `profile`。<br>2. 确认 `profile.Shared` 已为 true → 跳过共享写（幂等，R2.7）。<br>3. 否则确认 `profile.ProjectID == v.ProjectID`（本项目私有沙箱）、`confirmShare`、`canShare(profile)`。<br>4. `profile.Shared = true` 后调用 `catalog.PutSandbox(profile)`（复用 FR-001 驱动切换/配额/资产校验并只改 `Shared`） | 与外层 LOOP 保存同事务；若 `PutSandbox` 校验或 upsert 失败立即返回 error 回滚整个事务 | 任一写入失败（含注入的沙箱共享失败或 LOOP 保存失败）→ LOOP 与沙箱均保持事务前状态（AC-10）；不遗留沙箱已共享但 LOOP 未保存的中间态 |
| 保存仓库（`POST\|PUT /api/repositories`） | 1. 沿用 `canManageProjectRepositories` 对 `existing.ProjectID` 与 `v.ProjectID` 的权限校验（项目 Owner / 平台管理员）、`WorkBranchNaming`、非管理员清空 `LocalPath` 等既有逻辑。<br>2. 计算 `v.PreferredSandboxID`：`body.PreferredSandboxID != nil` 时取 `TrimSpace(*body.PreferredSandboxID)`；否则 `exists` 时取 `existing.PreferredSandboxID`，新建取 `""`。<br>3. 调 `CatalogRepo` 事务方法：在 `tx` 内重读 `v.PreferredSandboxID`（非空时）校验存在、`CatalogVisible`、非特权、驱动白名单，再 `catalog.PutRepository(v)` | 单事务覆盖「最终首选引用重校验 + `repositories` 单行 upsert」；无沙箱共享写操作 | 校验失败整体回滚（原 `repositories.payload` 不变）：400 错误 + `code:"sandbox-reference-unavailable"`（仓库非特权/越权提示可用「请选择本项目或共享的非特权沙箱」等不含私有详情的文案，并统一带 `code` 供前端识别刷新）。仓库首选绝不触发沙箱自动共享 |
| 沙箱取消共享（`PUT /api/sandboxes` 传 `shared:false`） | 1. 沿用 `assetWriteGuard`（内置沙箱仅平台管理员、所有者项目写权限）与 `validateEnvironmentAsset`、归属冲突检查。<br>2. 命中 `!v.Shared && (reserved || (exists && existing.Shared))` 时：先检查 `reserved || sharedWorkflowUsesSandbox(v.ID)` → 409 新文案；再检查 FR-001 合入后的共享定时任务依赖（`ScheduleJobs` 中 `Kind=="shared"`）→ 保留原拒绝文案；其余走 `PutSandbox` | 单行 `sandboxes` upsert（既有引用检查顺序保持不变） | 被共享 LOOP 引用时返回 HTTP 409，body `error` =「该沙箱正在被共享 LOOP 引用，请先解除引用或取消相关 LOOP 的共享。」（`lang.Text` 配英文译文），沙箱保持已共享；沙箱管理页 `toggleAssetShare` 现有 `catch` 直接 toast 该文案 |
| LOOP 取消共享（`PUT /api/workflows` `shared:false`） | 沿用 `blockSharedScheduleUnshare` 等既有检查 → 事务方法（`v.Shared=false` 不触发共享联动）→ `ValidateWorkflowSharing` 校验固定沙箱引用有效且可见 → `putWorkflow` | 与 LOOP 保存事务一致，但**从不写 `sandboxes`** | LOOP 取消共享成功且沙箱 `Shared` 保持原值（AC-11）；若 LOOP 原固定沙箱已失效，同样按 R3 拒绝并要求先修复引用 |

> 边界补充：
> - `clone`（`POST /api/workflows/:id/clone`）始终生成 `Shared=false` 的私有副本，不触发共享确认；对显式传入的 `sandboxProfileId` 保留现有 `CatalogVisible` 400 校验（文案统一或保持现有均不影响 AC）。通用模板 `requireWorkflowSandbox` 原分支不改。
> - `PUT /api/workflows` 平台通用模板（`GenericTemplateByWorkflow`）分支保持原逻辑不变。
> - `ValidateWorkflowSharing`（`internal/repo/catalog_sharing.go`）保留 `if v.Shared && !profile.Shared` 返回 `共享 LOOP 只能使用已共享的沙箱` 的规则，并把可见性条件整理为与 `domain.CatalogVisible` 一致（注意保留 `ProjectID == ""` 全局可见语义），供 `ShareWorkflow`（共享定时任务发布）在非确认路径继续使用；新事务方法在已完成「确认共享」步骤、沙箱已为 `Shared=true` 后调用它做最终一致性复核，天然通过。

### 数据库表结构

无新增表、无字段类型变更、无索引变更、无迁移与回填脚本（遵循 AGENTS.md「代码不做迁移/seed」）。所有状态沿用现有 `payload` JSON：

| 表 | 字段与类型 | 约束与索引 | 读写及关联 |
| --- | --- | --- | --- |
| `sandboxes` | 不变。`payload` JSON 内含 `SandboxProfile`（`shared: bool`、`projectId`、`driver: "microsandbox"\|"docker"\|"native"...`、`privileged` 等） | 主键/唯一键沿用 `id`；无 DDL 变更 | 读：`Sandbox` / `Sandboxes`（事务内 `tx` + 可选 `locking`）。写：仅当联动确认通过时把目标私有沙箱 `payload.shared` 置 `true`（经 `PutSandbox` 全量序列化原 profile 字段，不改其他内容）或常规沙箱接口取消共享（受引用保护约束）。 |
| `workflows` | 不变。`payload` JSON 内含 `WorkflowDefinition`（`sandboxProfileId`、`autoSelectSandbox`、`shared`、`revision` 等） | 沿用既有主键与 `revision` 乐观锁校验；无 DDL 变更 | 读：`storedWorkflow` / `Workflow`（注意 `putWorkflow` 写路径用 `storedWorkflow` 只看物理表）。写：事务内 `putWorkflow` upsert `payload`；`confirmShareSandbox` 不在 `WorkflowDefinition` 结构体中，不会被序列化进 `payload`。 |
| `repositories` | 不变。`payload` JSON 内含 `Repository.preferredSandboxId`（`omitempty`，空值即序列化缺省，等价「跟随 LOOP 的设置」） | 沿用主键 `id` 与 `project_id` 列；无 DDL 变更 | 读：`Repository` / `Repositories`。写：`PutRepository` upsert；不改其他仓库字段。 |
| `runner_microsandbox`（FR-004 既有） | 不变 | 不变 | 本需求读写路径**零接触**。 |

历史数据兼容与回滚：历史有效 LOOP / 仓库首选打开与保存时因 `CatalogVisible` 通过而原样保留（AC-17），无需数据迁移；历史已失效引用按 R3 显示禁用项并在下次保存前要求修复。代码回滚无需回滚数据库结构。

### 接口与集成契约

| 契约 | 调用方 → 提供方 | 输入与输出 | 错误、兼容与安全要求 | 定义或代码位置 |
| --- | --- | --- | --- | --- |
| `PUT /api/workflows`（普通 LOOP 保存） | 前端 `saveWorkflow` / `toggleShare` / 直接 API → `catalogHandlers.workflows` | 请求：完整 LOOP JSON（`domain.WorkflowDefinition`）+ 可选顶层 `confirmShareSandbox?: boolean`。<br>成功 200：`WorkflowDefinition`（JSON 回显 `sandboxProfileId` / `autoSelectSandbox` / `shared` / `revision`）。 | - 权限：沿用 `requireProjectWriter(v.ProjectID, previousProjectID)`，他项目共享 LOOP 或非成员/viewer 拒绝（403），原配置不变。<br>- 固定沙箱必填且非空，省略 `sandboxProfileId` 且非 Auto 返回 400（`code=sandbox-reference-unavailable`）。<br>- 他项目私有、已删除、已取消共享的沙箱 ID → 400 + `code=sandbox-reference-unavailable`，文案统一不泄露详情，原配置不变。<br>- `shared:true` 绑定私有沙箱：未带 `confirmShareSandbox:true` → 409 `code=sandbox-share-confirmation-required`；无沙箱共享权限 → 403 + 「你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。」；确认且有权限 → 200 且沙箱 `shared:true` 原子生效。<br>- `autoSelectSandbox:true` 或已共享沙箱：不弹共享确认、正常保存。<br>- 兼容：`revision` 冲突仍 409；通用模板分支不变。 | `internal/httpapi/catalog.go`（`workflows` PUT）；`internal/repo/catalog_sharing.go` 或新文件 `internal/repo/sandbox_selection.go`（事务方法） |
| `POST /api/workflows/:id/clone` | 创建向导（选通用模板且选择具体沙箱时）/ 复制按钮 → `catalogHandlers.workflow` clone 分支 | 请求 `{id, name, projectId, sandboxProfileId, autoSelectSandbox}`；201 私有副本 | 强制 `v.Shared=false`，不触发共享弹窗与沙箱共享；显式 `sandboxProfileId` 继续走 `CatalogVisible` 校验；`autoSelectSandbox:true` 时 `SandboxProfileID=""`。 | `internal/httpapi/catalog.go:1630-1700`（仅必要时统一错误码，行为保持） |
| `POST /api/repositories` / `PUT /api/repositories`（仓库创建与编辑共用现有路由） | 仓库编辑抽屉 / 直接 API → `catalogHandlers.repositories` | 请求：仓库 JSON + `preferredSandboxId?: string`（`""` 清空为「跟随 LOOP 的设置」）。<br>成功 200：`domain.PublicRepository`（含 `preferredSandboxId`） | - 权限：沿用 `canManageProjectRepositories`（项目 Owner / 平台管理员），不满足 403/401 且原配置不变。<br>- `preferredSandboxId` 省略时沿用已存值但**仍校验最终值**；非空必须是本项目/已共享/平台全局可见、非特权、`docker/native/microsandbox` 驱动沙箱。<br>- 他项目私有 ID、失效 ID、特权沙箱 → 非 2xx（400，`code=sandbox-reference-unavailable` 用于失效/越权引用识别），原 `PreferredSandboxID` 不变。<br>- 保存仓库首选绝不改变沙箱 `Shared` 状态，也不改动任何 LOOP。 | `internal/httpapi/catalog.go`（`repositories` line 80-128、line 344 写库处）；路由 `internal/httpapi/server.go:446-449`（不变） |
| `PUT /api/sandboxes`（沙箱保存/取消共享） | 沙箱管理页 `toggleAssetShare` / 直接 API → `catalogHandlers.sandboxes` | 请求：`SandboxProfile`（合并后含 FR-001 配额影子字段与 `acknowledgeReferences`）；成功返回 `PutSandbox` 结果 | - 取消共享（`!v.Shared && (reserved \|\| existing.Shared)`）且被共享 LOOP 显式引用 → 409，`error` 为「该沙箱正在被共享 LOOP 引用，请先解除引用或取消相关 LOOP 的共享。」（英文用 `lang.Text` 对应译文）。<br>- 仍保留内置沙箱禁止取消共享、FR-001 共享定时任务依赖取消共享拒绝、Q21 影响字段确认等规则。<br>- `assetWriteGuard` 权限不变。 | `internal/httpapi/catalog.go`（合并 FR-001 后的 `sandboxes` PUT 分支） |
| `GET /api/sandboxes`（可选 `?projectId=`） | 前端向导刷新、并发失效后刷新 → `catalogHandlers.sandboxes` GET | 200 `SandboxProfile[]` | 复用既有接口与返回结构，不新增字段、不附带就绪机器信息；前端拿全量后自行按当前项目过滤可见项（既有行为）。 | `internal/httpapi/catalog.go:1025`；`internal/httpapi/server.go:556` |
| 前端 `afConfirm` 确认弹窗（内部组件契约） | LOOP 三处保存入口 → `afConfirm`（`web/app.js:288`） | `{title:'确认共享沙箱', message:'其他项目将可以使用该沙箱。', confirmText:'确认共享并保存', cancelText:'取消', info:true}` → `Promise<boolean>` | 点击「取消」或关闭弹窗均 resolve `false`：不调用保存接口、不清空编辑内容、不修改本地 `shared` 状态。点击「确认共享并保存」才携带 `confirmShareSandbox:true` 发请求。 | `web/app.js`（复用，不改实现） |
| 前端沙箱下拉选项与提示纯函数（内部模块契约） | `flows.js`、`repo_drawer.js`、`sops.js` → 共享 helper（建议置于 `web/app/sops.js` 或 `web/app.js`） | 如：`sandboxOptionLabel(sandbox)`、`sandboxSelectOptionsHTML(choices, currentId, emptyOption)`（产出含 `<option disabled>` 的原生 HTML）、`sandboxStaticHintText(sandbox)`、`needsSandboxShareConfirm(wf, sandbox)`、`confirmAndBuildWorkflowPayload`（或拆小） | 1) label 精确格式：`名称 · 驱动标签` +（`catalogForeign` 时 ` · 共享`）；驱动标签经 `sandboxDriverLabel`（`Docker` / `系统轻量隔离` / `Microsandbox`）。<br>2) 失效项文本精确为 `已不可用 · ${原ID}`，`value` 为原 ID 且带 `disabled` 属性。<br>3) 静态提示精确为 `仅支持已就绪的 Microsandbox 执行机器。`，纯函数计算，不发请求、不建定时器。 | `web/app/sops.js` 或 `web/app.js`（函数名实现时可统一，职责与文案不得变） |

### 分层与代码落点

| 层或模块 | 本次职责 | 代码位置 |
| --- | --- | --- |
| Domain（纯规则） | 新增/复用沙箱引用合法性纯判定（供 repo 在事务内调用）：可见性用 `CatalogVisible`；仓库首选额外要求非特权与驱动属于 `{docker, native（含 legacy seatbelt/bwrap）, microsandbox}`；集中定义错误码常量（如 `sandbox-reference-unavailable`、`sandbox-share-confirmation-required`，若按项目习惯放 httpapi/apperr 调用处也可，但字符串保持唯一来源） | `internal/domain/sandbox_selection.go`（小文件、纯函数，避免膨胀 `assets.go`）或就近放在 `internal/domain/catalog.go`；`SandboxDriverKey` 复用 FR-001 |
| Repo（事务与持久化） | 1) `CatalogRepo` 新增事务方法承载 `PUT /api/workflows` 的沙箱重校验 + 条件共享沙箱 + `putWorkflow`（MySQL 下对沙箱行加 `FOR UPDATE` 锁读取以防并发取消共享竞态，SQLite 测试库串行写天然串行化）。<br>2) `CatalogRepo` 新增（或通用内部 helper）承载仓库 `preferredSandboxId` 最终值事务内重校验 + `PutRepository`。<br>3) `ValidateWorkflowSharing` 保留私有沙箱拒绝规则并统一可见性语义；`ShareWorkflow` 不改签名。<br>4) 不改 `PutWorkflow` 原签名，避免影响 `run_eval.go`、`schedule.go`、`generic_workflows.go`、版本恢复等非目标调用方 | `internal/repo/catalog_sharing.go` 或新增 `internal/repo/sandbox_selection.go`（挂在 `CatalogRepo` receiver，符合 AGENTS.md）；`internal/repo/catalog.go` 仅在复用小段私有写入 helper 必要时最小提取（不得新增 Store 方法、不往 `deps` 塞新依赖） |
| HTTP Handler（装配与校验编排） | 1) `workflows` PUT 普通 LOOP 分支：用 `json.RawMessage` 双反序列化提取 `confirmShareSandbox`；组装 `canShareSandbox` 闭包（非内置沙箱且 `profile.ProjectID == v.ProjectID` 时用 `projectWriterAllowed(c, profile.ProjectID, userID)`，平台管理员/未启用鉴权/服务令牌语义与 `requireProjectWriter` 对齐；reserved 用平台管理员判定）；调用 repo 事务方法，用 `respondWorkflowSaveError` / `respond` 输出带 `code` 的 `apperr` 错误。保留既有 `requireProjectWriter`、通知、归档、`blockSharedScheduleUnshare`、各字段校验顺序，注意把沙箱固定引用必填校验放在 `AttachPreviewBuild`/入库前，绝不让空 ID 落入 `normalizeWorkflowDefinition` 默认替换。<br>2) `repositories` POST/PUT：去掉 `body.PreferredSandboxID != nil \|\| ProjectID 变化` 才校验的条件和 `ConversationSandbox` 调用，改为事务内最终值校验 + `PutRepository`；保留 Owner/管理员权限与 `preferredSandboxId` 指针三态解析。<br>3) `sandboxes` PUT（合并 FR-001 后）：将 `sharedWorkflowUsesSandbox` 命中的 409 文案改为新文案（`lang.Text`），保留 `reserved` 与共享定时任务依赖分支 | `internal/httpapi/catalog.go`（`workflows`、`repositories`、`sandboxes` 三处函数内局部修改）；权限辅助可放 `internal/httpapi/catalog.go` 包级函数或小方法（不新建 handler struct，因属于既有 catalog 领域） |
| 前端共享 helper | 实现 `sandboxOptionLabel`、`sandboxSelectableChoices`（按 LOOP 或仓库过滤规则）、`sandboxOptionsWithInvalidHTML`、`sandboxStaticHintText`（返回 Microsandbox 静态文案/默认 hint/失效提示）、`needsSandboxShareConfirm`、`confirmSandboxShareDialog`；所有中文文案用 `lfT(zh, en)` 双语文本 | 放 `web/app/sops.js`（或 `web/app.js`）顶部工具函数区，供后续加载的 `repo_drawer.js`、`flows.js` 直接调用；不新增 `<script>`，不改 `web/index.html` 的 bundle 结构（仅给 3 处 hint 加 id） |
| 前端 LOOP 入口 | 1) `sopSandboxOptionsHTML` 使用 `sandboxOptionLabel`（Auto 项保持纯 `由 Agent 选择`）。<br>2) `renderWorkflowMeta` 渲染 `#workflowSandbox` 时附加失效禁用项并 `select.value = sopSandboxValue(wf)`，同步更新 `#workflowSandboxHint`；保存按钮可据失效状态提示但核心靠 `saveWorkflow` 拦截。<br>3) `syncSOPSandboxSelection`：初始默认 `SOP_AUTO_SANDBOX`（仅 `sameSource` 时保留用户在向导内已手动选的有效项）；始终包含 Auto 选项，不再因 `choices.length===0` 禁用 select 或 `#sopFinish`；无沙箱但有 Auto 时 hint 展示 Auto 说明或 Microsandbox 静态提示。<br>4) `newWorkflow`：直接创建 `{..., autoSelectSandbox:true, sandboxProfileId:''}`，不再因无可用沙箱强制打开向导或选 `defaultSOPSandbox()`。<br>5) `saveWorkflow` 与 `createSOPFromWizard`：提交前检查失效引用（阻断 + 提示），再调统一共享确认 helper（取消 return），确认后请求体附 `confirmShareSandbox:true`；成功后同步 `state.data.sandboxes` 对应项 `shared=true`（或拉取刷新）；失败 catch 中若 `err.code === 'sandbox-reference-unavailable'`，拉 `/api/sandboxes` 后仅刷新下拉选项并保留当前选中值与全部表单输入，提示重选（`saveWorkflow` 原有 rethrow 行为与调用方 catch 需核对避免未处理 Promise rejection） | `web/app/flows.js`（`renderWorkflowMeta` line 291、`saveWorkflow` line 1664、`sopSandboxOptionsHTML`/`defaultSOPSandbox`/`syncSOPSandboxSelection`/`newWorkflow`/`createSOPFromWizard` line 1690-1840）；`web/app.js:1271`（`#workflowSandbox.onchange` 追加 hint 更新）；`web/index.html`（给 `#workflowSandboxField .flow-field-hint` 加 `id="workflowSandboxHint"`，为清理未使用的 `defaultSOPSandbox` 仅限本次改动直接造成的死代码） |
| 前端 LOOP 目录共享入口 | `toggleShare('workflow', ...)`：在计算目标共享态 `nextShared = !full.shared` 后，若 `nextShared && !full.autoSelectSandbox` 且绑定沙箱私有（必要时先确保 `state.data.sandboxes` 已含该项，因 `catalogItemFull` 拿的是 LOOP 详情），复用 `confirmSandboxShareDialog`（可保留原「共享 LOOP」说明弹窗在前或直接使用指定「确认共享沙箱」弹窗，**取消任一层都不发请求**）；确认则 body 附 `confirmShareSandbox:true`；成功后若 `saved.shared` 且发生沙箱联动，把本地 `state.data.sandboxes` 对应沙箱 `shared` 置 true 或刷新沙箱列表，同时保留既有角色/规则/技能本地同步逻辑 | `web/app/sops.js`（`toggleShare` line 26-55） |
| 前端仓库编辑抽屉 | 1) `openRepoDrawer`：过滤驱动列表加入 `'microsandbox'`（保留 `!privileged` 与项目可见过滤），用共享 label helper 渲染选项；首选不在可选项中时插入 `<option value="${preferred}" disabled selected>已不可用 · ${preferred}</option>`（修正当前缺少 `disabled` 的问题）；`select.value = preferred`；调 hint 更新。<br>2) 给 `#preferredSandboxId` 绑定 `change` → 更新 `#repoPreferredSandboxHint`（Microsandbox 静态提示 / 默认说明「用于自动选择沙箱的 LOOP。一次运行的多个仓库共用一个沙箱。」/ 失效重选提示）。<br>3) `repoDrawerPayload`：始终设置 `payload.preferredSandboxId = preferred ?? ''`（不再在未改动时 delete）。<br>4) `saveRepoDrawer`：在解析 URL/组装 payload 后先校验首选是否失效（失效则 toast 提示且 return，不发请求）；`catch(err)` 中除 `toast(err.message,'err')` 外，若 `err.code === 'sandbox-reference-unavailable'` 则刷新 `/api/sandboxes` 并按当前 select 值重建选项（原失效值继续禁用展示），不触碰名称、分支、URL 等其他输入，抽屉保持打开 | `web/app/repo_drawer.js`（`openRepoDrawer`、`repoDrawerPayload`、`saveRepoDrawer`、`bindRepoDrawer`）；`web/index.html:1155`（`.pa-fs-hint` 加 `id="repoPreferredSandboxHint"`） |
| 静态文案 / 英文资源 | 复用 `lfT(zh, en)` 在调用处提供英文（`afConfirm` / `flows` / `repo_drawer` 既有模式）；后端 `lang.Text(zh, en)` 提供新 409 文案英文；如 `web/i18n-en.js` 字典或英文测试对固定 DOM 文案有断言，按真实新文案同步更新 | `web/i18n-en.js`（仅在有断言要求时最小补充）、`internal/httpapi/english_i18n_test.go`（跑测试核对） |

### 非功能需求设计

| 需求 ID | 质量目标 | 设计响应 | 验证方式 |
| --- | --- | --- | --- |
| NFR-001 | 性能：选 Microsandbox 不发机器状态/就绪数查询、无轮询/探测；复用目录数据；保存为服务端本地校验，不阻塞于探测 | 1) hint 与下拉选项仅基于已在内存的 `state.data.sandboxes` 纯计算（仅用户主动点「刷新沙箱」或发生失效错误后才调既有 `GET /api/sandboxes`），无 `setInterval`/新增轮询。<br>2) LOOP/仓库保存链路与 `CatalogRepo` 事务方法只访问 `sandboxes`、`workflows`、角色、`repositories` 表，不注入 `RunnersRepo`、不调 `engine` 或 runner 探测接口；FR-004 就绪定义不被调用 | 1) 前端 webtest：包装 `fetch`/`api` 调用计数与 `setInterval` 监控，选中 Microsandbox 后断言除既有 bootstrap/显式刷新外无 `/runners`、就绪或探测请求，无新增定时器，断言页面无就绪数量文案。<br>2) Go HTTP 测试：在无 Runner / 无就绪记录环境保存 Microsandbox 成功；断言保存 handler 不依赖 runner service（编译期未注入 + 行为断言）。 |
| NFR-002 | 安全与隐私：仅改有权 LOOP/仓库；他项目私有不可见且直调被拒；确认后重校验权限；无共享权限阻止并给指定文案；沿用非特权；不泄露私有资产详情 | 1) LOOP 沿用 `requireProjectWriter(v.ProjectID, previousProjectID)`，仓库沿用 `canManageProjectRepositories`，绝不依赖前端隐藏。<br>2) 可见性统一 `domain.CatalogVisible`；他项目私有 ID 与不存在 ID 返回**同一句通用错误文案**（不含沙箱名称/项目名，也不区分「存在但私有」和「不存在」）。<br>3) `canShareSandbox` 在事务内判定且要求沙箱属于 LOOP 同项目（或平台管理员处理平台资产），只写 `Shared=true` 不改其他字段。<br>4) 仓库首选强制 `!Privileged`；Microsandbox 的 `Privileged`/`ReadOnlyRootFS` 由 FR-001 `ValidateSandboxAssets` 在沙箱资产层保证。 | Go HTTP 测试矩阵：viewer / 非项目成员 / 跨项目用户 / 平台管理员 / 未登录服务令牌路径；直调他项目私有 ID、删除 ID、取消共享后 ID；仓库提交特权 Docker ID、Microsandbox `privileged:true`（资产层拒绝）；403 共享权限文案逐字断言；检查错误响应 body 不包含他项目私有沙箱名称。 |
| NFR-003 | 可用性与可靠性：共享联动原子、取消无写入保留输入、失效不静默替换、并发变更拒绝整个保存、服务端重校验最终引用 | 1) 单一 GORM 事务包住沙箱 `Shared=true`、角色自动共享和 LOOP 行写入，任一 error 整体回滚；沙箱重读放在 `tx` 内（MySQL 加行锁）使校验与写入对并发取消共享/删除串行化。<br>2) 非 Auto 空 `sandboxProfileId` 在 handler/repo 入口处直接拒绝，阻断 `normalizeWorkflowDefinition` 默认回填；仓库省略 `preferredSandboxId` 时校验继承后的最终值。<br>3) 前端只在 `api` 成功后更新 `state.workflow` / 关闭抽屉，所有 catch 保留 DOM 与内存草稿；取消确认直接 return；仅 `err.code==='sandbox-reference-unavailable'` 时局部刷新 `<option>` 不覆盖输入 | Go 测试注入两类写入失败（可用 GORM callback 或 SQLite trigger 让 `sandboxes` UPDATE 或 `workflows` INSERT/UPDATE 报错，以及让共享沙箱后的角色/LOOP 保存失败）：断言 `sandboxes` 与 `workflows` 表前后快照完全一致；并发先取消共享再保存 → 保存失败且原 LOOP 不变；webtest 断言取消弹窗零请求、输入保留，AC-14 失败刷新选项且输入保留。 |
| NFR-004 | 兼容与质量：Docker/native 既有配置与保护不变；统一规则；定时任务零新增；复用 FR-001 不覆盖 FR-004；保留审核与独立评审，向 `dev` 提 PR 不自动合并 | 1) 共享确认谓词与引用有效性规则按沙箱驱动无关方式实现（统一作用在 `SandboxProfile` 层），天然覆盖 Docker、native/seatbelt/bwrap 与 Microsandbox。<br>2) `ConversationSandbox*`、`ScheduleJob` 字段与 handler、定时任务发布阻塞文案（`shared_schedule_assets.go:275`）一律不动；`ShareWorkflow` 非确认拒绝保留。<br>3) 分支按 FR-001 整合方案保留 FR-004 全部提交与文件；沿用全栈 LOOP 的 SPEC/方案审核、实现、独立评审、测试与代码验收节点 | 跑既有回归（Go `internal/domain`、`internal/repo`、`internal/httpapi` 相关测试 + `webtest` 全套）并重点核对 `shared_schedule_assets_test.go`、`schedule_*_test.go`、`sop-sandbox-selection.test.mjs`（仅按 R4 新默认更新断言）及 `webtest/tests/i18n-schedules.test.mjs`；git diff 核对 FR-004 文件零回退、定时任务文件零改动；PR 目标 `dev` 且不自动合并。 |

## 需求追踪与验证

### 需求追踪与验证

| 需求 ID | 设计位置 | 验证方式 | 状态 |
| --- | --- | --- | --- |
| R1 / US-001、US-002（Microsandbox 选择、回显、label、静态提示） | Context、关键决策 D2/D8/D10、方案概览 2、组件表（共享 helper / 两入口）、接口契约（下拉 helper、PUT 契约）、分层落点（前端部分） | Go HTTP：Microsandbox 保存后 `GET /api/workflows/:id`、`GET /api/repositories/:id` 回显 ID；webtest：三处下拉 label `Java 开发环境 · Microsandbox` / `前端开发环境 · Microsandbox · 共享`、不自动改选已有有效值 | 已覆盖 |
| R1.1 / AC-01（创建 LOOP 选 Microsandbox 回显） | 分层落点（前端 LOOP 入口 `createSOPFromWizard`）+ LOOP 保存契约 | webtest 模拟向导选 Microsandbox 创建 → 断言 `PUT` body → 重新渲染 `renderWorkflowMeta` 回显；Go HTTP 创建后重读断言 | 已覆盖 |
| R1.2 / AC-02（编辑 LOOP 切换沙箱其他配置不变） | 方案概览（完整 LOOP JSON 保存）、LoopChoice 不变量 3 | Go HTTP：预置名称/说明/节点/边/凭据/共享状态 → PUT 仅改 `sandboxProfileId` → 重读比较其他字段逐一相等；webtest 同断言 | 已覆盖 |
| R1.3 / AC-03（仓库首选保存/修改/清空/回显） | D4、`RepositoryPreferredSandbox` 不变量、repositories 契约、`repoDrawerPayload` 落点 | Go HTTP 与 webtest 三步连续验证：选 Microsandbox A → 改 B（或 Docker）→ 清空 `""` → 每次重开抽屉/重读接口断言值与回显正确；断言不影响 LOOP 绑定 | 已覆盖 |
| R1.4 / AC-04（选用其他项目已共享沙箱） | `CatalogVisible` 规则、前端 `sopSandboxChoices` 与仓库过滤（`shared` 放行） | Go HTTP 用他项目 `shared:true` 的 Microsandbox 在两个入口保存成功；webtest 断言带 `· 共享` 标识且可选可回显 | 已覆盖 |
| R1.5 / AC-05（他项目私有不可见 + 直调拒绝） | D2/D4、`RepositoryPreferredSandbox`、LOOP 保存 400 契约 | webtest 断言下拉不含他项目私有 ID；Go HTTP 直调两个保存接口提交他项目私有 ID → 非 2xx，重读 DB 原配置不变，错误文案不含私有名称 | 已覆盖 |
| R1.6 / AC-06（无就绪机器仍可保存且提示一致） | NFR-001、D10、静态提示契约 | Go 测试在无 `runner_microsandbox` 就绪报告时保存成功且保存路径不触发探测；webtest 断言三处 hint 文本严格等于 `仅支持已就绪的 Microsandbox 执行机器。`，无额外请求/定时器/就绪数 DOM | 已覆盖 |
| R1.7 / AC-15（LOOP 与仓库选不同沙箱独立保存） | `RepositoryPreferredSandbox` 与 LOOP 模型互不写入设计 | Go HTTP + webtest：LOOP 选 A、仓库首选 B，交叉修改其他字段后分别重读，A/B 各自保持不变 | 已覆盖 |
| R1.8 / R4.1、AC-16（label 统一与新建默认值） | D8/D9、分层落点 `syncSOPSandboxSelection` / `newWorkflow` / `openRepoDrawer` | webtest：含 Microsandbox/Docker/native 与共享项时，新建向导和 `newWorkflow` 默认 `SOP_AUTO_SANDBOX`（`autoSelectSandbox=true, sandboxProfileId=''`），新建仓库抽屉默认 `""`「跟随 LOOP 的设置」；无沙箱时也能默认 Auto 创建；更新 `sop-sandbox-selection.test.mjs` 旧默认断言为新默认 | 已覆盖 |
| R1.9（仅改有权对象 + 非特权/只读限制） | NFR-002、`requireProjectWriter` / `canManageProjectRepositories`、仓库非特权规则 | Go HTTP：viewer/非成员/跨项目用户直调返回 403 且原配置不变；仓库提交特权 Docker 返回 400；Microsandbox 带 `privileged:true`/`readOnlyRootFS:true` 建资产被 FR-001 拒绝 | 已覆盖 |
| R2 / US-003（共享联动确认、原子、权限、禁止未确认自动共享） | D5/D6/D7/D9、时序图、应用用例（LOOP 保存/共享沙箱事务）、LOOP 保存契约 | Go HTTP + repo 测试：<br>- R2.1/R2.2/R2.3 / AC-07：三种场景带 `confirmShareSandbox:true` → 200 且 LOOP 与沙箱同时更新；对已共享沙箱/Auto → 无确认直接成功（R2.7）且不重复改写 `updated_at`/共享信息。<br>- R2.4 / AC-08：webtest 点「取消」→ 零 PUT 请求、`state.workflow` 名称等修改保留；`toggleShare` 取消同理。<br>- R2.5 / AC-09：注入 `canShare=false`（及对应集成场景）→ 403 且 body error 精确等于「你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。」，沙箱与 LOOP 不变；前端 toast 同文案且输入保留。<br>- R2.6 / AC-10：注入沙箱共享写失败与 LOOP 写失败 → 双方保持原快照。<br>- R2.8：直调不带确认字段 → 409（非 2xx），双方不变。<br>- webtest 断言弹窗 title/message/confirmText/cancelText 四个字符串逐字匹配 | 已覆盖 |
| R3 / US-004（失效引用禁用项、保存阻断、并发重校验） | D3/D4/D8/D10、`sandbox-reference-unavailable` code 契约、前端两入口阻断与刷新落点 | Go HTTP：对 LOOP 与仓库分别制造删除沙箱、他项目取消共享（使失去可见性）→ 仅改名称保存（不带沙箱字段改动）、直调省略沙箱字段（LOOP 省略非 Auto 字段、仓库省略沿用旧失效值）均被拒且原配置不变；提交失效/私有/不存在 ID 均拒且文案不泄露私有详情。<br>webtest：打开失效 LOOP/仓库 → 下拉有 `<option disabled>` 且文本 `已不可用 · 原ID`、value 为原 ID；点保存零请求；改选有效沙箱或默认项后可保存。 | 已覆盖 |
| R3.5 / AC-14（编辑期间失效：拒保存、保留输入、刷新选项） | 应用用例事务内重读 + `err.code` 前端局部刷新 | Go HTTP：读 LOOP/仓库后由另一请求取消共享或删除沙箱 → 原编辑保存被整个拒绝，DB 原配置不变。webtest：模拟首次保存返回 400 `{code:'sandbox-reference-unavailable', error:'...'}` 并 mock 后续 `GET /api/sandboxes` → 断言重新请求了沙箱列表、输入框新改的名称/说明仍在、下拉出现并选中 `已不可用 · 原ID` 禁用项、出现重选提示；修复后再次保存成功 | 已覆盖 |
| R5 / AC-11（LOOP 取消共享不改沙箱共享） | 沙箱 `Shared` 不变量 2、LOOP 取消共享用例 | Go HTTP：共享 LOOP + 已共享沙箱（含先经 R2 联动共享）→ LOOP 取消共享保存 → LOOP `shared:false`，沙箱仍 `shared:true` | 已覆盖 |
| R5 / AC-12（被共享 LOOP 引用禁止取消共享及新文案） | 沙箱取消共享契约、`sandboxes` PUT 落点 | Go HTTP + webtest：沙箱被共享 LOOP 显式引用（覆盖 Docker/native/Microsandbox）→ 沙箱管理页和直调 `PUT /api/sandboxes` `shared:false` 均返回 409 且 body/toast 为「该沙箱正在被共享 LOOP 引用，请先解除引用或取消相关 LOOP 的共享。」；改 LOOP 为 Auto 或取消 LOOP 共享后按原有规则可取消 | 已覆盖 |
| R5.3 / AC-18 边界（既有引用保护与定时任务规则不变） | D6、Context（既有保护盘点）、Non-Goals | 回归 `catalog_test.go` 内置沙箱/共享定时任务取消共享用例（合并 FR-001 后含 `references.ScheduleJobs`）、`blockSharedScheduleUnshare` 用例、`shared_schedule_assets_test.go` 和 `i18n-schedules.test.mjs` 零改动通过；仍被其他共享 LOOP 引用时不可取消 | 已覆盖 |
| R6 / AC-17（Docker、系统轻量隔离回归与历史配置保留） | R1～R3 规则驱动无关设计、NFR-004 | 针对 `driver: docker` 与 `driver: native`（及 legacy `seatbelt/bwrap`）重复执行选择保存回显、共享确认三场景、取消共享阻断、失效引用阻断用例；无数据迁移，历史有效配置改其他字段保存后沙箱值不变 | 已覆盖 |
| R6 / AC-18（定时任务不新增配置/展示/专项校验） | Non-Goals、D6、NFR-004 | 检查 `git diff` 不含定时任务 UI（`web/app/schedule*`、`shared-schedules.js`）与 `ScheduleJob` 领域/保存 handler 改动；跑 `go test ./internal/... -run 'Schedule'` 与 `webtest/tests/*schedule*` 验证创建、编辑、触发与共享行为不变 | 已覆盖 |
| NFR-001～NFR-004 | 非功能需求设计表 | 见各 NFR 行「验证方式」（前端零探测请求/零定时器断言、权限矩阵、故障注入回滚断言、全量既有回归与 diff 审查） | 已覆盖 |

### 实施约束

以下约束影响后续 `plan.md` 的任务拆分与执行顺序（此处只列顺序依赖与边界，不展开任务清单）：

1. **分支与依赖整合必须作为第一步（先于任何 FR-002 代码改动）**：
   - 工作分支：`feature/requirement-6-20261230-0235`，基于最新 `origin/dev`。
   - 动手前先 `git fetch origin`（若浅克隆先按任务书要求 `git rev-parse --is-shallow-repository` 判断后 `git fetch --unshallow origin`）并重新执行 `git ls-remote origin 'refs/pull/3/*' 'refs/heads/dev'` 与 `git merge-base --is-ancestor bd3c96c9 origin/dev`：
     - 若 PR #3 已进入 `origin/dev`：直接基于含 FR-001 与 FR-004 的最新 `origin/dev` 实现，无需重复 merge；若提交内容/哈希不同，以实际 `dev` 代码为准核对缺口。
     - 若仍未进入（截至本设计核对时仍是此情形，`origin/dev=babb1887`、PR #3 head `bd3c96c9`）：在工作分支执行 `git merge origin/feature/requirement-2-20261228-1316`（或按 `c4401c90..bd3c96c9` 顺序 cherry-pick；本设计已用 `git merge-tree --write-tree` 验证与当前 `dev` 合并零冲突）。
   - 合入后必须先跑通 FR-001 既有相关测试并核对 `origin/dev` 上的 FR-004 文件（如 `internal/runner/` 探测、`runner_microsandbox`、`runners_microsandbox*`、`web/app/runners.js` 就绪卡片）未被覆盖或回退。FR-001 提交与 FR-002 改动在提交记录/PR 描述中清晰区分，PR 目标分支 `dev`，注明包含/依赖 PR #3，不自动合并。
2. **合并 FR-001 后注意同一文件的双侧改动叠加**：
   - `internal/httpapi/catalog.go` 的 `sandboxes` PUT 在 FR-001 中已重写为 `body` 影子字段 + `SwitchSandboxProfile` + `references` 阻塞逻辑（dev 原 line 1065 的取消共享判断移到 FR-001 的新位置）：FR-002 的新取消共享文案要改在**合并后的** `if reserved || h.sharedWorkflowUsesSandbox(v.ID)` 分支内，保留 FR-001 共享定时任务分支和 Q21 `acknowledgeReferences` 逻辑。
   - `internal/repo/catalog.go` 的 `PutSandbox` 在 FR-001 中已改为 `SwitchSandboxProfile` + `ValidateSandboxAssets`；联动共享调用它时不传伪造 Dockerfile 或改动字段，只把从 DB 读出的 profile `Shared` 置 true（same-driver 分支原样保留字段）。
   - `web/app/assets.js` 的 `sandboxDriverLabel` 已被 FR-001 扩展支持 `microsandbox`：FR-002 直接复用，不要重复定义同名函数造成后者覆盖前者。
3. **严格不改的模块（防止越界与回归）**：
   - `internal/repo/conversation_sandbox.go`、`ConversationSandboxDriver`（FR-003 对话边界）。
   - FR-004 就绪探测与 Runner 状态查询代码（保存路径绝不 import/注入 `RunnersRepo`）。
   - 定时任务保存/发布逻辑、`shared_schedule_assets.go` 的发布前沙箱检查与 `ValidateWorkflowSharing` 对 `ShareWorkflow` 的拒绝文案（受 `shared_schedule_assets_test.go:419`、`webtest/tests/i18n-schedules.test.mjs:304` 保护）。
4. **Go `json` 反序列化陷阱**：`domain.WorkflowDefinition` 实现了 `UnmarshalJSON`。外层请求结构体**不得匿名嵌入** `domain.WorkflowDefinition` 后再放 `ConfirmShareSandbox`（会导致外层方法被嵌入类型的 `UnmarshalJSON` 截获而丢字段）。统一用 `decode(c, &raw)`（`json.RawMessage`）后对 `raw` 分别 `json.Unmarshal` 到 `domain.WorkflowDefinition` 与确认参数 struct。
5. **写入顺序与归一化陷阱**：`putWorkflow` 内部的 `normalizeWorkflowDefinition` 会把非 Auto 的空 `SandboxProfileID` 改成 `DefaultSandboxProfileID`。任何沙箱校验都必须在此之前执行；通用模板分支原有的 `requireWorkflowSandbox` 逻辑保持独立，不要误删导致通用模板回归。
6. **测试命令与环境**：
   - Go：`GOCACHE=/tmp/agentflow-gocache go test ./internal/domain/... ./internal/repo/... ./internal/httpapi/... -count=1`（本机 Go 为 `go1.26.12`，符合 `go.mod`）；提交前可跑 `GOCACHE=/tmp/agentflow-gocache go test -p=16 ./... -count=1 -timeout=4m`（与 `make test` 一致）。`internal/repo` 默认使用 SQLite 内存库走真实 gorm 路径；事务回滚测试基于 `OpenTest` 编写，不引入生产 seed/ensure 逻辑。MySQL 行锁差异可用 `r.locking(...)` 既有封装隔离（SQLite 自动忽略锁子句）。
   - Web：`webtest/node_modules` 当前未安装，先执行 `npm --prefix webtest ci --include=dev --no-audit --no-fund`（与 Makefile `coverage-web` 前置步骤一致），再执行 `npm --prefix webtest test` 或定向 `cd webtest && node --test tests/<file>.mjs`。新增前端用例参考 `webtest/tests/sop-sandbox-selection.test.mjs`、`projects-repos.test.mjs` 的 `loadApp` + `app.router.put` harness。`web/` 目录下还有 `web/app_bundle_test.go`、`syntax_test.go` 等 Go 静态/bundle 测试需一并通过。
   - 既有测试更新纪律：仅把因需求明确改变行为而失败的断言（如 `sop-sandbox-selection.test.mjs` 中新建默认 `project-docker` 的断言）更新为新规格断言，**禁止删除、`skip` 或弱化测试**；取消共享旧文案若有硬编码断言同步更新为新文案并验证新行为。
7. **交付流程约束**：按全栈开发 LOOP 保留开发 SPEC 审核、开发方案计划审核、实现与单元测试、独立评审与代码验收，逐项记录真实验收证据与未执行/受阻项；验收后向 `dev` 发起 PR 并汇总交付，不自动合并。
