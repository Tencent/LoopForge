# FR-002 独立代码评审报告 · 在 LOOP 与项目仓库中选择 Microsandbox

- 评审角色：全栈开发 LOOP · 独立评审（独立于实现者，未采信实现者的测试声明）
- 日期：2026-12-30
- 仓库：`LoopForge`（github:manzusaka/LoopForge），本地目录 `./LoopForge`
- 评审模式：`delegation`（OCR CLI 负责文件范围与规则解析，本 Agent 逐文件分析）
- 评审范围：`--from dev --to HEAD`（range 模式）；`dev`=`babb1887`，`HEAD`=`b60027a5`，merge-base=`babb1887`，分支 `feature/requirement-6-20261230-0235`；工作树干净（`git status` 无改动）
- 范围说明：`dev..HEAD` 共 12 个提交，其中 6 个是通过合并提交 `9d4af758` 带入的 FR-001（Microsandbox 驱动，PR #3）提交，6 个是 FR-002 提交。两类改动都在本次范围内，但发现与结论以 FR-002 为主，FR-001 部分仅记录可见的行为变化。
- 业务背景来源：需求正文（`.agentflow/inputs/agent-mxirq69c-37yk/requirementmd.md`，与任务书内联一致）、上游 design.md / plan.md / test-report.md、返工反馈（上游轮次最终 pass，遗留 O-1）、仓库 `AGENTS.md`。背景摘要经 OCR `--background-file` 传入（2090 字符，OCR 提示略超 2000 字符建议值，不影响执行）。
- OCR 工具：`ocr` 在主机上未预装（`command not found`）；按技能规则安装到临时前缀 `/tmp/ocr-cli`（`@alibaba-group/open-code-review@1.15.6`），`preview` 与 `rule` 均使用 `--format json --from dev --to HEAD`。未使用 OCR 原生模式。
- `loop-review` 技能：当前技能列表中不可用，Standards 与 Spec 维度由本 Agent 直接对照 `AGENTS.md` 与需求正文逐项检查（见 §5），覆盖不受影响。

---

## 1. 覆盖率

| 指标 | 值 |
|---|---|
| `total_files`（范围内变更文件） | 47 |
| `reviewable_files`（OCR 可评审） | 23 |
| `reviewed_files` | 23 |
| `skipped_files`（OCR 排除，未计入已评审） | 24 |
| `coverage_rate`（已评审 / 可评审） | **100%** |

### 1.1 已评审文件清单（23/23）

| # | 路径 | 状态 | 规则组 | 结论 |
|---|---|---|---|---|
| 1 | `internal/domain/assets.go` | modified | Go | reviewed（FR-001 为主，见 §4-B6） |
| 2 | `internal/domain/dockerfile_check.go` | added | Go | reviewed（FR-001） |
| 3 | `internal/domain/sandbox_references.go` | added | Go | reviewed |
| 4 | `internal/domain/sandbox_selection.go` | added | Go | reviewed |
| 5 | `internal/domain/sandbox_switch.go` | added | Go | reviewed（FR-001） |
| 6 | `internal/httpapi/catalog.go` | modified | Go | reviewed（见 M-01/M-02/M-03） |
| 7 | `internal/httpapi/server.go` | modified | Go | reviewed |
| 8 | `internal/repo/catalog.go` | modified | Go | reviewed（见 M-02） |
| 9 | `internal/repo/catalog_sharing.go` | modified | Go | reviewed |
| 10 | `internal/repo/sandbox_references.go` | added | Go | reviewed |
| 11 | `internal/repo/sandbox_selection.go` | added | Go | reviewed |
| 12 | `web/app.js` | modified | JS | reviewed |
| 13 | `web/app/assets.js` | modified | JS | reviewed（FR-001 为主） |
| 14 | `web/app/flows.js` | modified | JS | reviewed（见 M-01） |
| 15 | `web/app/repo_drawer.js` | modified | JS | reviewed（见 M-03） |
| 16 | `web/app/sops.js` | modified | JS | reviewed（见 M-01） |
| 17 | `web/i18n-en.js` | modified | JS | reviewed |
| 18 | `web/index.html` | modified | Generic | reviewed |
| 19 | `webtest/tests/assets-agents.test.mjs` | modified | JS | reviewed（断言随 FR-001 Q5 决定调整，未弱化） |
| 20 | `webtest/tests/assets-sandbox-microsandbox.test.mjs` | added | JS | reviewed |
| 21 | `webtest/tests/i18n-flow-designer.test.mjs` | modified | JS | reviewed（断言随 R1.8/R4 调整，未弱化） |
| 22 | `webtest/tests/microsandbox-selection.test.mjs` | added | JS | reviewed |
| 23 | `webtest/tests/sop-sandbox-selection.test.mjs` | modified | JS | reviewed |

### 1.2 OCR 排除文件（24，不计入已评审）

| 原因 | 文件 |
|---|---|
| `unsupported_ext`（Markdown 文档，6 个） | `docs/spec/issue-2/{design,implementation,plan,requirement,review,test-report}.md` |
| `default_path`（Go 测试文件，18 个） | `internal/domain/{dockerfile_check,sandbox_microsandbox,sandbox_selection,sandbox_switch}_test.go`；`internal/httpapi/{catalog_cases_test,catalog_eval_cases_test,catalog_test,default_sandbox_test,english_i18n_test,sandbox_microsandbox_http_test,sandbox_selection_concurrency_mysql_test,sandbox_selection_http_test,workflow_sandbox_validation_test,workflow_save_error_guard_test}.go`；`internal/repo/{sandbox_references_test,sandbox_selection_mysql_test,sandbox_selection_test,sandbox_switch_test}.go` |

Go 测试文件虽被 OCR 默认排除，但本评审将其作为证据阅读（用于核对 AC 覆盖与断言强度），并实际执行了其中可运行的测试（见 §6）。

---

## 2. 发现（按严重度）

### Critical

无。

### High

无。

### Medium

#### M-01 · 前端未响应服务端返回的「需确认共享沙箱」（409 `sandbox-share-confirmation-required`）

- 位置：`web/app/sops.js:52-70`（`prepareWorkflowSandboxSave`）、`web/app/sops.js:115-129`（`toggleShare` workflow 分支）、`web/app/flows.js:1695`（`saveWorkflow` 的 catch 分支）
- 类别：bug / 交互契约
- 触发条件：页面加载后，目标私有沙箱被其他用户取消共享（该操作允许，因为引用它的 LOOP 尚未共享）。当前用户本地 `state.data.sandboxes` 仍标记 `shared=true`，于是 `needsSandboxShareConfirm` 返回 false，不弹窗、不带 `confirmShareSandbox` 直接保存/共享 LOOP。服务端正确地返回 409 `sandbox-share-confirmation-required`（`internal/repo/sandbox_selection.go:45-47`）。
- 影响：前端只 `toast(e.message)`（「共享 LOOP 绑定私有沙箱需确认后一并共享」），没有任何确认入口，也不刷新沙箱列表；用户必须手动刷新页面才能完成 AC-07 的三种共享场景之一。服务端行为正确（不会未确认即共享，AC-08/AC-10 不受影响），问题仅在客户端的死胡同。
- 证据：`grep -rn "sandbox-share-confirmation-required" web/app` 无任何匹配；`saveWorkflow` 与 `toggleShare` 的 catch 分支只处理 `revision conflict` 与 `sandbox-reference-unavailable`。
- 修复建议：在 `saveWorkflow` 与 `toggleShare` 的 catch 中识别 `e.code==='sandbox-share-confirmation-required'`：先 `refreshSandboxesAfterInvalidReference()`，再调用 `confirmSandboxShareDialog()`，确认后以 `confirmShareSandbox:true` 重试一次；取消则保留编辑内容并返回。可复用现有 `markLocalSandboxShared` 更新本地状态。

#### M-02 · `POST /api/workflows/:id/revisions/:rev/restore` 绕过新的引用/权限校验

- 位置：`internal/repo/catalog.go:1152-1168`（`RestoreWorkflowRevision` → `r.PutWorkflow(wf)`）、`internal/httpapi/catalog.go:1712-1735`
- 类别：security / 需求符合性（AC-13「直接调用 API 同样不能绕过」、AC-05）
- 触发条件：LOOP 某历史版本引用了沙箱 X；X 当时已共享，之后被取消共享（允许，因为该 LOOP 当前版本未共享或已改选）。用户对该 LOOP 调用恢复版本接口。恢复路径调用旧 `PutWorkflow`，只做 `r.Sandbox(id)` 存在性检查（`putWorkflow`，`internal/repo/catalog.go:781-785`），不检查 `CatalogVisible`，也不走 `PutWorkflowWithSandboxSharing`。
- 影响：恢复成功后，LOOP 持有对本项目不可见（他项目私有）沙箱的引用，这与主保存路径被拒绝的行为不一致；若被恢复的版本 `shared=true`，还会在无确认的情况下持久化一个「共享 LOOP 绑定私有沙箱」的状态（不会共享沙箱本身）。后续编辑会被前端禁用选项与服务端正确阻断，运行时准入属 FR-006 范围，因此影响有界；但它是用户可直接调用的写接口，属于需求明确要求封堵的 API 绕过。
- 证据：`grep -rn "\.PutWorkflow(" internal` 显示 `RestoreWorkflowRevision` 是唯一一个由用户写接口触达、且请求体完全来自历史版本（而非内部派生字段）的直接调用。
- 修复建议：`RestoreWorkflowRevision` 改为经 `PutWorkflowWithSandboxSharing(wf, false, nil)` 持久化（恢复版本不应隐式共享沙箱，`confirmShareSandbox=false` 时服务端会要求确认或拒绝），并在 handler 用 `localizeSandboxSelectionError` 包装错误；补一条 HTTP 测试覆盖「恢复引用已失效沙箱的版本 → 400 `sandbox-reference-unavailable`，LOOP 保持当前版本」。

#### M-03 · 议题页仓库表单没有首选沙箱选择器，却会因失效引用被拒绝保存

- 位置：`web/app/issues.js:1127`（`saveRepository`，PUT `/api/repositories` 不携带 `preferredSandboxId`）；服务端 `internal/httpapi/catalog.go:121-125` 在字段省略时保留既有引用并在 `PutRepositoryWithSandboxCheck` 中校验。
- 类别：bug / 交互
- 触发条件：仓库已保存的首选沙箱随后被删除或取消共享；用户在议题页的仓库表单修改任意其他字段并保存。
- 影响：按 AC-13 这是预期的阻断（服务端返回「所选首选沙箱不可用，请重新选择或选择跟随 LOOP 的设置」），但该表单没有选择器也没有处理 `sandbox-reference-unavailable`，用户在此入口无法修复，只能去项目管理的仓库抽屉。属于提示不完整，不是数据风险。
- 修复建议：在该表单的 catch 中识别 `sandbox-reference-unavailable`，提示用户前往仓库编辑抽屉修复（或在表单中复用 `renderRepoPreferredOptions`）。

### Low

#### L-01 · `sandboxForUpdate` 把数据库读取失败映射为「引用不可用」

- 位置：`internal/repo/sandbox_selection.go:142-156`、`internal/repo/catalog.go:475-497`
- 说明：`CatalogRepo.Sandbox()` 在 `ErrRecordNotFound` 之外的数据库错误或 payload 解析失败时也返回 `ok=false`，于是 `PutWorkflowWithSandboxSharing` / `PutRepositoryWithSandboxCheck` 会以 400 `sandbox-reference-unavailable`（而非 500）拒绝保存，并触发前端「刷新选项、请重选」的提示。这是 `Sandbox()` 的既有契约，不是本次引入，但新代码首次把它暴露为用户可见的「重选」提示。建议在 `sandboxForUpdate` 中区分「不存在」与「读取失败」。
- 影响：瞬时数据库故障时用户被误导去重选；数据不受影响（事务回滚）。

#### L-02 · 共享沙箱步骤对既有档案重新执行完整校验

- 位置：`internal/repo/sandbox_selection.go:53-55`（`catalog.PutSandbox(profile)`）
- 说明：共享时调用 `PutSandbox` 会经过 `SwitchSandboxProfile` + `ValidateSandboxAssets`（含 FR-001 的配额、Dockerfile 静态检查）。若已存储的旧档案不再满足当前校验规则，LOOP 保存与共享会一起失败，错误信息是沙箱校验文案而非共享相关文案。因在同一事务内，失败时两者均不变（AC-10 仍满足）。建议改用仅更新 `shared` 字段的写入，或预先返回更明确的错误。

#### L-03 · 沙箱删除与 LOOP 保存之间未串行化（既有竞态，影响有界）

- 位置：`internal/httpapi/catalog.go:1096-1111`（`deleteCatalogAsset` → `refs` 扫描 → `DeleteSandbox`）
- 说明：D-01 修复让「取消共享」与「LOOP 共享保存」在同一沙箱行锁上串行化，但删除路径仍是「扫描引用 → 删除行」两步且不加锁。若 LOOP 保存在扫描之后、删除之前提交（LOOP 保存持有该行锁直至提交，DELETE 会等待锁释放后继续），结果是 LOOP 引用已删除沙箱。该竞态在本次改动前已存在；结果正是需求已定义的「失效引用」状态（前端显示禁用原 ID，后续保存被阻断），运行时准入会报 `sandbox profile not found`。建议后续用 `PutSandboxWithGuard` 同样的行锁包裹删除。

#### L-04 · 其他 `PutWorkflow` 直写路径保留原引用，不经新校验

- 位置：`internal/repo/catalog.go:749`（`publishStoredWorkflow`）、`internal/httpapi/run_eval.go:328/391/430`（评测建议应用、评测副本）、`internal/httpapi/schedule.go:817`（基线对齐内置 LOOP）、`internal/httpapi/generic_workflows.go:64`（模板采纳）
- 说明：这些路径不改变用户选择的沙箱引用（评测副本会把源 LOOP 的引用带到目标项目，属既有行为），发布接口在前端会先走 `saveWorkflow`。严格按「只改其他字段也禁止保存」它们也是写路径，但风险低，列为信息项。

#### L-05 · 仓库层接收权限谓词回调（分层味道，已有说明）

- 位置：`internal/repo/sandbox_selection.go:30`（`canShareSandbox func(domain.SandboxProfile) bool`）
- 说明：为避免事务外读取而把授权判断以回调形式传入 repo 层，注释已说明动机。当前调用方 `internal/httpapi/catalog.go:1563-1573` 在进入事务前解析用户与项目写权限，满足 `AGENTS.md` 的 handler/repo 分层要求（repo 层未新增 `Store` 方法、未往 `deps` 加依赖）。可接受，仅提示后续若出现第二个调用方应重新评估。

---

## 3. 重大行为变化（独立于缺陷列表）

| # | 工作流 | 变更前 | 变更后 | 依据 |
|---|---|---|---|---|
| B1 | 新建 LOOP / 创建向导默认值 | `newWorkflow()` 默认绑定第一个自有沙箱，无沙箱时强制进入向导；向导在无沙箱时禁用「完成」并提示先配置沙箱 | 默认「由 Agent 选择」（`autoSelectSandbox:true`），向导「完成」不再因无沙箱禁用，移除「请选择运行沙箱」占位项 | `web/app/flows.js` `newWorkflow` / `syncSOPSandboxSelection`；AC-16 |
| B2 | `PUT /api/workflows` 省略沙箱字段 | `autoSelectSandbox:false` 且 `sandboxProfileId` 为空时由 `normalizeWorkflowDefinition` 回填默认沙箱 | 返回 400 `sandbox-reference-unavailable`「所选运行沙箱不可用…」，不再回填 | `internal/repo/sandbox_selection.go:36-43`；AC-13「省略沙箱字段同样不能绕过」 |
| B3 | 仓库保存 | 仅在请求携带 `preferredSandboxId` 或项目变更时用 `ConversationSandbox` 校验；只允许 docker/native | 每次保存都在事务内重新校验最终引用（可见、非特权、docker/native/microsandbox），引用失效时任何字段修改都被拒绝 | `internal/repo/sandbox_selection.go:111-130`；AC-13 |
| B4 | 共享 LOOP 绑定私有沙箱 | 服务端直接拒绝「共享 LOOP 只能使用已共享的沙箱」 | 三种场景二次确认后，沙箱共享与 LOOP 保存在同一事务内原子完成；无权限返回 403 指定文案 | `internal/repo/sandbox_selection.go:44-56`；AC-07/09/10 |
| B5 | 取消共享沙箱 | 旧文案「该沙箱仍被共享 LOOP 引用，不能取消共享」 | 新文案「该沙箱正在被共享 LOOP 引用，请先解除引用或取消相关 LOOP 的共享。」，且引用扫描移入持锁事务（D-01 修复） | `internal/httpapi/catalog.go:1122-1127`；AC-12 |
| B6 | （FR-001 合入部分）Docker 沙箱依赖缓存 | 只读根文件系统或特权模式下缓存开关被禁用/清除 | 缓存与两个开关不再联动，仅要求联网且非特权；保存时配额校验改为 `ValidateSandboxQuotas`，并新增 Dockerfile 静态语法/构建上下文检查、驱动切换阻塞（`sandbox-driver-blocked`）与影响确认（`sandbox-references-impact`） | `internal/domain/assets.go`、`web/app/assets.js`；来自 PR #3，上游 design 第 235/299 行要求保留 |
| B7 | 新增接口 `GET /api/sandboxes/references?id=` | 无 | 返回沙箱的 LOOP/定时任务/仓库引用（需该项目写权限） | `internal/httpapi/server.go:557` |

B1–B5 均为需求要求的行为；调用方若依赖旧的「省略沙箱字段即回填默认沙箱」或「共享 LOOP 必须先手动共享沙箱」的 API 行为，需要同步调整。

---

## 4. 需求 / Spec 符合性结论

| AC | 结论 | 证据（代码 / 测试） |
|---|---|---|
| AC-01 创建 LOOP 选择 Microsandbox，保存后回显 | 符合 | `web/app/flows.js` `renderWorkflowSandboxOptions`；`internal/repo/sandbox_selection.go`；webtest `microsandbox-selection` R1.1 |
| AC-02 编辑切换沙箱，其他配置不变 | 符合 | 服务端仅重写 `SandboxProfileID`；webtest R1.2 |
| AC-03 仓库首选保存/修改/清空/回显 | 符合 | `repo_drawer.js` `repoDrawerPayload` 始终发送字段（空串=清空）；`PutRepositoryWithSandboxCheck`；webtest R1.3 |
| AC-04 可选其他项目已共享沙箱 | 符合 | `CatalogVisible` / `catalogVisible`；`sandboxOptionLabel` 追加「· 共享」 |
| AC-05 他项目私有沙箱不可见、直提 ID 被拒 | 符合（主保存与仓库保存） | `internal/repo/sandbox_selection.go:40-43, 124-126`；HTTP 测试 `sandbox_selection_http_test.go`。例外见 **M-02**（恢复版本接口） |
| AC-06 无就绪机器仍可保存，两入口文案一致 | 符合 | `sandboxStaticHintText` / `sandboxMicrosandboxHintText` 被 `syncWorkflowSandboxHint` 与 `syncRepoPreferredSandboxHint` 共用；无任何 runner 查询；webtest R1.6 |
| AC-07 三种共享场景弹窗，确认后同时保存 | 符合（服务端）；客户端在列表过期时存在死胡同，见 **M-01** | `needsSandboxShareConfirm`、`confirmSandboxShareDialog`（标题/正文/按钮文案逐字一致）、`PutWorkflowWithSandboxSharing`；webtest R2.1-R2.4、R2.2 |
| AC-08 取消后无变更、保留输入 | 符合 | `prepareWorkflowSandboxSave` 返回 `null` → 零请求；`publishWorkflow` / preflight 对 `!saved` 直接返回；webtest R2.7/R2.8、Review P1 |
| AC-09 无共享权限拒绝并提示 | 符合（防御性） | 403 `SandboxShareDeniedMessage` 逐字一致；注意：因沙箱必须与 LOOP 同项目且调用方已通过 `requireProjectWriter`，该分支在 HTTP 路径上仅对内置/无项目沙箱可达（上游遗留 O-1，非阻塞） |
| AC-10 任一写入失败两者均不变 | 符合 | 单事务 + `sandboxForUpdate` 行锁；共享写入失败即回滚；MySQL 并发测试存在（本环境未执行，见 §6） |
| AC-11 LOOP 取消共享不改变沙箱共享状态 | 符合 | `PutWorkflowWithSandboxSharing` 仅在 `v.Shared && !profile.Shared` 时写沙箱 |
| AC-12 被共享 LOOP 引用的沙箱禁止取消共享 | 符合 | `sharedWorkflowUsesSandboxIn(txRepo, …)` 在 `PutSandboxWithGuard` 持锁事务内执行，文案逐字一致 |
| AC-13 失效引用禁用原 ID、修复前禁止保存、覆盖 API/省略字段 | 符合（两条主路径）；`RestoreWorkflowRevision` 为例外，见 **M-02** | `sandboxOptionsWithInvalidHTML` 禁用选项「已不可用 · ID」；`prepareWorkflowSandboxSave` / `saveRepoDrawer` 客户端阻断；服务端 B2/B3 |
| AC-14 编辑期间失效：拒绝保存、保留输入、刷新选项 | 符合 | `handleWorkflowSandboxUnavailable` / `refreshRepoPreferredSandboxOptions`；webtest R3.5 |
| AC-15 LOOP 与仓库可选不同沙箱 | 符合 | 两者独立持久化；webtest R1.3/R1.7 |
| AC-16 默认选项 | 符合 | B1；`renderRepoPreferredOptions` 首项「跟随 LOOP 的设置」 |
| AC-17 回归 Docker / 系统轻量隔离 | 符合 | 驱动列表/`SandboxDriverKey` 保留 native（含 seatbelt/bwrap/local 映射）；`assets-agents.test.mjs`、`sop-sandbox-selection.test.mjs` 回归通过 |
| AC-18 定时任务不新增沙箱配置/展示/校验 | 符合 | 范围内未修改 `internal/httpapi/schedule.go` 的用户接口与前端定时任务页面；`SandboxReferences.ScheduleJobs` 仅为沙箱侧引用读模型（FR-001 既有） |

工程标准（`AGENTS.md`）：新增 repo 方法均挂在 `CatalogRepo`，未在 `Store` 新增方法，未修改 `deps`；新增 handler 方法属于 `catalogHandlers`，`Server` 只新增路由注册；无迁移/seed 改动。符合。

安全：新的错误文案不泄露他项目资产存在性（统一「不可用」）；`GET /api/sandboxes/references` 以 `requireProjectWriter` 限制；`PUT /api/sandboxes` 继续受全局 `assetWriteGuard` 约束，故 `canShareSandbox` 以项目写权限作为沙箱共享权限与现有模型一致。

---

## 5. 实际执行的核验与限制

| 核验 | 结果 |
|---|---|
| `gofmt -l` 对变更包 | 列出的 5 个文件均不在本次变更范围内（既有未格式化文件），变更文件干净 |
| `go build ./...` | 通过 |
| `go vet ./internal/domain/ ./internal/repo/ ./internal/httpapi/` | 通过 |
| `go test ./internal/domain/` | ok |
| `go test ./internal/repo/` | ok（38.3s） |
| `go test ./internal/httpapi/` | 仅 2 个失败：`TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands`，均为依赖 Chromium 的浏览器测试（主机未安装 chromium/chrome；上游报告相同两项）。尝试在 `dev` 基线工作树复跑以证明其为既有失败时，因基线工作树缺少被 gitignore 的 `web/native-chat` 构建产物而 `setup failed`，未能取得基线对照；从代码路径看两项测试与沙箱改动无关 |
| webtest 全量 `node --test --test-concurrency=4 'tests/**/*.test.mjs'` | 760 tests：759 pass / 0 fail / 1 skipped（与上游一致） |
| webtest FR-002 五个文件单独运行 | 39 pass / 0 fail |
| MySQL 并发测试（`AGENTFLOW_TEST_MYSQL_DSN`） | **未执行**：主机无 docker，无法启动 MySQL；对应测试在本环境被 skip。D-01 修复的正确性仅通过代码审读确认（`sandboxForUpdate` 行锁 + READ COMMITTED + 两路径同锁） |
| 运行时手工 e2e | 未执行（本节点为仅评审，不启动平台） |

限制声明：以上结论基于源码审读与单元/集成测试；未做运行时复现。M-01/M-02 的触发条件由代码路径推导，均有明确的调用链证据，但未在运行中的平台上重放。

---

## 6. 结论

**PASS（非阻断）**，附 3 项 Medium、5 项 Low 建议。

- 未发现 Critical/High 问题，不构成 REJECT。
- FR-002 的两个入口、前后端校验、共享联动原子性与引用保护在主路径上完整实现，AC-01～AC-18 在主路径上满足。
- 建议在合并 `dev` 前处理 **M-01**（服务端确认请求的客户端响应）与 **M-02**（恢复版本接口的引用校验），二者都是需求明确要求封堵的交互/API 路径；**M-03** 与 Low 项可作为后续迭代。
- 本评审仅评审，未修改代码、未提交、未推送、未创建 PR。
