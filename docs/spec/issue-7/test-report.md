# FR-004-A 测试验证报告 · macOS 执行机器的 Microsandbox 就绪探测与展示

- 需求身份：平台工作项 `loop-forge-fr-004-macos-readiness`（来源：本地；外部 ID：无）
- 被测版本：`LoopForge` 分支 `feature/requirement-7-20261230-0602`，HEAD `fbc73b1f74cb861cab1d73268b88520a8969c8ba`（实现前基线 `1c044d37f8803c61de14a44f71df1be1a1c2f2e9`，PR #9 目标 `dev`，未合入）
- 验证节点：全栈开发 LOOP-测试验证
- 执行环境：Linux x86_64 容器（内核 7.3.9-300.fc45），**无 Apple Silicon 真机**，Go 1.26.12，Node v24.24.0，npm 11.21.3，Docker 可用，无 `make`/`gcc`/`gitleaks`/Chromium
- 报告日期：2026-12-30（所有时间戳为 UTC）

## 1. 结论摘要

| 维度 | 结论 |
| --- | --- |
| 自动化验证（Go 单元/集成、webtest jsdom、vet、公开内容检查） | **通过**。Microsandbox 相关 Go 测试 5 个包 41 个顶层用例全部通过；webtest 全量 759 tests / 758 pass / 0 fail / 1 既有跳过；`go vet` exit 0；`check-public.py` exit 0 |
| 独立黑盒验证（真实二进制 + MySQL + 真实 Runner 进程 + HTTP 合成 Runner + 真实 API JSON 回灌前端） | **通过**。完整运行 117 项检查 116 通过；唯一未通过项是轮询分辩率限制，随后用慢桩复测确认通过（96/96）。AC-02/03/05/06 与 AC-04 的服务端语义均得到真实系统级证据 |
| AC-01 / AC-04 Apple Silicon 真机验证 | **未执行（阻塞合入）**。本执行器无 Apple Silicon 硬件，不伪造任何真机证据；与需求「合入前须在 Apple Silicon 真机完成 AC-01、AC-04」的门禁一致 |
| 缺陷 | 未发现由本次改动引入的缺陷。发现 2 项**既有（#5）低严重度**问题（唤醒后立即探测可能被单飞丢弃而延迟至多 60s；对应单元测试在 CPU 负载下偶发失败）及 2 项信息性观察，详见 §7 |
| 最终结论 | **部分验证：自动化与黑盒验证全部通过；AC-01、AC-04 真机门禁未完成，PR #9 不得合入 `dev`，须按 §8 在 Apple Silicon 真机补齐脱敏证据** |

## 2. 上游产物清单与核对

| 产物 | 路径（`.agentflow/inputs/…`） | sha256 前缀 / 字节 | 核对结果 |
| --- | --- | --- | --- |
| requirement.md（FR-004-A SPEC，R1–R4、R1.1–R4.7、NFR-001~004、AC-01~06） | `agent-mxirq69c-37yk/requirementmd.md` | `ea9c5ba5b37fb1f6` / 41251 | 已读取；与任务书一致。工作区 `docs/spec/requirement.md` 为同内容副本 |
| design.md（D1–D5、卡片文案契约表、统计口径、NFR 设计、真机证据规范） | `agent-mxirrfvb-na1o/designmd.md` | `51bce9a5e61cd902` / 66524 | 已读取；作为前端文案与统计断言依据 |
| plan.md（任务 1.1–5.6） | `agent-my000ieb-87vp/planmd.md` | `b3653e27fcc3d069` / 11566 | 已读取；5.4–5.6 真机门禁保持未勾选，与本报告 §8 一致 |
| 人工门禁决定 ×2 | `approval-mxirqkiw-6uy5/decision.md`、`approval-mxirrn2e-trg3/decision.md` | `98fef50e2a0cc702` / 58 | 「人工批准继续」 |
| implementation.md / implement.md（实现记录，内容一致） | `implement/implementationmd.md`、`implement/implement.md` | `c9078f6c092f24da` / 27338 | 已读取；其声明的测试命令与结果已全部独立复跑核对（§6） |
| repository-patch | 工作区 `LoopForge`（`git diff 1c044d3..HEAD`） | 8 文件 +997/-13 | 与清单一致：生产代码仅 `internal/domain/runner_microsandbox.go`（+28/-6）与 `web/app/runners.js`（+11/-2），其余 6 个为测试文件 |
| test_case.md / review.md | 未提供 | — | 上游未产出独立用例文件；以 requirement.md 场景（R1.x–R4.x）、AC-01~06、design.md 契约表作为用例依据，并在本报告中建立「场景 → 上游自动化用例 → 本节点独立验证」的对应关系（§5） |

产物间一致性核对：requirement / design / plan / implementation 对支持矩阵（`darwin/arm64|aarch64` 放行，`darwin/amd64|x86_64` 不支持）、统一门槛 `0.14.0`、不改版本号/能力标记/DB 字段、移除 Linux 限定文案、绿色「已就绪」+ 自检范围悬停说明、AC-05 计 3 台的口径完全一致；实现记录中「生产代码仅改 2 个文件」经 `git diff --name-only` 核实属实。未发现矛盾项。

## 3. 独立测试环境

| 项 | 配置 | 说明 |
| --- | --- | --- |
| 隔离目录 | `<工作区>/.test-env/`（已在测试结束后删除） | 不写入仓库目录、不修改执行器全局配置 |
| Go 依赖 | 独立 `GOMODCACHE`（`go mod download` 重新拉取 809 MB）、独立 `GOCACHE`、`GOFLAGS=-mod=readonly`、`GOTOOLCHAIN=local` | 与开发者本机缓存隔离；依赖由 `go.sum` 校验 |
| webtest 依赖 | 删除 `webtest/node_modules` 后 `npm ci --include=dev --no-audit --no-fund`（独立 `npm_config_cache`），exit 0 | 可复现安装 |
| 数据库 | 临时 MySQL 8.0 Docker 容器（`mysql:8.0`，仅绑定 `127.0.0.1`，随机端口 33306/33326/33327），用后 `docker rm -f` | 分别用于 `test-mysql` 等价命令与黑盒平台 |
| 黑盒平台 | 从当前检出代码 `go build` `cmd/agentflow` 与 `cmd/agentflow-runner`，平台监听 `127.0.0.1:18099`（捕获用 18098），通过环境变量注入随机生成的会话密钥、凭据密钥、`AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN`、云池标签与项目范围；按 `e2e/local.sh` 同样方式执行 `migrations/001`、种子用户与 API Token（Token 仅存在于进程内存，日志不记录） | 与生产环境无任何连接 |
| 命令桩 | `msb`、`docker` 两个 bash 桩置于 Runner 进程 `PATH` 最前，行为由控制文件切换（pass / fail / notext / deny / garbage / slow），记录每次 argv 调用 | 用于真实 Runner 进程的探测行为注入 |
| 前端回灌 | 用 `webtest/lib/load-app.mjs`（jsdom 29.1.1）加载真实 `web/app`，将黑盒平台返回的真实 API JSON 喂给 `#/runners` 渲染 | 验证真实服务端字段 → 真实前端文案的闭环 |
| 工具限制 | 无 `make`（直接执行 Makefile 内等价命令）、无 `gcc`（`-race` 不可用）、无 `gitleaks`（`scan-secrets.sh` 不可运行）、无 Chromium | 如实记录，未用替代手段伪装 |

## 4. 测试范围

**在范围内并已执行：**
1. Go：`internal/domain`、`internal/runner`、`internal/repo`、`internal/httpapi`、`internal/engine` 的 Microsandbox 定向测试（`-count=3`）与整包回归；全仓 `go test -p=16 ./...`（Makefile `test` 等价）；`go vet`；`internal/repo` 的 MySQL 集成测试（Makefile `test-mysql` 等价，上游未运行）。
2. webtest：`npm test` 全量（含 `runners-microsandbox.test.mjs`、`i18n-runners.test.mjs`）。
3. 黑盒（本节点独立设计）：真实 Runner 进程（linux/amd64，Runner 0.14.0）在命令桩下的就绪/失败/修复/离线/唤醒全链路；经 HTTP 注册的合成 Runner（`darwin/amd64`、`darwin/x86_64`、`darwin/arm64@0.13.9`、`darwin/arm64@abc`、`darwin/arm64@0.14.0`、`darwin/aarch64`、`windows/amd64`、`linux/386`）的服务端分类、世代隔离、报告校验与统计；平台池（服务端引导令牌注册、标签 `bb-pool`）的就绪上限与节点切换；共享 Linux 对统计的贡献与去重；真实 API JSON 回灌前端的文案断言（中/英）。
4. 改动范围审计：禁止修改的文件（`migrations/`、`models.go`、`server.go` capabilities、`daemon.go` runnerVersion、`internal/engine/`、`sandbox_switch.go`、`assets.js`、`i18n-en.js`、`docs/spec/issue-5/`）`git diff --name-only` 为空；`RunnerVersionMicrosandbox == "0.14.0"`、`runnerVersion = domain.RunnerVersionMicrosandbox` 未变；`web/` 与 Go 源码中不再含「仅限 Linux」「仅支持 Linux」「Only Linux」。

**不在本节点可执行范围（见 §8）：** Apple Silicon 真机四条命令验证（AC-01）、真机睡眠/唤醒验证（AC-04）、`-race`、gitleaks、Chromium 浏览器用例。

## 5. 用例 / 场景执行结果

### 5.1 验收标准矩阵

| AC | 要求 | 上游自动化用例（本节点复跑） | 本节点独立验证 | 结果 |
| --- | --- | --- | --- | --- |
| AC-01 | Apple Silicon 真机以 Runner 身份验证四条命令并记录脱敏标志/退出码；两项通过显示绿色「已就绪」+ 悬停自检范围；单版本失败仅对应版本未知 | `TestMicrosandboxDarwinArm64ProbeContract/darwin_arm64_runs_four_exact_commands…`、`…/darwin_arm64_timeout_singleflight_version_independence…`、jsdom `R3.6 ready green tip scope note…`、`R4.5 ready with unknown version…` | 黑盒 S1：真实 Runner 进程在 Linux 上执行的四条 argv 精确为 `msb doctor`、`docker info`、`msb --version`、`docker version --format {{.Server.Version}}`，无 kvm/sudo/Docker Desktop 命令（`09a-blackbox-stub-calls.log`）；前端回灌：`is-ready` 行含「仅表示环境自检通过…」悬停，Docker 版本缺失时仅 Docker 显示中性「版本未知」（`12-frontend-probe-real-json.log`） | **自动化/模拟通过；真机未验证** |
| AC-02 | msb 自检失败、Docker 停止、Runner 无权限分别显示指引并退出计数，修复后自动恢复 | `TestMicrosandboxMacEndToEndFailureUpgradeAndArch`、`TestMicrosandboxProbeR1Scenarios/R1.2、R1.3、R1.8`、jsdom `R3.7 failure guides…` | 黑盒 S2/S3/S4：真实 Runner 进程 + 命令桩，`msb doctor` 失败 → `doctorReady=false`、`dockerReady` 仍 true、`countedReady=false`、`microsandboxReady` 1→0、`message` 含 `msb doctor`；`docker info` 非零与「permission denied」两种模式均 `dockerReady=false` 且 `message` 含「Docker 服务和当前用户访问权限」；双失败同时含两条指引且版本保留；每次修复后下一轮（60s 周期）自动恢复 1→0→1，无宽限、无手动重检 | 通过 |
| AC-03 | `darwin/arm64` Runner 0.13.9 显示升级指引；升级到 0.14.0 后，收到本次有效报告前仍未就绪且不计数 | domain `TestRunnerSupportMicrosandboxAndClassification/mac_arm64_0.13.9_outdated`、httpapi `TestMicrosandboxMacEndToEnd…`、jsdom `R4.1 owner vs shared user…` | 黑盒 S6：合成 `darwin/arm64@0.13.9` → `support=runner_outdated`、不计数；心跳上报 `version=0.14.0` → 服务端推进 `online_seq`、`support=supported`、`epochValid=false`、`countedReady=false`；心跳携带**旧世代**就绪快照不恢复；新世代通过报告后 `countedReady=true`。前端回灌显示「未就绪 · 需 Runner ≥ 0.14.0」与「检查更新」指引 | 通过 |
| AC-04 | Mac 睡眠离线后退出计数；唤醒后先收到旧报告或版本更新仍不计入，新一轮通过后恢复 | repo `TestRunnerMicrosandboxDarwinEpochAndOfflineHistory`、httpapi `TestMicrosandboxCrossPlatformMixedCountingAndPoolMac`、jsdom `R3.8 seven-level priority…` | 黑盒 S5（用 `SIGSTOP`/`SIGCONT` 模拟睡眠/唤醒，服务端 90s 阈值 + 15s sweeper）：离线后 `status=offline`、`countedReady=false`、`microsandboxReady` 1→0，`checkedAt`/`doctorReady` 历史保留；唤醒后状态序列 `offline/false/true/false → online/false/true/false → online/true/true/true`，即**在线但新世代无有效报告期间 `epochValid=false`、不计数**（慢桩复测该窗口持续 19.5s，`09-blackbox-e2e.log`），新轮通过后恢复 1。旧世代报告与纯版本报告在 S6 中验证均不恢复计数 | **服务端语义通过（Linux 真实进程模拟）；真机睡眠唤醒未验证** |
| AC-05 | 个人 Mac + 共享 Linux + 两个合格平台节点 = 3；重复授权不重复计数；Windows 仍不支持 | httpapi `TestMicrosandboxCrossPlatformMixedCountingAndPoolMac`、`TestMicrosandboxProjectSummaryPermissionsAndDedup` | 黑盒 S7/S8：平台池 2 个合格节点 → `readyCount=1`，视图 `os/arch` 来自单一选中节点；一个节点失败仍 1 且选中节点切换；两个都失败 → 0（不跨节点拼接）；Windows 节点永不计入；共享 Linux（用户 B 所有、维护者身份共享到项目）对 A 恰好 +1，重复共享不重复计数，取消共享后 -1；B 视角只见共享 + 平台池 = 2，不含 A 的个人机器 | 通过 |
| AC-06 | Intel Mac 与 Rosetta amd64 Runner 显示架构不支持，跳过四条命令且不计数；切原生 arm64 后按版本与本次探测判断 | domain `…/intel_mac_priority_over_outdated`、`…/x86_64_mac_unsupported`、runner `…/Intel_and_Rosetta_skip_all_commands…`、httpapi `TestMicrosandboxMacEndToEnd…` | 黑盒 S6：`darwin/amd64`、`darwin/x86_64` 恒 `unsupported_platform`、不计数，即使提交通过报告也不计数；`darwin/aarch64@0.14.0` → `supported`。Runner 本地「跳过四条命令」由上游 runner 测试（`runCmd` 0 次）覆盖并在本节点复跑通过。前端回灌：Mac 不支持卡片显示灰色「不支持」+「macOS 仅支持 Apple Silicon 原生 arm64 / aarch64 Runner…」及 `当前系统与架构` | 通过 |

### 5.2 需求场景 → 验证对应

| 场景 | 验证方式 | 结果 |
| --- | --- | --- |
| R1.1–R1.7（支持矩阵、分类优先级、服务端/Runner 一致、Linux 不变） | domain 矩阵单测（`darwin/arm64|aarch64` true；`darwin/amd64|x86_64`、`windows/*`、`linux/386` false；`0.13.9`→outdated；空/`abc`→unknown；`unsupported_platform` 优先于 outdated/unknown）；黑盒 S6 真实 API 分类；Runner 端 `platformSupported()` 与服务端共用同一谓词（代码核对 + runner 测试） | 通过 |
| R2.1–R2.6（四条命令、同轮双通过、分项独立、版本独立、周期/超时） | runner 桩测试（10s 预算、单飞、慢版本不阻塞）；黑盒 S1–S4 真实进程 60s 周期（`msb doctor` 调用时刻 07:51:17、07:52:17、07:53:17 … 严格 60s） | 通过 |
| R2.7–R2.9（离线保留历史、唤醒新世代、跨世代丢弃） | repo/httpapi 世代测试；黑盒 S5、S6 | 通过（含 §7 F-1 既有延迟观察） |
| R3.1–R3.9（紧凑状态行、文案、优先级、悬停、平台卡一致、脱敏） | webtest 16 个 `runners-microsandbox` 用例 + `i18n-runners`；本节点前端回灌（真实 JSON）：7 类状态文案与 design.md 契约表逐项一致，中/英文均通过，无 Linux 限定字样，DOM 无内部地址/令牌 | 通过 |
| R4.1–R4.7（统计口径、去重、平台池上限、权限、项目切换） | httpapi 统计测试；黑盒 S7/S8；jsdom 轮询/切换项目用例 | 通过 |
| NFR-002（脱敏） | 黑盒：Runner 日志与 API JSON 不含命令原始输出、socket 路径、令牌；报告接口拒绝伪造 `ready`、`onlineSeq=0`、空报告、超前 `checkedAt`、无效令牌；蜜罐由上游 httpapi/jsdom 用例覆盖并复跑通过 | 通过 |
| NFR-004（不改版本号/能力标记/DB） | 改动范围审计（§4 第 4 条） | 通过 |

## 6. 实际命令与退出码

| # | 命令（均在隔离环境变量下执行） | 退出码 | 结果 | 证据 |
| --- | --- | --- | --- | --- |
| 1 | `go mod download` | 0 | 独立模块缓存就绪 | — |
| 2 | `cd webtest && npm ci --include=dev --no-audit --no-fund` | 0 | 6 个开发依赖按 lockfile 安装 | — |
| 3 | `go test ./internal/domain/... ./internal/runner/... ./internal/repo/... ./internal/httpapi/... ./internal/engine/... -run Microsandbox -count=3 -timeout=15m -v` | **1** | 41 个顶层用例；迭代 2、3 全部通过；**迭代 1 中 `TestDaemonHeartbeatCarriesMicrosandboxSnapshotAndEpoch`（#5 既有用例，本次未改）失败 1 次**（`microsandbox_test.go:550: epoch change must kick a fresh probe`），见 §7 F-2 | `01-go-microsandbox-x3.log` |
| 4 | `go test ./internal/runner/ -run 'TestDaemonHeartbeatCarriesMicrosandboxSnapshotAndEpoch$' -count=60` | 0 | 单独重跑 60 次全部通过（无负载时不复现） | `03-…head-x60.log` |
| 5 | 同一测试二进制在 6×`yes` CPU 压力下 `-count=300`（HEAD） | 1 | 7/300 失败（6 次 `:550`，1 次 `:545`） | `04-…cpu-stress-x300.log` |
| 6 | 同样压力下对**基线 `1c044d3`** worktree 构建的测试二进制 `-count=300` | 1 | 15/300 失败，失败模式相同 → **既有问题，非本次回归** | `05-…BASELINE-…log` |
| 7 | `cd webtest && npm test` | 0 | **759 tests / 758 pass / 0 fail / 1 skipped**（既有跳过 `conditional routing designer…`），与上游声明一致 | `02-webtest-npm-test.log` |
| 8 | `go test ./internal/domain/... ./internal/runner/... ./internal/repo/... ./internal/httpapi/... ./internal/engine/... -count=1 -timeout=30m` | 1 | domain、repo `ok`；runner/httpapi/engine 仅 4 个环境用例失败（Chromium ×3、git index.lock ×1），**无任何 Microsandbox 用例失败** | `06-go-5packages-full.log` |
| 9 | `go test -p=16 ./... -count=1 -timeout=4m`（Makefile `test` 等价） | 1 | 30 包 `ok`，5 包 FAIL，12 个失败用例全部为环境问题（Chromium、git `index.lock`、`/var/tmp` 只读、httpapi 4m 超时 panic），与上游记录一致 | `07-…log` |
| 10 | 上述 gitwork/runtime/engine 环境失败用例在 HEAD 与基线 `1c044d3` 分别重跑 | 1 / 1 | 失败集合与错误信息完全相同 → 既有环境问题 | `11-env-failures-head-vs-baseline.log` |
| 11 | `go vet ./internal/domain/ ./internal/runner/ ./internal/repo/ ./internal/httpapi/ ./internal/engine/` | 0 | 通过 | `08-go-vet.log` |
| 12 | `python3 -I scripts/check-public.py` | 0 | `Public content check passed` | — |
| 13 | `bash scripts/scan-secrets.sh` | 未运行 | 容器无 gitleaks；上游记录为既有告警 1 处（`docs/spec/issue-5/test-report.md:134`），本次新增/修改文件 0 命中；本节点以 grep 核对证据目录不含令牌样式字符串 | — |
| 14 | `go test -race ./internal/runner/` | 未运行 | 容器无 C 编译器（与上游限制相同） | — |
| 15 | Makefile `test-mysql` 等价：MySQL 8.0 容器 + `AGENTFLOW_TEST_MYSQL_DSN=… go test -p=1 ./internal/repo/ -count=1 -timeout=180s`（HEAD） | 1 | 5 个 MySQL 准入/分析用例失败（`TestMySQLPlatformRunAdmission…`、`TestMySQLReadsObserveExternalChanges…` 等），Microsandbox 相关 repo 用例通过 | `13-go-test-mysql-repo.log` |
| 16 | 同上对基线 `1c044d3` | 1 | 同样 5 个用例失败 → 既有问题 | `13a-…BASELINE.log` |
| 17 | 黑盒完整运行 `harness/run.sh`（构建二进制、MySQL、平台、真实 Runner、合成 Runner、平台池、共享） | 0 | **117 项检查：116 PASS / 1 FAIL**；唯一 FAIL 为「未轮询到唤醒后 `epochValid=false` 中间态」（窗口短于 0.3s 轮询间隔），非产品缺陷 | `09a-blackbox-full-run.log`、`09a-blackbox-stub-calls.log`、`09a-blackbox-runner.log` |
| 18 | 黑盒慢桩复测 `S5_SLOW=1 SKIP_S2S4=1 harness/run.sh` | 0 | **96 项检查全部 PASS**，明确观察到 `online/false/true/false`（在线、未获得本次有效结果、不计数）持续 19.5s 后恢复 | `09-blackbox-e2e.log`、`09-blackbox-stub-calls.log`、`09-blackbox-runner.log` |
| 19 | 黑盒合成阶段单独运行 `SKIP_REAL=1 harness/run.sh` | 0 | 71/71 PASS | （已并入 #17 日志） |
| 20 | `harness/capture.sh`：真实 API JSON 捕获 + 敏感串扫描 | 0 | 10 台 Runner JSON、`/api/runners/default` JSON；无令牌/会话/内网 IP 字符串 | `10-blackbox-api-runners.json`、`10-blackbox-api-default.json`、`10-blackbox-capture.log` |
| 21 | `node harness/frontend-probe.mjs zh` / `en`（真实 JSON → jsdom 渲染断言） | 0 / 0 | 中文 12/12、英文 3/3 断言通过 | `12-frontend-probe-real-json.log` |
| 22 | 改动范围审计：`git diff --name-only 1c044d3..HEAD -- migrations/ internal/repo/models.go internal/httpapi/server.go internal/engine/ … docs/spec/issue-5/` | 0（输出为空） | 禁止修改文件未被触碰；`grep` 确认无 Linux 限定文案残留 | — |

## 7. 缺陷、观察与复测

本次改动**未发现由其引入的缺陷**。以下为验证过程中发现的事项，均已定位并区分「既有 / 本次」：

### F-1（低严重度 · 既有 #5 行为 · 非 FR-004-A 引入）唤醒后新世代「立即探测」可能被单飞丢弃，延迟至下一个 60s 周期

- 现象：黑盒 S5 慢桩复测中，`SIGCONT` 后立即出现的探测轮（08:03:33.47，由被冻结期间积压的 60s ticker 触发）携带**旧世代** `onlineSeq`；心跳随后把世代推进到新值，该轮在 `runReadyRound` 末尾因 `p.onlineSeq != roundSeq` 被正确丢弃（R2.9 行为正确）。但心跳触发的「世代变化 → 立即探测」因 `readySem` 仍被该旧轮占用而被单飞丢弃，新世代首次有效探测推迟到下一个 ticker（08:03:49），卡片「未就绪 · 尚未获得有效检测结果」窗口持续 19.5s（最坏情况约 60s）。
- 影响：**不产生错误的就绪状态、不沿用历史成功、不误计数**（窗口内 `epochValid=false`、`countedReady=false` 均已验证）；仅影响 NFR-001「恢复在线时立即探测一次」的时效性，与 Linux 行为相同（探测器代码本次未改）。
- 根因位置：`internal/runner/microsandbox.go` `runReadyRound` 单飞信号量 + `trigger()` 非阻塞丢弃；与 F-2 为同一根因。
- 建议：作为后续独立修复（例如旧世代轮被丢弃时重新触发一轮，或允许世代变化触发在占用时排队一次），不属于 FR-004-A 声明的改动半径（design.md 明确「Runner 探测器不改生产代码」）。
- 关联：AC-04 / R2.8 / NFR-001。证据：`09-blackbox-e2e.log` S5 段、`09-blackbox-stub-calls.log`（`msb doctor` 调用时刻 08:03:33.47 与 08:03:49.24）、`09-blackbox-runner.log`。

### F-2（低严重度 · 既有测试缺陷）`TestDaemonHeartbeatCarriesMicrosandboxSnapshotAndEpoch` 在 CPU 负载下偶发失败

- 现象：定向 `-count=3` 的迭代 1 失败一次（与并行编译其他包重叠）；单独 `-count=60` 全通过；CPU 压力下 HEAD 7/300、**基线 `1c044d3` 15/300** 以相同方式失败。
- 两种失败模式：`:550` 等待新探测 2s 超时（F-1 的单飞丢弃在测试中的体现）；`:545` 「old epoch snapshot must not attach to epoch 8」实为新世代探测在测试断言前已完成（测试侧竞争，产品行为正确）。
- 处置：非本次回归，未修改上游代码；建议后续加固该测试（如等待条件改为事件驱动）并随 F-1 一并处理。
- 证据：`01`、`03`、`04`、`05` 日志。

### F-3（信息 · 既有 #5 展示细节）`unsupported_platform` 行内联显示「msb 版本未知 Docker 版本未知」

- 现象：前端回灌显示 Windows / `linux/386` / Intel Mac 的「不支持」行尾部带有内联版本占位；design.md 补充说明称仅优先级 1、6、7 显示 `versionSpans`，但 `runners.js:460` 的条件为 `tone==='is-muted'`（同时覆盖离线与不支持）。
- 影响：仅视觉噪音，文案与状态正确；该行本次未改动（基线相同）。建议后续统一设计说明或条件。证据：`12-frontend-probe-real-json.log`。

### F-4（信息 · 范围外）真实 Runner 二进制不能以个人 API Token 直接注册

- 现象：`agentflow-runner -token afp_…` 返回 401；Runner 通过 `X-Bootstrap-Token` 头提交令牌，而服务端对个人 API Token 仅在 `Authorization: Bearer` 路径解析，`X-Bootstrap-Token` 只匹配绑定码或服务端引导令牌。属既有平台行为，与 FR-004-A 无关（正式流程为一次性绑定码）。本节点黑盒改用 `POST /api/runners/bind-codes` 获取绑定码驱动真实 Runner。未修改代码。

### 环境性失败（均已对照基线确认为既有）

Chromium 不可用（3 个浏览器用例）、git `index.lock` 相关（7 个，本执行器环境中 git 对锁文件的处理与测试预期不同）、`/var/tmp` 只读（1 个 bwrap 用例）、MySQL 准入/分析用例（5 个）。上述用例在基线 `1c044d3` 上以相同方式失败，且均不涉及 Microsandbox 代码路径。

### 修复与复测

本节点未对仓库代码做任何修改（`git status` 干净，HEAD 仍为 `fbc73b1`），因此无修复复测项。黑盒测试脚本自身在执行过程中修正过 4 处编写错误（HTTP 状态码子shell 传递、`wait_until` 判定方式、带连字符的变量名、`checkedAt` 需严格递增），最终版本已归档于 `docs/spec/test-evidence/harness/`，所有报告中的黑盒结果均来自修正后的脚本。

## 8. 未验证范围与阻塞

| 未验证项 | 原因 | 影响与处理 |
| --- | --- | --- |
| **AC-01 Apple Silicon 真机四条命令验证**（含脱敏退出码/成功标志、真机卡片绿色「已就绪」+ 悬停说明、单版本失败仅显示「版本未知」） | 执行器为 Linux x86_64 容器，无 Apple Silicon 硬件；不以模拟结果冒充真机证据 | **阻塞合入**。须由持有 Apple Silicon 真机的人员按 plan.md 5.4 与 design.md「真机验证与脱敏证据规范」执行，记录脱敏布尔/退出码/版本 token，附于 PR #9 |
| **AC-04 Apple Silicon 真机睡眠/唤醒验证**（真实合盖睡眠至离线、唤醒时间线与计数快照） | 同上 | **阻塞合入**。按 plan.md 5.5 执行并脱敏记录时间线。本报告已用 Linux 真实进程 `SIGSTOP/SIGCONT` 验证服务端全部语义（离线退出计数、历史保留、唤醒新世代不沿用旧成功、新轮通过后恢复），可作为真机验证的预期基线 |
| Runner 本地「`darwin/amd64|x86_64` 跳过四条命令」的真实 darwin 二进制验证 | 无法在 Linux 上运行 darwin Runner | 由上游 runner 桩测试（`runCmd` 0 次）覆盖并复跑通过；建议真机验证时顺带用 Rosetta 终端启动一次 x86_64 Runner 确认卡片「不支持」且无报告 |
| `go test -race` | 容器无 `gcc` | 与上游限制一致；上游已用 `atomic.Value` 消除测试中已识别的竞争源 |
| `scripts/scan-secrets.sh`（gitleaks） | 容器无 gitleaks | 上游记录为既有告警；本节点 grep 核对新增/修改文件与证据目录无令牌样式字符串 |
| Chromium 浏览器 e2e（`e2e/public`、`e2e/local.sh ui`） | 容器无 Chromium | 与 FR-004-A 无关的前端渲染路径；`#/runners` 文案已通过 jsdom 真实 JSON 回灌验证 |
| 关闭自动分配 / 切换项目时统计栏隐藏与迟到响应丢弃的前端行为 | 本节点黑盒聚焦服务端；API 层无「隐藏」语义（`mode=platform` 时接口仍返回计数） | 由上游 jsdom 用例（`R5 summary hidden when auto-assign off…`、`R2.4/R2.5/R5.5 … drops late project A responses`）覆盖并在本节点全量 `npm test` 中通过 |

## 9. 证据位置

所有证据位于工作区根 `docs/spec/test-evidence/`（仓库目录之外）：

- `01`–`08`：Go 定向/压力/整包/全仓/vet 日志（含 HEAD 与基线对照）
- `09a-blackbox-full-run.log`、`09-blackbox-e2e.log`：黑盒完整运行与慢桩复测日志（每条检查 PASS/FAIL 及观察到的状态序列）
- `09*-blackbox-stub-calls.log`、`09*-blackbox-runner.log`：命令桩调用记录（argv 与时刻）与 Runner 进程日志
- `10-blackbox-api-runners.json`、`10-blackbox-api-default.json`、`10-blackbox-capture.log`：真实服务端 API 响应（已删除会话令牌字段，扫描无敏感串）
- `11-env-failures-head-vs-baseline.log`、`13`/`13a`：环境失败与 MySQL 用例的基线对照
- `12-frontend-probe-real-json.log`：真实 JSON 回灌 jsdom 的渲染结果与断言
- `harness/`：`run.sh`、`capture.sh`、`frontend-probe.mjs`、`stub/msb`、`stub/docker`、`env.sh`（可重复执行；令牌均为运行时随机生成）

## 10. 清理结果

- 临时 MySQL / 平台容器（`bb-fr004a-*`、`bb-fr004a-testmysql`）：全部 `docker rm -f`，`docker ps -a` 无残留。
- 平台与 Runner 进程：已终止，`pgrep` 无残留。
- 基线 worktree `.test-env/baseline`：`git worktree remove` + `prune`，`git worktree list` 仅剩主检出。
- 临时目录 `.test-env/`（独立 Go 缓存、构建产物、桩、运行时状态）：已删除。
- `LoopForge` 仓库：`git status` 干净，HEAD `fbc73b1` 未变；`webtest/node_modules` 为 gitignore 的依赖目录（重新 `npm ci` 生成），未提交任何文件。
- 诊断日志与证据已保留于 `docs/spec/test-evidence/`。

## 11. 最终结论

FR-004-A 在本执行器可完成的全部自动化验证与独立黑盒验证均通过：支持矩阵、统一 `0.14.0` 门槛、Intel/Rosetta 跳过与不计数、版本独立、分项故障指引与自动恢复、离线/唤醒世代隔离、跨平台统计（个人 Mac + 共享 Linux + 平台池上限 1）、前端七级状态文案与自检范围说明、脱敏与报告校验，均获得真实构建与真实系统级证据；上游实现记录中的测试声明除「`-count=3` 全通过」因一个既有偶发用例需加注外，全部复现一致。未发现本次改动引入的缺陷；两项既有低严重度问题（唤醒后立即探测可能延迟、对应测试偶发失败）建议作为后续独立修复。

**AC-01 与 AC-04 的 Apple Silicon 真机验证尚未完成，PR #9 在补齐脱敏真机证据前不得合入 `dev`。**
