# FR-004-A · macOS 执行机器的 Microsandbox 就绪探测与展示 — 独立代码评审报告

- 平台工作项：`loop-forge-fr-004-macos-readiness`（需求 #7，基线 #5 / FR-004 SPEC v0.5）
- 评审节点：全栈开发LOOP-独立评审
- 评审日期：2026-12-30

## 1. 评审模式与范围

| 项 | 值 |
| --- | --- |
| 评审模式 | `delegation`（OCR CLI 选择文件与解析规则；本 Agent 逐文件分析、核验） |
| OCR CLI | `@alibaba-group/open-code-review` v1.15.6（`ocr delegate preview --format json` / `ocr delegate rule --format json`，两步使用相同范围参数）。全局前缀不可写，安装于工作区 `.agentflow/tools/ocr/`（仓库外）并经 `PATH` 调用；未使用原生 OCR 模式 |
| 仓库 | `LoopForge`（github:manzusaka/LoopForge），本地 `./LoopForge` |
| 范围模式 | range：`--from dev` → `HEAD`（`to` 默认 HEAD） |
| 基线 / merge-base | `dev` = `1c044d37f8803c61de14a44f71df1be1a1c2f2e9` |
| 目标 HEAD | `fbc73b1`（分支 `feature/requirement-7-20261230-0602`） |
| 评审提交 | `0a45b42` feat(runners): support Apple Silicon macOS Microsandbox readiness；`fbc73b1` fix(runners): address FR-004-A review findings on platform card and tests |
| 工作树 | 干净（`git status --short` 为空），范围模式不含暂存/未暂存/未跟踪改动 |
| 业务背景来源 | 任务书需求正文（R1–R3、AC-01~06、评审与合入、范围边界）；上游 `design.md`（D3/D4/D6 与前端文案契约表）、`plan.md`、`implementation.md`、`test-report.md`；`AGENTS.md` 仓库约束。精简后的业务背景已通过 `--background` 传入 OCR preview |
| 修复授权 | 无（仅评审；未修改代码、未提交、未推送） |

### 1.1 文件覆盖清单

OCR preview：`total_files = 8`，可评审 3 个，按 `default_path`（`*_test.go`）排除 5 个。

| # | 路径 | 状态 | +/- | OCR 资格 | 结论 |
| --- | --- | --- | --- | --- | --- |
| 1 | `internal/domain/runner_microsandbox.go` | modified | +22/-6 | 可评审（规则组 Go） | **reviewed** |
| 2 | `web/app/runners.js` | modified | +9/-2（stat 11 行） | 可评审（规则组 JS） | **reviewed** |
| 3 | `webtest/tests/runners-microsandbox.test.mjs` | modified | +212/-2 | 可评审（规则组 JS） | **reviewed** |
| 4 | `internal/domain/runner_microsandbox_test.go` | modified | +44/-2 | 排除 `default_path` | 不计入 OCR 覆盖；已作为补充上下文完整审阅 |
| 5 | `internal/httpapi/runners_microsandbox_e2e_test.go` | modified | +141/-0 | 排除 `default_path` | 同上 |
| 6 | `internal/httpapi/runners_microsandbox_test.go` | modified | +219/-0 | 排除 `default_path` | 同上 |
| 7 | `internal/repo/runner_microsandbox_test.go` | modified | +99/-0 | 排除 `default_path` | 同上 |
| 8 | `internal/runner/microsandbox_test.go` | modified | +251/-1 | 排除 `default_path` | 同上 |

- `total_files`：8
- `reviewed_files`：3（OCR 可评审集合全部完成）
- `skipped_files`：0
- `coverage_rate`：100%（3/3 OCR 可评审文件）；5 个 OCR 默认排除的 Go 测试文件已另行完整审阅（见 §4），但**不计入** OCR 覆盖统计
- 跳过原因：无

## 2. 评审结论

**代码评审结论：通过（APPROVE）— 未发现 Critical / High 阻断缺陷。**

**合入门禁：未满足。** 需求明确「合入前须在 Apple Silicon 真机完成 AC-01 的四条命令验证和 AC-04 的睡眠唤醒验证，记录脱敏证据」。本评审环境为 Linux x86_64，无 Apple Silicon 硬件，实现记录与测试报告亦如实声明未执行。按需求「允许先提交代码评审」，本结论仅代表代码层面可评审通过；**PR #9 在真机脱敏证据附齐并经确认前不得合入 `dev`**。

## 3. 发现（按严重级别）

### Critical
无。

### High
无。

### Medium
无。

### Low

| ID | 位置 | 类别 | 内容 | 触发条件 / 影响 | 证据 | 建议 |
| --- | --- | --- | --- | --- | --- | --- |
| L-1 | `webtest/tests/runners-microsandbox.test.mjs:464` | test | `R3.6` 用例的 `platformRunner` 夹具在顶层携带 `os: 'darwin', arch: 'arm64'`，与真实 `PlatformRunnerStatus`（顶层无 `os/arch`，仅 `microsandbox.os/arch`）不一致——这正是第二个提交在 `R3.2`/`R3` 用例中已修正的夹具偏差 | 该用例只断言就绪分支（`os/arch` 仅在 `unsupported_platform` 分支被读取），当前不产生误判；但夹具形态与真实响应不一致，后续若在就绪分支新增对 `os/arch` 的读取，测试将通过而真实页面失败 | 源码：`internal/domain/runner.go` 的 `PlatformRunnerStatus` 无 `OS/Arch`；`BuildPlatformMicrosandboxView` 仅填充 `Microsandbox.OS/Arch` | 将该夹具改为 `microsandbox: { ..., os: 'darwin', arch: 'arm64' }`，与 `R3.2` 用例保持一致（非阻断） |
| L-2 | `web/app/runners.js:414-421`（配合 `web/product-v4.css:3385`） | other（UX 密度） | `unsupported_platform` 分支的 `sub` 文案由约 20 字（「仅支持 Linux x86_64 / arm64」）增至约 40–45 字（Mac：「macOS 仅支持 Apple Silicon 原生 arm64 / aarch64 Runner；Apple Silicon 用户请安装原生 arm64 Runner」；非 Mac：支持矩阵全称），并渲染进紧凑行 `summary` 内的 `runner-msb-note`；该行 CSS 为 `display:flex; flex-wrap:wrap`，无截断 | 窄卡片上「紧凑状态行」将折行为 2 行以上。文案与 `design.md` D3 契约表（第 178–179 行）逐字一致，属已批准的设计决策，非缺陷 | `git diff` 第 414–419 行；`product-v4.css:3385` | 可选：在真机/浏览器验收 AC-01 时顺带确认三种卡片宽度下的折行可接受；如需收紧可后续将支持矩阵移入展开面板（不阻断本单） |
| L-3 | `internal/runner/microsandbox_test.go:872`、`:896-898` | test | 新增 `darwin arm64 timeout singleflight…` 子测试含基于墙钟的断言（整轮 `≤1s`、`snapshotForHeartbeat` `≤50ms`） | 极端 CPU 负载下可能偶发失败；本机 `-count=3` 稳定通过，阈值亦较宽松 | 本报告 §5 实测 | 可选：如 CI 出现偶发，可将 `≤50ms` 放宽或改为「不阻塞于版本查询通道」的结构性断言（非阻断） |

### 信息性说明（非本次变更引入，不计入发现）

- **I-1（对应测试报告 F-1）**：唤醒后 `daemon.go:623-625` 在心跳返回新 `onlineSeq` 时立即 `trigger()`，但 `runReadyRound` 的单飞信号量 `readySem` 可能仍被睡眠前启动的一轮占用（Go 的 `monotonic` 时钟在 macOS 睡眠期间不前进，10s 预算会在唤醒后继续），导致该次立即探测被丢弃、新世代探测推迟至下一个 60s tick。被丢弃/迟到的旧轮次会因 `roundSeq` 校验而丢弃，**不会显示错误的就绪状态**。根因在未改动的 #5 prober（`internal/runner/microsandbox.go`），Linux 重连同样适用。建议在 AC-04 真机验证时记录「唤醒 → 绿色已就绪」的实际时延，作为后续优化依据。
- **I-2**：`BuildPlatformMicrosandboxView` 在无候选节点时返回 `Support: "supported"`（#5 既有行为），前端据此显示「未就绪 · 尚未获得有效检测结果」；不在本单范围。
- **I-3**：`internal/runner/daemon.go:198` 在 `darwin` 且未禁用自动更新时初始化 `dockerHelperSyncDone`，属 Runner 既有 macOS 逻辑，与本单探测无关。

## 4. 逐文件评审记录

### 4.1 `internal/domain/runner_microsandbox.go`（生产，+22/-6）

- `MicrosandboxPlatformSupported`：改为 trim+小写归一化后按 `linux`（amd64/x86_64/arm64/aarch64）与 `darwin`（仅 arm64/aarch64）分支判定；Linux 范围与基线完全一致；注释明确「自检支持矩阵，非调度准入」。✔ R1
- `PlatformMicrosandboxView` 新增 `OS/Arch`（`omitempty`），仅由 `BuildPlatformMicrosandboxView` 从**单个**选中节点 `sel` 填充，与函数契约「字段不跨节点混合」一致；无 DB/迁移/能力标记变更。✔ 范围边界
- 调用方核验：`Runner.SupportMicrosandbox()`（`runner.go:214-216`）与 `ClassifyMicrosandboxSupport` 均调用同一谓词；`RunnerVersionMicrosandbox = "0.14.0"` 未改（测试 `TestRunnerSupportMicrosandboxAndClassification` 钉死该常量）；`MicrosandboxEffectiveReady` → `SupportMicrosandbox`，Mac 与 Linux 统计路径完全相同；`engine.MicrosandboxPoolCandidates`/`poolRunnerCapable` 无 OS 过滤。✔ R1「统一判断」、R3「相同规则统计」
- 无新增错误处理/并发/资源路径；`gofmt`/`go vet` 干净。

### 4.2 `web/app/runners.js`（生产，+9/-2）

- `unsupported_platform` 分支：删除 Linux 限定文案；按 `msb?.os || r?.os`（trim，小写比较 `===`）是否 `darwin` 细分两种 `sub`；`panelExtra` 改用同一 `rOS/rArch`。平台卡读取 `microsandbox.os/arch`（新字段），个人/共享卡回退 `r.os/r.arch`，与 4.1 的服务端来源对应。✔ R3「区分架构不支持」「Apple Silicon 用户安装原生 arm64 Runner」
- 已就绪分支：在 `showTipChecked` 块内以 `tone==='is-ready'` 追加 `lfT` 自检范围文案到 `tipLines`（避免 `tipLines` TDZ，实现记录已说明）。文案与需求 R3 及 `design.md` 第 184 行逐字一致。✔
- 既有 7 级优先级链、`microsandboxFixedGuides`（msb：「请在执行机器上运行 msb doctor 检查环境」；Docker：「请检查执行机器上的 Docker 服务和当前用户访问权限」）、`microsandboxRunnerUpgradeGuide`、「未就绪 · 尚未获得有效检测结果」、CSS class、DOM 插入点、15s 轮询与 `#runnerPoolStatus` 统计均未改动。✔ R3 其余各项
- 规则组 JS 检查：全部新增字符串经 `lfT` 双语；`sub`/`panelExtra` 经 `escapeHTML`；`os/arch` 来自服务端 JSON 且仅用于比较与转义输出，无 `innerHTML` 注入面；严格等号；无 `var`。✔
- 全仓库 `web/app/*.js` 已无「仅限 Linux / 仅支持 Linux / Linux only」残留。

### 4.3 `webtest/tests/runners-microsandbox.test.mjs`（测试，+212/-2）

- 旧断言 `/Linux x86_64/` 被替换为**更精确**的新文案断言，未删除或放宽任何用例；新增 6 个用例覆盖：Mac 架构不支持在个人/共享/平台三类卡的位置与文案、非 Mac 支持矩阵、已就绪绿色 + `data-tip` 范围说明 + 单项版本未知中性显示 + 蜜罐串不进 DOM、AC-02 三类失败指引与标红、7 级重叠优先级（含 `epochValid=false` 压制故障指引）、英文模式无中文残留。
- 发现 L-1（夹具形态）。其余断言与真实服务端结构一致。

### 4.4 OCR 排除的 Go 测试文件（补充审阅，不计入覆盖）

- `internal/domain/runner_microsandbox_test.go`：`darwin/arm64` 由 `false` 改为 `true` 并新增 `aarch64`/`Darwin/ARM64`/空白归一化用例；`darwin/amd64`、`x86_64`、`386`、`windows/arm64` 为 `false`；分类表新增 Mac 0.14.0/0.14.1 supported、0.13.9 outdated、空/`abc` unknown、Intel/x86_64 在 0.13.9 与 0.14.0 下均为 `unsupported_platform`（平台优先）；钉死 `RunnerVersionMicrosandbox == "0.14.0"`；新增 `TestBuildPlatformMicrosandboxViewExposesSelectedOSArch`（就绪 Linux 节点优先 → mac 选中 → 空池不伪造）。
- `internal/runner/microsandbox_test.go`：`R1.5` 跳过矩阵改为 `darwin/amd64`、`darwin/x86_64`、`windows/amd64`、`linux/386`；新增 `TestMicrosandboxDarwinArm64ProbeContract`：`darwin/arm64` 下精确执行且仅执行四条 argv（`msb doctor`、`docker info`、`msb --version`、`docker version --format {{.Server.Version}}`），无 `/dev/kvm`、无 Docker Desktop 检测；共享 ~10s 预算（`deadlines` 差值断言）；Intel/Rosetta 下 `runReadyRound`/`runVersionQuery`/`trigger`/`triggerVersions` 全部 0 次命令、0 报告、心跳快照为 nil；切换原生 arm64 后恢复探测；超时 + 单飞（`maxActive==1`、仅 1 轮 `ok`）、慢版本查询不阻塞 Docker 版本与心跳快照、跨 `onlineSeq` 迟到轮次丢弃。平台桩使用 `atomic.Value`。✔ R2 / AC-06
- `internal/repo/runner_microsandbox_test.go`：`TestRunnerMicrosandboxDarwinEpochAndOfflineHistory` 验证服务端重算 `Ready`/固定 `Message`（伪造 `Ready=true` 被纠正）、sweeper 离线保留 `checked_at` 且 `online_seq` 递增、`EffectiveReady=false`、唤醒心跳再次推进世代、旧世代报告 / 心跳夹带旧世代三元组 / 当前世代纯版本更新均不推进卫星表就绪字段（`EpochValid=false`、`CountedReady=false`，但版本仍被记录）、当前世代双通过恢复。✔ R2 睡眠/唤醒 / AC-04 服务端语义
- `internal/httpapi/runners_microsandbox_e2e_test.go`：`TestMicrosandboxMacEndToEndFailureUpgradeAndArch` 覆盖 AC-02 三类失败（`checkedAt` 严格递增以适配同世代合并规则）、修复后自动恢复计数；AC-03 `0.13.9` → `runner_outdated` 不计数 → 心跳升级 `0.14.0` 推进 `onlineSeq` → `epochValid=false` 不计数 → 新轮通过计数；AC-06 `darwin/amd64`、`x86_64` 恒 `unsupported_platform`，重注册切原生 arm64 后先不计数、本轮通过后计数。
- `internal/httpapi/runners_microsandbox_test.go`：`TestMicrosandboxCrossPlatformMixedCountingAndPoolMac` 覆盖 AC-05（1 个人 Mac + 1 共享 Linux + 平台池 2 节点 → `microsandboxReady==3`、`readyCount==1`；重复共享授权不重复计；满载仍计；Windows / Intel / Rosetta / 0.13.9 / 版本未知 / 无报告均不计；viewer 为 0；蜜罐 `message`/IP 版本串不进 API JSON）；平台池唯一 Mac 节点离线 → 0 且保留历史 → 唤醒旧报告/纯版本报告仍 0 → 新轮通过恢复 1。`TestPlatformMicrosandboxViewCarriesSelectedOSArch` 验证 `pm["os"]/pm["arch"]` 随选中节点切换。
- 未发现跳过、删除或弱化的既有断言；无 `t.Skip`。

## 5. 实际执行的核验

在本评审环境（Linux x86_64，Go 1.26.12，Node 24）对 HEAD `fbc73b1` 独立执行，未采信实现者声明：

| 命令 | 结果 |
| --- | --- |
| `ocr delegate preview --format json --from dev` / `ocr delegate rule --format json --from dev …` | 成功；mode=range，merge_base=`1c044d3`，8 文件 / 3 可评审 / 5 排除；2 个规则组（Go、JS） |
| `go vet ./internal/domain/ ./internal/runner/ ./internal/repo/ ./internal/httpapi/ ./internal/engine/` | exit 0 |
| `gofmt -l`（6 个变更 Go 文件） | 无输出 |
| `go test ./internal/domain/... ./internal/runner/... ./internal/repo/... ./internal/httpapi/... ./internal/engine/... -run Microsandbox -count=1` | 5 包全部 `ok` |
| 同上 `-count=3`（domain / runner / httpapi） | 全部 `ok`，无偶发 |
| `go test ./internal/domain/... ./internal/repo/... -count=1`（整包） | `ok`（repo 19.9s） |
| `cd webtest && npm test`（全量） | 759 tests / **758 pass / 0 fail / 1 skipped**（与基线相同的既有跳过项） |
| `node --test tests/runners-microsandbox.test.mjs tests/i18n-runners.test.mjs` | 25 / 25 pass |
| `python3 scripts/check-public.py` | `Public content check passed` |
| `git status --short`（评审后） | 空（评审未改动仓库） |

**未执行 / 限制：**
- `go test -race`：本环境无 C 编译器（实现记录同样声明），未执行；新增测试中唯一被识别的共享变量已用 `atomic.Value` 消除。
- 整仓 `go test ./...`：未完整重跑；实现记录与测试报告声明其失败项（Chromium、`git index.lock`、只读 `/var/tmp`、MySQL 准入）在基线 `1c044d3` 上完全相同，本评审未独立复现这些基线对照。
- `make test-mysql`：本环境无 MySQL DSN，未执行；`internal/repo` 测试经 `OpenTest`(SQLite) 通过。
- **AC-01 / AC-04 Apple Silicon 真机验证：未执行**（无硬件）。这是需求规定的合入前门禁，不是代码缺陷。
- 本报告中的源码观察（如 I-1 的单飞丢弃时序）基于代码阅读，未做运行时复现。

## 6. 重大行为变化（独立于缺陷列表）

1. **Apple Silicon 原生 Runner 开始执行探测并可计入就绪**：`darwin/arm64`、`darwin/aarch64` 且 Runner ≥ 0.14.0 的机器由「`unsupported_platform`、不执行任何命令、不计数」变为「执行四条探测命令、按同轮 `msb doctor` 含 `Host setup is ready` 且 `docker info` 退出 0 判就绪、计入 `microsandboxReady`」。影响 Runner 守护进程、服务端分类与统计、`#/runners` 卡片。位置：`internal/domain/runner_microsandbox.go:31-47`。
2. **平台卡 JSON 增量字段**：`GET /api/runners/default?projectId=` 的 `platformRunner.microsandbox` 新增可选只读 `os`、`arch`（有候选节点时出现，空池省略）。纯增量、向后兼容。位置：`internal/domain/runner_microsandbox.go:104-107, 269-270`。
3. **前端文案变化对所有平台生效**：`unsupported_platform` 的说明文案对 Windows / Intel Mac / `linux/386` 等全部改写；绿色「已就绪」的悬停提示对所有平台（含 Linux）新增「仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行」。位置：`web/app/runners.js:414-421, 472`。
4. **Intel Mac / Rosetta 下的 amd64 Runner** 继续显示「不支持」，但提示语从「仅支持 Linux x86_64 / arm64」改为 Apple Silicon 原生 arm64 安装指引；服务端仍跳过四条命令（Runner 本地 `platformSupported()` 门控 `runReadyRound`、`runVersionQuery`、`triggerVersions`）。

## 7. 需求 / Spec 符合性结论

| 需求条目 | 结论 | 依据 |
| --- | --- | --- |
| R1 系统/架构判断统一；macOS 仅 arm64/aarch64；Linux 范围不变；不支持系统跳过四条命令；沿用 `SupportMicrosandbox`、≥0.14.0；不升版本号、不加兼容逻辑/能力标记/DB 字段 | **符合** | 单一谓词被三处共用；`RunnerVersionMicrosandbox` 未改；无 `models.go`/`migrations`/`server.go` 变更；Runner 测试断言 0 次命令 |
| R2 复用 #5 探测/心跳/数据结构；同轮双通过才就绪；版本独立、未知不影响就绪；睡眠离线保留历史、唤醒立即探测、新结果前不沿用历史成功 | **符合**（代码与自动化层面） | `internal/runner/microsandbox.go` 未改动；repo/httpapi 测试覆盖世代隔离；真机睡眠唤醒行为待 AC-04 验证（见 I-1 时序说明） |
| R3 紧凑状态行；移除「仅限 Linux」；区分架构不支持 / 需升级 / 无有效报告 / 组件故障；msb 与 Docker 指引；Mac 原生 arm64 提示；升级提示；「未就绪 · 尚未获得有效检测结果」；绿色已就绪 + 悬停范围说明 | **符合** | 文案与需求及 `design.md` 契约表逐字一致；webtest 全量通过 |
| 统计：自动分配开启时 Mac 与 Linux 同规则；身份去重；平台池最多 1 | **符合** | 统计全部经 `MicrosandboxEffectiveReady`；AC-05 e2e 断言 3 / `readyCount==1` |
| AC-01、AC-04 真机验证 | **未执行（合入门禁）** | 环境无 Apple Silicon；实现/测试记录均如实声明 |
| AC-02、AC-03、AC-05、AC-06 | 自动化覆盖并通过 | httpapi e2e / runner / domain / jsdom |
| 范围边界：仅扩展探测/上报/展示/统计；不改其他 FR；保留 #5 交付记录 | **符合** | 生产改动仅 2 文件；`docs/spec/issue-5/*` 未改；`poolRunnerCapable`/调度/`sandbox_switch.go` 未改 |

## 8. 评审后交接

1. 代码层面无返工项；L-1~L-3 为可选改进。
2. **合入前必须完成**（需求门禁，非代码返工）：在 Apple Silicon 真机以 Runner 身份执行 AC-01 四条命令并记录脱敏退出码/布尔；完成 AC-04 睡眠→离线→唤醒→新轮通过的时间线与计数快照；建议同时记录 I-1 所述「唤醒 → 已就绪」的实际时延。
3. 证据附至 PR #9 或独立验收记录（不覆盖 `docs/spec/issue-5/*`），经需求负责人确认后方可合入 `dev`。
