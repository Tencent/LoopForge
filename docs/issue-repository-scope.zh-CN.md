# 需求的工作区仓库范围

项目可以登记许多代码仓库。在「新建需求」的「仓库」菜单中，选择本次 LOOP 需要的仓库。编辑已有需求时，在「代码仓库」中调整。两处都显示已选数量和可用总数。

| 场景 | 自动检出的范围 |
| --- | --- |
| 创建需求，项目设置了默认仓库 | 只预选默认仓库 |
| 创建需求，没有默认仓库 | 只有一个仓库时预选它，否则从空选开始 |
| 选择部分仓库 | 仅检出所选仓库。在编辑页可逐个指定已有功能分支 |
| 开发 | 从配置的基线新建工作分支，也可指定一个已有功能分支 |
| 仅参考 | 使用仓库的默认分支读取代码，不分配工作分支，不纳入平台交付 |
| 所选仓库全部仅参考 | 不补入默认开发仓。可供调研和分析，要求逐仓执行脚本的流程需要至少一个开发仓 |
| 全选 | 包含该项目当前可选的所有仓库。以后新增的仓库不会自动加入已有选择 |
| 清空 | 不自动检出仓库或创建分支。依赖代码仓库的 LOOP 步骤仍可能要求绑定仓库 |
| 旧需求、旧草稿 | 原有多选和全选继续有效。要缩小范围，请在派发前编辑选择 |
| 重试原运行 | 沿用原运行记录中的仓库、目录和工作分支。按新范围执行需保存需求后发起新运行 |

## 示例

要在前端项目套用接口文档时，在「仓库」里添加前端和接口文档两个仓库，将前端保留为「开发」，将接口文档切换为「仅参考」。其余仓库保持未选。建单后仍可从需求编辑页更改用途，切到「仅参考」会清空该仓库的工作分支输入。需求草稿和 TAPD 导入也支持这个选择。

在新的独立工作区，平台和新版 Runner 会优先浅克隆参考仓，使用分离的 HEAD，禁用默认的 origin 推送。逐仓执行脚本、环境恢复脚本、分支命名、补丁收集、定时基线对齐与 MR 检查只针对开发仓。选择参考仓仍会下载当前源码并占用工作区及快照空间。无需查阅源码时，直接移除仓库更省空间。

这是平台的工作流约定，无法代替 Git 服务端只读凭据和文件系统权限。运行级脚本和授权的终端仍能访问整个工作区。借用会话工作区中已有的同源检出时，沿用本地文件和分支，不修改其 Git 配置。更新平台时请一并更新 Runner，旧 Runner 不识别参考仓标记，缺少分离 HEAD 和默认推送保护。

## 接口与兼容性

- 新建、编辑和澄清的请求可用 `repositoryIds` 提交仓库 ID。旧字段 `repositoryId` 应与第一项一致。服务端会合并两个字段、去重并校验项目归属。第三方客户端缩小范围时应同步更新两个字段，残留的旧 `repositoryId` 仍会被选中，即使传入空列表和 `skipDefaultRepository: true`。
- `repositoryIds` 只列出开发仓。`referenceRepositoryIds` 单独列出参考仓。两个列表均校验项目归属，禁止交叉或为参考仓指定工作分支。例如 `{"repositoryIds":["web"],"repositoryId":"web","referenceRepositoryIds":["docs"],"repositoryBranches":{}}`。仅参考时传入 `{"repositoryIds":[],"repositoryId":"","referenceRepositoryIds":["docs"],"skipDefaultRepository":true,"repositoryBranches":{}}`。
- 明确清空时提交 `{"referenceRepositoryIds":[],"repositoryIds":[],"repositoryId":"","skipDefaultRepository":true,"baseBranch":"","repositoryBranches":{}}`。已有需求的部分更新可以省略上述字段。没有该标志的旧数据沿用原先的默认仓库规则。恢复时直接提交所需的仓库 ID。
- 标志保存在已有需求 JSON 中，数据库结构不变。旧版服务不识别该标志。回退服务前应先暂停空选需求的定时派发，避免旧服务重新套用默认仓库。

## 适用边界

- 范围决定平台为本次 LOOP 自动准备的仓库。调度、分支命名、目录分配和交付使用本次运行的仓库信息。现有工作区中已经存在的代码、未提交修改及历史交付记录不会因范围变化被清理。
- LOOP 借用对话工作区时，会保留原有文件或恢复整个快照。即使本次清空选择，快照中的旧检出也会恢复。原会话曾登记但尚未检出的仓库，只有本次选中才会自动克隆。单独打开原会话仍按其自身的仓库配置准备工作区。
- 普通对话原先就从空工作区开始，仍可按需执行 Git 命令。直接运行工作流时仍使用该入口的单仓库选择。TAPD 导入仍要求显式选择至少一个仓库。
- 全选后会实际准备所有选中仓库。平台不推断需求涉及的仓库，不限制脚本或代理自行执行 Git 命令。宿主缓存与清理见[仓库缓存](conversation-workspaces.md#仓库缓存)。

## 隔离验证

构建聊天前端后可运行以下测试。HTTP 用例使用内存 SQLite 和仅 API 模式的 Docker 沙箱配置。工作区用例通过本地临时 Git 仓库检验真实检出、分支和重试。它调用工作区准备代码，不启动 Docker 容器。最后一条命令另行启动本地隔离的测试 Runner 和禁网 Docker 容器。请事先准备相应的 Linux Runner、MCP 辅助程序与本机已安装且包含 Git 的镜像。

```sh
go test ./internal/httpapi ./internal/engine -run 'TestIssueWorkspaceRepositoryScope|TestScopedWorkspaceGitCheckouts|TestBorrowedConversationRepositoryScope' -count=1
go test ./web -run TestIssueBaseBranchComposer -count=1
go test ./internal/engine ./internal/runtime ./internal/runner -run 'TestReferenceRepositoryCheckoutAndTargets|TestRunnerReferenceRepository|TestPreparationReplaySkipsReferenceRepositories' -count=1
node --test webtest/tests/issue-repository-scope.test.mjs
AGENTFLOW_TEST_DOCKER=1 AGENTFLOW_ISOLATED_IMAGE=golang:1.26.11-bookworm \
  AGENTFLOW_RUNNER_BINARY='/path/to/agentflow-runner-{os}-{arch}' \
  AGENTFLOW_GATE_MCP_BINARY='/path/to/agentflow-gate-mcp-linux-arm64' \
  go test ./internal/runner -run '^TestReferenceScopeInConnectedDockerRunner$' -count=1
```
