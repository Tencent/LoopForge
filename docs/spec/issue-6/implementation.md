# Implementation Record

## implement

- change-name：`fr-002-microsandbox-selection`（平台工作项 `loop-forge-fr-002-microsandbox-selection`）
- 工作分支：`feature/requirement-6-20261230-0235`（LoopForge，目标基线 `origin/dev` = `babb188766d38cae23a5f96eb09cf062e6ceaca9`，目标 PR 分支 `dev`）
- review fixed point：
  - 首轮 FR-002：`9d4af7586aa9af81cd6b36671bc2dc8f9502faa4`（FR-001 合入提交）
  - 本轮返工（测试节点 D-01 并发缺陷）：`cdc0c65bff7893ca6f1d7ecadc045a3733082011`（返工实现前 HEAD，已验证 `git rev-parse` 可解析，`git diff cdc0c65b...HEAD` 仅含本次并发修复）
- commit：
  - FR-001 依赖整合独立提交：`9d4af7586aa9af81cd6b36671bc2dc8f9502faa4`
  - FR-002 实现提交：`8294a44b8bbb58334732c5fba903b8d4a0bd4912`
  - FR-002 首轮代码审查修复提交：`cdc0c65bff7893ca6f1d7ecadc045a3733082011`
  - 本轮返工实现提交：`e3854d009938b466fca5171ba9c9c1e263c5a36a`（沙箱取消共享事务化串行 + 真实 MySQL 并发测试）
  - 本轮返工审查修复最终提交（当前 HEAD）：`b60027a5660fc6153eeaebb20d5675bbe89a0b0a`
- code-review：**pass**。首轮双轴并行审查已修复 P1（发布/预检中止）后提交 `cdc0c65b`。测试节点独立验收发现 1 个并发一致性缺陷 D-01 打回；本轮返工在 `e3854d00` 上再次执行 **Standards / Spec 双轴并行子代理审查（1 轮）**：Standards 判定 0 条硬性违规（建议项已采纳清理）；Spec（对抗式）发现 1 个确认 P2 边界缺陷（`SELECT … FOR UPDATE` 锁等待超时被 `sandboxForUpdate` 当作「沙箱不存在」吞掉，`PutSandboxWithGuard` 跳过守卫在锁释放后无保护写入——已实测复现 `err=nil` 且沙箱被改），已按 TDD 观察 RED→GREEN 修复并提交 `b60027a5`，修复后完整测试套件与真实 MySQL/黑盒并发复跑全部通过。

### 交付与范围说明

- 范围严格限定于 US-001～US-004：LOOP 创建向导与流程设置「运行沙箱环境」、项目代码仓库编辑抽屉「首选沙箱」的 Microsandbox 选择/修改/清空/回显、共享 LOOP 私有沙箱二次确认与原子共享、失效引用展示与服务端/前端保存阻断、取消共享引用保护新文案。
- 未触碰范围：`ConversationSandbox` / `internal/repo/conversation_sandbox.go`（FR-003）、FR-004 探测与 `runner_microsandbox` / `RunnersRepo`（保存路径零探测、零 Runner 查询）、FR-005 自动选型逻辑（仓库首选仅落库软偏好）、FR-006 调度准入与排队、定时任务 UI/`ScheduleJob` 字段/定时任务保存 handler/`shared_schedule_assets.go`（AC-18）、数据库迁移/DDL/seed（AGENTS.md 约束）。
- 节点交付物路径：按任务书「LOOP deliverables 放在工作区根目录、绝不写入仓库子目录」约束，本报告写入工作区根目录 `docs/spec/implementation.md` 与 `implementation.md`（两份 `sha256` 完全一致），未复制进 `LoopForge/`；`LoopForge` 内提交只含代码与测试，`docs/spec/plan.md`（工作区）已勾选实际完成的 1.1～7.2 项。
- PR 策略：plan 7.3 与需求「交付流程」明确「验收后向 `dev` 发起 PR，不自动合并」。本节点为全栈 LOOP 的实现节点，按 LOOP 流程将代码与验收证据交付后续独立评审、测试验证与代码验收节点；代码已提交在当前工作分支（未 push、未发起 PR、未合并），plan 7.3 后半段 PR 勾选保留未完成并在下方受阻/未执行项中说明。

### FR-001 依赖核对与整合记录（plan 1.1–1.3）

- 实施前在 `./LoopForge` 实测：`git rev-parse --is-shallow-repository` = `false`（无需 `--unshallow`）；`git fetch origin` 成功；`git ls-remote origin 'refs/pull/3/*' 'refs/heads/dev'` 返回 `refs/heads/dev = babb188766d38cae23a5f96eb09cf062e6ceaca9`、`refs/pull/3/head = bd3c96c9009c2f1b384fa71a34aae4edd89f207b`；`git merge-base --is-ancestor bd3c96c9 origin/dev` 退出码 `1`。
- 结论：平台虽记录 PR #3 已合并，最新远端 `origin/dev`（含 FR-004）实际仍不含 FR-001 的 7 个提交；`dev` 上 `ValidateSandboxAssets` 不接受 `microsandbox`，无法直接实现 FR-002。
- 处理：在工作分支执行 `git merge --no-ff origin/feature/requirement-2-20261228-1316` 零冲突合入（提交 `9d4af758`），保留 FR-004 全部代码（`git diff babb1887 9d4af758 -- internal/runner web/app/runners.js` 无差异），未重复实现 Microsandbox 驱动、配额或 Dockerfile 校验；直接复用 FR-001 `SandboxDriverMicrosandbox`、`ValidateSandboxAssets`、`SandboxDriverKey`、`SwitchSandboxProfile`、`PutSandbox` 校验链与 `sandboxDriverLabel`。

### 测试边界与对抗性验证锚点

测试边界取自 `requirement.md` 的 Scenarios 与公开接口，不测试私有实现细节：

1. Domain 纯函数：`RepositoryPreferredSandboxAllowed` 输入输出与统一错误码常量。
2. Repo 公开事务方法（`OpenTest` SQLite 真实 gorm 路径）：`PutWorkflowWithSandboxSharing`、`PutRepositoryWithSandboxCheck` 的数据库最终状态、回滚一致性与错误码/`Kind`；故障注入用 SQLite trigger 制造真实 SQL 写入失败。
3. HTTP 公开路由（`cvB` 真实 `http.Handler` fixture）：`PUT /api/workflows`、`POST|PUT /api/repositories`、`GET /api/repositories/:id`、`PUT /api/sandboxes` 的状态码、`body.code`、精确 `body.error`、响应不泄露私有资产详情、DB 原配置不变，以及 `AGENTFLOW_AUTH_REQUIRED=true` 下 viewer/普通成员/非成员/跨项目用户/项目 Owner 权限矩阵。
4. 前端公共 DOM/事件/路由边界（`webtest` `loadApp` + 真实 `afConfirm` 弹窗 + fetch router）：三处下拉 `<option>`、`value`、`disabled`、hint 文本、`api` 请求次数与请求体、错误后的沙箱刷新与输入保留、发布/预检副作用。

### 迭代过程

- **1. 分支准备与 FR-001 整合**：合并 `bd3c96c9` 为独立提交 `9d4af758`；构建 `web/native-chat`（Go `//go:embed ... all:native-chat` 必需）与安装 `webtest` 依赖；合并后 `go test ./internal/domain` 通过、`internal/repo` 基线 19.3s 通过；`internal/httpapi` 初始编译失败原因为缺 `web/native-chat`，补齐 chatbot 构建后解决（非代码问题）。
- **2.1–2.2 领域规则与 `ValidateWorkflowSharing` 可见性**：新增 `internal/domain/sandbox_selection.go` 与 `internal/domain/sandbox_selection_test.go`；`internal/repo/catalog_sharing.go` 可见性改为 `!domain.CatalogVisible(...)`（保留 `Auto` 放行、必填与「共享 LOOP 只能使用已共享的沙箱」原文案，`ShareWorkflow` 签名行为不变）。RED：`undefined: SandboxReferenceUnavailableCode / RepositoryPreferredSandboxAllowed` 编译失败。GREEN：`go test ./internal/domain/ -run TestRepositoryPreferredSandboxAllowed` 通过（迭代中按 `SandboxDriverKey` 真实契约修正测试对 legacy `local` 的预期：其归一为 `native`；移除未知驱动仍拒）；`go test ./internal/repo/ -run 'TestSharedSchedule|TestValidateWorkflowSharing'` 通过。
- **2.3–2.5 `CatalogRepo` 事务方法与单测**：新增 `internal/repo/sandbox_selection.go` 与 `internal/repo/sandbox_selection_test.go`。RED：`s.PutWorkflowWithSandboxSharing undefined`（编译失败）。实现后第一轮运行 `TestPutRepositoryWithSandboxCheck` 在 120s 挂起（用 `-timeout 15s` 拿到 goroutine 栈定位为 `PutRepository` 内 `r.projects.Project` 走非 `tx` 句柄，在 SQLite 单连接池上等待已占用连接）。修复：`catalog.projects` 与 `catalog.notifications`（`putWorkflow` 通知校验同样走 `r.notifications`）在事务内显式绑定 `&ProjectsRepo{deps: catalog.deps}` / `&NotificationsRepo{deps: catalog.deps}`。GREEN：`go test ./internal/repo/ -run 'TestPutWorkflowWithSandboxSharing|TestPutRepositoryWithSandboxCheck'` 通过（0.27s），含两类 trigger 写入失败回滚快照全等断言。
- **3.1–3.4 HTTP Handler 接入与测试**：新增 `internal/httpapi/sandbox_selection_http_test.go` 后先跑 RED：私有沙箱确认前返回 400 `共享 LOOP 只能使用已共享的沙箱`（期望 409 code）、取消共享旧文案（期望新文案）、仓库特权沙箱返回 400 但无 `code`、平台私有沙箱未触发共享权限 403 等断言失败。修改 `internal/httpapi/catalog.go` 过程中又发现两处事务内越界读库风险并主动消除：`canShareSandbox` 闭包初版在事务内调 `h.isPlatformAdmin`/`projectWriterAllowed` 触发 SQLite 单连接死锁，改为进入事务前预计算 `preAuth/preHasUser/preAdmin/preProjectWrite`（闭包零 DB 读取），并用 `repo.DefaultSandboxProfileID` `EqualFold` 代替事务内 `IsReservedSandboxID` 查询。GREEN：`go test ./internal/httpapi/ -run 'TestFR002|TestEnglishBootstrap'` 全部通过（0.38s）。按新规格同步更新 4 处旧断言：`catalog_cases_test.go`（未确认共享私有沙箱 400→409）、`catalog_test.go` `TestSharedWorkflowRequiresSharedSandbox`（400→409，保留沙箱不被自动共享断言）、`workflow_sandbox_validation_test.go`（缺失与未知 ID 现在断言同为 400 + `sandbox-reference-unavailable` 且错误文案完全一致——比旧测试多验证「不泄露存在性差异」）、`workflow_save_error_guard_test.go`（空白 ID 400 且响应含新 code）。均未删除、`skip` 或弱化测试。
- **4.1–6.2 前端共享 helper、LOOP 入口、目录共享与仓库抽屉**：在 `web/app/sops.js` 顶部实现共享 helper（加载早于 `repo_drawer.js` 和 `flows.js`，未新增 `<script>`）；`web/index.html` 给 `#workflowSandboxHint` 与 `#repoPreferredSandboxHint` 加 id。改造 `flows.js`（`renderWorkflowMeta`、`saveWorkflow`、`sopSandboxOptionsHTML`、新增 `syncWorkflowSandboxHint`/`handleWorkflowSandboxUnavailable`/`rebuildSOPSandboxOptionsPreserve`、`syncSOPSandboxSelection` 默认 Auto、`newWorkflow` 默认 Auto、`createSOPFromWizard` 校验与错误局部刷新）、`web/app.js` `#workflowSandbox.onchange` 更新 hint、`sops.js` `toggleShare` 共享确认层（通用「共享 LOOP」层取消或沙箱确认层取消均零 PUT）、`repo_drawer.js` 三函数与 `bindRepoDrawer` change hint。保留 `defaultSOPSandbox` 仅供既有 AI 编排 `orchestrate.js` `shellForAIWorkflow` 回退调用（Loop 两个入口均不再调用它，避免破坏 `orchestrate-ai.test.mjs` 且不改非目标 AI 编排逻辑）。
- **7.1 前端测试 RED→GREEN**：新增 `webtest/tests/microsandbox-selection.test.mjs`，实现前 RED 失败（如 `invalid option retained for secret-msb` 不存在、label 缺驱动类型、失效项无 `disabled`、AC-14 未发起 `GET /api/sandboxes` 刷新）。实现后第一轮 8/9 通过，1 例失败为测试自身未注册 `/api/workflows` PUT mock 导致 `state.workflow` 被默认 mock body 覆盖（补齐 router mock 后 9/9 通过）。随后更新 R4/R1.8 影响的既有测试：`sop-sandbox-selection.test.mjs`（新建默认改为 Auto 断言、无沙箱 Auto 可建、手动选沙箱与通用模板 clone 显式选择路径）、`i18n-flow-designer.test.mjs`（英文下选项新格式 `Docker sandbox · Docker · Shared` 与 `Docker 验证 · Docker`，默认摘要 `Let Agent choose` 并补测显式选 `generic-docker` 后摘要仍显示本地化 `Docker sandbox`）。`sandboxOptionLabel` 的名称部分复用 `sopSandboxLabel` 以保证内置沙箱名英文本地化（与需求示例「Java 开发环境 · Microsandbox」完全一致）。首轮全量 `npm test`：758 pass / 0 fail / 1 skipped（唯一 skip 为既有 `conditional-routing-integration.test.mjs` 的 `{ skip: !process.env.LOOPFORGE_ROUTING_TEST_URL }`）。
- **代码审查第 1 轮修复（P1 行为缺陷 TDD）**：Spec 审查发现取消共享确认/本地阻断后 `publishWorkflow` 仍继续 `POST /api/workflows/:id/publish`（写入发布版本并用服务端旧配置覆盖未保存草稿），以及预检「保存草稿后准备运行」按钮把 `undefined` 传给 `onSaved`。先写测试 `Review P1: publish and preflight save-draft stop cleanly...` 观察 RED：断言 `cancelled publish must NOT call publish endpoint` 得到 `1 !== 0`。修复 `publishWorkflow`（保存分支检查 `const saved=await saveWorkflow();if(!saved)return;`）与 `sops.js` `data-check-save` 回调（`if(!saved){...save.disabled=false;return}`），同一测试转 GREEN（含取消路径零 PUT/零发布/草稿保留、失效本地阻断零发布、有效路径正常发布的正向对照、预检取消不触发 `onSaved` 且按钮恢复可点）。
- **Standards 判断性建议采纳**：导出 `repo.SandboxUnavailableWorkflowMessage`、`SandboxUnavailableRepoMessage`、`SandboxShareConfirmMessage` 常量供 `localizeSandboxSelectionError` 复用，消除跨层中文字面量重复（SSOT）；`markLocalSandboxShared` 抽为共享 helper；`refreshRepoPreferredSandboxOptions` 复用 `refreshSandboxesAfterInvalidReference`；删除 `renderRepoPreferredOptions` 内冗余 HTML 回退分支；`box` 改名 `selectedSandbox`。
- **审查修复后全量复跑**：`gofmt -l`、`go vet ./internal/domain ./internal/repo ./internal/httpapi` 干净；`internal/domain`/`internal/repo`/`web`/`web/previewui` 全部 `ok`；`internal/httpapi` 全量（`-timeout 10m`）除基线同样失败的 2 个 Chromium 沙箱浏览器测试外全部通过；`webtest` 全量 759 pass / 0 fail / 1 skip。随后提交 `cdc0c65b` 到当前工作分支（审查只跑一轮，未做合并/推送/PR）。
- **返工 1 · D-01 复现与并发修复 TDD（AC-12 / NFR-003）**：
  - 问题界定：测试节点在真实 MySQL 下并发执行「`PUT /api/workflows(shared:true, confirmShareSandbox:true)`」与「`PUT /api/sandboxes(shared:false)`」30 轮中 14 轮两者均 200 且终态为「共享 LOOP 引用私有沙箱」。根因是 `internal/httpapi/catalog.go` 取消共享的引用检查（`sharedWorkflowUsesSandbox`、`SandboxReferences` 的 Q6/Q15/Q19/Q21）在事务外执行，随后 `PutSandbox` 不持有沙箱行锁，与保存侧 `sandboxForUpdate` 的 `FOR UPDATE` 不互斥。此外审查中我们发现隐藏的第二层窗口：MySQL 默认 `REPEATABLE READ` 下，`PutWorkflowWithSandboxSharing` 在锁沙箱前已 `storedWorkflow` 做普通 SELECT 建立快照，等锁释放后若快照未刷新仍可能读到旧的 `S.shared=true` 而跳过共享。
  - 黑盒 RED（未改代码前）：用一次性 MySQL 8.0 容器（`mysql:8.0`，端口 33326）+ 从 `cdc0c65b` 构建的真实平台二进制（`127.0.0.1:18195`，双用户鉴权）运行上游竞态脚本 `fr002-race-probe.mjs`（先种子项目 `fr002-p1`），结果 15/30 轮出现 `share=200 unshare=200 -> loopShared=true sbShared=false  <<< INCONSISTENT`（日志 `.test-env/logs/rework-race-probe-before.log`）。
  - Go 测试 RED：新增 `internal/httpapi/sandbox_selection_concurrency_mysql_test.go`（两个独立连接池 `s1/s2`、两个真实 HTTP `New(...)` handler，直接打 `PUT /api/workflows` 与 `PUT /api/sandboxes`），对两种初始状态（私有沙箱带确认共享 vs 已共享沙箱 LOOP 转共享）各 30 轮真实并发断言「`LOOP.shared && !LOOP.autoSelectSandbox && LOOP.sandboxProfileId==S ⇒ S.shared`」及无未预期状态码。修复前首轮运行两个子用例均在 round 0 即失败：`invariant violated: shared LOOP references private sandbox (share=200 unshare=200)`。
  - GREEN 实现（最小范围 4 个代码/测试文件）：
    - `internal/repo/sandbox_selection.go`：新增 `CatalogRepo.PutSandboxWithGuard(v, guard)`，在单事务内先 `sandboxForUpdate` 锁定沙箱行（MySQL `FOR UPDATE`）再读 `locked` 状态，用绑定到 `tx` 的 `txCatalog` 执行 `guard`，最后 `catalog.PutSandbox(v)`；守卫或锁错误整体回滚。新增 `sandboxTxOptions()`（MySQL 使用 `READ COMMITTED`，与既有 `admissionTxOptions` 同原理）并应用到 `PutWorkflowWithSandboxSharing`、`PutSandboxWithGuard`、`PutRepositoryWithSandboxCheck`，保证等锁结束后的普通 SELECT 能看到锁释放前的最新提交。`sandboxForUpdate` 对缺行（保留默认沙箱无物理行场景）回退 `r.Sandbox(id)`。
    - `internal/httpapi/catalog.go`：`PUT /api/sandboxes` 将 `SandboxReferences` 读取与 Q15/Q19 驱动切换阻塞 → 取消共享共享 LOOP/Q6 共享定时任务保护 → Q21 影响确认 → `PutSandbox` **原顺序、原文案、原状态码与原 `code`/`blockers`/`impact` 字段**整体移入 `PutSandboxWithGuard` 闭包内通过 `txRepo` 执行；锁内重读 `locked.Shared` 判断取消共享前置条件（若锁前私有但等锁期间已被共享，按最新状态走 AC-12 保护）；`SandboxReferences` DB 错误用 `HTTPError{500}` 保持原 500 响应。抽出 `sharedWorkflowUsesSandboxIn(sandboxReferenceReader, id)` 使同一引用匹配逻辑在事务内外复用。定时任务保存/handler/字段/迁移完全未改（AC-18）。
  - GREEN 验证：新增测试在 MySQL 转 `ok`，随后 `-count=5` 连续 5 次运行（300 轮并发，跨两个独立连接池）全部通过；未确认共享在取消共享先提交时精确得到 409 `sandbox-share-confirmation-required` 且双方均保持私有（合法串行分支），确认共享在取消共享先提交时于锁内重新共享沙箱，最终一致。重编译真实平台二进制重启后：60 轮黑盒竞态 0 不一致（30 轮 share=200/unshare=409 双方共享，30 轮取消胜出）；上游完整独立黑盒 e2e `fr002-e2e.test.mjs` **15/15 通过（exit=0）**（含原失败的 `MySQL row-lock path` 与 AC-10 MySQL 触发器回滚、AC-12 逐字文案），既有 `e2e/api/10-catalog.test.mjs` 11 通过 / 1 既有跳过 / 0 失败。
  - 提交 `e3854d00`。
- **返工 2 · 双轴审查 finding 修复（锁错误失败关闭 TDD）**：
  - Spec 审查 P2 发现：`sandboxForUpdate` 将非 `ErrRecordNotFound` 的 `SELECT … FOR UPDATE` 错误（如 InnoDB 锁等待超时 1205/死锁）吞掉并返回 `exists=false`，使 `PutSandboxWithGuard` 守卫跳过全部引用检查，随后 `PutSandbox` 在对方事务结束后落库无保护写入。
  - RED：新增 `internal/repo/sandbox_selection_mysql_test.go` `TestMySQLPutSandboxWithGuardLockErrorFailsClosed`（独立 DSN 连接参数 `innodb_lock_wait_timeout=1`，由另一连接持 `FOR UPDATE` 行锁并在 1.5s 后释放——早于 upsert 自身可能触碰的第二次锁等待窗口）。修复前实测 RED：`expected lock acquisition error, got nil`（守卫在 `exists=false` 下执行且沙箱被写成私有，耗时 2.78s），证明失败开放真实可触发而非理论。
  - GREEN：`sandboxForUpdate` 改为返回 `(profile, bool, error)`，非 `ErrRecordNotFound` 的加锁错误原样返回使事务中止（绝不视为沙箱不存在）；3 处调用方（`PutWorkflowWithSandboxSharing`、`PutSandboxWithGuard`、`PutRepositoryWithSandboxCheck`）均先 `if err != nil { return err }` 失败关闭。修复后同一测试转 GREEN 并 `-count=3` 连跑通过，沙箱保持原共享状态、守卫零调用。
  - 同步采纳 Standards 低风险建议：去掉 `PutSandboxWithGuard` 的 `nil` guard 分支与未使用的 `catalog.projects` 重绑（调用处测试改为显式返回 `nil` 的闭包）；删除纯转发的 `h.sharedWorkflowUsesSandbox` 包装方法，`catalog_cases_test.go` 同一断言改为调用同函数体的 `sharedWorkflowUsesSandboxIn(h.repo, ...)`（断言条件逐字等价，未弱化）；`raceHTTPJSON` 改名 `doHTTPJSON` 并为测试清理 SQL 补充 `.Error` 检查。
  - 审查修复后全量复跑通过（见测试情况表），提交 `b60027a5`。

## Standards

> Standards 子代理报告（基于 `git diff 9d4af758...HEAD`，原报告保留要点，未跨轴合并）

结论：**未发现 `AGENTS.md`、`CONTRIBUTING.md`、`design.md` 硬性违规（0 条）**；新方法均挂 `CatalogRepo`/`catalogHandlers`，未在 `Store`/`Server` 加领域方法，未加 seed/迁移或 `deps` 新依赖；确认框走 `afConfirm`、下拉沿用原生 `select`，符合渐进增强约定。4 条判断性建议及处理：

1. **Primitive Obsession / Duplicated Code（`localizeSandboxSelectionError` 按 `ae.Message` 中文文案 switch）** → **已修复**：repo 导出 3 个 message 常量作为 SSOT，handler switch 引用常量而非重复字面量（含 `revision conflict` 的分支保留，因普通 error 需走 `respondWorkflowSaveError` 才映射为 409，直接 `respond` 会退化为 400，子代理此小点建议未采纳以免引入状态码回归）。
2. **Duplicated Code（`refreshRepoPreferredSandboxOptions` 重写 `refreshSandboxesAfterInvalidReference`、本地 `shared=true` 回写重复）** → **已修复**（复用 refresh helper 与新增 `markLocalSandboxShared`）。`raw` 双 `json.Unmarshal` 保留：这正是 design 约束 4 明确要求的做法（禁止匿名嵌入带 `UnmarshalJSON` 的 `WorkflowDefinition` 一次解析导致字段被吞），且保留两个明确错误分支。
3. **Speculative Generality（部分 `typeof` 守卫与回退分支）** → **部分采纳**（删去 `renderRepoPreferredOptions` 冗余回退与 `syncRepoPreferredSandboxHint` 内 `typeof` 回退）；`saveWorkflow` 中 `typeof prepareWorkflowSandboxSave==='function'` 等守卫**有意保留**——`web/workflow_revision_sync_test.js` 用正则从 `flows.js` 单独抽取 `saveWorkflow` 到不含这些 helper 的 VM `ctx` 执行并断言 revision conflict reject，`typeof` 守卫是保护该既有测试与仓库惯例所必需。
4. **Mysterious Name（`box` 命名）** → **已修复**（改为 `selectedSandbox`）；权限预计算局部变量重命名从简保留。

子代理针对性验证命令（原记录）：`gofmt -l`（无输出）、`go vet ./internal/domain ./internal/repo ./internal/httpapi`（通过）、`go test ./internal/domain -run Sandbox`（ok）、`go test ./internal/httpapi -run 'TestSharedWorkflowRequiresSharedSandbox|TestWorkflowSaveRequiresExistingSandboxProfile'`（ok）。

### Standards（返工轮次，基于 `git diff cdc0c65b...e3854d00`）

Standards 子代理独立审查结论：**pass，0 条 `AGENTS.md` / `CONTRIBUTING.md` / `design.md` 硬性违规**（方法均在 `CatalogRepo`/`catalogHandlers`，无 `Store`/`Server` 领域方法、无迁移/seed/`ensureXxx`、`deps` 只加方法不加字段、guard 内所有读取经 `tx`、`respond` 的 `apperr`/`HTTPError` 与原 JSON/状态码一致）。4 条建议及处理：
1. Middle Man（`sharedWorkflowUsesSandbox` 仅剩测试调用转发）→ **已采纳删除**，测试直接调用 `sharedWorkflowUsesSandboxIn`。
2. Speculative Generality（`PutSandboxWithGuard` 的 `nil` guard 分支仅测试使用；`catalog.projects` 重绑未被 `PutSandbox` 使用）→ **已采纳删除/简化**。
3. Duplicated Code（3 处 `catalog := *r; catalog.deps = ...` 事务副本块）→ **不抽取**：仅 3 行局部拷贝且各自绑定的子 Repo 不同（`notifications`/`projects` 差异），保持局部显式更清晰，避免为假想抽象引入共享层。
4. Test nits（`raceHTTPJSON` 命名、defer 清理未检查 `.Error`）→ **已采纳修复**（改 `doHTTPJSON` 并检查 `.Error` 调 `t.Errorf`）。
- 子代理针对性验证（实测通过）：`gofmt -l` 4 文件无输出；`go vet ./internal/repo ./internal/httpapi` 通过；repo guard/sharing 聚焦测试通过；真实 MySQL 上 `TestFR002ConcurrentShareAndUnshareMySQL` 独立 DB 运行 PASS（5.25s，临时 DB 用后已删）；聚焦 catalog/FR-002 HTTP 测试 PASS。说明：执行器无 `gcc`，`-race`（cgo）不可用；以真实 MySQL 行锁与独立双连接池验证互斥。

## Spec

> Spec 对抗性子代理报告（基于 `git diff 9d4af758...HEAD`，1 条确认 finding）

原报告核心 finding：

- 【P1】取消共享确认或本地阻断后，`saveWorkflow` 正常返回导致「发布」继续写入并清空未保存草稿（R2.4/AC-08、R3.1/AC-13、NFR-003）。
  - 证据：`prepareWorkflowSandboxSave` 返回 `null` 时 `saveWorkflow` 正常 resolve `undefined`；`publishWorkflow` 未检查返回值继续 `POST /api/workflows/:id/publish`；`publishStoredWorkflow` 不校验沙箱引用可见性并落库新 Revision，随后前端 `clone(published)` 覆盖 `state.workflow`；预检弹窗 `data-check-save` 亦在取消后调用 `options.onSaved(undefined)`。
  - 处理：**已按 TDD 修复**（见迭代过程「代码审查第 1 轮修复」与下方验证记录），RED `1 !== 0` → GREEN `microsandbox-selection.test.mjs` 10/10 通过，全量 webtest 759 pass / 0 fail。
- 子代理其余对抗核查结论（确认无缺陷项）：LOOP/仓库保存均在 `tx` 内完成（`catalog.deps`/`catalog.notifications`/`catalog.projects` 已切到 `tx`），共享沙箱仅改 `Shared`，确认字段不落库，回滚覆盖角色共享，省略 `preferredSandboxId` 继承后仍校验，仓库首选拒绝特权沙箱，`toggleShare` 与服务端 R2.8 未确认拒绝、`sandboxes` 取消共享新文案及 Q21/定时任务/内置保护顺序均符合要求。
- 子代理针对性检查命令（原记录，均通过）：`go test -count=1 ./internal/httpapi/ -run 'TestFR002'`；`go test -count=1 ./internal/repo/ -run 'TestPutWorkflowWithSandboxSharing|TestPutRepositoryWithSandboxCheck'`；`go test ./web/ -run 'RevisionSync|ProjectAdminLayout'`；`cd webtest && node --test tests/microsandbox-selection.test.mjs tests/sop-sandbox-selection.test.mjs tests/i18n-flow-designer.test.mjs`（当时 23/23 通过）。

### Spec（返工轮次，对抗式审查，基于 `git diff cdc0c65b...e3854d00`）

Spec 子代理对抗审查结论：D-01 修复方向正确且无 FR-001/FR-002 契约回归；发现 1 条确认 P2 边界缺陷，已在本轮修复并验证：
- 【P2 → 已修复】`sandboxForUpdate` 吞掉非 `ErrRecordNotFound` 的 `SELECT … FOR UPDATE` 加锁错误（锁等待超时/死锁/连接中断）并返回 `exists=false`，导致 `PutSandboxWithGuard` 把锁失败当成「沙箱不存在」，跳过 `SandboxReferences`、Q15/Q19、AC-12、Q6、Q21 检查后在锁释放后写入。→ 已按 TDD RED→GREEN 修复（提交 `b60027a5`，RED `expected lock acquisition error, got nil` → GREEN 锁超时时返回错误、守卫零调用、沙箱原状态不变）。
- 对抗核查确认无问题项（子代理结论）：事务内 `tx` 句柄绑定无根库泄漏（`Sandbox`、`SandboxReferences`、`Workflows`、`ScheduleJobs`、`Repositories` 全走 `tx`）；`READ COMMITTED` 使锁后普通 SELECT 看到锁释放前提交；两侧均「先拿沙箱行锁、后写工作流」，无反向拿锁环（`PublishWorkflow` 仅普通 SELECT 沙箱）；保留默认沙箱不可取消共享、大小写/trim 匹配与 `AutoSelectSandbox` 跳过逻辑不变；检查顺序（Q15/Q19 → AC-12/Q6 → Q21 → PutSandbox）、中英文案、`code`/`blockers`/`impact`、200 `{"ok":true}` 与旧代码逐行一致；无定时任务/迁移/FR-003/FR-004 文件改动，测试仅新增无删除或弱化。
- 子代理针对性命令（均通过）：独立 MySQL DB 跑 `TestFR002ConcurrentShareAndUnshareMySQL`（60 轮真实并发）PASS；`internal/repo` 沙箱/共享聚焦测试 PASS；`internal/httpapi` FR-002/引用/取消共享聚焦测试 PASS（DB 用后即删，未触碰平台库 `agentflow`）。

### 代码变更

| 模块 | 类型 | 文件 | 变更摘要 |
| --- | --- | --- | --- |
| domain 沙箱选择 | 新增 | `internal/domain/sandbox_selection.go` | `RepositoryPreferredSandboxAllowed` 纯函数（`CatalogVisible`、非特权、`SandboxDriverKey` 属 `{docker,native,microsandbox}`）与 `SandboxReferenceUnavailableCode`、`SandboxShareConfirmationRequiredCode` 常量 |
| repo 沙箱选择事务 | 新增（返工修改） | `internal/repo/sandbox_selection.go` | `PutWorkflowWithSandboxSharing`（事务内 `sandboxForUpdate` MySQL 行锁重读、非 Auto 空/无效 ID 拒绝不回落默认、未确认 409、无权限或非同项目私有 403 精确文案、确认后仅 `Shared=true` 调 `PutSandbox` 再 `ValidateWorkflowSharing`+`putWorkflow`，全在同一 `tx` 事务含 `projects`/`notifications` 绑定）；`PutRepositoryWithSandboxCheck`；导出消息常量 SSOT。返工新增 `PutSandboxWithGuard`（同一 `FOR UPDATE` 行锁内执行引用守卫并写 `PutSandbox`）、`sandboxTxOptions`（MySQL `READ COMMITTED` 应用于上述三事务），`sandboxForUpdate` 返回 error 锁失败中止事务 |
| repo 共享校验 | 修改 | `internal/repo/catalog_sharing.go` | `ValidateWorkflowSharing` 项目可见性条件对齐 `domain.CatalogVisible`（保留私有沙箱拒绝原文案供定时任务发布契约） |
| HTTP handler | 修改 | `internal/httpapi/catalog.go` | `workflows` PUT `json.RawMessage` 双解析提取 `confirmShareSandbox`、普通 LOOP 走新事务方法、事务外预算 `canShareSandbox` 权限闭包；`repositories` 移除条件 `ConversationSandbox` 校验并在 `saveRepository` 统一走 `PutRepositoryWithSandboxCheck`；`sandboxes` PUT 取消共享命中共享 LOOP/`reserved` 时改新文案并配 `lang.Text` 英文（返工将 Q15/Q19、取消共享 Q6/共享 LOOP、Q21 检查与 `PutSandbox` 全部收进 `PutSandboxWithGuard` 行锁事务内，经 `sharedWorkflowUsesSandboxIn` 用 `txRepo` 检查）；`localizeSandboxSelectionError` 提供新 `apperr` 双语 |
| 前端共享 helper 与目录共享 | 修改 | `web/app/sops.js` | `sandboxOptionLabel`、`sandboxStaticHintText`、`sandboxOptionsWithInvalidHTML`、`renderSandboxSelectOptions`、`needsSandboxShareConfirm`、`confirmSandboxShareDialog`、`prepareWorkflowSandboxSave`、`markLocalSandboxShared`、`refreshSandboxesAfterInvalidReference`；`toggleShare` 支持二次共享确认、取消零 PUT 与成功后本地沙箱 `shared` 同步；预检 `data-check-save` 中止检查 |
| 前端 LOOP 入口 | 修改 | `web/app/flows.js`、`web/app.js` | 设置下拉新 label、失效 `<option disabled>`、静态/失效 hint；`saveWorkflow` 保存前失效阻断+共享确认+`confirmShareSandbox:true`+本地沙箱同步+`err.code` 局部刷新（保留 rethrow）；`syncSOPSandboxSelection`/`newWorkflow` 默认 Auto；`createSOPFromWizard` 校验与并发失效局部刷新（通用模板仍走 `clone` 且不传共享确认）；`publishWorkflow` 保存中止时停止发布；`#workflowSandbox.onchange` 更新 hint；保留 `defaultSOPSandbox` 仅供 `orchestrate.js` |
| 前端仓库抽屉 | 修改 | `web/app/repo_drawer.js` | `repoSandboxChoices` 支持 `microsandbox`（含 `!privileged` 与项目可见过滤）、统一 label、`disabled` 失效项、hint `change` 更新；`repoDrawerPayload` 始终显式带 `preferredSandboxId`；`saveRepoDrawer` 本地阻断与 `sandbox-reference-unavailable` 后刷新选项并保留输入/抽屉 |
| HTML 锚点 | 修改 | `web/index.html` | 新增 `id="workflowSandboxHint"`、`id="repoPreferredSandboxHint"`（`#sopSandboxHint` 原有；未新增 `<script>` 标签） |
| FR-001 整合（独立 merge 提交） | 合并 | 见提交 `9d4af758`（`bd3c96c9` 合入） | 合入 FR-001 驱动/配额/Dockerfile/引用保护代码，保留 FR-004；FR-002 提交 `git diff 9d4af758...HEAD` 不含这些文件 |

### 测试情况

#### 测试文件变更

| 测试文件 | 覆盖行为 | 变更 |
| --- | --- | --- |
| `internal/domain/sandbox_selection_test.go` | 错误码常量、仓库首选可见性/非特权/`docker`/`native`/legacy `seatbelt`/`bwrap`/`microsandbox`/未知驱动矩阵 | 新增 |
| `internal/repo/sandbox_selection_test.go` | LOOP Microsandbox/他项目共享/Auto 清空 ID/空 ID 不回填/越权私有与不存在 ID 无泄露/取消共享与删除失效；三种共享场景确认与 409/403 精确文案/幂等不改写/LOOP 取消共享不改沙箱；`sandboxes` 与 `workflows`（含私有角色共享）trigger 注入失败回滚快照全等；仓库首选校验/清空/绝不改沙箱共享；返工新增 `TestPutSandboxWithGuard`（守卫读锁内新状态、守卫错误回滚不改库、守卫放行落库） | 新增（返工追加用例） |
| `internal/httpapi/sandbox_selection_http_test.go` | AC-01～06、AC-11～15、R2.1～R2.8 三驱动（msb/docker/native）、R2.5 无共享权限 403 精确文案（`AGENTFLOW_AUTH_REQUIRED=true`）与同项目 Owner 正向、R3.3 仅改其他字段/省略字段拒绝及修复、R3.5 读取后并发取消共享拒绝且不写部分数据、AC-12 多个共享 LOOP 引用解除前后规则、viewer/非成员/跨项目/非 Owner/特权沙箱权限矩阵、`confirmShareSandbox` 不持久化进 `workflows.payload` | 新增 |
| `internal/httpapi/catalog_cases_test.go`、`catalog_test.go`、`workflow_sandbox_validation_test.go`、`workflow_save_error_guard_test.go` | 按 R2.8（409）与 R3.4（统一无泄露错误 + `code`）更新旧断言；新增缺失与未知 ID 错误文案完全一致（防存在性探测）断言；返工将 `catalog_cases_test.go` 单测直接调用等价的 `sharedWorkflowUsesSandboxIn`（同断言条件） | 修改 |
| `internal/httpapi/sandbox_selection_concurrency_mysql_test.go` | 真实 MySQL + 双连接池 + 双 HTTP handler 并发「确认共享私有沙箱 vs 取消共享」「已共享沙箱 LOOP 转共享 vs 取消共享」各 30 轮/次：不变量（共享 LOOP 必引用已共享沙箱）、状态码集合、409 逐字 `unshareConflictZh`、未确认 409 精确码下双方保持私有 | 新增（返工） |
| `internal/repo/sandbox_selection_mysql_test.go` | 真实 MySQL `innodb_lock_wait_timeout=1` 下第三方持行锁 1.5s：验证 `PutSandboxWithGuard` 加锁超时立即失败关闭、守卫零调用、原沙箱共享状态不被无保护改写 | 新增（返工审查修复） |
| `webtest/tests/microsandbox-selection.test.mjs` | 下拉 label 与共享标识/他项目私有不可见/新建默认与已有保留；Microsandbox 静态提示逐字一致、零 `/runner`/探测 GET、零新增 `setInterval`、无就绪可保存；LOOP 向导与设置保存回显、其他配置不变；仓库保存/改共享/清空/重开/与 LOOP 独立；共享确认四文案逐字、取消零 PUT 保留输入与私有状态、确认原子成功、已共享/Auto 不重复弹窗；目录 `toggleShare` 两层取消/确认；403 精确文案 toast；失效 `<option disabled>` 与原 ID 及仅改其他字段阻断、修复后保存；AC-14 并发失效保留输入、刷新沙箱、禁用原 ID、重选提示与修复成功；审查 P1 回归（发布与预检保存草稿在中止时不继续写入） | 新增 |
| `webtest/tests/sop-sandbox-selection.test.mjs`、`webtest/tests/i18n-flow-designer.test.mjs` | 仅将 R4 新建默认与 R1.8 新 label/摘要文案改变的断言更新为新规格，保留手动选择、刷新保留字段、通用模板 clone、内置沙箱英文本地化等覆盖并补充正向断言 | 修改 |

#### 验证命令与真实结果

| 验证命令 | 结果 | 说明与真实输出摘要 |
| --- | --- | --- |
| `git ls-remote origin 'refs/pull/3/*' 'refs/heads/dev'`；`git merge-base --is-ancestor bd3c96c9 origin/dev` | 已执行 | `origin/dev=babb1887`，`refs/pull/3/head=bd3c96c9`，`merge-base` exit=1（PR #3 未实际进入 `dev`） |
| `git diff babb1887 9d4af758 -- internal/runner web/app/runners.js` | 通过（零差异） | FR-001 merge 未回退任何 FR-004 runner/前端卡片代码 |
| `npm --prefix chatbot ci --include=dev --no-audit --no-fund && npm --prefix chatbot run build` | 通过 | 生成被 gitignore 的 `web/native-chat` 供 Go embed；`npm --prefix webtest ci --include=dev` 成功 |
| `GOCACHE=/tmp/agentflow-gocache go test ./internal/domain/... ./internal/repo/... ./web/... -count=1`（及审查后 `go test -p=4 ...`） | 通过 | 审查后 `internal/domain 0.014s`、`internal/repo 21.118s`、`web 13.719s`、`web/previewui 0.003s` 全部 `ok`（含 `app_bundle_test.go`、`syntax_test.go`、`project_admin_layout_test.go`、`workflow_revision_sync_test.go` 与 FR-001 资产测试） |
| `GOCACHE=/tmp/agentflow-gocache go test ./internal/httpapi/ -count=1 -timeout 10m` | 部分通过（仅基线同失败项失败） | 审查后运行耗时 338.2s（基线 `babb1887` 同环境单独运行耗时 261.0s，同样仅失败这 2 个）：仅 `TestMainBotBrowserStartsAndDrivesRunBrowser` 与 `TestBrowserStreamPushesFramesAndRunsCommands` 失败，均为 `"Agent 浏览器启动失败：当前运行环境不支持，或 Chromium 不可用"`。其余全部 `internal/httpapi` 测试（含 `TestFR002*`、`TestEnglishBootstrap*`、FR-001 `TestSandboxMicrosandbox*`、共享定时任务发布阻塞测试、revision/auth 测试）通过 |
| `GOCACHE=/tmp/agentflow-gocache go test -p=16 ./... -count=1 -timeout=4m`（plan 7.2 原命令） | 未全通过（环境/基线已知失败与超时） | exit=1；30+ 包 `ok`（含 `domain`、`repo`、`schedule`、`web` 等）。失败项：① `internal/httpapi` 在 `-p=16` 并发负载与 4m 预算下超时（该包基线单独运行就需 ~261s），超时日志显示 2 个 Chromium 浏览器测试失败；② `internal/runner` `TestRunnerStartsPanelBrowserInRunSandbox`（Chromium 沙箱）；③ `internal/engine` `TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock`、④ `internal/gitwork` 2 项、⑤ `internal/runtime` 6 项（`mkdir /var/tmp/...: read-only file system`、git index.lock/ ceiling 环境限制）。③④⑤ 已在干净 `babb1887` worktree 上用同一命令/聚焦命令逐项复现完全相同的失败用例名（证明与本改动无关） |
| `cd webtest && npm test`（即 `npm --prefix webtest test`，`node --test --test-concurrency=4 'tests/**/*.test.mjs'`） | 通过（exit=0） | 审查后最终运行：`tests 760, pass 759, fail 0, skipped 1, duration_ms 371327`（唯一 skip 为既有 `conditional-routing-integration.test.mjs` 无 `LOOPFORGE_ROUTING_TEST_URL` 跳过，未新增任何 skip） |
| `go test ./internal/schedule/...`（在 `-p=16` 全量输出中）及 `webtest` 的 `*schedule*` / `i18n-schedules.test.mjs` | 通过 | `internal/schedule` `ok 3.679s`；`shared_schedule_assets_test.go` 在 `internal/repo` 全量中零改动通过；`webtest` 全量 0 失败覆盖所有 schedule 与 `i18n-schedules` 测试（AC-18） |
| `gofmt -l`（改动 Go 文件）、`go vet ./internal/domain ./internal/repo ./internal/httpapi` | 通过 | 均无输出/exit 0 |
| 保护文件 `git diff --name-only 9d4af758..HEAD` 核对 | 通过 | 仅 19 个 FR-002 代码/测试文件；不含 `migrations`、`conversation_sandbox.go`、`internal/runner`、`runner_microsandbox`、定时任务 UI（`schedule*`/`shared-schedules.js`）、`ScheduleJob` 领域或保存 handler、`shared_schedule_assets.go` |
| **返工验证（HEAD `b60027a5`）**：`go build ./...`、`go vet ./internal/repo ./internal/httpapi`、改动文件 `gofmt -l` | 通过 | 全部 exit=0、gofmt 无输出 |
| `GOCACHE=/tmp/agentflow-gocache go test ./internal/domain/... ./internal/repo/... ./internal/schedule/... ./web/... -count=1 -timeout 10m` | 通过（exit=0） | 审查修复后最终复跑：`domain 0.050s`、`repo 22.907s`、`schedule 2.390s`、`web 14.781s`、`web/previewui 0.003s` 全部 `ok` |
| `GOCACHE=/tmp/agentflow-gocache go test ./internal/httpapi/ -count=1 -timeout 10m`（返工全量两次：4 文件版与审查修复后版） | 仅基线同失败项失败 | 两次分别耗时 `274.678s`、`265.134s`，`--- FAIL:` 均仅 `TestMainBotBrowserStartsAndDrivesRunBrowser` 与 `TestBrowserStreamPushesFramesAndRunsCommands`（无 Chromium，基线 `babb1887` 相同 2 项失败，上游测试报告 7.3 已证实）；其余含 `TestFR002*`、`catalog_cases_test`（新 helper）、Q6/Q15/Q19/Q21/内置沙箱保护全部通过 |
| 一次性 MySQL 8.0 容器：`AGENTFLOW_TEST_MYSQL_DSN` 跑 `TestFR002ConcurrentShareAndUnshareMySQL`（`httpapi`）与 `TestMySQLPutSandboxWithGuardLockErrorFailsClosed`（`repo`） | 通过 | 并发测试修复前 round 0 即 RED（两种模式均 `share=200 unshare=200` 且 LOOP 共享/沙箱私有）；修复后累计 `-count=5`、`-count=3` 及最终干净 DB `-count=5` 多次运行共 **>20 次完整测试（>1200 个并发轮次）全 PASS**。锁超时测试修复前 RED（`got nil`，沙箱被改写）→ 修复后 `-count=3` 两次（共 6 轮）全 PASS（最终干净 DB 运行 `9.944s` 含 3 轮通过）。另 `internal/repo -run 'Sandbox|Sharing|Workflow'` 带真实 MySQL DSN 跑通 `ok 14.193s` |
| 最终真实平台二进制（`b60027a5`）+ MySQL 8.0 黑盒：上游 `fr002-e2e.test.mjs`、`e2e/api/10-catalog.test.mjs`、自写修订感知竞态脚本 `fr002-rework-race-verify.mjs` | 通过 | 上游黑盒 **15 tests / 15 pass / 0 fail（exit=0）**，含此前失败的 `MySQL row-lock path`、MySQL 触发器注入回滚（AC-10）、AC-12 逐字文案（日志 `.test-env/logs/rework-final-fr002-e2e.log`）；`10-catalog` 11 pass / 1 skip（无通用模板既有跳过）/ 0 fail；160 轮修订感知真实 TCP 并发（80 轮确认共享私有沙箱 + 80 轮已共享沙箱 LOOP 转共享）`inconsistent: 0`，所有终态均为双方一致共享或一致私有（日志 `rework-final-race-verify.log`） |
| `cd webtest && node --test --test-concurrency=4 tests/*sandbox*.test.mjs tests/*schedule*.test.mjs`（返工前端零改动，聚焦回归） | 通过（101/101，exit=0） | 含 `microsandbox-selection`、`sop-sandbox-selection`、`assets-sandbox-microsandbox`、`i18n-schedules`、`shared-schedules` 等 9 个文件，`tests 101, pass 101, fail 0`（54.9s） |
| 返工范围与临时环境清理 | 通过 | 返工提交相对 `cdc0c65b` 共 6 个代码/测试文件（`catalog.go`、`catalog_cases_test.go` 仅 1 行等价调用、`sandbox_selection.go`、3 个测试文件），无前端文件改动；保护路径 grep 为空；一次性平台与 MySQL 容器已 `fr002-platform.sh stop` 停止并删除容器、`.test-env/run`（含 token）及 `/tmp/agentflow-gocache`，`git status` 干净 |

#### AC-01～AC-18 验收证据索引

| AC / 场景 | 验证证据（真实测试） | 结论 |
| --- | --- | --- |
| AC-01 创建选 Microsandbox 重开回显（R1.1） | Go `TestFR002LoopAndRepoMicrosandboxSelectionHTTP/AC-01...`；webtest `R1.1/R1.2/R4.2/AC-01/AC-02...`（创建→PUT body→重开 `renderWorkflowMeta` 选中与 label） | 通过 |
| AC-02 切换沙箱其他配置不变（R1.2） | 同上 Go/前端测试：名称、说明、tags、`shared` 等逐一相等 | 通过 |
| AC-03 仓库首选保存/修改/清空/回显（R1.3） | Go `AC-03_repository_preferred_save_change_clear_and_reopen`；webtest `R1.3/.../AC-03...`（A→B 共享 Microsandbox→`''` 跟随 LOOP→每次重开抽屉/GET 接口断言） | 通过 |
| AC-04 选他项目已共享沙箱（R1.4） | Go AC-04（他项目 `shared:true` Microsandbox 在 LOOP 与仓库保存 200）；webtest `前端开发环境 · Microsandbox · 共享` label 与选择保存回显 | 通过 |
| AC-05 他项目私有不可见且直调被拒原值不变（R1.5） | Go AC-05（LOOP/仓库返回 400 + `sandbox-reference-unavailable`，响应不含私有沙箱名 `FOREIGN_SECRET...`，DB 原值不变）；webtest 两处下拉均无 `其他项目秘密沙箱` | 通过 |
| AC-06 无就绪机器可保存、提示一致、零探测（R1.6/NFR-001） | Go AC-06（`runner_microsandbox` 表计数 0 下两处保存 200）；webtest `R1.6/AC-06/NFR-001`（三处 hint 逐字等于 `仅支持已就绪的 Microsandbox 执行机器。`，零 runner/探测 GET、零新增 `setInterval`、保存成功） | 通过 |
| AC-07 三种共享场景弹指定框，确认同时保存（R2.1～2.3） | Go `TestFR002ShareLinkageHTTP` 对 Microsandbox、Docker、native 三驱动逐一验证 R2.1/R2.2/R2.3 与确认后 LOOP `shared` 及沙箱 `shared`；webtest `R2.1-R2.4...` 断言四字符串逐字一致与确认 PUT 含 `confirmShareSandbox:true`；目录 `toggleShare` R2.2 同验 | 通过 |
| AC-08 取消无数据变更且保留输入（R2.4） | webtest 点「取消」零 PUT、DOM 与 `state.workflow` 编辑保留、沙箱仍私有；`toggleShare` 任一层取消零 PUT；P1 修复后 `publishWorkflow` 取消也零发布零写入 | 通过 |
| AC-09 无共享权限拒保存并精确提示（R2.5） | Go `R2.5`（认证开启下非管理员确认共享平台私有沙箱 → 403，message 逐字 `你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。`，DB 未变）；webtest 收到 403 后 toast 精确文案且输入保留 | 通过 |
| AC-10 任一写入失败两者保持原状态（R2.6/NFR-003） | Go `TestPutWorkflowWithSandboxSharingRollback`：SQLite trigger 分别令 `sandboxes` UPDATE 与 `workflows` INSERT 抛错，断言 `sandboxes`、`workflows`、`agents` 表前后 payload 快照完全一致 | 通过 |
| AC-11 LOOP 取消共享不改沙箱共享（R5.1） | Go `AC-11_LOOP_unshare_does_not_unshare_sandbox` 与 repo 三驱动循环内取消 LOOP 共享后沙箱仍 `Shared=true` | 通过 |
| AC-12 被共享 LOOP 引用禁取消共享并给新文案（R5.2/R5.3，含 NFR-003 并发取消共享） | Go `AC-12`：409 且 body `error` 精确等于 `该沙箱正在被共享 LOOP 引用，请先解除引用或取消相关 LOOP 的共享。`；解除一个仍被第二个共享 LOOP 引用时仍 409，全部解除后按原规则 200。返工新增真实 MySQL 并发：`TestFR002ConcurrentShareAndUnshareMySQL` 顺序竞争下被共享 LOOP 引用的取消共享一律被 409 拒绝且逐字文案一致，或取消共享先赢时 LOOP 保存被拒/重共享沙箱，任何交错下不出现「共享 LOOP + 私有沙箱」；真实平台 TCP 黑盒 160 轮 + 上游 e2e `MySQL row-lock path` 0 不一致 | 通过（含真实并发） |
| AC-13 失效禁用原 ID，修复前禁保存（含仅改其他字段/API/省略字段）（R3.1～R3.4） | Go `TestFR002InvalidSandboxReferenceHTTP`（仅改名称、LOOP 省略 `sandboxProfileId`、仓库省略 `preferredSandboxId` 均 400 + code 且 DB 不变，改 Auto/`""` 放行）；webtest `R3.1/R3.2/AC-13`（`disabled` 属性、文本 `已不可用 · 原ID`、`value` 原 ID、页面仅改其他字段保存零请求、改选后保存成功） | 通过 |
| AC-14 编辑期间失效：服务端拒绝、页面保留输入并刷新选项（R3.5） | Go `R3.5`（读后并发取消共享，保存 400 且原配置未写）；webtest `R3.5/AC-14`（首次 PUT 400 `code` 后断言重新请求 `GET /api/sandboxes`、名称/说明/分支输入保留、出现并选中 `disabled` 原 ID 项、hint 含重新选择、修复后再存成功） | 通过 |
| AC-15 LOOP 与仓库选不同沙箱独立保存（R1.7） | Go AC-15（LOOP 绑 A、仓库首选 B，分别改其他字段保存后各自不变）；webtest 同验 | 通过 |
| AC-16 新建 LOOP 默认 Auto，新建仓库默认跟随 LOOP（R4.1） | webtest `R1.8/R1.4/R4.1/AC-16`（含 `newWorkflow` 在无沙箱时也 `autoSelectSandbox:true`）及更新后的 `sop-sandbox-selection.test.mjs` | 通过 |
| AC-17 Docker/native 回归与历史有效配置保留（R6.1/R6.2） | 共享联动与回滚、失效测试均对 `docker`、`native`（及 domain 层 legacy `seatbelt`/`bwrap`）参数化验证；`ValidateWorkflowSharing` 全量既有 repo 测试与全量 `internal/httpapi` 非浏览器测试通过；编辑不改沙箱保留原绑定测试通过 | 通过 |
| AC-18 定时任务零新增与回归（R6.3） | `git diff` 证实定时任务 UI、handler、`ScheduleJob`、`shared_schedule_assets.go`、测试断言零改动；`shared_schedule_assets_test.go`、`internal/schedule` 与全部 webtest schedule 用例零改动通过 | 通过 |

#### 非功能与故事覆盖（US/NFR）

- US-001～US-004：分别由 AC-01/02/04～06/16、AC-03/04/15/16、AC-07～12、AC-13/14 证据覆盖。
- NFR-001（性能/零探测零轮询）：前端测试显式计数 `setInterval` 与 `/runner|probe|readiness|status/` GET 为 0；后端 `PutWorkflowWithSandboxSharing`/`PutRepositoryWithSandboxCheck` 仅访问 `sandboxes`/`workflows`/`repositories` 及既有角色共享表，`git diff` 无 `RunnersRepo` 或探测调用。
- NFR-002（安全隐私）：`requireProjectWriter`（含 `previousProjectID` 防跨项目改 ID）与 `canManageProjectRepositories` 原样保留并有 403 矩阵测试；错误文案统一且测试断言不含他项目私有沙箱名与 ID；`canShareSandbox` 与沙箱写权限对齐（项目写权限或平台级管理员），仓库 `!Privileged` 及 Microsandbox `ValidateSandboxAssets`（`privileged`/`readOnlyRootFS` 拒 true）由 FR-001 既有测试全量回归通过。
- NFR-003（原子可靠）：LOOP 保存与沙箱取消共享均在单 `tx` 事务内持有**同一沙箱行 `FOR UPDATE` 锁**完成校验与写入（互斥锁顺序：先沙箱行锁后工作流写），事务级 `READ COMMITTED` 保证等锁后读到最新提交；加锁失败立即中止事务（失败关闭，不当作沙箱不存在）。两类 trigger 写入失败快照回滚全等（上游测试节点另已在 MySQL 触发器验证 AC-10）；取消零写入保留输入；`err.code` 局部刷新不动输入。**更正前版记录表述**：前版 NFR-003 仅有顺序失效测试，测试节点据此指出并发测量缺口（D-01）；本轮已补齐真实 MySQL 双连接池 HTTP 并发测试（>1200 轮次）与真实平台 TCP 并发验证，非仅凭顺序测试声称覆盖。
- NFR-004（兼容与流程）：规则按 `SandboxProfile` 层统一适用各驱动；未改 FR-003/FR-005/FR-006 与定时任务；保留 SPEC/方案审核产物与记录；双轴独立审查完成并修复 P1；PR 留待验收后节点向 `dev` 发起、不自动合并。

### 未执行或受阻项（真实记录）

1. **Chromium-in-sandbox 浏览器测试失败（环境受阻，非本需求代码缺陷）**：`internal/httpapi` 的 `TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands` 与 `internal/runner` 的 `TestRunnerStartsPanelBrowserInRunSandbox`。在干净基线 `babb1887`（新建 detached worktree，复制构建的 `web/native-chat`）运行同样失败并给出 `"Agent 浏览器启动失败：当前运行环境不支持，或 Chromium 不可用"`（`internal/runtime/browser.go` 内沙箱内启动浏览器返回 false；容器内 `bwrap` 命名空间限制）。设置 `AGENTFLOW_CHROMIUM=/home/oldflame-jm/.cache/ms-playwright/chromium-1260/chrome-linux64/chrome` 后沙箱内仍失败。基线对比结果与我们的分支完全一致。
2. **其他基线环境测试失败（非本次改动）**：`internal/engine` 的 `TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock`、`internal/gitwork` 的 `TestCIncludesOutputOnFailure`/`TestDefaultWorkBranchMayStillBeCreated`（git 报「不是 Git 仓库」/远端引用读取受限，环境带 `GIT_CEILING_DIRECTORIES` 与自定义 `GIT_CONFIG_*` helper）、`internal/runtime` 的 6 个测试（`mkdir /var/tmp/loopforge-managed-cli-*: read-only file system` 与 git index.lock 环境行为）。均已在干净 `babb1887` worktree 逐项复现相同失败用例名；这些包不含本次改动文件（除共享 `domain`/`repo` 接口，而本次未改 `engine`/`gitwork`/`runtime` 源码）。
3. **`go test -p=16 ./... -count=1 -timeout=4m` 中 `internal/httpapi` 4m 超时**：`internal/httpapi` 在干净基线 `babb1887` 上单独运行就需 260.97s（仅 2 个浏览器测试失败），`httpapi` 自身默认/长超时可跑完；`-p=16` 并发负载下 240s 预算不足。补充运行 `go test ./internal/httpapi/ -count=1 -timeout 10m` 已证明全量非浏览器测试通过。
4. **完整 `make test-mysql` 全量矩阵未在本实现节点重跑**：上游测试验证节点已执行等价命令（536 PASS，1 个稳定失败 `TestMySQLReadsObserveExternalChangesWithoutReload` 在 dev 基线同样失败，另有 4 个准入类全量顺序敏感用例聚焦重跑在 HEAD 通过，区域未被 FR-002 触碰）。本轮返工启动了一次性 `mysql:8.0` 容器并以 `AGENTFLOW_TEST_MYSQL_DSN` 实测了全部新增 MySQL 专有测试（`TestFR002ConcurrentShareAndUnshareMySQL`、`TestMySQLPutSandboxWithGuardLockErrorFailsClosed`）及 `internal/repo` 的 `Sandbox|Sharing|Workflow` 用例（全部通过），同时以真实 MySQL 平台二进制跑了上游 15 个黑盒 e2e（全过）；未重跑 536 项全量 MySQL 顺序矩阵。
5. **真实 Microsandbox 执行机器/VM 端到端运行未执行（非目标）**：需求明确本次配置保存不新增探测、不实现 FR-005/006 与虚拟机执行，故仅验证配置层选择/校验/回显/保护，不启动真实 Microsandbox VM。
6. **推送分支与向 `dev` 发起 PR 未在本实现节点执行（流程边界）**：按 plan 7.3「将代码与测试交付后续独立评审、代码验收节点，验收通过后向 `dev` 发起 PR（描述注明包含/依赖 PR #3 FR-001 且目标分支为 `dev`），不自动合并」，本节点仅将提交保留在本地工作分支 `feature/requirement-6-20261230-0235`（返工前 `HEAD=cdc0c65bff7893ca6f1d7ecadc045a3733082011`；本轮返工后最终 `HEAD=b60027a5660fc6153eeaebb20d5675bbe89a0b0a`，在 `cdc0c65b` 上新增 `e3854d00` 与 `b60027a5` 两个并发修复提交），未 push、未建 PR、未合并。后续节点发起 PR 时请在描述中注明本分支包含 FR-001（PR #3，`c4401c90..bd3c96c9`）依赖、基于 `babb1887` 保留 FR-004，目标分支 `dev`。

### 功能影响范围

#### 直接变更的功能

- LOOP 创建向导与流程设置「运行沙箱环境」：支持 Microsandbox 选择/保存/回显，统一 `名称 · 驱动类型（· 共享）` label，新建默认「由 Agent 选择」，选中 Microsandbox 显示精确静态提示且无探测，失效引用显示 `已不可用 · 原ID` 禁用项并阻断保存、并发失效局部刷新。验证：上述 Go HTTP 与 webtest 全部通过。
- 项目代码仓库编辑抽屉「首选沙箱」：支持 Microsandbox 选择/修改/清空/回显与他项目已共享沙箱，默认「跟随 LOOP 的设置」，非特权与驱动白名单服务端事务校验（不再限制为对话沙箱驱动），省略字段仍校验最终值，失效禁用项与并发失效处理。验证：上述 Go HTTP、repo 与 webtest 全部通过。
- 共享 LOOP 与私有沙箱共享联动及沙箱取消共享保护：三种场景二次确认（前端三处入口 + 目录 `toggleShare`），确认后同一事务原子共享并保存 LOOP，未确认 409、无权限 403 精确文案、失败全回滚；LOOP 取消共享不改沙箱；被共享 LOOP 引用取消共享返回新 409 文案并保留内置/定时任务/Q15/Q19/Q21 保护（所有引用检查与写入收进同一沙箱行锁事务，与随 LOOP 共享串行互斥，覆盖并发取消共享）；发布/预检在保存中止时不再继续执行。验证：repo 回滚故障注入、锁超时失败关闭测试、真实 MySQL 双连接池 HTTP 并发测试、真实平台 TCP 并发黑盒、HTTP 全矩阵与 webtest 通过。

#### 可能受影响的关联功能

- `PUT /api/sandboxes` 沙箱编辑（非取消共享的普通改名/配额保存、创建新沙箱）：现在也统一经过 `PutSandboxWithGuard` 事务（首步锁沙箱行，按行内最新 `locked` 状态重跑 Q15/Q19、取消共享与 Q21 检查），响应契约不变；`PutRepositoryWithSandboxCheck` 增加 MySQL `READ COMMITTED` 事务选项（重读沙箱共享状态更及时）。验证：全量 `internal/httpapi` 非浏览器测试与 `internal/repo` 全部通过。
- 非通用 LOOP 的其他 `PUT /api/workflows` 调用入口（如手动改名保存）：非 Auto 且省略或空 `sandboxProfileId` 会被服务端 400 拒绝（D4/R3.3 明确要求的防绕过语义；官方前端始终提交完整 LOOP 对象）。已验证：全量 `internal/httpapi` 非浏览器测试全部通过。
- 共享定时任务发布与取消共享引用保护：`ValidateWorkflowSharing` 可见性对齐 `CatalogVisible`、`ShareWorkflow` 未确认私有沙箱仍拒绝原文案。验证：`internal/repo`（含 `shared_schedule_assets_test.go`）、`internal/schedule` 与 `webtest` `i18n-schedules.test.mjs` 等全部零改动通过。
- AI 编排 LOOP 草稿（`orchestrate.js` `shellForAIWorkflow`）：仍复用保留的 `defaultSOPSandbox` 回退。验证：`webtest/tests/orchestrate-ai.test.mjs` 全量通过。
- 通用模板编辑/复制与 `clone`：通用模板分支与 `POST /api/workflows/:id/clone` 私有副本逻辑未改，仍走原 `requireWorkflowSandbox`/`adoptGenericWorkflow`。验证：`TestCatalog*`、`generic_workflows_test.go`、webtest `generic-adoption-catalog.test.mjs` 全量通过。
