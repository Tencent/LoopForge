# plan.md — [Microsandbox v0.2] FR-001 维护 Microsandbox 沙箱资产

- 平台工作项：`loop-forge-fr-001-microsandbox-assets`；项目 LoopForge；模块：运行环境 → 沙箱管理
- 基线：`dev`（`e66fbac`）；工作分支：`feature/requirement-2-20261228-1316`；PR 目标分支：`dev`，不自动合并
- 依据：`docs/spec/requirement.md`（US-001～003、Q1–Q21、AC-01～18）与 `docs/spec/design.md`（D1–D10）。本单只补齐 dev 缺口，历史需求 #1 已交付部分复用不重做。
- 顺序依赖：任务组 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8；任务组 2/3/4 为后端先行（前端依赖接口错误体形状）。

## 1. 准备与现状核对

- [x] 1.1 在 LoopForge 仓库执行 `git fetch --unshallow origin`（仓库为 shallow），确认本地基线为 `dev@e66fbac`，从 dev 创建工作分支 `feature/requirement-2-20261228-1316`
- [x] 1.2 核对 dev 复用面：`internal/domain/assets.go`（SandboxProfile、ValidateSandboxAssets、ValidateResourceLimits、ValidateFrozenSandbox、SupportsDependencyCache）、`internal/repo/catalog.go`（PutSandbox/normalizeSandboxProfile/DeleteSandbox）、`internal/httpapi/catalog.go`（sandboxes handler、assetWriteGuard）、`web/app/assets.js`（驱动下拉、分区显隐、毫核换算），确认 requirement.md"dev 现状核对"与设计 Context 一致，列出复用项清单写入交付报告
- [x] 1.3 确认无 schema 变更约束成立：`sandboxes` 仅 `id/name/payload(json)`，microsandbox 驱动仅是 payload 内新增驱动值，不新增迁移脚本、不新增 seed（AGENTS.md 约束）

## 2. 领域校验：驱动值、配额、受限开关、依赖缓存（D1–D4）

- [x] 2.1 （D1）`internal/domain/assets.go` 新增 `SandboxDriverMicrosandbox = "microsandbox"`；`ValidateSandboxAssets` 接受该值（要求非空内嵌 Dockerfile）；不改 `ConversationSandboxDriver`/`ResolveSandboxDriver`/runner 能力判断（归 FR-003/004）；`local` 仍不可存
- [x] 2.2 （D2）新增 `ValidateSandboxQuotas()`（仅保存期严格）：允许配额驱动为 `docker|microsandbox`，其余驱动携带非零配额 → 400；`cpuMillicores` 0 或 ≥10；`memoryMiB` 0 或 ≥256；`storageMiB` 0 或 ≥1；非整数由 int64 JSON 解码拒绝；`ValidateSandboxAssets` 改调它，`ValidateFrozenSandbox` 与运行时继续用原 `ValidateResourceLimits`（`DockerSandboxMinMemoryMiB=6` 不变，保证 AC-18 历史快照不被拒）
- [x] 2.3 （D3）`ValidateSandboxAssets` 新增受限开关分支：`driver==microsandbox && (Privileged || ReadOnlyRootFS)` → 400「Microsandbox 不支持特权模式 / 根文件系统只读」；省略与 `false` 均通过（Q12/Q13）
- [x] 2.4 （D4）`SupportsDependencyCache()` 去掉 `!ReadOnlyRootFS` 条件，保留 Docker 的 `!Privileged && !NetworkDisabled`，新增 `driver==microsandbox` 分支；`DependencyCache && !SupportsDependencyCache()` 的 400 只对 Docker 特权/断网生效
- [x] 2.5 表驱动测试（`internal/domain/assets_test.go` 或新文件）覆盖：AC-04（留空/256 通过，255、256.5 拒绝）、AC-05（0.01/0.5/1.5 核 → 10/500/1500 毫核）、AC-06（留空通过，0/负数/越界/非法拒绝，存储 1 通过、1.5 拒绝）、AC-03 接口三分支（省略/false 通过、true 拒绝）、AC-14（缓存默认关、独立开关回显、与只读无联动）、`ValidateFrozenSandbox` 对 `memoryMiB=128` 历史 Docker 快照仍通过

## 3. Dockerfile B 级静态检查（D5）

- [x] 3.1 新建 `internal/domain/dockerfile_check.go`：纯 Go 标准库 `ValidateDockerfileSyntax(content) error`，错误带行号（`Dockerfile 第 N 行：…`）；无网络、无子进程、不执行指令（Q7/Q20）
- [x] 3.2 实现解析规则：注释/`\` 续行/空行合并为逻辑指令，续行未闭合 → 结构错误；指令名大小写不敏感且限已知集合（未知指令如 `RUNN` 拒绝）；每条指令至少一参；`FROM` 必须有镜像名；`CMD/ENTRYPOINT` 以 `[` 开头须为合法 JSON 数组；引号不成对拒绝
- [x] 3.3 实现结构规则：第一条 `FROM` 前仅允许 `ARG` 与注释，全文无 `FROM` → 「缺少有效 FROM」；多阶段记录 `FROM ... AS name`，`COPY --from=N` 超出阶段数 → 结构错误，`--from=name` 未命中按外部镜像放行；不检查镜像版本锁定与 root 用户
- [x] 3.4 在 `ValidateSandboxAssets` 接入：`Dockerfile.Content` 非空后调用；空白/全空白由现有"需要 Dockerfile 内容"分支拒绝（AC-07 直调 400）
- [x] 3.5 表驱动测试（`dockerfile_check_test.go`）覆盖 AC-07/AC-08/AC-09 全部样例：`RUNN`、缺 FROM、多阶段结构错误拒绝并带行号；合法 `ARG`、多 FROM、`COPY --from`、未锁版本、root 通过；错误消息与用例一一断言

## 4. 构建上下文校验与驱动切换过渡（D6）

- [x] 4.1 新增 `ValidateSandboxBuildContext(files)`（`internal/domain/assets.go`）：逐条 `ValidateRelativeFilePath`（拒绝绝对路径、`..`、空段）；追加两条——规范化（`filepath.ToSlash(filepath.Clean())`）等于根 `Dockerfile` 拒绝、规范化后重复（如 `a/b` 与 `a//b`）拒绝并指出冲突路径；`ValidateManagedFiles` 对技能/MCP 文件行为不变
- [x] 4.2 新建 `internal/domain/sandbox_switch.go`：`SwitchSandboxProfile(existing *SandboxProfile, incoming SandboxProfile) (SandboxProfile, error)` 纯函数，按设计表格实现四方向保留/清理规则（docker↔microsandbox 保留环境变量/工具链/配额/缓存/Dockerfile，切入 msb 清除 privileged/readOnlyRootFS/networkDisabled；native→msb 必须补齐 Dockerfile；msb→native 清除 Dockerfile/配额/缓存/受限开关）；`DockerfileID` 清空
- [x] 4.3 `internal/repo/catalog.go`：`normalizeSandboxProfile` 改为调用 `SwitchSandboxProfile` 的薄封装；`PutSandbox` 保持"先过渡 → 再 `ValidateSandboxAssets` → 单条 upsert"顺序，失败无写入（原子性）
- [x] 4.4 表驱动测试覆盖 AC-10（`scripts/install.sh` 通过；`../secret`、`/etc/passwd`、`Dockerfile` 条目、规范化重复拒绝；混合输入整体拒绝不部分写入）与 AC-11 服务端部分（四方向字段保留/清理断言、切换后重新执行配额与语法校验、msb→native 无需确认标志直接清理）

## 5. 引用识别与保护（D7）

- [x] 5.1 新建 `internal/domain/sandbox_references.go`：`SandboxReferences` 值对象（`Loops[]`/`ScheduleJobs[]`/`Repositories[]`，阻塞集合 = Loops ∪ ScheduleJobs）
- [x] 5.2 新建 `internal/repo/sandbox_references.go`：`CatalogRepo.SandboxReferences(id)` 遍历 workflows / schedule jobs / shared schedule versions / repositories（内存遍历，不用 SQL JSON 提取）：`Loops` 取显式绑定（`!AutoSelectSandbox && SandboxProfileID` 匹配，含 `generic-docker` 规范化）；`ScheduleJobs` 仅 `Enabled=true` 且 (a) 触发型经 `WorkflowID` 关联 LOOP 显式绑定，或 (b) 共享型经 `SharedScheduleVersion.References (type=sop)` 指向 LOOP 显式绑定，返回 `kind=trigger|shared`；`Repositories` 取 `PreferredSandboxID == id`（仅展示不阻塞）；对话手选与软偏好不查询
- [x] 5.3 handler 接入（`internal/httpapi/catalog.go`）：PUT 驱动变化且阻塞集合非空 → 409 `code=sandbox-driver-blocked` 附 `blockers`，无绕过标志（Q15，`acknowledgeReferences` 不能绕过）；DELETE 将现有 `workflowNamesReferencingSandbox` 替换为 `Loops`，新增 `ScheduleJobs` 非空 → 409，`Repositories` 非空不阻止（删除后失效 ID 原样保留）；取消共享保留共享 LOOP 保护并新增"启用共享任务依赖 → 409"
- [x] 5.4 测试（`internal/repo/sandbox_references_test.go` + httpapi 用例）覆盖 AC-12（LOOP 显式绑定与启用定时任务两类阻塞下 PUT 切换 409，页面与接口一致；解除后成功；仓库首选/手选/软偏好/共享开启/冻结快照单独存在时允许）与 AC-15（无引用可删；LOOP 绑定、启用共享任务依赖阻止删除与取消共享；仅仓库首选允许删除且失效标识保留）

## 6. 影响范围确认与 HTTP 契约（D8）

- [x] 6.1 新增 `GET /api/sandboxes/references?id=`（`internal/httpapi/catalog.go` + `internal/httpapi/server.go` 路由）：handler 内 `requireProjectWriter(ownerProject)` 鉴权（不经 assetWriteGuard），返回 `{loops, scheduleJobs, repositories, total}`；无权 403、资产不存在 404（依赖信息仅向有权用户展示）
- [x] 6.2 `PUT /api/sandboxes` 新增可选 `acknowledgeReferences bool`：已存资产、引用总数 > 0、影响字段（`dockerfile.content`、`dockerfile.files`、`environment`、`toolchain`、`cpuMillicores`、`memoryMiB`、`storageMiB`、`dependencyCache`、`driver`）任一变化且未携带标志 → 409 `code=sandbox-references-impact` 附 `impact`；确认请求按当下引用重新计算（阻塞规则仍不可绕过）；错误体经 `apperr` 扩展字段携带 `code/blockers/impact`
- [x] 6.3 改造既有测试：直接 PUT 被引用 Docker 资产的用例（如 `TestDockerSandboxLimitsRoundTrip`）补 `acknowledgeReferences` 或改用未被引用资产；`memoryMiB<256` 的用例改 ≥256 或留空
- [x] 6.4 httpapi 测试覆盖 AC-13（影响数量与实际引用一致；取消路径资产保持原值；确认路径保存成功；历史运行与工作区冻结配置逐字段不变——冻结路径继续走 `ValidateResourceLimits`，D9 断言）与 AC-16（共享资产外项目用户 GET references/PUT/DELETE 均 403/409）

## 7. 前端交互（D10）

- [x] 7.1 `web/app/assets.js`：驱动下拉三项（Docker/Microsandbox/系统轻量隔离），`sandboxDriverOption`/`sandboxDriverLabel` 增加 `microsandbox`；列表 meta 对 `docker|microsandbox` 显示「Dockerfile N 行」；无内置 Microsandbox 模板
- [x] 7.2 Microsandbox 分区：说明卡「需要开启 KVM 的 Linux 执行机器；保存不要求机器就绪…」（`assets-harness.css` 样式），不发起任何探测请求、不降级；特权/只读开关分区仅 docker 显示；`saveAsset` 对 microsandbox 不写入 `privileged/readOnlyRootFS` 两键
- [x] 7.3 配额与缓存控件：CPU 沿用小数核、`Math.round(cores*1000)` 保存、回显 `cpuMillicores/1000`；内存/存储 `min` 改 256/1；删除 `syncCache` 互斥联动，`dependencyCache` 对 docker 与 microsandbox 均可提交，native 分区不提交
- [x] 7.4 切换交互：驱动分区输入留在 DOM（`hidden` 切换），未保存往返保留临时输入；仅 msb→native 在保存前用 HUI 对话框提示丢失风险，取消则保持抽屉打开内容不变；切换被 409 阻塞时 `toast` 展示 blockers
- [x] 7.5 影响确认：保存收到 409 `sandbox-references-impact` 后调用 `GET /api/sandboxes/references` 展示影响清单与数量，确认后携带 `acknowledgeReferences=true` 重发，取消不重发；校验失败沿用 `toast` + 抽屉保持打开；空白 Dockerfile `required` + `focus()`；所有新文案经 `lfT`（`i18n-english-surface.test.mjs` 约束）
- [x] 7.6 webtest 用例（`webtest/tests/assets-sandbox-microsandbox.test.mjs`，基于 `load-app.mjs` + 路由拦截）：断言请求体不含两受限键、毫核换算回显、切换往返保留输入、影响确认两分支、说明卡展示（对应 AC-01/02/03 前端侧、AC-11 前端往返、AC-14 前端回显）

## 8. 回归、全量验证与交付

- [x] 8.1 AC-18 回归：Docker/系统轻量隔离资产增删改查、共享、引用、内置 `generic-docker` 删除保护；既有沙箱用例（`assets-agents.test.mjs`、`default_sandbox_test.go` 等）全绿；确认未触碰 `internal/runtime` 与 runner 能力判断
- [x] 8.2 原子性专项：所有失败路径（400/409）后 `GET /api/sandboxes` 回读与提交前逐字段一致；混合上下文输入无部分写入；切换/确认两次请求间引用变化按当下重算
- [x] 8.3 全量验证：`make test`（Go，`-timeout=4m`）与 `npm --prefix webtest test` 全绿；无出站网络请求、无子进程的保存路径断言（AC-09/AC-17）；MySQL 方言确认无新增 SQL 差异（无新查询落库 SQL）
- [x] 8.4 交付报告：逐条 AC-01～18 附实际验证结果与证据；失败/受阻项单列（含 msb 0.8.6 小数 vCPU 边界声明：仅验收毫核精确存取，不声称运行时限额已实测）；Docker 存量低内存资产再保存受限、PUT 契约新增 409 语义写入 PR 说明与发布说明
- [x] 8.5 提交 PR：分支已推送并创建 PR https://github.com/manzusaka/LoopForge/pull/3（目标 dev，未自动合并）：核对 diff 只含本单文件，PR 描述含需求身份 `loop-forge-fr-001-microsandbox-assets`、设计决策引用（D1–D10）与测试证据，目标分支 `dev`，不自动合并，交独立评审
