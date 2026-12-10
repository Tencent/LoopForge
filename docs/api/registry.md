# 能力注册表 API

认证和通用状态码见 [README](README.md)。本页所有 `GET` 列表均返回完整 JSON 数组，不分页；所有 `PUT` 都是按 `id` 保存/覆盖。

## 初始化快照

### `GET /api/bootstrap`

返回 Studio 初始化所需的聚合对象，`200`：

```json
{
  "projects":[],
  "repositories":[],
  "agents":[],
  "rules":[],
  "skills":[],
  "mcpServers":[],
  "executors":[],
  "sandboxes":[],
  "workflows":[],
  "syncConfig":{},
  "scheduleJobs":[],
  "schedulerEnabled":true,
  "storage":{"driver":"mysql","database":true,"note":"..."}
}
```

项目和仓库敏感 token 已脱敏。这里的 Agent 是目录摘要：省略 prompt、interventions、artifactOutputs、verification 等大字段，只保留标识、描述摘要、执行器/模型、规则/Skill/MCP 引用和简化 loop；获取完整定义请调用 Agent 详情。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" "$AGENTFLOW_URL/api/bootstrap"
```

## Agent

`AgentDefinition` 核心字段包括：

```json
{
  "id":"agent-dev",
  "name":"研发 Agent",
  "version":1,
  "description":"实现研发任务",
  "prompt":"读任务输入 {{input}} 和相关源码，做最小且完整的修改……",
  "rules":["rule-secure"],
  "skills":["skill-go"],
  "mcpServers":["gongfeng"],
  "executorId":"codebuddy",
  "model":"model-name",
  "loop":{"enabled":true,"maxIterations":3,"exitCondition":"all_gates_pass","onExhausted":"human"},
  "interventions":[],
  "artifactOutputs":[],
  "verification":[]
}
```

### `GET /api/agents`

返回完整 `AgentDefinition[]`，`200`。传入 `projectId` 时仅返回该项目角色及其他项目明确共享的角色；无归属的历史角色不会作为全局角色返回。

### `PUT /api/agents`

`id`、`name`、`projectId` 必填（更新已有角色时可沿用其现有 `projectId`），`version` 为 `0` 时改为 `1`。成功 `200` 返回保存后的 Agent；存储/版本错误 `400`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X PUT \
  -H 'Content-Type: application/json' \
  -d '{"id":"agent-dev","name":"研发 Agent","projectId":"platform","version":1,"rules":[],"skills":[],"mcpServers":[],"loop":{"enabled":false},"verification":[]}' \
  "$AGENTFLOW_URL/api/agents"
```

### `GET /api/agents/{id}`

返回完整 Agent，`200`；不存在 `404`。

### `GET /api/agents/{id}/revisions`

返回该 Agent 的 `DefinitionRevision[]`，`200`；Agent 不存在 `404`。revision 含 `id`、`kind`、`entityId`、`version`、`revision`、`name`、`summary`、`payload`、`createdAt`。

### `GET /api/agents/{id}/revisions/{revisionId}`

返回一个属于该 Agent 的历史版本；不存在或版本不属于该 Agent 时返回 `404`。

### `POST /api/agents/{id}/revisions/{revisionId}/restore`

无请求体。成功 `200` 返回恢复后的 Agent；Agent 不存在 `404`；revision 无效或恢复失败通常 `400`。

### `DELETE /api/agents/{id}`

删除角色定义。前置条件：角色未被任何流程引用且不处于共享状态，否则返回 `409` 并说明原因；成功返回 `204`；角色不存在 `404`。

## 规则与 Skill

### `GET /api/rules`

返回 `RuleDefinition[]`，字段为 `id`、`name`、`projectId`、`shared`、`description`、`content`、`priority`、`updatedAt`，`200`。可用 `projectId` 查询参数只返回指定项目资产。

### `PUT /api/rules`

`id`、`name`、`projectId` 必填。`shared=true` 后其他项目可只读使用；仍被共享角色引用时不能取消共享。成功 `200 {"ok":true}`；失败 `400/404/409`。

### `DELETE /api/rules?id={id}`

删除规则。前置条件：未共享且未被任何角色引用，否则 `409`；成功 `204`；缺少 id `400`；不存在 `404`。

### `GET /api/skills`

返回 `SkillDefinition[]`，`200`。可用 `projectId` 查询参数只返回指定项目资产。文件清单由 `fileRefs` 提供，正文通过 `GET /api/skills/:id/files/SKILL.md` 下载。

### `PUT /api/skills`

`id`、`name`、`projectId` 必填。创建时兼容旧客户端提交 `content`，服务端将其保存为 `SKILL.md` 文件。10 MiB 上限按 JSON 解码后的正文计算，其余 JSON 数据的上限为 2 MiB。更新现有技能时只保存元数据。`files` 映射会被忽略，文件上传使用 `POST /api/skills/:id/files`。

`shared=true` 后其他项目可只读使用，仍被共享角色引用时不能取消共享。成功 `200 {"ok":true}`，失败 `400/404/409`。

### `DELETE /api/skills?id={id}`

删除技能及其 `skill_files` 二进制文件。前置条件：未共享且未被任何角色引用，否则 `409`；成功 `204`；缺少 id `400`；不存在 `404`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X PUT \
  -H 'Content-Type: application/json' \
  -d '{"id":"rule-secure","name":"安全规范","content":"不得提交密钥","priority":100}' \
  "$AGENTFLOW_URL/api/rules"
```

## MCP Server

`MCPServerDefinition` 字段为 `id`、`name`、`description`、`transport`、`command`、`args`、`workingDirectory`、`installScript`、`fileRefs`、`url`、`environment`、`headers`、`authType`、`timeoutSec`、`updatedAt`。`authType=github-token` 表示运行时为 GitHub 官方 MCP 注入需求责任人的 GitHub Token，资产本身不得保存个人 Token。stdio 上传文件的内容保存在 `mcp_files`，payload 只保存 `fileRefs` 清单。

### `GET /api/mcp-servers`

返回 `MCPServerDefinition[]`，`200`。

### `PUT /api/mcp-servers`

`id` 必填。`transport=http` 时要求 `http://` 或 `https://` URL；`transport=stdio` 或空时要求 `command`；`timeoutSec` 范围为 0–600。成功 `200 {"ok":true}`，并重新加载同步配置；校验失败 `400`。

### `POST /api/mcp-servers/:id/files`

上传 stdio MCP 文件夹或 ZIP，multipart 文件字段为 `files`，文件夹相对路径通过同序 `paths` 字段传递。上传批次替换该 MCP 的完整文件树，内容存入 MySQL；单文件 1MB、总量 64MB、最多 500 个文件。ZIP 路径穿越、绝对路径和符号链接会被拒绝。

### `GET|DELETE /api/mcp-servers/:id/files/:path`

下载或删除一个上传文件。删除后同步刷新 MCP payload 的 `fileRefs`。

### `POST /api/mcp-servers/import`

批量导入。请求可为：

- 单个 MCP 对象；
- MCP 对象数组；
- `{"mcpServers": ...}` 或 `{"servers": ...}`；
- 以 server id 为 key 的对象映射。

所有条目逐项校验、保存；成功 `200`：

```json
{"imported":2,"servers":[{"id":"gongfeng","name":"工蜂","transport":"http","url":"https://..."}]}
```

无效 JSON/空列表/条目校验失败返回 `400`。同一次导入中出现重复的 `id`（忽略首尾空白、不区分大小写）也返回 `400`，整批都不保存。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X POST \
  -H 'Content-Type: application/json' \
  -d '[{"id":"docs","name":"文档 MCP","transport":"http","url":"https://mcp.example.com","timeoutSec":30}]' \
  "$AGENTFLOW_URL/api/mcp-servers/import"
```

## 项目资产包

LOOP 库右上角的「资产包」可单选或批量选择本项目的 Skill、MCP、角色和 LOOP。项目所有者、项目管理员和平台管理员可以导入导出。

### `POST /api/projects/{id}/asset-bundles/export`

请求体的 `assets` 为所选资产数组。`kind` 支持 `skill`、`mcp`、`agent`、`sop`。

```json
{"assets":[{"kind":"sop","id":"review-sop"},{"kind":"skill","id":"check-rules"}]}
```

返回 `loopforge.project-assets/v1` JSON 文件，包含当前定义、附件和同项目依赖，包括角色引用的规则、LOOP 引用的子 LOOP，以及自定义沙箱及其 Dockerfile 构建上下文。平台内置沙箱使用目标环境中的对应配置。其他项目资产和平台通用模板需要先复制到当前项目，否则返回 `400` 并指出是哪一项。LOOP 只带上本项目绑定到它的全局规则，其他项目绑定到共享 LOOP 的全局规则不会进入资产包，也不影响导出。

### `POST /api/projects/{id}/asset-bundles/preview`

请求体为整个资产包。成功时返回 `assets` 清单和 `bindings` 重配项（包含 `kind` 和 `assetId`）。预览会在事务中完整执行一次导入再回滚，导入时会失败的定义（如角色 Hook 语言、产物路径）在预览时同样返回 `400`，此请求不写入项目。附件校验 SHA‑256 和路径。包最多包含 200 项资产及依赖、64 MiB 附件和 96 MiB JSON。

### `POST /api/projects/{id}/asset-bundles/import`

请求体与预览相同。成功返回 `201`，`assets` 中包含各项的 `targetId`，`bindings` 的 `assetId` 改为导入后副本的新 ID。资产包整体导入为项目私有副本并自动重绑包内引用。LOOP 保存为草稿，有子 LOOP 时按依赖顺序重配连接和发布。每次导入创建一套新副本。

项目 MCP 的 Headers、环境变量值、URL 中的认证信息和查询参数，以及项目凭据、知识库和通知绑定需要在目标项目重配。Skill 与 MCP 附件按原始字节导出。只在受信任项目间交付经过审查的资产包，正文和可执行文件中的自带内容会随包迁移。

## 执行器

### `GET /api/executors`

返回只读的内置 CLI 目录（CodeBuddy、Codex、Claude Code，以及 OpenCode、Cursor CLI、Antigravity、Kimi Code、Pi、DeepSeek Harness、ZCode）。CLI 不允许通过 API 新增或修改；模型在 Agent 中设置，API Key/Base URL 使用需求责任人（未指定时为项目 Owner）的个人配置。

## Sandbox Profile

docker 沙箱的 Dockerfile 存在沙箱里，随沙箱一起共享，没有单独的 Dockerfile 资产。native 沙箱只有环境变量，使用实际执行它的机器（用户的执行机器、云端 Runner 或平台本机）上已安装的工具，仓库从那台机器的仓库缓存共享克隆。旧的 `/api/dockerfiles`、`/api/environments`、环境安装脚本和 `local` 类型已移除；现有部署在启动新版前需要完成 [沙箱迁移 041](../deployment.md#migrating-existing-sandboxes-to-inline-assets)。

### `GET /api/sandboxes`

返回 `SandboxProfile[]`，`200`。字段为 `id`、`name`、`driver`（`native|docker`；保存 `seatbelt` 或 `bwrap` 会归一成 `native`，运行时在 macOS 解析为 seatbelt、在 Linux 解析为 bwrap；尚未迁移的 `local` 行读出时也是 `native`）、`dockerfile`、`readOnlyRootFS`、`environment` 和可选的 `toolchain`、`cpuMillicores`、`memoryMiB`、`storageMiB`。`toolchain` 记录沙箱内的工具和版本，供 Agent 选择沙箱。`dockerfile` 为 `{content, files}`，`files` 是构建上下文文件（相对路径 → 内容）。

### `PUT /api/sandboxes`

`id` 必填，成功 `200 {"ok":true}`；校验/存储失败 `400`。`docker` 必须带非空的 `dockerfile.content`；`dockerfile` 和 `readOnlyRootFS` 只对 `docker` 生效，改成 `native` 后在保存时丢弃。`files` 的 key 必须是安全的相对路径，变量名不得含 `=`/NUL。`driver` 为 `local` 时返回 `400`。

Docker 沙箱可设置整数 `cpuMillicores`、`memoryMiB` 和 `storageMiB`。`1000` 毫核等于 1 核。
启用时 CPU 至少 `10` 毫核，内存至少 `6` MiB，存储至少 `1` MiB。
省略或传 `0` 使用执行机器的配置。两处均设置时采用较小值。
`storageMiB` 限制容器可写层，执行机器的 Docker 存储后端不支持配额时自动跳过。
Native 沙箱的这三个字段可省略或传 `0`。

### `DELETE /api/sandboxes?id={id}`

删除沙箱配置。前置条件：不是内置 `generic-docker`、未共享、且未被任何 LOOP 引用，否则 `409`；成功 `204`。

```bash
curl -u "$AGENTFLOW_USER:$AGENTFLOW_PASS" -X PUT \
  -H 'Content-Type: application/json' \
  -d '{"id":"sandbox-go","name":"Go 隔离环境","projectId":"my-project","driver":"docker","cpuMillicores":1500,"memoryMiB":2048,"storageMiB":8192,"dockerfile":{"content":"FROM golang:1.23\nWORKDIR /workspace\n"},"readOnlyRootFS":false}' \
  "$AGENTFLOW_URL/api/sandboxes"
```

`/api/sandboxes` 仅管理供 LOOP 引用的配置，不创建、查询或回收运行时沙箱；沙箱回收不是公共 API。
