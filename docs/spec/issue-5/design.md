# Design: FR-004 执行机器 Microsandbox 就绪探测与状态展示（SPEC v0.5）

## Context

需求身份：`loop-forge-fr-004-microsandbox-readiness-v05`；权威需求为 SPEC v0.5（工作区 `docs/spec/requirement.md`）。开发前已核对仓库实际基线与分支：

- 代码仓库位于 `./LoopForge`，当前工作分支为 `feature/requirement-5-20261229-1652`（基于 `dev`，提交 `cff1ac3`），工作区干净。全仓检索确认**尚无任何 Microsandbox / FR-004 实现**，本设计不依赖旧版 FR-004 代码或数据。
- **Runner 领域与版本规则**：`internal/domain/runner.go` 定义 `Runner`（含 `OS`、`Arch`、`RunnerVersion`、`Status`、`OwnerUserID`、`LastSeenAt`）、`RunnerHeartbeat`（第 342 行起）、`versionAtLeast`（第 456 行：支持可选 `v` 前缀、按 `.` 拆分整数、缺位补 0、解析失败返回 false）及 `const RunnerVersionXxx` 系列常量。最新门槛常量 `RunnerVersionExplicitBaseBranch = "0.13.10"`，且 `internal/runner/daemon.go:1811` 的守护进程自报版本 `var runnerVersion = domain.RunnerVersionExplicitBaseBranch` 当前为 `0.13.10`——若不为本版 Runner 提升至 `0.14.0`，升级后的机器也无法通过 `0.14.0` 门槛。
- **Runner 通信与离线规则**：守护进程在 `internal/runner/daemon.go` 中先 `registerUntilReady` 再 `startHeartbeats`（启动时立即心跳一次，之后按 `cfg.HeartbeatInterval` 默认 30 秒或 `heartbeatWake` 唤醒执行 `heartbeat()`），注册返回 `heartbeatInterval = 30 * time.Second`。会话通过 `Authorization: Bearer` 鉴权（`runnerSessionAuth` → `RunnerSessionByHash`，过期或已被重注册覆盖 token hash 即拒绝）。服务端 `startRunnerSweeper` 每 `runnerSweepInterval` 调用 `MarkOfflineRunners(runnerOfflineThreshold=90s, now)`，另有主动断连 `MarkRunnerOffline` 与注销 `DeregisterRunner` 路径。注册 renew 会轮换 `session_token_hash`。
- **Repo / Handler 约束（根 `AGENTS.md`）**：领域方法只能挂在 `RunnersRepo` 等领域 Repo 上（禁止新增 `Store` 方法；同一文件只定义一个领域 receiver），handler 归 `runnersHandlers`（`internal/httpapi/runners.go`，装配于 `server.go` 的 `Server.runners`）。`Open` 只调用 `autoMigrateIncremental`（遍历 `internal/repo/models.go` 的 `allModels()` 增量补表/列/索引），同时分支惯例附带 `migrations/NNN_*.sql` 可选增量脚本（最新序号 `060`，`053_runner_display_name.sql` 为同类先例）。
- **平台池结构**：`internal/engine/cloud_pool.go` 中平台池由 `CloudRunnerPool{Label, Projects, Required}` 配置，池节点是 `OwnerUserID == 0` 且 label 匹配、通过 `poolRunnerCapable` 的注册 Runner；项目范围由 `pool.serves(projectID)`（`Projects` 含 `"*"` 或当前 `projectID`）决定。`platformRunnerStatus` 聚合输出单个 `PlatformRunnerStatus`（含本地平台执行 `localPlatformOnline` 与云池状态），平台卡片由 `web/app/runners.js` 的 `platformRunnerCardHTML` 单卡渲染。本地控制面直接执行（非池 Runner）不是独立注册的 Runner，没有 Runner 侧 Microsandbox 报告。
- **权限与项目过滤**：`RunnersRepo.RunnersForUser(userID, projectID)` 只返回本人拥有（`owned`）或共享到该项目且本人有写权限（`shared`）的机器，返回 `RunnerProjectView{Runner, CanUseInProject, CanUseInConversation, ...}`；`CanUseInConversation = shared || (owned && writable)`。`runnerViewForUser` 会对非所有者隐藏 `SharedProjectIDs`、`LoginModels`、`Labels` 及运行时路径。`GET /api/runners` 与 `GET /api/runners/default?projectId=` 返回 `platformRunner`。
- **前端现状与约束**：`web/app/runners.js` 的 `refreshRunners` 并行请求 `/api/runners` 与 `/api/runners/default`，已具备迟到响应保护（`request !== runnerRefreshRequest || projectId !== currentProject()?.id` 时丢弃），并已用 `setInterval(..., 15000)` 实现前台 15 秒静默轮询（`!document.hidden && activeViewName()==='runners'` 等条件）。个人/共享卡片头部 `.runner-card-title` 依次为 `.runner-card-name`、`OS · 架构 · Runner 版本` 的 `<small>`、`runnerLoadHTML(r)`；平台卡片 `.runner-card-title` 为标题行加 `runnerLoadHTML`。自动分配统计写入 `#runnerPoolStatus`（仅 `projectMode==='auto'` 分支）。“检查更新”按钮 `data-runner-check-update` 按现有权限规则渲染（`shared ? '' : 按钮`）。CSS 在 `web/product-v4.css` 的 `#runnersView` 段，已有 `.runner-tip[data-tip]` 纯 CSS 悬停提示样式。所有界面文案与 `data-tip` 等属性必须经 `lfT(zh, en)` 双语包装（`webtest/tests/i18n-runners.test.mjs` 校验英文模式下 `data-tip` 等属性无中文）。测试基建为 `webtest`（`node --test` + `webtest/lib/load-app.mjs` 的 jsdom `loadApp`）。
- **FR-001 基线与沙箱资产**：`internal/domain/assets.go` 的 `SandboxProfile` / `ValidateSandboxAssets` 校验 `docker`、`native`、`seatbelt`、`bwrap` 驱动与 Dockerfile/环境变量，保存沙箱资产不依赖也不查询 Runner 就绪状态。
- **原型说明**：12 月 29 日版 `web.zip`（含 `web/05-execution-runners-v2.js` 与 `web/05-microsandbox-v2.css`）不在当前工作区中；SPEC 明确要求其旧分项字段不适用、位置/文案/判定以 SPEC v0.5 为准。卡片插入点按 SPEC 文字位置映射到现有 DOM（见 R4 落点），不阻塞实现。
- **三项待确认项状态**：需求输入（`requirement.md` 文末表与第 9 行）明确开发 SPEC 审核已按**暂拟方案**选定 Q19（紧凑状态行显示两个版本）、Q21（系统/架构不支持跳过全部四条命令）、Q22（保留 7 个字段），并要求记录为“采用暂拟方案，待确认”。

## 设计范围与关键决策

### 设计范围

**Goals:**

- 在 `internal/domain/runner.go` 增加 `const RunnerVersionMicrosandbox = "0.14.0"` 与 `SupportMicrosandbox`，复用 `versionAtLeast` 与 OS/Arch 支持判定，兼容版本缺失或无法解析。
- 在 Runner 守护进程实现新能力 `microsandbox-readiness`（`microsandbox-readiness` 同时包含 msb/Docker 就绪检查与两个独立版本查询）：按实际任务执行身份（不 sudo、不提权）执行 R1 四条固定命令；启动、注册、恢复在线立即探测，之后 60 秒周期；每轮就绪检查共享 10 秒预算、同类单飞；版本查询独立异步发起且迟滞不阻塞就绪、上报与心跳；不支持的平台跳过全部四条命令（Q21）。
- 通过注册、30 秒心跳与新增会话鉴权报告端点分次上报就绪结果与组件版本；服务端按机器身份持久化到 `runner_microsandbox`，保证仅更新对应字段、`checkedAt` 只随有效的新就绪检查更新、旧会话/重复心跳/迟到报告不覆盖较新记录、重上线或升级后必须取得新一轮通过结果才恢复计数。
- 按机器身份向有权用户返回脱敏 `microsandbox` 视图（Q22 七字段 + 支持状态分类），平台卡只取项目范围内单一展示节点的同一份快照，不跨节点拼值、不泄露项目范围外节点信息。
- 在 `#/runners` 按优先级展示紧凑状态行（Q19 含版本，未知版本中性显示）、离线历史标记、悬停与展开诊断、沿用现有「检查更新」权限的升级/联系管理员指引；在开启自动分配时于原统计栏追加 Microsandbox 就绪数，关闭时隐藏汇总但保留卡片诊断。
- 保持旧 Runner 注册/心跳、既有 Docker/native 沙箱行为、FR-001 资产保存和既有任务运行完全不受影响。

**Non-Goals:**

- 不实现 FR-002 启动准入/排队/调度策略变更：不把 Microsandbox 就绪接入 `autoAssignCandidates`、`planAutoAssignCandidate` 或任务派发过滤（FR-004 的“就绪计数”仅用于执行机器页展示）。
- 不启动或管理 microsandbox 虚拟机，不新增 `SandboxProfile` 驱动类型，不修改 FR-001 沙箱资产的校验/保存逻辑，也不保证本地镜像构建或导出成功。
- 不探测或展示独立 KVM、运行时组件、JSON 分项解析、Docker 连接位置、构建或导出能力（SPEC 移除需求）。
- 不提供手动重检按钮或管理面重检 API，不实现 300 秒成功宽限期，不引入“独立异常”状态，不自动安装、修复 msb/Docker，不提权运行命令。
- 不改变既有离线判定阈值（90 秒无心跳标离线、主动 disconnect/deregister）、既有任务租约/恢复规则和「检查更新」权限模型。

### 关键决策

| 决策 | 理由与取舍 | 备选方案 | 风险与应对 |
| --- | --- | --- | --- |
| D1：`SupportMicrosandbox` 与门槛常量放 `internal/domain/runner.go`，并导出平台适用与版本状态分类纯函数 | 直接满足 SPEC “在 `runner.go` 增加常量与 `SupportMicrosandbox`”。复用 `versionAtLeast` 保证既有比较语义（`0.13.9` 不支持、`0.14.0`/`0.14.1` 支持、空值/不可解析不支持）；单独暴露版本分类以区分 R4 的“版本过低”与“版本无法识别”。 | 仅写 `SupportMicrosandbox()` 布尔值，由前端自行解析版本 | 前端若自行解析会偏离 Go `versionAtLeast`（如 `v` 前缀、`0.14` 缺段）。应对：服务端输出统一的 `support` 分类枚举，前端只消费枚举不重复解析版本。 |
| D2：Runner 自报默认版本从 `0.13.10` 提升为 `domain.RunnerVersionMicrosandbox`（`0.14.0`） | 现有 `daemon.go` 用 `RunnerVersionExplicitBaseBranch` 充当二进制版本；不提升则新二进制自报 `0.13.10`，服务端永远判“版本过低”。 | 新增独立 `Version` 变量并接 ldflags | 仓库构建脚本未对 `runnerVersion` 做 ldflags 注入，直接改默认值改动最小。应对：补充断言 `runnerVersion >= 0.14.0` 的单测。 |
| D3：独立卫星表 `runner_microsandbox`（PK = `runner_id`）持久化探测结果，表内不存 `runner_version` | 对应 SPEC 所指 `runner_microsandbox` 不重复记录/比较 Runner 版本；与 `runners` 解耦后，`PutRunner`/`RegisterRunner`/`runnerWriteValues` 全量写列不会误清空探测历史；离线保留历史值、无报告时无行或全空均自然表达。 | 在 `runners` 表平铺 7 个列并塞进 `runnerWriteValues` | 平铺需改 `runnerRow`、`runnerWriteValues`、`runnerFromRow` 多处映射，且 renew 时易覆盖卫星数据。应对：表归属仍由 `RunnersRepo` 唯一管理，遵守 `AGENTS.md`。 |
| D4：以服务端单调递增的 `runners.online_seq`（在线纪元）+ 严格递增的 `checkedAt` 双重守卫处理迟到/旧会话/重启恢复/升级 | 单靠 `checkedAt` 无法拒绝“断网前产生、恢复在线后才到达”的旧报告；单靠会话 token 无法拒绝同进程断网重连前的旧缓存。纪元在重注册、离线（sweeper/主动断连）、`runner_version` 变化时递增；报告携带最近响应中的 `onlineSeq`，不匹配即忽略其就绪部分（版本有效值按同纪元规则处理）。 | 由 Runner 自报进程 UUID `bootId` | `bootId` 对“同一进程网络断开后重连”不变，仍需额外轮次号。`online_seq` 由服务端权威维护，可在返回中同时下发给 Runner。 |
| D5：`ready` 由服务端按 `doctorReady && dockerReady` 重算，`message` 由服务端按失败项生成固定脱敏文案，客户端 `message` 与自由文本一律忽略 | 从机制上杜绝 `message` 混入原始命令输出、内部地址或凭据（NFR-002），保证 `ready` 与分项布尔恒一致，R1.2/R1.3 指引文案精确统一。 | 信任 Runner 上报的 `message` 并做正则脱敏 | 正则脱敏容易漏掉私有地址/多行输出。固定文案映射（msb 失败→「请在执行机器上运行 `msb doctor` 检查环境」；Docker 失败→检查 Docker 服务和当前用户访问权限；双失败→两条同时给出；双通过→空摘要）零泄露风险。 |
| D6：就绪结果与版本分次合并：版本仅在新值有效且非空时更新，未携带或未知值不清空已有版本；就绪仅在 `onlineSeq` 匹配且 `checkedAt` 严格晚于已存值时更新 | 精确满足 R3.2（版本更新→重复心跳→旧会话报告，只有效版本更新，`checkedAt`/故障提示/就绪不变）与 R3.3（Docker 版本、就绪、`checkedAt` 不变，仅 msb 版本由未知更新为实际值）。严格 `After` 使重复心跳幂等。 | 每轮整对象覆盖 `microsandbox` JSON 列 | 分次上报时版本报告会清掉就绪状态，或迟到旧报告覆盖新故障。条件列更新（partial update）从根因避免。 |
| D7：上报通道 = 新增 `POST /runners/microsandbox/report`（会话 Bearer 鉴权）+ 注册/30 秒心跳携带最新快照；每次就绪轮完成与版本查询完成立即异步发送对应报告 | `/runners/` 前缀已被 `isRunnerAgentPath` 豁免用户登录（仅走会话鉴权），无需放宽网关认证。独立报告让异步完成的版本结果无需苦等 30 秒心跳；心跳仍携带最新快照以满足 R2 契约。 | 只随 30 秒心跳上报 | 版本晚到结果要再等最多 30 秒才可见；若为新版本单独唤醒心跳又会增加心跳风暴风险。独立轻量报告 + 30 秒心跳兜底更平滑。 |
| D8：Runner 探测调度集中在单一 prober，就绪双检查并发共享 10 秒 `ctx` 截止，两个版本查询各自独立超时（10 秒）与独立单飞信号量 | 满足 NFR-001：每轮就绪总预算 ≤ 10 秒（两项并发避免前者吃满预算饿死后者），同一类检查不重叠；`exec.CommandContext` 超时杀进程并配合 `cmd.WaitDelay` 防止管道阻塞。慢 `msb --version` 不会阻塞 `docker version`、`msb doctor`、心跳或上报。 | 四条命令串行共享一个 10 秒 ctx | 前序命令超时后后续命令必超时，违反 R1.7“另一项检查结果独立保留”。 |
| D9：项目就绪统计与平台展示节点全部由服务端按当前用户与 `projectId` 计算权威结果，前端只负责渲染和 `projectId`/请求序号校验 | 复用服务端项目成员/共享权限（`writableRunnerProject`、`runnerSharedByWritableOwner`、`CanUseInConversation`）与 `pool.serves(projectID)`，天然防越权、按主键 ID 去重（同名不同 ID 独立计、满载仍计、个人/共享按行身份唯一不重复），避免客户端汇总出错。 | 前端拿全量字段自行算计数 | 平台池节点需要 `pool.Label` 等内部配置且必须过滤项目外节点；放服务端可保证平台卡与汇总口径一致。 |
| D10：平台 Microsandbox 候选限定为“服务当前项目的云池 Runner 节点”，不含无 Runner 身份的控制面本地直接执行进程；展示节点选择规则无状态确定化 | SPEC 的平台探测由 Runner（`runner.go` 版本门槛）执行；`localPlatformOnline` 是引擎进程直接执行而非注册 Runner，无版本/报告来源。候选排序按 `当前纪元已就绪` 优先 → `在线` 优先 → `runner.ID` 字典序取首节点，其诊断/时间/版本全部来自该单节点；平台贡献为“范围内是否存在任一独立合格在线节点”的 0 或 1。 | 本地执行也按控制面机器探测并计入平台 1 台 | 控制面进程不等于任务实际执行的 Runner，且无 `RunnerVersion` 语义，容易混淆部署边界。该边界限制在文档与状态中明示。 |
| D11：前端状态行复用现有 15 秒轮询、现有「检查更新」权限与按钮、`data-tip` 悬停样式，不新增任何触发探测的 API 或按钮 | 现有 `refreshRunners` 已具备 15 秒前台轮询和 `projectId`+请求序号丢弃迟到响应逻辑（满足 R2.4/R2.5/R5.5）。`data-tip` 不与 `hui-tooltip` 的 `title` 托管冲突。 | 新增手动刷新/重检按钮或 WS 推送 | SPEC 明确移除手动重检与 300 秒宽限，页面读取绝不触发 Runner 探测。 |
| D12：FR-001 资产保存与 FR-002 准入代码路径零调用探测模块 | `ValidateSandboxAssets` 为纯函数，沙箱 CRUD 在 `catalogHandlers`/`CatalogRepo`，本方案不向其注入 `RunnersRepo` 或探测客户端，天然保证“无就绪机器可保存合法资产且保存不触发探测”。 | 在沙箱保存前校验目标机器 Microsandbox 就绪 | 违反 NFR-004 与范围边界。通过回归测试锁定不触发任何探测/子进程调用。 |

### 未决问题

| 问题 | 影响或阻塞项 | 决策方 | 状态 |
| --- | --- | --- | --- |
| Q19：紧凑状态行显示 msb 与 Docker 服务端版本，未知版本中性文字 | 影响 `web/app/runners.js` 状态行布局及 R4/R4.2/R4.3/R4.5 展示；不影响后端数据模型（版本字段本来就要持久化） | 需求负责人 / SPEC 评审 | 采用暂拟方案（本设计已按此实现）；保留待确认，非阻塞 |
| Q21：系统或架构不支持时跳过全部四条命令，不产生新的就绪报告 | 影响 Runner 探测分支（`internal/runner/microsandbox.go`）与 R1.5/R3.4 测试断言；服务端卡片对不支持平台本就不看报告 | 需求负责人 / SPEC 评审 | 采用暂拟方案（本设计已按此实现）；保留待确认，非阻塞。若改选备选，仅需去掉 prober 的平台短路并让卡片仍以 `unsupported_platform` 优先展示 |
| Q22：保留 `ready`、`doctorReady`、`dockerReady`、`msbVersion`、`dockerVersion`、`checkedAt`、`message` 七字段 | 影响表结构列、API `microsandbox` 字段与悬停分项展示 | 需求负责人 / SPEC 评审 | 采用暂拟方案（本设计表结构与契约均保留七字段）；保留待确认，非阻塞 |
| 12 月 29 日版 `web.zip` 原型文件不在工作区 | 仅影响视觉细节像素级比对；卡片插入位置、状态文案与交互 SPEC 已明确，不阻塞编码与验收 | 需求负责人 / 前端开发 | 不阻塞；若后续补充 `web.zip`，仅对照微调 CSS 类间距，不改状态机与字段契约 |

## 方案概览

整体分为四段：**Runner 周期/即时探测** → **多通道幂等上报与事务合并** → **按权限与项目范围读取聚合** → **卡片与自动分配栏纯展示**。

- Runner 侧新增内部模块 `microsandbox`（文件 `internal/runner/microsandbox.go`，模块能力标识 `microsandbox-readiness`）：
  - 固定配置常量集中定义：`microsandboxProbeInterval = 60s`、`microsandboxReadyTimeout = 10s`、`microsandboxVersionTimeout = 10s`、`microsandboxReportTimeout = 10s`（心跳仍沿用 `cfg.HeartbeatInterval` 默认 30 秒，页面前台轮询沿用 15 秒，离线阈值沿用 90 秒）。
  - 平台短路：`domain.MicrosandboxPlatformSupported(runtime.GOOS, runtime.GOARCH)` 为 false 时直接跳过本轮四条命令，不上报新就绪报告（Q21 / R1.5 / R3.4）。心跳、注册与既有 Docker/native 任务照常。
  - 就绪轮：单飞门控（`tryLock` channel 信号量，容量 1）保证同类不重叠；用 `ctx, cancel := context.WithTimeout(ctx, microsandboxReadyTimeout)` 派生共享 10 秒上下文，并发执行 `msb doctor` 与 `docker info`（stdout/stderr 丢弃或用有界丢弃缓冲，仅保留内存中一次性判断结果）：
    - `msb doctor`：命令成功启动并在截止前退出（退出码 0），且 stdout 含子串 `Host setup is ready` → `doctorReady = true`；命令不存在、权限不足、非零退出、超时或输出不含该子串（如含末尾句点 `Host setup is ready.` 仍包含子串，判通过）→ `doctorReady = false`。
    - `docker info`：以 `exec.CommandContext(ctx, "docker", "info")` 直接执行（无 shell 注入面），stdout/stderr 均重定向到 `io.Discard`（等价 `docker info >/dev/null 2>&1`），退出码 0 → `dockerReady = true`；否则 `dockerReady = false`。两项互不覆盖，独立得出布尔值。
    - `checkedAt` 取本轮实际就绪检查执行时间（`time.Now().UTC()`，以两项并发检查发起/结束窗口内的实际就绪检查时间为准，取两项执行完成的当前 UTC 时间并保证每次真实检查单调前进），`ready` 由服务端最终按 `doctorReady && dockerReady` 计算。
  - 版本查询：与就绪轮同一触发时点**独立 goroutine** 发起（或按轮附带 kick），不共享就绪轮 10 秒 deadline，各自使用 `microsandboxVersionTimeout` 与各自的单飞锁：
    - `msb --version` 与 `docker version --format '{{.Server.Version}}'`（`{{.Server.Version}}` 作为单个 argv 直传，不经 shell）超时、失败或解析不出有效版本 token → 该组件标记未知（本地缓存不写无效值，上报时省略该版本字段）。
    - 有效版本立即写入本地版本缓存，并立即发送**仅含该组件版本字段**的上报请求；不就绪状态、不改 `checkedAt`。
  - 立即触发与恢复在线：
    - 守护进程 `Run` 完成首次 `registerUntilReady` 后立即 kick 一次探测，之后 60 秒 ticker 触发；收到成功注册响应、重注册成功（401 恢复）、心跳从失败恢复成功、或响应中 `onlineSeq` 相对上次发生变化时，清空本地“可随心跳重发的就绪快照”（版本缓存可保留，重上线时也可先上报已知版本），并立即 kick 新一轮探测。
    - 心跳构造时对本地快照做 O(1) 只读拷贝：同纪元就绪快照附带在 `RunnerHeartbeat.microsandbox`；若本地快照尚未属于当前纪元则不附带就绪布尔（可附带版本），确保重上线先到达的旧信息不会恢复计数（R2.2）。

上报与合并主流程如下：

```mermaid
sequenceDiagram
    autonumber
    participant P as Runner microsandbox 探测
    participant H as Runner 心跳/注册循环
    participant API as runnersHandlers
    participant DB as MySQL/SQLite (runners + runner_microsandbox)
    participant UI as #/runners 前端 (15s 轮询)

    Note over H,DB: 注册或心跳响应携带最新 onlineSeq
    H->>API: POST /runners/register (可带 microsandbox 快照)
    API->>DB: 事务内递增 online_seq，写 runner_version 等
    DB-->>API: 新 onlineSeq
    API-->>H: RegisterResponse{onlineSeq}

    par 每轮就绪检查（60s 周期/恢复立即触发，10s 共享上限）
        P->>P: msb doctor ∥ docker info (实际任务身份, 不提权)
        P->>API: POST /runners/microsandbox/report {onlineSeq, checkedAt, doctorReady, dockerReady}
        API->>API: runnerSessionAuth + 校验字段 + 重算 ready/message
        API->>DB: 事务锁 runners 行；若 onlineSeq 匹配且 checkedAt 更新则更新就绪列
    and 独立版本查询（独立超时与单飞，不阻塞就绪/心跳）
        P->>P: msb --version 或 docker version --format ...
        P->>API: POST /runners/microsandbox/report {onlineSeq, msbVersion 或 dockerVersion}
        API->>DB: 仅对有效非空版本列做更新（不动 ready/checkedAt/message）
    end

    loop 默认 30s 心跳
        H->>API: POST /runners/heartbeat {version, microsandbox?}
        API->>DB: 事务更新 last_seen_at；若此前离线或 runner_version 变化则 online_seq+1；按规则合并附带报告
        API-->>H: {ok, onlineSeq}
    end

    loop 页面前台每 15s 或手动刷新浏览器
        UI->>API: GET /api/runners?projectId=P 与 GET /api/runners/default?projectId=P
        API-->>UI: 卡片 microsandbox 视图、平台单节点展示快照与 microsandboxReady 汇总
        Note over UI: 校验 projectId 与 requestId 未过期才渲染；纯读取不触发 Runner 探测
    end
```

关键状态流转（服务端计数与展示正交）：

- **环境失败**：新报告 `dockerReady=false` 或 `doctorReady=false` → 同事务写入 `ready=false`、对应失败布尔、`checkedAt` 与固定指引 `message` → 立即退出计数，无 300 秒宽限；已有任务与租约逻辑完全不动（R2.1）。
- **恢复通过**：下一轮 `onlineSeq` 匹配且 `checkedAt` 更新、`doctorReady && dockerReady` → `ready=true`，`message` 清空 → 恢复计数，页面下次 15 秒轮询同步（R2.1）。
- **离线**：sweeper（90 秒未心跳）或主动断连将 `runners.status` 置 `offline` 并递增 `online_seq`。`runner_microsandbox` 历史列保留不动 → 卡片标注「离线 · 历史结果」并保留历史分项、版本与 `checkedAt`，`countedReady=false`（R2.2 / R4.3）。
- **重新上线/升级**：首次心跳或注册将 `status` 恢复 `online`，`online_seq` 已递增 → 即使此刻收到版本更新，在收到同 `online_seq` 的新就绪报告前，`effectiveReady`（当前纪元就绪）仍为 false，不计入项目数量（R2.2 / R3.1）。

## 组件与依赖

| 组件 | 职责与数据归属 | 对外能力 | 依赖 | 代码位置 |
| --- | --- | --- | --- | --- |
| Microsandbox 领域模型与支持规则 | 定义七字段状态、上报载荷、支持分类枚举；维护平台适用（Linux `amd64`/`x86_64`/`arm64`/`aarch64`）与 `0.14.0` 门槛不变量；生成固定脱敏指引、规范化版本 token、计算单节点有效就绪与平台展示节点 | `RunnerVersionMicrosandbox`、`Runner.SupportMicrosandbox()`、`MicrosandboxPlatformSupported`、`ClassifyMicrosandboxSupport`、`NormalizeMicrosandboxVersion`、`BuildMicrosandboxMessage`、`MicrosandboxEffectiveReady`、平台候选排序/选点纯函数 | `versionAtLeast`（`internal/domain/runner.go`） | `internal/domain/runner.go`（常量、方法、`versionAtLeast` 提取共用解析函数）、`internal/domain/runner_microsandbox.go`（新增，纯领域逻辑） |
| Runner 端 `microsandbox-readiness` 探测模块 | 执行四条固定命令、控制周期/超时/单飞、维护本地就绪与版本缓存、输出就绪轮报告与异步版本报告；不支持平台短路 | `newMicrosandboxProber`、`start(ctx)`、`trigger()`、`snapshotForHeartbeat(onlineSeq)`、`SetOnlineSeq(seq)` | `os/exec`（`exec.CommandContext`）、`net/http`（经 `Client`） | `internal/runner/microsandbox.go`（新增；不含也不比较 Runner 版本） |
| Runner 守护进程与通信客户端 | 启动/注册/重连恢复时 kick 探测；心跳/注册携带快照与 `onlineSeq`；接收响应 `onlineSeq`；提供会话鉴权的报告发送；自报版本提升至 `0.14.0` | `Daemon.Run` 生命周期装配、`Daemon.heartbeat`、`Daemon.registerLocked`、`Client.Register/Heartbeat/ReportMicrosandbox` | 上述 prober、`domain.MicrosandboxReport` | `internal/runner/daemon.go`、`internal/runner/client.go` |
| Runner 持久化（`RunnersRepo`） | `runners.online_seq` 维护（离线/重注册/版本变化递增）；`runner_microsandbox` 行按条件部分更新（`lockRunner` 串行化）；批量挂载 `Microsandbox` 到 `domain.Runner` | `ApplyRunnerMicrosandboxReport`、`RunnerMicrosandboxMap`（供批量/单条读）、`RunnerOnlineSeq`、改造 `RegisterRunner/RunnerHeartbeat/MarkOfflineRunners/MarkRunnerOffline/Runners/Runner` | GORM 事务、`lockRunner`、`runnerMicrosandboxRow` | `internal/repo/runner_microsandbox.go`（新增，全部方法 receiver 均为 `*RunnersRepo`）、`internal/repo/runners.go`、`internal/repo/models.go` |
| Runner HTTP 与平台聚合（`runnersHandlers`） | 注册/心跳协议扩展；新增会话报告端点；按查看者与项目权限填充个人/共享 `countedReady` 与 `microsandboxReady` 汇总；计算平台池单节点展示视图与 0/1 贡献 | `runnerRegister`、`runnerHeartbeat`、`runnerMicrosandboxReport`、`runners`、`runnerDefault`、`platformRunnerStatus` | `RunnersRepo`、`engine.Engine` 项目范围池节点查询、领域纯函数 | `internal/httpapi/runners.go`（新增端点处理函数可放 `internal/httpapi/runner_microsandbox.go`，方法归属 `runnersHandlers`）、`internal/httpapi/server.go` |
| 平台池范围查询 | 按 `projectID` 返回项目范围内 `poolRunnerCapable` 的候选节点（不受在线过滤影响，以便识别全部离线），不暴露项目外节点 | `Engine.MicrosandboxPoolCandidates(projectID string) []domain.Runner`（附池是否服务该项目语义） | `Engine.cloudPool`、`pool.serves`、`poolRunnerCapable` | `internal/engine/cloud_pool.go`（新增 `*Engine` 方法，保持 `Engine` 锁粒度与 `eligiblePoolRunners` 一致） |
| 执行机器页前端 | 卡片状态行（Q19 版本、优先级匹配、离线历史、悬停/展开诊断、升级或联系管理员指引）、平台卡同快照渲染、`#runnerPoolStatus` 在自动分配开启时追加就绪汇总；15 秒轮询与项目切换防串扰 | `microsandboxCardLineHTML`、`renderMicrosandboxPoolSummary`（或内聚于现有 `renderRunnersView`）、`refreshRunners` 汇总赋值 | 现有 `lfT`、`escapeHTML`、`huiIcon`、`state.platformRunner`、`state.runners` | `web/app/runners.js`、`web/product-v4.css` |
| 迁移与 schema 注册 | 声明 GORM 增量模型并附幂等 SQL 脚本 | `allModels()` 注册、`migrations/061_runner_microsandbox.sql` | `autoMigrateIncremental`、`053_runner_display_name.sql` 模式 | `internal/repo/models.go`、`migrations/061_runner_microsandbox.sql`（新增） |

## 实现方案

### DDD 建模

#### 限界上下文与模型归属

本需求属于**执行机器（Runner）上下文**的子能力 `microsandbox-readiness`，不新建跨上下文聚合；平台卡片只是 Runner 上下文内部对“平台池节点集合”的只读投影。沙箱资产上下文（FR-001 `CatalogRepo`/`SandboxProfile`）与调度准入上下文（引擎 `autoAssign`）只作为外围边界存在，**不接收、不依赖**本上下文状态。

```mermaid
erDiagram
    RUNNERS ||--|| RUNNER_MICROSANDBOX : "1:0..1 (runner_id)"
    RUNNERS {
        string id PK
        string status
        string os
        string arch
        string runner_version
        bigint online_seq
        int owner_user_id
    }
    RUNNER_MICROSANDBOX {
        string runner_id PK
        bool ready
        bool doctor_ready
        bool docker_ready
        string msb_version
        string docker_version
        datetime checked_at
        string message
        bigint online_seq
    }
```

| 上下文或组件 | 拥有的概念与数据 | 对外能力 | 依赖 |
| --- | --- | --- | --- |
| Runner 领域（`domain`） | `Runner`（身份、OS/Arch、RunnerVersion、Status、Owner/Shared 权限基础字段）、`MicrosandboxStatus`（七字段当前值与展示语义）、`online_seq` 对应的纪元一致性规则 | `SupportMicrosandbox`、`ClassifyMicrosandboxSupport`、`MicrosandboxEffectiveReady`、消息与版本纯函数 | 标准库 `strings`/`time`/`regexp` |
| Runner 探测（`internal/runner`） | 本地内存中的最新就绪快照、两个版本缓存、当前已知 `onlineSeq`、各检查单飞锁；不持久化 Runner 版本 | 固定命令探测结果（内部）、向控制面发送部分报告与快照心跳 | 控制面注册/心跳/报告 HTTP 接口 |
| Runner 注册表（`RunnersRepo`） | `runners` 行（含 `online_seq` 与 `runner_version`）与 1:1 `runner_microsandbox` 卫星行；写入不变量与合并仲裁 | 注册/心跳状态与纪元原子更新、报告条件合并、按权限查询所需行 | 领域纯函数、GORM |
| 展示投影（`runnersHandlers`） | 面向当前 `userID + projectID` 的脱敏卡片视图、`countedReady`、平台展示单节点快照与 `readyCount`、汇总 `microsandboxReady` | `GET /api/runners`、`GET /api/runners/default` JSON 字段 | `RunnersRepo`、`Engine.MicrosandboxPoolCandidates` |

#### 领域模型与不变量

| 领域元素 | 类型 | 职责与关键属性 | 不变量或业务规则 |
| --- | --- | --- | --- |
| `RunnerVersionMicrosandbox` | 常量（值对象） | `"0.14.0"` | 唯一定义在 `internal/domain/runner.go`；`runner_microsandbox` 表与 `internal/runner/microsandbox.go` 均不存 Runner 版本、不做版本比较 |
| `Runner.SupportMicrosandbox()` | 领域方法 | 综合 OS/Arch 适用与 Runner 版本门槛返回 `bool` | `MicrosandboxPlatformSupported(r.OS, r.Arch) && versionAtLeast(r.RunnerVersion, RunnerVersionMicrosandbox)`；版本空/不可解析时 `versionAtLeast` 为 false（R3.1） |
| `MicrosandboxPlatformSupported(osName, arch string)` | 领域纯函数 | 归一化小写去空白后判断 OS 与架构白名单 | `os == "linux"` 且 `arch ∈ {"amd64","x86_64","arm64","aarch64"}`；`darwin/arm64`、`windows/amd64` 等返回 false（R3.4）；满足 Q21 时 Runner 侧据此跳过全部四条命令 |
| `ClassifyMicrosandboxSupport(r Runner)` | 领域纯函数（枚举值对象） | 为卡片优先级输出四种支持分类之一：`unsupported_platform`、`runner_outdated`、`runner_unknown`、`supported` | 按 R4 表从上到下严格互斥判定：平台不支持 → `unsupported_platform`；平台适用但 `parseRunnerVersion` 失败或空串 → `runner_unknown`；版本可解析但 `!versionAtLeast` → `runner_outdated`；否则 `supported` |
| `MicrosandboxStatus` | 值对象（持久化于卫星表，API Q22 七字段） | `Ready bool`(`ready`)、`DoctorReady bool`(`doctorReady`)、`DockerReady bool`(`dockerReady`)、`MSBVersion *string`(`msbVersion`)、`DockerVersion *string`(`dockerVersion`)、`CheckedAt *time.Time`(`checkedAt`)、`Message string`(`message`) | `Ready` 恒等于 `DoctorReady && DockerReady`（由服务端写入，不信任客户端 `ready`）；`CheckedAt` 非空表示至少存在一次被接受的实际就绪检查（有效报告），nil 表示尚无有效就绪报告；`MSBVersion`/`DockerVersion` 非 nil 且非空才是已知版本，未知为 null |
| `MicrosandboxView`（嵌入 `MicrosandboxStatus`） | 只读 API DTO | 在 Q22 七字段外附带 `support`（上述枚举）与 `countedReady bool`；平台 DTO 额外带 `readyCount int`（0 或 1）与 `poolOnline bool` | `countedReady` 只对当前查看者/当前项目为真；平台视图中除 `readyCount`/`poolOnline`/`support`（平台卡片整体支持状态）外，所有诊断/版本/时间字段都来自同一个被选中节点 |
| 版本规范化 `NormalizeMicrosandboxVersion(raw string) (string, bool)` | 领域纯函数 | 从 `msb --version` 或 `docker version --format` 输出提取版本 token | 仅接受匹配语义化版本模式的单一 token（如 `^v?\d+(?:\.\d+){1,3}(?:[-+][0-9A-Za-z.-]+)?$`，去空白、去可选 `v` 前缀，长度 ≤ 64 且不含控制字符）；空串、纯文字、含内部地址/多行垃圾或超长串返回 false，绝不原样入库 |
| 有效就绪 `MicrosandboxEffectiveReady(r Runner, status *MicrosandboxStatus, reportOnlineSeq, rowOnlineSeq int64) bool` | 领域纯函数 | 判断“当前在线时刻是否已就绪”（用于卡片与计数核心判定） | 同时满足：`r.Status == "online"`、`r.SupportMicrosandbox()`、存在 `status` 且 `status.CheckedAt != nil`、卫星行 `online_seq == runners.online_seq`（当前纪元新报告）、`status.Ready && status.DoctorReady && status.DockerReady`。不含任何时间宽限期 |

#### 应用用例与事务边界

所有写事务统一加锁顺序：**先 `runners` 行（`lockRunner` 或 `WHERE id = ?` 条件更新），后 `runner_microsandbox` 行 upsert**，避免与心跳/报告并发产生死锁。所有跨进程读改写都在单个 GORM `Transaction` 内完成。

| 用例或命令 | 执行顺序 | 事务或一致性边界 | 失败与恢复 |
| --- | --- | --- | --- |
| Runner 启动、注册或重注册（`RegisterRunner` + `runnerRegister`） | 1. 校验 bootstrap 凭据；2. 构造/renew runner 并 `online_seq` 初始化或 `+1`；3. 写 `runners`（**不覆盖 `runner_microsandbox` 历史**；可顺带对请求中有效版本做条件合并，但不接受旧纪元就绪恢复计数）；4. 响应返回最新 `onlineSeq` 与 `heartbeatInterval: 30` | 单事务写 `runners`；renew 沿用 `owner_user_id` 匹配与乐观并发校验 | 旧 Runner 不带 `microsandbox` 正常成功（R3.5）；注册不触发同步探测阻塞响应，Runner 拿到响应后立即异步开始首轮探测（R2.3） |
| 周期/手动无关心跳（`RunnerHeartbeat` + `runnerHeartbeat`） | 1. 会话鉴权；2. 事务锁 `runners`；3. 若原 `status != online`（离线恢复）或请求非空 `version` 与库中 `runner_version` 不同（升级/变更），则 `online_seq + 1`；4. 更新 `status=online`、`last_seen_at`、`runner_version`、session 过期时间等既有列；5. 若 `report.Microsandbox != nil`，以更新后的 `online_seq` 调内部合并函数；6. 提交后响应返回最新 `onlineSeq` | 同一事务保证状态、纪元与附带微沙箱报告原子落库；重复心跳不更新 `checked_at` | 缺少报告/旧 Runner 字段 nil 时只更新既有心跳列，正常返回 200（R3.5）。`last_seen_at` 照常刷新（心跳存活语义不变），但重上线后的计数由 `online_seq` 匹配约束保护 |
| 专项报告上报（`ApplyRunnerMicrosandboxReport` + `POST /runners/microsandbox/report`） | 1. `runnerSessionAuth` 解析 Bearer 会话（失效/旧会话被重注册覆盖 token → 401）；2. 解析 `MicrosandboxReport` 并做边界校验（`onlineSeq > 0`；若带就绪信息则 `doctorReady`、`dockerReady`、`checkedAt` 三者必须齐备且 `checkedAt` 非零、非未来超过 5 分钟容差）；3. 事务 `lockRunner`；4. 若请求 `onlineSeq != row.OnlineSeq`，忽略本次**就绪**部分（对版本部分也要求同纪元以防跨重启旧 goroutine 写入，返回 200 幂等忽略）；5. 同纪元下：就绪部分仅当 `row.CheckedAt == nil` 或 `report.CheckedAt.After(*row.CheckedAt)` 时更新 `doctor_ready/docker_ready/ready/checked_at/online_seq/message`；版本部分仅对规范化后有效的非空值更新对应 `msb_version/docker_version` 列；6. 无任何可更新字段且非合法心跳载荷返回 400（纯过期同结构报告返回 200 幂等 no-op） | 单事务、按 `runner_id` 行锁串行化同机报告；`runner_microsandbox` upsert 不触碰 `runners.last_seen_at`（专项报告不替代 30 秒心跳保活，避免版本报告拖延掩盖机器离线） | 参数结构非法返回 400（Runner 记本地日志但不中断心跳/任务）；旧会话返回 401，Runner 收到 401 走既有重注册路径；存储错误返回 500。过期/重复报告一律 200 静默忽略，杜绝 Runner 重试风暴 |
| 机器离线标记（`MarkOfflineRunners` / `MarkRunnerOffline`） | 批量/单条 SQL `UPDATE runners SET status='offline', online_seq=online_seq+1, updated_at=?`（仅对非 offline 行递增） | 单条 SQL 原子完成状态与纪元变更；`runner_microsandbox` 完全不改，保留历史诊断 | 离线立即退出计数（查询时要求 `status='online'` 且同纪元）；离线期间迟到的旧纪元报告因 `online_seq` 不匹配被忽略，不会把机器刷成 online（专项报告不改 `status`） |
| 读取个人/共享列表（`GET /api/runners`） | 1. 沿用现有 `RunnersForUser(user.ID, projectID)` / `mine` / admin 分支；2. `Runners()` 批量一次性 `WHERE runner_id IN (...)` 加载卫星行并挂载 `Microsandbox`（避免 N+1）；3. handler 逐台计算 `support` 与 `countedReady` | 只读查询（卫星批量加载与 Runner 读取允许最终一致，15 秒内下一轮自然收敛；不使用长事务） | 仅返回查看者本来可见的机器；`runnerViewForUser` 的非所有者脱敏逻辑照旧；`microsandbox` 本身只有固定文案、版本号与时间，无敏感信息。无报告时返回 `microsandbox`（七字段零值、`checkedAt: null`）或省略字段由前端按无有效报告显示 |
| 读取默认与平台/汇总（`GET /api/runners/default`） | 1. 沿用 `ResolveRunnerDefaults`；2. `platformRunnerStatus` 调 `engine.MicrosandboxPoolCandidates(projectID)` 获取项目范围内池节点并挂接各自 `microsandbox`；3. 计算平台 `readyCount`（0/1）与选中展示节点视图；4. 若 `projectID != ""`，对 `RunnersForUser(user.ID, projectID)` 过滤“本人在项目有权使用”（`view.CanUseInConversation`，即共享给项目且项目可写、或本人所有且本人对项目有写权限），按 `r.ID` 去重累加个人/共享 `countedReady`（不检查负载/RunLimit），加上平台 `readyCount`，输出 `microsandboxReady` | 只读，无跨表写事务；所有过滤与汇总基于同一次请求快照 | `projectID == ""` 或非项目成员时 `microsandboxReady` 仅反映可访问范围或省略；平台池无范围内节点/全部离线时 `readyCount=0`、`poolOnline=false` |

**部分更新字段矩阵（`ApplyRunnerMicrosandboxReport` 与心跳共用内部实现）：**

| 入站报告形态 | `ready` / `doctor_ready` / `docker_ready` | `checked_at` | `message` | `msb_version` / `docker_version` |
| --- | --- | --- | --- | --- |
| 仅版本（如 `{onlineSeq, msbVersion}`） | 不变 | 不变 | 不变 | 仅更新本次携带且通过规范化校验的列；未携带的列保持原值 |
| 完整就绪轮（`doctorReady`+`dockerReady`+`checkedAt` 齐备且 `checkedAt` 更晚、同纪元），带/不带版本 | 同纪元且更晚时重算并更新 | 同步更新为 `checkedAt` | 按新 `doctorReady/dockerReady` 重新生成固定文案 | 携带有效值则更新对应列；未携带/无效值不覆盖已有版本（首次无值则为 NULL/未知） |
| 重复心跳/相同或更早 `checkedAt` 报告/旧纪元（`onlineSeq` 不等）报告 | 不变 | 不变（绝不刷新为服务器当前时间） | 不变 | 旧纪元一律忽略；同纪元重复心跳若携带有效版本可按上两行规则处理（不改变就绪、`checkedAt`、`message` 与计数） |

### 数据库表结构

生产路径由 `Open` → `autoMigrateIncremental` 根据 `allModels()` 自动补齐缺失的新表与新列；测试库由 `OpenTest` 的 `AutoMigrate(allModels()...)` 建表。按仓库惯例同时提供 `migrations/061_runner_microsandbox.sql` 幂等 SQL（MySQL `information_schema` 判存，写法对齐 `053_runner_display_name.sql`），供按部署文档手动执行迁移的环境使用。**无需数据回填**：存量机器卫星表无行即表示“尚无有效就绪报告”，`runners.online_seq` 默认 0 在下一次注册/心跳/离线时递增生效。**回滚兼容**：回滚到旧二进制时旧代码只读写原 `runners` 列，卫星表与 `online_seq` 列存在但不影响运行（属纯增量加列/加表，不删旧列）；如需彻底清理可手动 `DROP TABLE runner_microsandbox` 与删除 `runners.online_seq`。

| 表 | 字段与类型 | 约束与索引 | 读写及关联 |
| --- | --- | --- | --- |
| `runners`（变更） | 新增 `online_seq BIGINT NOT NULL DEFAULT 0`（Go `OnlineSeq int64` `gorm:"column:online_seq;default:0"`） | 沿用 `id` PK（`size:64`）；`online_seq` 不加索引（只在已知主键行上读写）。不与 `runner_microsandbox` 建外键约束（与 `runnerRow` 现有风格一致，避免跨表 DDL 顺序与锁表风险） | 在 `RegisterRunner`（新行设 1、renew `online_seq+1`）、`RunnerHeartbeat`（离线→在线或 `runner_version` 变化时 `+1`）、`MarkOfflineRunners`/`MarkRunnerOffline`（非离线行 `+1`）中维护；`runnerWriteValues` 中默认 `online_seq` 仅在新建时写 1，renew 使用 `gorm.Expr("online_seq + 1")` 防丢更新 |
| `runner_microsandbox`（新增，表模型 `runnerMicrosandboxRow`） | `runner_id VARCHAR(64) PRIMARY KEY`；`ready BOOL NOT NULL DEFAULT FALSE`；`doctor_ready BOOL NOT NULL DEFAULT FALSE`；`docker_ready BOOL NOT NULL DEFAULT FALSE`；`msb_version VARCHAR(64) NULL`；`docker_version VARCHAR(64) NULL`；`checked_at DATETIME(6) NULL`（Go `*time.Time`）；`message VARCHAR(512) NOT NULL DEFAULT ''`；`online_seq BIGINT NOT NULL DEFAULT 0`（该就绪结果所属纪元）；`updated_at DATETIME(6) NULL` | 主键 `runner_id`（对应 `runners.id`，1:0..1）；无其他二级索引（查询均按主键集合 `IN`）；不设 `runner_version` 列；`message` 长度上限 512 且只写服务端常量文案；不存原始 stdout/stderr、命令行、IP 或凭据 | 写：`ApplyRunnerMicrosandboxReport` 事务内行锁 + upsert（仅更新非 nil/满足条件的列），以及心跳附带合并；读：`RunnersRepo` 列表/单查批量 `WHERE runner_id IN (?)` 装配到 `domain.Runner.Microsandbox`。通过 `runner_id` 与 `runners.id` 关联，Runner 版本实时取自 `runners.runner_version`（SSOT） |

### 接口与集成契约

#### 上报载荷与响应 JSON 形状

`MicrosandboxReport`（Runner → 服务端，兼容出现在 `register` 请求体 `microsandbox`、`RunnerHeartbeat.microsandbox`、专项报告请求体）：

```json
{
  "onlineSeq": 7,
  "doctorReady": true,
  "dockerReady": false,
  "checkedAt": "2026-12-30T08:00:05Z",
  "msbVersion": "0.9.0",
  "dockerVersion": "26.1.4"
}
```

- 就绪子对象判定规则：`doctorReady`、`dockerReady`、`checkedAt` 三字段**同时非 nil** 才视为一次就绪结果；只传其中一两个属于 400 参数错误（防止半个状态覆盖完整检查）。`ready` 字段即使由客户端携带也不参与写入，服务端一律重算。
- 仅版本更新示例：`{"onlineSeq": 7, "msbVersion": "0.9.1"}`（只更新 `msb_version`）。
- 版本未知：上报时不携带该字段（或在首次尚无值时后端存 NULL），API 输出 `"msbVersion": null`，前端显示中性「版本未知」。
- 固定指引文案（`message` 由服务端生成并落库为固定中文常量，保证脱敏且 API 契约一致；前端在英文模式下根据 `doctorReady`/`dockerReady` 用 `lfT` 渲染对应的英文指引，中文模式直接展示脱敏 `message` 或对应常量）：
  - `doctorReady=false, dockerReady=true`：固定常量 ``"请在执行机器上运行 `msb doctor` 检查环境"``（与 SPEC R1.2 原文一致；前端先 `escapeHTML` 再安全地把固定反引号段渲染为 `<code>msb doctor</code>`，或直接以纯文本显示）。
  - `doctorReady=true, dockerReady=false`：`请检查执行机器上的 Docker 服务和当前用户访问权限`（R1.3 指引）。
  - 两者均 false：上述两条文案以换行 `\n` 连接同时给出（R1.8 / R4.2 两条指引都展示），并保证 `message` 总长度 < 512。

API 返回的 `microsandbox` 对象（个人/共享 runner 上为 `domain.Runner.Microsandbox *MicrosandboxView`，`json:"microsandbox,omitempty"`）：

```json
{
  "ready": false,
  "doctorReady": true,
  "dockerReady": false,
  "msbVersion": "0.9.0",
  "dockerVersion": "26.1.4",
  "checkedAt": "2026-12-30T08:00:05Z",
  "message": "请检查执行机器上的 Docker 服务和当前用户访问权限",
  "support": "supported",
  "countedReady": false
}
```

平台卡片 `platformRunner.microsandbox`（`PlatformMicrosandboxView`）结构：

- `readyCount`：`0` 或 `1`（项目范围内平台池节点任一独立满足有效就绪即为 1，否则 0，绝不跨节点拼接）。
- `poolOnline`：`true`/`false`（范围内平台池是否有在线节点；无范围内节点或全部离线为 `false`）。全部离线时平台卡片状态行显示「离线」，同时展示所选节点的历史结果并标注历史（R5.4 / R4.3）。
- `nodePresent`：`true`/`false`（是否存在可选的展示节点；范围内完全无节点时 false，卡片只显示离线/未就绪汇总，不虚构节点报告）。
- 平铺内嵌 `MicrosandboxStatus` 七字段 + `support`：全部取自同一个被选中展示节点的快照（选中节点规则：在范围内池节点中按 `有效就绪=true` 优先、`status=='online'` 优先、`id` 升序排序取第一个；因此只要有任一节点合格就一定展示某个合格在线节点，只要全部不合格但存在在线节点就展示某个在线节点的真实未就绪诊断，全部离线才取历史）。平台 `support` 取该展示节点的 `support` 分类（全部离线且无历史节点时为 `supported` 或空展示处理，卡片优先显示离线）。

| 契约 | 调用方 → 提供方 | 输入与输出 | 错误、兼容与安全要求 | 定义或代码位置 |
| --- | --- | --- | --- | --- |
| Runner 注册（修改） | Runner `Client.Register` → `runnersHandlers.runnerRegister` | 请求新增可选 `microsandbox`；响应新增 `onlineSeq int64`（保留 `heartbeatInterval` 30s 等原字段） | 旧 Runner 不传 `microsandbox` 正常 200；无权限/绑定码失效照旧 401；`online_seq` 在服务端递增，Runner 保存响应 `onlineSeq` 并触发立即探测 | `internal/httpapi/runners.go`（`runnerRegister`）、`internal/runner/client.go`（`RegisterRequest/Response`） |
| Runner 心跳（修改） | Runner `Client.Heartbeat` → `runnersHandlers.runnerHeartbeat` | 请求 `domain.RunnerHeartbeat` 新增 `Microsandbox *MicrosandboxReport`（`omitempty`）；响应新增 `onlineSeq` | 缺报告或缺版本字段不影响 200 与 `runLimit` 等原响应；旧会话 401；重复心跳只更新 liveness，不刷 `checkedAt`、不重复改写故障 `message`；心跳响应本身不触发同步探测 | `internal/domain/runner.go`（`RunnerHeartbeat`）、`internal/repo/runners.go`、`internal/httpapi/runners.go` |
| Microsandbox 专项报告（新增） | Runner 探测模块 `Client.ReportMicrosandbox` → `runnersHandlers.runnerMicrosandboxReport` | `POST /runners/microsandbox/report`，Header `Authorization: Bearer <sessionToken>`，Body 为 `MicrosandboxReport`；200 返回 `{"ok":true,"onlineSeq":n,"serverTime":t}` | 错误：401 无效/过期/已被替换会话（Runner 触发既有重注册）；400 字段组合残缺、`onlineSeq<=0`、`checkedAt` 为零值或明显未来时间、无任何更新内容；500 存储失败（Runner 记日志，下一轮自然重试，绝不阻塞心跳 goroutine）。安全：走 `runnerSessionAuth` 仅按 token 对应机器 ID 写入，禁止从 body 指定他人 `runnerId`；`/runners/` 前缀天然通过 `isRunnerAgentPath`（第 1583 行），无需改用户态网关白名单；不回显或记录命令原始输出 | `internal/httpapi/server.go`（在 machine-plane 组注册 `g.POST("/runners/microsandbox/report", api.runners.runnerMicrosandboxReport)`）、`internal/httpapi/runner_microsandbox.go`（方法挂在 `runnersHandlers`）、`internal/runner/client.go` |
| 个人/共享机器列表（修改读取契约） | `#/runners` 前端 → `runnersHandlers.runners` | `GET /api/runners?projectId=P` 或 `?mine=1`：数组项在现有 `RunnerProjectView` 基础上携带 `microsandbox`（`MicrosandboxView`） | 纯读接口，**绝不触发 Runner 探测或写库**；按既有项目/所有者权限过滤；不返回原始输出/内网地址；`support`/`countedReady` 由服务端按当前用户与项目计算，前端不据 `canUseInProject` 误判本人的个人机器 | `internal/httpapi/runners.go`（`runners`、`runnerViewForUser`） |
| 默认与平台聚合/项目汇总（修改读取契约） | `#/runners` 前端 → `runnersHandlers.runnerDefault` | `GET /api/runners/default?projectId=P`：顶层新增 `microsandboxReady int`（本人个人/共享就绪去重数 + 平台 0/1），`platformRunner` 新增 `microsandbox`（`PlatformMicrosandboxView`） | 纯读接口，不触发探测；`projectId` 非当前用户可写项目时按既有权限处理且不泄露范围外节点；`platformRunner.status` 与负载等其他平台字段保持原有语义不变；`microsandboxReady` 在 `projectId == ""` 时可省略或为 0（前端仅在项目自动分配模式展示） | `internal/httpapi/runners.go`（`runnerDefault`、`platformRunnerStatus`）、`internal/engine/cloud_pool.go`（`MicrosandboxPoolCandidates`） |
| Runner 执行固定命令（内部子进程契约） | `internal/runner/microsandbox.go` → 宿主机 `msb` / `docker` | `msb doctor`、`docker info`（丢弃 stdout/stderr，等价 `>/dev/null 2>&1`）、`msb --version`、`docker version --format {{.Server.Version}}` | 以 Runner 进程实际用户身份运行（不设 `SysProcAttr.Credential`、不调 `sudo`）；`exec.CommandContext` 超时取消；不读 shell 环境注入额外参数、不自动安装/修复；原始输出用完即弃，禁止写入日志或 error 字符串（日志仅记组件名与是否超时/退出码） | `internal/runner/microsandbox.go` |

### 分层与代码落点

| 层或模块 | 本次职责 | 代码位置 |
| --- | --- | --- |
| Domain — Runner 常量、方法与字段 | 添加 `const RunnerVersionMicrosandbox = "0.14.0"`、`(r Runner) SupportMicrosandbox() bool`、`MicrosandboxPlatformSupported`、`MicrosandboxSupportState` 常量；提取 `parseRunnerVersion` 供 `versionAtLeast` 与分类器共用（原 `versionAtLeast` 行为不变）；`Runner` 增 `Microsandbox *MicrosandboxView`（非 `runnerRow` 列）、`RunnerHeartbeat` 增 `Microsandbox *MicrosandboxReport`；`PlatformRunnerStatus` 增 `Microsandbox *PlatformMicrosandboxView`（`json:"microsandbox,omitempty"`） | `internal/domain/runner.go` |
| Domain — Microsandbox 纯逻辑 | 定义 `MicrosandboxStatus`、`MicrosandboxReport`、`MicrosandboxView`、`PlatformMicrosandboxView`；实现版本规范化、固定 `message` 生成、支持分类、单节点有效就绪与计数判定、平台候选排序选点 | `internal/domain/runner_microsandbox.go`（新增） |
| Runner — 探测模块 `microsandbox-readiness` | 集中周期/超时常量；平台不支持短路；共享 10 秒 ctx 并发执行 `msb doctor` 与 `docker info` 且单飞；两版本各自 10 秒超时、独立单飞与异步回调上报；原始输出仅内存判断并丢弃 | `internal/runner/microsandbox.go`（新增） |
| Runner — 守护进程与客户端集成 | `runnerVersion` 默认值改为 `domain.RunnerVersionMicrosandbox`；`Daemon` 持有 prober 与当前 `onlineSeq`（原子变量），在首次注册后启动 prober，在重注册成功、心跳错误后恢复成功或 `onlineSeq` 变化时清除旧纪元就绪缓存并 `trigger()`；`heartbeat` 请求填充同纪元快照；心跳 401 重注册与任务执行逻辑保持原样；`Client` 增加 `onlineSeq` 响应字段和 `ReportMicrosandbox` 方法 | `internal/runner/daemon.go`、`internal/runner/client.go` |
| Repo — 模型与迁移注册 | `runnerRow` 增 `OnlineSeq int64`；新增 `runnerMicrosandboxRow` 及 `TableName() string { return "runner_microsandbox" }`；`allModels()` 追加 `runnerMicrosandboxRow{}` | `internal/repo/models.go`、`migrations/061_runner_microsandbox.sql`（新增） |
| Repo — `RunnersRepo` 持久化与合并 | 在 `RunnersRepo` 上实现报告条件合并、事务内 upsert、卫星行批量挂载；修改 `RegisterRunner`（新建 `online_seq=1`、renew `gorm.Expr("online_seq + 1")`，忽略 `values` 中卫星数据）、`RunnerHeartbeat`（包进事务，处理离线恢复/版本变化的 `online_seq+1` 与附带报告合并）、`MarkOfflineRunners` 与 `MarkRunnerOffline`（同事务/SQL 递增 `online_seq`）、`Runners`/`runnerRow` 或 `Runner`（挂载卫星 `Microsandbox`） | `internal/repo/runner_microsandbox.go`（新增，仅 `*RunnersRepo` receiver）、`internal/repo/runners.go` |
| Engine — 平台池候选只读查询 | 新增 `func (e *Engine) MicrosandboxPoolCandidates(projectID string) (candidates []domain.Runner, served bool)`：`served = pool.serves(projectID)`；若 `served`，遍历 `repo.Runners()` 收集 `poolRunnerCapable(r, pool.Label)` 的节点（不做 online 过滤，以便判断全部离线及保留离线历史），不加锁跨外部调用（沿用 `eligiblePoolRunners` 读取 `e.repo.Runners()` 的短临界区模式） | `internal/engine/cloud_pool.go` |
| HTTP Handler — 上报与读取装配 | `runnerRegister` 请求结构加 `Microsandbox *domain.MicrosandboxReport`、响应加 `onlineSeq`；`runnerHeartbeat` 响应加 `onlineSeq`（由 `RunnerHeartbeat` 后从更新行读取或返回最新 seq）；新增 `runnerMicrosandboxReport`；`runners` 循环里按 `view.CanUseInConversation`（本人所有或共享给项目且项目可写）计算各卡 `countedReady`；`platformRunnerStatus` 组装 `PlatformMicrosandboxView`；`runnerDefault` 汇总 `microsandboxReady`（个人/共享按 `runner.ID` 去重且要求 `CanUseInConversation` 与 `countedReady`，加上平台 `readyCount`） | `internal/httpapi/runners.go`、`internal/httpapi/runner_microsandbox.go`（新增，仅 `runnersHandlers` receiver 与无 receiver 的展示 helper）、`internal/httpapi/server.go`（仅注册路由，不给 `Server` 加 handler 方法） |
| 前端 — 状态判定辅助与卡片渲染 | 新增纯前端 helper（均经 `lfT` 双语）：根据服务端 `microsandbox.support`、`runner.status`、`microsandbox` 七字段按 R4 优先级计算卡片视图模型；个人/共享插入位置：`.runner-card-title` 内 `<small>`（OS/架构/Runner 版本行）之后、`runnerLoadHTML(r)` 之前（形成头部名称、元信息之后的独立状态行并紧邻负载上方）；平台插入位置：`platformRunnerCardHTML` 的 `.runner-card-name` 标题块之后、`runnerLoadHTML(runner)` 之前（严格在标题和负载之间） | `web/app/runners.js`、`web/product-v4.css`（新增 `.runner-msb-*` 作用域样式，沿用 `#runnersView` 前缀与 `--rv-*` 颜色变量） |
| 前端 — 统计栏、权限指引与轮询协同 | `renderRunnersView` 的 `poolStatus` 在 `projectMode==='auto'` 且 `projectLoaded` 时，在现有在线可用机器文案后追加 ` · Microsandbox 已就绪 X 台`（取 `state.microsandboxReady`；`projectMode !== 'auto'` 完全保持原文案，即关闭时隐藏 Microsandbox 汇总但保留卡片诊断）；离线卡片行首标「离线 · 历史结果」；无「检查更新」权限者显示联系所有者/平台管理员文案（有权限者提示/引导使用卡片右上角既有 `data-runner-check-update` 按钮，不重复造按钮、不加手动重检）；`<details>` 展开态在 15 秒静默刷新前记录已展开机器 ID 集合并渲染后恢复（类似现有 `focusedUpdate` 处理）；若响应未带 `microsandbox`（旧 mock）优雅回退为无有效报告展示，若 `def.microsandboxReady` 非 number 则不拼 `NaN`（回退前端基于 `countedReady` 求和） | `web/app/runners.js` |

**卡片在线优先级映射表（前端严格按序匹配，`runner.status === 'offline'` 时走离线分支但保留 `support` 提示）：**

| 优先级 | 匹配条件 | 页面紧凑行展示与颜色 | 悬停与展开诊断内容 | 计入项目数量（`countedReady`） |
| --- | --- | --- | --- | --- |
| 0（离线覆盖层） | `status === "offline"` | 灰色「离线」徽标 + 「历史结果」，附历史分项摘要（若有） | `checkedAt`（若无则显示“尚无检测时间”）、历史已知 `doctorReady/dockerReady` 分项结果、两个版本（未知中性显示）、历史 `message` 指引，并标明“以下为最近历史结果，离线期间不计入就绪” | 否 |
| 1 | `support === "unsupported_platform"` | 灰色「不支持」，副文案说明“仅支持 Linux x86_64 / arm64” | 当前 `os`、`arch` 与支持限制说明；不显示原始命令或要求执行命令的误导指引 | 否 |
| 2 | `support === "runner_outdated"` | 「未就绪 · 需 Runner ≥ 0.14.0」 | Runner 当前版本与目标 `0.14.0`；有更新权限者提示可使用「检查更新」，无权限者显示“请联系机器所有者或平台管理员升级 Runner” | 否 |
| 3 | `support === "runner_unknown"` | 「未就绪」，副文案“无法确认 Runner 支持能力” | 当前 Runner 版本显示为未知/无法解析；说明需确认或升级 Runner 版本，并按权限给「检查更新」或联系管理员指引 | 否 |
| 4 | 支持但无有效报告（`checkedAt == null` 或 `microsandbox` 缺省） | 「未就绪 · 尚未获得有效检测结果」 | 说明等待 Runner 自动周期检测（60 秒内自动上报，页面每 15 秒刷新），不提供手动重检按钮 | 否 |
| 5 | 任一就绪检查失败（`doctorReady=false` 或 `dockerReady=false`） | 警告色「未就绪」；失败分项标红（如 `msb` 红点/红字、`Docker` 红字），紧凑行按 Q19 显示两个版本（已知值正常字色、未知值中性灰字） | 悬停显示最近检测时间 `checkedAt`、msb 与 Docker 分项通过/失败结果、已知版本与脱敏指引；展开 `<details>` 列出所有失败项（标红）及各自 R1 指引（双失败时两条指引并列展示，R4.2）。未知版本不附任何修复指引 | 否（`ready=false`） |
| 6 | 两项均通过（`doctorReady && dockerReady`） | 绿色「已就绪」；紧凑行显示 `msb <版本或未知>`、`Docker <版本或未知>`，未知版本中性灰字 | 悬停显示 `checkedAt`、两项通过、已知版本（未知项中性标注“版本未知”），无修复指引（R1.1/R4.5） | 在线且属于本人项目有权范围时是 |

### 非功能需求设计

| 需求 ID | 质量目标 | 设计响应 | 验证方式 |
| --- | --- | --- | --- |
| NFR-001 | 性能：每轮就绪检查 ≤ 10 秒；60 秒周期；启动/注册/恢复在线立即检查；心跳默认 30 秒；页面 15 秒轮询；同类不重叠；版本迟滞不阻塞就绪/上报/心跳 | 集中常量 `microsandboxProbeInterval=60s`、`microsandboxReadyTimeout=10s`、`microsandboxVersionTimeout=10s`、`microsandboxReportTimeout=10s`。就绪轮共享一个 10 秒 `ctx` 并发跑两条检查 + channel 信号量单飞；版本各自独立 ctx/超时与独立单飞锁；心跳只读取内存缓存快照（互斥锁仅保护 map/结构体赋值），不发探测子进程。前端复用已存在的 `15000` ms `setInterval` 且不发送任何触发端点。测试通过依赖注入命令执行器/时钟（prober 内部定义 `runCmd func(ctx context.Context, name string, args ...string) (string, error)` 字段，生产默认实现走 `exec.CommandContext`，测试注入慢函数模拟超时）精确测时 | 注入 `msb --version` 阻塞 30s，断言 `docker version` 独立完成、下一轮 `msb doctor`/`docker info` 在 10s 内完成、心跳请求照常发出；断言并发调用 `trigger()` 时同一时刻最多 1 个就绪轮在跑；Go 单测用假时钟/短超时常量覆盖，前端 `loadApp` fake timer 验证 15s 读取且不产生 POST 探测请求 |
| NFR-002 | 安全与隐私：仅固定命令、实际任务身份、不提权、不自动安装/修复、不启动 VM/构建；按项目权限返回脱敏结果；不保存/回显原始输出、内部地址、凭据（含 `message`、悬停、日志/指标） | 四条命令参数全部硬编码在 prober 内部，不接受任何 API 传入命令；不加 `Credential`、不调 shell（Docker format 直接作 argv 单参）；stdout 只在函数栈帧内做 `strings.Contains` 或版本正则匹配，随后丢弃。服务端忽略客户端 `message`、重算 `ready` 与固定文案；版本经白名单正则抽取 token；日志只输出 runner ID/组件名/布尔结果/超时标记。API 层个人/共享走 `RunnersForUser` 权限过滤，平台候选先过 `pool.serves(projectID)` 再选展示节点（项目外节点直接不在候选集合内，无法被选为展示节点，也不会拼接其版本/时间） | 注入 `msb doctor` 输出含 `Host setup is ready` 同时夹带 `token=SECRET` 和 `192.168.x.x` 的样本，断言落库 `message`、API JSON、日志捕获缓冲和页面 `innerHTML`/`outerHTML` 均不含 `SECRET`、IP 或原始输出；构造共享用户与跨项目用户请求验证 `403/401` 或列表不含无权机器；用 `ps`/mock 断言命令 argv 与固定四条完全一致且无 `sudo` |
| NFR-003 | 可用性与可靠性：沿用 90s 离线规则；离线保留历史并立即退出计数；失败立即撤销就绪无宽限；仅版本更新不改就绪/`checkedAt`/计数；重复心跳、旧会话与迟到报告不覆盖新记录；同名机器独立；切项目丢弃迟到响应；离线/探测失败不终止任务 | `online_seq` 纪元 + `checkedAt` 严格 `After` + 会话 token 鉴权三重机制（见应用用例矩阵）；离线不删 `runner_microsandbox` 行；`ready` 只看最新一次被接受的 `doctorReady && dockerReady`（无时间宽限）；列表按 DB 主键 `runner.id` 天然区分同名机器；前端沿用 `request !== runnerRefreshRequest \|\| projectId !== currentProject()?.id` 并在汇总渲染同样检查 `projectLoaded`（`state.runnerProjectId === projectId`）；本方案不调用 `ExpireRunnerTasks` 额外逻辑、不取消/重排任何任务 | 按场景脚本依次注入：失败报告 → 版本更新 → 重复心跳 → 旧 token 报告（401）/ 旧 `onlineSeq` 报告（200 忽略） → 读详情，断言仅版本列变化；离线→重上线先版本后就绪两段断言中间态 `countedReady=false`；同名双 Runner 分别上报断言互不覆盖；前端模拟项目 A 慢响应在项目 B 快响应后到达，断言页面只显示项目 B 列表/平台诊断/汇总；探测失败时运行中的 task 状态保持不变 |
| NFR-004 | 兼容性：旧 Runner 无报告可注册/心跳；保留更新权限、Docker 与系统轻量隔离（native/seatbelt/bwrap）；无就绪机器可保存合法 FR-001 资产且不触发探测；Runner 版本规则一致且卫星表不存版本；能力 `microsandbox-readiness` 内聚就绪与版本 | 所有新增请求/响应字段均为可选指针或新增键；旧服务端忽略新字段（滚动升级安全）。不触碰 `ValidateSandboxAssets`、沙箱 CRUD、`runnerDefaultBlocker` 之外逻辑、更新二进制接口与 `run_sandbox.go` 隔离选择。`bootstrap` 的 `capabilities` map 可加 `"microsandbox-readiness": true`（静态布尔声明服务端支持本能力，读取不触发探测） | 旧格式注册与心跳回归测试；既有 `assets_test.go`、沙箱 native/docker 隔离测试全量通过；无就绪机器时 POST 合法沙箱资产成功并断言 mock prober/命令执行次数为 0；跨平台 OS/Arch 与 `0.13.9/0.14.0/0.14.1` 参数化单测；前端 i18n 与 runner 既有测试套件回归 |

## 需求追踪与实施约束

### 需求追踪与验证

测试落点汇总（设计约定新增文件，执行阶段以同名或就近 `_test.go` 组织）：

- Go 领域：`internal/domain/runner_microsandbox_test.go`（并回归 `internal/domain/runner_test.go`）。
- Go Runner：`internal/runner/microsandbox_test.go`（并回归 `internal/runner/daemon_test.go`、`registration_test.go`、`core_cases_test.go`）。
- Go Repo：`internal/repo/runner_microsandbox_test.go`（SQLite `OpenTest` 即可跑事务/纪元用例；MySQL 差异如 `DATETIME(6)` 由 `make test-mysql` 验证）。
- Go HTTP/Engine：`internal/httpapi/runners_microsandbox_test.go`（挂 `runnersHandlers`，测鉴权/权限/汇总/平台范围与旧 Runner 兼容）、`internal/engine/cloud_pool_test.go` 或新增同包测试验证 `MicrosandboxPoolCandidates`。
- 前端：`webtest/tests/runners-microsandbox.test.mjs`（用 `webtest/lib/load-app.mjs` 加载应用，mock `/api/runners`、`/api/runners/default`，测六档优先级、卡片插入位置、悬停/展开诊断、平台单节点切换、Q19 版本与中性未知、权限差异文案、15 秒轮询、关闭自动分配隐藏汇总、切项目丢弃迟到响应）。
- 执行命令：`GOCACHE=/tmp/agentflow-gocache go test ./internal/domain ./internal/runner ./internal/repo ./internal/httpapi ./internal/engine ./web -count=1 -timeout=4m`（全量按 `make test`）；前端 `npm --prefix webtest ci && npm --prefix webtest test`。

| 需求 ID | 设计位置 | 验证方式 | 状态 |
| --- | --- | --- | --- |
| US-001 / R3.1 / R3.4（支持判断：系统/架构、Runner 0.13.9/0.14.0/0.14.1、版本缺失/不可解析、升级后须新报告） | 「领域模型与不变量」（`RunnerVersionMicrosandbox`、`SupportMicrosandbox`、`ClassifyMicrosandboxSupport`）；「分层与代码落点」`runnerVersion` 提升与 `online_seq` 版本变化递增 | `TestSupportMicrosandbox` 表驱动断言 0.13.9→false、0.14.0/0.14.1→true、空/`"abc"`/`"0.14.0-rc1"`→false；`TestMicrosandboxPlatformSupported` 断言四种 Linux 组合 true、`darwin/arm64`/`windows/amd64` false；Repo 用例断言 `runner_version` 变化递增 `online_seq` 使旧就绪不计数 | 已覆盖 |
| US-002 / R1 / R1.1–R1.8（四条固定命令、`ready=doctorReady&&dockerReady`、版本独立不影响就绪/`checkedAt`/计数、10s 限制、不支持跳过四条命令 Q21、无法执行/超时/双失败保留两版本） | 「方案概览」Runner 探测规则；「关键决策」D5/D8/D12；「非功能需求设计」NFR-001/NFR-002 | `internal/runner/microsandbox_test.go` 注入假 `runCmd`：模拟 `Host setup is ready.` 通过（R1.1）、缺子串失败与固定 msb 指引（R1.2）、`docker info` 非零/超时失败指引（R1.3）、双通过任意版本值就绪（R1.4）、darwin/arm64 与 windows/amd64 断言四条命令调用次数均为 0（R1.5/Q21）、版本超时/空/乱码仅对应版本未知（R1.6）、命令不存在与超时判失败且另一项保留（R1.7）、双失败两版本均保留且 `message` 含两条指引（R1.8） | 已覆盖 |
| R2 / R2.1–R2.5（启动/注册/恢复立即查 + 60s、30s 心跳携带、15s 页面轮询、失败立即撤销无宽限、离线历史与重上线新纪元恢复、无手动重检、切项目丢弃迟到响应） | 「应用用例与事务边界」心跳/离线/重上线规则；「关键决策」D4/D7/D11；「分层与代码落点」前端汇总 `projectLoaded` 与轮询复用 | prober 定时器测试断言启动立即一轮、60s 后第二轮；心跳 body 断言携带同纪元快照；Repo 测试模拟离线→重上线收到版本后 `countedReady=false`、收到新纪元双通过后 `true`，全程任务状态不变；页面无重检按钮、GET 不触发子进程；webtest fake timer 断言 15s 请求间隔及项目 A 迟到响应被忽略 | 已覆盖 |
| R3 / R3.1–R3.6（常量与方法、`runner_microsandbox` 不比版本、按身份持久化、分次上报只更新对应字段、`checkedAt` 只随就绪更新、旧 Runner 缺报兼容） | 「数据库表结构」卫星表与 `runners.online_seq`；「接口与集成契约」部分更新矩阵；「应用用例与事务边界」合并事务 | Repo 事务测试按 R3.2 顺序执行故障报告→版本更新→重复心跳→旧 token/旧纪元成功报告，断言仅有效版本列变化；R3.3 先 msb 超时的就绪报告再 msb 版本补报，断言 Docker 版本/就绪/`checkedAt` 不变、msb 版本更新；R3.5 旧 Runner 无 `microsandbox` 注册/心跳返回 200；R3.6 两台同名不同 ID Runner 分别保存互不覆盖 | 已覆盖 |
| US-001 / US-002 / R4 / R4.1–R4.5 / Q19（卡片位置、在线六档严格优先级、标红失败项与两条指引、Q19 紧凑版本与未知中性、离线历史标记、悬停信息、检查更新权限/联系管理员指引、无手动重检） | 「分层与代码落点」卡片插入 DOM 位置与「卡片在线优先级映射表」；「非功能需求设计」NFR-002 脱敏 | `webtest/tests/runners-microsandbox.test.mjs` 分别断言个人/共享行在 `<small>` 后、load 前，平台行在标题后、load 前；构造重叠条件断言只显示最高优先级文案；R4.1 共享所有者与普通共享用户分别看到按钮权限提示与联系管理员文案；R4.2 展开两条指引与两个失败项标红类名；R4.3 离线历史标签与 `checkedAt`；R4.5 绿色已就绪与中性“版本未知”；DOM 无命令原始输出；全量文本/属性通过 i18n 英文检查 | 已覆盖 |
| US-003 / R5 / R5.1–R5.5 / NFR-003（自动分配开启追加汇总、关闭隐藏、范围权限、按身份去重、同名独立、满载计入、平台 0/1 不拼接、不泄露项目外节点、平台切节点同快照、全离线显示离线） | 「关键决策」D9/D10；「应用用例与事务边界」读取默认与平台汇总；「接口与集成契约」`microsandboxReady` 与 `PlatformMicrosandboxView` | HTTP/Go 测试构造：本人个人机 + 共享机 + 同名异 ID + 满载机 + 离线机 + 旧版本机 + 不支持平台机 + 无权机器，断言汇总精确匹配；平台节点 A 仅 msb 过、B 仅 Docker 过、唯一双全过节点在项目 `pool.Projects` 范围外 → `readyCount=0` 且 API 不含范围外节点任何字段（R5.1）；两节点均合格，A 离线切到 B 且 B 的 msb 版本 null 不沿用 A 的值而 `readyCount=1`（R5.2）；自动分配关闭时 DOM 无 Microsandbox 汇总但卡片行保留、平台全离线显示离线贡献 0（R5.4） | 已覆盖 |
| 移除需求（取消 KVM/运行时组件/JSON 分项、Docker 连接位置/构建/导出探测；取消 300s 宽限、手动重检与独立异常状态） | 「设计范围」Non-Goals；「关键决策」D11；状态优先级表 | 代码检索断言无 KVM/构建探测命令；注入“上次成功时间距今 301s”但最新就绪为通过的数据仍就绪、最新为失败立即撤销（验证无 300s 宽限逻辑）；卡片 DOM 不出现「重检」「异常」按钮或状态 | 已覆盖 |
| NFR-001（10s/60s/30s/15s、单飞、版本不阻塞） | 「非功能需求设计」NFR-001 行 | 慢版本/慢 doctor 注入测时与并发计数测试；前端定时器测试 | 已覆盖 |
| NFR-002（固定命令、不提权、无原始输出/内网地址/凭据泄露、按项目权限） | 「非功能需求设计」NFR-002 行；D5 | 凭据/内网地址/原始输出蜜罐样本贯穿命令输出→DB→API→日志→DOM 断言零泄露；越权与跨项目读取测试 | 已覆盖 |
| NFR-003（离线/失败/恢复/迟到/重连一致性，不中断已有任务，切项目防串扰） | 「非功能需求设计」NFR-003 行；D4/D6 | 故障恢复、重上线两段、重复/旧会话/迟到并发交错测试；运行中任务状态不变断言；前端乱序响应测试 | 已覆盖 |
| NFR-004（旧 Runner 兼容、更新权限与 Docker/native 隔离不变、无就绪机可保存 FR-001 资产且不触发探测、`runner_microsandbox` 不含版本） | 「非功能需求设计」NFR-004 行；「实施约束」 | 旧格式注册/心跳、`ValidateSandboxAssets` 与沙箱 CRUD 回归、断言保存沙箱时命令执行器调用为 0、schema 断言卫星表无 `runner_version` 列、Docker/native 隔离既有测试通过 | 已覆盖 |
| Q19 / Q21 / Q22（暂拟方案选定，保留待确认） | 「关键决策」D1/D3/D6；「未决问题」表；各对应 R 需求设计 | 对应上述 R1.5、R3.4、R4、R4.5 测试直接锁定暂拟方案行为；后续若改选备选按「未决问题」表影响列同步调整 | 已覆盖（采用暂拟方案，待确认） |

### 实施约束

以下约束直接影响后续 `plan.md` 的任务拆分与执行顺序，实现时必须遵守：

1. **仓库结构硬约束（根 `AGENTS.md`）**
   - 禁止在 `Store` 上新增领域方法；所有持久化新方法 receiver 必须是 `*RunnersRepo` 且只出现在 `internal/repo/runners.go` 或 `internal/repo/runner_microsandbox.go`（同一文件不得定义其他领域 Repo 方法）。共享底层依赖仅使用 `deps`/gorm 句柄。
   - 新 HTTP handler 方法只能挂在 `runnersHandlers` 上（放 `runners.go` 或 `internal/httpapi/runner_microsandbox.go`），在 `internal/httpapi/server.go` 中通过 `api.runners` 注册路由，严禁在 `Server` 上定义 handler 或新建独立 `microsandboxHandlers` 去管 Runner 领域之外的资源。
   - 代码内不做数据 seed、不写 `ensureMicrosandbox` 启动自愈逻辑；`repo.Open` 仍只走现有 `autoMigrateIncremental`，SQL 迁移脚本固定命名 `migrations/061_runner_microsandbox.sql`（若其他分支已占用 061 则顺延下一空闲序号并同步更新文档引用），测试默认数据只能放测试文件或 `opentest.go`（本表无需 seed）。
   - 锁顺序固定为 `runners` → `runner_microsandbox`；`RunnerHeartbeat` 改为事务实现后需检查其中调用的 `r.runnerRow(id)` 等内部 helper，确保在事务内使用 `tx` 句柄读取（或事务前只读、事务内 `lockRunner` 复核），避免在 GORM 事务中外层 `r.DB` 另开连接导致 SQLite 写锁超时或 MySQL 死锁。

2. **开发顺序依赖（供 plan.md 拆步参考）**
   - 步骤 1：Domain 常量、`parseRunnerVersion` 提取与纯函数模型 → 验证：`internal/domain` 单测全绿（含旧 `versionAtLeast` 回归）。
   - 步骤 2：模型注册、`061_runner_microsandbox.sql`、`RunnersRepo` 事务合并与心跳/注册/离线 `online_seq` 维护 → 验证：`internal/repo` 测试（SQLite + 有条件时 `make test-mysql`）通过。
   - 步骤 3：Engine 池范围查询 + HTTP 注册/心跳/专项报告/读取视图装配 → 验证：`internal/httpapi` 与 `internal/engine` 测试通过，旧 Runner 请求体回归通过。
   - 步骤 4：Runner `Client`、prober 与 `Daemon` 接线及 `runnerVersion` 升级 → 验证：`internal/runner` 测试通过（注意检查现有断言默认 `runnerVersion == 0.13.10` 的测试并同步更新为新常量）。
   - 步骤 5：前端状态行/诊断/统计/样式与 `lfT` 文案 → 验证：`webtest` 新增用例及既有 `i18n-runners.test.mjs`、`mcp-sops-runners.test.mjs`、`runner-rename.test.mjs` 等 runner 相关用例通过，Go `go test ./web`（含 `app_bundle_test.go`）通过。
   - 步骤 6：端到端联调与全量回归（`make test`）→ 独立评审、验证、代码验收后向 `dev` 发起 PR，不自动合并。

3. **兼容性与安全底线**
   - 严格沿用当前工作分支 `feature/requirement-5-20261229-1652`（基于 `dev`）在 `./LoopForge` 内开发，不切换或回退共享 `dev` 分支，不依赖任何不存在的旧版 FR-004 代码。
   - `versionAtLeast` 提取 `parseRunnerVersion` 属纯提取重构，第一步先跑现有 domain 测试证明行为不变，再叠加新分类函数。
   - 修改 `MarkOfflineRunners`/`MarkRunnerOffline`/`RunnerHeartbeat` 时必须保证旧行为列集合（`status`、`last_seen_at`、`session_expires_at` 等）原样保留，只新增 `online_seq` 维护与可选卫星合并；离线任务租约过期逻辑（`ExpireRunnerTasks`）不在本需求修改范围。
   - 前端所有新增中文文案、按钮 aria、`data-tip`、`title` 必须经 `lfT(zh, en)`，避免破坏 `webtest/tests/i18n-runners.test.mjs` 与 `i18n-english-surface.test.mjs`。
   - 分支提交信息按系统规范附 `Co-Authored-By: Claude Code <noreply@anthropic.com>`，PR 目标分支为 `dev` 并附审查说明，未经明确授权不合并。
