# FR-003 · 对话与 AI 助手偏好支持 Microsandbox — 独立评审报告

- 评审角色：全栈开发 LOOP · 独立评审（独立于实现者与测试节点）
- 日期：2026-12-30
- 评审模式：`delegation`（按 `loop-code-review-delegate` 技能流程）—— **OCR CLI 在本环境不可用**，见「工具与限制」；文件范围、规则与逐文件分析由本评审手动完成，未伪造任何 OCR 输出。
- 仓库：`LoopForge`（github:manzusaka/LoopForge），本地目录 `./LoopForge`
- 评审范围：range 模式，`--from dev`（本地 `dev` = `aa409081`，Merge PR #7，平台准备的工作分支基线）`--to HEAD`（`676dbc09`，分支 `feature/requirement-8-20261230-0754`），merge-base `aa409081`
  - 提交：`945d1a59 feat(fr-003): support Microsandbox in conversation and assistant sandbox preferences`、`676dbc09 fix(fr-003): address standards and spec review findings`
  - 远端 `origin/dev` 已前进到 `0391ea9`（Merge PR #9），本评审按平台基线 `aa409081` 进行，与实现记录一致。
- 业务背景来源：任务书内 SPEC v0.2 精简版正文（FR-003-01～06、AC-01～15）、上游 `implementation.md`、`plan.md`、`test-report.md`、仓库 `AGENTS.md`（repo/handler 分层规则、前端设计参考）。`requirement.md`/`design.md` 原型产物（web.zip、PRD）未随环境提供，以 SPEC 正文为准。
- 结论：**无 Critical/High 阻断问题，不构成 REJECT**。存在 1 项 Medium（前端布局，源码推断）与 5 项 Low，建议在合并前或后续 PR 处理。

## 1. 覆盖率

| 指标 | 值 |
| --- | --- |
| total_files | 30 |
| reviewed_files | 30 |
| skipped_files | 0 |
| coverage_rate | 100% |

全部 30 个 `(path, status)` 均已逐文件阅读差异及必要上下文；无跳过、无排除。

### 文件清单

| # | 路径 | 状态 | 结论 |
| --- | --- | --- | --- |
| 1 | `internal/domain/assets.go` | M | reviewed — 见 L1 |
| 2 | `internal/domain/assistant_preferences.go` | M | reviewed — 合法值放行 `microsandbox`，正确 |
| 3 | `internal/domain/runner.go` | M | reviewed — legacy 环境变量合并收窄为 native 家族，行为保持 |
| 4 | `internal/runtime/repository_cache.go` | M | reviewed — 委托 `domain.NativeSandboxDriver`，签名不变 |
| 5 | `internal/repo/conversation_sandbox.go` | M | reviewed — 见 L5 |
| 6 | `internal/engine/run_environment.go` | M | reviewed — 深拷贝正确 |
| 7 | `internal/engine/run_preflight.go` | M | reviewed — native 检查收窄，见 B3 |
| 8 | `internal/engine/run_start.go` | M | reviewed — 同上 |
| 9 | `internal/engine/workspace_preparation.go` | M | reviewed — 冻结快照 Dockerfile 校验，回退兼容 |
| 10 | `internal/httpapi/assistant_session.go` | M | reviewed — 403 位于持久化前，见 B1 |
| 11 | `internal/httpapi/assistant_preferences.go` | M | reviewed — 文案同步 |
| 12 | `internal/httpapi/assistant_workspace_open.go` | M | reviewed — 三分支 kind、引导文案 |
| 13 | `internal/httpapi/assistant_execution.go` | M | reviewed — 文案同步 |
| 14 | `internal/httpapi/assistant_process.go` | M | reviewed — 文案同步 |
| 15 | `internal/runner/conversation.go` | M | reviewed — 文案同步；运行时白名单未放宽（fail-closed） |
| 16 | `chatbot/src/SandboxPicker.jsx` | M | reviewed — 见 M1 |
| 17 | `chatbot/src/sandbox-picker.css` | M | reviewed — 见 M1 |
| 18 | `web/app/assistant-settings.js` | M | reviewed — 四选项顺序正确 |
| 19 | `design.md` | M | reviewed — 与实现同步 |
| 20 | `internal/domain/conversation_microsandbox_test.go` | A | reviewed — 断言充分 |
| 21 | `internal/domain/sandbox_microsandbox_test.go` | M | reviewed — 仅注释 |
| 22 | `internal/repo/conversation_sandbox_test.go` | A | reviewed |
| 23 | `internal/engine/snapshot_deepcopy_test.go` | A | reviewed — 覆盖三类驱动冻结/解冻/双向隔离 |
| 24 | `internal/httpapi/assistant_microsandbox_test.go` | A | reviewed — 见 L3、L4 |
| 25 | `internal/httpapi/assistant_workspace_resume_test.go` | M | reviewed — 文案断言更新，未弱化 |
| 26 | `internal/runner/conversation_process_guard_test.go` | M | reviewed — 拒绝断言保持 |
| 27 | `internal/runtime/sandbox_driver_ctor_test.go` | M | reviewed — 显式 unsupported |
| 28 | `chatbot/tests/sandbox-picker.test.jsx` | M | reviewed |
| 29 | `chatbot/tests/execution-machine-picker.test.jsx` | M | reviewed |
| 30 | `webtest/tests/assistant-settings-microsandbox.test.mjs` | A | reviewed — jsdom Proxy 桥接仅在测试内 |

## 2. 发现（按严重度）

### Critical

无。

### High

无。

### Medium

**M1 · Microsandbox 静态提示被放入固定高度的 composer 上下文行，且新包裹层失去 `flex-shrink: 0`**
- 路径：`chatbot/src/SandboxPicker.jsx:119-167`、`chatbot/src/sandbox-picker.css:71-88`
- 类别：bug（布局）
- 触发条件：项目对话、开启「显示运行环境选择」、尚未开始对话（`!conversationStarted`）并选中任一 Microsandbox 沙箱。此时 `SandboxPicker` 作为 `.composer-context` 的直接子元素渲染（`chatbot/src/App.jsx:2812-2858`）。
- 证据：
  - `chatbot/src/styles.css:1358-1365`：`.composer-context { height: 37px; display: flex; align-items: center; ... }`，行高固定；`styles.css:4416-4420` 注释明确「The context row has a fixed height: shrink labels instead of wrapping」，并依赖 `.composer-context > .menu-anchor { flex-shrink: 0 }` 保证沙箱 pill 不被压缩。
  - 新增 `.sandbox-picker-wrap`（inline-flex 纵向）包裹 pill（28px）+ gap 2px + `.sandbox-static-hint`（11px × 1.3 ≈ 14px，`max-width: 220px; white-space: normal`），单行即约 44px，超过 37px 行高；文案「仅支持已就绪的 Microsandbox 执行机器。」在 220px 内可能折为两行，高度进一步增加。内容在 `align-items: center` 下向上下同时溢出，覆盖到文本框顶部区域。
  - 包裹后 `.menu-anchor.sandbox-context` 变为 `.composer-context` 的孙元素，`.composer-context > .menu-anchor { flex-shrink: 0 }` 不再命中；`.sandbox-picker-wrap` 未声明 `flex-shrink: 0`，窄侧栏场景下沙箱 pill 将参与收缩（与改动前「不收缩、由其他标签收缩」的行为相反）。
  - jsdom 测试（`sandbox-picker.test.jsx` 断言 `hint.closest(".sandbox-context")` 为 null）只能证明 DOM 结构，不能验证布局；本环境无 Chromium，未能运行时复现，以上为源码推断。
- 影响：选中 Microsandbox 后 composer 顶部行视觉溢出/遮挡；窄屏下 pill 可能被压缩出现省略号。功能（选择、保存、回显）不受影响。
- 修复建议：将静态提示渲染在固定高度行之外（例如作为 `.composer-context` 的兄弟元素放在其下方，或改为 pill 的 `title`/悬浮说明），并补充 `.composer-context > .sandbox-picker-wrap { flex-shrink: 0 }`（或恢复 pill 不收缩的等价规则）；在真实浏览器中验证 37px 行高与窄侧栏场景。

### Low

**L1 · `RunnerSandbox` 的文档注释错位**
- 路径：`internal/domain/assets.go:313-316`
- 类别：style / documentation
- 说明：插入 `CloneStringMap`/`CloneSandboxProfile` 后，原属于 `RunnerSandbox` 的注释（「RunnerSandbox is the runner spec of a stored profile…」）紧接在 `CloneStringMap` 之前，Godoc 会把该段注释归到 `CloneStringMap`，而 `RunnerSandbox` 失去说明。
- 建议：将注释移回 `RunnerSandbox` 函数前。

**L2 · Runner 端 Microsandbox 拒绝文案与新文案不一致**
- 路径：`internal/runtime/conversation_process.go:634`（本次未改）
- 类别：maintainability / UX 文案
- 说明：httpapi ×3 与 `internal/runner/conversation.go:42` 已统一为「对话工作区只支持 Microsandbox、Docker 或系统轻量隔离沙箱」，但 runner 侧 `conversationProcess` 仍返回「对话工作区只支持 Docker 或 native 沙箱」。用户在 picker 中可合法选择 Microsandbox，Agent 真正打开工作区时收到「只支持 Docker 或 native」的自相矛盾提示。白名单未放宽、fail-closed，符合 FR-003-04「不得按 native 执行」红线，仅文案问题。
- 建议：同步文案为「当前执行机器尚未支持 Microsandbox 运行」或统一三族文案；属 FR-007/008 前的过渡提示。

**L3 · AC-12「共享只读」断言为条件执行**
- 路径：`internal/httpapi/assistant_microsandbox_test.go:194-199`
- 类别：test
- 说明：`if stored, ok := ...; ok && stored.Shared { ...403 断言... }` —— 若 `PutAssistantSession` 不再持久化 `Shared`，断言将静默消失而不失败。测试节点已用探针确认当前分支确实执行，但防御性不足。
- 建议：改为无条件断言 `ok && stored.Shared`，否则 `t.Fatalf`。

**L4 · 新增测试文件未通过 gofmt**
- 路径：`internal/httpapi/assistant_microsandbox_test.go:3-14`
- 类别：style
- 说明：`gofmt -l` 命中该文件（import 块中 `"log"` 排在 `"encoding/json"` 之前）。`gofmt -l` 同时列出的其他文件均为基线既有、与本次无关。
- 建议：`gofmt -w internal/httpapi/assistant_microsandbox_test.go`。

**L5 · Docker 与 Microsandbox 分支校验强度不对称（非本次引入）**
- 路径：`internal/repo/conversation_sandbox.go:31-41`
- 类别：maintainability
- 说明：Microsandbox 分支额外调用 `domain.ValidateSandboxAssets`（配额、特权、只读根 FS、环境变量、构建上下文），Docker 分支仍只检查 Dockerfile 非空。SPEC「服务端拒绝…配置无效的资产」对 Microsandbox 已满足；Docker 分支为基线行为，不在本次范围。记录以便后续统一。

## 3. 重大行为变化（独立于缺陷列表）

- **B1 新建个人对话携带沙箱 ID 返回 403**（`internal/httpapi/assistant_session.go:498-502`）：此前个人对话新建时若携带共享沙箱 ID 可通过 `ConversationSandbox` 校验并保存；现在在 `newExecutionTarget` 之后、`ConversationSandbox` 与持久化之前直接返回 `403 {"error":"个人对话不支持手动指定沙箱，请使用 AI 助手中的沙箱偏好设置。"}`。省略或空串仍正常创建；已有个人对话走原有限制（通用 PUT 忽略变更、`/sandbox` 403）。`POST /api/assistant/sessions/:id/fork` 不携带 `SandboxProfileID`，未受影响。符合 FR-003-05。
- **B2 拒绝文案更新**：「对话工作区只支持 Docker 或 native 沙箱」→「对话工作区只支持 Microsandbox、Docker 或系统轻量隔离沙箱」，涉及 `assistant_execution.go:173`、`assistant_process.go:155`、`assistant_workspace_open.go:530`、`internal/runner/conversation.go:42`；`ValidateResourceLimits` 文案改为「只有 Docker 或 Microsandbox 沙箱可以配置 CPU、内存和存储上限」（native 沙箱带配额的冻结快照现在收到该文案）。
- **B3 preflight / 绑定 Runner 启动的 native 可用性检查收窄**（`run_preflight.go:293,301`、`run_start.go:226`）：原条件「非 docker 即按 native 检查」改为仅 `NativeSandboxDriver` 家族检查。对 Docker/native 行为不变；对 Microsandbox 不再误判；副作用是历史 `local` 或未知驱动的冻结快照不再在 preflight/启动阶段被「不支持沙箱」拦截，而是在工作区准备阶段由 `ValidateFrozenSandbox` 拒绝（仍 fail-closed，错误出现位置后移）。
- **B4 冻结校验**：`ValidateFrozenSandbox` 对 Microsandbox 新增拒绝 `Privileged`/`ReadOnlyRootFS`，`ValidateResourceLimits` 放行 Microsandbox 配额（历史数值下限保留）。FR-001 API 已在保存时拒绝这两项，故仅影响绕过 API 写入的数据。
- **B5 前端选择器**：首项「由 Agent 选择」，其后按 Microsandbox → Docker → 系统轻量隔离分组（`SelectMenu` 复用 `section`，空组自然隐藏）；跨项目共享项标注「（共享）」（平台默认 `generic-docker` 无项目归属，不标注，与「其他项目共享沙箱」语义一致）；选中 Microsandbox 显示静态提示，不发请求、无定时器；个人对话（`projectId` 为空）继续隐藏选择器。
- **B6 AI 助手偏好**：下拉框四项按序 `"" / microsandbox / docker / native`，默认 `""`；服务端 400 文案同步。偏好表按 `user_id` 存储，跨项目生效，无项目维度。
- **B7 快照深拷贝**：`RunnerSandbox`、`resolvedSandboxSnapshot`、`sandboxResourcesFromSnapshot` 对 `Environment`、`Dockerfile.Files` 独立复制；持久化后的快照本身经 JSON 往返已与源资产隔离，深拷贝主要消除同一进程内共享 map 的风险（如 `resources.Dockerfile.Files` 与 `spec.Dockerfile.Files`）。

## 4. 需求 / Spec 符合性结论

| 验收项 | 结论 | 依据（本评审独立执行或源码核对） |
| --- | --- | --- |
| AC-01 | 符合 | `conversationSandboxOptions` 首项 `{value:"", kind:"auto"}`，分组顺序 Microsandbox→Docker→系统轻量隔离；`ui.jsx:615-631` 仅在 section 变化时渲染标签；chatbot 测试通过 |
| AC-02 | 符合 | `TestConversationMicrosandboxSelectionAndLockHTTP` 新建项目会话 PUT 200、GET 与仓储回显 |
| AC-03 | 符合 | 同上 `/sandbox` 改选 200 并回读；生效时机代码未改 |
| AC-04 | 符合 | chatbot `msb-shared` 标注「共享」；Go 共享 Microsandbox 保存成功 |
| AC-05 | 符合 | 私有/不存在/缺 Dockerfile ID 被拒，原绑定不变，响应与日志不含私有名称/ID/env 值；`validateConversationSandbox` 权限判断先于驱动判断，通用文案不泄露存在性 |
| AC-06 | 符合 | 静态提示精确文案，`fetch` 0 次、无定时器；保存链路 `sessionSandbox`→`ConversationSandbox` 不查询 Runner |
| AC-07 | 符合 | `sandboxDriverPresentation("microsandbox")` → `Microsandbox`/`layers`；顶栏读冻结快照；`design.md` 同步图标约定 |
| AC-08 | 符合 | webtest 四选项顺序与三次保存回显；Go 四合法值/非法值 400 不覆盖/省略与 null 兼容 |
| AC-09 | 符合 | Go 用户 A/B 隔离；webtest u1/u2 隔离；偏好无项目维度 |
| AC-10 | 符合 | `SandboxPicker` 在 `projectId` 为空时返回 null；`ConversationSandboxes("")` 保留共享 Microsandbox 供 Agent 自动选型；`conversationSandboxChoices` 仅过滤 native 不可用 |
| AC-11 | 符合 | 五类 ID 新建个人对话均 403 + 精确文案，仓储与 GET 均无会话；空串/省略 200 |
| AC-12 | 符合 | 任务会话 403、共享 403（见 L3 条件断言）、非成员 403、生成中 409，绑定不变；`bindConversationWorkspace` 失败保留 `WorkspaceRunID` |
| AC-13 | 符合 | `snapshot_deepcopy_test.go` 三类驱动经 `StartConversationWorkspace` 与 LOOP 启动冻结后，改源资产/偏好/会话选择，重读快照逐字段不变 |
| AC-14 | 符合 | domain 与 engine 测试分别双向修改 `Environment`/`Files`，互不影响（含 nil/空 map、native） |
| AC-15 | 符合 | chatbot 705/705、webtest 764 pass/1 skipped；Go domain/repo/runtime 全包通过，runner 仅 Chromium 环境失败 |

范围边界核对：未新增 DDL/迁移（`git diff` 无 `migrations/`、无 `Store`/`Server` 新方法）；未新增待生效标识、切换确认弹窗、跨页面即时同步；Microsandbox 在运行时工厂（`createDriverSandbox`）与 runner `conversationProcess` 均显式拒绝，未被识别为 native/local；机器就绪探测、自动选型、启动排队、镜像构建未实现（按 SPEC 归 FR-004～008）。

## 5. 实际执行的核验

| 命令 | 结果 |
| --- | --- |
| `go test ./internal/domain ./internal/repo ./internal/engine ./internal/runtime ./internal/runner -count=1 -run 'Microsandbox\|ConversationSandbox\|SandboxSnapshot\|FrozenSandbox\|NativeSandboxDriver\|RunnerSandboxUnmarshal\|ResolvedSandboxSnapshot\|CreateDriverSandbox\|OpenRemoteSandbox\|ConversationProcess'` | 5 个包全部 `ok` |
| `go test ./internal/httpapi -count=1 -run 'Microsandbox\|PersonalConversationNewSandbox\|WorkspaceOpenBorrowedSOP' -v` | 15 个测试全部 PASS（含 FR-001 既有 Microsandbox 测试） |
| `go test ./internal/domain ./internal/repo ./internal/runtime ./internal/runner -count=1`（整包） | domain/repo/runtime `ok`；runner 仅 `TestRunnerStartsPanelBrowserInRunSandbox` 失败，原因「Chromium 不可用」，与本次改动无关、基线同样失败 |
| `npx vitest run tests/sandbox-picker.test.jsx tests/execution-machine-picker.test.jsx`（chatbot） | 26/26 通过 |
| `npx vitest run`（chatbot 整包） | 67 文件 / 705 用例全部通过 |
| `node --test tests/assistant-settings-microsandbox.test.mjs`（webtest） | 2/2 通过 |
| `npm test`（webtest 整包） | 764 pass / 0 fail / 1 skipped |
| `go vet ./internal/domain ./internal/repo ./internal/engine ./internal/runtime` | 无输出（通过） |
| `gofmt -l <changed packages>` | 仅 `internal/httpapi/assistant_microsandbox_test.go` 为本次新增未格式化文件（L4）；其余命中为基线既有 |
| `git status --short` | 评审前后均为空，未修改任何仓库文件 |

未执行项与限制：
- `internal/engine` 与 `internal/httpapi` 整包未在本评审中完整运行（上游测试节点与实现记录均报告仅基线环境失败：Chromium、`/var/tmp` 只读、git index.lock/远程引用）；本评审以定向 `-run` 覆盖本次改动触及的测试。
- 无 Chromium：Playwright e2e 与 M1 的真实浏览器布局验证未执行。
- 无 Docker：MySQL 后端未验证。
- Microsandbox 虚拟机启动：按 SPEC 不在本期验收范围。

## 6. 工具与限制

- `loop-code-review-delegate` 技能要求先运行 `ocr delegate preview --format json` 与 `ocr delegate rule --format json`。本环境中 `ocr` 未安装（`which ocr` → 无），按技能故障规则尝试安装：
  - `npm install -g @alibaba-group/open-code-review` → `npm error code ENOENT ... mkdir '/home/oldflame-jm/.nvm/versions/node/v24.24.0/lib/node_modules/@alibaba-group'`
  - `npm install -g --prefix ~/.local @alibaba-group/open-code-review` → `npm error code ENOENT ... mkdir '/home/oldflame-jm/.local/lib'`
  - 环境禁止写入宿主路径，安装不被允许；未改用原生 OCR、未虚构 preview/rule 输出。文件范围改由 `git diff --name-status aa409081..HEAD` 确定（与上游 repository-patch 摘要 30 files / +1307/-49 一致），评审规则改以仓库 `AGENTS.md` 与工程标准逐项对照。
- `loop-review` 技能在本节点不可用，Standards 与 Spec 两个维度由本评审手动逐项检查（见第 2、4 节）。
- 本评审为「仅评审」，未修改、提交或推送任何代码。

## 7. 结论

- 阻断问题：无（Critical 0 / High 0）。
- 建议：合并前处理 M1（布局）与 L4（gofmt）成本很低；L1～L3、L5 可随后续 PR 处理。
- 没有发现问题不等于已经验证通过：M1 为源码推断，需在真实浏览器中确认；整包 Go 测试受环境限制未完整运行。
