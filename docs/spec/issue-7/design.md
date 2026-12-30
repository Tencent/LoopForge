# Design: FR-004-A macOS 执行机器的 Microsandbox 就绪探测与展示

## Context

需求身份：平台工作项 `loop-forge-fr-004-macos-readiness`（本地来源，无外部 ID）。权威需求为工作区 `docs/spec/requirement.md`（FR-004-A SPEC，基线为已完成的需求 #5 / FR-004 SPEC v0.5）。本设计只描述相对 #5 的增量，未涉及的探测、上报、心跳、离线、权限、展示与统计规则全部沿用 #5。开发前已核对仓库实际代码（而非仅依赖 #5 文档）：

- **仓库与分支状态**：代码仓库位于 `./LoopForge`，当前工作分支为 `feature/requirement-7-20261230-0602`，基线为 `dev`（`1c044d3`）。**#5（FR-004 v0.5）已在当前代码库中完整落地**，生产代码已包含 `microsandbox-readiness` 探测、卫星表持久化、`online_seq` 在线世代隔离、`support` 分类、紧凑状态行与自动分配统计；#5 交付记录保存在 `docs/spec/issue-5/`（本设计不修改这些文件）。
- **支持矩阵与版本门槛现状**：
  - `internal/domain/runner_microsandbox.go:28` 的 `MicrosandboxPlatformSupported(osName, arch)` 目前仅允许 `linux` + `amd64/x86_64/arm64/aarch64`（大小写与首尾空白已归一化）。
  - `internal/domain/runner.go:212-216` 定义 `RunnerVersionMicrosandbox = "0.14.0"` 与 `(Runner).SupportMicrosandbox()`（`MicrosandboxPlatformSupported(r.OS, r.Arch) && versionAtLeast(r.RunnerVersion, RunnerVersionMicrosandbox)`）。
  - `ClassifyMicrosandboxSupport(r)`（`runner_microsandbox.go:39`）输出 `unsupported_platform` / `runner_outdated` / `runner_unknown` / `supported` 四种分类，前端只消费该枚举、不自行解析 Runner 版本。
  - `internal/runner/daemon.go:1846` 的守护进程自报版本已是 `var runnerVersion = domain.RunnerVersionMicrosandbox`（即 `0.14.0`），因此**本增量无需也不允许提升 Runner 版本号**。
  - 全仓检索确认 `MicrosandboxPlatformSupported` 仅有 3 个生产调用点：`ClassifyMicrosandboxSupport`、`Runner.SupportMicrosandbox()`、Runner 本地探测器 `microsandboxProber.platformSupported()`（`internal/runner/microsandbox.go:124`，传入 `runtime.GOOS, runtime.GOARCH`）。沙箱资产校验（`sandbox_switch.go`、`assets.go`）和调度准入均**不调用**该函数，因此扩展它不会外溢到任务调度或沙箱资产领域。
- **Runner 本地探测与上报现状（`internal/runner/microsandbox.go`）**：已实现四条固定命令（`msb doctor` 退出码 0 且 stdout 含 `Host setup is ready`；`docker info` stdout/stderr 丢弃即等价 `>/dev/null 2>&1` 且退出码 0；独立 `msb --version` 与 `docker version --format '{{.Server.Version}}'`），以守护进程自身身份直接 `exec.CommandContext` 执行（无 shell、无 sudo、不提权、不自动安装/修复），不检查 `/dev/kvm`、不限定 Docker Desktop。常量已满足 `60s` 周期、`10s` 就绪共享超时、`10s` 版本超时、`10s` 上报超时；就绪双检查并发共享预算且单飞，版本查询独立信号量单飞且互不阻塞。`platformSupported()` 为 false 时跳过全部四条命令且不产生报告（`microsandbox.go:118-125, 226-228, 304-305, 337-339`）。`SetOnlineSeq` 在世代变化时清空本地 `lastReady` 快照（保留版本缓存），`runReadyRound` 在检查完成后发现 `onlineSeq` 已变化则丢弃本轮结果（`microsandbox.go:130-139, 259-265`）。
- **在线世代与离线机制现状**：
  - `runners.online_seq` 在新建注册置 1、续期注册（`RegisterRunner` renew）恒 `+1`、心跳检测到离线恢复或 `runner_version` 变化时 `+1`、sweeper 超时判离线（`MarkOfflineRunners`）与主动断连（`MarkRunnerOffline`）时 `+1`（`internal/repo/runners.go:195-217, 470-497, 575-600`）。
  - 卫星表 `runner_microsandbox` 不在离线时清除，历史诊断与 `checked_at` 保留；`mergeRunnerMicrosandboxTx` 仅在有完整三元组（`doctorReady`/`dockerReady`/`checkedAt`）时更新就绪列并推进卫星表 `online_seq`；纯版本上报只更新非空且合法的 `msb_version`/`docker_version`，**绝不推进卫星表 `online_seq`、`checked_at` 或 `ready`**（`internal/repo/runner_microsandbox.go:83-141`）。
  - 服务端 `MicrosandboxEffectiveReady`（`runner_microsandbox.go:194-202`）要求 `status == online`、`SupportMicrosandbox()`、`CheckedAt != nil`、`status.OnlineSeq == r.OnlineSeq` 且 `DoctorReady && DockerReady`。`MicrosandboxView.EpochValid` 同样要求 `checkedAt` 属于当前 `OnlineSeq`。
  - 守护进程在注册成功、心跳响应 `onlineSeq` 变化或心跳失败恢复成功（`prevSeq != response.OnlineSeq || recovered`）时立即 `p.trigger()` 触发新一轮探测（`daemon.go:445-450, 620-628`）；心跳快照仅附带与当前 `onlineSeq` 匹配的本地就绪三元组（`snapshotForHeartbeat`），否则只附带版本。注册接口服务端也只合并版本、不合并上一世代就绪（`internal/httpapi/runners.go:946-953`）。
- **服务端分类、卡片与统计现状**：
  - `BuildMicrosandboxView` 输出 `support`、`countedReady`（`canUse && MicrosandboxEffectiveReady`）、`epochValid` 及 7 个状态字段；`BuildPlatformMicrosandboxView` 在项目平台池候选（`Engine.MicrosandboxPoolCandidates` 按 `pool.serves(projectID)` 与 `poolRunnerCapable` 过滤，不限 OS）中计算 `readyCount`（任一独立合格节点则为 1，否则 0）并按「当前世代已就绪 → 在线 → ID 字典序」挑选唯一展示节点，不跨节点拼值（`runner_microsandbox.go:213-261`）。
  - `GET /api/runners` 与 `GET /api/runners/default?projectId=` 均返回装配后的 `microsandbox` 视图；`runnerDefault` 在 `projectId` 非空、项目未归档且用户为可写成员时计算 `microsandboxReady`（`microsandboxPersonalSharedReadyCount` 按 `view.ID` 去重、按 `CanUseInConversation` 过滤、满载仍计，加上平台池 `ReadyCount`），这些函数全部基于 `CountedReady`/`EffectiveReady`，**代码本身不含 Linux 判断**（`internal/httpapi/runners.go:228-334`、`runner_microsandbox.go:45-58`）。
- **前端现状（`web/app/runners.js`）**：`microsandboxCardLineHTML(r, opts)`（第 380–486 行）是个人、共享与平台卡片共用的唯一紧凑状态行渲染函数（个人/共享在头部第三行 `runners.js:663`，平台在标题与负载之间 `runners.js:495`）。现有优先级链已经与 FR-004-A 完全一致：离线 → `unsupported_platform` → `runner_outdated` → `runner_unknown` → 无有效报告（`checkedAt==null || epochValid===false`）→ 分项失败 → 绿色已就绪。
  - 全文件唯一的 Linux 专属提示在 `runners.js:414`：`sub=lfT('仅支持 Linux x86_64 / arm64','Only Linux x86_64 / arm64 supported')`（`unsupported_platform` 分支）。自动分配统计 `#runnerPoolStatus`（`runners.js:593`）现有文案 `Microsandbox 已就绪 N 台` 已无 Linux 限定字样；前端兜底计数也已按 `Set(r.id)` 去重。
  - 所有文案经 `lfT(zh, en)` 双语包装，`webtest/tests/i18n-runners.test.mjs` 校验英文模式下 `data-tip` 等属性无中文。现有 `webtest/tests/runners-microsandbox.test.mjs:120` 断言不支持提示含 `/Linux x86_64/`，需随文案更新。
- **仓库工程约束（根 `AGENTS.md`）**：领域 repo 方法只能挂在 `RunnersRepo` 上（禁止新增 `Store` 领域方法；同一文件只属于一个领域 receiver）；handler 归属 `runnersHandlers`；代码不做数据迁移/seed。本增量**无 schema 变更、无新表/新列/索引、无迁移 SQL、无新 API、无新事件**。`assets.js` / `web/i18n-en.js` 中「Microsandbox 需要开启 KVM 的 Linux 执行机器」属于沙箱资产表单文案（其他 FR），不在本增量移除范围内。
- **原型说明**：FR-004 v0.5 的 `web.zip` 原型文件不在当前工作区；本增量布局完全不变，只改状态文案与悬停说明，按 SPEC 文字映射到现有 DOM 即可，不构成阻塞。

## 设计范围与关键决策

### 设计范围

**Goals:**

- 扩展 `MicrosandboxPlatformSupported`，使 `darwin/arm64`、`darwin/aarch64` 与既有四种 Linux 架构同属适用平台；`darwin/amd64`、`darwin/x86_64`（Intel Mac 及 Apple Silicon 上 Rosetta 运行的 x86_64/amd64 Runner）、Windows 及其他系统/架构判为不支持。
- 保持 `RunnerVersionMicrosandbox = "0.14.0"` 与 `daemon.go` 自报 `runnerVersion` 不变：macOS 与 Linux 统一要求 Runner ≥ `0.14.0`，在尚未上线的 `0.14.0` 中直接补齐 Mac 探测；不增加同版本旧构建兼容逻辑、能力标记或数据库字段。Runner 本地 `platformSupported()` 与服务端分类/计数自动共用同一支持矩阵。
- 让支持的 macOS Apple Silicon 原生 Runner 以实际任务执行身份复用 #5 四条固定命令、就绪判据（同一轮 `doctorReady && dockerReady`）、独立版本查询、`60s` 探测 / `10s` 就绪超时 / `30s` 心跳与 `online_seq` 世代隔离；Mac 睡眠离线保留历史并立即退出计数，唤醒重上线立即探测，旧报告/纯版本更新/跨世代迟到结果均不能恢复就绪与计数。
- 在 `#/runners` 复用 `microsandboxCardLineHTML` 紧凑状态行与既有优先级链，移除「仅限 Linux」「仅支持 Linux x86_64 / arm64」提示；为 Mac 架构不支持提供原生 `arm64` Runner 指引；版本达标但无本次上线有效报告显示「未就绪 · 尚未获得有效检测结果」；绿色「已就绪」悬停补充「仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行」；保留分项故障指引与版本独立的「版本未知」中性显示。
- 项目 Microsandbox 就绪统计自动覆盖符合条件的 Mac 与 Linux 机器，沿用 `CanUseInConversation` 权限门控、机器身份去重、满载仍计入、平台池最多计 1 台且不跨节点拼接、关闭自动分配隐藏汇总、切换项目丢弃迟到响应等规则。
- 提供自动化测试覆盖平台矩阵、支持分类、跳过探测、卡片状态与文案优先级、统计与睡眠唤醒模拟；明确合入前 Apple Silicon 真机 AC-01 与 AC-04 的证据采集和脱敏门禁。

**Non-Goals:**

- 不提升 Runner 版本号（`0.14.0` 保持不变），不引入同版本旧构建（旧 `0.14.0`）兼容逻辑、能力标记、特性位或新数据库字段/迁移。
- 不改实际任务调度、自动分配候选选择（`autoAssignCandidates` 等）、`poolRunnerCapable` 准入条件、Microsandbox 沙箱驱动/资产校验与文案（`assets.js` 的 KVM/Linux 说明、`sandbox_switch.go`），不启动虚拟机、不拉取/构建/导出镜像。
- 不恢复或新增 `/dev/kvm` 检查、运行时组件检查、JSON 分项解析、Docker 连接位置、构建/导出探测、300 秒成功宽限或手动重检入口；不检查 Docker Desktop 品牌或限定 Docker 发行形态。
- 不使用 `sudo` 或提权、不自动安装/修复 `msb` 或 Docker、不持久化或回显原始命令输出（stderr/完整 stdout）、内部地址或凭据。
- 不修改 #5 原交付记录（`docs/spec/issue-5/*`），不改其他 FR 的规则与验收口径，不改变既有离线阈值（90 秒无心跳）与页面 15 秒轮询机制。

### 关键决策

| 决策 | 理由与取舍 | 备选方案 | 风险与应对 |
| --- | --- | --- | --- |
| D1：单点扩展 `MicrosandboxPlatformSupported`（`internal/domain/runner_microsandbox.go`），同步覆盖 `darwin` + `arm64/aarch64`，版本门槛沿用 `RunnerVersionMicrosandbox = "0.14.0"` | 该纯函数已是服务端 `ClassifyMicrosandboxSupport`、`Runner.SupportMicrosandbox()`（被 `MicrosandboxEffectiveReady` 与所有计数调用）与 Runner 本地 `microsandboxProber.platformSupported()` 的唯一共同数据源（已核实无沙箱资产或调度代码调用它）。改这一处即可同时保证 R1.7「Runner 本地与服务端判定一致」、R2 跳过规则与 R4 计数口径。Rosetta 下 Go 二进制 `runtime.GOARCH` 为 `amd64`，本机上报 `darwin/amd64`，与服务端判断一致判为不支持并跳过四条命令。 | 在 Runner 与 httpapi 各自写一份 `switch os/arch` 判断 | 两侧规则容易漂移，违反 R1.7 与 NFR-004 可维护性；且易漏改 `MicrosandboxEffectiveReady`。 | 风险：未来若有调度代码误调用 `MicrosandboxPlatformSupported` 会扩大调度范围。应对：在设计中明确该函数仅表达「环境自检支持矩阵」，并在代码注释中标注；用单测锁定沙箱调度相关函数在 Mac 就绪时不改变行为。 |
| D2：Runner 探测器、上报协议、卫星表合并与 `online_seq` 世代机制**零生产代码改动** | 逐行核对现有实现，R2.1–R2.9 的所有行为已由 #5 代码保证：四条命令与超时/单飞平台无关；`platformSupported()` 扩展后原生 `darwin/arm64` 自动放行、`darwin/amd64` 自动跳过；离线时 `MarkOfflineRunners`/`MarkRunnerOffline` 递增 `online_seq` 而保留 `runner_microsandbox` 行，历史诊断保留且 `EffectiveReady=false`；唤醒/重连/重注册产生新 `online_seq`，`SetOnlineSeq` 清空本地就绪缓存并立即 `p.trigger()`；卫星表 `online_seq` 只随完整就绪三元组推进，旧世代报告（`rep.OnlineSeq != row.OnlineSeq`）被忽略，纯版本报告不改 `online_seq`/`checked_at`/`ready`，跨世代探测中的迟到结果被 `roundSeq` 校验丢弃。 | 为 macOS 新增独立 prober 分支、唤醒事件监听或新增 `platform` 字段 | 重复实现会引入规则分叉；SPEC 明确「沿用原探测周期、心跳和数据结构」「不新增字段」。macOS 睡眠唤醒最终表现为 TCP 心跳失败/离线后恢复，现有心跳恢复与 sweeper 路径已覆盖。 | 风险：Mac 短暂睡眠未超过 90 秒离线阈值、未断 TCP 或心跳尚未失败时，服务端可能暂未标离线。应对：这属于 SPEC 明确的「Mac 睡眠导致离线后」适用边界（NFR-003 沿用既有离线规则，不改 90 秒阈值）；唤醒后一旦重注册或心跳恢复/`online_seq` 变化即立即探测。测试中注入离线/世代变化验证 R2.7–R2.9。 |
| D3：卡片渲染只在 `microsandboxCardLineHTML` 内改文案与分支提示，不调整既有 DOM 位置与状态优先级链 | 现有 7 级 `if/else if` 顺序已与 SPEC R3 的严格优先级（离线 → 系统/架构不支持 → 需升级 → 版本无法识别 → 无有效报告 → 分项失败 → 已就绪）逐条对应；个人、共享、平台三处调用共用同一函数，改一处即三处一致（R3.1、R3.9）。删除 `runners.js:414` 的 Linux 专属文案；`unsupported_platform` 内按 `r.os`（trim+小写）是否为 `darwin` 细分：macOS 给出 Apple Silicon 原生 `arm64` 指引，其他系统/架构给出「Linux + macOS Apple Silicon」支持矩阵说明；保留 `panelExtra` 的 `当前系统与架构：os / arch`。 | 为平台卡片或 Mac 另写一套渲染函数；前端自行解析 Runner 版本判断 outdated/unknown | 违反 DRY 且容易让平台卡与个人卡文案/规则不一致；前端解析版本会与 `versionAtLeast` 语义分歧。 | 风险：现有测试硬编码了 `/Linux x86_64/` 或 `darwin/arm64` 不支持断言。应对：同步更新 `webtest/tests/runners-microsandbox.test.mjs` 与 Go 矩阵测试，并新增反向断言确保任何分支（含 hover `data-tip` 与展开面板）都不含「仅限 Linux」「仅支持 Linux x86_64 / arm64」。 |
| D4：绿色「已就绪」自检范围说明仅追加到 `tipLines`（`data-tip` 悬停），保留版本独立未知显示 | R3.6 要求「悬停说明『仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行』」。在 `else`（已就绪）分支向 `tipLines` push 该 `lfT` 文案即可精确出现在悬停提示中，不挤占紧凑状态行，也不污染故障态提示。现有 `microsandboxVersionInlineHTML` 已对未知版本渲染中性「版本未知」且不触发 `microsandboxFixedGuides`，无需改动。 | 把说明拼进 `label` 或 `sub` 显示在状态行上 | 紧凑状态行会变得冗长，且状态行文案不再是精确的绿色「已就绪」。 | 风险：英文模式下 `data-tip` 残留中文导致 `i18n-runners.test.mjs` 失败。应对：所有新增字符串一律 `lfT(中文, English)` 双参数调用。 |
| D5：跨平台统计完全复用服务端 `MicrosandboxEffectiveReady` 与既有去重/平台池规则，前端计数逻辑不改 | 后端 `CountedReady`、`microsandboxPersonalSharedReadyCount`（按 `view.ID` 去重、`CanUseInConversation` 过滤）、`BuildPlatformMicrosandboxView`（候选由 `pool.serves(projectID)` 限定，任一节点独立合格则 `readyCount=1`）与 `runnerDefault` 的 `microsandboxReady` 汇总均不区分 OS；`SupportMicrosandbox()` 扩展后 Mac 自动按同一门槛（在线、架构适用、≥0.14.0、当前世代两项通过）纳入。前端 `#runnerPoolStatus` 继续用服务端 `microsandboxReady`（及既有 `Set` 去重兜底），`projectMode==='auto'` 才显示汇总，切换项目迟到响应由现有 `request`/`projectId` 校验丢弃。`poolRunnerCapable` 不动，保证平台调度准入不变。 | 在前端为 Mac 单独加一套计数或在前端拉全量节点自算平台池 | 平台池 `Label` 属内部配置且必须隔离项目外节点，前端自算会破坏权限与去重一致性（#5 D9 已确立服务端权威）。 | 风险：平台池若混入无权限/项目外节点导致误计。应对：平台池候选仍走未改动的 `MicrosandboxPoolCandidates`，补充「项目范围外 Mac 节点不计入、平台 Mac 与个人 Mac 分别按各自规则计」的测试。 |
| D6：测试以「扩展矩阵 + 保留 Linux/Windows 回归」方式更新，AC-01/AC-04 真机证据作为合入门禁而非设计阶段伪造 | #5 已有完善的 Go 单元/集成/E2E 测试与 `webtest`（jsdom）测试，其中少数断言把 `darwin/arm64` 写死为不支持（`runner_microsandbox_test.go:22,48`、`microsandbox_test.go:161`、`runners-microsandbox.test.mjs:120`）。将这些用例更新为新的支持矩阵，同时保留并扩充 `0.13.9` 升级、`0.14.0` 支持、版本未知、旧世代/纯版本不恢复、统计 3 台等断言。真机证据严格按 SPEC 脱敏格式记录。 | 跳过或删除旧断言使测试通过；用模拟测试冒充真机 AC-01/AC-04 证据 | 违反「禁止弱化测试」与合入约束（未完成真机验证不得合入）。 | 风险：评审通过后缺少 Apple Silicon 真机导致无法合入。应对：评审材料中显著标注「AC-01/AC-04 真机验证待完成」，明确合入前检查清单与脱敏证据模板。 |

### 未决问题

需求侧无待确认问题（SPEC 已列出全部已澄清决策：先评审后补真机、仅支持原生 `arm64`/`aarch64`、统一 `0.14.0` 不加兼容逻辑、保留绿色「已就绪」并加自检范围悬停）。以下为执行跟踪项，均不阻塞本设计与编码评审：

| 问题 | 影响或阻塞项 | 决策方 | 状态 |
| --- | --- | --- | --- |
| Apple Silicon 真机与可用 `msb`/Docker 环境由谁在合入前提供并执行 AC-01、AC-04 | **阻塞合入**（不阻塞编码、自动化测试与代码评审）；未产出脱敏真机证据前不得合入 `dev` | 需求负责人 / 具备 Apple Silicon 真机的项目成员或验收人 | 待安排；设计已定义验证步骤与脱敏证据格式 |
| 12 月 29 日版 `web.zip` 原型不在当前工作区 | 仅影响像素级比对；本增量不新增布局、不改 CSS，状态行插入点沿用 #5，不阻塞 | 需求负责人 / 前端开发 | 不阻塞；沿用现有紧凑状态行 DOM |

## 方案概览

整体思路是**「一个共享领域谓词扩展 + 既有世代/探测/合并机制零改动复用 + 单一卡片函数文案修正」**。生产代码改动高度收敛：核心逻辑只改 `internal/domain/runner_microsandbox.go` 的 `MicrosandboxPlatformSupported` 与 `web/app/runners.js` 的 `microsandboxCardLineHTML`，其余生产文件（探测器、daemon、repo 合并、httpapi 统计、cloud_pool）均不改逻辑，只补充针对 macOS 的测试。

关键流程：

1. **本地判定与探测**：Runner 启动、注册或心跳触发时，`microsandboxProber` 以 `runtime.GOOS, runtime.GOARCH` 调 `domain.MicrosandboxPlatformSupported`。
   - `darwin/arm64`（或 `darwin/aarch64`）→ 适用：立即发起一轮就绪检查（`msb doctor` ∥ `docker info`，共享 10s 超时）与两个独立版本查询（各自 10s 超时与单飞锁），完成后异步上报 `POST /runners/microsandbox/report` 并随 30s 心跳携带快照，之后每 60s 周期重复。
   - `darwin/amd64` 或 `darwin/x86_64`（Intel Mac 或 Rosetta x86_64 二进制）→ 不适用：`runReadyRound` 与 `runVersionQuery` 直接短路，跳过全部四条命令、不产生新报告；正常注册、心跳与既有 Docker/seatbelt 任务能力不受影响。
2. **服务端分类与世代隔离**：服务端用上报落库的 `Runner.OS`/`Runner.Arch`/`RunnerVersion` 经 `ClassifyMicrosandboxSupport` 得到 `support` 分类；用 `MicrosandboxEffectiveReady`（含 `status==online`、同 `online_seq` 的 `CheckedAt` 和 `doctorReady && dockerReady`）得出 `countedReady`/`readyCount` 与 `epochValid`。
3. **睡眠、唤醒与升级**：睡眠断连 → 90s sweeper（或主动断连）将 `runners.status` 置 `offline` 且 `online_seq+1`，卫星表历史保留 → 卡片显示灰色「离线 · 历史结果」且不计数。唤醒重新上线（重注册 renew 或离线恢复心跳）→ `online_seq` 再递增并下发 Runner → Runner 清空本地就绪缓存并立即探测；在新一轮完整就绪报告落库前，旧报告（`online_seq` 不等被拒）和纯版本报告（不推进卫星表 `online_seq`）均使 `epochValid=false`、`countedReady=false`，卡片显示「未就绪 · 尚未获得有效检测结果」。同理，`0.13.9` 升级到 `0.14.0` 重启注册即推进 `online_seq` 并更新 `runner_version`，收到本次新报告前同样不计数。
4. **展示与统计**：前端沿用 15s 前台轮询获取 `/api/runners` 与 `/api/runners/default?projectId=`，按 `support`/`epochValid`/分项布尔渲染紧凑状态行与悬停；自动分配开启时 `#runnerPoolStatus` 展示服务端返回的 `microsandboxReady`（个人 Mac + 共享 Linux + 平台池 0/1）。

```mermaid
flowchart TD
    A[Runner 探测触发: 注册 / 恢复在线立即 + 60s 周期] --> B{MicrosandboxPlatformSupported<br/>runtime.GOOS, runtime.GOARCH}
    B -->|linux amd64/x86_64/arm64/aarch64<br/>darwin arm64/aarch64| C[并发执行 msb doctor ∥ docker info<br/>共享 10s 超时, 单飞]
    B -->|darwin amd64/x86_64 Intel 或 Rosetta<br/>windows / 其他架构| S[跳过全部 4 条命令<br/>不上报新就绪报告, 不计数]
    C --> D[独立 goroutine 查询版本<br/>msb --version / docker version<br/>各自 10s 超时与单飞]
    C --> E[携带当前 onlineSeq 的就绪三元组上报<br/>POST /runners/microsandbox/report + 30s 心跳]
    D -->|仅有效版本才发送| E
    E --> F{服务端 repo 事务合并<br/>锁 runners -> runner_microsandbox}
    F -->|就绪三元组且 rep.onlineSeq == 当前 online_seq<br/>且 checkedAt 更新| G[更新 doctor_ready/docker_ready/ready/message<br/>推进卫星表 online_seq 与 checked_at]
    F -->|纯版本上报| H[只更新合法非空版本列<br/>不动 online_seq / checked_at / ready]
    F -->|旧世代 online_seq 不匹配或更旧 checkedAt| I[忽略就绪部分 no-op]
    G --> J[BuildMicrosandboxView / BuildPlatformMicrosandboxView<br/>按 support + epochValid + countedReady 输出]
    H --> J
    S --> J
    J --> K["#/runners 紧凑状态行按 7 级优先级渲染<br/>+ #runnerPoolStatus 汇总（个人/共享去重 + 平台池≤1）"]
```

## 组件与依赖

| 组件 | 职责与数据归属 | 对外能力 | 依赖 | 代码位置 |
| --- | --- | --- | --- | --- |
| Microsandbox 支持判定（domain） | 维护 OS/Arch 支持矩阵（Linux 四架构 + macOS 原生 arm64/aarch64）与 `support` 分类；拥有 `RunnerVersionMicrosandbox = "0.14.0"` 门槛判定 | `MicrosandboxPlatformSupported`、`ClassifyMicrosandboxSupport`、`Runner.SupportMicrosandbox` | `versionAtLeast` / `parseRunnerVersion` | `internal/domain/runner_microsandbox.go`、`internal/domain/runner.go`（不改） |
| Microsandbox 视图与就绪判定（domain） | 由 `Runner` + 卫星状态构建 `MicrosandboxView` / `PlatformMicrosandboxView`（`countedReady`、`epochValid`、`readyCount`），重算固定 `message`；拥有就绪有效性的唯一判定 `MicrosandboxEffectiveReady` | `BuildMicrosandboxView`、`BuildPlatformMicrosandboxView`、`MicrosandboxEffectiveReady` | `Runner.Status`、`Runner.OnlineSeq`、`SupportMicrosandbox` | `internal/domain/runner_microsandbox.go`（不改） |
| Runner 探测器 `microsandboxProber` | 在本机按 Runner 任务身份执行四条命令、缓存当前世代就绪快照与版本缓存、按 `online_seq` 丢弃跨世代结果 | 60s 周期 + 触发式探测、30s 心跳快照、异步报告回调 | `domain.MicrosandboxPlatformSupported`、`runtime.GOOS/GOARCH`、`runCmd` | `internal/runner/microsandbox.go`（不改生产逻辑） |
| Runner 守护进程接线 | 注册/心跳收发 `onlineSeq`，世代变化或恢复在线时 `SetOnlineSeq` + `trigger`；自报 `runnerVersion` | `Register`、`Heartbeat`、`ReportMicrosandbox` HTTP 客户端 | `microsandboxProber`、`Client` | `internal/runner/daemon.go`（不改，`runnerVersion` 已是 `0.14.0`）、`internal/runner/client.go`（不改） |
| `RunnersRepo` 持久化 | 唯一拥有 `runner_microsandbox` 表读写；维护 `runners.online_seq` 离线/注册/版本变更递增；事务内按世代与 `checkedAt` 合并 | `ApplyRunnerMicrosandboxReport`、`RegisterRunner`、`RunnerHeartbeat`、`MarkOfflineRunners`、`MarkRunnerOffline`、`RunnersForUser` | gorm 事务、`lockRunner`、行锁顺序 `runners → runner_microsandbox` | `internal/repo/runner_microsandbox.go`、`internal/repo/runners.go`（均不改生产逻辑） |
| `runnersHandlers` 接口与统计 | 会话鉴权接收报告；按用户权限与 `projectId` 装配卡片视图与 `microsandboxReady`；平台池状态投影 | `POST /runners/microsandbox/report`、`POST /runners/register`、`POST /runners/heartbeat`、`GET /api/runners`、`GET /api/runners/default` | `runnersHandlers.runnerSessionAuth`、`RunnersRepo`、`Engine.MicrosandboxPoolCandidates` | `internal/httpapi/runner_microsandbox.go`、`internal/httpapi/runners.go`（均不改生产逻辑） |
| 平台池候选投影 | 返回服务当前项目的云池节点（含离线节点），供平台视图挑唯一展示节点和计算 0/1 贡献；不负责 Microsandbox 准入判断 | `MicrosandboxPoolCandidates(projectID)` | `pool.serves`、`poolRunnerCapable` | `internal/engine/cloud_pool.go`（不改） |
| `#/runners` 前端状态行与统计栏 | 用单一函数渲染个人/共享/平台紧凑状态行、悬停 `data-tip` 与展开面板；自动分配栏展示就绪台数 | `microsandboxCardLineHTML`、`microsandboxFixedGuides`、`refreshRunners`（15s 轮询） | `lfT`、`msb.support`、`msb.epochValid`、`platform.microsandbox.readyCount`、`state.microsandboxReady` | `web/app/runners.js`（仅 `microsandboxCardLineHTML` 改文案/分支提示） |

## 实现方案

### DDD 建模

本增量不引入新聚合、新实体或新领域概念，完全沿用 #5 的执行机器（机器平面）模型。

#### 限界上下文与模型归属

| 上下文或组件 | 拥有的概念与数据 | 对外能力 | 依赖 |
| --- | --- | --- | --- |
| 执行机器上下文（`internal/domain` + `RunnersRepo` + `runnersHandlers`） | `Runner`（`OS`/`Arch`/`RunnerVersion`/`Status`/`OnlineSeq`）、`MicrosandboxStatus`（七字段 + 内部 `OnlineSeq`）、支持分类与就绪不变量 | `SupportMicrosandbox`、`ClassifyMicrosandboxSupport`、`MicrosandboxEffectiveReady`、视图构建、报告合并事务 | 项目成员可写权限（`CanUseInConversation` / `HasWritableMember`）由既有查询提供 |
| Runner 守护进程上下文（`internal/runner`） | 本地平台二元组（`runtime.GOOS/GOARCH`）、当前 `onlineSeq` 的就绪快照与版本缓存、单飞信号量 | 周期/即时环境探测与分次上报 | domain 的 `MicrosandboxPlatformSupported` 与 `NormalizeMicrosandboxVersion` |
| 平台池上下文（`internal/engine`） | `CloudRunnerPool` 标签与项目服务范围、`poolRunnerCapable`（未变） | 向展示层提供项目范围内候选节点列表 | `RunnersRepo.Runners()` 只读快照 |
| 沙箱资产 / 调度上下文（不在本次改动范围） | `SandboxProfile`、驱动准入、调度候选过滤 | 维持现状，不消费 Microsandbox 就绪状态 | 不依赖本上下文的新增行为 |

#### 领域模型与不变量

| 领域元素 | 类型 | 职责与关键属性 | 不变量或业务规则 |
| --- | --- | --- | --- |
| `MicrosandboxPlatformSupported(os, arch)` | 领域服务纯函数（值判定） | 归一化（trim + 小写）后判定系统/架构是否支持 Microsandbox 自检 | `linux` 仅 `{amd64, x86_64, arm64, aarch64}` 为 true；`darwin` 仅 `{arm64, aarch64}` 为 true；其余（含 `darwin/amd64`、`darwin/x86_64`、`windows/*`、`linux/386`）恒 false。纯函数、无副作用、不查库。 |
| `Runner.SupportMicrosandbox()` | 实体方法 | 判断该机器平台与 Runner 版本是否支持 Microsandbox 探测 | `MicrosandboxPlatformSupported(r.OS, r.Arch) && versionAtLeast(r.RunnerVersion, "0.14.0")`；版本缺失/不可解析/低于 `0.14.0` 均 false。与 Runner 本地跳过规则共用平台函数。 |
| `ClassifyMicrosandboxSupport(r)` | 领域服务纯函数 | 将 `(OS, Arch, RunnerVersion)` 映射为前端唯一消费的 `support` 枚举 | 优先级固定：平台不支持 → `unsupported_platform`；版本不可解析 → `runner_unknown`；版本 < `0.14.0` → `runner_outdated`；否则 `supported`。前端不得自行解析版本覆盖此枚举。 |
| `MicrosandboxStatus` / `MicrosandboxReport` | 值对象 / 上报载荷 | 7 个公开字段 `ready`、`doctorReady`、`dockerReady`、`msbVersion`、`dockerVersion`、`checkedAt`、`message`，加内部 `OnlineSeq` | 服务端重算 `ready = doctorReady && dockerReady` 与固定脱敏 `message`，忽略客户端 `message`/`ready`；就绪三字段必须同时出现；版本字段为独立可选指针，失败仅表示对应版本未更新/未知。 |
| `online_seq`（`runners` 与 `runner_microsandbox` 各存一份） | 并发栅栏（值属性） | 隔离不同在线世代的报告与展示 | 卫星表 `online_seq` **只随有效的新就绪三元组推进**；`epochValid = checkedAt != nil && runner.OnlineSeq > 0 && st.OnlineSeq == runner.OnlineSeq`。纯版本更新永不推进它。 |
| `MicrosandboxEffectiveReady(r, st)` | 领域服务纯函数 | 判定当前时刻是否可计入就绪数量 | 当且仅当 `st != nil && r.Status == online && r.SupportMicrosandbox() && st.CheckedAt != nil && st.OnlineSeq == r.OnlineSeq && st.DoctorReady && st.DockerReady` 为 true；无时间宽限期、不看满载程度。 |

#### 应用用例与事务边界

| 用例或命令 | 执行顺序 | 事务或一致性边界 | 失败与恢复 |
| --- | --- | --- | --- |
| Runner 本地一轮探测（含不支持跳过） | 检查 `platformSupported()` → false 直接返回；true 则 `readySem` 单飞占位 → 派生 10s `ctx` 并发跑 `msb doctor` 与 `docker info` → 检查 `onlineSeq == roundSeq` → 写入本地 `lastReady`（单调 `checkedAt`）→ 释放信号量后异步 `report`；同时独立 `triggerVersions` | 纯进程内内存操作，无数据库事务；上报在锁外执行（带 10s HTTP 超时） | 命令不存在/非零/超时 → 对应布尔 false；`onlineSeq` 在检查期间变化 → 丢弃整轮不缓存不上报；上报 HTTP 失败 → 仅记脱敏日志，下一次心跳/周期补发 |
| 专用报告接收与合并 | `runnerSessionAuth`（Bearer session 定机器身份）→ JSON decode → `ValidateMicrosandboxReport` → `ApplyRunnerMicrosandboxReport`：事务内 `lockRunner` → 校验 `rep.OnlineSeq == row.OnlineSeq` → `mergeRunnerMicrosandboxTx`（检查就绪三元组与 `checkedAt` 严格更新或跨世代替换；版本独立规范化更新）→ 提交 | 单库事务；行锁顺序严格 `runners` → `runner_microsandbox`；**不更新 `runners.last_seen_at` 或 `status`** | 校验失败返回 400（如部分三元组、`onlineSeq<=0`、无有效就绪且无有效版本）；`onlineSeq` 不匹配或过期 `checkedAt` 为 200 幂等 no-op；DB 错误返回 500 |
| 注册与心跳上报（含唤醒/升级重上线） | 注册：事务内写 `os/arch/runner_version/status=online` 并 `online_seq+1`（新建为 1），仅合并携带版本，响应返回 `onlineSeq`。心跳：事务内更新 `last_seen_at`/`status=online`，若此前非在线或 `version` 变化则 `online_seq+1`，仅当 `report.OnlineSeq == 新 online_seq` 时合并 → 响应返回 `onlineSeq` → Runner 比对前后 `onlineSeq` 并立即 `SetOnlineSeq` + `trigger` | 各自在 `RunnersRepo` 的 `runners` 行锁事务内完成；`online_seq` 递增与状态写入原子提交 | 心跳 401 → Runner 走既有 `reregister` 重注册；睡眠断连超过 90s → sweeper 置离线并 `online_seq+1`，历史卫星行不删 |
| 读取执行机器列表、平台视图与项目就绪数 | `GET /api/runners` / `GET /api/runners/default?projectId=`：按当前用户查询可见机器 → `runnerViewForUser` 脱敏 → `BuildMicrosandboxView` / `BuildPlatformMicrosandboxView` → `runnerDefault` 校验项目未归档且 `HasWritableMember` 后汇总 `microsandboxReady` | 只读查询（多次 SELECT），不在读取路径触发任何 Runner 探测或写库 | 无项目/非可写成员时 `microsandboxReady` 为 0；平台池不服务该项目时 `served=false` 传空候选（`NodePresent=false`、`ReadyCount=0`）；跨项目迟到响应由前端丢弃 |
| 卡片渲染与自动分配栏更新 | 15s 前台轮询返回后 → 校验 `request` 与 `projectId` 未过期 → `microsandboxCardLineHTML` 按优先级分支生成 HTML 与 `data-tip` → `projectMode==='auto'` 时写 `#runnerPoolStatus` 的 Microsandbox 汇总 | 浏览器内存 DOM 渲染 | 后端未返回 `microsandboxReady`（非数字）时前端以 `canUseInConversation && microsandbox.countedReady` 按 `Set(id)` 去重 + `platform.microsandbox.readyCount` 兜底；关闭自动分配切其他分支自然隐藏汇总 |

### 数据库表结构

**本次不新增或变更任何表、字段、约束、索引或迁移脚本**（`migrations/` 不新增 SQL，`models.go` 的 `allModels()` 不变）。以下现有结构仅作复用说明：

| 表 | 字段与类型 | 约束与索引 | 读写及关联 |
| --- | --- | --- | --- |
| `runners`（既有，不变） | `os` (string)、`arch` (string)、`runner_version` (string)、`status` (string)、`last_seen_at` (`*time.Time`)、`online_seq` (int64, default 0)、`version` 等既有列 | 主键 `id`；`online_seq` 服务端维护（`json:"-"` 不直接外露） | 注册/心跳/离线流程写 `os/arch/runner_version/status/online_seq`；卫星表逻辑通过 `lockRunner` 先锁本表行；读取分类与有效性的权威来源 |
| `runner_microsandbox`（既有，不变） | `runner_id` (string, PK)、`ready` (bool)、`doctor_ready` (bool)、`docker_ready` (bool)、`msb_version` (`*string`)、`docker_version` (`*string`)、`checked_at` (`*time.Time`)、`message` (string)、`online_seq` (int64, default 0)、`updated_at` (`time.Time`) | PK = `runner_id`；卫星表**不存 `runner_version`**；`online_seq` 列不序列化到 API（domain `json:"-"`） | 由 `RunnersRepo` 独占读写；`mergeRunnerMicrosandboxTx` 部分列 upsert；离线保留整行历史，注销机器时随既有清理逻辑删除（`runners.go:1240`） |

### 接口与集成契约

全部 HTTP 路由、鉴权方式、请求/响应 JSON 字段沿用 #5，**无新增或变更字段**（`onlineSeq` 在请求/响应中的既有语义不变，`support` 枚举取值集合不变）：

| 契约 | 调用方 → 提供方 | 输入与输出 | 错误、兼容与安全要求 | 定义或代码位置 |
| --- | --- | --- | --- | --- |
| `POST /runners/register` | Runner → `runnersHandlers` | 请求含 `os`/`arch`/`version`/`microsandbox?`；响应含 `onlineSeq`、`heartbeatInterval`(30s) 等。响应 `onlineSeq` 为本次新纪元 | 服务端仅合并请求中的合法版本字段，**不应用携带的上一纪元就绪**；注册成功 `online_seq` 递增（renew `+1`，新建 1）。`os`/`arch` 为 Runner 进程 `runtime.GOOS/GOARCH`（Rosetta 二进制即报 `darwin/amd64`） | `internal/httpapi/runners.go:880-965`、`internal/repo/runners.go:195-218` |
| `POST /runners/heartbeat` | Runner → `runnersHandlers` | 请求 `version`、`microsandbox?`（仅含当前 `onlineSeq` 的就绪三元组与已知版本）；响应含 `onlineSeq` | 离线恢复或 `version` 变化时 `online_seq+1`；`input.Microsandbox.OnlineSeq` 不等于新 `online_seq` 时跳过就绪合并。30s 默认周期不变 | `internal/httpapi/runners.go:1005-1021`、`internal/repo/runners.go:470-497` |
| `POST /runners/microsandbox/report` | Runner `microsandboxProber` → `runnersHandlers.runnerMicrosandboxReport` | 请求 `MicrosandboxReport` JSON：`{onlineSeq, doctorReady?, dockerReady?, checkedAt?, msbVersion?, dockerVersion?}`；200 返回 `{ok:true, onlineSeq, serverTime}` | `onlineSeq` 必填正整数；三元组不全返回 400；`checkedAt` 零值或超前服务端 5 分钟以上返回 400；既无完整三元组也无可识别版本返回 400。就绪部分不匹配当前纪元为 200 no-op。身份只取 Bearer session，`message`/`ready` 客户端输入被忽略 | `internal/httpapi/runner_microsandbox.go:16-41`、`internal/domain/runner_microsandbox.go:140-190` |
| `GET /api/runners?projectId=` / `mine=1` | `#/runners` 前端 → `runnersHandlers.runners` | 每台机器 `microsandbox` 视图字段：`ready`、`doctorReady`、`dockerReady`、`msbVersion`、`dockerVersion`、`checkedAt`、`message`、`support`、`countedReady`、`epochValid` | 按当前用户可见性与 `CanUseInConversation` 计算 `countedReady`；非所有者隐藏 `SharedProjectIDs`/`Labels` 等；纯读取不触发探测。`support` 仅取 `unsupported_platform`/`runner_outdated`/`runner_unknown`/`supported` | `internal/httpapi/runners.go:224-275` |
| `GET /api/runners/default?projectId=` | `#/runners` 前端 → `runnersHandlers.runnerDefault` | 返回 `platformRunner.microsandbox`（含 `readyCount`、`poolOnline`、`nodePresent`、`support`、`epochValid` 与展示节点状态字段）及顶层 `microsandboxReady`（int） | `microsandboxReady` = 当前用户可写项目中 `CanUseInConversation` 且 `countedReady` 的机器按 `ID` 去重计数 + 平台池 `readyCount`（0 或 1）。项目不存在/归档/用户不可写时为 0。不泄露项目范围外平台节点信息 | `internal/httpapi/runners.go:305-375`、`internal/httpapi/runner_microsandbox.go:45-58` |

#### 前端卡片状态与文案契约（`microsandboxCardLineHTML` 实现基准）

状态行位置不变：个人/共享卡片头部第三行、平台卡片标题与负载之间；平台卡 `opts.platform=true`、`canUpdateRunner=false`，个人卡 `canUpdateRunner=true`，共享卡 `canUpdateRunner=false`。所有文案经 `lfT` 双语包装。

| 优先级（高→低） | 判定条件（前端只消费服务端字段与 `r.os/r.arch`） | 色调 class / 状态行 label | `sub`（紧凑行说明，非 warn/ready） | 故障/操作指引 `guides`（进 hover 与展开列表） | 悬停 `data-tip` 与展开面板附加项 | 服务端 `countedReady` |
| --- | --- | --- | --- | --- | --- | --- |
| 1. 离线 | 个人/共享：`r.status==='offline'`；平台：`r.status==='offline' \|\| msb.poolOnline===false` | `is-muted` / `离线` | `历史结果` | 有历史 `checkedAt` 时沿用 #5 的 `microsandboxFixedGuides`（标明历史结果，不表示当前修复指令），无则空 | 首行标明「以下为最近历史结果，离线期间不计入就绪」；保留最近检测时间、分项通过/失败、已知版本（无检测时间时显示「尚无检测时间」） | `false` |
| 2. 系统/架构不支持（Mac） | `support==='unsupported_platform'` 且 `r.os` trim 小写为 `darwin`（即 `darwin/amd64`、`darwin/x86_64`） | `is-muted` / `不支持` | `lfT('macOS 仅支持 Apple Silicon 原生 arm64 / aarch64 Runner；Apple Silicon 用户请安装原生 arm64 Runner', 'macOS only supports native Apple Silicon arm64 / aarch64 Runners; Apple Silicon users please install the native arm64 Runner')` | `[]`（架构问题无 `msb`/Docker 修复指引） | 包含 label、`sub`；`panelExtra` 保留 `当前系统与架构：darwin/...`；**不出现 Linux 限定字样** | `false` |
| 2. 系统/架构不支持（非 Mac） | `support==='unsupported_platform'` 且 `r.os` 非 `darwin`（如 `windows/amd64`、`linux/386`） | `is-muted` / `不支持` | `lfT('支持 Linux（amd64 / x86_64 / arm64 / aarch64）与 macOS（arm64 / aarch64）', 'Supports Linux (amd64 / x86_64 / arm64 / aarch64) and macOS (arm64 / aarch64)')` | `[]` | 包含 label、`sub` 与支持矩阵；`panelExtra` 保留 `当前系统与架构：<os>/<arch>`；Windows 诊断可明确当前为 Windows 不支持 Microsandbox 自检 | `false` |
| 3. Runner 版本过低 | `support==='runner_outdated'`（`0.13.9` 等，Mac 或 Linux 同门槛） | `is-not-ready` / `未就绪 · 需 Runner ≥ 0.14.0` | 空（`label` 已完整表达） | `microsandboxRunnerUpgradeGuide(canUpdateRunner)`：有权限→「可使用卡片右上角『检查更新』升级 Runner 至 ≥ 0.14.0」；无权限/平台→「请联系机器所有者或平台管理员升级 Runner」 | `panelExtra` 显示 `当前 Runner 版本：<runnerVersion>` | `false` |
| 4. Runner 版本无法识别 | `support==='runner_unknown'`（缺失或无法解析） | `is-not-ready` / `未就绪` | `无法确认 Runner 支持能力` | 同优先级 3 的 `upgradeGuide` | 沿用 #5 的 label/sub/upgrade 提示，不误判为版本过低或架构不支持 | `false` |
| 5. 无本次上线有效报告 | 以上均不满足，且 `!msb \|\| msb.checkedAt==null \|\| msb.epochValid===false` | `is-not-ready` / `未就绪 · 尚未获得有效检测结果` | `Runner 自动周期检测中，页面自动刷新` | `[]`（不给出故障指引） | 不展示 `showTipChecked` 历史分项为当前结果；历史版本缓存若存在仍只在版本区显示，不冒充本次检测 | `false` |
| 6. 任一检查失败 | `msb.epochValid===true` 且 `!msb.doctorReady \|\| !msb.dockerReady` | `is-warn` / `未就绪` | `sub` 不进紧凑行（紧凑行显示 `partsCompact`：`msb 通过/失败`、`Docker 通过/失败`，失败项加红 `runner-msb-fail`） | `microsandboxFixedGuides(doctorReady, dockerReady)`：`doctorReady===false`→「请在执行机器上运行 msb doctor 检查环境」；`dockerReady===false`→「请检查执行机器上的 Docker 服务和当前用户访问权限」；双失败同时两条 | 最近检测时间 + 两项各自通过/失败 + 已知版本 + 对应指引；不显示原始命令输出、`msb.message` 原文或地址 | `false` |
| 7. 两项通过（已就绪） | 以上均不满足（在线、supported、epochValid、两项均 true） | `is-ready` / `已就绪`（绿色） | 空（紧凑行由 `versionSpans` 显示 `msb <ver|版本未知>` 与 `Docker <ver|版本未知>`，未知为中性 `runner-msb-unknown`） | `[]` | 最近检测时间、msb 通过、Docker 通过、版本行，并**追加一行**：`lfT('仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行', 'Only indicates environment self-check passed; does not mean task scheduling or VM execution is currently supported')` | `true`（服务端已校验权限与在线世代） |

补充说明：

- **版本独立性与未知显示**：版本仅在 `microsandboxVersionInlineHTML` 中渲染（优先级 1、6、7 显示 `versionSpans`，其余状态行不显示内联版本以保持简洁；`versionsText` 仍按现有逻辑拼入 hover 的版本行，值为已知版本或中性「版本未知」）。版本查询失败不会在报告中清除已存有效版本（#5 规则），首次/尚未取得版本时显示「版本未知」，不产生指引、不影响 label 与 `countedReady`。
- **文案清扫校验**：修改后 `microsandboxCardLineHTML` 及其调用的 helper 返回的任何字符串（label、sub、tipLines、panelExtra、guides）均不得包含「仅限 Linux」「仅支持 Linux」。自动化测试对 7 类状态、Mac/Windows/Linux 各种 `os/arch` 组合的 `summary.textContent` 与 `dataset.tip` 做正则断言。`assets.js` 中沙箱资产表单里的 KVM/Linux 说明属于其他 FR，不在断言范围内也不修改。
- **`msb.message` 处理**：后端 `BuildMicrosandboxMessage` 生成固定文案（含反引号 `` `msb doctor` ``）保持不变；前端卡片继续只用 `microsandboxFixedGuides` 渲染指引（不带反引号的纯文本 UI 文案，与 #5 一致），不直接注入 `msb.message` 到 DOM，降低泄露与格式风险。

#### 统计口径契约（R4 / AC-05）

- **个人与共享机器**：`CanUseInConversation == true`（本人拥有且项目可写，或共享到该项目且本人有项目写权限）且 `MicrosandboxEffectiveReady == true`；按 `Runner.ID`（机器身份）去重，重复授权/多条授权关系不重复计数，同名不同 `ID` 分别计数，满载（`RunningTasks` 达上限）仍计入。
- **平台池**：只对 `pool.serves(projectID)` 范围内的 `poolRunnerCapable` 节点计算 `MicrosandboxEffectiveReady`；任一节点独立合格则 `readyCount=1` 并选取该合格节点作为展示节点（排序第一优先级为 `EffectiveReady`），否则 `readyCount=0`（全离线时 `poolOnline=false`）。展示节点的诊断/版本/时间全部取自该单一节点，不跨节点拼接；不因为平台池有 2 个合格节点而计 2。
- **总示例（AC-05）**：1 台个人 Mac（原生 arm64、0.14.0、本轮通过）计 1 + 1 台共享 Linux（≥0.14.0、本轮通过且本人有写权限）计 1 + 平台池 2 个合格节点计 1 = **3 台**；Windows 节点与 Intel/Rosetta Mac 恒 0。
- **隐藏与项目切换**：`projectMode==='auto'` 才显示 ` · Microsandbox 已就绪 N 台`；关闭自动分配后 `#runnerPoolStatus` 切换分支不再显示该汇总，卡片诊断照常保留；切换项目时 `refreshRunners` 已有的 `request !== runnerRefreshRequest || projectId !== currentProject()?.id` 检查丢弃旧项目迟到响应。

### 分层与代码落点

| 层或模块 | 本次职责 | 代码位置 |
| --- | --- | --- |
| Domain — 平台矩阵 | **修改**：`MicrosandboxPlatformSupported` 在保留 Linux 四架构基础上增加 `darwin` 分支（仅 `arm64`/`aarch64`），更新函数注释说明这是环境自检支持矩阵（非任务调度准入）。`ClassifyMicrosandboxSupport`、`MicrosandboxEffectiveReady` 自动继承，无需改代码。 | `internal/domain/runner_microsandbox.go`（约第 28–37 行） |
| Domain — Runner 版本与门槛 | **不改生产代码**：`RunnerVersionMicrosandbox = "0.14.0"`、`SupportMicrosandbox()` 已存在且语义正确。 | `internal/domain/runner.go`（第 210–216 行） |
| Runner — 探测器 | **不改生产代码**：`platformSupported()` 复用 domain 函数后自动放行 `darwin/arm64` 与拦截 `darwin/amd64`；四条命令、超时、单飞、`SetOnlineSeq`、世代丢弃均已就绪。更新文件头注释（如有「Linux」限定措辞则同步为跨平台，纯注释清理）。 | `internal/runner/microsandbox.go`（仅注释按需，逻辑不动） |
| Runner — Daemon 接线 | **不改**：`runnerVersion = domain.RunnerVersionMicrosandbox` 已是 `0.14.0`；注册与心跳世代同步与立即触发逻辑不变。 | `internal/runner/daemon.go` |
| Repo — 卫星表与世代持久化 | **不改**：合并、锁顺序、`online_seq` 递增均满足 Mac 与 Linux 统一规则。补充 macOS `Runner` 用例验证离线保留/唤醒隔离。 | `internal/repo/runner_microsandbox.go`、`internal/repo/runners.go`（测试补充） |
| HTTP API — 报告/分类/统计 | **不改生产代码**：`ClassifyMicrosandboxSupport` 与 `MicrosandboxEffectiveReady` 自动覆盖 Mac；补充 httpapi 级集成测试覆盖 Mac 卡片视图、统计 3 台、权限过滤与平台池 1 台上限。 | `internal/httpapi/runner_microsandbox.go`、`internal/httpapi/runners.go`（测试补充） |
| Engine — 平台池候选 | **不改**：候选过滤与项目范围不变；补充含 Mac 池节点的候选视图测试（可放 domain/httpapi 测试中构造 `PlatformMicrosandboxView`）。 | `internal/engine/cloud_pool.go` |
| Web — `#/runners` 卡片状态行 | **修改**：`microsandboxCardLineHTML` 的 `unsupported_platform` 分支移除 Linux 专属 `sub`，按 `darwin` 与非 `darwin` 分别给新文案；`else`（已就绪）分支 `tipLines.push(...)` 追加自检范围说明。其余分支、DOM 结构、CSS class、15s 轮询与统计栏代码不动。 | `web/app/runners.js`（`microsandboxCardLineHTML`，第 380–486 行） |
| Web — i18n / CSS | **不改**：所有新文案用 `lfT(zh, en)` 内联提供英文，无需改 `web/i18n-en.js`；复用 `.is-ready`/`.is-muted`/`.is-warn`、`.runner-msb-*` 与 `.runner-tip[data-tip]` 现有样式，不改 `web/product-v4.css`。 | 仅消费现有 `lfT` 与 CSS |
| 测试 — Go 单测/集成 | 更新旧断言并新增矩阵、分类、跳过命令、上报/epoch、统计测试（详见需求追踪表）。 | `internal/domain/runner_microsandbox_test.go`、`internal/runner/microsandbox_test.go`、`internal/repo/runner_microsandbox_test.go`、`internal/httpapi/runners_microsandbox_test.go`、`internal/httpapi/runners_microsandbox_e2e_test.go` |
| 测试 — 前端 jsdom | 更新 `/Linux x86_64/` 断言；新增 Mac 架构不支持文案、跨平台矩阵文案、已就绪 `data-tip` 自检范围说明、版本未知中性显示、7 级优先级重叠用例与 `AC-05` 混合统计 DOM 用例；确保 `i18n-runners.test.mjs` 通过。 | `webtest/tests/runners-microsandbox.test.mjs`（必要时同步检查同目录其他引用 `runners.js` 的用例） |
| 文档与验收证据 | 保留 `docs/spec/issue-5/*` 原样；真机 AC-01/AC-04 脱敏证据在合入前附于 MR 描述或本需求对应验收记录（`docs/spec/` 下新增独立文件亦可，禁止覆盖 #5 文件），不在代码目录留临时脚本。 | 工作区/MR 描述或 `LoopForge/docs/spec/` 下新文件（仅验收阶段） |

### 非功能需求设计

| 需求 ID | 质量目标 | 设计响应 | 验证方式 |
| --- | --- | --- | --- |
| NFR-001（性能） | 60s 周期、10s 就绪超时、启动/注册/恢复在线立即探测、30s 心跳、15s 页面轮询；同类检查单飞；慢版本查询不阻塞就绪/心跳；无 `/dev/kvm` 或 Docker Desktop 专项 | 完全复用 #5 的 `microsandboxProber` 单飞信号量、共享 10s `cctx`、独立 `msbVerSem`/`dockerVerSem` 与 10s `versionTimeout`、daemon 心跳 `prevSeq != seq \|\| recovered` 立即 `trigger`；前端不改 15s 轮询。Mac 分支不引入任何额外命令。 | 在 `internal/runner/microsandbox_test.go` 注入慢 `runCmd`（阻塞至 ctx.Done）、慢版本命令，断言 `darwin/arm64` 下 10s 超时生效、单飞丢弃重叠触发、版本迟滞期间就绪报告与心跳快照仍及时生成；`platformSupported=false` 用例断言 `runCmd` 调用次数恒为 0。 |
| NFR-002（安全与隐私） | 以实际任务身份执行固定命令、不提权/不自动修复；不保存或回显原始输出、内部地址、凭据；按项目权限返回脱敏结果；真机证据脱敏 | `defaultMicrosandboxRunCmd` 直接 argv 执行、无 shell、stderr 丢弃、`docker info` stdout 丢弃、其余 stdout 64KiB 有界内存缓冲仅用于子串匹配且从不落盘/上报；`message` 只来自服务端固定文案 `BuildMicrosandboxMessage`；视图经 `runnerViewForUser`/`BuildMicrosandboxView` 过滤；卡片不渲染原始输出。真机证据只记布尔、退出码、版本 token、时间与状态序号。 | 注入包含内部 IP（如 `10.x.x.x`）、token 字样、主机路径的 `msb doctor` 输出与客户端伪造 `message` 字段，断言卫星表 `message`、API JSON 与页面 DOM 均不含注入串；以无权限用户请求 `GET /api/runners`/`runnerDefault` 验证不可见或 `countedReady=false`；合入评审人工核对 AC-01/AC-04 证据无主机名/用户名/路径/完整输出。 |
| NFR-003（可用性与可靠性） | 离线保留历史立即退出计数；唤醒/升级新世代通过前旧报告、旧世代结果、版本更新不恢复就绪/计数；失败立即撤销无宽限；修复自动恢复；不终止已有任务；平台池不跨节点拼接 | 沿用服务端 `online_seq` 递增（sweeper/主动断连/注册/离线恢复心跳/版本变化）+ 卫星表 `online_seq` 只随就绪推进 + `MicrosandboxEffectiveReady`/`EpochValid` 判断 + Runner `SetOnlineSeq` 清缓存与 `roundSeq` 迟到丢弃。失败三元组立即覆盖旧成功（同世代 `checkedAt` 更新），无宽限；恢复由下一轮探测自动完成。探测与既有任务执行完全解耦。 | Go repo/httpapi 测试模拟：就绪 → 离线（计数 0、历史保留）→ 新 `online_seq` 到达先注入旧世代报告和纯版本报告（`epochValid=false`、`countedReady=false`、卡片「尚未获得有效检测结果」）→ 新世代双通过报告到达（恢复计数）；另测跨世代探测返回丢弃、重复心跳幂等、双失败后单修复只更新对应分项、平台池只选单节点字段。 |
| NFR-004（兼容与可维护、可测试） | 统一 `0.14.0` 门槛，不改版本号、不加能力标记/DB 字段；Linux/Windows 行为不变；复用双语机制；无手动重检；规则单一来源 | 只改 `MicrosandboxPlatformSupported` 一处共享谓词；不碰 `daemon.go` 的 `runnerVersion` 赋值、`server.go` 的 `microsandbox-readiness` capability 常量、`models.go`/`migrations/`；Linux 分支原样保留在 `MicrosandboxPlatformSupported` 内；前端复用 `lfT` 与单一卡片函数。 | 核对 `git diff` 确认无 `migrations/`、`models.go`、`RunnerVersionMicrosandbox` 数值变更、无新增 capability；跑全量 `go test`（相关包）与 `webtest` 回归 Linux 既有用例及 i18n 用例；AC-01/AC-04 由真机验证补充。 |

## 需求追踪与实施约束

### 需求追踪与验证

| 需求 ID | 设计位置 | 验证方式 | 状态 |
| --- | --- | --- | --- |
| R1（R1.1–R1.7）扩展系统与架构判断 | D1；领域模型不变量表；`MicrosandboxPlatformSupported` 落点 | `runner_microsandbox_test.go` 矩阵单测：`darwin/arm64`+`0.14.0`/`0.14.1`、`darwin/aarch64` 判 `supported`；`darwin/amd64`、`darwin/x86_64` 判 `unsupported_platform`（即使版本 0.13.9 也优先 `unsupported_platform`）；Linux 四架构 true、`linux/386` false；`windows/amd64` false；`0.13.9`→`runner_outdated`，空串/`abc`→`runner_unknown`。`microsandbox_test.go` 断言 Rosetta `darwin/amd64` 与 Intel 跳过全部四条命令（`runCmd` 0 次调用），`darwin/arm64` 执行命令。`runnerVersion` 仍为 `0.14.0` 断言。 | 已覆盖 |
| R2（R2.1–R2.9）macOS 探测与上报复用 | D2；`MicrosandboxStatus` 不变量；应用用例表；接口契约表 | `microsandbox_test.go`：在 `platform` 桩为 `darwin/arm64` 时断言四条命令 argv 精确（`docker info` 丢弃输出、`--format` `{{.Server.Version}}` 单 token），同轮 `doctorReady && dockerReady` 判据、超时 10s、版本失败仅对应版本未知。`runner_microsandbox_test.go`（repo）+ `runners_microsandbox_e2e_test.go`：Mac `Runner` 的就绪入库、`ready` 重算、固定 `message`、纯版本不改 `checked_at`、旧 `onlineSeq` 拒绝、离线保留历史、唤醒新世代旧报告/纯版本不恢复、跨世代迟到结果丢弃。 | 已覆盖（真机部分见 AC-01/AC-04） |
| R3（R3.1–R3.9）卡片与自检范围说明 | D3、D4；前端卡片状态与文案契约表 | `webtest/tests/runners-microsandbox.test.mjs`（jsdom）：个人、共享、平台三类卡片分别断言插入位置不变（头部第三行 / 标题与负载之间）；`darwin/amd64` 与 `darwin/x86_64` 显示灰色「不支持」及原生 arm64 指引与 `darwin / ...` 诊断；所有分支 label/sub/`dataset.tip`/面板不含「仅限 Linux」「仅支持 Linux」；`0.13.9` 按权限显示升级指引；版本未知显示「未就绪 · 无法确认 Runner 支持能力」；`epochValid=false` 显示「未就绪 · 尚未获得有效检测结果」且无故障指引；已就绪绿色 `is-ready` 且 `dataset.tip` 包含精确文案「仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行」与已知/未知版本；分项双失败标红并显示两条指引；构造 7 组重叠条件断言优先级顺序；平台卡不跨节点拼值。`i18n-runners.test.mjs` 校验英文模式无中文。 | 已覆盖 |
| R4（R4.1–R4.7）跨平台项目就绪统计 | D5；统计口径契约；接口契约 `GET /api/runners/default` | `internal/httpapi/runners_microsandbox_test.go` / e2e 测试：构造 1 台个人就绪 Mac + 1 台共享就绪 Linux + 平台池 2 个合格节点（Mac/Linux 组合）→ 断言 `microsandboxReady == 3` 且平台 `readyCount == 1`；重复授权不重复计数、同名不同 ID 分别计、满载仍计；Intel/Rosetta Mac、`0.13.9`、版本未知、无有效报告、分项失败、离线、无权限、Windows 均不计；Mac 作为平台池唯一合格节点时离线/唤醒旧报告使其计 0，新轮通过后恢复 1；项目切换丢弃迟到响应与关闭自动分配隐藏汇总由前端测试断言。 | 已覆盖 |
| AC-01（真机四命令、绿色已就绪与版本独立） | 方案概览、D4、NFR-002/004；见下方真机步骤 | **合入前 Apple Silicon 真机执行**（不得以模拟替代）：以 Runner 实际运行用户身份依次运行 `msb doctor`、`docker info >/dev/null 2>&1`、`msb --version`、`docker version --format '{{.Server.Version}}'`，记录脱敏布尔与退出码（及合法版本号 token）；Runner 0.14.0 上线后两项通过显示绿色「已就绪」，悬停含自检范围说明；分别模拟一个版本查询失败（如临时 PATH 屏蔽命令桩或模拟上报缺版本）仅对应版本显示「版本未知」。证据仅保留布尔、退出码、版本号与时间顺序。 | 已覆盖（真机证据待合入前采集） |
| AC-02（msb 失败 / Docker 停止 / 无权限与恢复） | 领域不变量、卡片优先级 6、NFR-003 | 自动化模拟（命令桩分别返回 `doctor` 无 `Host setup is ready`/非零、`docker info` 非零模拟服务停止与权限拒绝）+ 真机可选补充：断言失败报告立即撤销 `countedReady` 与计数、显示对应单条或双条指引、修复后下一轮通过自动恢复。 | 已覆盖 |
| AC-03（0.13.9 升级与无报告窗口） | 领域不变量、卡片优先级 3 与 5、方案概览第 3 步 | 自动化测试：上报 `darwin/arm64` + `0.13.9` → `runner_outdated` 显示升级指引不计数；改报 `0.14.0`（重注册/心跳版本变化推进 `online_seq`）且尚无本轮报告 → 显示「未就绪 · 尚未获得有效检测结果」且不计数；收到本轮双通过报告后变绿色「已就绪」并计数 +1。 | 已覆盖 |
| AC-04（睡眠离线、唤醒旧报告/版本不恢复、新一轮恢复） | D2、NFR-003、方案概览第 3 步 | 自动化测试先行（模拟离线→新 `online_seq`→旧报告与纯版本报告→新轮通过）。**合入前 Apple Silicon 真机执行**：已就绪并计入数量的 Mac 合盖睡眠至服务端标离线（或断开 Runner 网络使其离线）→ 确认卡片离线历史标记且计数减 1 → 唤醒重连，在服务端先收到携带旧就绪的迟到请求或纯版本上报时仍不计入、显示「尚未获得有效检测结果」→ 新一轮探测两项通过后恢复绿色「已就绪」与计数。记录脱敏时间线与状态/计数变化，不记录主机名/用户名/网络地址。 | 已覆盖（真机证据待合入前采集） |
| AC-05（Mac + Linux + 平台混合计 3 台、Windows 不支持） | D5、统计口径契约 | 自动化 httpapi 与 jsdom 测试（见 R4 验证方式），断言总计 3、重复授权去重、平台池最多 1、Windows 灰「不支持」且不计。 | 已覆盖 |
| AC-06（Intel Mac / Rosetta amd64 跳过与切换原生 arm64） | D1、卡片优先级 2（Mac） | 自动化测试：`darwin/amd64` 与 `darwin/x86_64` 均判 `unsupported_platform`、prober `runCmd` 0 次调用、显示原生 arm64 指引且不计数；同一机器改以原生 `darwin/arm64` 0.14.0 重新注册（`online_seq` 递增）后先显示「尚未获得有效检测结果」不计数，本轮双通过后才就绪计数。 | 已覆盖 |
| NFR-001 / NFR-002 / NFR-003 / NFR-004 | 非功能需求设计表 | 对应表中注入慢命令、脱敏串、世代/迟到交错与 `git diff` 范围审计，具体见 NFR 表「验证方式」列。 | 已覆盖 |

#### Apple Silicon 真机验证与脱敏证据规范（合入前门禁）

1. **执行身份与版本核对**：确认测试机为 Apple Silicon，运行的是原生构建（`file` 或 `uname -m` + 确认非 Rosetta 终端启动，Runner 上报应为 `darwin/arm64`，卡片不显示架构不支持），Runner 版本为 `0.14.0`。
2. **AC-01 记录项**：四条命令各自的「是否成功启动/是否超时/退出码/判定布尔」表格（`msb doctor` 额外记录 `stdout 含 Host setup is ready = true/false`，`docker info` 记录退出码）；页面卡片紧凑行文本（`已就绪` + 版本号或 `版本未知`）与 `data-tip` 中是否包含自检范围说明的布尔核对；一次版本查询失败时的显示截图（仅裁剪卡片局部或文字记录，避免泄露桌面/终端敏感信息）。证据中禁止出现主机名、本机用户名、home 路径、`msb doctor` 完整输出、内网 IP 或任何 token/凭据。
3. **AC-04 记录项**：仅记录时间戳（相对秒或 HH:MM:SS）、事件（就绪计入 N 台 → 睡眠/断连离线 N-1 台且卡片显示「离线 · 历史结果」→ 唤醒重连收到旧/纯版本信息仍 N-1 台且显示「尚未获得有效检测结果」→ 新一轮通过后恢复 N 台与「已就绪」）与对应计数快照。
4. **合入把关**：代码评审可在上述自动化测试通过后先行；MR 合入 `dev` 前，评审人/验收负责人必须确认上述 AC-01 与 AC-04 脱敏证据已附在 MR 描述（或明确的验收记录中）。未附证据时合并动作必须保持阻塞。

### 实施约束

1. **改动爆炸半径约束（给 `plan.md` 拆分）**：
   - 生产代码预计**只需修改 2 个文件**：`LoopForge/internal/domain/runner_microsandbox.go`（`MicrosandboxPlatformSupported`）与 `LoopForge/web/app/runners.js`（`microsandboxCardLineHTML`）。其余文件原则上只改测试或纯注释。若实施中发现某个预期「自动继承」的位置未生效，应先排查是否偏离了共用谓词，而不是新增第二套判断或加兼容开关。
   - 实施顺序建议：① 改 `MicrosandboxPlatformSupported` 并同步更新 `internal/domain` 与 `internal/runner` 测试 → ② 补 `internal/repo`、`internal/httpapi` 的 Mac 世代/统计测试并跑通 → ③ 改 `web/app/runners.js` 并同步更新 `webtest` 测试与 i18n 检查 → ④ 提交代码评审（附自动化结果与「AC-01/AC-04 真机验证待完成」声明）→ ⑤ 合入前完成真机验证并附脱敏证据。
2. **严格禁止项**：
   - 禁止修改 `RunnerVersionMicrosandbox` 值（保持 `"0.14.0"`）或 `daemon.go` 的 `runnerVersion` 变量值；禁止在 `server.go` capabilities、注册载荷或数据库中新增能力标记/字段；禁止新增 `migrations/*.sql` 或修改 `internal/repo/models.go`。
   - 禁止在 `Store` 上新增领域方法、在其他领域 handler 上挂方法，或为其他领域定义 repo 方法（遵守根 `AGENTS.md`）；本次无需新增任何 repo 方法或 handler，直接复用 `RunnersRepo` 与 `runnersHandlers`。
   - 禁止给 prober 增加 `/dev/kvm`、`sudo`、Docker Desktop 检测、shell 拼接执行（必须保持 `exec.CommandContext(ctx, name, args...)` 直传 argv）；禁止把原始 stdout/stderr 写入日志、`message`、报告或持久化。
   - 禁止改动 `internal/engine` 的任务调度与 `poolRunnerCapable`、禁止改动 `sandbox_switch.go`/`assets.js` 的沙箱资产规则与文案、禁止修改 `docs/spec/issue-5/` 下任何文件。
   - 禁止用删除/跳过测试或放宽断言的方式让旧测试通过：涉及旧预期变化的用例（`darwin/arm64` 支持、Linux 提示移除）应改写为新的精确预期，其余 #5 断言保持强度。
3. **验证命令（使用仓库既有命令）**：
   - Go 相关包：`cd LoopForge && go test ./internal/domain/... ./internal/runner/... ./internal/repo/... ./internal/httpapi/... ./internal/engine/... -count=1`（提交前可按根 `Makefile` 执行 `make test` 或完整 `go test ./...`；涉及 MySQL 的 repo 测试按 `make test-mysql` 环境约束说明，本地无法起 MySQL 时在报告中如实写明运行范围）。
   - 前端测试：`cd LoopForge/webtest && npm test`（若未安装依赖，先按 `Makefile` 方式 `npm ci --include=dev --no-audit --no-fund`；必须包含 `runners-microsandbox.test.mjs` 与 `i18n-runners.test.mjs`）。
4. **工作区与提交约束**：代码改动只写入 `./LoopForge` 目录（分支 `feature/requirement-7-20261230-0602`，MR 目标分支 `dev`）；本设计文档位于工作区根 `docs/spec/design.md`，不放进 `LoopForge` 子目录。所有新增 UI 字符串必须 `lfT` 双语，确保英文模式 `data-tip` 与面板无中文残留。
