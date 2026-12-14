# 协作与需求 API

认证、通用状态码和基础 URL 见 [README](README.md)。本页数组接口没有分页。

## 项目

### `GET /api/projects`

返回 `Project[]`，`200`。项目含 `id`、`key`、`name`、`description`、`color`、`workflowId`、`defaultRepositoryId`、`members`、`clarification`、TAPD 配置及时间戳。Git 凭据按用户和主机保存在个人配置中，不属于项目。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" "$AGENTFLOW_URL/api/projects"
```

### `GET /api/projects/{id}`

返回一个脱敏后的 `Project`；不存在返回 `404 {"error":"project not found"}`。

### `POST|PUT /api/projects`

两种方法语义相同，默认按 `id` 新建或整体更新。提交 `createOnly: true` 时只创建。标识已存在时返回 `409` 和 `code: "project_id_conflict"`，原项目保留。请求是 `Project`，可附加清除开关。

```json
{
  "id":"platform",
  "name":"平台研发",
  "key":"PLATFORM",
  "defaultRepositoryId":"repo-platform",
  "workflowId":"wf-dev",
  "codeBuddyApiKey":"",
  "codeBuddyApiKeyClear":false,
  "codeBuddyInternetEnvironmentClear":false,
  "tapdClear":false
}
```

`id`、`name` 必填；`key` 为空时取大写 `id`。更新时敏感值留空会保留旧值，只有对应 `*Clear=true` 才清空。`defaultRepositoryId` 必须属于本项目。成功 `200` 返回脱敏后的项目；参数错误 `400`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X PUT \
  -H 'Content-Type: application/json' \
  -d '{"id":"platform","name":"平台研发"}' \
  "$AGENTFLOW_URL/api/projects"
```

## 仓库

`Repository` 主要字段为 `id`、`projectId`、`provider`、`name`、`gongfengProjectId`、`webUrl`、`cloneUrl`、`defaultBranch`、`localPath`、流水线配置和 `integrateBranch`。

### `GET /api/repositories`

返回 `Repository[]`，`200`。仓库不保存 Git 凭据。

### `GET /api/repositories/{id}`

返回一个脱敏后的 `Repository`；不存在返回 `404 {"error":"repository not found"}`。

### `POST|PUT /api/repositories`

新建或按 `id` 更新。`projectId` 必填，可用 `repoUrl` 粘贴仓库地址。平台识别 GitHub 和部署适配器；其他 HTTPS 地址使用 `https`，显式 SSH 地址使用 `ssh`，不转换传输协议。`name` 可从地址推断，`defaultBranch` 默认 `main`，`id` 为空时服务生成。凭据通过 `/api/users/{id}/git-http-credentials` 或 `/api/users/{id}/git-ssh-keys` 管理。HTTPS 使用标准 Git credential helper；SSH 密钥可克隆和推送，创建 PR/MR 仍需要托管平台的访问令牌，由 Agent 节点完成。成功 `200` 返回仓库；校验失败 `400`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X POST \
  -H 'Content-Type: application/json' \
  -d '{"projectId":"platform","name":"agentflow","gongfengProjectId":"10001","cloneUrl":"https://example/repo.git","defaultBranch":"main"}' \
  "$AGENTFLOW_URL/api/repositories"
```

可用 `workBranchNaming` 设置 SOP 自动新建工作分支的命名方式。更新时省略该字段会保留已保存的配置，新仓库缺省使用 `feature/`。

- `{"mode":"prefix","prefix":"feat/"}` 为原有分支名主体加上指定前缀。`prefix` 留空时直接使用分支名主体。
- `{"mode":"ai","executorId":"codebuddy","model":"hy4std","prompt":"用小写英文概括改动，带上需求编号"}` 使用指定的 CLI 和模型生成完整分支名。`executorId` 和 `model` 必填，`prompt` 可留空。调用使用 SOP 责任人的凭据或已授权执行机器的登录。平台能访问远端仓库时，会在遇到同名分支后按原命名要求重新生成。节点重试沿用已保存的分支名。

### `DELETE /api/repositories?id={id}`

`id` 必填。成功删除仓库，并清除引用它的项目默认仓库设置，返回 `200 {"status":"deleted"}`；缺少 `id` 或存储错误为 `400`。

## Issue

`Issue` 常用字段：

- `id`、`projectId`、`number`、`title`、`description`
- `status`：`backlog|todo|in_progress|in_review|done|blocked|cancelled`
- `priority`、`kind`（`requirement|issue`）、`assigneeType`、`assigneeId`
- `workflowId`、`repositoryId`、`repositoryIds`、`baseBranch`、`repositoryBranches`、`latestTaskId`
- `source`（`local|gongfeng|tapd`）、`externalRef`
- `clarification`：`summary`、`status`（`analyzing|in_progress|ready`；历史数据可能是 `needs_user`）、`history`、`questions`、写回字段。澄清是可选步骤，不打分、不自动开始，也不阻止派发 LOOP。
- 需求拆解字段 `parentId`、`dependsOn`、`autoDispatch`：见下方「需求拆解与依赖」。
- 交付字段 `deliveryState`、`deliveryMrUrl`、`deliveryMrState`、`deliveryMrs`、`deliveryUpdatedAt`。`deliveryMrs` 每个仓库一项（`repositoryId`、`repository`、`project`、`iid`、`url`、`state`、`targetBranch`），由 LOOP 成功时按仓库工作分支向工蜂查询 MR 得出，查不到才回退到 MR 类产物里同项目的链接；`deliveryMrUrl` 为第一项，`deliveryMrState` 为聚合状态（全部合入默认分支才是 `merged`）。

### `GET /api/issues`

先根据关联 run 刷新 task/issue 状态，再返回匹配的需求。

可选 query：`projectId`、`status`（可逗号分隔，OR）、`source`（可逗号分隔，OR）、`q`（标题支持忽略大小写、空格、标点及多关键词顺序的模糊匹配，同时支持 id / 编号 / 外部 ID）、`limit`、`offset`。

- 不传 `limit`：返回 `Issue[]`（Studio 看板沿用此形态）。
- 传入 `limit`：返回 `{items,total,offset,limit,hasMore}`。`limit` 默认按 50 理解、最大 200；`offset` 默认 0。非法 `limit`/`offset` 返回 `400`。

成功 `200`。

### `POST|PUT /api/issues`

两种方法语义相同。请求：

```json
{
  "id":"issue-local-1",
  "projectId":"platform",
  "title":"增加审计日志",
  "description":"记录配置变更",
  "kind":"requirement",
  "repositoryId":"repo-platform",
  "workflowId":"wf-dev",
  "syncTarget":"gongfeng"
}
```

`projectId`、`title` 必填且项目必须存在。`status` 默认 `backlog`，`priority` 默认 `medium`；未指定仓库时继承项目默认仓库，指定仓库必须属于项目。单仓库可通过 `baseBranch` 继续已有功能分支；留空则从配置主分支新建工作分支。

多仓库用 `repositoryBranches` 按仓库 ID 分别指定已有功能分支，例如 `{"repositoryIds":["api","web"],"repositoryBranches":{"api":"feature/api","web":"feature/web"}}`。该映射优先于 `baseBranch`；未指定或留空的仓库从各自配置的主分支新建工作分支。继续已有分支时，MR 仍以该仓库配置的主分支为目标。映射中的仓库必须已绑定，且不能直接在主分支或集成分支上开发。更新或重新导入 TAPD 时省略映射会保留仍绑定仓库的分支，显式 `{}` 清空全部选择；修改任一仓库分支会重置代码澄清会话并保留业务回答。

#### 需求拆解与依赖

- `parentId`：父需求（同项目）。父需求等待全部子需求完成，适合挂集成验收 LOOP；已取消的子需求不再阻塞父需求。
- `dependsOn`：必须先完成的同项目需求 ID 列表（去重，最多 50 个）。未完成的前置需求（含已取消）阻塞启动。
- `autoDispatch`：前置需求和子需求全部完成（`done|closed|completed`）后，平台每 30 秒检查一次并自动派发绑定的 LOOP，task 的 `triggerOrigin` 为 `dependency`。启动或失败都写入操作日志，失败只记一次。

不能把需求挂到自己或自己的子孙下面，不能依赖自己或不存在的需求，也不能形成循环等待，否则返回 `400`，例如 `依赖会形成循环等待：#2 → #4 → #2`。更新时省略这三个字段保留原值，显式 `""`、`[]`、`false` 清空。外部同步覆盖需求时保留这三个字段。定时 LOOP 跳过仍有前置未完成的需求。

新 Issue 必须绑定外部 tracker：若请求未带有效 `source/externalRef`，`syncTarget` 必须为 `gongfeng` 或 `tapd`，服务会同步创建后保存；工蜂还要求仓库。更新时多个空字段会继承原值。成功 `200` 返回 Issue；校验/同步错误通常为 `400`。

### `GET /api/issues/{issueId}`

成功 `200`：

```json
{"issue":{"id":"issue-1","title":"..."},"comments":[{"id":"comment-1","body":"..."}]}
```

Issue 不存在返回 `404`。

### `POST /api/issues/{issueId}/comments`

请求 `IssueComment`；服务覆盖 `id` 和 `issueId`，`authorType` 默认 `member`。`body` 必须非空。成功 `200 {"ok":true}`；Issue 不存在 `404`；存储错误 `400`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X POST \
  -H 'Content-Type: application/json' \
  -d '{"authorId":"u-1","body":"验收范围已确认"}' \
  "$AGENTFLOW_URL/api/issues/issue-1/comments"
```

### `GET /api/issues/{issueId}/runs`

返回该 Issue 的 run 摘要数组，按时间倒序，`200`；Issue 不存在 `404`。摘要省略 artifacts 内容、遥测、日志、事件和 workflow snapshot，并截断部分文本。

## 需求小队与群聊

`GET /api/issues/{issueId}/squad` 返回本需求的小队成员、可邀请的项目成员、可用角色、任务和最近 100 条消息。项目可读成员可查看。`canWrite` 代表当前账号有项目编辑权限，`userIds` 包含其 `actorId` 后才可发言、执行、接手和确认。没有个人身份的服务令牌不能代替成员发起执行。

- `?since=版本号` 适合轮询。无变化时仅返回 `unchanged: true`、范围、版本和当前用户权限。权限变化时重新获取完整视图。
- `hasMore` 为真时，使用 `?before=最早消息ID` 读取更早的 `messages` 和 `hasMore`。每页按时间升序排列，游标仅在本需求内有效。
- `POST /api/issues/{issueId}/squad` 提交 JSON。每次携带上次读取的 `revision` 和一个 `action`。成功返回完整视图。版本冲突返回 409，请刷新并核对后再提交。不会自动重试模型调用。
- 例子中 `agentIds` 和 `userIds` 要替换为当前项目实际成员。先提交组队，读取新版本后再提问。

```json
{"revision":0,"action":"team","agentIds":["author","reviewer"],"userIds":[12]}
```

```json
{"revision":1,"action":"ask","agentId":"author","text":"把验收标准整理成三项"}
```

| 操作 | 参数与行为 |
| --- | --- |
| `team` | `agentIds` 和 `userIds` 替换当前名单，自动包含提交者。移除有未完成任务的成员前需要先移交。 |
| `message` | `text`，可选 `taskId`。补充信息，无模型调用。 |
| `ask` | `text`、`agentId`，可选 `taskId`。使用提问人的可用模型和角色说明，带近期群聊、需求及有权访问的已确认项目记忆。无工具、无历史 CLI 会话、无 Git 检出、无运行编号，结果异步进入 `review`。当前支持 CodeBuddy、Codex 和 Claude Code。 |
| `task` | `title`、`description`、`dependsOn`，通过 `agentId` 或 `userId` 指定唯一负责人。仅能依赖同一需求下已有的任务。 |
| `start` | `taskId`。显式 Agent 任务启动单角色 LOOP，使用点击执行者的身份、项目权限、沙箱和需求仓库范围。失败的问题重试仍走无工具问答。 |
| `assign` | `taskId` 和一个新的 `agentId` 或 `userId`。 |
| `takeover` | `taskId`，可选 `text`。由本人接手，执行中的任务要先在运行详情停止。 |
| `submit` | `taskId` 和 `text`。人工负责人提交交付说明。 |
| `approve`、`reject` | `taskId` 和 `text`。退回时必须填写原因。仅已提交到 `review` 的任务可确认。 |

前置任务确认后，`blocked` 会变成 `ready` 或 `human`。Agent 任务在 `running` 时可通过 `runId` 查看日志及原流程审批。小队确认只负责依赖交接，不会关闭需求、替代原流程审批或自动发起下游执行。`failed` 可重试或接手。`done` 保留交付记录，后续任务接收已确认结果和限量的文本产物摘录。临时服务中断时，小队会从已保存的运行恢复执行状态，超时的问答需要显式重试。

## AI 多轮澄清

### `POST /api/chat-clarify`

对尚未保存的需求进行澄清。`projectId` 必填且必须存在；请求字段：

```json
{
  "projectId":"platform",
  "repositoryId":"repo-platform",
  "title":"增加审计日志",
  "description":"记录配置变更",
  "message":"需要覆盖项目配置",
  "history":[{"role":"user","content":"..."},{"role":"assistant","content":"..."}]
}
```

### `POST /api/issues/{issueId}/chat-clarify`

请求结构相同，使用已保存 Issue 作为上下文；Issue 不存在 `404`。

已保存 Issue 的澄清在**服务端后台任务**中执行：浏览器断开、关闭网页或点抽屉外都不会取消。前台仍可用 SSE 看思考过程；`GET` 同一路径（`Accept: text/event-stream`）可重新接入正在跑的任务。`POST /api/issues/{issueId}/chat-clarify/cancel` 只取消这一张单。澄清只由用户发起，导入、新建、同步都不会自动开始；服务重启时只续跑重启前正在分析的那一轮。

澄清只围绕这张工作项本身：标题和描述就是范围边界，代码里看到的相邻功能、用户回答带出的新诉求都不会被追问，只在结论的「不在本次范围」里列一句。剩余细节能按现有代码惯例假设时直接给出结论（`ready=true`），连续多轮后会主动收敛。

最长 10 分钟。响应模式：

1. 普通 JSON：不设置 SSE `Accept`。成功 `200` 返回（客户端提前断开时任务仍继续，响应可能被截断）：

   ```json
   {"result":"原始模型结果","parsed":{"summary":"...","questions":[],"ready":true},"repository":{"id":"repo-platform","analyzed":true},"issue":{}}
   ```

2. SSE：发送 `Accept: text/event-stream`。响应 `200 text/event-stream`，事件依次可能为：
   - `open`：`{"repository":{...}}`
   - `thought`：`{"kind":"thinking","text":"..."}` 或 `{"kind":"tool","tool":"Read","detail":"file.go"}`
   - `done`：包含 `result`、`parsed`、`repository`，以及已持久化的 `issue`
   - `error`：`{"error":"..."}`。注意响应头已是 `200`，流内错误不会改成 HTTP 5xx。

普通模式下字段/项目错误 `400`，执行失败 `500`，超时 `504`。仓库拉取失败会降级，并在 `repository.reason` 中说明，不一定使请求失败。

```bash
curl -N -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" \
  -H 'Accept: text/event-stream' -H 'Content-Type: application/json' \
  -d '{"projectId":"platform","title":"增加审计日志","description":"记录配置变更"}' \
  "$AGENTFLOW_URL/api/chat-clarify"
```

### `POST /api/chat-clarify/cancel`

无请求体。取消当前实例上所有正在执行的澄清请求，返回 `200 {"cancelled":true}`。它不是按用户或澄清 ID 定向取消。

## 派发、重开和任务

### `POST /api/issues/{issueId}/dispatch`

启动绑定的 LOOP。请求体可省略；可选：

```json
{"rerun":false,"workflowId":"generic-backend-delivery","clarification":"问：限流按用户还是按 IP？\n答：按用户，每分钟 10 次"}
```

`clarification` 是在对话里和用户确认的澄清结论与逐条答复（最多 16384 字节，超出返回 `400`）。需求只保存澄清结论，不保存对话里的答复，所以只有传进来的内容才会冻结进运行输入，排在已保存的澄清结论之后。这时运行的 `executionContext.clarificationInput` 为 `{"status":"included","source":"conversation"}`。

成功 `201` 返回 `Task`，含 `id`、`issueId`、`workflowId`、`runId`、`status`、`dispatchMode`、`triggerOrigin` 和冻结的 `repository`。

- 首次手动派发创建确定性的 primary task。
- 已执行过时必须显式 `rerun:true`，此时创建新 task；尚未执行却传 `rerun:true` 返回 `400`。
- 工作流按 Issue、来源/类型默认值、项目默认值依次解析；仍为空返回 `400`。
- 已运行、手动导入/新建需求澄清未通过、交付已锁定或外部工蜂 Issue 已关闭等状态返回 `409`。外部同步进来的需求不走澄清闸门，可以直接派发。
- 前置需求或子需求未完成返回 `409`，`error` 列出未完成项，例如 `前置需求未完成：#2 登录（进行中）`。
- Issue 不存在 `404`；执行被实例禁用可返回 `403`；其他引擎错误通常 `400`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X POST \
  -H 'Content-Type: application/json' -d '{"rerun":true}' \
  "$AGENTFLOW_URL/api/issues/issue-1/dispatch"
```

这是长任务的“启动”接口，只等待 run 创建，不等待 LOOP 完成。后续使用 `/api/runs/{runId}/stream` 或轮询 run。

### `POST /api/issues/{issueId}/reopen`

显式重开已交付 Issue，成功 `200` 返回更新后的 Issue。无法重开时 `409`；Issue 不存在 `404`。

### `GET /api/tasks`

刷新并返回全部 `Task[]`，`200`，无分页。Task 状态由 run 映射为 `running|completed|failed|cancelled`；关联 Issue 的阶段也会同步更新。

### `GET /api/tasks/{id}`

刷新状态后返回一个 `Task`；不存在返回 `404 {"error":"task not found"}`。
