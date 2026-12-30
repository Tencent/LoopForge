# FR-002 测试验证报告 · 在 LOOP 与项目仓库中选择 Microsandbox（第 2 轮 · 返工复测）

- 平台工作项：`loop-forge-fr-002-microsandbox-selection`
- 节点：全栈开发 LOOP-测试验证（独立测试验证节点）
- 日期：2026-12-30
- 本轮性质：**仅修复失败项的复测轮**。第 1 轮（HEAD `cdc0c65b`）结论为 rework，唯一阻塞缺陷 D-01（并发「随 LOOP 共享沙箱」与「取消沙箱共享」可留下「共享 LOOP 引用私有沙箱」终态，AC-12 / NFR-003）。本轮接收 implement 节点返工产出并独立复测。
- 被测对象：`LoopForge` 工作分支 `feature/requirement-6-20261230-0235`，`HEAD = b60027a5660fc6153eeaebb20d5675bbe89a0b0a`（在第 1 轮被测 `cdc0c65b` 之上新增 `e3854d00`（D-01 修复 + 并发测试）、`b60027a5`（锁错误失败关闭修复））；基线 `origin/dev = babb1887`；`git status` 干净、未推送、未建 PR。
- 报告路径：工作区根目录 `docs/spec/test-report.md`（未写入 `LoopForge/`）。

## 1. 最终结论

**结论：通过。** 第 1 轮唯一失败项 D-01 已被返工修复，并在本节点独立环境以「修复前 RED → 修复后 GREEN」方式得到证实；返工新增的锁错误失败关闭修复同样独立 RED→GREEN 验证。AC-01～AC-18、NFR-001～NFR-004 在本轮全部有真实执行证据且无与本需求相关的失败。剩余失败项全部为环境受阻或基线同样存在/与本次改动无关的用例（见第 7 节），不构成返工理由。

| 维度 | 本轮结果 |
| --- | --- |
| D-01 复测（AC-12 / NFR-003 并发取消共享） | **通过**。Go 真实 MySQL 双连接池 HTTP 并发测试在修复前提交 `cdc0c65b` 上第 0/1 轮即失败（复现原缺陷），在 `b60027a5` 上 `-count=5`（300 轮）全 PASS；真实平台 TCP 并发 60 + 160 = 220 轮 **0 不一致**；黑盒 e2e 原失败用例 `MySQL row-lock path` 转为通过 |
| 返工新增 P2 修复（锁等待超时失败关闭） | **通过**。`TestMySQLPutSandboxWithGuardLockErrorFailsClosed` 在 `e3854d00` 上 RED（`expected lock acquisition error, got nil`），在 `b60027a5` 上 `-count=3` 全 PASS |
| 上游 Go 测试复跑（独立缓存、从源码重建嵌入产物） | `go build` / `go vet` / 改动文件 `gofmt` 通过；`domain` / `repo` / `web` / `web/previewui` / `schedule` 全部 `ok`；`httpapi` 全量 271.5s 仅 2 个基线同样失败的 Chromium 环境用例失败 |
| webtest 全量 | **760 tests, 759 pass, 0 fail, 1 skipped**（既有 `conditional-routing-integration` 无 `LOOPFORGE_ROUTING_TEST_URL` 跳过） |
| chatbot vitest（重建嵌入产物时执行） | 67 文件 / 699 用例通过；`vite build` 11.92s |
| 独立黑盒 e2e（真实二进制 + 真实 MySQL + 双用户鉴权） | **15 / 15 通过**（第 1 轮 14 / 15） |
| 既有 e2e 目录回归 `10-catalog` | 11 通过 / 1 既有跳过 / 0 失败 |
| `make test-mysql` 等价（`internal/repo` 全量，真实 MySQL） | 536 PASS / 7 FAIL / 7 SKIP；7 个 FAIL 均与沙箱域无关：1 个基线同样失败、4 个准入类顺序敏感用例（HEAD 聚焦重跑 3/3 通过、基线通过）、2 个因上一轮超时被杀残留状态而失败（干净 DB 重跑通过）。详见 7.3 |
| 静态边界（AC-18 / NFR-001 / NFR-004） | 返工 diff 仅 6 个 Go 文件；FR-002 全量 diff 21 个文件不含任何定时任务/迁移/seed/`internal/runner`/`cmd` 路径；FR-004 文件对 dev 零差异；返工零前端改动；保存路径零 Runner/探测引用 |
| 节点终态 | **pass**（O-1 低优先级观察项仍开放，不阻塞；见 7.2） |

## 2. 上游产物清单与核对结果

开始测试前逐项读取并校验本次运行实际提供的全部产物（SHA256 与任务书一致）：

| 产物 | 路径 | SHA256 核对 | 读取情况 / 用法 |
| --- | --- | --- | --- |
| requirement.md（FR-002 SPEC v0.1） | `.agentflow/inputs/agent-mxirq69c-37yk/requirementmd.md` | 一致 `72bcd524…c7e0` | 验收基准（R1～R6、AC-01～18、NFR-001～004）；本轮重点核对 NFR-003「并发变更拒绝整个保存」与 AC-12 |
| design.md | `.agentflow/inputs/agent-mxirrfvb-na1o/designmd.md` | 一致 `cca54a6e…fc46` | D3 事务边界 / NFR-003 行「沙箱重读放在 tx 内（MySQL 加行锁）使校验与写入对并发取消共享/删除串行化」为本轮核对点 |
| plan.md | `.agentflow/inputs/agent-my000ieb-87vp/planmd.md` | 一致 `4ba6be36…50cb` | 7.2 验证命令。工作区 `docs/spec/plan.md` 与该输入仅差 `- [ ]`→`- [x]` 勾选状态（implement 节点勾选），正文无差异 |
| approval 决定 ×2 | `.agentflow/inputs/approval-mxirqkiw-6uy5/decision.md`、`approval-mxirrn2e-trg3/decision.md` | 一致 `98fef50e…9915` | 「人工批准继续」 |
| implement.md / implementation.md（返工后） | `.agentflow/inputs/implement/implement.md`（与 `implementationmd.md`、工作区 `implementation.md`、`docs/spec/implementation.md` 字节一致） | 一致 `0094c333…bf5`（第 1 轮为 `2b16a6aa…`，已更新） | 全文读取；「返工 1 / 返工 2 / Standards / Spec（返工轮次）/ 返工验证」作为**待复核声明**，逐项在本节点环境重跑而非引用 |
| repository-patch（LoopForge） | 工作区 `LoopForge/`（源头为真） | — | `git status` 干净；`git diff --stat cdc0c65b..HEAD` = 6 文件 +439/-50（`httpapi/catalog.go`、`httpapi/catalog_cases_test.go`、新增 `httpapi/sandbox_selection_concurrency_mysql_test.go`、`repo/sandbox_selection.go`、新增 `repo/sandbox_selection_mysql_test.go`、`repo/sandbox_selection_test.go`） |

核对结论：

- 返工内容与第 1 轮返工要求逐条对应：(1) 取消共享路径的引用检查与写入收进同一沙箱行锁事务 —— 对应 `PutSandboxWithGuard` + handler 闭包；(2) 真实 MySQL 并发测试 —— 对应 `TestFR002ConcurrentShareAndUnshareMySQL`；(3) implementation.md 的 NFR-003 证据说明已由「顺序测试」更正为含真实并发。
- 返工额外包含一条第 1 轮未提出的审查修复（`sandboxForUpdate` 对非 `ErrRecordNotFound` 的加锁错误失败关闭），属于返工 diff 的新增行为，本节点一并做了 RED→GREEN 独立验证（见 6.3）。
- **仍未提供独立的 `test_case.md` 与 `review.md`**：评审内容以内嵌形式存在于 implementation.md「Standards / Spec（返工轮次）」小节；测试点以 design.md 追踪表与 plan 3.4/7.1 的用例清单形式存在。本报告以这两处作为用例执行基准（与第 1 轮一致）。未把缺失的独立文件当作已验证。
- 可选返工项 O-1（平台全局私有沙箱的管理员共享分支不可达）**本轮未处理**（`internal/repo/sandbox_selection.go` 中 `profile.ProjectID != projectID` 先于 `canShareSandbox` 判定的代码未变），维持为低优先级观察项，不阻塞。

## 3. 独立测试环境

| 项 | 配置 |
| --- | --- |
| 执行器 | Linux 8 核 / 19 GB；Go `go1.26.12`、Node `v24.24.0`、npm `11.21.1`；Docker 29.10（本地已有 `mysql:8.0` 镜像） |
| 隔离原则 | 不连接生产/共享服务；所有临时资源位于工作区 `.test-env/`（本轮日志 `logs2/`）与一次性 Docker 容器；未修改执行器全局配置；未改动 `LoopForge/` 工作树（结束时 `git status` 干净，HEAD 仍为 `b60027a5`） |
| Go 构建缓存 | 全新独立 `GOCACHE=.test-env/gocache2`（与第 1 轮及上游缓存隔离，强制从零重编译；结束后删除）；`go mod verify` = `all modules verified` |
| 前端嵌入产物 | `make` 不在 PATH，直接运行 `scripts/build-chatbot.sh`：vitest → `vite build`，从源码重建被 gitignore 的 `web/native-chat/`（Go `//go:embed` 依赖） |
| webtest 依赖 | 复用第 1 轮 `npm ci` 安装的 `webtest/node_modules`（返工零前端改动，`git diff cdc0c65b..HEAD -- web chatbot webtest` 为空） |
| 黑盒平台 | 复用第 1 轮脚本 `.test-env/fr002-platform.sh`：从本检出构建 `cmd/agentflow` 二进制（`b60027a5`）→ 一次性 MySQL 容器 `agentflow-fr002-mysql`（127.0.0.1:33326）→ 平台 127.0.0.1:18195，`AGENTFLOW_AUTH_REQUIRED=true`，`AGENTFLOW_EXECUTE_RUNS=false` → 种子用户 A（平台管理员）/ B（普通成员）及 API Token；令牌仅写入 `.test-env/run/env`（mode 600），日志中无令牌字符串（`grep` 核对为零） |
| Go MySQL 集成 | 一次性容器 `agentflow-test-mysql`（127.0.0.1:33306，DB `agentflow_it`），DSN 与 Makefile `test-mysql` 目标完全一致 |
| RED 对照 worktree | `git worktree add --detach` 分别检出修复前提交 `cdc0c65b`、`e3854d00`，拷入同源 `web/native-chat` 与**返工新增的测试文件**，在同一 MySQL 上运行以证明测试能捕获缺陷；用后 `worktree remove --force` + `prune` |
| 基线对照 worktree | `babb1887`（dev）用于 MySQL 失败用例基线对比；用后删除 |
| 健康检查 | `GET /api/health` → `{"status":"ok"}` 后才执行黑盒用例 |
| 环境限制（实测，与第 1 轮相同） | `/var/tmp` 只读；无 Chromium；`make` 不可用；git 环境限制 |

## 4. 测试范围与策略

本轮按「仅修复失败项」策略，聚焦返工 diff 的影响面并保持足够的回归广度：

1. **D-01 定向复测（三层）**：(a) 上游新增 Go 并发测试在本节点 MySQL 上重复运行；(b) 本节点第 1 轮黑盒 e2e 全量 15 用例（含原失败用例）；(c) 本节点第 1 轮竞态探测脚本在真实平台 TCP 层面的 60 + 160 轮不变量检查。
2. **测试有效性证明（RED）**：把返工新增的两个 MySQL 测试分别放回修复前提交运行，确认它们在旧代码上确实失败（防止「测试通过但测试本身无效」）。
3. **返工 diff 代码核对**：事务闭包内检查顺序、文案、状态码与 `code`/`blockers`/`impact` 字段是否与修复前一致；`txCatalog` 是否所有读取都走事务句柄；READ COMMITTED 应用范围；定时任务路径零改动。
4. **回归**：`go build/vet/gofmt`、`domain/repo/web/schedule`、`httpapi` 全量、`internal/repo` MySQL 全量、webtest 全量、既有 e2e `10-catalog`、静态边界。

不在范围（与第 1 轮相同）：真实 Microsandbox 执行机器 / 镜像构建 / VM 运行；FR-003/005/006；浏览器 UI 人工走查；Playwright UI 套件与需模型凭据的 e2e。

## 5. 实际执行命令与退出码

所有命令在 `LoopForge/`（或注明路径）执行，日志位于 `.test-env/logs2/`。`GOCACHE` 均指向 `.test-env/gocache2`。

| # | 用途 | 命令 | 退出码 | 结果摘要 | 日志 |
| --- | --- | --- | --- | --- | --- |
| 1 | 从源码重建嵌入产物 | `bash scripts/build-chatbot.sh` | 0 | vitest 67 文件 / 699 用例通过；`vite build` 11.92s | `build-chatbot.log` |
| 2 | 模块完整性 / 构建 / 静态检查 | `go mod verify`；`go build ./...`；`go vet ./internal/domain ./internal/repo ./internal/httpapi`；`gofmt -l <返工 6 文件>` | 0 / 0 / 0 / 0 | `all modules verified`；gofmt 无输出 | `go-mod-verify.log`、`go-build.log`、`go-vet.log`、`gofmt-changed.log` |
| 3 | domain / repo / web | `go test ./internal/domain/... ./internal/repo/... ./web/... -count=1` | 0 | `domain 0.020s`、`repo 21.871s`、`web 14.030s`、`web/previewui` 全部 `ok`（含新增 `TestPutSandboxWithGuard`） | `go-domain-repo-web.log` |
| 4 | httpapi 全量 | `go test ./internal/httpapi/ -count=1 -timeout 10m` | 1 | 271.5s；仅 `TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands` 失败（`Agent 浏览器启动失败：当前运行环境不支持，或 Chromium 不可用`，基线同失败）；`TestFR002*`、catalog/Q6/Q15/Q19/Q21 用例全部通过 | `go-httpapi-full.log` |
| 5 | 定时任务包回归（AC-18） | `go test ./internal/schedule/... -count=1` | 0 | `ok 1.691s` | `go-schedule.log` |
| 6 | **新增 MySQL 并发测试（GREEN）** | `AGENTFLOW_TEST_MYSQL_DSN=<Makefile DSN> go test ./internal/httpapi/ -run TestFR002ConcurrentShareAndUnshareMySQL -count=5 -v` | 0 | 5 次运行（每次 2 模式 × 30 轮 = 60 轮，共 300 轮）全 PASS，16.4～22.1s/次 | `go-mysql-concurrency-httpapi.log` |
| 7 | **新增锁超时失败关闭测试（GREEN）** | `… go test ./internal/repo/ -run TestMySQLPutSandboxWithGuardLockErrorFailsClosed -count=3 -v` | 0 | 3/3 PASS（5.9～7.3s/次） | `go-mysql-lock-timeout.log` |
| 8 | 黑盒平台启动 | `bash .test-env/fr002-platform.sh start` | 0 | 二进制自 `b60027a5` 构建；健康检查通过；用户 A/B 已种子 | — |
| 9 | **独立黑盒 e2e** | `source .test-env/run/env; node --test --test-concurrency=1 .test-env/fr002-e2e.test.mjs` | 0 | **15 / 15 通过**（第 1 轮 14 / 15）；`MySQL row-lock path` 1.13s 通过；`AC-10` MySQL 触发器回滚 5.9s 通过 | `fr002-e2e.log` |
| 10 | 竞态探测（HEAD，60 轮） | `ROUNDS=60 node .test-env/fr002-race-probe.mjs` | 0 | 60 轮 **0 不一致**：`share=200 unshare=409 → loop/sb 均 shared` 20 轮；`share=409 unshare=200 → 均私有` 30 轮；`share=200 unshare=200 → 均 shared` 10 轮（取消共享先于共享保存串行化、对私有沙箱为无操作 200，终态一致） | `fr002-race-probe.log` |
| 11 | 竞态探测（HEAD，双模式 160 轮，带断言） | `node .test-env/fr002-rework-race-verify.mjs` | 0 | modeA 80 轮 + modeB 80 轮，`inconsistent: 0`，`assert.equal(inconsistent, 0)` 通过 | `fr002-rework-race-verify.log` |
| 12 | 既有 e2e 目录回归 | `cd e2e && node --test api/10-catalog.test.mjs`（`AGENTFLOW_E2E_PROJECT=e2e-auto-fr002-r2`） | 0 | 12 用例：11 通过 / 1 既有跳过 / 0 失败 | `e2e-api-10-catalog.log` |
| 13 | webtest 全量 | `npm --prefix webtest test` | 0 | **760 tests, 759 pass, 0 fail, 1 skipped**，731s | `webtest-full.log` |
| 14 | `make test-mysql` 等价（`internal/repo` 全量）· 第 1 次 | `… go test -p=1 ./internal/repo/ -count=1 -timeout=300s -v`（与 webtest、黑盒平台并行） | 1 | **300s 超时被杀**（在 `TestMySQLGitSSHCredentialLifecycle` 处 `panic: test timed out after 5m0s`），超时前 257 PASS；并行负载导致 | `go-test-mysql-full.log`（已被第 2 次覆盖；第 1 次摘要见本行） |
| 15 | 同上 · 第 2 次（停止平台与 webtest 后，`-timeout=900s`） | 同上 | 1 | 151.8s 完成：**536 PASS / 7 FAIL / 7 SKIP**；FAIL：`TestMySQLReadsObserveExternalChangesWithoutReload`（基线同失败）、4 个 `…RunAdmission…/…SOPSlots/…AutoAssignAdmission…`、`TestAssistantGenerationReplyRejectsCancelledAndReplacedWriters`、`TestMySQLChatOriginsAndClarifySessions` | `go-test-mysql-full.log` |
| 16 | 7 个 FAIL 在干净 DB 聚焦重跑（HEAD） | `DROP/CREATE DATABASE agentflow_it` 后 `-run '<7 用例>' -count=1` | 1 | 2 个 assistant/chat 用例 **PASS**（第 1 次被杀运行的残留状态所致）；`ReadsObserveExternalChangesWithoutReload` FAIL（基线同）；4 个准入用例本次 FAIL | `go-test-mysql-7failers-freshdb.log` |
| 17 | 4 个准入用例 HEAD 聚焦重跑 ×3（每次干净 DB） | 同上 `-run '<4 准入用例>'` ×3 | 0 / 0 / 0 | **3/3 次全部 PASS** → 顺序/时序敏感，非确定性 | `go-test-mysql-admission-head-run{1,2,3}.log` |
| 18 | 基线对比（dev `babb1887` worktree） | 同上 `-run '<ReadsObserve + 4 准入>'` | 1 | `ReadsObserveExternalChangesWithoutReload` **FAIL**（确认基线同样失败）；4 个准入用例 PASS | `go-test-mysql-5failers-baseline.log` |
| 19 | **RED：并发测试 vs 修复前 `cdc0c65b`** | worktree `cdc0c65b` + 拷入 `sandbox_selection_concurrency_mysql_test.go`，`-run TestFR002ConcurrentShareAndUnshareMySQL -count=1` | 1 | **FAIL**：`round 0`、`round 1 invariant violated: shared LOOP references private sandbox (share=200 unshare=200)` —— 与第 1 轮 D-01 现象完全一致，证明测试有效 | `go-mysql-concurrency-RED-on-cdc0c65b.log` |
| 20 | **RED：锁超时测试 vs 修复前 `e3854d00`** | worktree `e3854d00` + 拷入 `sandbox_selection_mysql_test.go`，`-run TestMySQLPutSandboxWithGuardLockErrorFailsClosed` | 1 | **FAIL**：`expected lock acquisition error, got nil`（锁失败被当作沙箱不存在、守卫被跳过） | `go-mysql-lock-timeout-RED-on-e3854d00.log` |
| 21 | 静态边界 | `git diff --name-only` 过滤保护路径；`git diff --stat babb1887 9d4af758 -- internal/runner web/app/runners.js`；保存路径 diff grep Runner/探测；文案 grep | 0 | 见第 8 节 | `static-boundary-checks.log` |
| 22 | 清理 | `fr002-platform.sh stop`；`git worktree remove --force` ×2 + `prune`；`docker rm -f agentflow-test-mysql`；删除 `.test-env/gocache2` | 0 | 见第 10 节 | — |

## 6. 用例执行结果（AC → 证据映射）

「上游」列为本节点在隔离环境**重新执行**并通过的上游用例；「黑盒」列为本节点真实平台用例。前端相关 AC 的 webtest 证据来自本轮 webtest 全量（759/759），前端源码相对第 1 轮字节一致。

| AC | 上游测试（本轮复跑） | 本节点黑盒 e2e | 结论 |
| --- | --- | --- | --- |
| AC-01 创建选 Microsandbox 重开回显 | Go `TestFR002LoopAndRepoMicrosandboxSelectionHTTP/AC-01`；webtest `microsandbox-selection`、`sop-sandbox-selection` | `AC-01/AC-06` | 通过 |
| AC-02 切换沙箱其他配置不变 | 同上 | `AC-02` | 通过 |
| AC-03 仓库首选保存/修改/清空/回显 | Go `AC-03`；webtest | `AC-03/AC-15` | 通过 |
| AC-04 他项目已共享可选 | Go `AC-04`；webtest | `AC-04/AC-05` | 通过 |
| AC-05 他项目私有不可见、直调拒绝、原配置不变 | Go `AC-05` | `AC-04/AC-05`、`R1.9/NFR-002` 权限矩阵 | 通过 |
| AC-06 无就绪机器可保存、提示一致 | Go `AC-06`；webtest `R1.6/NFR-001` | `AC-01/AC-06`（`runner_microsandbox` 计数 0） | 通过 |
| AC-07 三种共享场景确认后同时保存 | Go R2.1-R2.3；webtest | `AC-07/R2.8`（未确认 409 零写入；确认后 LOOP 与沙箱同时 `shared:true`） | 通过 |
| AC-08 取消无变更、保留输入 | webtest | 服务端侧由 R2.8 覆盖 | 通过 |
| AC-09 无共享权限拒绝并精确提示 | Go R2.5；webtest | `AC-09/R2.5`（403 逐字） | 通过 |
| AC-10 任一写入失败两者保持原状 | Go `TestPutWorkflowWithSandboxSharingRollback`；`TestPutSandboxWithGuard`「guard error leaves sandbox unchanged」 | `AC-10`（**MySQL** 触发器 3 处故障注入回滚） | 通过 |
| AC-11 LOOP 取消共享不改沙箱 | Go `AC-11` | `AC-11/AC-12` | 通过 |
| AC-12 被共享 LOOP 引用禁取消共享、新文案（**含 NFR-003 并发**） | Go `AC-12` 顺序用例；**新增 `TestFR002ConcurrentShareAndUnshareMySQL`**：`cdc0c65b` RED → `b60027a5` 5 次 × 60 轮 GREEN | `AC-11/AC-12` 顺序 409 逐字；**`MySQL row-lock path` 8 轮通过**；TCP 竞态 60 + 160 轮 0 不一致 | **通过（顺序 + 并发）** |
| AC-13 失效引用展示禁用原 ID、修复前禁保存 | Go `TestFR002InvalidSandboxReferenceHTTP/R3.3`；webtest | `AC-13/R3.3` | 通过 |
| AC-14 编辑期间失效拒绝保存 | Go R3.5；webtest | `AC-14/R3.5` | 通过 |
| AC-15 LOOP 与仓库独立 | Go `AC-15` | `AC-03/AC-15` | 通过 |
| AC-16 新建默认 | webtest | `AC-16/D4` | 通过 |
| AC-17 Docker/系统轻量隔离回归 | Go 参数化 docker/native | `AC-17`；既有 e2e `10-catalog` 11/11 | 通过 |
| AC-18 定时任务零新增 | `internal/schedule ok`；`internal/repo` 含 `shared_schedule_assets_test.go` 在 SQLite 与 MySQL 全量中通过；webtest schedule 用例通过 | 静态：返工 diff 与 FR-002 diff 均不含定时任务/迁移/seed 文件 | 通过 |
| 回归补充 | — | `Regression`：clone 保持私有并保留沙箱；过期 revision → 409；`confirmShareSandbox` 不回显不落库 | 通过 |
| 返工新增：锁错误失败关闭 | `TestMySQLPutSandboxWithGuardLockErrorFailsClosed` ×3 GREEN（`e3854d00` RED） | — | 通过 |

## 7. 缺陷、观察与环境受阻项

### 7.1 D-01（第 1 轮，中）· 并发「随 LOOP 共享沙箱」与「取消沙箱共享」不一致 —— **本轮已修复并复测通过**

- **返工修复核对**（代码阅读 + 真实执行）：`internal/httpapi/catalog.go` 沙箱 PUT 的 `SandboxReferences` 读取、Q15/Q19 驱动切换阻塞、AC-12 共享 LOOP 引用、Q6 共享定时任务、Q21 影响确认与 `PutSandbox` 全部移入 `h.repo.PutSandboxWithGuard(v, guard)` 闭包；`internal/repo/sandbox_selection.go` 的 `PutSandboxWithGuard` 在单事务内先 `sandboxForUpdate`（MySQL `FOR UPDATE`）锁沙箱行并重读 `locked` 状态，再以绑定 `tx` 的 `txCatalog` 执行守卫，最后 `PutSandbox`；三个沙箱校验事务统一 `READ COMMITTED`。检查顺序、中英文案、状态码、`code`/`blockers`/`impact` 字段与修复前逐行一致（diff 核对）；`txCatalog` 的 `Sandbox`/`SandboxReferences`/`Workflows`/`ScheduleJobs` 均经 `deps.DB = tx`（`deps` 仅含 `DB` 字段，已核对结构体）。
- **修复有效性的独立证据**：
  - Go 测试 `TestFR002ConcurrentShareAndUnshareMySQL` 在修复前 `cdc0c65b` 上 **RED**（round 0/1 `invariant violated`），在 `b60027a5` 上 **GREEN ×5**（300 轮）。
  - 黑盒 e2e `MySQL row-lock path`（第 1 轮失败）本轮通过；全套 15/15。
  - 真实平台 TCP 并发：60 轮 + 160 轮共 220 轮，终态全部满足「`LOOP.shared && LOOP.sandboxProfileId==S` ⇒ `S.shared`」。观察到的三种交错均可解释为串行结果：共享先提交 → 取消共享 409（逐字文案）；取消共享先提交 → LOOP 保存 409 `sandbox-share-confirmation-required`（modeB）或对私有沙箱的无操作 200 后再共享（modeA）。
- **结论**：AC-12 与 NFR-003 在并发场景下成立，D-01 关闭。

### 7.2 O-1（低，第 1 轮遗留）· 平台管理员对「平台全局私有沙箱」的联动共享分支不可达 —— **未处理，不阻塞**

`internal/repo/sandbox_selection.go` 中 `profile.ProjectID != projectID` 先于 `canShareSandbox` 判定即返回 403，handler 的平台管理员分支不可命中。返工未改动该段代码（上游标注为可选项）。平台全局私有沙箱无法经 API 创建，仅影响历史数据。建议后续统一语义或加注释；不影响本轮验收。

### 7.3 环境受阻 / 与本次改动无关的失败项（均有基线或聚焦重跑证据）

| 用例 | 原因 | 证据 |
| --- | --- | --- |
| `internal/httpapi` `TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands` | 无 Chromium（执行器环境） | 第 1 轮已在干净 `babb1887` 复现同名失败；本轮错误文案相同 |
| `internal/repo`(MySQL) `TestMySQLReadsObserveExternalChangesWithoutReload` | 既有缺陷 | 本轮 HEAD 与 `babb1887` worktree **均失败** |
| `internal/repo`(MySQL) `TestMySQLPlatformRunAdmissionConcurrentAcrossStores`、`TestMySQLProjectRunAdmissionStartedOutcomesAndFIFO`、`TestMySQLConversationWorkspacesDoNotHoldSOPSlots`、`TestMySQLAutoAssignAdmissionConcurrentAcrossTargets` | 准入调度时序敏感（全量顺序下偶发；一轮干净 DB 聚焦运行亦失败一次） | HEAD 聚焦重跑 **3/3 通过**、基线通过；FR-002 diff 不含任何 admission 文件（`git diff --stat babb1887 HEAD -- internal/repo/` 过滤为空）；与 FR-006 范围相关而非本需求 |
| `TestAssistantGenerationReplyRejectsCancelledAndReplacedWriters`、`TestMySQLChatOriginsAndClarifySessions` | 第 14 项运行被超时杀死后残留的 DB 状态 | 干净 DB 重跑通过 |
| `webtest` `conditional-routing-integration` 1 项 | 既有跳过（需 `LOOPFORGE_ROUTING_TEST_URL`） | 与第 1 轮一致 |
| 第 1 轮记录的其余 10 个 Go 环境用例（`/var/tmp` 只读 ×7、git 环境 ×2、runner Chromium ×1） | 本轮未重跑全量 `go test ./...`（返工仅触及 `internal/repo`、`internal/httpapi`，两包已全量跑）；相关包未被返工触碰 | 第 1 轮 `go-baseline-failing-tests.log` |

### 7.4 本节点未修改任何代码

本轮未发现需要本节点修复的缺陷；所有验证均针对上游提交 `b60027a5` 原样执行。

## 8. 回归与边界核对结果

- 返工 diff（`cdc0c65b..HEAD`）仅 6 个 Go 文件，无前端、迁移、定时任务、`cmd` 改动；FR-002 全量 diff（`9d4af758..HEAD`）21 个文件，保护路径过滤为 **NONE**。
- FR-004 依赖：`git diff --stat babb1887 9d4af758 -- internal/runner web/app/runners.js` 为空（零回退）；FR-001 测试（`TestSandboxMicrosandbox*`、`dockerfile_check_test`、`sandbox_switch_test`）在 `domain`/`httpapi` 复跑中通过。
- NFR-001：保存路径 diff 零 `RunnersRepo`/`runner_microsandbox`/探测/`setInterval`；黑盒在 `runner_microsandbox` 为空时保存成功。
- NFR-002：权限矩阵、他项目私有 ID 不泄露、仓库特权沙箱 400、Microsandbox `privileged:true` 资产层 400 在真实平台通过；日志无令牌字符串。
- NFR-003：事务原子性（AC-10 MySQL 触发器 3 处注入）通过；**并发取消共享一致性本轮通过**（7.1）；锁错误失败关闭通过。
- NFR-004 / AC-18：`internal/schedule ok`、webtest schedule 用例通过、`shared_schedule_assets_test.go` 在 SQLite 与 MySQL 全量中通过；静态核对零定时任务改动。

## 9. 未验证范围

1. 真实 Microsandbox 执行机器 / 镜像构建 / VM 运行（需求明确不涉及）。
2. 浏览器端人工走查与 `hui-select` 对 `option.disabled` 的真实渲染（webtest 以 jsdom 断言）。
3. `e2e/local.sh all` 的 Playwright UI 套件与需模型凭据/容器运行时的 e2e（`30-runs`、`40-model` 等）。
4. Chromium 相关 2 个 `httpapi` 用例（环境受阻，基线同失败）；本轮未重跑全量 `go test -p=16 ./...`，第 1 轮记录的其他 10 个环境用例未重新执行（所在包未被返工触碰）。
5. MySQL 全量矩阵中的 4 个准入类用例在顺序执行下的稳定性（非本需求范围，聚焦重跑通过）。
6. 上游独立 `test_case.md`/`review.md` 不存在，无法逐条执行其用例；以 design 追踪表与 plan 用例清单替代并逐项映射。

## 10. 证据位置与清理

- 本轮日志：工作区 `.test-env/logs2/`（`build-chatbot.log`、`go-mod-verify.log`、`go-build.log`、`go-vet.log`、`gofmt-changed.log`、`go-domain-repo-web.log`、`go-httpapi-full.log`、`go-schedule.log`、`go-mysql-concurrency-httpapi.log`、`go-mysql-lock-timeout.log`、`go-mysql-concurrency-RED-on-cdc0c65b.log`、`go-mysql-lock-timeout-RED-on-e3854d00.log`、`go-test-mysql-full.log`、`go-test-mysql-7failers-freshdb.log`、`go-test-mysql-admission-head-run{1,2,3}.log`、`go-test-mysql-5failers-baseline.log`、`fr002-e2e.log`、`fr002-race-probe.log`、`fr002-rework-race-verify.log`、`e2e-api-10-catalog.log`、`webtest-full.log`、`static-boundary-checks.log`、`phase1.log`）。
- 第 1 轮日志保留在 `.test-env/logs/`（含基线对比证据 `go-baseline-failing-tests.log`、`fr002-race-probe.log` 修复前 14/30 不一致记录）。
- 脚本：`.test-env/fr002-platform.sh`、`.test-env/fr002-e2e.test.mjs`、`.test-env/fr002-race-probe.mjs`、`.test-env/fr002-rework-race-verify.mjs`、`.test-env/phase1.sh`。
- 清理结果：黑盒平台进程已终止；容器 `agentflow-fr002-mysql`、`agentflow-test-mysql` 已删除（`docker ps -a` 为空）；RED/基线 worktree 已 `git worktree remove --force` 并 `prune`（`git worktree list` 仅主检出）；`.test-env/run`（含令牌文件）与 `.test-env/gocache2` 已删除；`web/native-chat` 与 `webtest/node_modules` 为 gitignore 的本地构建/依赖目录，保留在工作区；`LoopForge/` 工作树干净、HEAD 仍为 `b60027a5`、未推送、未建 PR、未合并。

## 11. 结论与后续建议

- 第 1 轮返工要求 1（修复 D-01）与 2（补充真实 MySQL 并发测试并更新 NFR-003 证据）**已完成并经本节点独立验证**；要求 3（O-1，可选）未处理，维持为低优先级观察项。
- 本节点终态：**pass**。后续节点可按 plan 7.3 向 `dev` 发起 PR（描述注明包含/依赖 PR #3 FR-001、保留 FR-004、目标分支 `dev`），不自动合并。
- 建议在 PR 描述中保留 O-1 说明；建议平台侧为执行器补充 Chromium 与可写 `/var/tmp` 以消除基线环境受阻项。
