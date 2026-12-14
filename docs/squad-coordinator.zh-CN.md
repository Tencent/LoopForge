# 小队 PM 自动交接

在需求里选「规划交付与组队」可自动建立分工、依赖和首项执行。已有小队也能使用下述交接方式。

1. 在「小队群聊」的「任务分工」打开「PM 自动交接」。只有已入队且有项目编辑权限的个人账号可操作。开关只对当前需求生效，打开时不会启动任务。
2. 点「等待验收」查看前一项交付、建议承接的角色和任务说明。选「验收并启动下一项」后，由你的执行权限发起一次运行，沿用这条需求的仓库和执行机器。也可选「仅验收」、退回修改或接手。
3. 新的交付仍需人工验收。遇到运行暂停，从「需要处理」进入运行详情。启动失败时，已验收结果保留，下一项可以重试、转交或人工接手。关闭开关保留已经开始的运行。

## 决策与实现

[需求规划器](issue-planner.zh-CN.md)负责选择角色、生成任务和依赖，RSI 发现会影响候选排序。PM 负责推进已经确认的计划。它是按依赖表工作的协调器，无需再配置一个模型或服务账号。它不会替人验收、改角色、关闭需求或发布流程。

这种分工借鉴了 [CrewAI 的管理者委派](https://docs.crewai.com/en/learn/hierarchical-process)和 [LangGraph 的协调器与执行器](https://docs.langchain.com/oss/python/langgraph/workflows-agents#orchestrator-worker)。本实现把最终批准权留给成员。执行器沿用小队任务的上下文组装逻辑，传入已经确认的前置交付。处理人工确认和中断恢复时参考了 [LangGraph 关于重放与外部副作用的说明](https://docs.langchain.com/oss/python/langgraph/interrupts)。

- **派发范围**　每次只挑出一个以当前任务为最后一项未完成依赖的 AI 后续任务。按建单顺序选择，其他可用分支只解锁。问答、人员任务、失败重试、先前就绪的无关工作和已失效的角色都不会被顺带启动。
- **确认与并发**　`POST /api/issues/:id/squad` 的 `coordinate` 命令记录小队开关。审批命令 `approve_next` 同时检查成员资格、当前版本、待验收任务、后续任务及预览摘要。摘要包含操作者、需求范围、角色更新时间和交付内容。冲突时返回 409，重新查看后再决定。原来的 `approve` 只验收。读请求不启动任务。
- **记录与恢复**　同一事务保存验收记录、下一项执行编号和群内交接记录。只有版本检查成功的请求才可调用执行引擎。进程中断后，小队刷新会按执行编号查找已有运行。超过十分钟找不到运行就标记失败，不会自动重复派发。
- **升级**　启动时的增量迁移在 `issue_squads` 增加 `auto_handoff`，新旧小队默认均关闭。停用后仍可用原来的逐项启动方式。

## 本地复验

```sh
go test -p 1 -parallel 2 -count=1 -run Squad ./internal/domain ./internal/repo ./internal/httpapi
npm --prefix chatbot run typecheck
NODE_OPTIONS=--no-experimental-webstorage npm --prefix chatbot test -- tests/squad.test.jsx
```

上述测试通过本地演示角色、内存数据库和组件环境验证交接协议。上线前还需在目标配置验证实际角色、模型权限、执行资源调度和跨副本故障恢复。
