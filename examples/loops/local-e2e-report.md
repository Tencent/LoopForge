# 本机 LoopForge 三岗位端到端验收记录

- 验收日期：2026-12-22
- 实例：本机 LoopForge v0.4.6（Docker Compose），项目 `loop`（Loop验证项目）
- 执行器：DeepSeek Harness，实际模型 `deepseek-v4-1-flash-economy`，官方 Docker 沙箱
- 数据范围：隔离库存预留功能的合成需求与 Python 测试仓库。该仓库真实包含输入校验缺陷，不涉及用户业务代码或外部托管平台。

## 验收结论

**三条 LOOP 均已在本机实例端到端跑通（succeeded）**，按需分支、产物契约、质量门禁、人工审批、定向返工、缺陷登记与本地补丁交付全部经过真实运行验证。过程中发现的 6 类问题（执行器继承、角色边界、产物新鲜度、humanContext 累积、补丁基线遗漏、平台 MCP 凭据缺口）均已修复并复验，修订已同步回三个 SQL 安装文件与三个平台通用模板。

| 岗位 | 通用模板 ID | 项目副本 | 最终运行 ID | 结果 |
| --- | --- | --- | --- | --- |
| 产品 | community-pm-delivery-v1 | live-test-pm-1222 | run-1797923226385257584 | succeeded |
| 测试 | community-qa-delivery-v1 | live-test-qa-1222 | run-1797923298562908299 | succeeded |
| 开发 | community-dev-delivery-v1 | live-test-dev-1222（v2） | run-1797924316585810506 | succeeded |
| 开发 v1（对照） | 同上 | 同上（v1） | run-1797923298604079715 | cancelled（保留空补丁失败证据） |
| 补丁归档回归 | 临时三节点 LOOP | live-test-dev-patch-regression-1222 | run-1797924355326448385 | succeeded |

三个通用模板导入校验通过（分别 10、9、18 节点）；终态核对确认模板与 SQL 文件的 20 个角色提示词、开发模板两处修复脚本完全一致。

## 各 LOOP 最终产物与门禁证据

### 产品（PM-01：电商库存预留，仅 PRD + 原型）

- 按需路由：`choose-research=false`、`choose-design=false` 真实跳过竞品分析与独立方案文档；PRD、原型按需执行。
- 有效产物：`brief.md`、`task-plan.json`、`prd.md`（32,144 bytes / 383 行，R→AC 追踪完整）、自包含 `prototype.html`（102,380 bytes，Agent 用 Playwright 做了真实浏览器自测）、`prototype-notes.md`、独立评审 `product-handoff.md`。
- 独立评审结论 **pass（可交接）**，并如实列明未验证的后端并发/事务/鉴权项，未夸大为 P0 验收通过。
- PRD 节点第 2 次执行成功（第 1 次被操作员暂停补充节点边界上下文后恢复）。

### 测试（QA-01：对隔离仓库基线做真实测试）

- 按需路由：design/execute/submit 全部按需启用；入口经 4 次尝试成功（含 1 次 CLI 自动重试、1 次产物新鲜度门禁真实拦截）。
- 真实执行 22 条用例（设计基线 20 + 返工新增 2 条边界）：**11 passed / 11 failed / 0 blocked**，6 个 confirmed 缺陷（critical 1、high 4、medium 1）。
- 返工证据：审批节点以覆盖缺口为由驳回至 `execute`（`reworkCount=1`），旧产物被平台标记 `stale=true`，新增 TC-021/TC-022 真实复现「已存在 request_id 重放非法数量绕过校验」，形成第 6 类缺陷后重新审批通过。
- 缺陷登记：submit 节点先 `issues_list` 三路查重（关键词/稳定 key/全项目），确认无重复后 **真实创建 6 条 Issue**（`qa-` + SHA256 稳定 ID，标题含【隔离实测】，priority 映射正确，`automationState=ignored` 未派发 LOOP），回执逐项记录真实 Issue ID，与平台 API 查询结果完全一致。
- 独立质量报告 `test-report.md`（35,318 bytes）：结论「不通过、拒绝放行」——被测基线确实含缺陷，报告未因流程成功而美化质量结论。

### 开发（DEV-02：修复 reserve 入参校验，仅本地补丁）

- 按需路由：小改动真实跳过独立技术设计；不推送、不创建 PR、不走 CI 的分支选择生效。
- 实现：`inventory.py` +5、`test_inventory.py` +41（bool 先于 int 判断，正确拒绝布尔子类）；独立验证节点真实通过 15 项单测 + 50 项边界自测（exit 0），并在基线复现 9 项输入缺陷。
- 补丁包核验：manifest `applyAtCommit=fbcff9c2…`（平台冻结基线）≠ `testedCommit=dd21151c…`（工作分支本地提交），3,324 bytes 补丁覆盖全部 2 文件 +46/-0；汇总节点在仓库内真实复跑 7 项单测 OK 后才判定可交付。
- 独立回归 Run（run-1797924355326448385）：构造本地提交 + 未跟踪二进制 → 归档 → 从冻结基准实际应用并校验内容，三节点全部成功。
- v1 对照 Run 的空补丁（`applyAtCommit=HEAD`、`patch=null`）被其独立汇总 Agent 真实识别并提交失败终态，证明汇总门禁不是摆设。

## 已发现的运行问题及处理

1. 首轮产品运行 `run-1797923190666018221` 在 intake 失败，错误为 DeepSeek Harness 需要指定模型。账户实际已持久化的默认值只有 `executor=dsh`，没有具体 model。项目内三个 LOOP 的 20 个独立角色均已显式绑定现有模型 `deepseek-v4-1-flash-economy`，产品新 Run 启动成功。模板仍可在其他环境采用继承执行器，只需保证负责人配置具体模型或在角色中显式绑定。
2. 实测发现入口 Agent 有提前执行下游测试、重复探索运行时目录的倾向。修订三个 SQL 文件的角色提示词，明确当前节点职责和产物边界，禁止提前执行下游工作、反复扫描私有目录或读取凭据。已更新三个独立项目副本中的 20 个角色，并经授权同时同步三个通用模板角色。
3. 实测仓库使用只读本地 Git HTTP 服务，专门验证克隆、实际测试、源码修改与本地补丁交付。仓库基准提交 `fbcff9c2b36eb574e7aa003a5663309024225f81`。
4. 开发实现节点等待下游评审导致停滞，通过暂停并补充继续上下文恢复。实现节点第 2 次执行成功，进入真实验证阶段。进一步收紧测试副本角色提示词，禁止等待下游角色并控制单功能文档篇幅。
5. QA 第 1 次入口因 CLI `exit status 1` 触发自动重试。第 3 次入口的 `task-plan.json` 沿用了前次文件，平台真实产物新鲜度门禁拒绝该次执行；已通过 `/retry` 明确要求原子覆盖本节点所有必需文件并重新验证。安装文件提示词相应增加同内容也需重写的约束。
6. QA 入口第 4 次执行成功，真实路由进入测试设计。研发独立验证真实通过 15 项单测、50 项边界自测（`verification-data` 记录了退出码为 0），基线复现 9 项输入缺陷。
7. 研发补丁归档发现原实现使用 `git diff HEAD`，而真实 Agent 已形成中间本地提交，可能漏掉完整改动。改为读取平台记录的 `agentflow-baseline`（缺失时使用目标分支远端跟踪引用），并从此基准校验、归档完整差异。原运行保留对照，研发项目副本发布 v2 并启动完整复测 `run-1797924316585810506`。另创建独立真实 Git 回归 LOOP，Run `run-1797924355326448385` 三节点全部成功，包括模拟本地提交、未跟踪二进制、生成补丁后从冻结基准实际应用校验。
8. QA 暂停恢复时的入口操作说明会累积到全 Run 的 `humanContext`，实际 execute 节点一度误把历史的“只入口、不执行”当成当前指令。最新角色提示词明确指定节点的历史操作指示仅适用于那个节点，全流程业务事实与验收修订继续继承；已给执行阶段补充针对当前节点的上下文。
9. 原研发 v1 Run 的实际 `patch-bundle` 已成功生成，但打开 ZIP 后 manifest 显示 `applyAtCommit=ec5417d3...`（当前 HEAD）且 `patch=null`，直接证实本地已提交修改被遗漏。研发项目 v2 和独立回归均已使用冻结基准修复脚本。
10. QA 首轮真实执行 20 条用例，11 通过、9 失败，共 5 类确认缺陷（负数、零、布尔、浮点数量、空 request_id）。缺陷提交节点进入真实审批，未提前登记。对遗漏的“已存在 request_id 重放非法数量 0/True”两项边界提出有证据的审批驳回，目标 `execute`，接口成功且该节点 `reworkCount=1`，后续审批需重新进行。
11. 已经用户明确授权，通过平台 API 同步三个通用模板的最新角色提示词并核对；研发通用模板的两处修复脚本已保存发布为 v2。
12. QA 返工后第 3 次 execute 成功，原第 2 次 execute 产物标记 `stale=true`，新产物有效，`reworkCount=1`。22 条用例中 11 通过、11 失败，两条新增同 ID 重放非法数量用例均真实复现未抛 ValueError，新增第 6 类确认缺陷。第二次人工审批已通过，进入本项目本地缺陷登记。
13. 原研发 v1 最终汇总实际识别补丁空包与真实源码差异矛盾，提交了失败终态。为避免重复消耗，其第 2 次失败重试已终止，原 Run 保持取消状态并保留失败原因及产物。
14. **平台 MCP 凭据缺口（官方 Compose 部署问题）**：QA submit 节点首次执行时，`agentflow-platform` 绑定无 Authorization 头，`/mcp` 返回 401。根因：compose 固定 `AGENTFLOW_AUTH_REQUIRED=true`，引擎只从 `AGENTFLOW_PLATFORM_MCP_TOKEN` 读平台 MCP 凭据（`internal/config/endpoints.go`），但 `compose.yaml` 只接线了 tracker 用的 `AGENTFLOW_MCP_TOKEN`，从未接线前者。Agent 行为正确：拒绝伪造回执，保留 6 项稳定 ID 草稿并提交 human 终态。修复：`compose.yaml` 补 `AGENTFLOW_PLATFORM_MCP_TOKEN` 变量接线，`.env.example` 与 `docs/deployment.md` 同步说明（含 token 以归属账号身份被所有开启 PlatformMCP 角色使用的权限提示）；实测用已授权的临时访问密钥注入并重建 platform 容器后，`/retry` 恢复 submit，第 2 次执行真实创建 6 条 Issue，QA 全链路收口。

## 清理与遗留

- 临时访问密钥已从平台撤销；`.env` 中的临时 `AGENTFLOW_PLATFORM_MCP_TOKEN` 已移除，platform 容器已还原重建。还原后未配置该变量的部署里，开启 PlatformMCP 的角色仍会遇到 401——这是预期行为，按部署文档配置正式 token 即可。
- 隔离 fixture Git 服务已停止，临时仓库目录已清理。LoopForge 内的测试仓库绑定 `loopforge-acceptance-inventory` 保留供检查，但其后端 fixture 已移除，再次运行需重建仓库（补丁与全部证据已归档在 Run 产物中）。
- 保留供检查：三个项目副本 LOOP、三个通用模板（最新修订）、5 个 Run 及其产物、6 条【隔离实测】缺陷（项目 loop）。不需要时可在平台内删除。
- QA 的 6 条缺陷针对仓库基线，开发 LOOP 的修复仅以本地补丁归档、未合入基线，因此缺陷保持 open 是正确状态；合入补丁后应全量回归 22 条用例再闭环。

## 验证边界

- 完整 Engine Go 测试因本机缺少外部 Go 模块依赖未能运行；模板结构、分支路径与门禁逻辑用独立校验脚本验证（52 条有效路径、42 条非法计划拦截）。
- 实测覆盖 DeepSeek Harness + 官方 Docker 沙箱 + 平台端执行；其他 CLI（CodeBuddy/Codex/Claude Code）与个人执行机器（Runner）路径未在本轮覆盖。
- PR/MR 推送与 CI/CD 分支按场景要求未触发，其脚本逻辑仅经静态校验与路径模拟。