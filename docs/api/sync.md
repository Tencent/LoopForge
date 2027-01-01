# 工蜂与 TAPD 同步 API

认证和通用状态码见 [README](README.md)。同步服务使用注册表中的 MCP Server 和项目/仓库配置访问外部系统。

首次导入工作项时，按工蜂 / TAPD 的状态初始化平台需求状态。已有需求再次同步（自动、手动、定时任务拉取或单条重新同步）时，保留平台状态、关闭来源与自动执行状态，只刷新外部内容和 `externalRef` 中的原始状态及同步时间。外部关闭仍通过原始状态阻止执行，但不会覆盖已有需求的平台状态；外部重新打开也不会自动重开平台需求。

TAPD 需求和任务以处理人 `owner` 作为平台责任人，缺陷以 `current_owner` 为准。多人字段只取第一个非空人员，按平台登录名或中文名匹配；匹配不到时，手动导入使用当前操作人兜底，自动同步使用项目 Owner 兜底。已有工作项保留平台责任人，仅在责任人为空时按上述规则补齐。

## 同步配置

自动同步的作用域分两层：连接配置与扫描间隔是平台级；每个项目是否参与自动同步由项目上的 `autoSyncEnabled` 决定。

`SyncConfig` 字段（平台级）：

```json
{
  "playbookSeedRev":1,
  "gongfengProjectId":"10001",
  "gongfengMcpUrl":"https://...",
  "tapdWorkspaceId":"",
  "tapdIterationId":"",
  "tapdMcpUrl":"https://...",
  "autoSyncIntervalSec":300,
  "lastSyncAt":"2026-09-02T12:00:00Z",
  "lastSyncStatus":"success",
  "lastSyncError":""
}
```

TAPD 的 workspace/iteration 和自动同步开关在各项目上（`Project.tapdWorkspaceId`、`Project.tapdIterationId`、`Project.autoSyncEnabled`）。项目可由项目 Owner 或平台管理员通过 `PUT /api/projects` 保存；省略 `autoSyncEnabled` 的旧客户端请求会保留原值。

自动同步的后台定时器按 `autoSyncIntervalSec` 运行，只拉取 `autoSyncEnabled=true` 的项目对应的仓库和 TAPD 需求池；没有任何项目开启时不执行拉取。

### `GET /api/sync/config`

返回平台级配置，`200`。受限用户（非平台管理员）返回的配置不包含全局 `lastSyncError` 详情。

### `POST|PUT /api/sync/config`

两种方法语义相同，仅平台管理员可调用。保存平台连接配置并重新配置同步服务、刷新自动同步定时器。`autoSyncIntervalSec<=0` 时设为 `300`；客户端提交的 `lastSyncAt`、`lastSyncStatus`、`lastSyncError` 会被忽略并保留服务端当前值；`tapdWorkspaceId`、`tapdIterationId` 会被清空（它们属于项目）。

成功 `200` 返回保存后的 `SyncConfig`；JSON/存储错误 `400`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X PUT \
  -H 'Content-Type: application/json' \
  -d '{"gongfengMcpUrl":"https://...","tapdMcpUrl":"https://...","autoSyncIntervalSec":300}' \
  "$AGENTFLOW_URL/api/sync/config"
```

## 手动拉取

### `POST /api/sync/now`

可选 `projectId`（查询参数或请求体）：

- 传 `projectId` 时只拉取该项目的仓库和 TAPD 需求池，需要该项目写权限（项目 Owner、非 viewer 成员或平台管理员）。
- 不传 `projectId` 时拉取所有项目，仅平台管理员可调用。

重新加载 MCP 认证配置，在后台启动 pull，并立即返回：

```json
{"status":"started","syncing":true,"projectId":"project-1"}
```

正常状态码 `200`。它是异步长任务启动接口：`200` 只表示任务已被接受并启动，不表示同步成功，也不返回任务 ID。用 `/api/sync/status?projectId=` 轮询 `syncing` 和最近日志；也可查看 `/api/sync/logs?projectId=`。无权限 `403`，指定项目不存在 `404`，已有同步正在运行时返回 `409`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X POST \
  "$AGENTFLOW_URL/api/sync/now?projectId=project-1"

curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" \
  "$AGENTFLOW_URL/api/sync/status?projectId=project-1"
```

## 状态与日志

### `GET /api/sync/status`

可选查询参数 `projectId`：传入时只返回该项目的日志，并校验项目读权限；不传时平台管理员返回全部日志，其他用户只能看到自己可读项目的日志。返回 `200`：

```json
{
  "syncing":false,
  "config":{"lastSyncStatus":"success","lastSyncAt":"..."},
  "logs":[]
}
```

`logs` 为最近同步记录，格式同下。`syncing` 仍表示全局同步锁是否占用。传入 `projectId` 时，`config` 中的 `lastSyncAt`、`lastSyncStatus`、`lastSyncError` 只反映该项目自己的最近结果；不传时，受限用户看到的 `config.lastSyncError` 为空。

### `GET /api/sync/logs`

可选查询参数 `projectId`，权限与过滤规则同 `/api/sync/status`。返回最近最多 100 条 `SyncLog[]`，按新到旧排列，不提供游标分页：

```json
[
  {
    "id":"sync-...",
    "direction":"pull",
    "source":"gongfeng",
    "action":"sync_issues",
    "status":"success",
    "count":12,
    "projectId":"project-1",
    "message":"...",
    "startedAt":"...",
    "finishedAt":"..."
  }
]
```

正常状态码 `200`。服务内部最多保留 200 条，但 API 只暴露最近 100 条。

## 将已有 Issue 推送到外部系统

### `POST /api/sync/create`

请求：

```json
{"issueId":"issue-1","target":"gongfeng"}
```

- `issueId`、`target` 必填。
- `target` 只能为 `gongfeng|tapd`。
- 已关联 Jira 的需求或已手填统计用 TAPD ID 的平台需求返回 `409`，不会创建外部单据。
- 推送工蜂时，Issue 未绑定仓库会尝试继承项目默认仓库；最终仍需有效的工蜂仓库配置。
- 调用前会重新加载 MCP 认证配置。

成功 `200` 返回带 `source` 和 `externalRef` 的已保存 Issue；字段错误/外部创建失败通常 `400`；Issue 不存在 `404`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X POST \
  -H 'Content-Type: application/json' \
  -d '{"issueId":"issue-1","target":"tapd"}' \
  "$AGENTFLOW_URL/api/sync/create"
```

新建本地 Issue 时也可以在 `POST /api/issues` 中直接传 `syncTarget`，详见 [协作与需求 API](collaboration.md)。

## 与定时任务的关系

自动同步配置控制周期性 pull；`/api/schedule-jobs` 则用于按工蜂/TAPD 来源拉取候选项并派发指定 LOOP，两者不是同一任务模型。定时任务接口见 [编排与运行 API](orchestration.md)。

同步接口没有 SSE、文件下载或分页端点。外部 MCP 认证、内部 Worker signals、OTLP、实例 lease 和沙箱回收均不属于本页公共 API。
