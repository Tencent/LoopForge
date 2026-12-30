# FR-004 独立代码评审报告 · 执行机器 Microsandbox 就绪探测与状态展示（SPEC v0.5）

- 需求身份：`loop-forge-fr-004-microsandbox-readiness-v05`
- 评审角色：全栈开发 LOOP · 独立评审（不采信实现者/验证节点的测试声明，所有核验均本轮独立执行）
- 评审日期：2026-12-30

## 1. 评审模式与范围

| 项 | 值 |
| --- | --- |
| 评审模式 | `delegation`（OCR CLI 选取文件与规则，宿主 Agent 逐文件分析） |
| OCR 版本 | `open-code-review v1.15.5 (fcc59d0f)`。系统未预装 `ocr`，按技能规则 `npm install -g --prefix <workspace>/.agentflow/runtime @alibaba-group/open-code-review` 安装到工作区可写前缀（nvm 目录只读） |
| 仓库 | `LoopForge`（github:manzusaka/LoopForge），本地 `./LoopForge` |
| 修订范围 | range 模式 `--from dev --to HEAD`；merge-base `cff1ac37cd196cfe55e8ade904c22eb7a3e32e73`（= `origin/dev`）；目标 `HEAD = ce45c68`（分支 `feature/requirement-5-20261229-1652`） |
| 覆盖提交 | `524e1dd`（初始实现）→ `9cec74a`（对抗审查修复）→ `ce45c68`（验证节点修复 msb 版本解析） |
| 工作区状态 | 干净（`git status` 无改动）；range 模式不含暂存/未暂存/未跟踪文件 |
| 业务背景来源 | 任务书内联 SPEC v0.5 全文（R1–R5、NFR-001~004、Q19/Q21/Q22）、`implement.md`、验证节点交付摘要与返工反馈；经 `--background` 传入 OCR preview |
| OCR 命令 | `ocr delegate preview --format json --from dev --to HEAD --repo .`；`ocr delegate rule --format json --from dev --to HEAD --repo . <16 paths>`（两步同范围） |

## 2. 文件覆盖

`total_files = 22`，`reviewable = 16`，`excluded = 6`。

### 2.1 已评审（reviewed_files = 16）

| # | 路径 | 状态 | 规则组 | 结论 |
| --- | --- | --- | --- | --- |
| 1 | `internal/domain/runner.go` | modified | Go | 已评审。`parseRunnerVersion` 纯提取、`versionAtLeast` 语义不变；`RunnerVersionMicrosandbox="0.14.0"`；`SupportMicrosandbox` 组合平台+版本门槛 |
| 2 | `internal/domain/runner_microsandbox.go` | added | Go | 已评审。平台白名单、支持分类、Q22 七字段模型、版本规范化（`ce45c68` 增加「取最后一个空格分隔 token」）、固定文案、报告校验、有效就绪与平台视图。发现 L6 |
| 3 | `internal/engine/cloud_pool.go` | modified | Go | 已评审。`MicrosandboxPoolCandidates` 只读投影，`pool.serves`+`poolRunnerCapable`，不动调度准入 |
| 4 | `internal/httpapi/runner_microsandbox.go` | added | Go | 已评审。专项上报端点（Bearer 身份、`ValidateMicrosandboxReport` 400、陈旧纪元 200 no-op）；`microsandboxPersonalSharedReadyCount` 按 ID 去重 |
| 5 | `internal/httpapi/runners.go` | modified | Go | 已评审。列表/默认/平台状态视图装配、注册仅合并版本、心跳响应 `onlineSeq`。发现 L3、L5 |
| 6 | `internal/httpapi/server.go` | modified | Go | 已评审。路由 `/runners/microsandbox/report`（`g` 为根组，`isRunnerAgentPath` 对 `/runners/` 前缀放行，已核对）；capabilities 静态布尔 |
| 7 | `internal/repo/models.go` | modified | Go | 已评审。`online_seq` 列、卫星表模型（无 `runner_version`） |
| 8 | `internal/repo/runner_microsandbox.go` | added | Go | 已评审。`attachRunnerMicrosandbox`、`ApplyRunnerMicrosandboxReport`（纪元围栏）、`mergeRunnerMicrosandboxTx` 部分列更新。发现 L2；在 MySQL 8.0 上独立验证通过（见 §5） |
| 9 | `internal/repo/runners.go` | modified | Go | 已评审。注册 1/+1、心跳改事务+行锁+纪元维护、离线递增、注销清理卫星。发现 L4 |
| 10 | `internal/runner/client.go` | modified | Go | 已评审。协议字段与 `ReportMicrosandbox`（错误不含响应正文） |
| 11 | `internal/runner/daemon.go` | modified | Go | 已评审。prober 生命周期、注册/心跳 `onlineSeq` 接线、`heartbeatFailed` 恢复触发、`runnerVersion` 提升为 0.14.0。发现 M1 |
| 12 | `internal/runner/microsandbox.go` | added | Go | 已评审。固定四命令 argv、10s 共享预算、单飞、跨纪元丢弃、版本独立查询。发现 M1、M2 |
| 13 | `migrations/061_runner_microsandbox.sql` | added | SQL | 已评审。MySQL `information_schema` 幂等判存；无破坏性 DDL。发现 L1 |
| 14 | `web/app/runners.js` | modified | JS | 已评审。六档优先级与 SPEC R4 表一致；全部动态值经 `escapeHTML`；汇总仅在 `auto` 模式追加；`<details>` 展开态跨渲染恢复 |
| 15 | `web/product-v4.css` | modified | default | 已评审。`#runnersView` 作用域 `.runner-msb-*`，无全局选择器 |
| 16 | `webtest/tests/runners-microsandbox.test.mjs` | added | JS | 已评审。10 个用例覆盖位置/优先级/权限/双失败/未知版本/离线/汇总/15s 轮询与迟到响应/`epochValid=false`/英文无中文泄漏 |

### 2.2 跳过（skipped_files = 0；excluded_files = 6）

以下 6 个文件被 OCR `default_path` 规则排除（`*_test.go` 默认不纳入评审计数），**未计入 reviewed**；评审过程中仅作为证据读取了相关片段：

| 路径 | 排除原因 |
| --- | --- |
| `internal/domain/runner_microsandbox_test.go` | default_path |
| `internal/engine/cloud_pool_microsandbox_test.go` | default_path |
| `internal/httpapi/runners_microsandbox_e2e_test.go` | default_path |
| `internal/httpapi/runners_microsandbox_test.go` | default_path |
| `internal/repo/runner_microsandbox_test.go` | default_path |
| `internal/runner/microsandbox_test.go` | default_path |

`coverage_rate = reviewed_files / reviewable_files = 16 / 16 = 100%`（按 OCR 可评审文件计）。

## 3. 发现（按严重度）

### Critical（0）

无。

### High（0）

无。

### Medium（3）

#### M1 · 纪元切换触发的「立即检查」会被单飞静默丢弃，新纪元就绪最多延迟 60 秒

- **位置**：`internal/runner/microsandbox.go:230-234`（非阻塞获取 `readySem`，失败即 `return …, false`）；`internal/runner/daemon.go:620-625`（`SetOnlineSeq(response.OnlineSeq)` 后紧接 `p.trigger()`）
- **类别**：bug（SPEC 偏离，失败安全）
- **触发条件**：一轮就绪检查仍在执行（最长 10s，`msb doctor`/`docker info` 慢）时，服务端纪元变化并由心跳响应带回新 `onlineSeq`（机器被标记离线后恢复、Runner 版本变更、重新注册）。
- **行为**：`trigger()` → `runReadyRound()` 因 `readySem` 被占直接返回；旧轮结束后检测到 `onlineSeq != roundSeq` 丢弃结果（`microsandbox.go:260-265`）。结果是**新纪元没有任何一次探测**，直到下一个 60s ticker。
- **影响**：SPEC R2「启动、注册或恢复在线时立即检查」在该窗口内不成立；页面在 ≤60s 内显示「未就绪 · 尚未获得有效检测结果」、项目计数少 1 台。不影响正确性（旧报告不会恢复计数），仅影响恢复时延。网络恢复场景下 prober 的 60s ticker 一直在本地跑，重叠概率不为零。
- **证据**：源码观察（非运行时复现）。现有测试 `TestMicrosandboxStaleRoundDiscardedWhenEpochChangesMidRound`（`microsandbox_test.go:617`）在 `SetOnlineSeq(2)` 后**没有**调用 `trigger()`，因此该路径未被覆盖。
- **修复建议**：在 `runReadyRound` 因信号量忙而返回时，若 `p.onlineSeq` 已不同于在途轮的 `roundSeq`，置一个 `pending` 标志；在途轮释放信号量（无论丢弃与否）后若 `pending` 则立即再触发一次。补充一条「阻塞 `msb doctor` 期间 `SetOnlineSeq(2)` + `trigger()`，释放后断言新纪元探测确实执行」的测试。

#### M2 · `msb doctor` 通过条件额外要求退出码 0，SPEC R1 表未规定

- **位置**：`internal/runner/microsandbox.go:250` — `doctorOK = err == nil && strings.Contains(out, "Host setup is ready")`
- **类别**：bug（规格歧义，潜在误判）
- **触发条件**：真实 `msb doctor` 输出含 `Host setup is ready` 但以非零退出码结束（例如带警告退出）。
- **行为**：实现判为未就绪；SPEC R1 表写明「输出包含 `Host setup is ready` 即通过，无需匹配整行或末尾标点」，未提及退出码。
- **影响**：可能将实际就绪的机器显示为「未就绪 · 请运行 msb doctor」。反向（退出 0 但无目标文本）实现与 SPEC 一致判失败。验证节点黑盒使用的是伪 `msb`，真实 CLI 行为未在本轮验证。
- **证据**：源码观察；验证节点交付摘要亦建议「SPEC 评审确认 `msb doctor` 是否要求退出码 0」。
- **修复建议**：由 SPEC 负责人确认。若采用文本判定：改为 `err == nil || isExitError(err)` 之类区分「无法执行/超时」与「非零退出」后仅看文本；若采用退出码判定：更新 R1 表并补充测试锁定。

#### M3 · FR-004 全部测试仅运行于 SQLite，实现记录中的 MySQL 验证声明对该组测试不成立

- **位置**：`internal/repo/opentest.go:71-93`（`OpenTest()` 固定打开 SQLite，不读取 `AGENTFLOW_TEST_MYSQL_DSN`）；六个 FR-004 测试文件全部调用 `OpenTest()`，无 MySQL 分支
- **类别**：test / 验证证据
- **触发条件**：按实现记录执行 `AGENTFLOW_TEST_MYSQL_DSN=… go test ./internal/repo -run "Microsandbox|…"`。
- **行为**：环境变量对该组测试无效，测试实际仍在 SQLite 上通过；「验证 `DATETIME(6)`/行锁/部分更新在 MySQL 工作正常」的结论没有该命令支撑。
- **影响**：MySQL 专属路径（`lockRunner` 的 `SELECT … FOR UPDATE`、`upsertColumns` 的 `ON DUPLICATE KEY UPDATE`、`online_seq + CASE WHEN status <> ?`、时间精度）在仓库内没有自动化覆盖；未来回归不会被 CI 捕获。
- **证据**：源码核对；本轮评审另起 MySQL 8.0.46 临时容器，用临时测试（已删除）独立跑通纪元生命周期/并发/等 `checkedAt` 拒绝等场景（见 §5），**代码在 MySQL 上行为正确**，因此这是覆盖与证据问题，不是代码缺陷。
- **修复建议**：参照 `internal/repo/bot_dbtime_test.go:70-84` 的 `openBotMySQL` 模式，为 `runner_microsandbox_test.go` 增加 MySQL 变体（DSN 未设时 `t.Skip`）；修正实现记录中的验证表述。

### Low（6）

#### L1 · 迁移 061 使用 `DATETIME(6)`，与仓库约定及 AutoMigrate 路径（`datetime(3)`）不一致

- **位置**：`migrations/061_runner_microsandbox.sql:22,32`
- **证据**：`grep -rhoi "DATETIME([0-9])" migrations/*.sql` → `DATETIME(3)` 84 处，`DATETIME(6)` 仅 061 的 2 处；本轮在 MySQL 上经 `repo.Open()` 建表得到 `checked_at datetime(3)`（已查询 `information_schema` 确认）。
- **影响**：两条「幂等」建表路径产生不同精度。代码写入前已 `Truncate(time.Microsecond)`，ms 精度下 Runner 的 `+1ms` 单调步长仍成立，功能无影响。
- **建议**：统一为 `DATETIME(3)`。

#### L2 · 卫星表挂载查询失败被静默吞掉

- **位置**：`internal/repo/runner_microsandbox.go:43-45`（`if err := …Find(&rows).Error; err != nil { return }`）
- **影响**：瞬时 DB 错误时所有机器渲染为「未就绪 · 尚未获得有效检测结果」、`microsandboxReady` 计 0，而请求仍 200。与 `Runners()` 无错误返回的签名一致，但未记录日志。
- **建议**：至少记录日志；长期可让 `RunnersForUser`/`Runners` 暴露错误。

#### L3 · 每次心跳额外一次 `Runner()` 全量读取仅为取回 `onlineSeq`

- **位置**：`internal/httpapi/runners.go:1019-1021`；`internal/repo/runners.go:337-343`（`Runner()` 现在还会执行卫星挂载查询）
- **影响**：每台机器每 30s 多 2 条查询；若该读取失败，响应缺少 `onlineSeq`，Runner 保持旧纪元直至下次心跳（≤30s）。
- **建议**：让 `RunnerHeartbeat` 直接返回更新后的 `onlineSeq`。

#### L4 · `MarkRunnerOffline` 的 `CASE WHEN status <> ?` 依赖 GORM map 键字典序保证求值顺序

- **位置**：`internal/repo/runners.go:596-598`
- **证据**：GORM `Updates(map)` 按键排序生成 SQL，`online_seq` 字典序先于 `status`，因此在 MySQL 左到右赋值语义下 `status` 取的是更新前值。本轮在 MySQL 8.0 上验证连续两次调用仅递增一次（正确）。
- **影响**：当前正确；若 GORM 改变排序或有人改为结构体更新，MySQL 下语义会变。即便失效，`MicrosandboxEffectiveReady` 仍按 `Status==Online` 兜底，重新上线心跳也会递增，故不会导致错误计数。
- **建议**：加注释说明依赖关系。

#### L5 · 未登录的 `GET /api/runners` 现在额外暴露所有机器的 msb / Docker 服务端版本

- **位置**：`internal/httpapi/runners.go:233-238`（管理员/公开路径对 `!signedIn` 也返回）
- **影响**：与已公开的 `runnerVersion/os/arch` 同一暴露级别，内容已脱敏（无原始输出/地址/凭据），但扩大了未认证指纹面。
- **建议**：`!signedIn` 时将 `microsandbox.msbVersion/dockerVersion` 置空。

#### L6 · `MicrosandboxReport.Ready` 为死协议字段

- **位置**：`internal/domain/runner_microsandbox.go:70`
- **影响**：服务端解码后从不使用（统一由 `doctorReady && dockerReady` 重算）；Runner 也从不发送。无害但易误导。
- **建议**：删除或在注释中明确「忽略」。

## 4. 重大行为变化（独立于缺陷列表）

| # | 变化 | 位置 | 之前 → 现在 |
| --- | --- | --- | --- |
| B1 | Runner 自报版本提升 | `internal/runner/daemon.go:1846` | `0.13.10` → `0.14.0`。所有基于本分支构建的 Runner 都通过 `SupportMicrosandbox` 门槛；维护模块「检查更新」比较基准同步变化。发布时需确保平台提供的 Runner 构建版本一致，否则会出现「客户端比平台新」的提示 |
| B2 | 心跳改为事务 + 行锁并维护在线纪元 | `internal/repo/runners.go:433-503` | 原先无锁 `Updates`；现在每 30s 心跳在 MySQL 上对 `runners` 行 `SELECT … FOR UPDATE`，并在「离线→在线」或「Runner 版本变化」时 `online_seq+1`。与其他持有 `runners` 行锁的事务串行化 |
| B3 | 新增表与列 | `migrations/061_runner_microsandbox.sql`；`models.go` | `runner_microsandbox` 表 + `runners.online_seq BIGINT NOT NULL DEFAULT 0`。加性、幂等；旧 Runner 行 `online_seq=0` 在下次心跳置 1 |
| B4 | Runner 机器面协议扩展 | `server.go:751`；`runners.go:941-957,1019-1021`；`client.go` | 新端点 `POST /runners/microsandbox/report`（Bearer 会话鉴权）；注册/心跳响应新增 `onlineSeq`；注册请求新增可选 `microsandbox`（服务端只合并版本，绝不采用就绪） |
| B5 | 用户面 API 扩展 | `runners.go:233-238,270-272,318-326,367-372`；`server.go:950` | `GET /api/runners`、平台状态新增 `microsandbox` 视图对象；`GET /api/runners/default` 新增 `microsandboxReady`（viewer/非可写成员为 0）；`/api/bootstrap` capabilities 新增静态 `"microsandbox-readiness": true` |
| B6 | 注销同时删除卫星行 | `internal/repo/runners.go:1240-1242` | 之前仅删除 `runners` 行 |
| B7 | 每 60s 重新执行四条命令并发送 3 次上报 | `internal/runner/microsandbox.go:176-185,303-334` | 版本查询按 SPEC「暂按相同时点独立发起」每轮重做；即使版本未变也会发送 2 次仅版本上报并更新 `updated_at`。符合 SPEC，属信息性说明 |
| B8 | Runner 每 60s 以任务身份执行 `msb`/`docker` 固定命令 | `microsandbox.go:67-79` | 新增本机子进程调用；不提权、不装 shell、stderr 与 `docker info` stdout 直接丢弃 |

## 5. 实际执行的核验与结果

### 5.1 静态检查

| 命令 | 结果 |
| --- | --- |
| `go build ./...` | 通过 |
| `go vet ./internal/domain ./internal/repo ./internal/engine ./internal/httpapi ./internal/runner ./web` | 通过（无输出） |
| `gofmt -l <改动包>` | 列出 4 个文件（`domain/analytics.go`、`repo/knowledge_usage.go`、`httpapi/evolution_*_test.go` ×2），**均不在本次 22 个改动文件内**，为基线预存在；改动文件干净 |
| `git diff --check cff1ac3..HEAD` | 通过 |

### 5.2 Go 测试（SQLite，本轮独立执行）

| 命令 | 结果 |
| --- | --- |
| `go test -count=1 ./internal/domain` | ok |
| `go test -count=1 ./internal/repo`（全量） | ok 19.1s |
| `go test -count=1 ./internal/engine -run Microsandbox` | ok |
| `go test -count=1 ./internal/runner -run 'Microsandbox\|TestDaemonRegisterSendsKnownMicrosandboxVersions'` | ok |
| `go test -count=1 ./internal/runner -skip '^TestRunnerStartsPanelBrowserInRunSandbox$'`（全量，排除 1 个 Chromium 依赖用例） | ok 123.6s |
| `go test -count=1 ./internal/httpapi -run 'Microsandbox\|RunnerMicrosandbox\|TestLegacyRunnerCompat' -v` | 6/6 PASS（EndToEndRecoveryNoGraceAndHoneypot、ReportAuthValidationAndTokenRotation、LegacyRunnerCompat、ProjectSummaryPermissionsAndDedup、PlatformNodeSwitchAndSplitPass、ReconnectViewEpochValidAndRegisterVersionMerge） |

### 5.3 前端测试（本轮独立执行）

| 命令 | 结果 |
| --- | --- |
| `node --test tests/runners-microsandbox.test.mjs`（webtest） | 10/10 pass |
| `npm test`（webtest 全量） | tests 746 / pass 745 / fail 0 / skipped 1（套件自带 skip），exit 0 |

### 5.4 MySQL 8.0 独立验证（评审自建，临时容器已销毁）

- 启动 `mysql:8.0`（实际 8.0.46）临时容器，`AGENTFLOW_TEST_MYSQL_DSN` 指向该实例。
- 先按实现记录口径执行 `go test -p=1 ./internal/repo -run "Microsandbox|RunnerHeartbeat|RegisterRunner|Offline"`：全部 PASS，但核对 `OpenTest()` 后确认**这些测试实际跑在 SQLite 上**（见 M3）。
- 随后以临时测试文件（`internal/repo/zz_review_mysql_tmp_test.go`，运行后已删除，`git status` 干净）直接经 `repo.Open(dsn)` 在 MySQL 上验证：
  - 新建注册 `online_seq=1`；同版本首心跳不递增；就绪+版本落库且 `epochValid=true`；
  - 重复心跳（相同 `checkedAt`）+ 仅 Docker 版本 → `checkedAt` 不变、Docker 版本合入（R3.2/R3.3）；
  - `MarkRunnerOffline` 连续两次仅递增一次（`CASE WHEN` 语义正确）；离线后历史保留、`countedReady=false`、`epochValid=false`；
  - 旧纪元失败报告被忽略；心跳重上线递增至 3，附带旧纪元报告被丢弃、不恢复计数；新纪元即使 `checkedAt` 更旧也被接受；心跳版本变更递增至 4；注销删除卫星行（R2.1/R2.2/R3.1/R3.6）；
  - 16 个并发报告（外部持有 `runners` 行锁制造竞争）：3/3 轮「等 `checkedAt` 的第二个报告被拒绝」成立，未观察到陈旧快照覆盖；顺序对照组 i=15（最新）获胜。
- 曾怀疑 REPEATABLE READ 下 `Take(&existing)` 在等锁后读到陈旧快照；CLI 两会话初步观察到的「陈旧」经复核为 `docker exec` 启动时延导致未实际竞争的时序伪影，**不构成缺陷**，未列入发现。`mergeRunnerMicrosandboxTx` 的读取依赖「`runners` 行锁先串行化写者、读视图在锁后建立」这一前提，当前成立。

### 5.5 未执行或受限项

| 项 | 原因 |
| --- | --- |
| `go test -race` | 宿主机无 `gcc`（`-race` 需要 cgo） |
| 3 个 Chromium 依赖用例（`TestMainBotBrowserStartsAndDrivesRunBrowser`、`TestBrowserStreamPushesFramesAndRunsCommands`、`TestRunnerStartsPanelBrowserInRunSandbox`） | 宿主机无 `chromium`；基线同样失败，与本次改动无关 |
| `./internal/httpapi` 全量、`go test ./...` 全量 | 未在本轮执行；仅运行与改动相关的 6 个用例 + 其余 4 个改动包全量。实现记录与验证节点均报告全量中仅基线预存在环境用例失败 |
| 真实 `msb` / `docker` 二进制黑盒 | 评审环境无 `msb`；`msb doctor` 真实退出码行为未验证（见 M2） |
| 像素级原型比对 | `web.zip` 原型不在工作区（与实现记录一致） |

## 6. 需求 / Spec 符合性结论

| 需求 | 结论 | 依据 |
| --- | --- | --- |
| R1 探测规则与四条固定命令 | 符合，**除 `msb doctor` 退出码歧义（M2）** | `microsandbox.go:249-256,344-349`；argv 契约测试 |
| R1.1–R1.3 场景 | 符合 | 就绪与版本独立；失败项固定文案 `BuildMicrosandboxMessage` |
| R2 周期与恢复 | 基本符合；「立即检查」在单飞冲突窗口内退化为 ≤60s（M1） | `daemon.go:443-448,618-625`；`microsandbox.go:143-172` |
| R2.1/R2.2 无宽限、离线历史、重上线不恢复旧计数 | 符合（SQLite 与 MySQL 均独立验证） | `MicrosandboxEffectiveReady`；§5.4 |
| R3 Runner 门槛、`RunnerVersionMicrosandbox`、`SupportMicrosandbox`、无重复记录版本 | 符合 | `runner.go:210-217`；卫星表无 `runner_version` |
| R3.1–R3.3 场景 | 符合 | §5.4 逐条验证 |
| R4 卡片六档优先级、位置、悬停、离线 | 符合 | `runners.js:381-486`；webtest 10/10 |
| R5 项目统计（去重、满载计入、平台 0/1、viewer 为 0） | 符合 | `runner_microsandbox.go`（httpapi）；`BuildPlatformMicrosandboxView` |
| NFR-001 10s 预算、不重叠、版本不阻塞 | 符合 | 三组独立信号量；版本在独立 goroutine |
| NFR-002 固定命令、不提权、脱敏 | 符合；未登录列表新增版本暴露见 L5 | `defaultMicrosandboxRunCmd` 无 `SysProcAttr`/shell；服务端常量 `message` |
| NFR-003 切项目丢弃迟到响应、仅版本更新不改状态 | 符合 | 前端既有守卫；`mergeRunnerMicrosandboxTx` 列级更新 |
| NFR-004 旧 Runner 兼容、保存资产不触发探测 | 符合 | `Microsandbox` 为可选指针；GET 处理器纯读 |
| 移除需求（KVM/JSON 分项/300s 宽限/手动重检） | 符合 | 静态检索无相关命令、端点、文案 |
| Q19 / Q21 / Q22 | 均按**暂拟方案**实现并由测试锁定；SPEC 中仍为「待确认」，若改选备选需同步调整实现与测试 | 实现记录与源码一致 |

## 7. 交付状态备注

- PR #5（base `dev`）远端 head 仍为 `9cec74a`；本地 `HEAD=ce45c68` 领先 `origin/feature/requirement-5-20261229-1652` 1 个提交（验证节点的 msb 版本解析修复）。**该提交需推送后才会进入 PR**，否则生产中 msb 版本将恒为「未知」。
- 本评审仅评审，未修改、提交或推送任何代码；临时测试文件与 MySQL 容器均已清理。

## 8. 结论

- Critical / High 阻断问题：**无**，不构成 REJECT。
- Medium 3 项：M1（SPEC「立即检查」在单飞冲突窗口内退化，失败安全）、M2（`msb doctor` 退出码需 SPEC 确认）、M3（FR-004 测试无 MySQL 覆盖且实现记录的 MySQL 验证表述不准确；代码本身在 MySQL 上经本轮独立验证正确）。
- Low 6 项：L1–L6。
- 总体：实现与 SPEC v0.5 在 R1–R5、NFR-001~004 上**符合**，Q19/Q21/Q22 按暂拟方案落地；两处规格层面的偏离/歧义（M1、M2）均不影响计数正确性。建议在代码验收或 PR 审查阶段处理 M1（补一次重触发）与 M3（补 MySQL 测试），并由 SPEC 负责人裁定 M2。
