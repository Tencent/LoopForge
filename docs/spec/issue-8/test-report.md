# Test Report · FR-003 对话与 AI 助手偏好支持 Microsandbox

- 需求身份：平台工作项 `loop-forge-fr-003-microsandbox-conversation`（SPEC v0.2 精简版，2026-12-30 确认）
- 被测对象：LoopForge 分支 `feature/requirement-8-20261230-0754`，HEAD `676dbc09`（基线 `aa40908`，实现提交 `945d1a59` + 审查修复提交 `676dbc09`）
- 执行节点：全栈开发 LOOP-测试验证（独立测试验证）
- 执行日期：2026-12-30
- 最终结论：**通过（含环境受限项说明）** —— FR-003 专项测试全部通过，AC-01～AC-15 均有真实执行的通过用例支撑；Go 全量套件存在 12 个失败用例，已在本轮于干净基线 `aa40908` 独立复现，确认为执行器环境既有问题（无 Chromium / `/var/tmp` 只读 / git index.lock），非本次变更引入；未发现新缺陷，未做任何修复。

---

## 1. 上游产物清单与核对结果

所有产物 sha256 与任务书一致，均已逐项读取。

| 产物 | 路径 | sha256（前 16 位） | 核对结果 |
| --- | --- | --- | --- |
| requirement.md | `.agentflow/inputs/agent-mxirq69c-37yk/requirementmd.md` | `e2eba7b594e6d443` | 一致。含 R1–R7、AC-01～AC-15、NFR-001～004 |
| design.md | `.agentflow/inputs/agent-mxirrfvb-na1o/designmd.md` | `65488a3de529e77f` | 一致。含 D1–D10 决策、需求追踪矩阵、验证方式 |
| plan.md | `.agentflow/inputs/agent-my000ieb-87vp/planmd.md` | `085981418c0036dd` | 一致。1.1–6.4 任务（含 1.6/2.5/3.4/4.5/5.2 测试点） |
| approval ×2 | `.agentflow/inputs/approval-mxirqkiw-6uy5/decision.md`、`approval-mxirrn2e-trg3/decision.md` | `98fef50e2a0cc702` | 一致。均为「人工批准继续」 |
| implementation.md | `.agentflow/inputs/implement/implementationmd.md` | `f0f6ae3972b15b85` | 一致。含迭代记录、双轴审查、AC 证据对照 |
| implement.md | `.agentflow/inputs/implement/implement.md` | `f0f6ae3972b15b85` | 与 implementation.md 内容完全相同（同 sha） |
| repository-patch | 工作区 `LoopForge/`（源头） | — | `git diff --stat aa40908...HEAD`：30 文件 +1307/-49，与摘要一致 |

**缺失/说明项：**
- 上游未提供独立的 `test_case.md` 与 `review.md` 文件。测试用例以 plan.md 的测试点（1.6/2.5/3.4/4.5/5.2）与仓库内新增测试代码形式存在；评审报告以摘要形式嵌入 implementation.md「代码审查」章节。本报告以这些内容作为验证依据，未假定存在其他产物。
- 原型文件 `microsandbox-product-prd-v0.2.md`、`web.zip` 未随环境提供（requirement.md 与 implementation.md 均已记录），按 SPEC v0.2 正文验证。
- 产物之间未发现需求范围、验收标准或接口契约矛盾。一处计数差异：implementation.md 称基线既有失败为「11 个」，但其自身列举清单与本轮实测均为 **12 个**（3 Chromium + 9 git/文件系统），属计数笔误，不影响结论。

## 2. 独立测试环境

| 项目 | 配置 |
| --- | --- |
| 执行器 | Linux 7.3.9 x86_64，8 核，19 GB 内存，`/tmp` tmpfs 9.6 GB |
| Go | go1.26.12 linux/amd64 |
| Node / npm | v24.24.0 / 11.21.3 |
| make | **未安装**（`make: 未找到命令`），直接执行 Makefile 对应底层命令（见 §4 偏差说明） |
| Go 构建缓存 | 独立目录 `GOCACHE=/tmp/fr003-test/gocache`（不使用上游节点残留缓存，保证从源码完整重编译；测试结束后已删除） |
| Go 模块缓存 | 沿用执行器私有 `GOMODCACHE`（内容寻址只读缓存，`npm ls`/`go test` 均未触发网络下载） |
| 前端依赖 | 使用仓库内已锁定的 `chatbot/node_modules`（301 项）与 `webtest/node_modules`（91 项），`npm ls --depth=0` 无错误 |
| 数据库 | Go 测试通过 `repo.OpenTest()` 使用进程内 SQLite 临时库，无需外部服务 |
| 基线对照 | `git worktree add --detach /tmp/fr003-test/baseline aa40908`，复制 `web/native-chat` 构建产物以满足 `web/embed.go` 编译；`git diff aa40908` 为空确认干净；测试后已 `git worktree remove` 并 `prune` |
| 网络 / 生产 | 未连接任何生产环境或共享服务；未修改执行器全局配置 |
| 日志 | `/tmp/fr003-test/logs/`，关键日志已复制至工作区 `docs/spec/evidence/` |

**健康检查：** Go 全量编译通过（含 `web` 嵌入包）；chatbot `vite build` 成功生成 `web/native-chat`；前端依赖树完整。

## 3. 测试范围

**范围内（已执行）：**
- Go 单元/集成测试：`internal/domain`、`internal/repo`、`internal/httpapi`、`internal/engine`、`internal/runtime`、`internal/runner` 的 FR-003 专项测试 + `./...` 全量回归
- 前端 chatbot Vitest 全量（含 `sandbox-picker.test.jsx`、`execution-machine-picker.test.jsx` FR-003 分组）
- 前端 webtest 全量（含 `assistant-settings-microsandbox.test.mjs`）
- chatbot 生产构建、`go vet`、diff 范围与零 DDL 核查、残留「非 docker 即 native」模式扫描

**范围外（本期不验证，依 SPEC 边界）：**
- Microsandbox 镜像构建与虚拟机实际启动（FR-007/FR-008）
- 就绪探测、自动选型优先级、启动准入排队（FR-004/005/006）

## 4. 实际执行命令及退出码

| # | 用途 | 命令（在 `LoopForge/` 下） | 退出码 | 结果 |
| --- | --- | --- | --- | --- |
| 1 | Go 全量回归（Makefile `test` 底层命令） | `GOCACHE=/tmp/fr003-test/gocache go test -p=8 ./... -count=1 -timeout=15m` | **1** | 30 包 ok、5 包 FAIL（engine/gitwork/httpapi/runner/runtime）、5 包无测试文件；12 个失败用例，见 §6 |
| 2 | 基线复现（干净 `aa40908` worktree） | 对 12 个失败用例按包 `-run` 定向执行 | 各包 FAIL | **12/12 在基线同样失败**，确认非本次引入 |
| 3 | FR-003 专项 Go 测试（domain/repo/engine/runtime/runner） | `go test ./internal/<pkg> -run '<FR-003 用例名>' -count=1 -v` | 0 | 全部 PASS（17 + 2 + 8 + 8 + 19 用例，见 §5） |
| 4 | FR-003 专项 Go 测试（httpapi） | `go test ./internal/httpapi -run 'TestConversationMicrosandboxSelectionAndLockHTTP\|TestPersonalConversationNewSandboxValidationHTTP\|TestAssistantMicrosandboxPreferencesHTTP\|TestMicrosandboxSnapshotAccessProtectedHTTP\|AssistantWorkspaceResume\|AssistantSandbox\|AssistantSelection\|ConversationSandbox' -count=1 -v` | 0 | 7/7 PASS |
| 5 | AC-12 断言可达性探针（临时测试文件，运行后删除） | `go test ./internal/httpapi -run TestZZProbeSharedFlagPersists -count=1 -v` | 0 | PASS：`shared=true` 已持久化，条件断言实际执行 |
| 6 | chatbot 全量 | `npm --prefix chatbot test` | **0** | 67 文件 / **705 用例全部通过**（54.1s） |
| 7 | chatbot FR-003 文件逐用例 | `npx vitest run tests/sandbox-picker.test.jsx tests/execution-machine-picker.test.jsx --reporter=verbose` | 0 | **26/26 通过** |
| 8 | webtest 全量 | `npm --prefix webtest test` | **0** | 765 用例：**764 pass / 0 fail / 1 skipped**（既有跳过） |
| 9 | chatbot 生产构建（Makefile `build-chatbot`） | `npm --prefix chatbot run build` | **0** | `✓ built in 10.11s`，仅 chunk 体积告警 |
| 10 | 静态检查 | `go vet ./internal/domain ./internal/repo ./internal/httpapi ./internal/engine ./internal/runtime ./internal/runner` | 0 | 无告警 |
| 11 | 范围核查 | `git diff --name-only aa40908...HEAD \| grep -i 'migration\|\.sql$'` | 1（无匹配） | **零 DDL/迁移变更**；30 文件清单与上游一致 |

**与 Makefile 的偏差说明：**
- Makefile `test` 为 `go test -p=16 ./... -count=1 -timeout=4m`。本轮改为 `-p=8`（匹配核数）与 `-timeout=15m`：上游记录已证实 `-timeout=4m` 下 `internal/httpapi` 整包会超时 panic（该包实测需 287s），4m 无法得到完整结果。参数调整仅影响并行度与超时，不改变测试集合与判定。
- 未执行 `make test-mysql`（需 Docker 启动 MySQL 容器，本执行器未使用容器）；SQLite 路径已覆盖全部 FR-003 用例。

## 5. 用例执行结果与 AC 对照

### 5.1 Go 专项（功能分支，全部 PASS）

| 包 | 用例 | 覆盖 |
| --- | --- | --- |
| domain | `TestConversationSandboxDriverRecognizesMicrosandbox`、`TestValidAssistantWorkspaceDriverMicrosandbox`、`TestDomainNativeSandboxDriver` | FR-003-04 独立识别；`""/microsandbox/docker/native` 四值合法，`seatbelt/bwrap/invalid` 非法 |
| domain | `TestSandboxSnapshotDeepCopyIsolation`、`TestRunnerSandboxUnmarshalMicrosandboxSkipsLegacyEnvironment` | AC-13/14 `CloneSandboxProfile`/`RunnerSandbox` 对 `Environment`/`Dockerfile.Files` 双向隔离；microsandbox 不合并旧 native 环境变量 |
| domain | `TestValidateFrozenSandboxMicrosandbox`、`TestValidateFrozenSandboxKeepsHistoricalLimits`、`TestFrozenNativeSandboxCarriesLegacyEnvironmentVariables` | AC-15 Microsandbox 配额解冻放行、特权/只读根 FS 拒绝、历史 Docker/native 快照兼容 |
| repo | `TestConversationSandboxMicrosandboxValidation`、`TestConversationSandboxAcceptsDockerNativeAndBoundLocal` | AC-04/05 本项目与共享可选、私有/不存在/缺 Dockerfile/坏配额拒绝且文案不含私有名称或 env 值 |
| httpapi | `TestConversationMicrosandboxSelectionAndLockHTTP` | AC-02/03/04/05/07/12、R6.4、NFR-002 日志不泄露 |
| httpapi | `TestPersonalConversationNewSandboxValidationHTTP` | AC-10/11 五类非空 ID 403 精确文案不建会话；空串/省略 200；已有个人对话限制 |
| httpapi | `TestAssistantMicrosandboxPreferencesHTTP` | AC-08/09 四合法值回读、非法值 400 不覆盖、省略/null 兼容、用户隔离 |
| httpapi | `TestMicrosandboxSnapshotAccessProtectedHTTP` | R5.4/NFR-002 鉴权下非成员读取快照 403 且无敏感值，Owner 可读 `driver=microsandbox` |
| httpapi | `TestConversationSandboxSelectionFreezesIndependentWorkspace`、`TestConversationSandboxPreferenceGuidesTheAgent`、`TestConversationSandboxHTTPValidatesScopeAndLocks` | AC-15 既有选择/锁定回归（通过） |
| engine | `TestSandboxSnapshotsDeepCopyAndThawAcrossDrivers`（3 子测试 microsandbox/docker/native） | AC-13/14 对话工作区 + LOOP 快照冻结后改源资产/偏好/会话选择，重读逐字段不变；快照与源双向修改互不影响 |
| engine | `TestMicrosandboxSnapshotValidationBoundaries`、`TestResolvedSandboxSnapshotCopiesDockerfileFiles`、`TestMicrosandboxWorkspaceOnRunnerNotFilteredByNativeSupport` | FR-003-04/06 缺 Dockerfile 拒绝、`Files` 不共享、无 native 支持的 Runner 不误拒 Microsandbox |
| engine | `TestSOPPreflightChecksSelectedRunnerBeforeStarting`、`TestSOPPreflightUnconditionalRepositorySteps`、`TestLegacyLocalWorkflowStartsAndPreflightsWithDefaultSandbox` | AC-15 preflight 回归（通过） |
| runtime | `TestCreateDriverSandboxMicrosandboxNotImplemented`、`TestCreateDriverSandboxLocal`、`TestCreateDriverSandboxUnknownDriverNamesCaller`、`TestNativeSandboxAvailabilityRequiresSuccessfulLaunch` 等 8 项 | D10/FR-003-04 Microsandbox 在底层显式报不支持，不按 native/local 执行 |
| runner | `TestConversationProcessRejectsInvalidRequests`、`TestLockConversationWorkspace`、`TestConversationWorkspaceMaterializesOnConnectedRunner` 等 19 项 | AC-15 runner 对话工作区回归（通过） |

### 5.2 前端专项（全部 PASS）

| 文件 | 用例 | 覆盖 |
| --- | --- | --- |
| `chatbot/tests/sandbox-picker.test.jsx` › microsandbox environment picker FR-003 | first option is 由 Agent 选择 then Microsandbox, Docker, native sections with shared label | AC-01、AC-04 |
| 同上 | menu shows group labels with empty groups hidden and shared items annotated | AC-01（空组隐藏）、AC-04 |
| 同上 | selecting microsandbox shows static hint without readiness requests or timers | AC-06、NFR-001（零 fetch、零定时器） |
| 同上 | personal conversation without projectId hides picker even when flag enabled | AC-10 |
| 同上 | unavailable microsandbox selection is not silently replaced and shows no hint | 失效引用边界 |
| 同文件 › conversation environment selection（7 项既有用例） | defaults to agent's choice / task env / busy disabled / participant change 等 | AC-12、AC-15 |
| `chatbot/tests/execution-machine-picker.test.jsx` › microsandbox workspace environment display | locked conversation header shows microsandbox driver presentation from frozen sandbox | AC-07、AC-12 |
| `webtest/tests/assistant-settings-microsandbox.test.mjs` | microsandbox preference saves without probe calls and echoes across reopen and users | AC-08、AC-09、NFR-001 |

### 5.3 AC-01～AC-15 逐项结论

| AC | 结论 | 关键证据（本轮实际执行） |
| --- | --- | --- |
| AC-01 | 通过 | chatbot `first option is 由 Agent 选择…`、`…empty groups hidden…` |
| AC-02 | 通过 | httpapi `TestConversationMicrosandboxSelectionAndLockHTTP`（PUT 新建 200 → GET 与仓储回显）；webtest `R1.2/AC-02` 回显 |
| AC-03 | 通过 | 同上 `/sandbox` 改选 `sharedMSB`/`msbB` 200 并回读，恢复 `""` 200；生效时机代码未改（`bindConversationWorkspace` 零改动） |
| AC-04 | 通过 | chatbot 共享项含「共享」且在 Microsandbox 组；Go 共享 Microsandbox 保存成功 |
| AC-05 | 通过 | Go 私有/不存在/缺 Dockerfile ID 非 2xx，原绑定不变，响应与 `log.Writer()` 均无私有名称/ID/`SECRET_TOKEN_VALUE_999` |
| AC-06 | 通过 | chatbot 精确文案 + `fetch` 0 次 + 定时器 0；Go 保存链路不查 Runner |
| AC-07 | 通过 | `sandboxDriverPresentation("microsandbox")` → `Microsandbox`/`layers`；顶栏冻结快照显示 Microsandbox；engine 源资产改名后快照 Name/Driver 不变 |
| AC-08 | 通过 | webtest 四选项顺序、默认 `""`、三次保存重开回显；Go 四合法值回读、非法 400 不覆盖 |
| AC-09 | 通过 | Go 用户 A/B 互不影响；webtest 多用户回显 |
| AC-10 | 通过 | chatbot `projectId:""` 返回 null；Go 省略/空串 200；`conversationSandboxChoices` 保留共享 Microsandbox |
| AC-11 | 通过 | Go 表驱动 microsandbox/docker/native/共享/不存在 均HTTP 403 + 精确文案，仓储与 GET 均无会话 |
| AC-12 | 通过 | Go 任务会话 403、共享只读 403（探针确认断言实际执行）、非成员 403、生成中 409，原绑定均不变 |
| AC-13 | 通过 | engine 三类驱动工作区 + LOOP 快照逐字段不变 |
| AC-14 | 通过 | domain + engine 双向修改 `Environment`/`Files` 互不影响 |
| AC-15 | 通过 | chatbot 705/705、webtest 764 pass、Go 专项与 Docker/native 回归全绿；基线兼容用例通过 |

## 6. 缺陷与修复复测

### 6.1 新发现缺陷
**无。** 本轮未发现由 FR-003 变更引入的功能、安全或回归缺陷，未做任何代码修复。

### 6.2 Go 全量套件失败用例（12 个，均为环境既有，基线已复现）

| 类别 | 用例 | 包 | 失败原因（日志摘录） | 基线 `aa40908` 复现 |
| --- | --- | --- | --- | --- |
| 无 Chromium | `TestMainBotBrowserStartsAndDrivesRunBrowser` | httpapi | `navigate failed=true` | FAIL |
| 无 Chromium | `TestBrowserStreamPushesFramesAndRunsCommands` | httpapi | `stream read … i/o timeout` | FAIL |
| 无 Chromium | `TestRunnerStartsPanelBrowserInRunSandbox` | runner | `当前运行环境不支持，或 Chromium 不可用` | FAIL |
| 文件系统只读 | `TestBwrapUsesCanonicalManagedPathWhenTemporarySymlinkIsHidden` | runtime | `mkdir /var/tmp/loopforge-managed-cli-…: read-only file system` | FAIL |
| git index.lock | `TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock` | engine | `git update-index … 无法创建 …/.git/index.lock` | FAIL |
| git index.lock | `TestRestoreProjectAgentGitIndexKeepsAlternatePathLock`、`…RemovesStaleIndexLock`、`…KeepsLiveIndexLock`、`TestProjectAgentGitIndexWaitsForBriefLiveLock`、`TestProjectAgentGitIndexLockWaitStopsOnCancel` | runtime | 同上 `文件已存在` | FAIL ×5 |
| git 远端引用 | `TestCIncludesOutputOnFailure`、`TestDefaultWorkBranchMayStillBeCreated` | gitwork | `不是 Git 仓库` / `无法找到远程引用 refs/heads/feature/existing` | FAIL ×2 |

复现命令与输出见 `docs/spec/evidence/go-baseline-repro.log`。这 12 个用例均不涉及 FR-003 变更的代码路径（对话沙箱选择、偏好、快照深拷贝），且在变更前的基线上以相同原因失败，因此不构成本次交付的回归。

### 6.3 非阻断观察（供上游知悉，不要求返工）

1. **implementation.md 计数笔误**：「11 个基线既有失败」实为 12 个（其列举清单本身是 12 项）。
2. **AC-12 共享只读断言写法**：`assistant_microsandbox_test.go:194` 使用 `if stored, ok := …; ok && stored.Shared` 包裹断言，若未来 `Shared` 不再随会话持久化，该断言会被静默跳过。本轮探针已确认当前会执行；建议后续改为无条件断言。
3. **`assistant_workspace_open.go:50` 保留 `!= SandboxDriverDocker` 判断**：经核对仅为 Agent 工具描述文案拼接（非 Docker 驱动追加「，<driver> 沙箱」），Microsandbox 显示其真实驱动名，不属于折叠逻辑。

## 7. 未验证范围

| 项目 | 原因 | 影响 |
| --- | --- | --- |
| `e2e/` Playwright 端到端（真实浏览器操作选择器、设置页） | 执行器无 Chromium（已由 3 个 Go 浏览器用例失败证实），`e2e/local.sh` 需完整平台 + 浏览器 | UI 交互以 Vitest/jsdom 单元测试覆盖 DOM 与行为，未做真实浏览器视觉验证；静态提示的 CSS 布局仅有单元断言 `hint.closest(".sandbox-context") == null` |
| `make test-mysql`（MySQL 后端） | 需 Docker 容器，本轮未使用容器 | FR-003 无 DDL 变更，SQLite 路径已覆盖全部用例 |
| Microsandbox 虚拟机实际启动 | SPEC 明确归 FR-007/008，不作验收前提 | 底层 `createDriverSandbox` 对 microsandbox 显式报不支持已验证（D10） |
| 12 个环境既有失败的「通过」状态 | 需要具备 Chromium、可写 `/var/tmp` 与正常 git 行为的执行器 | 与 FR-003 无关；建议在 CI 环境确认 |

## 8. 证据位置

- 工作区持久化：`docs/spec/evidence/`
  - `go-full-summary.log`（命令 #1 包级与用例级结果、EXIT）
  - `go-baseline-repro.log`（命令 #2 基线复现）
  - `go-targeted.log`、`go-httpapi-targeted.log`（命令 #3/#4）
  - `chatbot-test.log`、`chatbot-build.log`（命令 #6/#9）
  - `webtest-test.log`（命令 #8，含 FR-003 用例行）
- 执行器临时目录（易失，已清理构建缓存与 worktree）：`/tmp/fr003-test/logs/go-full.log`（2.8 MB 全量日志）
- 仓库状态：`LoopForge` 工作区干净（`git status` 无变更），HEAD `676dbc09` 未动，未提交、未推送、未创建 PR

## 9. 环境清理结果

- 基线 worktree `/tmp/fr003-test/baseline`：已 `git worktree remove --force` + `prune`，仅剩主 worktree
- Go 构建缓存 `/tmp/fr003-test/gocache`（约 500 MB）：已删除
- 探针测试文件 `internal/httpapi/zz_probe_shared_test.go`：已删除，仓库无残留
- 本轮未启动任何常驻进程、容器或服务；`ps` 核查无残留 `go test`/`vitest`/`node --test` 进程
- `web/native-chat` 由 `build-chatbot` 重新生成（gitignore 忽略，不影响 diff）

## 10. 最终结论

**通过。** 依据：
1. FR-003 专项与定向回归测试（Go 61 项：domain 17 / repo 2 / engine 8 / runtime 8 / runner 19 / httpapi 7，其中 FR-003 新增 16 项；chatbot FR-003 分组 6 项；webtest FR-003 1 项）在本轮独立环境全部真实执行并通过，AC-01～AC-15 每项均有至少一条通过用例支撑。
2. 全量回归：chatbot 705/705、webtest 764 pass / 0 fail、Go 30 包 ok；Go 的 12 个失败已在本轮于干净基线复现，确认为执行器环境限制（无 Chromium、`/var/tmp` 只读、git 锁/远端引用），与本次变更无关，无新增失败。
3. 工程约束：零 DDL/迁移、`go vet` 无告警、diff 范围与上游记录一致、未发现 Microsandbox 被折叠为 native 的残留路径。

限制：真实浏览器端到端与 MySQL 后端未验证（见 §7），不影响 FR-003 功能结论。
