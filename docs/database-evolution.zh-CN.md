# LoopForge 数据库现状与演进计划

## 已落地的范围

开源版通过 [Store](../internal/repo/repo.go) 把会话、运行、需求等领域仓库组装到同一个 GORM 连接上。各领域共用数据库。[模型清单](../internal/repo/models.go) 和 SQL 迁移共同描述数据结构。在隔离的 MySQL 9.6 空库中，仅执行 `repo.Open` 得到 109 张表，其中 56 张表含 63 个 JSON 列。这个数字属于该次空库初始化，无法代表所有升级过的实例。评估每个 JSON 列时，重点看它是否被频繁检索、整体改写或重复存储。

本轮增加分域的个人与项目记忆、需求小队、任务、消息、项目评测版本、对象清理队列、会话消息、插件版本、项目授权、授权历史和升级记录，并补充近期需求排序索引。旧的会话正文保留兼容。应用启动在同一个 MySQL 连接上持有建表锁，批量读取列和索引清单，缺项才补建。另有数据库发布锁保护数据迁移。并发建表测试与重复启动测试分别验证这两个阶段的行为。

### 升级时哪些步骤会自动执行

|启动方式|数据迁移行为|
|---|---|
|兼容的单机安装与 start.sh 发布入口|执行升级、备份和校验。无待处理项时跳过写入|
|原生单进程 scripts/start-single.py|由同一启动命令升级并启动，持有进程锁直到退出|
|直接 Compose 启动或重启|通过 schema-check 或启动前检查阻止遗漏的发布，需走正式升级入口处理待迁移项|
|多实例、外接 MySQL|scripts/release-managed.py 对接发布控制器，停写后自动备份、升级、校验、再启动，服务启动前执行 check|
|直接启动平台二进制|只补缺失表、列和索引，不能代替版本化的数据升级|

完整命令、手工评审边界、备份与回退见[升级说明](upgrade-runtime.zh-CN.md)。执行记录按相对路径和校验值保存，同号的不同脚本分别记账。旧库不全量回放历史 SQL。

### 运行恢复查询

[执行器](../internal/engine/run_state.go) 启动、被唤醒和每两秒轮询时都会检查中断运行。过去候选发现调用 `Runs()`，先读全部运行，再为每条加载节点和产物元数据。即使只有少量运行需要处理，开销也随全部历史增长。

现在 [RunRecoveryCandidates](../internal/repo/run_recovery.go) 通过一条带状态条件的 SQL 选择运行中和等待中的记录，跳过工作区和已退役的群组运行。它只取必要的标识、状态、时间和工作流快照中的两个字段，等待中的运行额外读取单仓和多仓配置以兼容历史对齐任务。现有 `idx_runs_status` 可以支持状态筛选。候选记录不能作为授权或恢复依据。[恢复逻辑](../internal/engine/run_recovery.go) 仍要重新读取最新进度，核对审批节点、取消、租约、工作区归属与代次。普通人工审批不会因此自动通过。

基准测试使用 Apple M3 Pro、Go 1.26.11，单进程，每组 7 次。临时库中有 495 条成功、5 条运行中的记录，每条含 1 KiB 输入和一个含 8 KiB 输出的节点。

| 候选发现 | 原平均耗时 | 新平均耗时 | 每次 SQL 数 |
| --- | ---: | ---: | ---: |
| 本机 MySQL 9.6，经 Unix socket | 390.58 ms | 0.459 ms | 1001 → 1 |
| SQLite 测试库 | 68.59 ms | 0.070 ms | 1001 → 1 |

数据只涉及候选发现。仍需按实际活跃量评估后续进度复读、租约竞争及大量待审批记录的开销。这个测试无法推算 CLI 连接、模型首字或用户端响应时间。

默认使用 SQLite。若设置 `AGENTFLOW_QUERY_TEST_MYSQL_DSN`，请指向可丢弃的独立测试库，建表发生在测试事务之前。

```sh
go test -p 1 -parallel 2 -run '^TestRunRecoveryCandidates$' -bench '^BenchmarkRunRecoveryDiscovery$' -benchtime=7x -benchmem -count=1 ./internal/repo
go test -p 1 -parallel 2 -run '^Test(ResumeInterruptedRuns|InterruptedRunRecovery|AlignOnlyApproval|ResumeSettlesCancel|APIResumePaused|APIRetryIsClaimed|RetryOnDeadBoundHost|SameInstanceResume|DrainParksRunning|FinishInterrupted)' -count=1 ./internal/engine
```

## 热点读取与兼容

- 调度状态、工作流删除和确认预览改用限定范围的查询。审批角标只取等待状态的必要字段，按项目与负责人筛选。完整列表和运行详情仍保留旧接口。
- [最近消息](assistant-storage.zh-CN.md)根据会话与位置读取。未写入新行的旧会话可按窗口取正文。默认双写兼容旧版。分行格式支持跨格式搜索、分析、分支、附件与执行记录读取。正式切换使用停写备份、回填、校验、切换和回退工具。普通升级保留旧数组。
- 项目空间汇总状态和最近六条需求。按 project_id、updated_at、id 建索引，排序同一时间的记录时以 ID 消除歧义。
- 插件元信息、项目授权及审计记录分表存储。授权变更时做事务校验，读取时对照最新项目权限。

## 需求写入、分页和小队轮询

- 平台分配 ID 且没有父需求、前置依赖的新需求按项目锁分配编号，使用只插入语义，同一事务保存附件。显式 ID、编辑和关联需求仍检查依赖图。校验只读取关系字段，落库前持有项目锁重新检查，避免并发形成循环。
- 已有库启动时由 [增量建表逻辑](../internal/repo/automigrate.go) 为 `issues(project_id, number)` 补建非唯一索引 `idx_issues_project_number`。无需重排旧编号。索引加快每个项目的 `MAX(number)` 查询，不承担并发互斥。大表首次建索引需要预留时间和磁盘空间。已安装索引可通过 `SHOW INDEX FROM issues WHERE Key_name='idx_issues_project_number'` 核对，顺序应为 `project_id`、`number`。
- 指定项目和页大小、不带其他过滤的需求列表先校验项目权限，在一次事务中统计总条数与读取当页。按更新时间、编号和 ID 倒序。搜索和其他过滤仍按原匹配规则处理项目范围内的需求。未指定项目的全局列表仍会读取历史记录。
- 需求与任务状态同步只读摘要，按批查询存在任务关联的需求，状态变化才写入。一次运行状态查询失败会跳过该轮同步，避免把运行中的任务误判为已删除。任务状态更新同时校验原运行和状态，保留无关字段。每轮仍会读取任务摘要，任务总数会影响耗时。
- 小队轮询在查询版本号时同时检查项目成员、角色和执行状态。版本相同也重新鉴权。新消息、执行状态变化、尚未关联的执行、超时提问都会进入完整处理流程。返回无变化时不读取聊天内容和任务正文。

### 复现与边界

[回归测试和基准](../internal/httpapi/issue_load_test.go) 只用内存 SQLite。混合测试通过真实路由及登录会话并发创建需求、读取分页、轮询小队。四个并发请求流各执行八次，其中两个负责创建需求。测试验证响应、分页一致性、落库数量和编号。另有[旧表升级测试](../internal/repo/issue_pages_test.go)在已有需求表中移除该索引后运行两次启动逻辑，检查记录保留、索引恢复、查询计划和下一编号。

```sh
export GOMAXPROCS=2 GIN_MODE=release
go test -p 1 -parallel 1 -count=1 -run '^Test(IndependentIssue|IssueNumberIndexUpgrade|IssuePageAndPoll|IssueConcurrentCreation|SquadPoll|TaskSync|SyncTasks|SyncIssuesToLatest)' ./internal/repo ./internal/httpapi
go test -p 1 -parallel 1 -cpu=2 -run '^$' -bench '^BenchmarkIssueTraffic$' -benchmem -benchtime=8x -count=3 ./internal/httpapi
```

基准在 Apple M3 Pro、Go 1.26.11 上运行。每个场景预置同一项目的 200 条需求，其中 199 条含 8 KiB 描述，小队轮询对应的需求含 256 KiB 描述。直接调用已登录用户的 HTTP 处理器，每组 8 次，取三组每次平均耗时和分配字节数的中位数。

| 场景 | 原耗时 | 新耗时 | 原分配字节 | 新分配字节 |
| --- | ---: | ---: | ---: | ---: |
| 新建无关联需求 | 19.848 ms | 0.408 ms | 14,601,500 | 135,091 |
| 项目首页 20 条 | 10.198 ms | 2.285 ms | 9,144,816 | 1,235,569 |
| 小队版本无变化 | 1.185 ms | 0.080 ms | 890,518 | 18,383 |

这些数字仅适用于上述样例。基准没有启动外部服务，未包含浏览器、网络、MySQL 锁竞争或模型响应时间。测试库限制为单个连接，混合测试用于验证并发正确性。生产并发容量和尾延迟仍须依据实际数据规模与部署环境测量。

## 收敛重复字段和旧格式

为每个领域登记负责写入的仓库、权威字段、派生列和保留期限。工作流快照继续用于历史重放，查询用的派生列需能从权威数据重建。逐项核对 `runs.repository` 与 `runs.repositories`、执行上下文与配额列的一致性。待全部在线读写方切换、旧读回退次数为零、备份恢复演练通过后，单独发布停止双写与旧列清理。不可逆变更与业务切换分开，保留恢复窗口。
