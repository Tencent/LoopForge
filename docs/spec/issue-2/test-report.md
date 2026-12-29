# test-report.md — [Microsandbox v0.2] FR-001 维护 Microsandbox 沙箱资产 · 独立测试验证（第 4 轮：M-4 返工后复测）

- 平台工作项：`loop-forge-fr-001-microsandbox-assets`
- 仓库：LoopForge（`github:manzusaka/LoopForge`）；基线 `dev@e66fbac1`；工作分支 `feature/requirement-2-20261228-1316`
- **被测版本：`0c141598`**（第 3 轮评审返工提交，仅修 M-4；提交链 `c4401c90` → `31d341d9` → `351f0e04` → `afd0ac61` → `3217a296` → `0c141598`，PR #3 目标 `dev`，未合并）。测试开始时本地 HEAD = `origin/feature/requirement-2-20261228-1316` = `0c141598`，工作区干净。
- 执行日期：2026-12-29；执行者：全栈开发 LOOP-测试验证节点
- 本轮性质：评审节点（`docs/spec/review.md` 第 3 轮）对 `3217a296` 判定 `rework`，唯一返工项 **M-4**（Dockerfile 续行行尾 `\` 之后有空格/制表符时合法 Dockerfile 被误拒 `未知指令 &&`，存量 Docker 资产同样无法再保存）。本轮按"仅修复失败项"策略独立复测 M-4（RED→GREEN + **真实 Docker 29.10.2 / BuildKit 对照**），并对 AC-01～18 全量重新执行。
- **结论先行：REWORK（1 项新缺陷）**。
  - ✅ **M-4 已修复并通过独立验证**：同一探针在旧版本 `3217a296` 上复现（领域层 7/9 条误拒、行号错位、指令被拆分；HTTP 新建 microsandbox / docker / 存量改名均 400），在被测版本 `0c141598` 上全部通过；修复的修剪范围（仅空格与制表符）与 Docker 实际解析**逐类一致**（Docker 对 `\` 后的 VT / FF / NBSP 同样报 `unknown instruction`，检查器亦拒绝）。全量 Go / webtest / MySQL / 浏览器用例结果与 `dev` 基线及第 3 轮逐例一致，**本轮修复未引入回归**。
  - ❌ **新发现 1 项 Medium 缺陷 D-R4-01**：`CMD` / `ENTRYPOINT` 的**多行 JSON exec 形式**（`CMD ["sleep", \` 换行 ` "1"]`）被检查器误拒为 `JSON 数组形式不合法`，而本机 Docker 实测 **exit 0 且镜像 `Cmd=["sleep","1"]` 正确**。根因在首行分支（`dockerfile_check.go:63`）未剥离续行符 `\`，残留的 `\` 进入参数内容后使 `json.Unmarshal` 失败。该代码自功能首个提交 `c4401c90` 起未变，**非本轮 M-4 修复引入**，历轮 Docker 对照未覆盖 exec 形式故未被发现。影响 Docker 与 Microsandbox 保存（Q20 合法内容被拒），并使含该写法的存量 Docker 资产无法再保存（AC-18），与 M-3 / M-4 同类。本节点已验证 1 行修复配方（未纳入仓库，见 §7）。
  - 评审 L-1～L-6、O-03 维持非阻断；本轮另记录 1 项非阻断观察 O-R4-01。详见 §6、§7、§9。

---

## 1. 上游产物清单与核对结果

| 产物 | 路径 | sha256 核对 | 读取 | 核对结论 |
| --- | --- | --- | --- | --- |
| requirement.md | `.agentflow/inputs/agent-mxirq69c-37yk/requirementmd.md` | ✅ `d9c258e1…` 与任务书一致（工作区根 `docs/spec/requirement.md` 逐字节相同） | ✅ 全文 | US-001~003、Q1–Q21、AC-01~18；作为验证权威（澄清 > 设计） |
| design.md | `.agentflow/inputs/agent-mxirrfvb-na1o/designmd.md` | ✅ `f4f63dc5…` 一致（根副本相同） | ✅ 全文 | D1–D10。D5 规定"`CMD/ENTRYPOINT` 以 `[` 开头时必须是合法 JSON 数组"——多行 exec 形式拼接后是合法 JSON 数组，故 D-R4-01 属实现缺陷而非设计取舍；D5 Risks 承认"可能误伤极少数合法写法"，但按本 LOOP 对 M-3 / M-4 的既定严重度标准，同类问题定为 Medium |
| plan.md | `.agentflow/inputs/agent-my000ieb-87vp/planmd.md` | ✅ `24fae708…` 一致 | ✅ 全文 | 任务组 1–8 与 design 对应；根副本仅勾选状态（`[x]`）与输入（`[ ]`）不同，无实质差异 |
| decision.md ×2（人工门禁） | `.agentflow/inputs/approval-mxirqkiw-6uy5/`、`approval-mxirrn2e-trg3/` | ✅ `98fef50e…` 一致 | ✅ | "Approved by a human gate / 人工批准继续" |
| implementation.md（= implement.md） | `.agentflow/inputs/implement/implementationmd.md`（与根 `implementation.md`、`docs/spec/implementation.md` 逐字节相同） | ✅ `79155f1e…` 一致 | ✅ 全文 | 记录 M-4 的 RED→GREEN（2 个新增用例）、Docker 地面真值、全量结果（Go 11 例基线环境失败、webtest 739/0/1）。本轮实测结果与其声明**逐项一致**；第 4 行"已推送至 `origin/0c141598`"仍为表述瑕疵（应为分支指向该提交），不影响结论 |
| review.md（第 3 轮独立评审） | 工作区根 `docs/spec/review.md`（输入目录 `agent-my6tqqnw-gwps/` 为空） | — | ✅ 全文 | 本轮返工依据：M-4 必修；L-1～L-6 可选；O-03 非阻断 |
| test-report.md（第 3 轮） | 工作区根 `docs/spec/test-report.md`（本轮已覆盖） | — | ✅ 全文 | 被测 `3217a296`；M-1/M-2/M-3 已闭环 |
| repository-patch | 工作区 `LoopForge/`（git 为准） | — | ✅ `git diff 3217a296..0c141598`（2 文件 +6/−3）逐行阅读；`git diff --stat e66fbac1..HEAD` 22 文件 +2371/−123 | 返工 diff 仅触及 `internal/domain/dockerfile_check.go`（第 79 行续行分支 `raw` 改为 `TrimRight(TrimSuffix(physical,"\r"), " \t")` + 注释）与 `dockerfile_check_test.go`（+2 用例）；**`web/`、`webtest/`、`internal/repo`、`internal/httpapi` 均未改动** |
| test_case.md | — | — | — | **不存在**。上游无独立用例文件；用例以 Go `*_test.go` / webtest `*.test.mjs` 代替，本报告按实际执行结果逐条映射 AC |
| 参考资料 PRD / FR-001-spec / 原型 web.zip | — | — | — | **未随工作区提供**（requirement.md 已声明）；未引用 |

产物间一致性：requirement ↔ review ↔ implementation 在范围、AC、接口契约（`PUT /api/sandboxes` + `acknowledgeReferences`、409 `sandbox-driver-blocked` / `sandbox-references-impact`、`GET /api/sandboxes/references`）上无矛盾；M-4 的修复方式与 review.md §3 的建议（对 `TrimRight(raw, " \t")` 判断续行符、与首行分支对齐、保持 O-03 不变）一致。

---

## 2. 独立测试环境

| 项 | 配置 |
| --- | --- |
| 执行器 | Linux 7.3.9-300.fc45.x86_64（bwrap 沙箱内），8 核 / 19 GiB；非生产，不依赖开发者本机，不修改执行器全局配置 |
| 隔离目录 | `<workspace>/.testenv/`：`gocache/`（独立 Go 构建缓存）、`npm-cache/`、`pw/`（Playwright 浏览器）、`dockertest/`（Docker 对照构建上下文）、临时 worktree `pre-rework/`（`3217a296`）与 `baseline-dev/`（`e66fbac1`）、`probes/`（探针副本）——**用后已全部删除** |
| Go | go1.26.12（go.mod 要求 ≥1.26.12）；`GOCACHE=<workspace>/.testenv/gocache`；`GOFLAGS=-mod=readonly`；`go mod verify` 全部通过 |
| Node / webtest | node v24.24.0、npm 11.21.3；`webtest/node_modules` 删除后 `npm ci --include=dev`（lockfile v3）全新安装，`npm_config_cache` 指向工作区 |
| Chromium | 主机无 Chromium。`npx playwright@1.64.1 install chromium-headless-shell`（`PLAYWRIGHT_BROWSERS_PATH` 在工作区内）获得 `chrome-headless-shell` 156.0.8078.4，以 `AGENTFLOW_CHROMIUM` 注入运行浏览器类 Go 用例 |
| Docker | Docker 29.10.2（daemon 可用）。① 以本机已有镜像 `agentflow-browser-c34051af5914b90c:latest` 为基线、`--network=none --no-cache`、不拉取镜像，对 11 份 Dockerfile 做真实 `docker build` 取得 M-4 与 exec 形式的**地面真值**；② `mysql:8.0`（实际 8.0.46，本机已有）临时容器 `agentflow-test-mysql`，端口 `127.0.0.1:33306`，用于 MySQL 方言测试。主机无 `make`，`test-mysql` recipe 按 Makefile 逐条手工复现。探针镜像与容器用后均已删除 |
| 基线对照 | `git worktree add --detach` 两个临时 worktree；worktree 缺少 gitignored 的 `web/native-chat/` 构建产物（`web/embed.go` 需要），从主检出复制 |
| 服务/数据 | Go 测试使用 `repo.OpenTest()` 内存 SQLite + `httptest`，无需启动服务、无端口占用；webtest 使用 jsdom + 路由拦截；未连接任何外部数据库或平台 |
| 敏感值 | 无凭据写入日志或报告；MySQL 口令为 Makefile 内置的测试值 `root`，非真实凭据 |

准备结果：`go mod verify` exit 0；`go build ./...` exit 0；`gofmt -l`（变更 Go 文件）无输出；`go vet`（domain / repo / httpapi / runtime）无输出；`npm ci` exit 0（91 个顶层包）；Chromium 可执行（`--version` 正常）；MySQL 就绪（`SELECT VERSION()` = 8.0.46）。证据 60、68、69、73。

---

## 3. 测试范围

- **范围内**：FR-001 US-001~003、Q1–Q21、AC-01~18 的领域层（`internal/domain`）、仓储层（`internal/repo`）、HTTP 层（`internal/httpapi`）、前端（`web/app/assets.js` 经 webtest）。
- **返工重点**：M-4（Q20 / AC-08 / AC-09 / AC-18：续行行尾空白）。本节点在 M-4 基础上**扩展探针边界**（CRLF+空白、混合空白、M-3×M-4 组合、多阶段、行号定位、错误原因保真、其他 Unicode 空白、解析内容保真度），由保真度探针引出 D-R4-01。
- **回归**：全量 `go test ./...`、全量 webtest、MySQL 方言 `internal/repo`、静态检查（gofmt / go vet）、浏览器类用例注入 Chromium、`dev` 基线失败集合对照。
- **范围外（未验证）**：见 §8。

---

## 4. 实际命令及退出码

所有命令在 `LoopForge/` 下执行（基线/旧版本对照在对应 worktree）。日志编号对应 §10。本轮**未修改、提交或推送任何仓库代码**；两个临时探针文件（Go `internal/domain/zz_fr001_round4_probe_test.go`、`internal/httpapi/zz_fr001_round4_probe_test.go`）执行后已移出仓库；为验证修复配方临时修改的 `dockerfile_check.go` 已 `git checkout` 还原，结束时 `git status` 0 变更、HEAD 仍为 `0c141598`。

| # | 用途 | 命令 | 退出码 | 结果 |
| --- | --- | --- | --- | --- |
| C1 | 模块完整性 / 构建 / 静态检查 | `go mod verify`；`go build ./...`；`gofmt -l <变更 Go 文件>`；`go vet ./internal/domain/ ./internal/repo/ ./internal/httpapi/ ./internal/runtime/` | 0 / 0 / 0 / 0 | 全部通过（证据 60） |
| C2 | FR-001 定向 Go（-v） | `go test ./internal/domain/ ./internal/repo/ ./internal/httpapi/ -run 'Sandbox|Dockerfile|ValidateFrozenSandbox|DefaultSandbox|DependencyCache|NormalizeSandbox|Reserved' -count=1 -v`（首次误写 `\|`，RE2 视为字面量导致 0 用例，改为 `|` 后重跑并覆盖日志） | 0 | **74 PASS / 3 SKIP（既有 MySQL-only 用例）/ 0 FAIL**（证据 61）；`TestValidateDockerfileSyntax` 34 条表驱动用例（含 M-4 两条，第 37–38 行）全部执行 |
| C3 | 本节点独立探针（被测版本 `0c141598`） | `go test ./internal/domain/ ./internal/httpapi/ -run 'TestProbeR4' -count=1 -v` | 1 | M-4 相关：领域必须通过 9/9、必须拒绝 6/6、HTTP 6/6 全部符合；**保真度与 exec-form 探针失败 → D-R4-01**（证据 62、63） |
| C4 | 同一探针于旧版本 `3217a296`（RED 对照） | worktree 内同命令 | 1 | **M-4 复现**：必须通过 7/9 失败（`第 4 行：未知指令 &&` / `未知指令 B`）、RUNN 定位错误（第 4 行 `&&` 而非第 5 行 `RUNN`）、逻辑指令被拆为 3 条；HTTP 新建 microsandbox / docker / 存量改名均 **400**；exec-form 误拒在旧版本同样存在（证据 65） |
| C5 | **Docker 地面真值** | `docker build --no-cache --network=none --progress=plain`，11 份 Dockerfile（证据 64；首次因 tag 含大写被拒，Dockerfile 字节已由 `cat -A` 确认，改小写 tag 重跑） | 见 §6.2 | M-4 三变体 exit 0；VT/FF/NBSP 三变体 exit 1 `line 4: unknown instruction: &&`；RUNN 变体 exit 1 `line 5`；**多行 exec 形式 CMD / ENTRYPOINT 三变体 exit 0 且镜像配置正确**；`\ ` 至 EOF exit 0（O-03） |
| C6 | 修复配方验证（**未纳入仓库**） | 在主检出临时应用 1 行修复后 `go test ./internal/domain/ -run 'TestProbeR4|TestValidateDockerfileSyntax|TestValidateSandboxAssets' -v`；`go vet`；`gofmt -l`；随后 `git checkout -- internal/domain/dockerfile_check.go` 还原 | 0 / 0 / 0 | 探针全部通过（exec-form 7/7、M-4 9/9、必须拒绝 6/6、保真度），既有 34 条用例（含"损坏的 JSON 数组仍拒绝"）全部通过；还原后 `git diff` 为空（证据 66） |
| C7 | 全量 Go | `go test -p=16 ./... -count=1 -timeout=10m` | 1 | **30 包 ok**；5 包共 **11 例失败**，全部为环境项（见 C10 对照）（证据 67） |
| C8 | webtest 安装 / 全量 | `rm -rf node_modules && npm ci --include=dev --no-audit --no-fund`；`npm test` | 0 / 0 | **740 tests：739 pass / 0 fail / 1 skipped**，`duration_ms 322238`（证据 68、71） |
| C9 | 浏览器用例（注入 Chromium） | `AGENTFLOW_CHROMIUM=<headless-shell> go test ./internal/httpapi/ ./internal/runner/ -run 'TestMainBotBrowserStartsAndDrivesRunBrowser|TestRunnerStartsPanelBrowserInRunSandbox' -v` | 0 | **2/2 PASS**（证据 70） |
| C10 | 基线对照（dev@e66fbac1） | 在基线 worktree 重跑 C7 中 9 个非浏览器失败用例 | 1 | **9/9 在基线同样失败**；另 2 个浏览器用例在 C9 注入 Chromium 后通过 → 11 例全部为基线环境项（证据 72） |
| C11 | MySQL 方言（被测分支） | 临时 `mysql:8.0` 容器 + `AGENTFLOW_TEST_MYSQL_DSN=… go test -p=1 ./internal/repo/ -count=1 -timeout=300s -v` | 1 | 沙箱相关：`TestMySQLConversationSandboxSelectionSerializesWithGeneration`、`TestMySQLReservedSandboxIDUsesCatalogCollation` **PASS**，`TestMySQLSandboxMigrationAllocatesUnusedIDs` 既有 SKIP；全包 7 例失败均为 admission/并发/SSH/live-read 用例（与第 3 轮相同），**无沙箱相关**（证据 73） |

清理：`.testenv/` 已删除（含 Go 缓存、npm 缓存、Playwright、两个 worktree、Docker 对照目录、探针副本），`git worktree list` 仅剩主检出；Docker 探针镜像 `fr001-r4-probe-*` 已 `rmi`，MySQL 容器已 `rm -f`，`docker ps -a` 为空；无遗留 `go test` / `node --test` 进程；仓库工作区干净。

---

## 5. 用例执行结果（AC-01 ~ AC-18，被测版本 `0c141598`）

| AC | 执行的用例（层 / 名称） | 结果 | 证据 |
| --- | --- | --- | --- |
| AC-01 新建私有并共享、列表展示、无内置 msb | webtest `microsandbox form hides restricted switches, converts CPU to millicores and lists the driver`；Go `TestSeededGenericDockerSandboxIsSharedForConversations`；返工 diff 未触及 `migrations/` 与 seed；本节点探针 (a) 新建 microsandbox → 200 并逐字节回读 | ✅ PASS | 61, 62, 71 |
| AC-02 编辑回读一致 | webtest（1.5 核 / 256 MiB 回显）；HTTP `TestSandboxDescriptionRoundTrips`、`TestDockerSandboxLimitsRoundTrip`；探针 (f) tab 变体编辑 → 200 | ✅ PASS | 61, 62, 71 |
| AC-03 两开关隐藏不提交；接口省略/false 过、true 拒 | webtest（请求体不含两键、分区 hidden+disabled）；HTTP `TestSandboxMicrosandboxRestrictedSwitchesHTTP`、`…NewAssetRejectsRestrictedTrue`、`…SwitchFromDockerRejectsRestrictedTrue`；本轮相关代码未改动 | ✅ PASS | 61, 71 |
| AC-04 内存 留空/256 过，255/256.5 拒 | HTTP `TestSandboxMicrosandboxQuotasHTTP`（拒绝路径原子性）；代码未改动 | ✅ PASS（256.5 文案见 L-3） | 61 |
| AC-05 0.01/0.5/1.5 → 10/500/1500 回显 | HTTP 同名用例 + webtest 1.5 → 1500 回显 1.5 | ✅ PASS | 61, 71 |
| AC-06 配额留空过；0/负/越界/非法拒；存储 1 过 1.5 拒 | domain `TestValidateSandboxQuotas`；HTTP 同名用例；webtest 断言无机器默认值预填 | ✅ PASS | 61, 71 |
| AC-07 空白 Dockerfile 聚焦提示；直调 400 | HTTP `TestSandboxMicrosandboxDockerfileCheckHTTP`；domain `blank` 用例 | ✅ PASS | 61 |
| AC-08 RUNN / 缺 FROM / 结构错误拒绝并带行号 | domain `TestValidateDockerfileSyntax`（34 条，含 `RUNN` 第 3 行、`COPY --from=2` 越界、EOF 悬空续行）；HTTP 同名用例；**本节点探针 6 条必须拒绝**：`\ ` 至 EOF → `第 2 行：结构错误`（O-03 保持）；`\ ` 后 `RUNN` → `第 5 行：未知指令 RUNN`（旧版本错报第 4 行 `&&`）；`\ ` 后 `COPY \ ` + `--from=2` → 准确的结构错误原因；`\ ` 后 `- weird` → 第 4 行语法错误；缺 FROM 仍报；HTTP 400 后**无记录创建且存量资产 `reflect.DeepEqual` 不变** | ✅ PASS | 61, 62 |
| AC-09 合法 ARG/多阶段/COPY --from 通过，无副作用 | domain 同名用例（ARG、多 FROM、`COPY --from=0`/名称/外部镜像、`--mount`、heredoc、转义引号、CRLF、续行注释、**M-4 行尾空格/制表符**）；**本节点探针 9 条必须通过**（评审原例、tab、CRLF+空格、混合空白、首行对照、M-3×M-4 组合、多阶段 `COPY --from`、连续两条 `\ `、COPY）；**Docker 实测 A/B/C 三变体 exit 0 与检查器一致**；检查器仅 import 标准库 | ✅ PASS（既定范围）；⚠️ 多行 exec 形式见 D-R4-01 | 61, 62, 64 |
| AC-10 上下文：install.sh 过；../、绝对、Dockerfile、规范化重复拒；混合不部分写入 | domain `TestValidateSandboxBuildContext`；repo `TestPutSandboxBuildContextAtomic`；HTTP `TestSandboxMicrosandboxBuildContextHTTP`；代码未改动 | ✅ PASS | 61 |
| AC-11 四方向切换、取消、未保存往返 | repo `TestPutSandboxDriverSwitchTransitions`、`TestPutSandboxSwitchToMicrosandboxRejectsRestrictedTrue`；domain `TestSwitchSandboxProfile`；webtest `driver switching keeps unsaved input and confirms the microsandbox-to-native loss`；代码未改动 | ✅ PASS | 61, 71 |
| AC-12 两类依赖阻止切换；解除后允许；非阻塞不阻止；ack 不能绕过 | HTTP `TestSandboxDriverSwitchBlockersHTTP`、`TestSandboxDriverSwitchRepositoryPreferenceDoesNotBlock`；repo `TestSandboxReferencesDropDisabledJobs`；代码未改动 | ✅ PASS | 61 |
| AC-13 已引用修改影响数量、取消/确认两路径、历史冻结不变 | HTTP `TestSandboxReferencesImpactHTTP`；webtest `referenced sandbox saves ask for impact confirmation`；domain `TestValidateFrozenSandboxKeepsHistoricalLimits`；repo `TestLiveSandboxDockerfilesReadsFrozenSnapshots` | ✅ PASS | 61, 71 |
| AC-14 缓存默认关、独立开关回显 | domain `TestSupportsDependencyCacheIndependentOfReadOnlyRootFS`；webtest `dependency cache toggle is independent of the restricted switches` | ✅ PASS | 61, 71 |
| AC-15 删除保护四情形 | HTTP `TestSandboxDeleteAndUnshareProtectionHTTP`、`TestSandboxDeleteAndUnshareCheckWorkflowReferencesCaseInsensitively` | ✅ PASS | 61 |
| AC-16 跨项目只读（页面 + 接口） | HTTP `TestSandboxCrossProjectReadOnlyHTTP`（含 references 403）；页面侧本轮未重跑探针（第 3 轮证据 48 已验证，前端代码本轮未改动） | ✅ PASS（接口实测；页面侧引用前轮证据） | 61 |
| AC-17 无就绪机器可保存 | 全部 HTTP/webtest 保存用例在无 runner、KVM 环境下通过；webtest 断言无 `probe` 请求 | ✅ PASS | 61, 71 |
| AC-18 Docker / 系统轻量隔离 / 内置保护回归 | `TestOnlyPlatformAdminsMayWriteDefaultSandbox`、`TestNormalizeSandboxProfileKeepsOnlyDriverRelevantFields`、`TestRunnerClaimRejectsQueuedUnsupportedSandboxes`、`TestValidateFrozenSandboxKeepsHistoricalLimits`；webtest `assets-agents.test.mjs`；**M-4 回归点已消除**：探针 (c) 含 `\ ` 的存量 Docker 资产改名再保存 → 200（旧版本 400） | ⚠️ **部分通过**：既有用例全部通过；但存量 Docker 资产若 `CMD`/`ENTRYPOINT` 使用多行 exec 形式则无法再保存（**D-R4-01**） | 61, 62, 65 |

失败/受阻项汇总：AC-09 / AC-18 的"合法 Dockerfile 不被误拒"在多行 exec 形式上**失败**（D-R4-01，Medium）；其余 AC 无失败。

---

## 6. 本节点独立探针结果明细

### 6.1 M-4：同一探针在旧版本 `3217a296` 与被测版本 `0c141598` 上的对照

探针为临时文件（执行后移出仓库，未进入提交）。

**领域层 `domain.ValidateDockerfileSyntax`**

| 用例 | 预期 | `3217a296`（旧） | `0c141598`（被测） | Docker 实测（§6.2） |
| --- | --- | --- | --- | --- |
| 评审原例：`RUN echo one && \` / `echo two \ ` / `&& echo three` | 通过 | ❌ `第 4 行：未知指令 &&` | ✅ | ✅ A exit 0 |
| 续行 `\` + tab | 通过 | ❌ `第 4 行：未知指令 &&` | ✅ | ✅ B exit 0 |
| 续行 `\ ` + CRLF 文件 | 通过 | ❌ `第 4 行：未知指令 &&` | ✅ | ✅ C exit 0 |
| 续行 `\` + 混合空格/制表符 | 通过 | ❌ `第 4 行：未知指令 &&` | ✅ | — |
| 首行 `\ `（对照，首行分支本就 TrimSpace） | 通过 | ✅ | ✅ | — |
| M-3 × M-4：`\ ` + 整行注释 + 续行 | 通过 | ✅ | ✅ | — |
| 多阶段 `COPY --from=0` 前有 `\ ` | 通过 | ✅ | ✅ | — |
| 连续两条 `\ ` 续行 | 通过 | ❌ `第 4 行：未知指令 B` | ✅ | — |
| `COPY \` / `a \ ` / `b` | 通过 | ❌ `第 4 行：未知指令 B` | ✅ | — |
| `\ ` 至 EOF | 拒绝（结构错误） | ✅ | ✅ `第 2 行：结构错误` | ⚠️ J：BuildKit 容忍（O-03） |
| `\ ` 后仅注释至 EOF | 拒绝 | ✅ | ✅ | ⚠️ 同 O-03 |
| `\ ` 续行后 `RUNN bad`（第 5 行） | `第 5 行：未知指令 RUNN` | ❌ `第 4 行：未知指令 &&` | ✅ | ✅ I exit 1 `line 5: unknown instruction: RUNN` |
| `COPY \ ` + `--from=2`（越界） | 结构错误（越界） | ✅ | ✅ | — |
| `\ ` 后 `- weird` | 第 4 行语法错误 | ✅ | ✅ | — |
| `\ ` 开头且缺 FROM | 缺少有效 FROM | ✅ | ✅ | — |
| 解析保真度：合并为 2 条指令，RUN 内容 = `echo one && echo two && echo three` | 通过 | ❌ 3 条指令 | ❌ **内容为 `echo one && \ echo two && echo three`**（见 D-R4-01） | — |

**HTTP `PUT /api/sandboxes`（6 条）**

| 请求 | 预期 | `3217a296` | `0c141598` |
| --- | --- | --- | --- |
| (a) 新建 microsandbox，Dockerfile 含 `\ ` | 200，逐字节回读 | ❌ **400** `Dockerfile 第 4 行：未知指令 &&` | ✅ 200，69 字节一致 |
| (b) 新建 docker，同上 | 200 | ❌ **400** | ✅ 200 |
| (c) 存量 Docker 资产仅改名再保存 | 200（AC-18） | ❌ 创建即 400，无法进入该路径 | ✅ 200，Dockerfile 不变 |
| (d) `\ ` 后 `RUNN bad` | 400 且定位第 5 行 | ❌ `第 4 行：未知指令 &&` | ✅ `Dockerfile 第 5 行：未知指令 RUNN`，无记录创建 |
| (e) 拒绝后存量资产 | 逐字段不变 | — | ✅ `reflect.DeepEqual` 成立 |
| (f) tab 变体编辑 | 200 | — | ✅ 200 |

结论：**M-4 在旧版本稳定复现（RED），在被测版本全部消除（GREEN）**；修复没有放松对真实错误的拒绝（6 条必须拒绝全部保持，且其中 1 条在旧版本行号错位），错误原因与行号更准确。

### 6.2 Docker 构建器地面真值（本机 Docker 29.10.2 / BuildKit，`--network=none --no-cache`，基线为本机已有镜像，无镜像拉取）

| 变体 | Dockerfile 片段（`cat -A` 已确认字节） | BuildKit 实际 | 被测检查器 | 一致？ |
| --- | --- | --- | --- | --- |
| A | `RUN echo one && \` / `    echo two \ ` / `    && echo three` | exit 0 | 通过 | ✅ |
| B | 同上，第 3 行 `\` 后为 tab（`^I`） | exit 0 | 通过 | ✅ |
| C | CRLF 文件，`\ ` 后再 `\r\n` | exit 0 | 通过 | ✅ |
| D | `\` 后 vertical tab（`^K`） | **exit 1** `dockerfile parse error on line 4: unknown instruction: &&` | 拒绝 `第 4 行：未知指令 &&` | ✅（Docker 仅修剪空格/tab；修复范围精确一致） |
| E | `\` 后 form feed（`^L`） | **exit 1** 同上 | 拒绝 | ✅ |
| F | `\` 后 NBSP（`M-BM- `） | **exit 1** 同上 | 拒绝 | ✅ |
| **G** | `CMD ["sleep", \` / `     "1"]` | **exit 0**，镜像 `Cmd=["sleep","1"]` | **❌ 拒绝 `第 2 行：CMD 的 JSON 数组形式不合法`** | ❌ **D-R4-01** |
| **H** | `CMD ["sleep", \ ` / `     "1"]` | **exit 0**，`Cmd=["sleep","1"]` | **❌ 拒绝** | ❌ |
| I | `\ ` 续行后 `RUNN bad` | exit 1 `line 5: unknown instruction: RUNN (did you mean RUN?)` | 拒绝 `第 5 行：未知指令 RUNN` | ✅ |
| J | `RUN echo one \ ` 至 EOF | exit 0（容忍） | 拒绝 `结构错误` | ⚠️ O-03（design D5 有意保守） |
| **K** | `ENTRYPOINT ["/bin/sh", \` / `  "-c", "sleep 1"]` | **exit 0**，`Entrypoint=["/bin/sh","-c","sleep 1"]` | **❌ 拒绝 `JSON 数组形式不合法`** | ❌ |

A/B/C/D/E/F/I 证明 M-4 的修复语义与 Docker 实际解析**逐类一致**——包括边界：Docker `trimContinuationCharacter` 只剥离空格与制表符，修复采用的 `TrimRight(…, " \t")` 恰好相同，既不漏（空格/tab）也不多（VT/FF/NBSP 两边都拒绝）。G/H/K 揭示了首行分支残留 `\` 的后果（§7）。

---

## 7. 缺陷与修复复测

### 本轮新发现缺陷

#### D-R4-01（Medium）`CMD` / `ENTRYPOINT` 多行 JSON exec 形式被误拒；存量 Docker 资产无法再保存

- **位置**：`internal/domain/dockerfile_check.go:62-63`（首行分支：`name, rest := splitDockerfileDirective(body)` 后直接 `content: rest`，未剥离行尾续行符 `\`）。该行自功能首个提交 `c4401c90` 起未变（`git log -L` 核对），**非本轮 M-4 修复引入**；历轮（含第 3 轮 §6.2）的 Docker 对照未包含 exec 形式，故未被发现。
- **类别**：bug（合法输入误拒；Q20 "只拒绝可静态识别的错误" / AC-09 合法语法通过 / AC-18 存量 Docker 资产回归）
- **触发条件**：`CMD` 或 `ENTRYPOINT` 使用 JSON 数组形式且跨行续行（Docker 允许，BuildKit 先拼接续行再按 JSON 解析）：
  ```
  FROM alpine:3.20
  CMD ["sleep", \
       "1"]
  ```
- **现象**（本节点探针实际执行，证据 63）：
  - `ValidateDockerfileSyntax` → `Dockerfile 第 2 行：CMD 的 JSON 数组形式不合法`；`ENTRYPOINT` 同；首行带 `\ ` 的变体同。
  - 解析保真度探针显示合并后的指令内容为 `echo one && \ echo two && echo three`——续行各行（第 80 行）正确剥离了 `\`，但**首行**的 `\` 残留在 `content` 中，`checkDockerfileExecArray` 对 `["sleep", \ "1"]` 做 `json.Unmarshal` 必然失败。
  - 对照：单行 exec 形式、多行 shell 形式 `CMD`、多行 `ENV`、多行 `COPY --from` 均通过（残留 `\` 对这些路径只是多出一个无害参数 token）。
  - HTTP：该 Dockerfile 经 `PUT /api/sandboxes` 保存（docker 或 microsandbox）将得到 400，且文案误导（JSON 本身合法）。
- **地面真值**（证据 64）：G / H / K 三份 Dockerfile `docker build` **均 exit 0**，`docker inspect` 显示 `Cmd=["sleep","1"]`、`Entrypoint=["/bin/sh","-c","sleep 1"]`，即 Docker 正确拼接并解析。
- **影响**：Docker 与 Microsandbox 保存均受影响；dev 时代无检查，含该写法的存量 Docker 资产升级后仅改名再保存也会 400（AC-18 回归，与 M-3 / M-4 同类）。无数据丢失、无安全影响，改为单行可绕过，故不构成 High；按本 LOOP 对 M-3（续行内注释）与 M-4（续行行尾空白）的既定标准——"合法 Dockerfile 误拒 + 存量资产回归 + 文案误导"——定为 **Medium**。
- **与 M-4 的关系**：M-4 修复落在续行分支（第 79 行），评审认为"首行分支对 `\ ` 已能正确识别续行"，这对**续行识别**成立，但首行分支对**内容保真**有独立缺口，两者根因不同。
- **已验证的修复配方（本节点在主检出临时应用并完整复测后还原，未纳入仓库；证据 66）**：在第 62 行 `name, rest := splitDockerfileDirective(body)` 之后、第 63 行构造 `current` 之前加入 1 行：
  ```go
  rest = strings.TrimSpace(strings.TrimSuffix(rest, "\\"))
  ```
  语义：续行符本身不是参数（与第 80 行续行分支的 `TrimSuffix(raw, "\\")` 对齐；行尾为 `\` 即为续行，剥离安全；`\\` 情形与 Docker 一样只剥一个）。验证结果：exec-form 7/7 通过、M-4 9/9、必须拒绝 6/6、保真度 `echo one && echo two && echo three`；既有 `TestValidateDockerfileSyntax` 34 条（含 `broken JSON exec array` 仍拒绝、`unclosed continuation` 仍拒绝）与 `TestValidateSandboxAssets` 全部通过；`go vet` / `gofmt` 干净。
- **返工要求**（implement 节点）：应用上述 1 行修复（或等价实现），补 RED→GREEN 回归用例至少覆盖：① 多行 exec 形式 `CMD` 通过；② 多行 exec 形式 `ENTRYPOINT` 通过；③ 首行带 `\ ` 的多行 exec 形式通过；④ 单行损坏 JSON 数组仍拒绝（既有用例保留）；⑤ 多行 exec 形式但 JSON 本身损坏（如缺引号）仍拒绝；保持 O-03（悬空续行拒绝）、M-3、M-4 行为不变；重跑 domain / repo / httpapi 定向与全量、webtest。

### 历史缺陷回归状态

| 编号 | 内容 | 本轮状态 |
| --- | --- | --- |
| D-01（第 1 轮，中） | 新建 msb 资产接口未拒绝 `privileged:true` / `readOnlyRootFS:true` | `TestSandboxMicrosandboxNewAssetRejectsRestrictedTrue` PASS |
| D-02（第 1 轮，低） | 合法转义引号 `\"` 被判引号不成对 | `escaped quote is not unbalanced` PASS |
| M-1（第 1 轮评审，中） | CRLF ≥3 行续行误拒 | domain CRLF 用例 + 探针"CRLF+空格" PASS |
| M-2（第 2 轮评审，中） | 切换路径显式 `true` 返回 200 | `TestSandboxMicrosandboxSwitchFromDockerRejectsRestrictedTrue` PASS |
| M-3（第 2 轮评审，中） | 续行内整行注释终止逻辑指令 | domain 5 条 M-3 用例 + 探针"M-3 × M-4" PASS |
| **M-4（第 3 轮评审，中）** | 续行行尾 `\` 后空白导致误拒 | **本轮探针 GREEN（§6.1），Docker 实测 A/B/C 一致、D/E/F 边界一致（§6.2），存量 Docker 资产改名再保存恢复 200** |

### 观察项（非阻断，本轮未改动）

| 编号 | 现象 | 说明 / 建议 |
| --- | --- | --- |
| **O-R4-01（本轮新增，低）** | 首行分支用 `strings.TrimSpace`（Unicode 感知）判断续行，续行分支用 `TrimRight(…, " \t")`；Docker 两处都只修剪空格/tab。因此首行 `\` + VT/FF/NBSP 被检查器**接受**为续行，而 Docker 拒绝（`unknown instruction`）。属 B 级检查的漏报（放过 Docker 会拒绝的输入），不产生误拒，与 M-4 修复方向相反、无害。建议在后续迭代统一为 `" \t"`；不要求本轮处理 |
| O-03 | 续行以 `\` 结束、其后仅有注释直至 EOF（及裸 `\` 至 EOF），检查器报 `结构错误`，BuildKit 容忍（本轮 J 变体再次确认） | design D5 有意保守策略；建议在发布说明注明"悬空续行一律拒绝" |
| L-1 | 单引号内含双引号 `RUN echo 'it"s'` → 引号不成对 | 代码未改动（可选改进） |
| L-2 | heredoc 识别对所有指令生效，未闭合时静默吞掉后续行 | 代码未改动（可选改进） |
| L-3 | `memoryMiB:256.5` → 400 文案为 Go 解码内部信息 | 代码未改动（可选改进） |
| L-4 | `SandboxReferences` N+1 查询；DB 错误被视为无依赖 | 代码未改动（可选优化） |
| L-5 | 新增 409 文案未走 `lang.Text`；409 impact 先于 400 字段校验 | 代码未改动（可选改进） |
| L-6 | `ValidateFrozenSandbox` 仍只接受 Docker 携带配额 | 按 D2 有意保留，记入 FR-004 输入 |
| O-02 | 切入 msb 时 `networkDisabled:true` 被静默清除为 false | design D6 规定，仅记录 |

### 文档一致性提示（非代码缺陷）

- design.md D3/D6 仍描述"切入 Microsandbox 清除两开关"，与 M-2 返工后实现（显式 true → 400）存在文字差异；以 requirement Q12/Q13 为准（历轮已记录）。
- implementation.md 第 4 行"已推送至 `origin/0c141598`"表述有误（应为分支 `origin/feature/requirement-2-20261228-1316` 指向 `0c141598`）；第 12 行 commit 与本轮实测 HEAD 一致，不影响结论。
- design.md D5 可补注：exec 形式的 JSON 校验以**拼接后**的指令内容为准（D-R4-01 修复后即为此行为）。

---

## 8. 未验证范围

1. **运行时行为**（交付边界外）：KVM 探测、调度、镜像构建、msb 运行时限额（msb 0.8.6 拒绝小数 vCPU）、缓存挂载/隔离/清理、断网步骤、快照与回收——**未验证，不得据本报告声称已实测**。本报告只验证配额字段精确存取与回显。
2. **AC-09/AC-17 的"无网络/无子进程"**：依据代码审查（纯标准库、无 exec）、测试环境事实（无 runner/KVM 仍全部通过）与 webtest 断言，未做网络抓包或 strace。
3. **真实浏览器端到端**（`e2e/`、Playwright UI 套件）：未执行；webtest 为 jsdom 级别。Go 侧浏览器用例以 headless-shell 通过，完整 `chrome` 未安装。
4. **页面侧探针**：本轮未重跑 AC-07 / AC-12 / AC-16 的页面侧临时探针（第 3 轮证据 48 已验证；本轮 `web/` 目录零改动，webtest 全量 739/0/1 覆盖前端侧），对应 AC 在 §5 标注"引用前轮证据"。
5. **MySQL 方言**：沙箱相关用例通过，但 `internal/repo` 全量存在 7 例基线即失败的并发/环境用例（与第 3 轮相同），MySQL 上"全绿"不成立（非本变更引入；本轮未在基线上重跑 MySQL 全包，引用第 2 轮证据 30 的基线对照）。
6. **Docker 地面真值覆盖范围**：覆盖 M-4 全部空白类别、其他 Unicode 空白、exec 形式与 RUNN 定位；未对检查器的其余规则（`COPY --from` 名称、heredoc、引号）做 Docker 对照。
7. **原型与 PRD/spec 配套文档**：未提供，未核对。
8. **并发竞态**：切换/影响判定与写入之间的竞态（design 已声明接受）未做并发测试。
9. **`make test` 原始 recipe**：主机无 `make`，按 Makefile 命令手工执行；本轮使用 `-timeout=10m`（上游实现记录同），若按 Makefile 的 `-timeout=4m` 在并行负载下可能超时（第 1 轮 O-03）。
10. **D-R4-01 的修复**：本节点仅验证了修复配方的正确性（临时应用后复测、已还原），**修复本身尚未由 implement 节点落入分支**，故被测版本 `0c141598` 仍含该缺陷。

---

## 9. 最终结论

- 被测版本 `0c141598` 在独立环境中复现了上游 implementation.md 声称的全部结果：FR-001 定向 Go 用例 74 PASS / 0 FAIL；webtest 739 / 0 / 1；`gofmt`/`go vet` 干净；全量 `go test` 的 11 例失败与 `dev` 基线逐例一致（其中 2 例 Chromium 用例注入浏览器后通过）；MySQL 方言沙箱用例通过。
- 评审要求的 **M-4 已修复并通过独立 RED→GREEN 验证**：同一探针在 `3217a296` 上复现缺陷（领域层 7 条误拒、行号错位、指令拆分；HTTP 三条 400），在 `0c141598` 上全部符合 Q20 预期；修复语义与本机 Docker 29.10.2 / BuildKit 的真实构建行为逐类一致，包括"仅修剪空格与制表符"这一精确边界（D/E/F 变体两边均拒绝）；失败路径原子性成立；含 `\ ` 的存量 Docker 资产可再次保存（AC-18 回归点消除）。**本轮修复未引入任何回归。**
- 但本节点通过扩展探针边界（解析内容保真度）与 Docker 对照**新发现 1 项 Medium 缺陷 D-R4-01**：多行 JSON exec 形式 `CMD` / `ENTRYPOINT` 被误拒（Docker 实测合法），根因为首行分支残留续行符（自 `c4401c90` 起即有，非本轮引入）。其性质与 M-3 / M-4 同类（合法 Dockerfile 误拒 + 存量 Docker 资产无法再保存 + 文案误导），按本 LOOP 既定严重度标准应返工；1 行修复配方已由本节点验证（RED→GREEN、既有 34 条用例不回退、vet/gofmt 干净），但**未纳入仓库**。
- 历史缺陷 D-01 / D-02 / M-1～M-4 回归通过；评审 L-1～L-6、O-02、O-03 与本轮新增 O-R4-01（首行分支对 Unicode 空白比 Docker 更宽松，属漏报非误拒）均为非阻断观察项。
- 节点终态：**rework**（仅修复 D-R4-01；M-4 及其余实现、测试与历次返工成果保留；修复后可直接进入人工 PR 审查，PR #3 目标 `dev`，未合并）。

---

## 10. 证据位置

工作区根 `docs/spec/evidence/`（本轮编号 60–73；第 1 轮 00–12、第 2 轮 20–32、实现节点 33–38 / 39–44、第 3 轮 40–52 保留）：

| 文件 | 内容 |
| --- | --- |
| `60-r4-env-build.log` | 工具链版本、`go mod verify`、`go build`、`gofmt -l`、`go vet`、检查器 import 清单 |
| `61-r4-go-fr001-targeted-verbose.log` | FR-001 定向 Go 用例 `-v`（74 PASS / 3 SKIP / 0 FAIL） |
| `62-r4-probe-m4-on-0c141598.log` | 本节点探针在被测版本上的完整输出（M-4 GREEN：领域 9+6 条、HTTP 6 条；保真度与 exec-form 探针失败 → D-R4-01） |
| `63-r4-probe-residual-backslash-on-0c141598.log` | 残留 `\` 后果探针：多行 exec 形式 CMD / ENTRYPOINT 误拒，对照组通过 |
| `64-r4-docker-ground-truth.log` | 本机 Docker 29.10.2 对 11 份 Dockerfile 的真实 `docker build` 结果（含 `cat -A` 字节确认、G/H/K 镜像配置） |
| `65-r4-probe-m4-on-3217a296-pre-rework-RED.log` | 同一探针在旧版本上的输出（RED：7 条误拒 / 行号错位 / 指令拆分 / HTTP 3 条 400；exec-form 误拒同样存在） |
| `66-r4-temp-fix-verification-NOT-COMMITTED.log` | 临时应用 1 行修复后的验证输出（探针全通过、既有用例不回退、vet/gofmt），已还原 |
| `67-r4-go-test-full.log` | 全量 Go 原始日志（30 包 ok，11 例环境失败） |
| `68-r4-npm-ci.log` | webtest 全新安装 |
| `69-r4-playwright-install.log` | Playwright headless-shell 安装 |
| `70-r4-go-browser-tests-with-chromium.log` | 浏览器类 Go 用例注入 Chromium 后 2/2 PASS |
| `71-r4-webtest-full.log` | webtest 全量（739 / 0 / 1） |
| `72-r4-go-baseline-dev-comparison.log` | 9 例非浏览器环境失败在 `dev@e66fbac1` 基线复现 |
| `73-r4-go-test-mysql-branch.log` | MySQL 方言：沙箱用例 PASS + 全包失败集合（无沙箱相关） |

被测提交：`0c1415985121f5041b4c6fe04ddf902cb47c421c`（`git rev-parse origin/feature/requirement-2-20261228-1316`）；PR：https://github.com/manzusaka/LoopForge/pull/3（目标 `dev`，未合并）。本节点本轮未对仓库做任何提交或推送；临时修改已还原，`git status` 0 变更。
