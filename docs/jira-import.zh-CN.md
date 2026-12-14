# 从 Jira 或 GitLab 导入需求和回写修改

项目成员可以把外部工单导入 LoopForge。需要把修改同步回去时，管理员先为这个项目单独开通回写。每次提交都由编辑者核对目标和差异。

## 使用步骤

1. 打开「需求列表」，选择从 Jira 或 GitLab 导入。输入完整编号，例如 Jira 的 `APP-32` 或 GitLab 项目内的 `#32`。留空可按更新时间翻页。勾选工单后确认，每次最多 25 条。导入不会启动 LOOP。
2. 需要更新外部数据时，重新导入相同工单。平台会保留本地分工、仓库、审批、运行状态和已有的本地修改。发现冲突的工单会跳过。若预览到确认之间发生版本变化，整批取消，请重新预览。
3. 在需求详情中保存本地修改，再选择回写。核对站点、工单编号、标题和正文的新旧内容。确认后只更新有变化的字段，并重新读取外部工单做核对。没有差异时不会发起写请求。
4. 两边分别修改过内容时，打开原工单对照。先保留需要的本地内容，在原工单完成合并，再将本地标题和正文调整到与原工单一致，重新导入即可恢复同步基线。

没有自动轮询、后台回写或删除联动。回写不会主动更改状态、指派、优先级、评论、附件、审批或自定义字段。外部系统自己的通知、自动化规则仍可能触发。

## 管理员配置

按 LoopForge 的项目 ID 在服务端挂载密钥文件，所有 API 副本保持一致。项目成员只能使用服务端已绑定的站点、账号和项目。请启用平台登录认证，使用项目专属的最小权限账号，挂载文件仅允许运行服务的账号读取。请勿把令牌放进浏览器配置、工作区、版本库或 Runner 镜像。每次请求重新读取连接配置，删除项目映射即可阻止新的导入或回写。已导入的需求仍留在本地。

### Jira Cloud 与 Data Center

环境变量 `AGENTFLOW_JIRA_CONNECTIONS_FILE` 指向以下结构的 JSON 文件。

```json
{
  "my-project": {
    "mode": "cloud",
    "baseURL": "https://example.atlassian.net",
    "projectKey": "APP",
    "email": "reader@example.com",
    "token": "<Jira Cloud API token>",
    "writeBack": false
  },
  "other-project": {
    "mode": "dc",
    "baseURL": "https://jira.example.com/jira",
    "projectKey": "OPS",
    "token": "<Jira Data Center PAT>",
    "writeBack": false
  }
}
```

Cloud 连接使用[邮箱和 API Token](https://developer.atlassian.com/cloud/jira/platform/basic-auth-for-rest-apis/)、[增强 JQL 搜索](https://developer.atlassian.com/cloud/jira/platform/rest/v3/api-group-issue-search/)和 [v3 单据读写接口](https://developer.atlassian.com/cloud/jira/platform/rest/v3/api-group-issues/)。Data Center 连接使用 Bearer PAT、[v2 搜索](https://developer.atlassian.com/server/jira/platform/rest/v10002/api-group-search/)和 [v2 单据读写接口](https://developer.atlassian.com/server/jira/platform/rest/v10002/api-group-issue/)。

正文导入为纯文本。Jira Cloud 只允许将简单文本段落写回正文。带有样式、链接、提及、列表或附件的富文本可以只改标题，正文请在 Jira 中编辑。Data Center 使用字符串正文。

### GitLab Issues

环境变量 `AGENTFLOW_GITLAB_CONNECTIONS_FILE` 指向单独的 JSON 文件。外层键是 LoopForge 项目 ID，`projectId` 是 GitLab 的数字项目 ID。查询和回写都使用 [GitLab Issues API](https://docs.gitlab.com/api/issues/) 以及项目内编号。连接通过 `PRIVATE-TOKEN` 请求头认证。

```json
{
  "my-project": {
    "baseURL": "https://gitlab.example.com",
    "projectId": 77,
    "token": "<project access token>",
    "writeBack": false
  }
}
```

GitLab 连接会排除机密工单。若正文任意一行去掉前导空白后以 `/` 开头，平台会拒绝写入该正文，避免外部系统将其解释为操作命令。此类内容请在 GitLab 编辑。

### GitHub Issues

GitHub 继续沿用仓库同步。定时拉取只更新没有本地修改的标题和正文，保留本地澄清与交付记录。较早的远端版本不会覆盖较新版本。旧记录先重新同步一次以建立标题和正文的共同基线。

要允许回写，将环境变量 `AGENTFLOW_GITHUB_ISSUE_CONNECTIONS_FILE` 指向平台独占、只读挂载的 JSON 文件。以下用占位符表示专用于 Issue 的授权，实际凭据只保存在密钥管理系统和受保护的挂载文件中。

```json
{
  "project-id": {
    "writeBack": true,
    "token": "<issue-writer>",
    "repositories": { "local-repository-id": "owner/repository" }
  }
}
```

只给指定仓库授予 Issues 读写权限。每个项目可以列出多个本地仓库 ID。撤销仓库时也要移除相应映射。系统按原始导入 ID 核对映射、单号、工单地址和远程 ID，不会跟随需求开发分支改变目标。只支持 github.com，不跟随重定向，也不修改 PR。没有显式授权时继续只读同步。

在需求详情中预览差异，确认后只发送发生变化的字段。若远端也有独立修改，先比对原单，将本地标题和描述调整为与原单一致，再同步并编辑。GitHub 的读取与 PATCH 之间仍可能发生并发修改，无法提供跨系统原子提交。结果不明时请核对原单，避免盲目重试。

## 权限和数据边界

- 外部连接仅允许 HTTPS。隔离测试可以使用 IP 回环地址的 HTTP。连接不跟随重定向。导入和回写只允许明确授予项目写权限的成员或平台管理员操作。
- 本地项目成员可见性不继承外部系统逐条工单的限制。请先确认专用账号能读取的内容可以共享给对应 LoopForge 项目。外部权限变化不会自动清除已导入内容。
- 回写默认关闭。确认账号可以修改目标项目的标题和描述后，将对应条目的 `writeBack` 改为 `true`。这一授权会向具备上述本地权限的所有成员开放。未授权项目继续只读。
- 本地与外部的绑定由项目、站点和稳定远端 ID 确定。改变站点地址或项目映射前应核对已有数据。普通需求编辑不能修改绑定关系。变更回写目标需要重新导入。

## 回写协议和故障处理

`POST /api/issues/{jira|gitlab}/preview` 接受 `projectId` 和可选的 `key` 或 `cursor`。向同一前缀的 `/import` 提交 `projectId` 及所选条目的 `selected: [{key, revision}]`。服务器会重新取数、核对版本并在事务内检查账号和项目权限。

对已导入需求，向 `POST /api/issues/{id}/tracker-preview` 提交 `projectId`，返回目标、字段差异和 `revision`。编辑者确认后，向 `POST /api/issues/{id}/tracker-push` 提交同一 `projectId`、`revision` 和 `confirmed: true`。服务端根据当前保存的需求生成更新内容，不接收客户端指定的目标地址或字段补丁。

提交前重新核对账号、权限、连接、目标版本与本地内容。数据库为每条需求保留一个短期回写锁，跨 API 副本阻止重复提交和提交期间删除需求。网络请求有 25 秒总时限，进程中断后锁在一分钟内过期。外部返回强 ETag 时随更新发送 `If-Match`。远端不提供或不执行条件写时，最后一次读取到更新之间仍可能发生并发编辑，写后回读无法消除此窗口。上线前请用对应版本及网关验证并发行为。

- 遇到 409 请检查回写开关、双方版本和正在处理的提交。遇到 422 请核对内容长度、正文格式及外部编辑权限。
- 遇到 502 或超时，先查看原工单和需求操作记录。远端可能已保存修改。平台不会自动重发。若两端相同，重新导入以更新同步基线。若仍有差异，请先排除外部修改，再预览确认。
- 需求操作记录包含操作人、外部编号和提交结果。本地回写锁只保留最新一次提交的状态、摘要和时间，不记录令牌和正文。长期审计需要结合外部工单历史与平台日志留存策略。

## 发布验收

本机可运行 `go test ./internal/tracker` 和 `go test -run 'Tracker|Jira' ./internal/repo ./internal/httpapi`。为隔离 MySQL 设置 `AGENTFLOW_TEST_MYSQL_DSN` 后可验证跨连接锁和并发本地编辑。

接入真实环境前，使用独立测试项目验证实际账号授权、编辑字段限制、分页、代理、限流、并发写、模板格式和通知副作用。确认数据共享范围，检查外部审计记录，并验证关闭授权后新请求被拒绝。
