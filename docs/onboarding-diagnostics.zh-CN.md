# 平台架构上手与排障记录模板

在与部署版本匹配的源码中打开本页。每套环境填一次「架构上手」，每次故障复制一份「排障记录」到团队文档。只记录脱敏摘要，不粘贴凭据、内网地址、环境变量、完整日志或数据库原文。

## 架构上手

先看[目录分工](architecture.md)和[部署指南](deployment.md)，再从「运行记录」选一条已有的 LOOP，对照[运行 API](api/orchestration.md)跟读。`kind=workspace` 是[对话工作区](conversation-workspaces.md)，没有 LOOP 节点，不能拿它判断调度是否正常。

- 平台版本 / 源码提交：____；系统与 CPU 架构：____；联网或离线：____
- API 与 Worker 合并或分开部署：____；MySQL 版本 / 已核对的迁移：____
- 示例 LOOP / 运行代号：____；执行位置（平台或 Runner）及版本：____；沙箱驱动：____

| 跟读顺序 | 源码入口与要核对的问题 | 本环境的答案 |
| --- | --- | --- |
| 1. 服务启动 | [平台入口](../cmd/agentflow/main.go)装配数据存储、引擎和 HTTP 服务。谁接收请求，谁执行任务？参见 [Worker 与 Runner](deployment.md#workers-and-runners)。 | ____ |
| 2. 创建运行 | 以直接启动为例，`POST /api/runs` 经 [runsHandlers.runs](../internal/httpapi/runs.go) 进入 [StartWithRepositories](../internal/engine/run_start.go)。本次运行冻结了哪些流程、仓库和分支？ | ____ |
| 3. 调度节点 | [prepareRunAdmission](../internal/repo/run_admission.go) 检查并发名额。取得执行权后，[execute 和 executeNode](../internal/engine/node_execute.go) 推进就绪节点。哪一步在等上游或人工确认？ | ____ |
| 4. 准备沙箱 | [acquireRunEnvironment](../internal/engine/run_environment.go) 获取或复用环境，[AcquireRunIn](../internal/runtime/sandbox_manager.go) 按驱动创建沙箱。远程 Agent 节点另看 [dispatchRunnerTask](../internal/engine/runner_dispatch.go) 和 Runner 的 [executeTask](../internal/runner/daemon.go)。实际在哪台机器执行？ | ____ |
| 5. 绑定 Git 凭据 | 普通 LOOP 的 [resolveRunCredentials](../internal/engine/run_environment.go) 按责任人解析凭据；远程任务在 [runnerTaskClaim](../internal/httpapi/runners.go) 领取时取得执行端支持的凭据。[prepareRunGitBinding](../internal/runtime/run_git_credentials.go) 为需要 HTTP(S) 凭据的命令建立临时中转。使用哪种协议和身份？ | ____ |
| 6. 核对交付 | 启用 MR 门禁时，[verifyRunMRs](../internal/engine/gate_mr.go) 通过 [FindBranchMRsInto](../internal/tracker/merge_mr.go) 核对源分支、目标分支和推送提交。关联需求的顶层 LOOP（非进化回放）成功后，[finishAtReason](../internal/engine/node_outcome.go) 调用 [MarkIssueDeliveredFromSOPMRs](../internal/repo/delivery.go) 回写交付信息。哪份产物或 PR/MR 可证明交付？ | ____ |

## 排障记录

- 时间窗口（含时区）：____；版本及最近变更：____；影响范围：____
- 操作 / 预期 / 实际：____；可对照的成功样本：____
- LOOP：`runId` / `nodeId` / `attempt`：____；远程 `taskId`（如有）：____
- 对话：`sessionId` / `generationId`：____；工作区运行 ID（如有）：____

### 按顺序找出最后成功的一步

1. **检查服务。** `GET /api/health?ready=1` 返回 `200` 说明 API 能连到数据库；`503` 先查数据库连接。就绪检查不覆盖 Worker、Runner 或镜像。离线部署还要核对[镜像与目标架构](deployment.md#offline-installation-and-private-registries)、所需 CLI 和依赖是否已在执行端准备好。
2. **按入口查现场。** 使用有权访问该项目或会话的账号，替换路径里的占位符。先看出错的那次尝试，避免把重试结果当成原始原因。
   - **LOOP**：在「运行记录」打开详情，或读 `GET /api/runs/{runId}` 的 `status`、`nodes` 和 `events`。`queued` 先查执行池名额；`waiting` 先查暂停和待确认节点。详情最多带最近 80 条事件；按节点另查 `GET /api/runs/{runId}/logs?nodeId={nodeId}&limit=50` 和 `GET /api/runs/{runId}/telemetry?nodeId={nodeId}&limit=50`。需要更早的记录时，用各自响应的 `nextBefore` 作为下一次的 `before`。
   - **对话**：打开该轮「诊断信息」或「查看详情」，也可读 `GET /api/assistant/sessions/{sessionId}/generations/{generationId}/diagnostics`。按 `timeline` 对照 `attempts` 中的 `phase` 和 `firstError`（如有）。用 `diagnostic={generationId}`、`instance={environment.instanceId}` 在对应平台实例查同一时间段。
3. **定位执行端。** `node.started` 早于沙箱准备，不能证明 CLI 已启动。远程任务的 `runner.dispatch` 遥测消息里有 `task=`，它表示已入队，还要确认 Runner 是否领取。对照「执行机器」的在线状态、CLI 和并发限制。若只看到 `agent.progress.quiet`，先查[最近的执行阶段](deployment.md#diagnosing-a-quiet-loop-agent)，这条提示本身不代表失败。
4. **按症状核对。** 找到最早缺失或失败的步骤后，再查相应的源码和日志：

| 现象 | 只读核对 |
| --- | --- |
| 对话仍在回复，但文件操作没有发生 | 时间线出现 [cli.workspace_fallback](../internal/httpapi/assistant.go) 表示工作区启动失败后回到了平台模式。若有工作区运行 ID，查 `GET /api/runs/{runId}/workspace/preparation` 的 `status`、`steps` 和 `error`，再对照当时的镜像、挂载和仓库准备日志。当前状态不一定保留上次失败。 |
| Git 推送提示缺少凭据，却看不到凭据请求 | 先确认远端是 HTTP(S) 还是 SSH。HTTP(S) 依次核对责任人、凭据匹配的主机和端口、命令是否声明 `BindGit`。[凭据查询](../internal/repo/git_http_credentials.go)失败或没有可用令牌都可能得到空快照；此时不启动中转，[绑定逻辑](../internal/runtime/command_binding.go)缺少网关或主机时也会直接返回。没有请求不能证明远端拒绝了凭据。 |
| 工作分支已推送，MR 门禁仍未通过 | 对照 `gate.mr.failed` 所在节点的错误和各可写仓库的远端工作分支最新提交、目标分支及 PR/MR 状态。区分「托管平台查询失败」和「已查到，但未包含本轮提交」。 |

### 按需补充只读证据

只在对应主机上选用与部署方式匹配的命令，按故障时间调整窗口。API 与 Worker 分开时，两边的服务日志都要看。

```sh
# 官方 Compose 安装，在部署目录执行
docker compose --profile platform logs --since 15m --tail 200 platform
# 用安装脚本接入的 Runner：Linux 用户级 systemd
journalctl --user -u agentflow-runner --since '15 minutes ago' -n 200 --no-pager
# macOS launchd 或后台运行
tail -n 200 ~/.agentflow-runner/runner.log
```

界面信息不足时，可用只读 MySQL 账号按[表结构](../internal/repo/models.go)核对。将 `RUN_ID` 替换为同一次运行的 ID；只在有远程任务时用 `task=` 的值替换 `TASK_ID`。

```sql
SELECT kind, status, admission_state, pause_requested, lease_until, updated_at
FROM runs WHERE id = 'RUN_ID';

SELECT node_id, status, attempt FROM run_nodes
WHERE run_id = 'RUN_ID' ORDER BY node_id LIMIT 50;

SELECT seq, ts, node_id, type FROM run_events
WHERE run_id = 'RUN_ID' ORDER BY seq DESC LIMIT 30;

SELECT status, attempt, lease_until, updated_at
FROM runner_tasks WHERE id = 'TASK_ID';
```

### 回填结论

- 最后成功的步骤及证据：____；首个异常、时间和证据来源：____
- 已排除：____；已确认的原因：____；仍未知及下一项核对：____
- 处理方式 / 复验条件与结果：____；下次可直接复用的检查项：____
