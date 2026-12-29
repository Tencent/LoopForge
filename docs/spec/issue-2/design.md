# design.md — [Microsandbox v0.2] FR-001 维护 Microsandbox 沙箱资产

- 平台工作项：`loop-forge-fr-001-microsandbox-assets`；项目 LoopForge；模块：运行环境 → 沙箱管理
- 基线分支 `dev`（`e66fbac`）；工作分支 `feature/requirement-2-20261228-1316`
- 依据：`requirement.md`（US-001～003、Q1–Q21、AC-01～18）。澄清结论优先于原型与早期 PRD。

## Context

dev 分支已经交付了历史需求 #1（配置与选择沙箱），本单只补齐 Microsandbox 差异。与方案直接相关的现状：

- **存储形态**：`sandboxes` 表只有 `id / name / payload(json)` 三列（`internal/repo/models.go: sandboxRow`），`SandboxProfile` 整体序列化进 `payload`。新增驱动值、新增校验都**不需要 schema 变更**，也不需要迁移脚本（AGENTS.md：代码不做迁移/seed，基线变更走 `migrations/NNN_*.sql`）。
- **领域层** `internal/domain/assets.go`：驱动常量只有 `local/native/docker/seatbelt/bwrap`；`ValidateSandboxAssets` 负责"驱动 + Dockerfile + 构建上下文 + 环境变量"校验；`ValidateResourceLimits` 要求驱动为 docker、`memoryMiB ≥ 6`、`storageMiB ≥ 0`；`SupportsDependencyCache` 把 `readOnlyRootFS` 与缓存互斥。`ValidateFrozenSandbox`（运行/工作区解冻时）复用 `ValidateResourceLimits`，所以**保存期下限不能直接改在同一个函数上**，否则历史快照会被新下限拒绝。
- **仓储层** `internal/repo/catalog.go`：`PutSandbox` 先 `normalizeSandboxProfile`（按驱动裁剪字段）再 `ValidateSandboxAssets` 再 `upsert`（单条 upsert，天然原子）。`DeleteSandbox` 不检查引用，引用检查在 handler 层。
- **HTTP 层** `internal/httpapi/catalog.go: sandboxes()`：`GET/PUT/DELETE /api/sandboxes`。写权限由 `assetWriteGuard`（`project_write_access.go`）统一完成：PUT 同时校验 body 的 `projectId` 与已存资产所属项目，共享资产的外项目用户写入会得到 403；DELETE 走 `allowStoredAsset`。现有引用保护：删除时 `workflowNamesReferencingSandbox`（任何显式绑定该沙箱的 LOOP）→ 409；取消共享时 `sharedWorkflowUsesSandbox`（共享 LOOP 显式引用）→ 409。
- **引用来源**（Q6/Q19 的落点）：
  - LOOP 当前显式绑定：`WorkflowDefinition.SandboxProfileID`（`AutoSelectSandbox=false`）。
  - 仓库首选：`Repository.PreferredSandboxID`（`internal/domain/project.go:179`），仅对自动选沙箱的 LOOP 生效；`web/app/repo_drawer.js` 已能显示"已不可用 · id"。
  - 定时任务：`ScheduleJob`（`internal/domain/sync.go`）没有独立沙箱字段；触发型任务通过 `WorkflowID` 关联 LOOP，共享任务型通过 `SharedTaskID/SharedTaskVersion` 关联 `SharedScheduleVersion.References`（`type=sop` 的引用指向 LOOP）。
  - 项目对话手选：`AssistantSession.SandboxProfileID`；软偏好：助手提示中的沙箱偏好（`assistant_sandbox_test.go`）。两者都不落任何阻塞规则。
- **前端** `web/app/assets.js`（单文件、无构建、`lfT` 双语、`webtest` 用 jsdom 直接加载）：驱动下拉只有 docker/native；`data-sandbox-drivers` 属性控制分区显隐；`dependencyCache` 与 `privileged/readOnlyRootFS` 在前端互斥联动；保存时把 `cpuCores*1000` 取整为毫核；`assets-agents.test.mjs` 已有沙箱表单测试。`i18n-english-surface.test.mjs` 会扫描页面上的中文字面量，所有新增文案必须经 `lfT`。
- **运行时边界**：runner / engine 目前只识别 docker 与 native（`TestRunnerClaimRejectsQueuedUnsupportedSandboxes`）。msb 0.8.6 离线校验拒绝小数 vCPU。本单只验收配额字段的精确存取，不触碰 `internal/runtime`。
- **依赖约束**：`go.mod` 没有 BuildKit / Docker 解析器；前端没有打包器。新增解析逻辑必须是纯 Go 标准库、纯浏览器 JS。

## Goals / Non-Goals

**Goals:**

- 在沙箱资产体系中新增 `microsandbox` 驱动：表单可选、列表展示、接口可存取回显；不新增内置 Microsandbox 资产。
- 保存期离线校验：配额（Q1/Q4/Q11/Q16）、Dockerfile B 级静态检查（Q17/Q20）、构建上下文路径（Q18）；任一失败不创建记录、不覆盖原资产、不部分写入。
- 受限开关收敛（Q2/Q12/Q13）：Microsandbox 隐藏且不提交 `privileged/readOnlyRootFS`，接口拒绝 `true`，切入成功后清除原状态。
- `dependencyCache` 成为独立配置项（Q5/Q9）：默认关闭，可独立开关回显，不再与只读联动。
- 非内置资产双向切换驱动（Q3/Q15/Q19）：服务端独立识别阻塞依赖，不可用二次确认绕过；切换时按规则保留/清理字段。
- 引用保护扩展（Q6）与已引用资产修改的影响范围展示 + 二次确认（Q21），历史运行与工作区冻结配置不变。
- 服务端独立完成权限、引用、字段校验；依赖/引用信息只向有权用户返回。

**Non-Goals:**

- Microsandbox 的实际执行：机器诊断、KVM 探测、调度、镜像构建、运行时限额落实、缓存挂载/清理、断网、快照、回收（FR-004～007 及后续）。
- FR-002～003 的其他引用入口（LOOP 设置、仓库首选、对话工作区选择器中对 Microsandbox 的开放）；本单只在 `assets.js` 沙箱管理页落地。
- 新增内置 Microsandbox 模板；新增机器默认值表单；新增 `sandboxes` 表字段或迁移脚本。
- Docker 驱动 `privileged/readOnlyRootFS` 的既有行为（Docker 仍可配置两项开关）。
- 仓库首选被删除后的前端"失效标识"（dev 已有 `已不可用 · id`，本单只做回归）。

## Decisions

### D1. `microsandbox` 作为新的存储驱动值，无 schema 变更

- 新增 `domain.SandboxDriverMicrosandbox = "microsandbox"`。`ValidateSandboxAssets` 接受该值；`normalizeSandboxProfile` 不改写它。`ConversationSandboxDriver`、`ResolveSandboxDriver`、runner 能力判断**不**放开（归 FR-003/FR-004）。
- 不新增 seed（AGENTS.md 禁止代码 seed；`migrations/seed/` 也只放官方内置数据，需求要求不内置 Microsandbox）。
- 备选：把 Microsandbox 建模为 `docker` 的子类型（`driver=docker` + `runtime=microsandbox`）。否决：需求要求列表/接口以独立驱动展示，且 `ValidateResourceLimits`、`SupportsDependencyCache` 等都以驱动为分支，子类型会让每处判断都多一层。

### D2. 保存期配额校验与冻结/运行时校验分离

- 现状 `ValidateResourceLimits` 同时被保存路径、`ValidateFrozenSandbox`（运行与工作区解冻）、`internal/runtime/sandbox_docker_limits.go`（读取机器默认值）使用。直接把 6 改成 256 会让历史快照（`memoryMiB` 在 6–255 之间的 Docker 资产）在解冻时被拒绝，违反 AC-18。
- 方案：新增 `ValidateSandboxQuotas()`（保存期，严格）：
  - 允许配额的驱动：`docker`、`microsandbox`；`native/seatbelt/bwrap` 携带任何非零配额 → 400（沿用现有文案语义）。
  - `cpuMillicores`：0（留空）或 `10 ≤ x ≤ Max`；`memoryMiB`：0 或 `≥ 256`；`storageMiB`：0 或 `≥ 1`。非整数在前端被 `step=1` + 服务端 JSON 解码（`int64` 字段遇到 `256.5` 解码失败 → 400）两处拒绝。
  - `ValidateSandboxAssets` 改调 `ValidateSandboxQuotas`；`ValidateFrozenSandbox` 与运行时继续使用原 `ValidateResourceLimits` 与 `DockerSandboxMinMemoryMiB = 6`（机器默认值下限不变，不扩大 FR-004 范围）。
- 前端：CPU 输入沿用 `cpuCores` 小数核，`Math.round(cores*1000)` 保存；回显 `cpuMillicores/1000`。`0.009` 核 → 9 毫核 → 服务端拒绝。内存/存储 `min` 分别改为 256/1。
- 备选：只对 Microsandbox 应用 256/1。否决：Q1/Q16 是统一配额规则，AC-04/06 不区分驱动；但代价是已有 `memoryMiB<256` 的 Docker 资产再次保存时必须调高或留空（见 Risks）。

### D3. 受限开关：接口拒绝 `true`，切入 Microsandbox 时清除

- 服务端（`ValidateSandboxAssets`）：`driver == microsandbox && (Privileged || ReadOnlyRootFS)` → 400「Microsandbox 不支持特权模式 / 根文件系统只读」。省略或 `false` 均通过（Q12/Q13）。解码目标 `SandboxProfile` 不改字段类型，前端对 Microsandbox 不提交两个字段即可。
- 切换过渡（D6 的 `SwitchSandboxProfile`）：切入 Microsandbox 成功后 `Privileged=false, ReadOnlyRootFS=false`；切回 Docker 两项默认 `false`，由用户重新打开。
- 前端：`data-sandbox-drivers` 增加 `microsandbox` 分区；特权/只读两个开关所在分区只在 docker 显示；`saveAsset` 对 Microsandbox 不写入两个键。
- 审批钩子等保护（Q8）不在 `SandboxProfile` 上，本单不触碰。

### D4. `dependencyCache` 独立化

- `SupportsDependencyCache()` 去掉 `!ReadOnlyRootFS` 条件，保留 Docker 的 `!Privileged && !NetworkDisabled`；新增 Microsandbox 分支：`driver == microsandbox`（运行时挂载条件归后续 FR）。
- `ValidateSandboxAssets` 中 `DependencyCache && !SupportsDependencyCache()` 的 400 文案保持，但只对 Docker 的特权/断网生效。
- 前端删除 `syncCache` 联动；`dependencyCache` 开关对 docker 与 microsandbox 都可见可提交；native 分区保存时由 `SwitchSandboxProfile` 清除（不适用字段）。
- 默认值：新建资产 `dependencyCache` 不预填（JSON `omitempty`，回显为缺省/false）。

### D5. Dockerfile B 级静态检查：自研纯标准库解析器

- 新文件 `internal/domain/dockerfile_check.go`：`ValidateDockerfileSyntax(content string) error`，返回带行号的错误（`Dockerfile 第 N 行：...`）。无网络、不执行指令、不拉取镜像。
- 解析规则：
  - 物理行 → 逻辑指令：处理 `#` 注释、行尾 `\` 续行、空行；续行未闭合 → 结构错误。
  - 指令名大小写不敏感，必须在已知集合内（`FROM RUN CMD LABEL EXPOSE ENV ADD COPY ENTRYPOINT VOLUME USER WORKDIR ARG ONBUILD STOPSIGNAL HEALTHCHECK SHELL MAINTAINER`）；`RUNN` 这类未知指令 → 「未知指令」。指令名为空但本行非注释（如以 `-` 开头）→ 语法错误。
  - 每条指令至少带一个参数；`FROM` 必须有镜像名；`CMD/ENTRYPOINT` 以 `[` 开头时必须是合法 JSON 数组；引号不成对 → 语法错误。
  - 只有 `ARG`（与注释）可以出现在第一条 `FROM` 之前；其他指令在前 → 「缺少有效 FROM」；全文没有 `FROM` → 「缺少有效 FROM」。
  - 多阶段：记录所有 `FROM ... AS name` 的序号与名称；`COPY --from=N`（纯数字）超出阶段数 → 结构错误；`--from=name` 命中已定义阶段名 → 通过；未命中的名称按外部镜像处理（BuildKit 允许 `COPY --from=image`），不拦截。
  - 不检查：镜像版本是否锁定、`USER` 是否为 root、`HEALTHCHECK` 选项、heredoc（`<<EOF`）内容。
- 调用点：`ValidateSandboxAssets` 在 `Dockerfile.Content` 非空后调用；空白 Dockerfile 由现有「Docker 沙箱需要 Dockerfile 内容」分支拒绝（Microsandbox 同样要求内嵌 Dockerfile）。
- 备选：引入 `github.com/moby/buildkit/frontend/dockerfile/parser`。否决：带来大体积间接依赖，且其默认接受范围超出 B 级（heredoc、`--mount` 等），与"拒绝可静态识别错误"的目标不匹配；自研解析器约 200 行，可用表驱动测试覆盖。
- 备选：调用 `docker build --check` / `hadolint`。否决：Q7/Q20 要求无机器就绪、无外部进程、无副作用。

### D6. 构建上下文校验补齐 + 驱动切换过渡函数

- `ValidateManagedFiles` 保持通用（技能/MCP 文件仍用它）；新增 `ValidateSandboxBuildContext(files)`：逐条 `ValidateRelativeFilePath`（已拒绝绝对路径、`..`、`.`、空段、`:`），再追加两条：
  - 规范化后（`filepath.ToSlash(filepath.Clean())`）等于 `Dockerfile` → 拒绝「构建上下文不能包含根目录 Dockerfile，请写入 Dockerfile 正文」。
  - 规范化后重复（如 `a/b` 与 `a//b`，或大小写差异在 Linux 上不折叠）→ 拒绝并指出冲突路径。
- 校验发生在 `upsert` 之前，混合输入整体拒绝，原有上下文不变（原子性由"先校验后单条 upsert"保证）。
- `normalizeSandboxProfile` 升级为 `SwitchSandboxProfile(existing *SandboxProfile, incoming SandboxProfile) (SandboxProfile, error)`（仍在 `internal/repo`，纯函数，便于表驱动测试）：

| 方向 | 保留 | 清理 | 必须满足才能保存 |
| --- | --- | --- | --- |
| docker → microsandbox | environment、toolchain、cpu/memory/storage、dependencyCache、dockerfile（content+files） | privileged、readOnlyRootFS、networkDisabled | 配额、Dockerfile 静态检查、构建上下文重新校验 |
| microsandbox → docker | 同上 | 无（两项开关默认 false） | 同上 |
| native → microsandbox | environment、toolchain | 无 | 必须补齐 Dockerfile（前端分区显示 Dockerfile 编辑器；空白 → 400 聚焦） |
| microsandbox → native | environment | dockerfile、dependencyCache、privileged、readOnlyRootFS、cpu/memory/storage、networkDisabled | 前端弹出「配置丢失风险」确认；服务端不要求确认标志，只做清理 |
| docker → native / native → docker | 沿用 dev 现状 | 沿用现状 | 沿用现状 |

- 前端：驱动下拉 `change` 时**不丢表单**：每个驱动分区的输入留在 DOM 中（只是 `hidden`），切回原驱动时临时输入仍在（Q3 未保存往返）。仅 `msb → native` 在 `saveAsset` 前用 `confirm` 风格的 HUI 对话框提示丢失风险；取消则保持抽屉打开、内容不变。
- 服务端对切换方向的识别：`existing.Driver != incoming.Driver` 时先执行阻塞校验（D7），再执行过渡函数；同一驱动的普通编辑不走阻塞校验。

### D7. 阻塞依赖识别与引用查询（Q6/Q15/Q19）

- 新增仓储方法 `CatalogRepo.SandboxReferences(id string) (domain.SandboxReferences, error)`（`internal/repo/sandbox_references.go`），一次返回分类引用：
  - `Loops`：`!AutoSelectSandbox && SandboxProfileID` 与资产 ID（含 `generic-docker` 规范化）大小写不敏感匹配的 LOOP（`id/name/shared`）。
  - `ScheduleJobs`：遍历 `ScheduleJobs()`，`Enabled=true` 的任务满足任一即计入：(a) `WorkflowID != "" && !UseIssueWorkflow` 且该 LOOP 显式绑定资产；(b) `SharedTaskID != ""` 且对应 `SharedScheduleVersion`（按 `SharedTaskVersion` 取，缺省取最新）的 `References` 中 `type=sop` 指向的 LOOP 显式绑定资产。返回 `id/name/kind(trigger|shared)`。
  - `Repositories`：`PreferredSandboxID == id` 的仓库（`id/name`），仅作展示。
  - 对话手选与软偏好不查询、不展示、不阻塞。
- 阻塞集合 = `Loops ∪ ScheduleJobs`（Q19 两类）。"有效"的定义：定时任务 `Enabled=true` 且其关联 LOOP 当前存在并显式绑定。禁用的任务不是实际依赖，解除（禁用/改绑）后即允许切换。
- 使用点：
  - **切换驱动**：`PUT` 中 `existing.Driver != v.Driver` 且阻塞集合非空 → 409 `code=sandbox-driver-blocked`，`blockers=[...]`；**没有**绕过标志（Q15）。
  - **删除**：现有 `workflowNamesReferencingSandbox` 替换为阻塞集合中 `Loops`（保持现有 409 文案），新增 `ScheduleJobs` 非空 → 409；`Repositories` 非空不阻止（Q6），删除后 `preferredSandboxId` 原样保留，`repo_drawer.js` 已显示"已不可用"。
  - **取消共享**：保留现有"共享 LOOP 显式引用 → 409"，新增"启用的共享任务依赖 → 409"。
- 备选：用 SQL `JSON_EXTRACT` 做引用查询。否决：SQLite/MySQL 双方言（`glebarez/sqlite` 测试、MySQL 生产），且 `Workflows()/ScheduleJobs()` 已在内存中，数据量为项目级目录规模（NFR-001），遍历成本可忽略。
- 备选：禁用任务也阻塞。否决：与"实际依赖"不符，且会让用户无法通过禁用任务解除阻塞；风险列入 Risks。

### D8. 已引用资产修改的影响范围与二次确认（Q21）

- 新端点 `GET /api/sandboxes/references?id=`：返回 D7 的分类引用与汇总数。handler 内自行调用 `requireProjectWriter(ownerProject)`（GET 不经过 `assetWriteGuard`），非有权用户 → 403（"依赖信息仅向有权用户展示"）。
- 影响字段集合：`dockerfile.content`、`dockerfile.files`、`environment`、`toolchain`、`cpuMillicores`、`memoryMiB`、`storageMiB`、`dependencyCache`、`driver`。名称、描述、共享状态、特权/只读开关变化不属于影响字段。
- `PUT /api/sandboxes` 新增可选字段 `acknowledgeReferences bool`。服务端在**已存资产存在、引用总数 > 0、影响字段任一变化**且未携带 `acknowledgeReferences=true` 时返回 409 `code=sandbox-references-impact`，响应体附带 `impact={loops, scheduleJobs, repositories, total}`。前端收到后展示影响清单与数量，用户确认后携带标志重发；取消则不重发，资产保持原值。
- 两次请求之间引用可能变化：确认请求按当下的引用重新计算（若此时阻塞集合非空且驱动改变，仍走 D7 的 409，不可绕过）。
- 备选：仅前端确认，服务端不校验。否决：NFR-002 要求服务端独立检查、不信任前端；直调接口绕过确认会静默改写被引用配置。
- 兼容：现有测试与 e2e 直接 PUT 已被引用的 Docker 资产（如 `TestDockerSandboxLimitsRoundTrip`）需要补 `acknowledgeReferences` 或使用未被引用的资产；在 plan 中列为改造项。

### D9. 历史冻结数据不变

- 运行快照通过 `domain.RunnerSandbox(profile)` 在发起时复制 `Dockerfile` 与配额到 `RunnerSandboxSpec`，工作区冻结同样复制 profile；本单不修改这两条复制路径，也不回写历史行。新校验只在 `PutSandbox` 入口生效。
- `ValidateFrozenSandbox` 保持旧下限（D2），保证 AC-13/AC-18 的"历史逐字段不变且仍可运行"。

### D10. 前端交互落点（`web/app/assets.js`）

- 驱动下拉三项：Docker / Microsandbox / 系统轻量隔离；`sandboxDriverOption` / `sandboxDriverLabel` 增加 `microsandbox`；列表 meta 对 `docker|microsandbox` 都显示「Dockerfile N 行」。
- 说明卡（仅 Microsandbox 分区）：「Microsandbox 需要开启 KVM 的 Linux 执行机器；保存不要求机器就绪，不会探测 KVM、拉取镜像或执行构建。」显式选择不兼容驱动只提示不降级、不阻止保存（前端不做任何机器探测请求）。
- 校验失败：沿用 `toast(err.message)` + 抽屉保持打开、表单内容保留；服务端错误信息已含行号/字段名。空白 Dockerfile：前端 `required` + `focus()`，服务端 400。
- 影响确认与驱动切换确认使用现有 HUI 对话框模式（`web/app/hui-controls.css`），文案全部 `lfT`。
- 不新增机器默认值表单；存储上限 hint 文案保持"执行机器不支持时自动跳过"（Q16）。

## Risks / Trade-offs

- **Docker 存量资产下限变化**：`memoryMiB` 在 6–255 或 `storageMiB` 曾显式为 0 的 Docker 资产，再次保存会被新规则拒绝（留空即可）。历史运行不受影响（D2/D9）。需在 PR 说明与发布说明中注明。
- **`acknowledgeReferences` 改变既有 PUT 契约**：直接调用接口修改被引用资产的脚本/测试会收到 409。缓解：仅在影响字段变化且存在引用时触发；错误体附带 `impact` 便于客户端处理；改造现有测试。
- **禁用任务不阻塞的判断**：若后续澄清要求"已发布共享任务即使禁用也阻塞"，只需把 `ScheduleJobs` 过滤条件改为不看 `Enabled`，接口形状不变。
- **自研 Dockerfile 解析器的覆盖边界**：B 级检查可能放过 BuildKit 才能发现的错误（如 `COPY --from=typo`），也可能误伤极少数合法写法（如以 `-` 开头的续行参数）。缓解：解析器只拦截"可静态识别"的错误，表驱动测试覆盖 AC-08/AC-09 的全部样例；误伤时用户可改写 Dockerfile。
- **Microsandbox 资产在 FR-003 前被 LOOP 绑定**：LOOP 设置目前只要求沙箱存在，若用户绑定 Microsandbox 资产并发起运行，runner 不会认领（排队）。这是 FR-002/004 的范围，本单在说明卡中提示"需开启 KVM 的 Linux 执行机器"。
- **msb 0.8.6 不接受小数 vCPU**：本单只验收毫核精确存取；交付说明不得声称运行时限额已实测。

## Stack 实现方案

### DDD 建模

#### 限界上下文与模型归属

```mermaid
flowchart LR
  subgraph catalog[限界上下文：目录资产（Catalog）]
    SP[SandboxProfile 聚合根]
    BC[SandboxDockerfile 值对象<br/>content + files]
    Q[资源配额 值对象<br/>cpuMillicores/memoryMiB/storageMiB]
    REF[SandboxReferences 值对象<br/>loops/scheduleJobs/repositories]
    SP --> BC
    SP --> Q
    SP -. 查询 .-> REF
  end
  subgraph schedule[限界上下文：定时任务（Schedule）]
    SJ[ScheduleJob]
    SSV[SharedScheduleVersion]
    SJ --> SSV
  end
  subgraph wf[限界上下文：流程（Workflow）]
    WF[WorkflowDefinition<br/>sandboxProfileId / autoSelectSandbox]
  end
  subgraph repoc[限界上下文：代码仓库（Repository）]
    RP[Repository<br/>preferredSandboxId]
  end
  WF -->|显式绑定 sandboxId| SP
  SJ -->|WorkflowID 关联| WF
  SSV -->|references type=sop| WF
  RP -->|首选 sandboxId（非阻塞）| SP
  REF -. 汇总跨上下文引用 .-> WF
  REF -. 汇总跨上下文引用 .-> SJ
  REF -. 汇总跨上下文引用 .-> RP
```

| 上下文 | 拥有的概念与数据 | 对外提供的能力 | 依赖的上下文 |
| --- | --- | --- | --- |
| 目录资产（Catalog） | `SandboxProfile` 聚合（驱动、Dockerfile、配额、环境变量、缓存、受限开关、共享状态）、`SandboxReferences` 引用视图 | 创建/编辑/删除/共享沙箱；驱动切换过渡；Dockerfile 静态检查；构建上下文校验；引用查询 | 读取流程、定时任务、代码仓库的引用（只读） |
| 流程（Workflow） | `WorkflowDefinition.SandboxProfileID`（显式绑定） | 被 `SandboxReferences` 扫描 | — |
| 定时任务（Schedule） | `ScheduleJob`、`SharedScheduleVersion` | 被 `SandboxReferences` 扫描（经 LOOP 间接依赖沙箱） | 流程 |
| 代码仓库（Repository） | `Repository.PreferredSandboxID` | 被 `SandboxReferences` 扫描（非阻塞） | — |

#### 领域模型与不变量

| 领域元素 | 类型 | 职责 | 关键属性 | 关键不变量 |
| --- | --- | --- | --- | --- |
| `SandboxProfile` | 聚合根 | 一份可被 LOOP/对话引用的沙箱配置 | `ID, Name, Description, Toolchain, ProjectID, Shared, Driver, Privileged, ReadOnlyRootFS, DependencyCache, NetworkDisabled, CPUMillicores, MemoryMiB, StorageMiB, Environment, Dockerfile` | `ID/Name` 非空；`Driver ∈ {docker, native, microsandbox}`（`seatbelt/bwrap` 读兼容、写归一为 native；`local` 不可存）；`docker|microsandbox` 必须有非空 Dockerfile，`native` 不得有 Dockerfile；`microsandbox ⇒ ¬Privileged ∧ ¬ReadOnlyRootFS`；配额仅 `docker|microsandbox` 可配且满足下限；`DependencyCache ⇒ SupportsDependencyCache()`；共享资产外项目只读（由应用层保证） |
| `SandboxDockerfile` | 值对象 | 内嵌 Dockerfile 正文 + 构建上下文文件 | `Content, Files map[path]content` | `Content` 通过 B 级静态检查；`Files` 每条为合法相对路径、不含根目录 `Dockerfile`、规范化后不重复 |
| 资源配额 | 值对象（`SandboxProfile` 内嵌字段） | 小数 CPU → 毫核的精确存取 | `CPUMillicores ≥ 10 或 0`；`MemoryMiB ≥ 256 或 0`；`StorageMiB ≥ 1 或 0` | 三项留空为 0 表示运行时默认；显式 0 以外的非法值拒绝；仅整数 |
| `SandboxReferences` | 值对象（读模型） | 某沙箱被哪些资产引用，按阻塞性分类 | `Loops[], ScheduleJobs[], Repositories[]` | 阻塞集合 = `Loops ∪ ScheduleJobs`；仅定时任务 `Enabled=true` 计入 |
| `SandboxDriverSwitch`（过渡规则） | 领域服务（纯函数） | 按方向保留/清理字段 | 方向枚举 | 切入 Microsandbox 后两项受限开关为 false；切入 native 后无 Dockerfile/配额/缓存；切入 `docker|microsandbox` 重新通过全部校验 |
| `DockerfileSyntaxChecker` | 领域服务（纯函数） | 离线 B 级语法/结构检查，返回行号 | 指令表、阶段表 | 不执行指令、不访问网络；未知指令/缺 FROM/结构错误必须拒绝 |

#### 应用用例与事务边界

| 命令 | 执行顺序 | 事务边界 | 失败结果 |
| --- | --- | --- | --- |
| 创建沙箱（`PUT`，ID 不存在） | 权限（`assetWriteGuard`）→ `validateEnvironmentAsset` → `SwitchSandboxProfile(nil, v)`（仅归一化）→ `ValidateSandboxAssets`（配额、受限开关、缓存、Dockerfile 静态检查、上下文、环境变量）→ `PutSandbox` upsert | 单条 `upsert`，失败即无写入 | 400 字段错误（含行号）；403 无权；409 ID 被其他项目占用 |
| 编辑沙箱（`PUT`，ID 已存在，驱动不变） | 权限 → 归属校验 → `SandboxReferences(id)` → 若引用数>0 且影响字段变化且无 `acknowledgeReferences` → 409 impact；否则 `SwitchSandboxProfile(existing, v)` → `ValidateSandboxAssets` → upsert | 同上 | 409 `sandbox-references-impact`（含 `impact`）；400；403 |
| 切换驱动（`PUT`，驱动变化） | 权限 → 阻塞集合非空 → 409 `sandbox-driver-blocked`；否则同"编辑沙箱"（含影响确认） | 同上 | 409 阻塞 / 409 impact / 400（如 native→microsandbox 缺 Dockerfile） |
| 取消共享（`PUT`，`shared=false`） | 权限 → 共享 LOOP 显式引用 → 409；启用的共享任务依赖 → 409；否则保存 | 单条 upsert | 409 |
| 删除沙箱（`DELETE`） | 内置保护 → 共享状态保护 → `Loops` 非空 → 409；`ScheduleJobs` 非空 → 409；`Repositories` 不阻止 → `DeleteSandbox` | 单条 `DELETE` | 409；404 |
| 查询引用（`GET references`） | `requireProjectWriter(owner)` → `SandboxReferences(id)` | 只读 | 403；404 |

#### 分层与代码落点

| 层 | 本次职责 | 代码位置 |
| --- | --- | --- |
| Adapter | `GET/PUT/DELETE /api/sandboxes` 扩展语义；新增 `GET /api/sandboxes/references`；错误体携带 `code/blockers/impact` | `internal/httpapi/catalog.go`（`sandboxes`、新增 `sandboxReferences`）、`internal/httpapi/server.go`（路由一行） |
| Application | 用例编排：权限 → 引用 → 过渡 → 校验 → 保存；阻塞/影响判定 | `internal/httpapi/catalog.go`（handler 内编排，沿用现有 handler 模式）；引用汇总 `internal/repo/sandbox_references.go` |
| Domain | 驱动常量；`ValidateSandboxQuotas`；`ValidateSandboxAssets` 扩展；`ValidateDockerfileSyntax`；`ValidateSandboxBuildContext`；`SwitchSandboxProfile`；`SupportsDependencyCache` 调整；`SandboxReferences` 类型 | `internal/domain/assets.go`、`internal/domain/dockerfile_check.go`、`internal/domain/sandbox_references.go`；`internal/repo/catalog.go`（`normalizeSandboxProfile` → 调用领域过渡函数） |
| Infrastructure | `PutSandbox` 改为先过渡再校验再 upsert；`SandboxReferences` 遍历 workflows / schedule jobs / shared schedule versions / repositories | `internal/repo/catalog.go`、`internal/repo/sandbox_references.go` |
| 前端 | 驱动三选项、Microsandbox 说明卡、受限开关隐藏、缓存去联动、配额 min、切换确认、影响确认、引用查询调用 | `web/app/assets.js`、`web/app/assets-harness.css`（说明卡样式） |

> 说明：`SwitchSandboxProfile` 放在 `domain`（纯函数、无 IO），`repo.normalizeSandboxProfile` 变为其薄封装，避免仓储层持有业务规则；`PutSandbox` 继续是唯一写入口。

### 数据库表结构

本次**不新增、不修改**任何表、列或索引。`sandboxes(id varchar(64) PK, name varchar(255), payload json)` 继续以整份 `SandboxProfile` JSON 作为 payload；`driver=microsandbox`、`dependencyCache`、`cpuMillicores` 等字段已在 JSON 内。无迁移、无回填、无兼容窗口。

| 表 | 字段 | 类型 | 主外键、空值与默认值 | 唯一约束、索引或关联 |
| --- | --- | --- | --- | --- |
| `sandboxes` | `id` | varchar(64) | PK，非空 | 主键（MySQL `utf8mb4_unicode_ci`，保留 ID 判定见 `IsReservedSandboxID`） |
| `sandboxes` | `name` | varchar(255) | 可空 | — |
| `sandboxes` | `payload` | json | 可空；内容为 `domain.SandboxProfile` | 本次新增写入值 `driver="microsandbox"`，其余键不变 |

读写与事务：`PutSandbox` 的 `upsert` 为单语句；`DeleteSandbox` 为单语句；引用查询为只读遍历，不加锁。切换/影响判定与写入之间存在极短竞态（并发新建 LOOP 绑定），与 dev 现状一致，接受。

### Module interface 与集成契约

| Interface 或方法 | 调用方与实现方 | 输入、输出与不变量 | 错误与兼容语义 | 实现位置 |
| --- | --- | --- | --- | --- |
| `domain.ValidateSandboxAssets(v SandboxProfile) error` | `repo.PutSandbox` → domain | 驱动合法；`docker|microsandbox` 有非空 Dockerfile；`native` 无 Dockerfile；配额、受限开关、缓存、上下文、环境变量全部通过 | 返回的 `error` 文案直接作为 400 响应；新增 Microsandbox 分支不影响既有 Docker/native 结果 | `internal/domain/assets.go` |
| `domain.ValidateSandboxQuotas() error`（新增） | `ValidateSandboxAssets` → domain | 见 D2 | 400 | `internal/domain/assets.go` |
| `domain.ValidateFrozenSandbox`（不变） | engine / httpapi runners → domain | 历史快照允许 `memoryMiB ≥ 6`、`storageMiB ≥ 0` | 与 dev 一致 | `internal/domain/assets.go` |
| `domain.ValidateDockerfileSyntax(content) error`（新增） | `ValidateSandboxAssets` → domain | 返回第一个错误，带 `第 N 行` | 400；AC-08 三类样例必拒，AC-09 样例必过 | `internal/domain/dockerfile_check.go` |
| `domain.ValidateSandboxBuildContext(files) error`（新增） | `ValidateSandboxAssets` → domain | 合法相对路径；不含根 `Dockerfile`；规范化不重复 | 400；`ValidateManagedFiles` 对技能/MCP 文件保持不变 | `internal/domain/assets.go` |
| `domain.SwitchSandboxProfile(existing *SandboxProfile, incoming SandboxProfile) (SandboxProfile, error)`（新增） | `repo.PutSandbox` → domain | 产出归一化后的待存 profile；`DockerfileID` 清空；按方向清理字段 | 仅在方向非法（如切入 `local`）时返回错误 | `internal/domain/sandbox_switch.go` |
| `repo.CatalogRepo.SandboxReferences(id) (domain.SandboxReferences, error)`（新增） | `catalogHandlers.sandboxes` / `sandboxReferences` → repo | 分类引用；阻塞集合定义见 D7 | DB 失败返回 error → 500，不静默为空 | `internal/repo/sandbox_references.go` |
| `repo.CatalogRepo.PutSandbox(v) error`（签名不变） | handler → repo | 先 `SwitchSandboxProfile`、再校验、再 upsert | 校验错误原样返回（400） | `internal/repo/catalog.go` |
| `httpapi.catalogHandlers.sandboxes`（签名不变） | 路由 → handler | 新增 409 `code` 语义（D7/D8） | 响应体新增 `code/blockers/impact` 字段，旧客户端只读 `error` | `internal/httpapi/catalog.go` |
| 前端 `api('/api/sandboxes/references?id=')` | `assets.js` → 服务端 | `{loops, scheduleJobs, repositories, total}` | 403 时不展示清单，按 0 引用处理但保存仍由服务端把关 | `web/app/assets.js` |

### HTTP Interface 与功能契约

接口前缀 `/api`，请求与响应均为 JSON（`Content-Type: application/json`），错误体统一 `{"error": "<文案>", "code"?: "...", ...}`。认证、会话 Cookie、请求体上限（`defaultJSONBodyLimit`）与写权限守卫 `assetWriteGuard` 沿用 dev：PUT 同时校验 body `projectId` 与已存资产所属项目，共享资产的外项目用户 PUT/DELETE → 403；DELETE 经 `allowStoredAsset`。前端页面路由 `#/sandboxes`（`web/app/assets.js`），所有写操作经 `api()` 调用下表接口，服务端不依赖前端隐藏。

| 方法与路径 | 访问 | 输入 → 成功结果 | 主要失败 |
| --- | --- | --- | --- |
| `GET /api/sandboxes[?projectId=]` | 已登录；按 `projectId` 过滤本项目 + 共享 | 返回 `SandboxProfile[]`；Microsandbox 资产 `driver="microsandbox"`，`dockerfile.content` 行数由前端计算 | `401/403` 未登录 |
| `PUT /api/sandboxes` | 内置 ID：平台管理员；其他：资产所属项目（body `projectId` 与已存归属）写权限 | `SandboxProfile` + 可选 `acknowledgeReferences` → `200 {ok:true}`；副作用：单条 upsert。字段不变量：见领域表 | `400` 配额/受限开关/Dockerfile/上下文/环境变量错误（文案含行号或字段）；`403` 外项目写共享资产或非成员；`409 code=sandbox-driver-blocked`（含 `blockers`）；`409 code=sandbox-references-impact`（含 `impact`）；`409` ID 被其他项目占用 / 取消共享被共享 LOOP 或共享任务阻止 |
| `DELETE /api/sandboxes?id=` | 资产所属项目写权限；内置 ID 拒绝 | → `204`；仓库首选处保留失效 ID | `409` 内置 / 共享状态 / LOOP 显式绑定 / 启用定时任务依赖；`404` |
| `GET /api/sandboxes/references?id=`（新增） | 资产所属项目写权限（handler 内 `requireProjectWriter`） | → `200 {loops:[{id,name,shared}], scheduleJobs:[{id,name,kind}], repositories:[{id,name}], total}` | `403` 无权；`404` 资产不存在 |

### 设计模式与代码落点

| 模式 | 解决的实现问题 | 参与角色与代码落点 | 验证方式 |
| --- | --- | --- | --- |
| 领域服务（纯函数） | 驱动切换的字段清理规则与配额/语法校验需要在无 IO 条件下表驱动测试 | `domain.SwitchSandboxProfile`、`domain.ValidateSandboxQuotas`、`domain.ValidateDockerfileSyntax` | `internal/domain/*_test.go` 表驱动覆盖四方向、AC-04～06、AC-08～10 样例 |
| 读模型（引用视图） | 阻塞判定、删除/取消共享保护、影响确认共用同一份引用定义，避免三处规则漂移 | `repo.SandboxReferences` → `domain.SandboxReferences` | `internal/repo/sandbox_references_test.go`：LOOP 显式/自动、触发任务、共享任务（启用/禁用）、仓库首选分别构造 |
| 守卫 + 错误码（现有 `apperr` 扩展字段） | 在不改变 `respond()` 的前提下携带 `code/blockers/impact` | `apperr.New(apperr.Conflict, msg).With("code", ...)`，handler 在 `catalog.go` | `internal/httpapi/*_test.go` 断言状态码与 `code` |
| 前端分区显隐 + 原地保留 | 未保存往返切换不丢临时输入 | `syncSandboxDriverFields` + `data-sandbox-drivers` 多值 | `webtest/tests/assets-sandbox-microsandbox.test.mjs` |

### 运行与发布实现

- 权限：全部复用 `assetWriteGuard` / `requireProjectWriter`；新增 GET 引用端点在 handler 内显式鉴权。
- 并发/幂等：单行 upsert 幂等；无新增锁。
- 日志与指标：不新增；校验失败不记录用户 Dockerfile 内容。
- 配置：无新环境变量；`DockerSandboxMinMemoryMiB` 等机器默认常量不变。
- 部署与回滚：纯代码变更，无迁移；回滚到旧版本后 `driver=microsandbox` 的行会被旧版 `ValidateSandboxAssets` 拒绝（仅在再次保存或被 LOOP 绑定校验时触发），列表仍可显示。发布说明需注明回滚前应删除或改回 Microsandbox 资产。
- 前端：无构建步骤，`web/app/*.js` 直接发布；文案经 `lfT`。

### 实施与验证约束

- **顺序依赖**：D1/D2/D3/D4（domain 校验）→ D5/D6（解析器、过渡函数）→ D7（引用查询）→ D8（影响确认）→ D10（前端）。前端依赖接口错误体形状，应后端先行。
- **测试 seam**：
  - Go：`cvBNewHTTPFixture` + `cvBRequest`（见 `default_sandbox_test.go`）驱动 `PUT/DELETE/GET references`；`repo.OpenTest` 提供内存 SQLite；MySQL 方言用 `make test-mysql`（`IsReservedSandboxID` 已有用例，本次无新 SQL 方言差异）。
  - 前端：`webtest/lib/load-app.mjs` + `app.router.put(/^\/api\/sandboxes$/)` 拦截（见 `assets-agents.test.mjs`），断言请求体不含 `privileged/readOnlyRootFS`、毫核换算、切换往返保留输入、确认对话框分支。
  - i18n：新增文案必须 `lfT`，否则 `i18n-english-surface.test.mjs` 失败。
- **必须验证的实现约束**：
  - 所有失败路径（400/409）后 `GET /api/sandboxes` 回读与提交前逐字段一致（原子性）；混合上下文输入不部分写入。
  - `ValidateFrozenSandbox` 对 `memoryMiB=128` 的历史 Docker 快照仍通过（AC-18）。
  - `privileged`/`readOnlyRootFS` 省略与 `false` 均通过、`true` 拒绝，三条路径资产保持原值（AC-03）。
  - 切换阻塞只在 `Loops ∪ ScheduleJobs(Enabled)` 非空时触发，且 `acknowledgeReferences=true` 不能绕过（AC-12）。
  - 保存全程无 HTTP 出站请求、无子进程（AC-09/AC-17：测试中通过无 runner、无 Docker 环境即可覆盖）。
  - 既有测试改造：直接 PUT 被引用沙箱的用例补 `acknowledgeReferences`；`memoryMiB<256` 的用例改用 ≥256 或留空。
- **通过条件**：`make test`（Go）与 `npm --prefix webtest test` 全绿；新增用例逐条对应 AC-01～18，失败/受阻项在交付报告中单列。
