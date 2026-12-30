# Test Report · FR-004 执行机器 Microsandbox 就绪探测与状态展示（SPEC v0.5）

- 需求身份：`loop-forge-fr-004-microsandbox-readiness-v05`（P0 · SPEC v0.5 · 2026-12-30）
- 验证节点：全栈开发 LOOP-测试验证（独立于上游 implement 节点，未采信上游结论，全部结果来自本轮真实执行）
- 被测代码：`./LoopForge` 分支 `feature/requirement-5-20261229-1652`，上游终态提交 `9cec74a`（基线 `dev` = `cff1ac3`，PR #5 open，未合并）
- 本节点代码改动：**1 个本地提交 `ce45c68`**（修复验证中发现的缺陷 D-1，见 §8；仅在本地分支，**未推送**，未改动 `dev`）
- 报告日期：2026-12-30

## 1. 结论

**部分验证通过（有条件通过）**：上游实现 `9cec74a` 在真实构建、单元/集成/接口/前端测试与黑盒端到端验证中，除 **1 个本节点发现并已修复的缺陷（D-1，major）** 外，未发现与 SPEC v0.5 / design / plan 不符的问题；修复后全部相关套件复测通过。所有失败项均为基线 `cff1ac3` 上同样失败的环境预存在用例（无 Chromium、git index.lock、MySQL 准入并发），与本需求无关，已逐一在基线 worktree 对照复现。

- 已验证范围：R1（R1.1–R1.8）、R2（R2.1–R2.5）、R3（R3.1–R3.6）、R4（R4.1–R4.5）、R5（R5.1–R5.5）、移除需求、NFR-001～004、Q19/Q21/Q22 暂拟方案行为。
- 未验证/受阻范围：见 §9（Chromium 浏览器用例、`-race`、`make`、`web.zip` 像素比对、chatbot vitest 未重跑、真实 `msb` 二进制未安装）。
- 需要人工关注：D-1 修复提交 `ce45c68` 尚未推送，PR #5 远端 head 仍为 `9cec74a`；需由 implement 节点或人工将该提交推送/并入 PR #5 后再做代码验收。

## 2. 上游产物清单与核对

| 产物 | 路径（`.agentflow/inputs/…`） | sha256 核对 | 读取 | 用途 |
| --- | --- | --- | --- | --- |
| requirement.md（SPEC v0.5） | `agent-mxirq69c-37yk/requirementmd.md` | 一致（`bbb333…2b02`） | 已读全文 | 验收标准、场景、NFR 的权威依据 |
| design.md | `agent-mxirrfvb-na1o/designmd.md` | 一致（`f87865…38c22`） | 已读全文 | 接口契约、`online_seq` 纪元、部分更新矩阵、固定脱敏文案 |
| plan.md | `agent-my000ieb-87vp/planmd.md` | 一致（`a1e3c6…b3538`） | 已读全文 | 测试落点与验证命令 |
| approval ×2（decision.md） | `approval-mxirqkiw-6uy5/`、`approval-mxirrn2e-trg3/` | 一致（`98fef5…9915`） | 已读 | 人工批准继续 |
| implement.md / implementation.md | `implement/implement.md`、`implement/implementationmd.md` | 一致（`baf2a3…b7fd`，两者内容相同） | 已读全文 | 上游自述的实现与测试记录（仅作对照，不作依据） |
| repository-patch（LoopForge） | 工作区 `./LoopForge` | — | `git diff cff1ac3…HEAD`（22 文件，+3869/−86） | 被测代码 |
| test_case.md / review.md | — | — | **不存在** | 上游未提供独立用例文件与评审报告；本节点依据 requirement/design/plan 自建用例映射（§6）与黑盒场景（§7） |

核对结果：需求范围、验收标准、接口契约（`POST /runners/microsandbox/report`、`onlineSeq`、`microsandbox` 视图七字段 + `support/countedReady/epochValid`、`microsandboxReady`、平台 `readyCount/poolOnline/nodePresent`）在 requirement → design → plan → 实现之间一致；Q19/Q21/Q22 均按「暂拟方案」实现并保留待确认标记，与本轮验证断言一致。未发现产物互相矛盾。

## 3. 独立测试环境

| 项目 | 配置 |
| --- | --- |
| 执行器 | Linux 7.3.9-300.fc45 x86_64，8 CPU / 19 GB，宿主负载较高（load 5–10，与他人共享） |
| 工具链 | go1.26.12 linux/amd64；node v24.24.0；npm 11.21.3；Docker Engine 29.10.2（daemon 可用）；**无** `make`、`gcc`、`chromium`/`google-chrome`、`mysql` 客户端 |
| Go 缓存 | `GOCACHE=/tmp/agentflow-gocache`（Makefile 约定路径，本轮新建，测试后已删除） |
| 前端依赖 | `npm --prefix webtest ci`（124 包，按 lockfile 重装，`node_modules` 为 gitignore 目录） |
| 嵌入产物 | `web/native-chat`（chatbot 构建产物，gitignore）沿用工作区已有版本；`git diff cff1ac3 HEAD -- chatbot` 为空，chatbot 源码未变 |
| 数据库（单元/集成） | SQLite（`OpenTest`，仓库默认）；MySQL 8.0.46 通过临时容器 `mysql:8.0`（`127.0.0.1:33368`，每次使用全新容器，用后销毁） |
| 黑盒环境 | 临时 MySQL `127.0.0.1:33367` + 从本检出版本构建的 `agentflow`（`127.0.0.1:18097`）与 `agentflow-runner` 二进制 + 伪 `msb`/`docker` shim（PATH 前置）+ 种子用户/API token/项目（§7） |
| 隔离措施 | 全部端口、容器名、临时目录（`/tmp/agentflow-verify-*`）均带随机后缀；不连接任何生产/共享服务；未修改执行器全局配置；敏感值（session secret、API token）仅存在于进程环境与已销毁的临时目录，未写入报告与日志 |
| 清理 | 所有临时容器已 `docker rm -f`；平台/Runner 进程已终止；`/tmp/agentflow-verify-*`、`/tmp/loopforge-baseline-cff1ac3`（基线对照 worktree，已 `git worktree remove`）、`/tmp/agentflow-gocache`、`/tmp/msb-src-check` 已删除；`docker ps -a` / `ss -ltnp` / `pgrep` 复核无残留 |

## 4. 测试范围与策略

1. **构建与静态检查**：`go build ./...`、`go vet`、`gofmt -l`、`git diff --check`、移除需求与结构约束的静态检索。
2. **Go 单元/集成/接口测试**：改动包 `internal/domain`、`internal/repo`、`internal/engine`、`internal/httpapi`、`internal/runner`、`web` 全量；Microsandbox 相关用例单独 `-v` 运行以记录用例名；`internal/repo` 另在 MySQL 8.0 上全量运行（`make test-mysql` 等价命令，超时放宽到 20m 以避免 Makefile 180s 导致的截断）。
3. **前端测试**：`webtest` 全量（`node --test`，jsdom `loadApp`），含新增 `runners-microsandbox.test.mjs` 与 `i18n-runners`、`i18n-english-surface` 回归。
4. **迁移脚本**：`migrations/061_runner_microsandbox.sql` 在 AutoMigrate 之后的库上重复执行两次（幂等），并在独立空库/仅有 `runners` 表的库上单独执行（运维手动手径）。
5. **黑盒端到端（本节点独立设计，上游没有）**：用真实 `agentflow-runner` 二进制 + PATH 伪 `msb`/`docker` 脚本对接真实平台与 MySQL，覆盖 R1/R2/R3/R5/NFR-002 的跨层行为，包括 60 秒真实周期、失败撤销与恢复、离线历史与重连纪元、直接上报 API 的鉴权/校验/旧报告忽略、旧 Runner 兼容、不支持平台、蜜罐不泄露、固定命令 argv 契约。
6. **基线对照**：所有失败用例在 `cff1ac3` 基线 worktree 上单独重跑，确认是否预存在。

## 5. 执行记录（实际命令与退出码）

所有命令在 `./LoopForge` 执行（除注明）。日志位于工作区根目录 `docs/spec/evidence/`。

| # | 用途 | 命令 | 退出码 | 结果 / 日志 |
| --- | --- | --- | --- | --- |
| B-1 | 编译全部包 | `GOCACHE=/tmp/agentflow-gocache go build ./...` | 0 | 通过 |
| B-2 | 静态检查 | `go vet ./internal/domain ./internal/repo ./internal/engine ./internal/httpapi ./internal/runner ./web` | 0 | 无输出 |
| B-3 | 格式 | `gofmt -l` 改动包 | 0 | 列出 4 个**未被本分支改动**的文件（`analytics.go`、`knowledge_usage.go`、`evolution_*_test.go`），预存在，与本需求无关 |
| B-4 | 空白 | `git diff --check cff1ac3 HEAD` | 0 | 干净 |
| B-5 | 移除需求/结构约束检索 | `grep` 改动源码中的 KVM / JSON 分项 / 300s / 手动重检 / docker build·export / sudo·Credential；`RunnerVersion` 在 `internal/runner/microsandbox.go`；新文件 receiver；卫星表无 `runner_version` 列 | 0 | 仅命中注释「no sudo, no Credential override」；其余均无命中，符合预期 |
| G-1 | Go：engine + httpapi + runner 全量 | `go test -p=4 ./internal/engine ./internal/httpapi ./internal/runner -count=1 -timeout=12m` | 1 | 4 个失败，全部为环境预存在（见下表）；`go-test-engine-httpapi-runner.log` |
| G-2 | Go：domain + repo + web | `go test ./internal/domain ./internal/repo ./web -count=1 -timeout=10m` | 0 | `ok` ×3；`go-test-domain-repo-web.log` |
| G-3 | Go：Microsandbox 相关用例 `-v` | `go test ./internal/{domain,repo,engine,httpapi,runner} -run 'Microsandbox\|OnlineSeq\|SupportMicrosandbox\|LegacyRunner\|RunnerHeartbeat\|RegisterRunner\|Offline\|PoolCandidates' -v` | 0 | 62 条 PASS，0 FAIL；用例名见 `go-test-microsandbox-verbose.log` |
| G-4 | MySQL：repo 全量（`make test-mysql` 等价，DSN 指向临时容器） | `AGENTFLOW_TEST_MYSQL_DSN=… go test -p=1 ./internal/repo/ -count=1 -timeout=20m -v` | 1 | 526 PASS / 5 FAIL，5 个失败与基线一致（下表）；`go-test-repo-mysql-full-fresh.log` |
| G-5 | MySQL：Microsandbox 子集 | `… go test -p=1 ./internal/repo/ -run 'Microsandbox\|RunnerHeartbeat\|RegisterRunner\|Offline' -v` | 0 | 8 PASS；`go-test-repo-mysql-microsandbox.log` |
| G-6 | 基线对照（SQLite） | 在 `cff1ac3` worktree 重跑 G-1 的 4 个失败用例 | 1 | 4 个同样失败 → 预存在 |
| G-7 | 基线对照（MySQL） | 在 `cff1ac3` worktree 重跑 G-4 的 5 个失败用例（同一容器） | 1 | 5 个同样失败 → 预存在；`go-test-repo-mysql-baseline-5failures.log` |
| W-1 | 前端依赖 | `npm --prefix webtest ci --no-audit --no-fund` | 0 | 124 包 |
| W-2 | 前端定向 | `node --test tests/runners-microsandbox.test.mjs tests/i18n-runners.test.mjs tests/i18n-english-surface.test.mjs` | 0 | 54 PASS / 0 FAIL；`webtest-microsandbox-targeted.log` |
| W-3 | 前端全量 | `npm --prefix webtest test` | 0 | tests 746 / pass 745 / fail 0 / skipped 1；`webtest-full.log` |
| M-1 | 迁移 061 幂等（AutoMigrate 之后） | `mysql agentflow < migrations/061_runner_microsandbox.sql` ×2 | 0 / 0 | 两次均 exit 0；`evidence/e2e/migration-061-run{1,2}.out`、`schema-after-061.txt` |
| M-2 | 迁移 061 独立执行 | 仅 `runners(id)` 的库执行 ×2；空库执行 ×1 | 0 / 0 / 0 | 新增 `online_seq` 列与 `runner_microsandbox` 表（10 列、无 `runner_version`），重复执行无变化；`migration-061-standalone.txt` |
| E-1 | 黑盒端到端（真实 runner + 平台） | `bash docs/spec/evidence/e2e/microsandbox-e2e.sh ./LoopForge ./docs/spec/evidence/e2e` | 0（第 3 次） | 26 项检查全部 PASS；`e2e/driver-stdout.log`、`e2e/e2e-scenarios.log`、`e2e/platform.log`、`e2e/shim-invocations.log` |

**G-1 / G-4 失败用例与基线对照：**

| 用例 | 包 | 失败原因 | 基线 `cff1ac3` |
| --- | --- | --- | --- |
| `TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock` | engine | `git update-index`：`.git/index.lock` 已存在（执行器 git 环境） | 同样失败 |
| `TestMainBotBrowserStartsAndDrivesRunBrowser` | httpapi | 「Chromium 不可用」 | 同样失败 |
| `TestBrowserStreamPushesFramesAndRunsCommands` | httpapi | 浏览器流 i/o timeout（无 Chromium） | 同样失败 |
| `TestRunnerStartsPanelBrowserInRunSandbox` | runner | 「Chromium 不可用」 | 同样失败 |
| `TestMySQLReadsObserveExternalChangesWithoutReload` | repo(MySQL) | 基线预存在 | 同样失败 |
| `TestMySQLPlatformRunAdmissionConcurrentAcrossStores` | repo(MySQL) | 基线预存在 | 同样失败 |
| `TestMySQLProjectRunAdmissionStartedOutcomesAndFIFO` | repo(MySQL) | 基线预存在 | 同样失败 |
| `TestMySQLConversationWorkspacesDoNotHoldSOPSlots` | repo(MySQL) | 基线预存在 | 同样失败 |
| `TestMySQLAutoAssignAdmissionConcurrentAcrossTargets` | repo(MySQL) | 基线预存在 | 同样失败 |

说明：第一次 MySQL 全量运行使用 Makefile 同级的 300s 超时被截断（`panic: test timed out`），且残留数据使第二次运行多出 3 个「disposable database contains unrelated queued runs」类失败；随后在**全新容器**上以 20m 超时完整重跑（G-4），仅剩上述 5 个基线失败。G-4 为最终有效结果。

## 6. 需求 / 场景 → 用例 → 结果矩阵

「单测/集成」列均为本轮 G-1～G-5 实际执行并通过的用例（名称见 `go-test-microsandbox-verbose.log`）；「前端」列为 W-2/W-3；「黑盒」列为 E-1（§7）。

| 需求 / 场景 | 单测 / 集成（Go） | 前端 | 黑盒 | 结果 |
| --- | --- | --- | --- | --- |
| US-001 / R3.1 门槛 0.13.9 / 0.14.0 / 0.14.1 / 缺失 / 不可解析 | `TestRunnerSupportMicrosandboxAndClassification/*` | `R4.4 …`、`R4.1 …` | G1/G2（0.13.9 真实注册→`runner_outdated`） | 通过 |
| R3.4 平台判定（linux amd64/x86_64/arm64/aarch64 ✓，darwin/windows ✗） | `TestMicrosandboxPlatformSupported`、`…/platform_priority_*` | `R4.4` | G3（darwin/arm64→`unsupported_platform`，不计入） | 通过 |
| R1 固定四命令、无 shell/sudo | `…/fixed_command_argv_contract` | — | S1（shim 记录的 argv 精确为 4 条，各 8 次，无其他命令） | 通过 |
| R1.1 / R1.6 / R4.5 / Q19 环境通过、版本未知 | `…/R1.1_pass_with_unknown_versions`、`…/R1.6_invalid_or_timeout_versions_stay_unknown_while_other_kept`、`TestNormalizeMicrosandboxVersion` | `R4.5 …` | H1/H2（新 runner `msb --version` 乱码→`msbVersion=null`、`dockerVersion=26.1.4`、`ready=true`、计数 2） | 通过（**D-1 修复后**） |
| R1.2 msb 未就绪 → 固定指引 | `…/R1.2_*`、`TestBuildMicrosandboxMessage` | `R4.2 …` | C1（`message` 含 msb 指引） | 通过 |
| R1.3 / R1.7 Docker 不可用 / 超时 / 无法执行 | `…/R1.3_*`、`…/R1.7_*` | `R4.2 …` | B1（`docker info` 非零→`dockerReady=false`、Docker 指引、msb 版本保留） | 通过 |
| R1.4 两项通过 + 版本齐全，无最低版本 | `…/R1.4_*` | — | A1（`msb 0.8.7` 格式→`msbVersion=0.8.7`、`dockerVersion=26.1.4`、`ready=true`） | 通过（**D-1 修复后**） |
| R1.5 / Q21 不支持平台跳过四条命令 | `…/R1.5_unsupported_platform_skips_all_4_commands` | `R4.4` | —（黑盒主机为 linux/amd64，无法伪造 GOARCH；由单测覆盖） | 通过 |
| R1.8 / R4.2 双失败保留两版本、两条指引 | `…/R1.8_*` | `R4.2 both checks fail …` | C1（`message` = 两指引 `\n` 拼接，两版本保留） | 通过 |
| R2.1 失败即撤销（无宽限）、恢复即恢复、计数同步 | `TestMicrosandboxEndToEndRecoveryNoGraceAndHoneypot`（含 301s 无宽限） | `R2.2 …` | B1/B2 → D1（60s 周期内撤销→恢复，`microsandboxReady` 1→0→1） | 通过 |
| R2.2 离线保留历史、退出计数；重连需新纪元结果 | `TestRunnerMicrosandboxSplitVersionsAndOfflineEpoch`、`TestMicrosandboxReconnectViewEpochValidAndRegisterVersionMerge`、`…/StaleRoundDiscarded…` | `R4.3/R5.4 …`、`R2.2 … epochValid=false` | F1（离线保留 `checkedAt`/版本、`countedReady=false`）、F2（重连后 `onlineSeq` 递增、新 `checkedAt`、重新计数）、F3（旧纪元报告被忽略） | 通过 |
| R2.3 启动/注册立即探测 + 60s 周期 + 单飞 + 版本不阻塞 | `TestMicrosandboxProberIntervalSingleFlightAndNonBlocking`、`TestMicrosandboxStartBeforeFirstHeartbeatStillTicksEveryInterval`、`TestMicrosandboxHeartbeatSnapshotEpochAndClientReport` | — | shim 时间戳：注册后 0s 立即探测，之后 18:43:09 → 18:44:09 → 18:45:09 严格 60s | 通过 |
| R2.4 15s 纯 GET 轮询、无手动重检 | — | `R2.4/R2.5/R5.5 …`、`R5 … no recheck button or KVM text` | G5（`capabilities.microsandbox-readiness=true` 静态声明） | 通过 |
| R2.5 / R5.5 切项目丢弃迟到响应 | — | `R2.4/R2.5/R5.5 …` | — | 通过 |
| R3.2 版本更新 / 重复心跳 / 旧报告不覆盖 | `TestRunnerMicrosandboxPartialUpdateAndLateReports`、`TestRunnerMicrosandboxFutureCheckedAtRejectedAndCrossEpochAccepted` | — | E3（旧纪元成功报告 200 但不恢复）、E3b（更早 `checkedAt` 不生效）、E3c（重复报告不刷新 `checkedAt`）、E4（仅版本更新不改就绪/`checkedAt`/`message`） | 通过 |
| R3.3 版本分次返回 | `TestRunnerMicrosandboxSplitVersionsAndOfflineEpoch` | — | E4 | 通过 |
| R3.5 旧 Runner 缺报仍可注册/心跳 | `TestLegacyRunnerCompatAndSessionTokenReplacement` | — | G1（0.13.9 注册 200 + `onlineSeq`，心跳 200） | 通过 |
| R3.6 按身份持久化、同名隔离、无 `runner_version` 列 | `TestRunnerMicrosandboxIdentityIsolationAndConcurrency`、`TestRunnerMicrosandboxSchemaHasNoRunnerVersion`、`TestRegisterRunnerBumpsOnlineSeqAndPreservesSatellite` | — | M-1/M-2（`SHOW CREATE TABLE runner_microsandbox` 无 `runner_version`） | 通过 |
| 上报端点鉴权与校验 | `TestMicrosandboxReportAuthValidationAndTokenRotation`、`TestValidateMicrosandboxReportBoundaries` | — | E1（401×2）、E2（400×5：`onlineSeq=0`、残缺三元组、未来 48h、非法版本 IP、仅 `message`） | 通过 |
| R4 卡片六档优先级 / 位置 / 悬停 / 离线历史 / 权限指引 / Q22 | `TestMicrosandboxViewEpochValidFlag`、`TestBuildPlatformMicrosandboxView` | `R4.4`、`R4.1`、`R4.2`、`R4.3/R5.4`、`R4.5`、`English mode renders sanitized English guidance…` | — | 通过 |
| R5 / R5.3 范围、去重、满载计入、权限 | `TestMicrosandboxProjectSummaryPermissionsAndDedup` | `R5 summary …` | A2（所有者项目 `microsandboxReady=1`）、G4（加入旧版与不支持机器后仍为 1） | 通过 |
| R5.1 / R5.2 平台 0/1 不拼接、切点同快照 | `TestMicrosandboxPlatformNodeSwitchAndSplitPass`、`TestMicrosandboxPoolCandidatesScope` | `R4.3/R5.4 offline … all-offline platform pool` | —（黑盒未配置云池；由 Go 集成测试覆盖） | 通过 |
| R5.4 自动分配关闭隐藏汇总、平台全离线 | — | `R5 … hidden when auto-assign off …`、`R4.3/R5.4 …` | — | 通过 |
| 移除需求（KVM/运行时/JSON、构建导出、300s 宽限、手动重检、独立异常） | `TestMicrosandboxEndToEndRecoveryNoGraceAndHoneypot`（无宽限） | `R5 … no recheck button or KVM text` | B-5 静态检索无相关命令/端点 | 通过 |
| NFR-001 10s/60s/30s/15s、单飞、版本不阻塞 | 见 R2.3 行 | 15s 轮询用例 | 60s 周期实测；10s 预算由单测注入慢命令验证（黑盒未注入慢命令） | 通过 |
| NFR-002 固定命令、不提权、脱敏、按权限 | `TestMicrosandboxHoneypotNoSecretLeak`、E2E 蜜罐 | `R4.2 … sanitized hover`、英文无中文 | A3/A4（API JSON、runner 日志无 `SECRET-HONEYPOT-123`/`192.168.77.77`）、`platform.log` 检索为 0 命中、S1（无 sudo/shell） | 通过 |
| NFR-003 可靠性（任务不中断、迟到/旧会话） | `TestMicrosandboxEndToEndRecoveryNoGraceAndHoneypot`（运行中任务全程 `running`）、`TestDaemonHeartbeatCarriesMicrosandboxSnapshotAndEpoch` | — | F1–F3 | 通过 |
| NFR-004 旧 Runner 兼容、无就绪机可保存 FR-001 资产、隔离行为不变 | `TestMicrosandboxEndToEndRecoveryNoGraceAndHoneypot`（`PUT /api/sandboxes` 200）、全量 `assets_test.go`/隔离回归随 G-1/G-2 通过 | — | G1/G2 | 通过 |
| Q19 / Q21 / Q22（暂拟方案） | 上述 R1.5、R4.5、schema 用例 | `R4.5`、`R4.4` | M-1/M-2、H1 | 采用暂拟方案，待确认（行为已锁定） |

## 7. 黑盒端到端验证设计（E-1）

- 脚本：`docs/spec/evidence/e2e/microsandbox-e2e.sh`（环境）+ `microsandbox-e2e.mjs`（场景），可重复执行；全程使用随机端口/容器名并在退出时清理。
- 环境：`mysql:8.0`（8.0.46）临时容器 → 从当前检出版本 `go build` 的 `agentflow`（`127.0.0.1:18097`，`AGENTFLOW_AUTH_REQUIRED=true`，仅绑定码注册）→ SQL 种子用户 900011（admin）+ API token + 项目 `verify-msb`（ownerId=900011）→ 真实 `agentflow-runner` 以 `--heartbeat 5s --auto-update=false` 启动，`PATH` 前置伪 `msb`/`docker`（记录每次 argv 到 `cmd.log`，由 `$WORK/mode` 控制失败/乱码），`msb doctor` 输出故意夹带蜜罐 `token=SECRET-HONEYPOT-123 internal=192.168.77.77`。
- 执行历史：第 1 次运行因脚本相对路径错误中止（环境部分成功，迁移幂等已验证）；第 2 次运行暴露 **D-1**（`msb --version` 真实输出格式 `msb <ver>` 被判为未知版本）以及脚本自身两处问题（`both_fail` 模式名未命中 shim 开关；项目 ownerId 未设置导致权限计数为 0 —— 后者为脚本问题，产品行为正确：无项目写权限的用户不计数）；修复 D-1 与脚本后第 3 次运行 **26/26 PASS**。

| 编号 | 场景 | 结果（第 3 次） |
| --- | --- | --- |
| A1 | 注册后立即探测；`ready=true`、两版本 `0.8.7`/`26.1.4`、`support=supported`、`message=""`、`epochValid=true`、`runnerVersion=0.14.0` | PASS |
| A2 | 所有者项目 `countedReady=true`、`microsandboxReady=1` | PASS |
| A3/A4 | 蜜罐不出现在 API JSON 与 runner 日志 | PASS |
| B1/B2 | `docker info` 非零 → 下个 60s 周期 `dockerReady=false`、Docker 指引、`checkedAt` 前进、msb 版本保留、计数 0 | PASS |
| E1 | 无/伪 Bearer → 401 | PASS |
| E2 | `onlineSeq=0`、残缺三元组、未来 48h `checkedAt`、非法版本（IP）、仅 `message` → 400 ×5 | PASS |
| E3/E3b/E3c | 旧纪元成功报告 / 更早 `checkedAt` / 重复当前失败报告 → 200 且状态、`checkedAt` 不变 | PASS |
| E4 | 仅 `dockerVersion` 更新 → 只版本变化（R3.2/R3.3） | PASS |
| C1 | 双失败 → `message` 为两条固定指引 `\n` 拼接，两版本保留 | PASS |
| D1 | 环境恢复 → `ready=true`、计数恢复 1 | PASS |
| F1 | 停止 runner + `POST /runners/disconnect` → 离线，历史 `checkedAt`/版本保留，`countedReady=false`，计数 0 | PASS |
| F1b | 重连后「在线但旧纪元」瞬态窗口 | 未捕获（探测在首次轮询前完成）；该路径由 `TestMicrosandboxReconnectViewEpochValidAndRegisterVersionMerge` 与前端 `epochValid=false` 用例覆盖，不计失败 |
| F2 | 重启（复用会话）→ `onlineSeq` 递增、新 `checkedAt`、重新计数 | PASS |
| F3 | 旧纪元（seqA）失败报告 → 被忽略，仍就绪 | PASS |
| G1/G2 | 旧 Runner 0.13.9 直接注册/心跳 200；卡片 `runner_outdated`、不计数 | PASS |
| G3/G4 | darwin/arm64 → `unsupported_platform`、不计数；汇总仍为 1 | PASS |
| G5 | `/api/bootstrap` `capabilities={"docker":true,"microsandbox-readiness":true}` | PASS |
| H1/H2 | 新 runner `msb --version` 乱码 → `ready=true`、`msbVersion=null`、Docker 版本已知、无修复指引、计入；汇总 2 | PASS |
| S1 | shim 记录的命令集合恰为 `msb doctor`、`docker info`、`msb --version`、`docker version --format {{.Server.Version}}`，各 8 次（注册即 1 次 + 7 个周期），无其他命令 | PASS |

## 8. 缺陷与修复复测

### D-1（major，US-002 / R1 / R1.1 / R1.6 / Q19）`msb --version` 真实输出被当作「无法解析」→ msb 版本在生产中恒为未知

- **现象**：真实 runner 对接平台时，伪 `msb --version` 输出 `msb 0.8.7`（与真实 CLI 一致，见下），API 返回 `msbVersion: null`；就绪判断与计数不受影响（符合 R1.6 的降级语义），但 US-002「分别看到 msb 和 Docker 的状态与版本」与 Q19 紧凑行显示 msb 版本在真实环境永不成立。
- **根因**：`domain.NormalizeMicrosandboxVersion` 要求整段输出是单一 semver token（`^v?\d+(\.\d+){1,3}…$`）。上游单测使用裸 `"0.9.0"` 作为假输出，并以 `{"msb version 0.9.0", "", false}` 固化了「拒绝带前缀输出」的行为，与 design 中「从 `msb --version` 输出提取版本 token」的描述不一致。
- **真实格式证据**：microsandbox 仓库 `crates/cli/bin/main.rs` 的 CLI 为 clap 4 `#[derive(Parser)]`，`#[command(name = "msb", version = embedded_version::version())]`，clap 默认 `--version` 输出为 `"<name> <version>"`（即 `msb 0.8.7`）。本轮于 2026-12-30 通过 GitHub raw 拉取该文件核对（临时目录已删除）。
- **最小修复（本节点，TDD）**：`internal/domain/runner_microsandbox.go` —— 在原有控制字符/长度检查之后，取单行输出最后一个空格分隔 token，再应用原有 semver 正则、IPv4 拒绝与前缀去除；多行（含 `\n`）、`token=SECRET`、IP、超长串仍被拒绝。`internal/domain/runner_microsandbox_test.go` 新增 `{"msb 0.8.7"→"0.8.7"}`、`{"msb 0.8.7\n"→"0.8.7"}`，并将 `{"msb version 0.9.0"}` 期望改为 `{"0.9.0", true}`。
- **复测**：RED（3 条新用例失败）→ 修复后 `go test ./internal/domain` GREEN；随后 G-1/G-2 口径的全部 6 个改动包重跑（`go-test-after-fix-full.log`）：`domain`/`repo`/`web` ok，`engine`/`httpapi`/`runner` 仅剩与修复前完全相同的 4 个环境预存在失败；黑盒 E-1 第 3 次运行 26/26 PASS（A1 `msbVersion=0.8.7`、H1 乱码仍为 `null`）；`gofmt`/`go vet` 通过。
- **提交**：`ce45c68`（本地，分支 `feature/requirement-5-20261229-1652`，作者与仓库配置一致，含 Co-Authored-By），**未推送**。
- **遗留建议**：若日后真实 `msb` 改为多行或带构建信息的版本输出，需同步调整提取规则；建议在 PR 中附上真实 `msb --version` 输出样例。

### 其他观察（非缺陷，供评审参考）

1. `msb doctor` 判定要求退出码为 0 **且** 输出含 `Host setup is ready`（design 明确如此）；SPEC 表格只写「输出包含即通过」。当前实现更严格，若真实 `msb doctor` 在输出 ready 文本时返回非零，会被判失败。建议在 SPEC 评审时确认。
2. 前端悬停/展开指引由前端按 `doctorReady/dockerReady` 用 `lfT` 重新生成（支持英文），中文文案为「请在执行机器上运行 msb doctor 检查环境」（无反引号），服务端 `message` 常量含反引号；两者语义一致，仅排版差异。
3. Runner 注册后与首次心跳响应（`onlineSeq` 由 0 变 1）各触发一次版本查询，shim 日志显示启动时版本命令连续执行两次（不重叠，符合「同类不重叠」），属可接受的冗余。
4. `migrations/061` 声明 `checked_at DATETIME(6)`，而 AutoMigrate 建表为 `datetime(3)`（上游记录为与仓库其他时间列一致而去掉 tag）。两种路径精度不同但互不冲突，幂等验证通过。
5. 黑盒中心跳间隔使用 5s（默认 30s）以加快状态传播；60s 探测周期未被改动，属真实周期实测。

## 9. 未验证范围与受阻项

| 项目 | 原因 | 影响 |
| --- | --- | --- |
| Chromium 浏览器用例（`TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands`、`TestRunnerStartsPanelBrowserInRunSandbox`）及 `e2e/public` 浏览器套件 | 执行器无 Chromium；基线同样失败 | 与 FR-004 无关；FR-004 前端行为由 jsdom `webtest` 覆盖 |
| `TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock` 及 MySQL 准入并发类 5 个用例 | 执行器 git index.lock / 基线预存在，基线复现一致 | 与 FR-004 无关 |
| `go test -race` | 无 `gcc`，`-race` 需要 cgo | 并发路径由高并发单测与黑盒验证覆盖，未做竞态检测 |
| `make test` / `make test-mysql` | 无 `make` | 已执行 Makefile 中的等价命令并记录（G-1/G-2/G-4） |
| `web.zip` 原型（`web/05-execution-runners-v2.js`、`05-microsandbox-v2.css`） | 不在工作区 | 未做像素级视觉比对；DOM 插入位置、文案与优先级由 webtest 断言 |
| chatbot vitest（上游 699 条） | chatbot 源码未被本分支改动（`git diff` 为空），与本需求无关 | 未重跑；仅沿用其构建产物供 httpapi embed 编译 |
| 真实 `msb` / Docker 二进制上的探测 | 执行器未安装 microsandbox；Docker 为真实宿主环境但为避免影响宿主，黑盒使用 shim | 固定命令 argv、超时与解析逻辑由单测 + shim 黑盒覆盖；真实 `msb doctor` 退出码语义见 §8 观察 1 |
| 云平台池（R5.1/R5.2 平台节点切换）黑盒 | 黑盒未配置 `AGENTFLOW_CLOUD_RUNNER_LABEL/PROJECTS` | 由 `TestMicrosandboxPlatformNodeSwitchAndSplitPass`、`TestMicrosandboxPoolCandidatesScope` 覆盖 |
| R1.5/Q21 黑盒（不支持平台跳过四命令） | 黑盒主机为 linux/amd64，无法伪造 `runtime.GOARCH` | 由 `…/R1.5_unsupported_platform_skips_all_4_commands` 覆盖 |
| 10s 就绪预算 / 慢版本不阻塞的黑盒实测 | 未在黑盒中注入慢命令（避免拉长测试） | 由 `TestMicrosandboxProberIntervalSingleFlightAndNonBlocking` 等注入式单测覆盖 |
| 重连后「在线但旧纪元」瞬态窗口（F1b） | 探测在首次轮询前完成，未能捕获 | 非失败；由 Go 集成测试与前端 `epochValid=false` 用例覆盖 |

## 10. 证据位置（工作区根目录相对路径）

- `docs/spec/evidence/go-test-engine-httpapi-runner.log`、`go-test-domain-repo-web.log`、`go-test-microsandbox-verbose.log`、`go-test-after-fix-full.log`
- `docs/spec/evidence/go-test-repo-mysql-full-fresh.log`（最终 MySQL 全量）、`go-test-repo-mysql-microsandbox.log`、`go-test-repo-mysql-baseline-5failures.log`、`go-test-repo-mysql.log` / `go-test-repo-mysql-full.log`（前两次运行，含超时/脏库干扰，仅供追溯）
- `docs/spec/evidence/webtest-full.log`、`webtest-microsandbox-targeted.log`
- `docs/spec/evidence/migration-061-standalone.txt`
- `docs/spec/evidence/e2e/`：`microsandbox-e2e.sh`、`microsandbox-e2e.mjs`、`driver-stdout.log`（第 3 次运行）、`e2e-scenarios.log`、`e2e-driver.log`、`platform.log`、`shim-invocations.log`、`migration-061-run{1,2}.out`、`schema-after-061.txt`
- 代码修复提交：`./LoopForge` `ce45c68`（`git show ce45c68`）

## 11. 最终结论

上游实现 `9cec74a` 经本轮独立验证：**需求范围内的功能、接口、持久化、迁移、前端展示与统计均按 SPEC v0.5 / design 实现并通过真实测试**；发现 1 个 major 缺陷（D-1：真实 `msb --version` 输出格式导致 msb 版本恒为未知），已由本节点最小修复（`ce45c68`）并完整复测通过。所有其他失败均为基线预存在环境问题。建议：将 `ce45c68` 推送并纳入 PR #5 后再进行代码验收；SPEC 评审可顺带确认 §8 观察 1（`msb doctor` 退出码要求）。
