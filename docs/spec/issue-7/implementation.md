# Implementation Record

## implement

- review fixed point: `1c044d37f8803c61de14a44f71df1be1a1c2f2e9`（实现前分支 `feature/requirement-7-20261230-0602` 的 `HEAD`）
- commit:
  - `0a45b42f6d2019e687069da1f45bef6b8e64eb83` `feat(runners): support Apple Silicon macOS Microsandbox readiness`
  - `fbc73b1f74cb861cab1d73268b88520a8969c8ba` `fix(runners): address FR-004-A review findings on platform card and tests`（双轴审查后修复提交，最终 HEAD）
- code-review: **双轴并行审查（Standards / Spec 子代理各一次）完成，发现的 2 项 important 问题均已按 TDD 修复并验证通过**（另将测试中相同 `checkedAt` 导致同世代合并偶发失败的测试缺陷一并根因修复）；审查只跑一轮，修复后完整前端套件与 Microsandbox Go 套件回归通过。
- 代码评审 PR：**https://github.com/manzusaka/LoopForge/pull/9**（`base=dev`，`head=feature/requirement-7-20261230-0602`，已推送，**未合入**）。
  - PR 标题与正文顶部显著声明：**AC-01 与 AC-04 的 Apple Silicon 真机验证尚未完成，未完成前禁止合入 `dev`**。
- 工作区产物：`docs/spec/plan.md` 已勾选实际完成的任务 1.1–5.3；`5.4`、`5.5`、`5.6`（Apple Silicon 真机门禁与证据确认）保持未勾选。本报告同时交付于工作区根 `docs/spec/implementation.md` 与 `implementation.md`（内容一致）。

### 实现范围复述与边界

按已确认的 `requirement.md`、`design.md` 与 `plan.md` 实现 FR-004-A 增量：
- 生产逻辑仅改 2 个文件：`internal/domain/runner_microsandbox.go`（支持矩阵 `MicrosandboxPlatformSupported` 增加 `darwin` 原生 `arm64/aarch64`，并在审查修复中为平台视图补充选中节点 `os`/`arch` 字段）与 `web/app/runners.js`（`microsandboxCardLineHTML` 文案与提示）。其余改动全部为测试文件。
- 复用 #5 全部既有探测、上报、心跳、`online_seq` 世代隔离、持久化、权限过滤与统计机制；未改 `RunnerVersionMicrosandbox = "0.14.0"`、`daemon.go` 的 `runnerVersion`、`SupportMicrosandbox()`、`ClassifyMicrosandboxSupport` 逻辑、`models.go`、`migrations/`、`server.go` capabilities、`poolRunnerCapable`、调度逻辑、`sandbox_switch.go`、`assets.js`、CSS、`i18n-en.js`、`docs/spec/issue-5/*`。`internal/runner/microsandbox.go` 注释无 Linux 限定措辞，未做改动。
- AC-01 与 AC-04 的 Apple Silicon 真机验证属于**合入前硬件门禁**，本节点运行在 Linux x86_64 容器（无 Apple Silicon 真机），**未执行也不伪造任何真机证据**；所有真机条目均明确标记为待办阻塞项。

### 迭代过程

- **任务 1（R1 平台矩阵与分类）**：将 `darwin/arm64` 原不支持断言改为精确预期，补充 `darwin/aarch64`、`Darwin/ARM64` 归一化、`darwin/amd64`/`x86_64` 优先 `unsupported_platform`（含 `0.13.9`）、`darwin/arm64` 在 `0.13.9` 判 `runner_outdated`、空串/`abc` 判 `runner_unknown`、`RunnerVersionMicrosandbox=="0.14.0"` 断言。
  - RED：`go test ./internal/domain/... -run 'TestMicrosandboxPlatformSupported|TestRunnerSupportMicrosandboxAndClassification' -count=1` → 稳定失败（`MicrosandboxPlatformSupported("darwin","arm64")=false want true`、Mac arm64 分类为 `unsupported_platform` 而非 `supported`/`runner_outdated`/`runner_unknown` 共 9 条断言失败）。
  - GREEN：在 `MicrosandboxPlatformSupported` 中 trim+小写归一化后按 `linux`/`darwin` 分支判定（含注释说明其为自检支持矩阵而非调度准入），重跑 `go test ./internal/domain/... -count=1` → `ok agentflow/internal/domain 0.068s`。
- **任务 2（R2 与 AC-06 Runner 探测器测试）**：更新 `R1.5` 跳过列表为 `darwin/amd64`、`darwin/x86_64`、`windows/amd64`、`linux/386`；新增 `TestMicrosandboxDarwinArm64ProbeContract`，覆盖 `darwin/arm64` 精确四条 argv（无 `/dev/kvm`、无 Docker Desktop 命令、无多余命令）、共享 10s 超时预算、`darwin/aarch64` 适用、Intel/Rosetta 0 次 `runCmd` 且无报告/无快照、切原生 arm64 后恢复探测、慢命令超时与单飞、慢版本查询不阻塞 Docker 版本与心跳快照、跨 `onlineSeq` 迟到轮次丢弃。`internal/runner/microsandbox.go` 生产逻辑未改（自动继承领域谓词）。
  - 验证：`go test -race` 因容器无 `gcc` 不可用（如实记录），普通测试及 `-count=3` 重跑全部通过（见测试情况表）；后按审查意见用 `atomic.Value` 消除测试闭包竞争。
- **任务 3.1（R2.7–R2.9 服务端卫星表与世代隔离）**：新增 `TestRunnerMicrosandboxDarwinEpochAndOfflineHistory`（OpenTest SQLite），验证 `ready` 服务端重算与固定 `message`（伪造 `Ready=true` 被纠正）、sweeper 离线保留历史 `checked_at` 且 `online_seq` 递增、唤醒心跳再次推进 `online_seq`、旧世代报告与心跳携带的旧世代三元组不合并、纯版本更新只更新版本不推进卫星表 `online_seq`/`checkedAt`（`EpochValid=false`、`CountedReady=false`），当前世代双通过报告恢复就绪。
  - 验证：`go test ./internal/repo/... -run 'Microsandbox' -count=1` → `ok agentflow/internal/repo 2.143s`（服务端生产逻辑 #5 已就绪，属既有不变量在新平台上的特征化/集成验证）。
- **任务 3.2–3.3（AC-02/03/05/06 httpapi 端到端与统计）**：新增 `TestMicrosandboxMacEndToEndFailureUpgradeAndArch` 与 `TestMicrosandboxCrossPlatformMixedCountingAndPoolMac`。
  - 覆盖 msb 失败、Docker 服务停止/无访问权限（`docker info` 失败均走 `dockerReady=false`）、双失败的固定指引与立即退出计数及修复自动恢复（AC-02）；`0.13.9` `runner_outdated` 不计数，心跳升级 `0.14.0` 后新 `online_seq` 下 `epochValid=false` 且不计数，新轮通过后恢复（AC-03）；`darwin/amd64`/`darwin/x86_64`（含 `0.13.9`）恒 `unsupported_platform` 不计数，重注册切原生 `arm64` 后需本轮报告才计数（AC-06）；个人就绪 Mac + 共享就绪 Linux（重复共享授权去重、满载任务仍计）+ 平台池 2 个合格节点 → `microsandboxReady==3` 且平台 `readyCount==1`、Windows/旧版本/未知版本/无报告/Intel/Rosetta 均不计、viewer 只读成员 `microsandboxReady==0`、唯一合格 Mac 平台节点离线/唤醒旧报告与版本更新计 0、新轮通过恢复 1、蜜罐串不进入 API JSON。
  - 迭代中自纠两处测试编写错误（非生产缺陷）：共享者 `u2` 需为项目成员才能 `SetRunnerSharedProjects`；`no-report-mac` 初版误调了通用 pass 上报 helper 导致变成有报告机器，已改为只注册+心跳无报告。修复后通过。
- **任务 4（R3 前端文案与 jsdom 测试）**：更新 `/Linux x86_64/` 旧断言为新跨平台支持矩阵精确文案；新增/加强 Mac 架构不支持个人/共享/平台三类卡位置与文案、`Apple Silicon 原生 arm64` 指引与 `当前系统与架构` 面板、绿色「已就绪」与 `data-tip` 自检范围说明、版本独立未知（仅未知项显示中性「版本未知」）、msb/Docker 分项失败指引与标红 span 校验、7 级严格优先级重叠 7+ 组用例、英文模式 `data-tip`/面板无中文、全分支不含「仅限 Linux」「仅支持 Linux」断言。
  - RED：未改 `runners.js` 前运行 `node --test tests/runners-microsandbox.test.mjs` → **10 pass / 6 fail**（`R4.4`、Mac 不支持三类卡、非 Mac 支持矩阵、已就绪 scope note、优先级、英文模式全部因新文案未实现而失败）。
  - GREEN：修改 `web/app/runners.js` 后运行 `runners-microsandbox`、`i18n-runners`、`mcp-sops-runners` → **36 pass / 0 fail**；随后全量 `npm test` → **759 tests / 758 pass / 0 fail / 1 skipped（既有跳过）**。
  - 实现细节说明：`tipLines` 声明在 `if/else` 之后，若直接在 `else` 分支内 push 会触发 TDZ `ReferenceError`，故在 `if(showTipChecked)` 块内以 `if(tone==='is-ready')` 追加该 `lfT` 文案，既进入 `data-tip` 悬停又避免 TDZ。
- **任务 5 与双轴审查修复（见下节对抗式审核结果）**：对审查发现执行 RED（新增 domain 测试编译失败、2 个真实结构平台卡 jsdom 用例失败、httpapi `pm["os"]` 为 nil 失败）→ 最小修复后 GREEN（domain/runner/httpapi/jsdom 定向全过，httpapi 相关用例 `-count=5` 连过，Microsandbox 全量 `-count=3` 连过），修复后再次完整跑通 `npm test`（758 pass / 0 fail / 1 skipped）。

### 对抗式代码审核结果（含双轴审查与自审）

审核方式：由两个独立并行子代理分别执行 **Standards 轴**（对照 `AGENTS.md`、`CONTRIBUTING.md`、`design.md` 与 Fowler 坏味道基线）和 **Spec 轴**（对照 `requirement.md` 全部 R1–R4 场景、NFR-001~004、AC-01~AC-06 做对抗检查），并结合本地对抗性自验（基线对照复现、蜜罐注入、重叠优先级、真实接口载荷比对）。

#### 发现并已修复的问题

1. **[important · Spec 轴发现] 平台卡片无法命中 Mac 原生指引且丢失系统架构信息（R3.2 / R3.9 / AC-06）**
   - 证据：服务端 `PlatformRunnerStatus`（`internal/domain/runner.go:42`）顶层没有 `os`/`arch`，`PlatformMicrosandboxView` 原先也没有；初版前端仅判断 `r?.os==='darwin'`，而初版测试给 `platformRunner` 伪造了顶层 `os:'darwin'`，掩盖了真实响应下的缺陷——真实平台卡会落入非 Mac 的通用矩阵文案并显示 `? / ?`，与个人/共享卡不一致。
   - 修复（RED→GREEN）：在 `PlatformMicrosandboxView` 增加 `os,omitempty`/`arch,omitempty`，由 `BuildPlatformMicrosandboxView` 从唯一选中的展示节点 `sel.OS/sel.Arch` 填充（不跨节点拼接、无 DB/迁移/能力标记变更，仍只改 `internal/domain/runner_microsandbox.go` 这一生产文件）；前端优先读取 `msb.os/msb.arch`（平台视图字段），回退 `r.os/r.arch`（个人/共享字段）。测试改用与真实服务端一致的结构（顶层无 `os/arch`，`microsandbox` 携带），并补充 httpapi `pm["os"]/pm["arch"]` 随选中节点切换的断言。
   - 接口影响：`platformRunner.microsandbox` JSON 增加两个只读字符串字段（有候选节点时出现，空池省略），属纯增量、向后兼容；已在 PR 描述中明确说明。
2. **[important · Standards 轴发现] Runner 测试平台闭包数据竞争隐患**
   - 证据：`internal/runner/microsandbox_test.go` 中 `platOS/platArch` 普通字符串变量被主协程改写、被 `p.trigger()` 派生的异步 goroutine 读取，`-race` 下存在竞争风险。
   - 修复：改用 `atomic.Value` 存储 `[2]string` 平台二元组，彻底消除共享可变变量。本容器无 `gcc`（`-race` 要求 cgo），已尝试并如实记录 `cgo: C compiler "gcc" not found`，改用 `atomic.Value` 从机制上消除竞争源。
3. **[测试自身缺陷 · 自审/审查联合定位] httpapi 失败场景循环共用同一 `checkedAt` 导致偶发失败**
   - 证据：Spec 审查子代理定向测试时观察到一次 `httpapi` 测试 FAIL、后续复跑未复现。排查 `internal/repo/runner_microsandbox.go:99` 发现**同一 `online_seq` 内仅严格更新 `checkedAt`（`rep.CheckedAt.After(*existing.CheckedAt)`）才覆盖卫星表**，而初版测试 3 次失败报告都传 `now.Add(-time.Second)`（相同时间戳）。
   - 修复：改为 `now.Add(time.Duration(i)*time.Second - time.Minute)` 严格递增时间戳（恢复报告 `now` 亦严格晚于前序），修复后用 `-count=5` 与 `-count=3` 全套件连跑确认稳定。

#### 审查中评估但未采纳/保留判断的建议（记录理由）

- Standards 轴 nit（Duplicated Code）：新 `darwin/arm64` 超时/单飞/慢版本/跨世代子测试与既有 Linux 平台测试结构相似，但这是 `plan.md` 2.2 明确要求的 Mac 分支行为验证，仅第 2 处相似（Rule of Three 未达），保留独立可读的场景测试，不过度抽取测试框架。
- Standards 轴 nit（平台矩阵前端文案与 domain 耦合、英文措辞生硬）：前端仅消费服务端 `support` 枚举并负责双语显示，文案与 #5 既有模式一致；英文文案采用 `design.md` 契约表给定的精确字符串，未擅改。
- 生产改动爆炸半径核对：审查后 `git diff --name-only 1c044d3..HEAD` 仍为 2 个生产文件（`internal/domain/runner_microsandbox.go`、`web/app/runners.js`）+ 6 个测试文件，未扩散。

#### 逐项对抗核查结论（需求对照）

- **R1 / R1.7 一致性**：Runner 本地 `platformSupported()`、服务端 `ClassifyMicrosandboxSupport` 与 `Runner.SupportMicrosandbox()` 共用唯一 `MicrosandboxPlatformSupported`。`darwin/arm64`/`aarch64` 适用且门槛 `0.14.0`（`0.13.9` → `runner_outdated`，版本缺失/`abc` → `runner_unknown`）；`darwin/amd64`/`x86_64` 平台优先判 `unsupported_platform`；Linux 四架构不变，`linux/386`、`windows/amd64`、`freebsd` 等不支持；无版本号提升、能力标记或 DB 字段。
- **R2 / NFR-001**：`darwin/arm64` 桩下精确执行 `msb doctor`、`docker info`、`msb --version`、`docker version --format '{{.Server.Version}}'`（4 条，无第 5 条命令）；`msb doctor` 须退出 0 且含 `Host setup is ready`，与 `docker info` 退出 0 同轮双通过才就绪；共享 10s 预算、60s 周期、单飞、版本独立超时/单飞不阻塞心跳快照均复用并通过断言；无 `/dev/kvm` 或 Docker Desktop 检测、无 sudo/shell 拼接。
- **R2.7–R2.9 / NFR-003 世代与离线**：离线保留历史 `checkedAt` 且立即退出计数；唤醒/升级进入新 `online_seq` 后，旧 `onlineSeq` 报告、心跳夹带旧世代三元组、同世代纯版本更新均不推进卫星表就绪字段与 `online_seq`、`epochValid` 保持 false；跨 `onlineSeq` 中途完成的本地探测轮次被 `roundSeq` 丢弃不上报。
- **R3 / NFR-002 展示与脱敏**：严格优先级（离线 → 不支持 → 需升级 → 版本未知 → 无有效报告 → 分项失败 → 已就绪）经重叠条件测试；无有效报告状态不展示故障指引与红色失败项；已就绪 `data-tip` 含精确自检范围说明；`msb.message`、蜜罐 IP/token 不进入 DOM/tip/存储消息；英文模式 `data-tip` 与面板无中文；全状态 `textContent` 与 `dataset.tip` 无「仅限 Linux」「仅支持 Linux」。
- **R4 统计**：个人/共享按 `Runner.ID` 去重、同名不同 ID 分别计、重复授权不重复计、满载仍计；平台池最多计 1（2 个合格节点 `readyCount=1`），不跨节点拼接（仅选中单节点字段）；`microsandboxReady` 按 `CanUseInConversation` 与可写项目成员过滤（viewer 为 0）；仅 `projectMode==='auto'` 显示汇总、切换项目丢弃迟到响应由既有 jsdom 测试验证通过。
- **安全/公共检查**：`python3 scripts/check-public.py` 通过（exit 0）；`scripts/scan-secrets.sh`（gitleaks 8.30.1）exit 1，仅命中 1 处**既有文件** `docs/spec/issue-5/test-report.md:134`（generic-api-key），本次新增/修改文件 **0 命中**，未修改 #5 交付记录以规避告警。

### AC 验收状态矩阵（严格区分自动化模拟与真机证据）

| 验收项 | 状态 | 证据与限制 |
| --- | --- | --- |
| AC-01（真机四条命令 + 绿色已就绪 + 悬停范围说明 + 单版本未知） | **部分完成：自动化已覆盖；Apple Silicon 真机验证未执行（阻塞合入）** | 自动化验证四条 argv、同轮双通过、绿色 `is-ready`「已就绪」、`data-tip` 含自检范围说明、单项版本失败仅对应项「版本未知」。**真机四命令退出码/成功布尔与真机卡片截图未采集，本环境无 Apple Silicon 硬件，绝不伪造**。合入前必须在 Apple Silicon 真机补测并附脱敏证据。 |
| AC-02（msb 失败 / Docker 停止 / 无权限 + 修复恢复） | 自动化通过（模拟/集成） | prober 命令桩 + httpapi 端到端注入三类失败报告，验证 `countedReady=false`、对应固定指引与修复后自动恢复；jsdom 验证对应标红与单/双指引。 |
| AC-03（0.13.9 升级指引 → 升 0.14.0 本轮报告前未就绪 → 通过后恢复） | 自动化通过 | domain 分类、httpapi `0.13.9` → 心跳升 `0.14.0` 推进 `online_seq` → `epochValid=false` 不计数 → 新轮通过恢复计数；jsdom 优先级覆盖。 |
| AC-04（睡眠离线退出计数 → 唤醒旧报告/版本更新不恢复 → 新一轮恢复） | **部分完成：服务端与模拟逻辑自动化通过；真机睡眠唤醒未执行（阻塞合入）** | repo/httpapi/jsdom 模拟离线（`MarkOfflineRunners`/`MarkRunnerOffline`）→ 唤醒心跳新 `online_seq` → 旧报告与纯版本报告仍 `countedReady=false` → 新轮通过恢复。**真机合盖睡眠/断网至唤醒的实测时间线与计数快照未采集，合入前必须补测并脱敏记录**。 |
| AC-05（个人 Mac + 共享 Linux + 2 平台节点 = 3，去重，Windows 不支持） | 自动化通过 | httpapi 断言 `microsandboxReady==3` 且 `readyCount==1`，重复授权去重、满载仍计、viewer 计 0；Windows `unsupported_platform` 不计数。 |
| AC-06（Intel/Rosetta 跳过四命令且不计数，切原生 arm64 按版本/本轮探测判断） | 自动化通过 | Runner `darwin/amd64`/`x86_64` `runCmd` 0 次、0 报告；httpapi `unsupported_platform` 不计数，重注册原生 `arm64` 后先不计数、本轮通过后计数。 |

### 代码变更

| 模块 | 类型 | 文件 | 变更摘要 |
| --- | --- | --- | --- |
| Domain — Microsandbox 支持矩阵与平台视图 | 修改（生产） | `LoopForge/internal/domain/runner_microsandbox.go` | `MicrosandboxPlatformSupported` 支持 `darwin` 原生 `arm64/aarch64`（保留 Linux 四架构并加注释）；`PlatformMicrosandboxView` 增加 `omitempty` 的 `OS/Arch` 并由选中展示节点填充 |
| Web — `#/runners` 卡片紧凑状态行 | 修改（生产） | `LoopForge/web/app/runners.js` | `unsupported_platform` 移除「仅支持 Linux x86_64 / arm64」，按归一化 `msb?.os || r?.os` 是否 `darwin` 输出 Mac 原生 arm64 指引或跨平台矩阵，`panelExtra` 显示对应系统与架构；`tone==='is-ready'` 时 `tipLines` 追加自检范围 `lfT` 文案 |
| 测试 — domain | 修改 | `LoopForge/internal/domain/runner_microsandbox_test.go` | 更新 `darwin/arm64` 预期，补矩阵/版本优先级/`0.14.0` 常量与平台视图选中节点 `OS/Arch` 测试 |
| 测试 — runner prober | 修改 | `LoopForge/internal/runner/microsandbox_test.go` | 更新 `R1.5` 跳过矩阵，新增 `TestMicrosandboxDarwinArm64ProbeContract`（四命令 argv、预算/单飞/慢版本独立/世代丢弃/切换原生 arm64，`atomic.Value` 消除竞争） |
| 测试 — repo 卫星表 | 修改 | `LoopForge/internal/repo/runner_microsandbox_test.go` | 新增 `TestRunnerMicrosandboxDarwinEpochAndOfflineHistory`（离线保留、唤醒旧报告/纯版本不推进卫星 epoch） |
| 测试 — httpapi 端到端 | 修改 | `LoopForge/internal/httpapi/runners_microsandbox_e2e_test.go` | 新增 `TestMicrosandboxMacEndToEndFailureUpgradeAndArch`（AC-02/03/06，严格递增 `checkedAt`） |
| 测试 — httpapi 统计与脱敏 | 修改 | `LoopForge/internal/httpapi/runners_microsandbox_test.go` | 新增 `TestMicrosandboxCrossPlatformMixedCountingAndPoolMac` 与 `TestPlatformMicrosandboxViewCarriesSelectedOSArch` |
| 测试 — webtest jsdom | 修改 | `LoopForge/webtest/tests/runners-microsandbox.test.mjs` | 更新旧 Linux 断言，新增 6 项 Mac/跨平台/优先级/英文测试并改用真实服务端结构断言平台卡 |

未发生文件删除。未在 `LoopForge` 仓库内写入交付报告文件（按节点契约报告放工作区根）；未修改 `docs/spec/issue-5/*`。

### 测试情况

| 测试文件 | 覆盖行为 | 变更 |
| --- | --- | --- |
| `internal/domain/runner_microsandbox_test.go` | 平台支持矩阵（Linux 四架构、macOS arm64/aarch64 原生、Intel/Rosetta 不支持）、分类与 0.14.0 门槛优先级、平台视图选中节点 os/arch | 修改 |
| `internal/runner/microsandbox_test.go` | darwin/arm64 四条精确命令、共享超时与单飞、版本独立、跳过四命令（darwin/amd64、x86_64）、切原生 arm64、跨世代迟到丢弃、无泄漏 | 修改 |
| `internal/repo/runner_microsandbox_test.go` | Mac `ready` 重算、固定 `message`、离线保留历史并推进 `online_seq`、唤醒后旧报告/纯版本不恢复就绪 | 修改 |
| `internal/httpapi/runners_microsandbox_e2e_test.go` | Mac AC-02 三类失败与恢复、AC-03 升级窗口、AC-06 架构不支持与切原生 arm64 | 修改 |
| `internal/httpapi/runners_microsandbox_test.go` | AC-05 混合统计 3 台与去重/满载/权限/平台池上限、平台池唯一 Mac 节点离线唤醒、平台卡 os/arch 来源、蜜罐脱敏 | 修改 |
| `webtest/tests/runners-microsandbox.test.mjs` | Mac/Windows 不支持文案与位置、已就绪范围说明与版本未知、分项标红指引、7 级优先级、英文无中文残留、无 Linux 限定字样 | 修改 |

| 验证命令 | 结果 | 说明 |
| --- | --- | --- |
| `go test ./internal/domain/... -count=1` | 通过 | 领域矩阵、分类与全部既有 domain 测试通过 |
| `go test ./internal/domain/... ./internal/runner/... ./internal/repo/... ./internal/httpapi/... ./internal/engine/... -run 'Microsandbox' -count=3 -timeout=5m` | 通过 | 5 个目标包全部 `ok`（domain/runner/repo/httpapi/engine），连跑 3 轮无偶发失败（httpapi 约 3.2s） |
| `go test -p=16 ./... -count=1 -timeout=4m`（Makefile `test` 等价命令） | 部分失败（环境受限，已基线对照） | 容器无 `make` 二进制（`make test` 报 127），直接运行 Makefile 内 `go test -p=16 ./... -count=1 -timeout=4m`：**30 个包 `ok`**；失败全部为预置环境问题且与 Microsandbox 无关：Chromium 不可用（`TestRunnerStartsPanelBrowserInRunSandbox`、`TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands`）、`.git/index.lock` 残留类测试（`TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock` 及 `internal/gitwork`/`internal/runtime` 相关用例）、`/var/tmp` 只读（`TestBwrapUsesCanonicalManagedPathWhenTemporarySymlinkIsHidden`）、`httpapi` 整包超 `-timeout=4m` panic（在 240s 超时前 Microsandbox 测试均已通过，单跑全部 Microsandbox 仅 3.2s） |
| 基线对照复现（临时 worktree `1c044d3`） | 已复现相同失败 | 在未改动的 `1c044d3` 上运行 `TestRunnerStartsPanelBrowserInRunSandbox`、`TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands`、`TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock` 均产生完全相同的失败，证明与本次改动无关（临时 worktree 已清理） |
| `go test ./internal/repo/...` / `./internal/httpapi/...` 整包运行 | 部分通过（仅浏览器测试失败） | `repo` 整包 `ok`（51.079s，OpenTest 使用 SQLite，无 MySQL 依赖；本环境未配置 MySQL DSN，未另跑 `test-mysql`）；`httpapi` 与 `engine` 除上述已基线复现的环境失败外全部通过，未出现任何 Microsandbox 用例失败 |
| `go test -race ./internal/runner/ ...` | 未执行成功（工具链缺失） | `CGO_ENABLED=1` 后报错 `cgo: C compiler "gcc" not found`，容器无 C 编译器；已改用 `atomic.Value` 消除测试中唯一被识别的共享变量竞争 |
| `cd LoopForge/webtest && npm test`（全量，运行两次） | 通过 | 最终代码全量：**759 tests / 758 pass / 0 fail / 1 skipped（既有跳过）**，exit=0（基线为 753 tests、752 pass、1 skipped）。`npm ci --include=dev --no-audit --no-fund` 已先执行 |
| `go vet ./internal/domain/ ./internal/runner/ ./internal/repo/ ./internal/httpapi/ ./internal/engine/` | 通过 | exit=0（审查修复后对 domain/runner/httpapi 复跑亦 exit=0） |
| `python3 scripts/check-public.py` | 通过 | exit=0，`Public content check passed` |
| `bash scripts/scan-secrets.sh` | 失败（既有告警） | gitleaks 仅报 `docs/spec/issue-5/test-report.md:134` 一处既有记录；本次改动与新增文件 0 命中 |

### 功能影响范围

#### 直接变更的功能
- **Microsandbox 支持矩阵（domain + Runner 本地 prober 共用）**：`darwin/arm64`、`darwin/aarch64` 现在执行四命令自检并参与就绪判定；`darwin/amd64`、`darwin/x86_64` 在 Runner 本地跳过四命令，服务端归类 `unsupported_platform` 且不计数；Linux 四架构与 Windows 行为不变。已通过 domain/runner/repo/httpapi 测试验证。
- **`#/runners` 卡片 Microsandbox 紧凑状态行**：`unsupported_platform` 状态文案按 macOS 与其他系统区分；平台卡在 `microsandbox.os/arch` 携带选中节点值时同样命中正确文案；绿色「已就绪」悬停新增自检范围说明。其余 6 级优先级、DOM 结构、CSS class、15s 轮询、手动重检（仍不存在）未变。已通过 jsdom 全量测试验证。
- **`GET /api/runners/default` 平台 `platformRunner.microsandbox` JSON**：新增 `os`、`arch` 两个可选只读字段（取自选中展示节点），供前端展示真实系统架构与 Mac 指引；不新增写路径、不触碰数据库。已通过 httpapi 测试验证。

#### 可能受影响的关联功能
- **任务调度与沙箱资产选择（FR-001/FR-002/FR-003 等）**：预期无影响（`poolRunnerCapable`、调度准入与 `sandbox_switch.go` 均未改，且 `MicrosandboxPlatformSupported` 仅被 `ClassifyMicrosandboxSupport`、`SupportMicrosandbox` 与 prober `platformSupported` 消费）。已运行 `./internal/engine/...` 回归，除基线同样失败的 `TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock` 外全部通过。
- **Runner 注册/心跳/任务执行**：协议与 `online_seq` 逻辑未改；`internal/runner` 整包回归除基线 Chromium 失败外全部通过。
- **Apple Silicon 真机任务执行与调度**：本单不涉及实际 Microsandbox 任务调度、镜像构建或 VM 运行（卡片「已就绪」已明确说明仅自检通过）。真机上的 `msb` / Docker Desktop 实际表现（AC-01 与 AC-04）**尚未在真机验证**，为合入前强制人工门禁。

### 合入前必须完成的事项（交接说明）

1. 在 Apple Silicon 真机（原生 `darwin/arm64`、Runner `0.14.0`、实际任务用户身份）执行 AC-01 四条命令，记录脱敏的退出码/成功布尔/版本 token，核对 `#/runners` 绿色「已就绪」、悬停自检范围说明及单项版本失败仅显示对应「版本未知」。
2. 在同一真机完成 AC-04：睡眠至服务端标离线（计数减 1、离线历史）→ 唤醒重连新 `online_seq` 先收到旧报告或纯版本更新仍不计入且显示「未就绪 · 尚未获得有效检测结果」→ 新一轮双通过恢复。仅记录相对时间、事件与计数快照（脱敏主机名/用户名/home 路径/内网 IP/完整输出/凭据）。
3. 将脱敏证据附到 PR #9（或独立验收记录，不覆盖 `docs/spec/issue-5/*`），由评审人/需求负责人确认后再合入 `dev`。在此之前保持 PR #9 开放、不合入。
