# review.md — [Microsandbox v0.2] FR-001 维护 Microsandbox 沙箱资产 · 独立代码评审（第 5 轮）

- 平台工作项：`loop-forge-fr-001-microsandbox-assets`
- 仓库：LoopForge（`github:manzusaka/LoopForge`），本地目录 `./LoopForge`
- 评审模式：**delegation**（OCR CLI 负责文件范围与规则解析；逐文件分析、定位、核验由本评审节点完成；未使用 OCR 原生 Provider）
- 评审范围：range 模式 `ocr delegate preview --from dev --to HEAD`，merge-base `e66fbac1`（dev 基线）→ `0c141598`（工作分支 `feature/requirement-2-20261228-1316` HEAD；提交链 `c4401c90` → `31d341d9` → `351f0e04` → `afd0ac61` → `3217a296` → `0c141598`）。被测版本与上游第 4 轮 `test-report.md` 一致。评审开始与结束时 `git status` 均 0 变更（探针在 `git archive` 临时副本中执行，见 §6）。
- 业务背景来源：`requirement.md`（US-001~003、Q1–Q21、AC-01~18，作为权威）、`design.md`（D1–D10，重点 D5 Dockerfile 检查规则）、`plan.md`、`implementation.md`（第 4 轮，仅修 M-4）、上游第 4 轮 `test-report.md`（发现 D-R4-01 并打回）、第 3 轮 `review.md`（M-1～M-4、L-1～L-6、O-03）、人工门禁 `decision.md` ×2。参考资料 PRD / FR-001-spec / 原型 web.zip 未随工作区提供，以 requirement.md 正文为准。
- 结论先行：**上一轮返工项 M-4 已修复并经本节点独立复核（含 Docker 29.10.2 / BuildKit 地面真值）**。本轮按上游测试节点的返工反馈，对 `D-R4-01`（`CMD` / `ENTRYPOINT` 多行 JSON exec 形式被误拒）做了**独立复现 + 根因定位 + Docker 对照 + 修复配方验证**：缺陷**确认存在**，性质与 M-3 / M-4 同类（合法 Dockerfile 被误拒 + 存量 Docker 资产无法再保存），按本 LOOP 既定标准定为 **Medium → rework**。此外在验证修复配方时发现 **1 项既有 Low 缺陷（L-7：exec 形式非字符串元素 / 对象字面量被放行，Docker 实测拒绝）**，建议随 D-R4-01 一并收紧。全范围 12 个可评审文件重新评审，**无 Critical / High**；其余 10 个文件与第 3 轮逐字节一致（`git diff --quiet 3217a296..HEAD` 核对），复核无新增。

---

## 1. OCR 执行记录

| 步骤 | 命令 | 结果 |
| --- | --- | --- |
| 安装 | `ocr` 不在 PATH；`npm install -g` 到全局前缀失败（`ENOENT mkdir …/@alibaba-group`，nvm 目录不存在）；按技能故障规则改用工作区独立前缀 `npm install --prefix .agentflow/ocr-cli`（仓库目录之外） | `open-code-review v1.15.4 (9339d320) linux/amd64` |
| preview | `ocr delegate preview --format json --from dev`（cwd = 仓库根） | `mode=range`，`merge_base=e66fbac1`，`total_files=22`，`reviewable_count=12`，`excluded_count=10`，`+2371/−123` |
| rule | `ocr delegate rule --format json --from dev <12 个文件>`（与 preview 相同范围参数） | 2 个规则组：Go（8 文件，"Go Review Principles"）、JS（4 文件，拼写/死代码/质量/异步/安全清单） |
| diff | `git --no-pager diff --no-ext-diff --no-textconv --no-color e66fbac1..HEAD -- <path>` 逐文件输出到工作区 `.agentflow/diffs/` 阅读完毕后删除；返工差异 `3217a296..0c141598` 单独阅读 | 12/12 读取完成 |

## 2. 文件清单与覆盖率

- `total_files`：22（preview 报告）
- `reviewable_files`：12
- `reviewed_files`：12
- `skipped_files`：0
- `coverage_rate`：12 / 12 = **100%**（按 OCR 可评审文件计）
- 被 OCR 默认规则排除（`exclude_reason=default_path`，**未计入已评审**）：10 个 `*_test.go` / `*.test.mjs`。其中 `internal/domain/dockerfile_check_test.go`（本轮 M-4 新增 2 用例）与 `internal/httpapi/sandbox_microsandbox_http_test.go` 为核验契约而阅读片段并实际执行；其余测试文件经 `go test` / `node --test` 实际运行。

| # | (path, status) | 规则组 | 结论 |
| --- | --- | --- | --- |
| 1 | `internal/domain/assets.go` (modified) | Go | reviewed；与第 3 轮一致。`ValidateSandboxQuotas` 保存期下限与 `ValidateResourceLimits`（冻结/运行时）分离；Microsandbox `privileged/readOnlyRootFS` true → 拒绝；`ValidateSandboxAssets` 对 docker 与 microsandbox 均调用 `ValidateDockerfileSyntax`（D-R4-01 对两种驱动同时生效的入口）。无新缺陷 |
| 2 | `internal/domain/dockerfile_check.go` (modified) | Go | reviewed；**M-4 修复核验通过**（第 79 行 `TrimRight(TrimSuffix(physical, "\r"), " \t")`，与 Docker 修剪范围精确一致）；**D-R4-01 确认**（第 62–63 行首行分支 `content: rest` 未剥离续行符，与第 80 行续行分支不对称）；**L-7 新记录**（第 246 行 `json.Unmarshal` 到 `[]any` 比 Docker 的"仅字符串数组"宽松）。L-1、L-2、O-03 维持 |
| 3 | `internal/domain/sandbox_references.go` (added) | Go | reviewed；引用读模型，`BlockerCount = Loops + ScheduleJobs`，`Total` 额外计入仓库首选。无缺陷 |
| 4 | `internal/domain/sandbox_switch.go` (added) | Go | reviewed；`SwitchSandboxProfile` 同驱动编辑直接返回 incoming；切入 Microsandbox 保留显式 true 交由校验拒绝（M-2 修复保持）；native 目标清理 Dockerfile/配额/缓存/两开关。`ValidateSandboxBuildContext` 规范化后去重、拒绝根目录 `Dockerfile`。无缺陷 |
| 5 | `internal/httpapi/catalog.go` (modified) | Go | reviewed；影子配额字段区分显式 0 与省略；`acknowledgeReferences` 不能绕过 `sandbox-driver-blocked`；取消共享扩展到启用的共享任务；`deleteCatalogAsset` 的 `refs` 回调改为返回 error（失败 → 500 而非视为无引用）。L-3、L-5 维持 |
| 6 | `internal/httpapi/server.go` (modified) | Go | reviewed；新增 `GET /api/sandboxes/references` 路由一行。无缺陷 |
| 7 | `internal/repo/catalog.go` (modified) | Go | reviewed；`PutSandbox`：拒绝 local → 读取 existing → `SwitchSandboxProfile` → `ValidateSandboxAssets` → 单条 upsert（失败路径原子）；读路径 `normalizeSandboxProfile` 委托领域过渡函数。无缺陷 |
| 8 | `internal/repo/sandbox_references.go` (added) | Go | reviewed；`UseIssueWorkflow` 任务按设计不单独扫描（其 LOOP 随 issue 动态解析，显式绑定的 LOOP 已被 `Workflows()` 遍历覆盖）。L-4（N+1、`r.Workflow` 失败被视为未绑定）维持 Low |
| 9 | `web/app/assets.js` (modified) | JS | reviewed；驱动三选、`data-sandbox-drivers` 多值分区显隐并在隐藏时 `disabled` 输入；Microsandbox 不提交两开关；`putSandboxAsset` 捕获 `sandbox-references-impact` 后确认重发；msb→native 保存前确认。无缺陷 |
| 10 | `web/i18n-en.js` (modified) | JS | reviewed；新增 1 条说明卡译文，与 `assets.js` 文案逐字一致。无缺陷 |
| 11 | `webtest/tests/assets-agents.test.mjs` (modified) | JS | reviewed；适配三驱动、缓存去联动、只读开关闭包分区断言 |
| 12 | `webtest/tests/assets-sandbox-microsandbox.test.mjs` (added) | JS | reviewed；4 个用例覆盖 AC-01/02/03/05/11/13/14 前端侧 |

## 3. 发现（按严重度）

### Critical

无。

### High

无。

### 返工项核验

| 项 | 修复位置 | 本节点独立核验 | 结论 |
| --- | --- | --- | --- |
| M-1 CRLF ≥3 行续行误拒（第 2 轮） | `dockerfile_check.go:79` 先剥 `\r` | 探针 `CMD ["sleep", \<CR>\r\n    "1"]\r\n` 因 D-R4-01 被拒（非 CRLF 问题）；既有 `crlf comment line inside continuation` 用例通过 | ✅（无回退） |
| M-2 切换路径携带 `privileged:true` 返回 200（第 2 轮） | `sandbox_switch.go:59-70` | `TestSandboxMicrosandboxSwitchFromDockerRejectsRestrictedTrue` 通过 | ✅ |
| M-3 续行内整行注释终止逻辑指令（第 3 轮） | `dockerfile_check.go:76` | 探针 `CMD ["sleep", \` / `# note` / `    "1"]`：注释行被跳过，但仍因 D-R4-01 被拒；既有 `crlf comment line inside continuation`、`unclosed continuation still rejected with comment lines` 用例通过 | ✅（无回退） |
| **M-4 续行行尾 `\` 后有空格/制表符时误拒（第 3 轮）** | `dockerfile_check.go:79` `raw := strings.TrimRight(strings.TrimSuffix(physical, "\r"), " \t")` | 探针 `RUN echo one && \` / `    echo two \ ` / `    && echo three` → **通过**，合并后 `RUN` 内容为 `echo one && \ echo two && echo three`（续行行的 `\` 已剥离；首行残留的 `\` 见 D-R4-01，对 RUN 无害）；`\ ` + `RUNN bad` → `第 5 行：未知指令 RUNN`（行号正确）；`RUN x \` 至 EOF → `结构错误`（O-03 保持）。上游第 4 轮 Docker 对照（空格 / 制表符 / CRLF+空格 exit 0；VT / FF / NBSP exit 1 与检查器一致）与本节点读码结论一致 | ✅ 已修复 |

### Medium

#### D-R4-01 `CMD` / `ENTRYPOINT` 多行 JSON exec 形式被误拒为「JSON 数组形式不合法」；含该写法的存量 Docker 资产无法再保存

- 位置：`internal/domain/dockerfile_check.go:62-63`（首行分支：`name, rest := splitDockerfileDirective(body)` 后 `content: rest`，**未剥离行尾续行符 `\`**）；对照第 80 行续行分支 `strings.TrimSuffix(raw, "\\")` 已剥离。该行自首个提交 `c4401c90` 起未变，**非本轮 M-4 修复引入**。
- 类别：bug（合法输入误拒；Q20 / AC-08 / AC-09；对存量 Docker 资产构成回归，AC-18）
- 触发条件：`CMD` / `ENTRYPOINT` 的 exec 形式跨行书写，首行以 `\` 结尾：
  ```
  FROM alpine:3.20
  CMD ["sleep", \
      "1"]
  ```
- 现象（本节点探针在 `0c141598` 上实际执行，临时副本）：
  - 领域层 5 个合法变体**全部误拒**：LF、CRLF、首行 `\ ` 带尾随空格、续行内夹整行注释，以及 `ENTRYPOINT` 版本，错误均为 `Dockerfile 第 2 行：CMD 的 JSON 数组形式不合法`（ENTRYPOINT 同理）；
  - 合并后的指令内容为 `["sleep", \ "1"]`（探针打印），残留的 `\` 使 `json.Unmarshal` 必然失败；
  - HTTP：`PUT /api/sandboxes` 新建 **docker** 资产 → **400**；新建 **microsandbox** 资产 → **400**；先以 `RUN true` 创建存量 Docker 资产，再把正文改为上述写法并改名保存 → **400**（AC-18 回归路径，资产无法再保存）。
- 地面真值（本机 Docker 29.10.2 / BuildKit，`--network=none --no-cache`，以本机已有镜像为基线，不拉取）：多行 exec `CMD` → **exit 0**，镜像 `Cmd=["echo","g1"]`；多行 exec `ENTRYPOINT` → **exit 0**，`Entrypoint=["echo","g2"]`；首行 `\ ` 带尾随空格 → **exit 0**。Docker 在 JSON 校验前已剥离续行符。
- 根因：首行与续行两分支对续行符处理不对称。首行分支只对 `trimmed` / `body` 做 `HasSuffix(..., "\\")` 判断（第 64 行），却把未剥 `\` 的 `rest` 写入 `content`；续行分支则先剥再拼。D5 规定「`CMD/ENTRYPOINT` 以 `[` 开头时必须是合法 JSON 数组」——以**拼接后**内容判断，多行 exec 形式是合法 JSON 数组，故属实现缺陷而非设计取舍（D5 Risks 的"可能误伤极少数合法写法"不覆盖本例：同类 M-3 / M-4 均已按 Medium 返工）。
- 影响：Docker 与 Microsandbox 保存均受影响；错误文案指向 `CMD` 行本身，维护者无法据此定位到首行末尾的 `\`。无数据丢失、无安全影响，改为单行书写即可绕过，故不构成 High。
- 修复建议（与上游测试节点配方一致，本节点已独立验证）：首行分支在 `splitDockerfileDirective` 之后加一行
  ```go
  rest = strings.TrimSpace(strings.TrimSuffix(rest, "\\"))
  ```
  与第 80 行对齐（行尾为 `\` 即续行，剥离安全；`\\` 情形与 Docker 一样只剥一个）。补 RED→GREEN 回归用例至少覆盖：① 多行 exec `CMD` 通过；② 多行 exec `ENTRYPOINT` 通过；③ 首行带 `\ ` 的多行 exec 通过；④ CRLF 多行 exec 通过；⑤ 单行损坏 JSON 数组仍拒绝（既有用例）；⑥ 多行 exec 但 JSON 本身损坏（见 L-7）仍拒绝。保持 O-03、M-3、M-4 行为不变。

### Low

#### L-7（本轮新记录）exec 形式的元素类型未校验：非字符串元素与对象字面量被放行，Docker 实测拒绝

- 位置：`dockerfile_check.go:245-248`（`var array []any; json.Unmarshal(...)`）。
- 触发：`CMD ["sleep", 1]` 或 `CMD {"a":1}` → 检查器**通过**（本节点在 HEAD 上探针确认；`{"a":1}` 不以 `[` 开头直接跳过校验，`["sleep", 1]` 是合法 JSON 故通过）。
- 地面真值：Docker 29.10.2 对 `CMD ["echo", \` / `    1]` 报 `when using JSON array syntax, arrays must be comprised of strings only` → **exit 1**。
- 影响：错误的 Dockerfile 被延迟到 FR-007 实际构建时才失败；**不误拒合法内容**，因此仅为 Low。注意在修复 D-R4-01 **之前**，多行 `["sleep", \ 1]` 因残留 `\` 被"误打误撞"拒绝；修复配方应用后该例会变为通过（本节点验证配方时发现），建议返工时一并把 `[]any` 改为 `[]string` 解码并要求 `args[0]` 以 `[` 开头时整体为合法字符串数组。
- 建议：`var array []string`；非数组 JSON（`{...}`）在 `HasPrefix(args[0], "[")` 之外亦应拒绝——可改为 `strings.HasPrefix(strings.TrimSpace(instr.content), "[")` 判断 + `[]string` 解码。

#### L-1 ～ L-6（沿用第 2、3 轮，本轮复核均仍存在，按「仅修复失败项」策略不要求本轮处理）

- **L-1** 单引号字符串内含双引号被误报「引号不成对」（`dockerfile_check.go:231-237`）。
- **L-2** heredoc 识别对所有指令生效，未闭合时静默吞掉后续指令（`:50-55`、`:95-103`）。
- **L-3** 小数配额的 400 文案暴露 Go 解码内部信息（`internal/httpapi/catalog.go` PUT 解码）。
- **L-4** `SandboxReferences` 对每个启用任务执行 N+1 查询；DB 错误被视为「依赖已消失」（`internal/repo/sandbox_references.go:52-56`、`:78-81`）。
- **L-5** 新增 409 / 引用错误文案未走 `lang.Text`，且 409 影响确认先于 400 字段校验（`internal/httpapi/catalog.go`）。
- **L-6** `ValidateFrozenSandbox` 仍只接受 Docker 携带配额（`internal/domain/assets.go`，design D2 有意保留；FR-004 放开运行时须同步扩展）。

### 观察项（不构成缺陷）

- **O-03 悬空续行比 BuildKit 更严格**：`RUN x \` 至 EOF 检查器报 `结构错误`，Docker 实测 exit 0。design D5 有意的保守策略，建议发布说明注明。
- **O-R4-01（沿用上游）** `UseIssueWorkflow` 任务不单独识别依赖：其 LOOP 随 issue 动态解析（`ScheduleJob.ResolveWorkflow`），显式绑定到该沙箱的 LOOP 已被 `Workflows()` 遍历计入阻塞集合，结果等价。

## 4. 重大行为变化（独立于缺陷列表；与第 3 轮一致，本轮复核无新增）

| 变更 | 之前（dev） | 现在 | 影响的调用方 / 工作流 |
| --- | --- | --- | --- |
| `PUT /api/sandboxes` 影响确认（Q21） | 任意 PUT 直接保存 | 已存在且被引用（`total>0`）的资产改动 `driver`、`dockerfile.content/files`、`environment`、`toolchain`、三项配额、`dependencyCache` 且未带 `acknowledgeReferences:true` → **409 `code=sandbox-references-impact`** | 直接调用接口修改被引用沙箱的脚本；前端已实现确认后重发 |
| 保存期配额下限对所有驱动生效（D2） | `memoryMiB ≥ 6`、`storageMiB ≥ 0` | `memoryMiB` 留空或 ≥256、`storageMiB` 留空或 ≥1、`cpuMillicores` 留空或 ≥10；**显式 0 → 400** | 存量 Docker 资产 `memoryMiB` 在 6–255 再次保存需调高或留空；历史快照不受影响。需写入发布说明 |
| Dockerfile B 级静态检查对 Docker 与 Microsandbox 均生效 | 无 | 非法指令、缺少 FROM、结构错误、引号不成对 → 400 | 存量 Docker 资产再次保存经过检查；合法写法误拒点：D-R4-01（Medium，待修）、L-1、L-2（Low） |
| `dependencyCache` 与只读开关解耦（Q5） | 只读/特权开启时缓存不可用 | 仅 `privileged`（及 `networkDisabled`）限制 Docker 缓存；Microsandbox 缓存始终可用 | 前端 `syncCache` 联动删除 |
| 删除 / 取消共享保护扩展（Q6） | 仅 LOOP 显式绑定 / 共享 LOOP 引用 | 新增「启用的定时任务实际依赖」同时阻止删除与取消共享；仓库首选不阻止 | 用户需先禁用/改绑任务 |
| 驱动切换阻塞（Q15/Q19） | 不受引用限制 | 驱动变化且阻塞集合非空 → **409 `code=sandbox-driver-blocked`**，`acknowledgeReferences` 不能绕过 | 页面 toast；接口错误体新增 `blockers` |
| `deleteCatalogAsset` 的 `refs` 回调改为 `([]string, error)` | `[]string` | rules / skills / sandboxes 三处调用方同步；引用查询失败 → 500 | 仅内部调用方 |
| 新端点 `GET /api/sandboxes/references?id=` | 无 | 分类引用 + `total`；要求资产所属项目写权限；不存在 → 404 | 前端影响确认对话框使用 |

## 5. 需求 / Spec 符合性结论

| AC | 本节点核验方式 | 结论 |
| --- | --- | --- |
| AC-01 | webtest（驱动选项三选、列表 `Microsandbox` + `Dockerfile 2 行`）；diff 未触及 `migrations/` 与 seed | 符合 |
| AC-02 | HTTP 回读（第 3 轮探针 + 本轮 httpapi 定向用例通过） | 符合 |
| AC-03 | `TestSandboxMicrosandbox*` 用例通过；webtest 断言不提交两开关 | 符合 |
| AC-04 / 06 | httpapi 配额用例通过（256 通过、255 拒绝、显式 0 拒绝、存储 1 通过） | 符合；小数文案见 L-3 |
| AC-05 | webtest `1.5` → 1500 并回显 | 符合 |
| AC-07 | 空白 Dockerfile HTTP 400（既有用例） | 符合 |
| AC-08 / 09 | 领域用例：`RUNN` / 缺 FROM / `COPY --from` 越界拒绝；`ARG` + 多阶段 + `COPY --from=0` + CRLF + 续行注释 + M-4 行尾空白通过 | **部分符合**：多行 exec 形式误拒（D-R4-01）；非字符串 exec 元素漏拒（L-7） |
| AC-10 | 既有 domain / repo / HTTP 上下文用例通过 | 符合 |
| AC-11 | repo 四方向用例通过；webtest 往返保留输入 + msb→native 确认 | 符合 |
| AC-12 | `TestSandboxDriverSwitchBlockersHTTP` / `…RepositoryPreferenceDoesNotBlock` 通过 | 符合 |
| AC-13 | `TestSandboxReferencesImpactHTTP` 通过；`ValidateFrozenSandbox` 历史下限用例通过 | 符合 |
| AC-14 | httpapi / webtest 回显 `dependencyCache:true` 独立于两开关 | 符合 |
| AC-15 | `TestSandboxDeleteAndUnshareProtectionHTTP` 通过 | 符合 |
| AC-16 | `TestSandboxCrossProjectReadOnlyHTTP` 通过；页面侧沿用 `catalogForeign` 路径 | 接口符合；页面侧为代码路径核对 |
| AC-17 | 全部保存用例在无 runner / KVM 环境通过；检查器仅依赖 `encoding/json fmt regexp strings` | 符合 |
| AC-18 | 内置保护、`ValidateFrozenSandbox`、Docker 两开关保留、`local` 不可存均通过；M-4 回归点已消除 | **部分符合**：多行 exec 形式的存量 Docker 资产无法再保存（D-R4-01） |

总体：接口层实现与 21 项澄清及 AC-01~18 一致；M-1～M-4 已闭环。本轮唯一需返工的偏差为 **D-R4-01**（首行续行符残留导致多行 JSON exec 形式误拒，影响 Docker 与 Microsandbox 的保存及存量 Docker 资产），建议同时收紧 L-7。交付边界（运行时 / KVM / 构建 / msb 限额 / 缓存挂载 / 断网 / 快照回收）未验证，与上游声明一致，不得据此声称运行时已实测。

## 6. 实际执行的核验与限制

| 核验 | 命令 / 方式 | 结果 |
| --- | --- | --- |
| OCR preview / rule | 见 §1 | 成功；12 文件全部评审，0 跳过 |
| 范围核对 | `git --no-pager diff --stat 3217a296..HEAD`；`git diff --quiet 3217a296..HEAD -- <其余 10 文件 + webtest/>` | 返工差异仅 `dockerfile_check.go`（+3/−3）与 `dockerfile_check_test.go`（+3）；其余文件 **IDENTICAL** |
| 静态检查 | `gofmt -l`（7 个变更 Go 源文件）；`go vet ./internal/domain/ ./internal/repo/ ./internal/httpapi/` | 均无输出 |
| 领域全量 | `go test ./internal/domain/ -count=1` | ok |
| 仓储定向 | `go test ./internal/repo/ -run 'Sandbox\|NormalizeSandbox\|DefaultSandbox' -count=1` | ok |
| HTTP 定向 | `go test ./internal/httpapi/ -run 'Sandbox\|DefaultSandbox\|English\|Catalog' -count=1` | ok（3.4s） |
| 前端定向 | `node --test tests/assets-sandbox-microsandbox.test.mjs tests/assets-agents.test.mjs` | 15 pass / 0 fail |
| 评审探针（HEAD `0c141598`） | `git archive HEAD` 到 `.agentflow/probe-r5/`（镜像被忽略的 `web/native-chat/` 以满足 embed），追加临时 `zz_review_probe_r5_test.go`（领域 14 条 + 合并内容打印）与 `zz_review_probe_r5_http_test.go`（HTTP 3 条）；`GOFLAGS=-mod=readonly`，独立 GOCACHE | 结果已嵌入 §3；副本已删除 |
| 修复配方验证 | 同一临时副本应用 `rest = strings.TrimSpace(strings.TrimSuffix(rest, "\\"))` 后重跑探针 + `TestValidateDockerfileSyntax` + `TestValidateSandboxAssets` + httpapi `Sandbox*` | 多行 exec 5 变体全部通过，合并内容 `["sleep", "1"]`；M-4 / O-03 / 行号定位 / 单行损坏 JSON 均无回退；**多行 `["sleep", \ 1]` 由拒绝变为通过 → L-7**；`gofmt`/`go vet` 干净。**未纳入仓库** |
| Docker 地面真值 | Docker 29.10.2 / BuildKit，`docker build --no-cache --network=none --progress=plain`，基线为本机已有镜像 `agentflow-browser-c34051af5914b90c:latest`，4 份 Dockerfile（多行 exec CMD / ENTRYPOINT / 首行 `\ ` / 多行非字符串元素） | 前 3 份 exit 0 且 `Cmd` / `Entrypoint` 正确；第 4 份 exit 1 `arrays must be comprised of strings only`。探针镜像已 `rmi`，`docker ps -a` 为空 |
| 全量 Go / 全量 webtest / MySQL 方言 | 本轮未重跑 | 引用上游第 4 轮 test-report（Go 11 例基线环境失败与 dev 逐例一致；webtest 739/0/1；MySQL 沙箱用例 PASS），与本节点定向结果无矛盾 |

限制：

- 未重跑全量 `go test ./...` 与全量 webtest（上游第 4 轮已在独立环境执行；本节点做定向复跑与探针）。
- Docker 对照仅覆盖多行 exec 形式与 exec 元素类型；未对 `COPY --from` 名称、heredoc、引号等规则做 Docker 对照。
- AC-16 页面侧行为仍以代码路径核对为主。
- PRD / spec 配套文档与原型 web.zip 未随工作区提供，评审以 requirement.md 正文为准。
- 修复配方与 L-7 的收紧方案均为**建议**，本节点未修改仓库任何文件。

## 7. 评审结论与建议

- 阻断问题（Critical / High）：无（不构成 REJECT）。
- 返工项核验：M-1、M-2、M-3 无回退；**M-4 已修复**并经本节点探针与 Docker 地面真值确认。
- 建议返工（implement 节点，仅修复失败项）：
  1. **D-R4-01（Medium，必修）**：`dockerfile_check.go` 首行分支在 `splitDockerfileDirective` 后加 `rest = strings.TrimSpace(strings.TrimSuffix(rest, "\\"))`，与第 80 行续行分支对齐；补 RED→GREEN 回归用例（多行 exec `CMD` / `ENTRYPOINT` / 首行 `\ ` / CRLF 通过；单行与多行损坏 JSON 仍拒绝），保持 O-03、M-3、M-4 行为不变；重跑 domain / repo / httpapi 定向与全量、webtest。
  2. **L-7（Low，建议同批处理）**：exec 形式改为 `[]string` 解码并以 `strings.TrimSpace(content)` 的 `[` 前缀判定，使 `CMD ["a", 1]` / `CMD {"a":1}` 与 Docker 一致地被拒绝（否则 D-R4-01 修复后多行版本会放行）。
- 可选改进（不阻断）：L-1～L-5；L-6 记入 FR-004 输入；O-03 记入发布说明。
- 节点终态：**rework**（仅修复 D-R4-01，建议一并收紧 L-7；M-4 及其余实现、测试与历次返工成果保留；修复后可直接进入人工 PR 审查，PR #3 目标 `dev`，未合并）。
