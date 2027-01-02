# LoopForge 三类岗位按需交付 LOOP

三份 SQL 均为独立、自包含的 LoopForge 平台通用模板。每份内含流程定义、角色提示词、路由脚本、产物契约和角色规则，可独立安装、按项目复制并编辑。

| 文件 | 模板 ID | 适用场景 |
| --- | --- | --- |
| [01-product-manager-loop.sql](01-product-manager-loop.sql) | `community-pm-delivery-v1` | 产品需求分析、竞品调研、业务设计、PRD、交互原型 |
| [02-qa-testing-loop.sql](02-qa-testing-loop.sql) | `community-qa-delivery-v1` | 测试设计、执行、缺陷复现与登记、测试报告 |
| [03-development-loop.sql](03-development-loop.sql) | `community-dev-delivery-v1` | 需求分析、技术设计、任务拆分、实现、验证、扫描、修复、PR/MR 与 CI/CD |

## 一、平台机制与设计依据

LoopForge 平台通过 Agent CLI 执行任务，Script 执行确定性检查，Approval 进行人工决策。三个模板使用仓库现有机制。

| 平台能力 | 使用方式 | 源码与文档 |
| --- | --- | --- |
| 通用模板 | `generic_templates` 行中的 `Workflow`、`Agents`、`Rules` 和 `Skills`。复制到项目时角色和规则随模板复制 | [内置目录 SQL](../../migrations/seed/001_public_catalog.sql)、[通用模板结构](../../internal/repo/generic_workflows.go)、[克隆逻辑](../../internal/httpapi/generic_workflows.go) |
| 条件路由与汇合 | 首节点输出严格布尔计划，后续 Python Script 读取本轮实际归档的计划，通过 `LOOPFORGE_ROUTE_FILE` 决定 run 或 skip 分支。合流使用 `none_failed_min_one_success` | [条件路由说明](../../docs/sop-conditional-routing.md)、[工作流路由引擎](../../internal/engine/workflow_routing.go) |
| 产物交接 | `artifactOutputs` 声明必要文件，平台归档后注入下游 `.agentflow/inputs/<node-id>/`。重试读取当前有效归档，阶段输出写在 Run 根目录的 `deliverables` 下 | [工作流定义](../../internal/domain/workflow.go)、[运行产物](../../internal/engine/artifacts.go) |
| 质量与返工 | `submit_gate_result` 明确 pass/rework/fail/human。配置了 `rejectTo` 的节点可向祖先返工，设定 2 次返工预算。JSON/HTML 等结构由命令门禁检查 | [节点终态](../../internal/engine/gate_submit.go)、[返工目标校验](../../internal/domain/workflow_reject.go) |
| 执行环境 | 固定官方 `generic-docker` 沙箱，可用 Python 3、Git、Node 等工具。角色继承需求责任人/Run 对应的 CLI 与模型选择 | [目录 API](../../docs/api/registry.md)、[执行器选择](../../internal/engine/sop_executors.go) |
| 平台交付 | 测试缺陷通过平台 MCP 保存。开发通过 Git 及托管平台创建 PR/MR，使用内置推送/MR 事实门禁 | [编排 API](../../docs/api/orchestration.md)、[平台操作](../../internal/application/operations.go)、[MR 核验](../../internal/engine/gate_mr.go) |

所有 LOOP 均为有向无环图（DAG）。返工由平台的 `rejectTo` 机制控制，无需绘制循环边。下面的流程图省略了用于每项可选阶段的路由脚本及跳过边。

## 二、产品经理 LOOP

```mermaid
flowchart LR
  A[阅读需求与按需澄清] --> B{是否竞品调研}
  B -->|是| C[竞品分析]
  B -->|否| D{是否产品设计}
  C --> D
  D -->|是| E[产品设计]
  D -->|否| F{是否 PRD}
  E --> F
  F -->|是| G[PRD 编写]
  F -->|否| H{是否原型}
  G --> H
  H -->|是| I[交互原型]
  H -->|否| J[独立评审与交接]
  I --> J
  J -. 返工 .-> A
```

### 使用场景

| 场景 | 示例输入 |
| --- | --- |
| 仅需求分析与澄清 | `帮我阅读上传的会员权益需求，梳理业务目标、用户旅程、范围和验收条件。只做需求分析与澄清。` |
| 独立竞品调研 | `基于提供的 3 个竞品资料比较企业知识库的管理流程与权限，标明证据来源。只交付竞品分析。` |
| 仅 PRD | `基于已有结论和设计稿，编写退款规则 PRD，保持需求编号稳定。无需重新进行竞品调研或原型制作。` |
| 完整产品方案 | `面向企业里程碑管理场景，完成需求分析、竞品比较、产品设计、PRD 及可点击原型。采用虚拟数据。` |

### 核心产物

位于 `deliverables/pm/`。

- `brief.md`、`task-plan.json` 为入口与计划，必要时提出可决策的澄清问题。
- `competition.md` 为竞品比较，附证据、来源、日期和局限（按需）。
- `product-design.md` 为流程、规则、状态、权限、字段、风险与验收追踪（按需）。
- `prd.md` 为可交付的产品需求文档及 R/AC 追踪（按需）。
- `prototype.html`、`prototype-notes.md` 为自包含交互原型及说明（按需）。在运行详情的产物列表可以交互预览，也可以下载 HTML 本地打开。自动结构检查与实际浏览器验收分别记录。
- `product-handoff.md` 为独立评审结果、产物清单、关键决策与研发/测试交接。

## 三、测试 LOOP

```mermaid
flowchart LR
  A[需求与质量风险理解] --> B{是否测试设计}
  B -->|是| C[测试用例与覆盖设计]
  B -->|否| D{是否真实执行}
  C --> D
  D -->|是| E[真实执行与缺陷复现]
  D -->|否| F{授权提交且有确认缺陷}
  E --> F
  F -->|是| G[人工确认]
  G --> H[查重、缺陷登记与回执]
  F -->|否| I[独立质量评估与报告]
  H --> I
  I -. 返工 .-> A
```

### 使用场景

| 场景 | 示例输入 |
| --- | --- |
| 单独测试设计 | `根据附件 PRD 设计登录权限、状态和并发场景的测试用例。只需要设计和覆盖评估，不执行。` |
| 回归或复现 | `在当前测试分支对附件中的 TC-001 至 TC-010 做真实回归，按原用例执行，记录失败证据，不提交缺陷。` |
| 全流程执行并登记 | `设计并执行订单取消功能测试。已授权对实际确认的缺陷登记到当前 LoopForge 项目，先提供提交清单并等待确认。` |
| 缺陷复验 | `复验 BUG-123 的失败场景及相关回归，保留实际版本、执行记录与复验结论，不重复建单。` |

### 核心产物

位于 `deliverables/qa/`。

- `brief.md`、`task-plan.json` 为测试目标、风险、环境与阶段计划。
- `test-plan.md` 为测试用例、优先级、覆盖矩阵和退出条件（按需）。
- `test-execution.md`、`test-results.json` 为真实验证记录及机器可读测试、缺陷清单（按需）。
- `defect-receipts.md` 为登记回执，包括实际创建、复用或失败的 ID（仅在批准后执行）。采用稳定缺陷 ID，查询确认已存在记录，重复运行避免重复建单。
- `test-report.md` 为覆盖、通过/失败/受阻/未执行的统计、缺陷与质量结论。流程正常交付报告可以同时得出产品测试失败的结论。

测试设计/执行分离，手工测试或命令行缺工具时记录真实受阻原因。提交缺陷需要明确授权，审批协议只处理可确认的失败证据。缺陷登记角色默认写当前项目的 LoopForge 本地 Issue（`kind=issue`，`sopMode=none`），不绑定/启动其他 LOOP。已有外部跟踪器的团队可在项目副本为这一个角色配置相应 MCP，并按实际接口调整提示词和幂等策略。

## 四、开发 LOOP

```mermaid
flowchart LR
  A[需求与代码现状分析] --> B[按需方案和任务拆分]
  B --> C[按需开发实现与修复]
  C --> D[按需单测、构建、自测]
  D --> E[按需代码与安全扫描]
  E --> F[独立评审]
  D -. 实现问题返工 .-> C
  E -. 实现问题返工 .-> C
  F -. 实现问题返工 .-> C
  F --> Q{按计划选择交付方式}
  Q -->|需要 PR/MR| G[人工审批]
  Q -->|需本地交付| H[归档补丁]
  Q -->|分析/审计| I[按需 CI/CD 检查]
  G --> J[提交、推送与 PR/MR 事实门禁]
  G -. 驳回 .-> C
  J --> I
  H --> I
  I --> K[交付汇总]
```

所有方向均可独立请求。实现或修复一旦选中，必须执行相关测试、代码与安全检查并通过独立评审；选择 PR/MR 交付时还需人工审批。这些是实现交付的质量约束。设计、独立测试、审计、CI 调查等任务可以走更短路径。

### 使用场景

| 场景 | 示例输入 |
| --- | --- |
| 仅技术设计与拆分 | `分析审计日志需求，设计接口、存储和权限方案并拆分任务。不修改源代码。` |
| 小改动/修复 | `修复已复现的分页重复问题，按现有规范实现，补单测、执行验证并做代码/安全检查。通过人工确认后提交当前仓库的草稿 PR。` |
| 完整研发交付 | `实现需求 R-001 到 R-004，完成技术方案、任务拆分、编码、单测、自测、代码与安全扫描、独立评审、PR 和 PR CI 核验。` |
| 仅扫描 | `审计当前版本的权限、注入风险和依赖问题，运行可用静态检查，提供问题定位与修复建议，不改源码。` |
| CI/CD 调查 | `检查指定 PR 的失败 CI，提供对应 SHA、失败日志与修复方案，本次只做分析。` |
| 本地补丁 | `实现修复并完成测试和扫描，交付补丁文件。不要推送或创建 PR。` |

### 核心产物

位于 `deliverables/dev/`。

- `brief.md`、`task-plan.json` 为需求和仓库约束、可选阶段与验收追踪。
- `technical-design.md`、`tasks.md` 为技术设计和可执行任务列表（按需）。
- `implementation.md` 与工作区真实源代码为实现结果（按需）。
- `verification.md`、`verification.json` 记录测试、构建、自测真实命令、状态及证据（按需）。
- `scan-report.md`、`scan.json` 记录代码/安全检查方式、真实发现和修复建议（按需）。
- `review.md`、`review.json` 为独立评审及交付就绪状态。
- `mr-body.md` 为 PR/MR 回执，包含真实提交 SHA、分支、链接及状态（按需）。
- `patch-bundle.zip.b64` 为本地补丁交付，包含各仓库补丁与基准提交清单（仅选择本地补丁时）。补丁使用 LoopForge 冻结的 `agentflow-baseline`，缺失时使用目标分支远端跟踪引用，覆盖工作区内未提交及已经形成的本地提交。该文件采用纯文本 Base64，以便通过当前平台的文本产物归档保持 ZIP 字节完整。解码、解压后可在相同基准提交的每个目标仓库执行 `git apply --check <patch>`，检查通过后执行 `git apply <patch>`。解码示例：

  ```bash
  python3 -c 'import base64,pathlib; pathlib.Path("patch-bundle.zip").write_bytes(base64.b64decode(pathlib.Path("patch-bundle.zip.b64").read_bytes()))'
  ```

- `ci-report.md` 为指定 SHA 的 CI/CD 检查、发布准备与风险（按需）。
- `delivery-summary.md` 为最终交接及真实交付状态。

研发修改优先使用独立 Run 的工作分支。保持仓库原有工程规范，使用项目已有测试与扫描工具。默认不合并 PR/MR、不部署生产；CI/CD 阶段可检查流水线、分析失败、核验制品和准备发布/回滚计划，已授权的非生产 dry-run 按项目能力执行。自动 PR/MR 核验能力随托管平台而异，必要时通过平台人工确认入口核验原始回执。

## 五、安装与运行

适用于当前包含 `generic_templates`、条件路由、角色继承执行器和产物传输支持的 LoopForge 平台版本，建议采用与本仓库源码相同的版本。使用已经按官方部署流程初始化的数据库和 `generic-docker` 沙箱。对 Go、Java、移动端等项目，复制模板后应按其实际工具链选用合适的项目沙箱。新版本 Runner 应支持产物传输和归档。

### 安装通用模板

由 LoopForge 管理员执行。官方 Compose 安装可以在 LoopForge 仓库根目录使用以下命令。数据库用户/库名与 [部署指南](../../docs/deployment.md) 的默认配置一致。

```bash
for file in examples/loops/*.sql; do
  docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge loopforge' < "$file" || break
done
```

三份 SQL 都可以单独导入，也可重复执行。`INSERT IGNORE` 保留同 ID 的既有定义。已自定义数据库名称、账号或部署方式的管理员使用相应 MySQL 客户端连接现有平台库并执行文件。不需要修改后端代码或运行数据库迁移。仅安装模板目录行，不立即启动任务。

查询安装结果：

```sql
SELECT id, name, JSON_LENGTH(payload, '$.Workflow.nodes') AS nodes
FROM generic_templates
WHERE id IN ('community-pm-delivery-v1', 'community-qa-delivery-v1', 'community-dev-delivery-v1');
```

预期节点数是 10、9、18。

### 使用模板

1. 刷新 LoopForge，进入「流程模板」的「通用模板」，搜索相应模板名称。
2. 复制到目标项目。在项目副本检查角色、执行器、模型、沙箱，对需要外部能力的角色按需配置 MCP、Skills、知识库或仓库访问。项目复制会携带角色和规则，无需逐一新建。如果使用 DeepSeek Harness 等要求显式模型的 CLI，而运行日志提示“需要指定模型”，在项目角色中明确选择该 CLI 和已配置的具体模型，再重新运行。发布项目里的 LOOP。
3. 创建/选择需求或直接启动 LOOP，在本次输入中写清目标、材料链接或附件、需交付物、需要或跳过的阶段、已有文档/用例、执行环境以及是否允许登记缺陷或创建 PR。产品和测试设计场景可不绑定仓库；开发实现必须绑定可写仓库，建议用独立 Run。当前脚本输入路径针对这三条独立运行的 LOOP，作为其他 LOOP 的嵌套子流程使用时需适配子 Run 的输入路径。
4. 当状态为等待人工时查看节点产物和 `actionRequired`。若缺需求/环境信息，使用「补充信息并重试」让节点重新生成和核验产物。确认已经完成的工作时再批准，发现实现问题则退回指定上游返工。返工预算耗尽后由人判断继续方式。
5. 在运行详情查看路由、节点状态与真实交付产物，下载或预览。将产品交接文件作为研发和测试需求的附件，可在三类 LOOP 之间按需传递。

### 推荐首轮验收

- 产品输入一个明确的仅 PRD 任务。期望竞品、设计及原型节点自动跳过，最终有 `prd.md` 和 `product-handoff.md`。再试含交互原型的请求。
- 测试输入一个仅设计任务。期望没有真实测试或缺陷写入，报告标明未执行。再试含可复现缺陷的隔离测试，检查审批和去重回执。
- 开发先选只有技术设计的请求，再绑定测试仓库做小改动，用真实项目命令验证。分别试本地补丁、审批后的 PR/MR。人为引入测试或扫描失败检查阻断和返工，然后验证 CI 结果与实际 SHA 对应。

## 六、本次验证范围

本机真实运行、发现的问题及修复证据见 [端到端验收记录](local-e2e-report.md)。

- 在独立临时 MySQL 9.3 实例实际导入三份 SQL，每份重复导入一次。数据库保留三条模板记录，JSON 全部有效，节点数为 10、9、18，角色数为 6、5、9。
- 三份 SQL 的 JSON 内容均通过 Go `domain` 实际类型反序列化，以及 DAG、返工目标、节点指标分类、执行机器绑定、人工审批、知识引用和角色门禁校验。
- 使用平台路由规则模拟流程并实际执行内置 Python 路由脚本，共覆盖产品 16、测试 12、开发 24 种有效路径；对 42 个违反阶段依赖的计划验证拒绝，并测试严重缺陷、失败测试和独立评审不通过的交付阻断。
- 在临时 Git 仓库执行补丁归档脚本，验证已有文件修改、未跟踪文本/二进制文件的 ZIP/Base64 往返及 `git apply --check`。内嵌 Python、Shell 通过语法检查。任务计划、HTML、测试记录、扫描记录和评审 JSON 门禁均用正反例执行验证，另在本地裸 Git 仓库验证推送门禁能区分未推送、已推送、未提交改动。
- 完整 Engine 测试在本机因外部 Go 模块依赖缺失未能运行。真实模型凭据、Docker Runner、远端仓库和流水线仍需按上述验收场景验证。本次未安装到实际业务数据库或执行真实缺陷登记、推送、部署操作。
