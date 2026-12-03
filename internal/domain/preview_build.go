package domain

import (
	"fmt"
	"strings"
)

// StripPreviewBuild removes the synthetic preview nodes (static build and
// compose deploy) so the LOOP catalog never persists an engine-injected step.
func StripPreviewBuild(wf WorkflowDefinition) WorkflowDefinition {
	return stripPreviewNodes(wf, func(id string) bool { return IsPreviewBuildNode(id) || IsPreviewDeployNode(id) })
}

func stripPreviewNodes(wf WorkflowDefinition, drop func(string) bool) WorkflowDefinition {
	nodes := make([]WorkflowNode, 0, len(wf.Nodes))
	for _, node := range wf.Nodes {
		if drop(node.ID) {
			continue
		}
		nodes = append(nodes, node)
	}
	edges := make([]WorkflowEdge, 0, len(wf.Edges))
	for _, edge := range wf.Edges {
		if drop(edge.Source) || drop(edge.Target) {
			continue
		}
		edges = append(edges, edge)
	}
	wf.Nodes = nodes
	wf.Edges = edges
	return wf
}

func hasPreviewNode(wf WorkflowDefinition, match func(string) bool) bool {
	for _, node := range wf.Nodes {
		if match(node.ID) {
			return true
		}
	}
	return false
}

// AttachPreviewBuild guarantees the preview build node exists when the
// contract is enabled. A user-placed node keeps its own position and edges
// (the canvas allows inserting the build anywhere in the flow); only when the
// node is missing is it appended after every current success sink.
func AttachPreviewBuild(wf WorkflowDefinition) (WorkflowDefinition, error) {
	if wf.Preview != nil {
		preview := *wf.Preview
		wf.Preview = &preview
	}
	if err := wf.Preview.Validate(); err != nil {
		return wf, err
	}
	if wf.Preview.Compose() {
		return attachPreviewDeploy(wf), nil
	}
	if !wf.Preview.Static() {
		return StripPreviewBuild(wf), nil
	}
	if hasPreviewNode(wf, IsPreviewDeployNode) {
		wf = stripPreviewNodes(wf, IsPreviewDeployNode)
	}
	for i, node := range wf.Nodes {
		if IsPreviewBuildNode(node.ID) {
			// Older catalog definitions may already contain the preview node.
			// Preserve branch-aware joins and refresh the executor owned by the preview contract.
			wf.Nodes = append([]WorkflowNode(nil), wf.Nodes...)
			if wf.Nodes[i].JoinRule == "" {
				wf.Nodes[i].JoinRule = "none_failed_min_one_success"
			}
			if wf.Nodes[i].ExecutorID != wf.Preview.SelectedExecutorID() {
				wf.Nodes[i].ExecutorID = wf.Preview.SelectedExecutorID()
			}

			return wf, nil
		}
	}
	node := PreviewBuildNode(wf)
	sinks := previewSuccessSinks(wf)
	wf.Nodes = append(wf.Nodes, node)
	for i, source := range sinks {
		wf.Edges = append(wf.Edges, WorkflowEdge{
			ID:     fmt.Sprintf("%s-%d", PreviewBuildEdgeID, i+1),
			Source: source,
			Target: node.ID,
			When:   "success",
		})
	}
	return wf, nil
}

func PreviewBuildNode(wf WorkflowDefinition) WorkflowNode {
	contract := wf.Preview
	x, y := previewBuildPosition(wf.Nodes)
	return WorkflowNode{
		ID:              PreviewBuildNodeID,
		Name:            "构建静态站点",
		Type:            "agent",
		AgentID:         PreviewBuildAgentID,
		ExecutorID:      contract.SelectedExecutorID(),
		ExecutionScope:  ExecutionScopeRun,
		JoinRule:        "none_failed_min_one_success",
		ArtifactOutputs: []ArtifactContract{PreviewBuildArtifact(contract)},
		OnFailure:       "fail",
		RetryStrategy:   "targeted_fix",
		CarryOver:       []string{"last_error"},
		MaxAttempts:     2,
		MaxReworks:      1,
		Position:        Position{X: x, Y: y},
	}
}

func PreviewBuildAgent(contract *PreviewContract) AgentDefinition {
	executorID := contract.SelectedExecutorID()
	model := ""
	if executorID != "" {
		model = contract.ModelOrDefault()
	}
	return AgentDefinition{
		ID:              PreviewBuildAgentID,
		Name:            "构建静态站点",
		Description:     "系统步骤：构建可托管的静态站点并归档为预览。",
		ExecutorID:      executorID,
		Model:           model,
		Prompt:          PreviewBuildPrompt(contract),
		ArtifactOutputs: []ArtifactContract{PreviewBuildArtifact(contract)},
		Loop: AgentLoopPolicy{
			Enabled:       true,
			MaxIterations: 2,
			ExitCondition: "all_gates_pass",
			OnExhausted:   "fail",
		},
	}
}

func PreviewBuildArtifact(contract *PreviewContract) ArtifactContract {
	return ArtifactContract{
		Name:     "frontend-preview",
		Path:     contract.EntryRel(),
		Required: true,
	}
}

func PreviewBuildPrompt(contract *PreviewContract) string {
	source := contract.SourceOrDist()
	index := contract.Index()
	entry := contract.EntryRel()
	return "把当前工作区里的前端应用打成可独立托管的静态站点，不要让用户再手写构建脚本。\n\n" +
		"这是 AgentFlow 在 LOOP 勾选「前端预览」后自动追加的构建步骤。工作区可能包含一个或多个代码仓库子目录，上游节点已经完成实现与测试。构建完成后平台会打包静态目录并删除工作区。\n\n" +
		"### 步骤\n\n" +
		"1. 识别前端工程（package.json、vite、webpack、rspack、next 静态导出等）。\n" +
		"2. 若工作区没有前端工程（无 Vite/webpack/Next 等配置、无前端依赖的 package.json、无 index.html），不要另起项目或手写预览页，不要创建 `" + source + "/" + index + "`，直接说明原因并结束。\n" +
		"3. 安装依赖并执行生产构建，不要启动开发服务器。\n" +
		"4. 生产构建必须使用相对资源根：Vite 设 `base: './'`，webpack/rspack 设 `publicPath: 'auto'` 或 `'./'`，禁止 `base: '/'` 或把资源写死成网站根路径。\n" +
		"5. 不要依赖开发服务器；预览打开时用户可配置后端地址，网关会拦截 fetch/XHR 转到该地址，不要为了预览另写一套绝对 API。\n" +
		"6. 把最终可浏览的静态文件放到工作区根目录 `" + source + "/`，入口文件必须是 `" + index + "`；若产物落在仓库子目录内，复制或同步到工作区根的 `" + source + "/`。\n" +
		"7. 不要修改 git remote，不要提交无关文件；构建失败时根据日志只修复失败项后重试。\n\n" +
		"### 完成标准\n\n" +
		"- 静态站点入口 `" + entry + "` 必须存在、可被直接打开，且同目录包含页面引用的 JS/CSS/资源。\n" +
		"- 入口和 chunk 的资源地址必须是相对路径（`./assets/...`），不能依赖网站根 `/assets/`。\n" +
		"- 不要留下需要 `npm run dev` 才能访问的开发服务器。\n\n" +
		"### 禁止\n\n" +
		"- 只使用现有仓库，不要另起无关项目。\n" +
		"- 禁止在非前端仓库里编造静态站点来满足产物契约。\n" +
		"- 不要把源码、node_modules 或 .git 拷进 " + source + "。\n"
}

func previewSuccessSinks(wf WorkflowDefinition) []string {
	outgoing := map[string]bool{}
	for _, edge := range wf.Edges {
		if strings.TrimSpace(edge.When) != "" && !strings.EqualFold(edge.When, "success") {
			continue
		}
		outgoing[edge.Source] = true
	}
	sinks := make([]string, 0, len(wf.Nodes))
	for _, node := range wf.Nodes {
		if outgoing[node.ID] {
			continue
		}
		sinks = append(sinks, node.ID)
	}
	return sinks
}

func previewBuildPosition(nodes []WorkflowNode) (float64, float64) {
	if len(nodes) == 0 {
		return 110, 120
	}
	maxX, maxY := nodes[0].Position.X, nodes[0].Position.Y
	for _, node := range nodes[1:] {
		if node.Position.X > maxX {
			maxX = node.Position.X
		}
		if node.Position.Y > maxY {
			maxY = node.Position.Y
		}
	}
	return maxX + 280, maxY
}
