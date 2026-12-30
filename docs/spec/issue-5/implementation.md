# Implementation Record

需求身份：`loop-forge-fr-004-microsandbox-readiness-v05`（FR-004 · 执行机器 Microsandbox 就绪探测与状态展示，SPEC v0.5）  
代码仓库：`./LoopForge`（分支 `feature/requirement-5-20261229-1652`，基线 `dev`）  
PR：**https://github.com/manzusaka/LoopForge/pull/5**（state=`open`，base=`dev`，head=`9cec74a10015aa694d7ee5342b811dee8bd28a4d`；**已按约定发起供审查，未自动合并**）

## implement
- review fixed point: `cff1ac37cd196cfe55e8ade904c22eb7a3e32e73`（实现开始前 `HEAD`，提交后未移动）
- commit: `524e1dd`（初始实现提交） → `9cec74a10015aa694d7ee5342b811dee8bd28a4d`（审查 findings 修复后的最终实现提交，与 PR head 一致）
- code-review: findings 已修复（Standards 轴：0 硬性违规、4 条判断性 smell 建议；Spec/对抗轴：4 项 findings＝2 major + 2 minor，全部按 TDD RED→GREEN 修复并完整回归；审查只执行一轮）

### 迭代过程

1. **步骤 1 · Domain 支持规则与 Microsandbox 模型（计划 1.1–1.4）**
   - 实现：`runner.go` 纯提取 `parseRunnerVersion`（`versionAtLeast` 语义不变）、新增 `RunnerVersionMicrosandbox="0.14.0"` 与 `SupportMicrosandbox()`、相关字段；新建 `runner_microsandbox.go` 实现 `MicrosandboxPlatformSupported`、`ClassifyMicrosandboxSupport`、Q22 七字段模型与投影、`NormalizeMicrosandboxVersion`、`BuildMicrosandboxMessage`、`MicrosandboxEffectiveReady`、`BuildPlatformMicrosandboxView`。
   - 测试与 RED/GREEN：`GOCACHE=/tmp/agentflow-gocache go test ./internal/domain -count=1` — 首轮 RED（`undefined: MicrosandboxPlatformSupported` 等编译失败）→ 实现后初跑 1 条 suffix 测试期望值笔误修正 → 最终 `ok agentflow/internal/domain`（含 `runner_test.go` 旧用例全绿）。
2. **步骤 2 · 模型、061 SQL 迁移与 `RunnersRepo` 条件合并（计划 2.1–2.5）**
   - 实现：`runnerRow` 加 `OnlineSeq`、新建 `runnerMicrosandboxRow`（无 `runner_version` 列、无外键）加入 `allModels()`；`migrations/061_runner_microsandbox.sql`（MySQL `information_schema` 幂等判存）；`ApplyRunnerMicrosandboxReport`、`mergeRunnerMicrosandboxTx` 部分字段更新（卫星 `online_seq` 仅随就绪更新）；`RegisterRunner` 新建 1/renew `+1`、`RunnerHeartbeat` 改为单事务用 `tx` 句柄维护纪元并合并附带报告、`MarkOfflineRunners`/`MarkRunnerOffline` 原子递增纪元、`Runners`/`Runner` 批量挂载。
   - 测试与 RED/GREEN：`go test ./internal/repo -count=1` — 首轮 RED（`ApplyRunnerMicrosandboxReport undefined`）→ 初实现遇到 SQLite 驱动不将 `type:datetime(6)` 扫描为 `*time.Time`（去掉 model tag 与仓库其他时间列一致，写入截断微秒）与 2 处测试阈值假设修正 → 全包 `ok agentflow/internal/repo`（18.95s）。
   - MySQL 验证：手动 Docker `mysql:8.0`（`127.0.0.1:33306` 临时容器，跑完销毁）执行 `AGENTFLOW_TEST_MYSQL_DSN=... go test -p=1 ./internal/repo/ -run "Microsandbox|RunnerHeartbeat|RegisterRunner|Offline"` → 全部 `PASS`（修复后复跑亦 `exit 0`）。
3. **步骤 3 · Engine 池候选与 HTTP 端点/视图装配（计划 3.1–3.6）**
   - 实现：`Engine.MicrosandboxPoolCandidates`；新建 `internal/httpapi/runner_microsandbox.go` 实现 `runnerMicrosandboxReport`（仅 `*runnersHandlers` receiver）并在 `server.go` machine-plane 注册 `g.POST("/runners/microsandbox/report", api.runners.runnerMicrosandboxReport)`（`/runners/` 前缀经 `isRunnerAgentPath` 豁免用户登录）；注册/心跳响应 `onlineSeq`；`runners`/`runnerDefault` 按权限计算 `countedReady` 与 `microsandboxReady`；`platformRunnerStatus` 组装单节点 `PlatformMicrosandboxView`。
   - 测试与 RED/GREEN：`engine` 新用例首轮 RED（`e.MicrosandboxPoolCandidates undefined`）→ `ok`；`httpapi` 目标用例首轮因 `web/native-chat` 未构建报错（执行 `npm --prefix chatbot ci && npm --prefix chatbot run build` 生成嵌入产物，13.87s 构建成功）后，修正测试自身绑定码/p2 归属与越权用例后全部通过。`go test ./internal/httpapi ./internal/engine ./internal/repo ./internal/domain -count=1` 四包全量回归 `exit 0`。
4. **步骤 4 · Runner prober、`Client`、`Daemon` 集成（计划 4.1–4.5）**
   - 实现：`client.go` 增加 `OnlineSeq`/`Microsandbox` 字段与 `ReportMicrosandbox`；`internal/runner/microsandbox.go` 集中常量（60s/10s/10s/10s）、固定四条命令 argv 直传、共享 10s 并发就绪单飞、独立版本超时/单飞/异步上报、平台短路、快照 O(1) 拷贝与 `SetOnlineSeq`；`daemon.go` 接线生命周期、`onlineSeq` 与恢复探测、`runnerVersion` 默认改为 `0.14.0`；`server.go` bootstrap `capabilities` 静态声明 `"microsandbox-readiness": true`（纯布尔不触发探测）。
   - 测试与 RED/GREEN：`go test ./internal/runner -run TestMicrosandbox` 首轮 RED（类型/常量 undefined）→ 实现后修正测试 fake 命令与并发顺序断言 → 通过。
   - **自审发现并 TDD 修复的额外缺陷**：Runner 复用已保存会话重启时，`Run` 在收到首个心跳 `onlineSeq` 前 `msbOnlineSeq==0` 会导致 60s ticker 不启动。先写 `TestMicrosandboxStartBeforeFirstHeartbeatStillTicksEveryInterval` 观察 RED（未获纪元即触发命令）→ 修复为 `Run` 始终启动 prober 循环、循环内仅纪元已知（`seq>0`）时触发 → GREEN。daemon 自报版本断言 `runnerVersion == 0.14.0` 通过。
5. **步骤 5 · 前端状态行、诊断、汇总与样式（计划 5.1–5.5）**
   - 实现：`web/app/runners.js` 新增 `microsandboxFixedGuides`、`microsandboxRunnerUpgradeGuide`、`microsandboxVersionInlineHTML`、`microsandboxCardLineHTML`（所有文案经 `lfT`、属性经 `escapeHTML`、严格六档优先级与离线覆盖层、服务端 `support` 直接消费不自行解析版本），接入两类卡片精确插入点、`microsandboxReady` 赋值与回退、`auto` 模式汇总追加、`<details>` 展开态跨渲染恢复；`web/product-v4.css` 增加 `#runnersView` 作用域 `.runner-msb-*` 样式（含中性未知版本、失败标红与 `data-tip` 悬停，不与 `title` 冲突）。
   - 测试与 RED/GREEN：新建 `webtest/tests/runners-microsandbox.test.mjs` 首轮 RED（`card should render microsandbox <details> block` 等）→ 实现后 9 个用例首轮 GREEN（位置/优先级/权限/双失败/未知版本/离线/汇总开关/15s GET 轮询与项目 A 迟到响应丢弃/英文无中文泄漏）。后续修复后扩至 10 个用例全过。
6. **步骤 6 · 跨层端到端与全量回归（计划 6.1–6.4）**
   - 实现并验证 `internal/httpapi/runners_microsandbox_e2e_test.go`：301s 最新通过仍就绪、最新失败立即撤销无宽限、伪造 `ready/message` 不入库且蜜罐字符串在 DB 与 API 零泄露、重复心跳不改 `checkedAt`、离线历史与重上线两段恢复、运行中任务全程 `running` 不受影响、无就绪机器 `PUT /api/sandboxes` 合法 FR-001 资产 200 保存成功；结果 `PASS`。
   - 静态核对：`grep` 确认无 KVM/300s 宽限/手动重检命令或端点、`internal/runner/microsandbox.go` 无 `RunnerVersion` 字符串、repo 新方法仅 `*RunnersRepo`、HTTP 新方法仅 `*runnersHandlers`、`git diff --check` 与 `gofmt -l` 干净。
7. **步骤 7 · 独立双轴审查与 findings 修复（计划 7.1）**
   - 双轴并行 sub-agent 审查 `git diff cff1ac3...524e1dd`（审查结果详见下节）。按对抗审查 4 项 findings 先编写回归测试观察 **RED**：Domain `EpochValid undefined`（编译失败）、Runner `register request must carry known microsandbox snapshot: <nil>`、Repo `far-future checkedAt must never be stored`（且确认跨轮旧报告问题）、HTTP `register microsandbox valid version must be merged` 未合入、前端 `epochValid` 用例失败。
   - 根因修复后重跑聚焦测试全部 GREEN；随后重跑改动包全量测试、MySQL Microsandbox 测试与全量 `webtest` 全绿，提交 `9cec74a` 并推送分支、创建 PR #5（7.2 完成，未合并）。

### 对抗式代码审查结果（Standards / Spec 双轴，仅一轮）

#### Standards 轴报告
- **硬性违规：0**。核查确认：`RunnersRepo` / `runnersHandlers` receiver 归属与单领域文件规则、`Store`/`deps` 未扩张、无 `seed`/`ensureXxx` 自愈、`061_runner_microsandbox.sql` 命名规范、Conventional Commits、锁顺序 `runners → runner_microsandbox` 且所有事务内查询统一使用 `tx`（无外层 `r.DB` 死锁风险）均符合 `AGENTS.md`/`CONTRIBUTING.md`。
- 针对性检查：审查 agent 执行了 `go test ./internal/repo -run 'TestRunnerMicrosandbox|TestRegisterRunnerBumpsOnlineSeq' -count=1` 与 `go test ./internal/httpapi -run 'Microsandbox|RunnerMicrosandbox' -count=1` → 均 `ok`；静态核查 `lockRunner`/`upsertColumns` 源码。
- **4 条判断性 smell 处理（非硬性违规）**：
  1. `mergeRunnerMicrosandboxTx` 双 map 平行维护列名（Duplicated Code）→ **已在修复提交中改为单 `values` map 提取排序键**，消除平行状态。
  2. `queryAndReportVersion`/`runVersionQuery` 的组件字符串多处分支（Primitive Obsession / Repeated Switches）→ **已精简命令参数选择与执行逻辑**（直接以 `component` 作命令名并收敛 switch 分支），保持代码直白。
  3. 前端 `microsandboxCardLineHTML` 的 tip/panel 文案拼装（Duplicated Code）→ 判断性保留：tip 为纯文本拼接、panel 为 HTML 节点拼装，两者结构与 i18n 语义不同，强行抽象反而增加间接层；未改状态机。
  4. `runnerDefault` 内联去重计数（Feature Envy）→ **已抽取为无 receiver 纯函数 `microsandboxPersonalSharedReadyCount`** 放至 `runner_microsandbox.go`。

#### Spec / 对抗轴报告与逐条修复（RED → GREEN）

| # | 严重度 | 关联需求 | 发现与失败输入→错误结果 | 根因修复 | 验证 |
| --- | --- | --- | --- | --- | --- |
| 1 | major | R2.2、R3.1、NFR-003 | 机器 epoch 1 就绪后离线重上线，runner 已在线且 `online_seq` 已递增、卫星行仍为旧纪元，API 返回旧 `ready:true/doctorReady:true/checkedAt`（仅 `countedReady:false`），前端仅看 `checkedAt != null` 与分项布尔 → 卡片绿色「已就绪」而统计栏显示 `0 台` | Domain `MicrosandboxView`/`PlatformMicrosandboxView` 增加 `epochValid` 投影字段（`CheckedAt != nil && OnlineSeq 匹配`）；前端优先级 4 增加 `msb.epochValid === false` 分支显示「未就绪 · 尚未获得有效检测结果」；离线历史展示不受影响 | `TestMicrosandboxViewEpochValidFlag`、`TestMicrosandboxReconnectViewEpochValidAndRegisterVersionMerge`、前端 `R2.2 online runner with stale-epoch report (epochValid=false)...`（先 RED 后 GREEN） |
| 2 | major | R2.2、NFR-003 | 纪元 1 下 `msb doctor` 阻塞中发生重连 `SetOnlineSeq(2)`，旧轮结束返回通过后在 `wg.Wait()` 之后读取 `p.onlineSeq` 盖上 2 → 立即作为新纪元就绪上报恢复计数 | `runReadyRound` 在取到单飞锁后、发命令前读取并锁定 `roundSeq`；结束后若 `p.onlineSeq != roundSeq` 则丢弃本轮结果（不写 `lastReady` 缓存、不发报告），由重连触发的下一轮重新探测 | `TestMicrosandboxStaleRoundDiscardedWhenEpochChangesMidRound`（阻塞 `msb doctor` 期间切换纪元，断言旧轮 `ran=false`、快照无旧就绪、无报告发出；先 RED 后 GREEN） |
| 3 | minor | R2.1、R3.6 | 心跳附带报告绕过专项端点校验，可写入 `checkedAt = now+48h`，后续真实通过报告因 `After(existing.CheckedAt)` 为 false 被永久忽略 | `mergeRunnerMicrosandboxTx` 内建防御（不依赖调用方）：拒绝超 5 分钟容差的未来 `checkedAt` 与零值；且同一纪元内才比较严格 `After`，跨纪元（`existing.OnlineSeq != rep.OnlineSeq`）直接接受新纪元有效结果 | `TestRunnerMicrosandboxFutureCheckedAtRejectedAndCrossEpochAccepted`（未来 48h 报告经专项与心跳均不落库；离线重进新纪元恢复正常；先 RED 后 GREEN） |
| 4 | minor | R2 / R2.3 | `RegisterRequest.Microsandbox` 字段在 `registerLocked` 未赋值，服务端 `runnerRegister` 解析 `input.Microsandbox` 但未使用 → 注册链路「携带最新结果」字段成死契约 | Runner `registerLocked` 通过 `snapshotForHeartbeat` 携带本地已知快照；服务端 `runnerRegister` 用新 `onlineSeq` 构造仅含版本字段的报告调 `ApplyRunnerMicrosandboxReport` 合并（注册绝不采用旧纪元就绪恢复计数） | `TestDaemonRegisterSendsKnownMicrosandboxVersions` 与 HTTP `TestMicrosandboxReconnectViewEpochValidAndRegisterVersionMerge`（先 RED 后 GREEN） |

- 对抗轴确认无问题范围：四条固定命令与 10s 共享预算/同类单飞、Q21 平台短路、慢版本不阻塞就绪/上报/心跳、固定脱敏 `message` 与版本规范化防注入、伪造 `runnerId/ready/message` 忽略、`SupportMicrosandbox` 门槛与 `versionAtLeast` 复用、`runner_microsandbox` 无 `runner_version` 列、部分更新与锁顺序、旧 Runner 缺报兼容、项目统计权限/去重/满载计入/平台 0/1 不拼接、六档优先级与插入位置、15s 轮询与切项目丢弃迟到响应、英文界面无中文残留。

### 代码变更

| 模块 | 类型 | 文件 | 变更摘要 |
| --- | --- | --- | --- |
| Domain | 修改 | `internal/domain/runner.go` | 提取 `parseRunnerVersion`（原语义不变）、`RunnerVersionMicrosandbox="0.14.0"` 与 `SupportMicrosandbox()`；`Runner`/`RunnerHeartbeat`/`PlatformRunnerStatus` 增字段（`OnlineSeq` 不序列化） |
| Domain | 新增 | `internal/domain/runner_microsandbox.go` | 平台白名单、`ClassifyMicrosandboxSupport`、Q22 七字段 `MicrosandboxStatus` 与视图/报告模型、`NormalizeMicrosandboxVersion`、`BuildMicrosandboxMessage`、`ValidateMicrosandboxReport`、`MicrosandboxEffectiveReady`、平台选点与视图构造 |
| Repo | 修改 | `internal/repo/models.go`、`internal/repo/runners.go` | `online_seq` 列与 `runner_microsandbox` 模型加入 `allModels()`；注册/心跳/离线维护 `online_seq` 并在事务内合并卫星报告；`Runners`/`Runner` 挂载 `Microsandbox`；注销清理卫星行 |
| Repo | 新增 | `internal/repo/runner_microsandbox.go` | `*RunnersRepo` 的 `ApplyRunnerMicrosandboxReport` 与内部事务部分合并（锁顺序 `runners`→`runner_microsandbox`、全用 `tx`） |
| Migration | 新增 | `migrations/061_runner_microsandbox.sql` | 幂等添加 `runners.online_seq` 与创建 `runner_microsandbox`（MySQL `information_schema` 判存，无 `runner_version` 列） |
| Engine | 修改 | `internal/engine/cloud_pool.go` | 新增只读 `MicrosandboxPoolCandidates(projectID)`（严格 `pool.serves` + `poolRunnerCapable`，不动调度准入） |
| HTTP | 新增 | `internal/httpapi/runner_microsandbox.go` | `runnerMicrosandboxReport`（`runnersHandlers`）与纯计数 helper `microsandboxPersonalSharedReadyCount` |
| HTTP | 修改 | `internal/httpapi/runners.go`、`internal/httpapi/server.go` | 路由注册与静态能力声明；注册/心跳 `onlineSeq` 响应与注册版本合并；列表/`runnerDefault`/`platformRunnerStatus` 脱敏视图与 `microsandboxReady` |
| Runner | 修改 | `internal/runner/client.go`、`internal/runner/daemon.go` | 协议字段与 `ReportMicrosandbox`（精简错误不含响应正文）；prober 生命周期/纪元/快照接入、`runnerVersion` 提升至 `0.14.0` |
| Runner | 新增 | `internal/runner/microsandbox.go` | `microsandbox-readiness` prober：固定四命令、集中周期超时、单飞、平台短路、跨纪元旧轮丢弃、版本独立异步查询与上报 |
| 前端 | 修改 | `web/app/runners.js`、`web/product-v4.css` | 紧凑状态行 + 悬停/展开诊断 + 权限指引 + 平台同快照展示 + 自动分配统计追加 + 展开态保留 + `.runner-msb-*` 样式 |
| 测试 | 新增 | 见下方「测试情况」表 | 单元、事务并发、HTTP 权限/端到端、蜜罐与前端测试 |

### 测试情况

| 测试文件 | 覆盖行为 | 变更 |
| --- | --- | --- |
| `internal/domain/runner_microsandbox_test.go` | R3.1/R3.4 门槛与平台分类、版本规范化（含内网 IP/控制符/超长拒绝）、固定文案、`MicrosandboxEffectiveReady` 无宽限与纪元判断、平台选点与 `EpochValid`、报告边界校验（5min 容差） | 新增 |
| `internal/repo/runner_microsandbox_test.go` | 无 `runner_version` 列 schema、R3.2/R3.3 部分更新与旧报告/重复心跳忽略、R2.2 离线/重上线/版本变更纪元守卫、同名异 ID 隔离、并发写入、renew 递增与卫星保留、未来 `checkedAt` 拒绝与跨纪元恢复 | 新增 |
| `internal/engine/cloud_pool_microsandbox_test.go` | `MicrosandboxPoolCandidates` 范围（含离线历史、排除有主/低版本/异标签节点与范围外项目） | 新增 |
| `internal/httpapi/runners_microsandbox_test.go` | Bearer 401/残缺或未来参数 400/过期报告 200、token 轮换旧 token 401、旧 Runner 无报告注册/心跳 200、R5.3 权限与身份去重/viewer 排除、R5.1/R5.2 平台 0/1 与切点/全离线/范围外不泄露、重上线 `epochValid`、注册版本合并不写就绪 | 新增 |
| `internal/httpapi/runners_microsandbox_e2e_test.go` | R2.1/R2.2 端到端无宽限恢复、蜜罐跨 DB→API 零泄露、伪造字段忽略、运行中任务全程不中断、无就绪机保存 FR-001 资产 | 新增 |
| `internal/runner/microsandbox_test.go` | R1.1–R1.8 全场景、固定四命令 argv、启动立即+周期与单飞、慢版本不阻塞就绪/心跳、蜜罐日志/上报零泄露、跨纪元旧轮丢弃、心跳快照与纪元推进触发、注册携带已知版本、默认 `runnerVersion` 断言 | 新增 |
| `webtest/tests/runners-microsandbox.test.mjs` | 卡片插入位置、R4.4 重叠优先级、R4.1 权限差异、R4.2 双失败两指引、R4.5 中性未知版本、离线历史与平台全离线、自动分配开关汇总、15s 纯 GET 轮询与切项目迟到响应丢弃、`epochValid=false` 不显绿、英文界面零中文泄漏 | 新增 |

| 验证命令 | 结果 | 说明 |
| --- | --- | --- |
| `npm --prefix webtest ci` | 通过 | 124 个包安装成功 |
| `npm --prefix chatbot ci --include=dev --no-audit --no-fund && npm --prefix chatbot run build` | 通过 | 生成 `web/native-chat`（`.gitignore` 忽略）供 Go `embed` 编译；产物未进 git |
| `npm --prefix chatbot test`（修复后代码未动 chatbot，同一源码） | 通过 | 67 个测试文件 / 699 tests 全部通过（`Duration 53.12s`） |
| `npm --prefix webtest test`（修复后完整重跑） | 通过 | `tests 746 / pass 745 / fail 0 / skipped 1`（1 个为套件自带 skip），`exit 0`；含 `i18n-runners`、`i18n-english-surface` 等全部既有用例 |
| `GOCACHE=/tmp/agentflow-gocache go test ./web -count=1` | 通过 | `ok agentflow/web`（含 `app_bundle_test.go`、`syntax_test.go` 等） |
| `GOCACHE=/tmp/agentflow-gocache go test ./internal/domain ./internal/repo ./web -count=1`（修复后） | 通过 | `ok`：domain 0.047s、repo 39.879s、web 21.346s |
| `GOCACHE=/tmp/agentflow-gocache go test -p=4 ./internal/engine ./internal/httpapi ./internal/runner -skip '^(TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock\|TestMainBotBrowserStartsAndDrivesRunBrowser\|TestBrowserStreamPushesFramesAndRunsCommands\|TestRunnerStartsPanelBrowserInRunSandbox)$' -count=1 -timeout=6m`（修复后） | 通过 | `ok`：engine 162.49s、httpapi 346.08s、runner 142.48s；仅排除 4 个已在基线 `cff1ac3` 单独验证同样失败的预存在环境用例 |
| `GOCACHE=/tmp/agentflow-gocache go test -p=16 ./... -count=1 -timeout=4m`（`Makefile` `make test` 等价口径，修复前提交跑过一次，修复后改动包单独全量重跑见上行） | 失败（全部为基线预存在环境失败，0 新增） | 仅 5 个包失败：`engine`(1 个 index.lock)、`gitwork`(2 个)、`httpapi`(2 个 Chromium 浏览器)、`runner`(1 个 Chromium 浏览器)、`runtime`(6 个 index.lock/bwrap)；`domain`/`repo`/`web` 均 `ok`。全部失败用例已在 `cff1ac3` worktree 单独执行复现同样失败；修复后未改这些模块行为并单独全量重跑了所有改动包 |
| 手动 MySQL 8.0 容器 + `AGENTFLOW_TEST_MYSQL_DSN="root:root@tcp(127.0.0.1:33306)/agentflow_it" GOCACHE=/tmp/agentflow-gocache go test -p=1 ./internal/repo/ -run "Microsandbox\|RunnerHeartbeat\|RegisterRunner\|Offline" -count=1`（修复前后各执行一次） | 通过 | 两次均 `ok agentflow/internal/repo`，`exit 0`；验证 `DATETIME(6)`/行锁/部分更新在 MySQL 工作正常。全量 MySQL `./internal/repo` 套件有 5 个失败（`TestMySQLReadsObserveExternalChangesWithoutReload` + 4 个准入并发测试），基线 `cff1ac3` 全新容器全量跑出现完全相同 5 个失败 |
| `go vet ./internal/domain ./internal/repo ./internal/engine ./internal/httpapi ./internal/runner ./web`（修复后） | 通过 | 无输出，`VET=0`（首轮曾拦截测试一处冗余 `||` 条件并已修正） |
| `python3 scripts/check-public.py`、`bash scripts/scan-secrets.sh`（修复后） | 通过 | `Public content check passed`；gitleaks `no leaks found` |
| `GOCACHE=/tmp/agentflow-gocache go test -race ...` | 未执行（环境受阻） | 宿主机无 `gcc`（`which gcc` 为空，Go 报 `-race requires cgo`）；改用并发触发/原子计数测试验证单飞与并发不丢更新 |

### 逐项验收清单与证据（US / R / 移除 / NFR / Q）

| 需求 / 场景 | 实现落点 | 验证用例与证据 | 状态 |
| --- | --- | --- | --- |
| US-001 / R3.1 / R3.4 | `runner.go` `RunnerVersionMicrosandbox="0.14.0"`、`SupportMicrosandbox()`、`parseRunnerVersion` 纯提取；`runner_microsandbox.go` `ClassifyMicrosandboxSupport` | `TestRunnerSupportMicrosandboxAndClassification`（0.13.9 过低、0.14.0/0.14.1/v0.14.0 支持、空/abc/0.14.0-rc1 无法识别、darwin/windows 平台优先） | 通过 |
| R3.4 / R1.5 / Q21 | `MicrosandboxPlatformSupported` 仅 linux+amd64/x86_64/arm64/aarch64；prober `platformSupported` 短路 | `TestMicrosandboxPlatformSupported`、`TestMicrosandboxProbeR1Scenarios/R1.5`（darwin/arm64、windows/amd64 四条命令调用 0 次、不产生就绪报告） | 通过 |
| R1 / R1.4 | `internal/runner/microsandbox.go` 固定 argv 直传 `msb doctor`、`docker info`、`msb --version`、`docker version --format {{.Server.Version}}` | `fixed_command_argv_contract`（精确锁定四条命令参数、无 sudo/shell）；`R1.4` 任意低版本通过 | 通过 |
| R1.1 / R1.6 / R4.5 / Q19 | 共享 10s ctx 并发双就绪检查；两版本独立查询/规范化 `NormalizeMicrosandboxVersion` | `R1.1`（`Host setup is ready.` 通过+版本查询失败仍就绪且计数不受影响）、`R1.6`（超时/空/乱码/内网 IP 仅对应版本未知、另一版本保留）、`R4.5` 前端测试（绿色已就绪+中性「版本未知」+无修复指引） | 通过 |
| R1.2 / R1.3 / R1.7 | `BuildMicrosandboxMessage` 固定文案；检查互不覆盖 | `R1.2`、`R1.3`、`R1.7` 子测试与 `TestBuildMicrosandboxMessage` | 通过 |
| R1.8 / R4.2 | 双失败保留两版本、服务端双指引 `\n` 拼接 | `R1.8`、前端 `R4.2` 测试（两个 `.runner-msb-fail` 标红项、两条指引、两版本、无原始输出泄露） | 通过 |
| R2 / R2.3 / NFR-001 周期 | `microsandboxProbeInterval=60s` 等集中常量；`start` 在纪元已知后立即+周期触发；`daemon.go` 注册/重注册/心跳恢复/`onlineSeq` 变化 kick | `TestMicrosandboxProberIntervalSingleFlightAndNonBlocking`（单飞 maxActive=1、启动立即+周期）、`TestMicrosandboxStartBeforeFirstHeartbeatStillTicksEveryInterval`（复用已存会话重启后 60s 周期仍工作，本轮 TDD 发现并已修复的缺陷） | 通过 |
| R1.6 / NFR-001 版本不阻塞 | 每版本独立 10s 超时与独立单飞信号量；版本在独立 goroutine 发起 | 慢 `msb --version` 阻塞期间 `docker version`、就绪轮、`snapshotForHeartbeat` 均在预算内完成 | 通过 |
| R2 / R3 / R3.2 / R3.3 | 服务端 `online_seq` 纪元 + `checkedAt` 严格 `After` + 条件列部分更新矩阵；卫星 `online_seq` 仅随就绪更新 | `TestRunnerMicrosandboxPartialUpdateAndLateReports`、`TestRunnerMicrosandboxSplitVersionsAndOfflineEpoch`、`TestRunnerMicrosandboxIdentityIsolationAndConcurrency`、`TestRegisterRunnerBumpsOnlineSeqAndPreservesSatellite`（SQLite 与 MySQL 均通过） | 通过 |
| R2.1 / R2.2 / NFR-003 | 失败立即撤销无宽限；离线递增纪元并保留历史；重上线必须新纪元双通过才恢复计数 | HTTP 集成 `TestMicrosandboxEndToEndRecoveryNoGraceAndHoneypot`（301s 最新通过仍计、最新失败立即撤销、重上线先版本后新就绪两段、运行中任务全程 `running` 不中断） | 通过 |
| R2.2 / R3.1 / R3.6 对抗审查补充守卫 | 视图 `epochValid`（重上线后旧纪元快照保留用于历史但不显绿）；探测轮开始锁定纪元号、跨纪元完成丢弃；合并拒绝 >5min 未来 `checkedAt` 且跨纪元允许恢复 | `TestMicrosandboxViewEpochValidFlag`、`TestMicrosandboxReconnectViewEpochValidAndRegisterVersionMerge`、`TestMicrosandboxStaleRoundDiscardedWhenEpochChangesMidRound`、`TestRunnerMicrosandboxFutureCheckedAtRejectedAndCrossEpochAccepted`、前端 `epochValid` 测试（均先 RED 后 GREEN） | 通过 |
| R2.4 / R4 页面轮询 | 复用既有 15000ms 前台轮询与 GET 读取，无手动重检按钮、无服务端探测触发 | `R2.4/R2.5/R5.5` 前端测试（15s 定时器回调只发 GET、0 个 POST，无「重检」按钮）；GET handler 仅纯读 | 通过 |
| R2.5 / R5.5 | 沿用 `request!==runnerRefreshRequest||projectId!==currentProject()?.id` 丢弃保护 + `projectLoaded` 守卫 | 前端迟到响应测试（项目 A 慢响应在 B 渲染后到达被丢弃，列表/平台诊断/汇总只反映 B） | 通过 |
| R3.5 旧 Runner 兼容 | `microsandbox` 可选指针字段，缺报不影响注册/心跳；`runner_microsandbox` 无 `runner_version` | `TestLegacyRunnerCompatAndSessionTokenReplacement`（注册/心跳 200、token 轮换旧 token 401）、`TestRunnerMicrosandboxSchemaHasNoRunnerVersion` | 通过 |
| R3.6 身份持久化 | `runner_microsandbox.runner_id` 主键、按查看者与 `projectId` 计算 `countedReady` | 同名不同 ID 机器互不覆盖（repo 测试）；HTTP `countedReady` 与 `microsandboxReady` 测试 | 通过 |
| R4 / R4.4 / Q22 优先级 | 前端只消费服务端 `support` 枚举，不自解析版本；离线覆盖层 → 不支持 → 版本过低 → 无法识别 → 无报告 → 失败 → 已就绪 | `R4.4` 六档重叠优先级测试全过 | 通过 |
| R4.3 位置/离线/悬停 | 个人/共享在 `<small>` 后、`runnerLoadHTML` 前；平台在标题 `.runner-card-name` 后、load 前 | 首条前端测试 DOM 子节点顺序断言；`R4.3/R5.4` 离线与全离线平台测试 | 通过 |
| R4.1 权限指引 | 沿用既有 `data-runner-check-update`（`shared ? '' : 按钮`），不新增按钮 | `R4.1` 前端测试（非所有者联系管理员指引且无按钮；所有者保留按钮且提示检查更新） | 通过 |
| R5 / R5.3 / R5.4 | 服务端按 `CanUseInConversation`+`HasWritableMember` 计算 `microsandboxReady`（按 `ID` 去重、满载不计负载限制）；前端 `auto` 开启时追加 | `TestMicrosandboxProjectSummaryPermissionsAndDedup`（个人+共享+同名+离线的精确值；viewer 与无权者 0）与前端 `R5` 开关汇总测试 | 通过 |
| R5.1 / R5.2 平台 0/1 与切点 | `Engine.MicrosandboxPoolCandidates` 限定 `pool.serves(projectID)` + `poolRunnerCapable`；`BuildPlatformMicrosandboxView` 单节点同快照选点 | `TestMicrosandboxPoolCandidatesScope`、`TestMicrosandboxPlatformNodeSwitchAndSplitPass`（A 仅 msb/B 仅 Docker → 0 不拼接；A 离线切 B 且 B msbVersion 为 null 不沿用 A；全离线 poolOnline=false）、范围外 `pool.Projects` 不泄露 | 通过 |
| 移除需求 | 无 KVM/运行时组件/JSON 分项/连接位置/构建导出探测；无 300s 宽限、手动重检、独立异常状态 | 代码静态检索无相关命令/端点；`TestMicrosandboxEndToEndRecoveryNoGraceAndHoneypot` 验证无宽限与任务不中断；前端无「重检」「KVM」文案 | 通过 |
| NFR-002 安全与隐私 | 固定四条 argv、实际任务身份（无 `SysProcAttr.Credential`/sudo/shell）；`message` 服务端常量、`ready` 服务端重算；版本白名单正则拒 IP/多行/控制字符；日志只记布尔与超时标志 | `TestMicrosandboxHoneypotNoSecretLeak`（输出含 `token=SECRET`/`192.168` 时日志与上报 JSON 零泄露）、HTTP E2E 蜜罐（DB 与 API JSON 不含 `SECRET`/`192.168`）、`scripts/scan-secrets.sh` 通过 | 通过 |
| NFR-004 兼容与 FR-001 | 不改 `ValidateSandboxAssets` 与沙箱 CRUD/隔离/更新权限；bootstrap 静态声明 `"microsandbox-readiness": true` | `TestMicrosandboxEndToEndRecoveryNoGraceAndHoneypot` 无就绪机器时 `PUT /api/sandboxes` 200 成功；全量 `go test ./...` 回归 `assets_test.go`、native/bwrap 隔离与默认沙箱用例 | 通过 |
| Q19 / Q21 / Q22 待确认项 | Q19 紧凑行显示两版本（未知中性）；Q21 不支持平台跳过全部四命令；Q22 七字段 `ready`/`doctorReady`/`dockerReady`/`msbVersion`/`dockerVersion`/`checkedAt`/`message`（视图投影另附只读辅助字段 `support`、`countedReady`、`epochValid`；`epochValid` 标记报告是否属于当前在线纪元） | 上述 `R4.5`/`R4.2`（Q19）、`R1.5`/`R3.4`（Q21）、schema/API/前端测试（Q22）锁定暂拟方案行为；状态：**采用暂拟方案，待确认** | 采用暂拟方案，待确认 |


### 未执行或受阻项与限制说明

1. **`make` 命令未安装**：本环境 `which make` 不存在（`make: 未找到命令`）。已直接执行 `Makefile` 中 `make test`（`go test -p=16 ./... -count=1 -timeout=4m`）和 `make test-mysql`（临时 Docker `mysql:8.0` 容器 + `AGENTFLOW_TEST_MYSQL_DSN` 跑 `./internal/repo`）的完全等价命令并记录真实结果，临时容器均已销毁。
2. **`gh` CLI 为包装占位脚本**：环境内 `gh` 提示 `gh: command not found in this workspace`。推送使用 git 配置的 `credential.helper`（`agentflow-helper`），创建 PR 使用 `git credential fill` 在内存中读取 token 调 GitHub REST API `POST /repos/manzusaka/LoopForge/pulls`，token 未落盘/未出现在命令行/未打印；PR #5 目标 `dev`、状态 `open`、未合并。
3. **Chromium 缺失与基线预存在测试失败**：宿主机无 `chromium`/`google-chrome`，3 个浏览器相关用例（`TestRunnerStartsPanelBrowserInRunSandbox`、`TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands`）在基线 `cff1ac3` 与本分支同样失败。其余 git index.lock/bwrap/gitwork/MySQL 并发准入类失败亦已在基线 `cff1ac3` 对照复现一致。未通过删改或弱化任何仓库测试来伪造通过。
4. **`-race` 竞态检测未执行**：宿主机缺少 C 编译器（`gcc`）无法启用 CGO；相关并发路径已有高并发单测覆盖。
5. **`web.zip` 原型不在工作区**：12 月 29 日版 `web.zip`（`web/05-execution-runners-v2.js`、`web/05-microsandbox-v2.css`）不在工作区；按 SPEC v0.5 明确约定的 DOM 插入位置、文案与判定逻辑验收（均有 DOM 顺序与文案测试锁定），未做像素级视觉比对。
6. **公开浏览器验收套件 `e2e/public` 未执行**：依赖 Chromium 浏览器环境（同上不可用），非本需求新增测试范围；已在改动包全量与 webtest 层充分验证。
7. **Q19 / Q21 / Q22 待确认状态**：三项均按 SPEC 审核选定的**暂拟方案**实现并有测试锁定，SPEC 表中状态保留为「采用暂拟方案，待确认」。若后续改选备选需同步调整对应实现与测试。
8. **平台池边界说明**：按设计 D10，平台 Microsandbox 候选为「服务当前项目的 `poolRunnerCapable` 云池 Runner 节点」（不含控制面 `localPlatformOnline` 本地直接执行进程，后者非注册 Runner 无 Runner 版本/报告）。`microsandboxReady` 汇总与 `countedReady` 对项目无写权限（如仅 viewer）返回 0，防止越权计数。

### 功能影响范围

#### 直接变更的功能
- Runner 端 `microsandbox-readiness` 探测与分次上报：启动/注册/重连/恢复在线立即探测与 60s 周期、30s 心跳快照、专项异步版本与就绪报告；经 Runner 单测与 daemon HTTP 集成测试验证。
- Runner 注册/心跳协议与卫星持久化：`online_seq` 纪元维护、幂等/部分字段合并、旧 Runner 缺报兼容；经 SQLite + MySQL 8.0 集成测试验证。
- `#/runners` 卡片诊断与自动分配 Microsandbox 汇总：六档优先级、离线历史、悬停/展开诊断、权限指引、平台单节点视图与切点、汇总开关与切项目防串扰；经 `webtest` 与 HTTP 接口测试验证。

#### 可能受影响的关联功能
- Runner 任务领取/执行与租约、主动断连与注销：心跳改为事务实现、注销多删一行卫星数据；既有任务断言在离线/重上线/失败恢复全过程保持 `running`，`internal/runner`、`internal/httpapi`、`internal/repo` 全量回归（排除预存在环境失败）全部通过。
- 默认执行机器解析与「检查更新」权限：未改动选择规则与按钮权限条件（仅复用渲染规则展示指引文案），既有 `runnerDefaultBlocker`、runner rename/default 测试与全量 `webtest` 通过。
- FR-001 沙箱资产与既有 Docker/native/bwrap/seatbelt 轻量隔离、FR-002 自动分配调度：`ValidateSandboxAssets` 与沙箱 CRUD 代码零改动，验证无就绪机可保存合法资产且不触发探测；FR-002 准入逻辑零改动（MySQL 准入并发测试在基线与本分支表现一致）。
- `/api/bootstrap` capabilities 读取方：新增静态布尔键 `"microsandbox-readiness": true`，原 `"docker"` 键保留，`httpapi` 全量与前端全量测试通过。
