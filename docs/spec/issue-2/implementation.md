# Implementation Record — [Microsandbox v0.2] FR-001 维护 Microsandbox 沙箱资产

- 平台工作项：`loop-forge-fr-001-microsandbox-assets`
- 仓库：LoopForge；基线 `dev@e66fbac1`；工作分支 `feature/requirement-2-20261228-1316`（已推送至 `origin/0c141598`；已有开放 PR **#3** https://github.com/manzusaka/LoopForge/pull/3 目标分支 `dev`，仅更新分支供审查，未执行合并）
- 依据：`docs/spec/requirement.md`（US-001～003、Q1–Q21、AC-01～18）、`docs/spec/design.md`、`docs/spec/plan.md`、第 3 轮独立评审 `docs/spec/review.md`
- 说明：本文件按平台契约作为 LOOP 交付物放在工作区根 `docs/spec/implementation.md` 与 `implementation.md`（仓库内只提交代码与测试，保持仓库干净）。
- 本轮策略：**仅修复失败项（M-4）**，不扩大范围；L-1～L-6、O-03 按评审结论保留为非阻断项。

## implement

- review fixed point: `3217a296dce60ab9f5a40145daf1ae80698eaaf6`（本轮返工前 HEAD；首轮全量实现 fixed point 为 dev 基线 `e66fbac1`，历次返工提交为 `31d341d9`、`351f0e04`、`afd0ac61`、`3217a296`）
- commit: `0c1415985121f5041b4c6fe04ddf902cb47c421c`（本轮评审返工提交 M-4；历史提交依次为 `c4401c90`、`31d341d9`、`351f0e04`、`afd0ac61`、`3217a296`）
- code-review: pass — 本轮修复后按技能 `code-review.md` 对 `3217a296...HEAD` 执行 Standards / Spec 双轴并行子代理审查，两轴 verdict 均为 `pass`、0 findings。第 3 轮独立评审唯一返工项 **M-4 已闭环**（含本机 Docker 29.10.2 / BuildKit 地面真值对照）；其余 Low（L-1～L-6）与观察项 O-03 按“仅修复失败项”策略保留于 `docs/spec/review.md`，未扩大范围。

### 迭代过程

#### 前轮交付（`e66fbac1` → `3217a296`，已由测试节点与前序评审核验）

- 复用历史需求 #1 的沙箱表单/校验/仓储骨架，无新增表结构与 seed，不内置默认 Microsandbox。
- 交付驱动三选与 Microsandbox 说明卡、Dockerfile 行数展示、配额校验（cpuMillicores ≥10 且非 0，memoryMiB 留空或 ≥256 整数，storageMiB 留空或 ≥1 整数）、两个受限开关前端隐藏不提交且接口拒绝 `true`、B 级离线 Dockerfile 检查、构建上下文校验、四方向切换过渡、Q6/Q15/Q19 引用阻塞与删除/取消共享保护、Q21 影响确认、Q9/Q14 缓存独立开关。
- 第 1 轮返工（`351f0e04`）：拒绝新建 Microsandbox 携带 `privileged:true`/`readOnlyRootFS:true`。
- 第 2 轮返工（`afd0ac61`）：M-1 CRLF ≥3 行续行先剥离 `\r` 再判断续行符；M-2 切入 Microsandbox 不再在过渡函数中丢弃显式 `privileged:true`/`readOnlyRootFS:true`，统一交由 `ValidateSandboxAssets` 拒绝并返回 400，原资产不变（省略/false 仍清除原 Docker `true` 状态）。
- 第 3 轮返工（`3217a296`）：M-3 续行分支跳过独立整行注释（含缩进、注释尾带 `\`），修正“续行内整行注释终止逻辑指令导致合法 Dockerfile 误拒及存量 Docker 资产改名回归”，独立评审已核验闭环。

#### 本轮返工（第 3 轮独立评审打回：仅修复 M-4，RED → GREEN）

- **M-4（`dockerfile_check.go` 续行行尾 `\` 后存在空格/制表符时未识别续行，合法 Dockerfile 被误拒 `第 4 行：未知指令 &&`，并造成存量 Docker 资产改名再保存回归；Q20 / AC-08 / AC-09 / AC-18）**
  - 测试边界：领域层公开纯函数 `domain.ValidateDockerfileSyntax(content string) error`（Docker 与 Microsandbox 每次保存均经 `ValidateSandboxAssets` 调用，纯离线无 IO/构建副作用）。测试覆盖：续行 `\` 后带尾部空格通过；续行 `\` 后带尾部制表符通过。既有用例继续覆盖首行 `\ ` 续行、CRLF 续行（M-1）、续行整行注释（M-3）、EOF 悬空续行拒绝（O-03）、后续未知指令真实物理行号定位。
  - RED：在 `internal/domain/dockerfile_check_test.go` 的 `TestValidateDockerfileSyntax` 新增 2 个表驱动用例（`trailing space after backslash on continuation line`、`trailing tab after backslash on continuation line`）。运行 `go test ./internal/domain/ -run 'TestValidateDockerfileSyntax' -count=1` → 2 例均按预期失败（`expected pass, got Dockerfile 第 4 行：未知指令 &&`）。日志：`docs/spec/evidence/39-rework-m4-red.log`。
  - GREEN：`internal/domain/dockerfile_check.go:79` 续行分支由 `raw := strings.TrimSuffix(physical, "\r")` 改为 `raw := strings.TrimRight(strings.TrimSuffix(physical, "\r"), " \t")`（仅 1 行逻辑修改 + 同步注释）。随后的 `strings.TrimSuffix(raw, "\\")` 与 `strings.HasSuffix(raw, "\\")` 在剥离行尾空白后的 `raw` 上操作，与首行分支（`trimmed` 经 `TrimSpace`）及 Docker 解析一致；行拼接原本就 `TrimSpace`，非续行行参数内容不受影响；先剥 `\r` 再剥 `" \t"` 同时覆盖 `\ \r\n`。重跑同一命令 → `ok agentflow/internal/domain 0.003s`。日志：`docs/spec/evidence/40-rework-m4-green.log`。
  - Docker 地面真值：本机 Docker 29.10.2 / BuildKit（`docker build --no-cache --network=none`，使用本机已有镜像 `agentflow-browser-c34051af5914b90c:latest` 作基线，不拉取镜像）实测 3 个变体——续行 `\` 后带空格、带制表符、CRLF 且 `\` 后带空格再 `\r\n`——全部 **exit 0**，构建步骤均为 `RUN echo one &&     echo two     && echo three`，与检查器合并后的逻辑指令一致。探针镜像已 `rmi` 清理、临时目录已删除、无残留容器。日志：`docs/spec/evidence/41-rework-m4-docker-ground-truth.log`。
  - 未改动范围核对：首行分支、行尾注释 `stripDockerfileTrailingComment`、heredoc、引号/JSON 检查、O-03 悬空续行拒绝、配额与切换/引用逻辑均未改动；L-1～L-6 按要求不处理。

### 代码变更（本轮 `3217a296...0c141598`）

| 模块 | 类型 | 文件 | 变更摘要 |
| --- | --- | --- | --- |
| 领域层 | 修改 | internal/domain/dockerfile_check.go | 续行分支 `raw` 在剥离 `\r` 后再剥离行尾 `" \t"`，使 `\` 后带空格/制表符仍识别为续行，与首行分支和 Docker 解析一致；更新对应注释（+3/−3） |
| 测试 | 修改 | internal/domain/dockerfile_check_test.go | 新增 2 个 M-4 回归用例：续行 `\` 后带尾部空格、带尾部制表符均通过（+3/−0） |

前轮（`e66fbac1...3217a296`）变更模块：领域 `assets.go`/`dockerfile_check.go`/`sandbox_switch.go`/`sandbox_references.go`、仓储 `catalog.go`/`sandbox_references.go`、HTTP `catalog.go`/`server.go`、前端 `web/app/assets.js`/`web/i18n-en.js` 及对应测试文件，均保持未回退。

### 测试情况

| 测试文件 | 覆盖行为 | 变更 |
| --- | --- | --- |
| internal/domain/dockerfile_check_test.go | AC-07/08/09 及 M-4 续行 `\` 后空格/制表符；既有 CRLF、续行注释、EOF 悬空续行、未知指令行号定位回归 | 修改 |
| 其余 domain / repo / httpapi / webtest 既有测试 | 配额、受限开关、上下文、四方向切换、引用阻塞/删除/影响确认、只读权限、内置与 Docker 保护回归 | 未改（回归通过） |

| 验证命令 | 结果 | 说明 |
| --- | --- | --- |
| `go test ./internal/domain/ -run 'TestValidateDockerfileSyntax' -count=1`（RED） | 失败（预期 RED） | 新增 2 个 M-4 用例失败，精确复现评审报告的 `Dockerfile 第 4 行：未知指令 &&`（`39-rework-m4-red.log`） |
| 同命令（GREEN 修复后）+ `gofmt -l` + `go vet ./internal/domain/` | 通过 | `ok agentflow/internal/domain 0.003s`；`gofmt`/`go vet` 均无输出（`40-rework-m4-green.log`） |
| `docker build --no-cache --network=none`（3 个 M-4 行尾空白变体，本机基线镜像，不拉取） | 通过 | space / tab / CRLF+space 三变体均 exit 0，执行步骤与解析器一致；探针镜像已清理（`41-rework-m4-docker-ground-truth.log`） |
| `go test ./internal/domain/ ./internal/repo/ -count=1` | 通过 | `ok agentflow/internal/domain 0.014s`、`ok agentflow/internal/repo 17.508s`（`42-rework-m4-domain-repo.log`） |
| `go test ./internal/httpapi/ -run 'Sandbox' -count=1` | 通过 | `ok agentflow/internal/httpapi 1.346s`（`43-rework-m4-httpapi-sandbox.log`） |
| `npm --prefix webtest test` | 通过 | 740 tests：739 pass / 0 fail / 1 skipped，`duration_ms 362694`（`44-rework-m4-webtest-full.log`） |
| `go test -p=16 ./... -count=1 -timeout=10m` | 部分失败（全部为基线环境项，无新增回归） | 日志 `docs/spec/evidence/45-rework-m4-go-test-full.log`。失败恰为与 dev 基线及第 3 轮完全一致的 11 例：engine `TestReconstructedRunEnvironmentCleansStaleAgentGitIndexLock`(1)、gitwork `TestCIncludesOutputOnFailure`/`TestDefaultWorkBranchMayStillBeCreated`(2)、httpapi `TestMainBotBrowserStartsAndDrivesRunBrowser`(1，无 Chromium)、runner `TestRunnerStartsPanelBrowserInRunSandbox`(1，无 Chromium)、runtime git index.lock 5 例 + `TestBwrapUsesCanonicalManagedPathWhenTemporarySymlinkIsHidden`(1，共 6 例)。`internal/domain`（0.082s）、`internal/repo` 等包全部 `ok` |
| Standards + Spec 双轴并行子代理审查（`3217a296...0c141598`） | 通过 | Standards：0 findings，确认无 Fowler smell 与仓库规范违规（对照 `CONTRIBUTING.md` 回归测试要求），`verdict: pass`；Spec：0 findings，独立临时探针核验 LF/CRLF 下 `\ `/`\t` 续行、非续行行尾空格保留内部反斜杠、后续 `RUNN` 定位第 5 行、O-03 悬空续行（含 `\ ` 后 EOF/注释）仍拒绝、M-3 注释不续行，全部符合，`verdict: pass`。两轴临时探针均已删除，`git status` 干净 |

### 功能影响范围

#### 直接变更的功能
- Dockerfile 静态语法检查（Docker 与 Microsandbox 保存时均执行，Q17/Q20）：续行（非首行）行尾 `\` 后的空格或制表符（含 CRLF 行尾空白）现在按 Docker 实际解析规则识别为续行，不再提前结束逻辑指令并误报下一行 `未知指令 &&`；含该写法的存量 Docker 资产可正常改名/编辑再保存（消除 AC-18 回归点）。已验证（领域单测 RED→GREEN + Docker 29.10.2 BuildKit 实测对照 + domain/repo/httpapi/webtest 回归）。

#### 可能受影响的关联功能
- 未闭合/悬空续行（O-03）：`RUN x \ ` 后仅空行、注释或 EOF 仍返回 `结构错误`（Spec 审查探针验证）。后续未知指令仍报告真实物理行号（探针验证 `Dockerfile 第 5 行：未知指令 RUNN`）。
- 首行续行、M-1 CRLF、M-3 续行整行注释、非续行参数内部/转义反斜杠：Spec 独立探针与领域全量测试验证均无回退。
- 其他驱动切换方向、Docker/系统轻量隔离/内置资产保护、配额与受限开关校验、前端表单与确认弹窗：本轮未改动，由全量 domain/repo/webtest 与 httpapi Sandbox 定向测试回归通过。
- 运行时限额 / KVM / Microsandbox 构建与运行 / 缓存挂载 / 断网 / 快照回收：**未验证，属交付边界外**。本轮 Docker 实测仅用于校验 Dockerfile 续行解析语义（基线镜像本地执行 `echo`），不构成 msb 沙箱运行时或构建实测；msb 0.8.6 离线校验拒绝小数 vCPU，本单只验收配额精确存取与回显，不声称运行时已实测。

### 验收对照摘要（AC-01～AC-18，结合前轮已核验结果与本轮返工）

- AC-01/02/14/17：前轮测试与本轮全量 domain/repo/webtest 及 httpapi Sandbox 回归通过；保存无需在线机器/KVM。
- AC-18：内置保护、Docker 两开关保留、`local` 驱动拒绝保存、冻结快照校验均回归通过；本轮消除了存量 Docker 资产因续行 `\` 后空白导致改名再保存 400 的回归点（M-4 闭环）。
- AC-03：新建、同驱动编辑、跨驱动切入 Microsandbox 三条路径 `privileged`/`readOnlyRootFS` 省略与 false 均通过、`true` 均 400 拒绝且不覆盖原资产。
- AC-04/05/06：配额留空/下限/非整数/显式 0/毫核精确存取回显，domain/repo/httpapi 定向用例通过。
- AC-07/08/09：空白与非法指令/缺 FROM/结构错误定位到行拒绝；合法 ARG/多阶段/COPY --from/CRLF（含 ≥3 行续行）、续行内整行注释（M-3）及**续行 `\` 后行尾空格/制表符（本轮 M-4）**通过，离线检查无构建副作用。
- AC-10～13、AC-15/16：上下文原子校验、四方向切换与 Q19 阻塞、Q21 影响确认与历史冻结不变、Q6 删除/取消共享保护、跨项目只读接口权限均经 domain/repo/httpapi/webtest 回归通过（页面侧 AC-16 以代码路径核对为主）。
