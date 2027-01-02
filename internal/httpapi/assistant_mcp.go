package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"agentflow/internal/application"
	"agentflow/internal/domain"
	"agentflow/internal/mcpclient"
	"agentflow/internal/mcpserver"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

type assistantAssetObserverKey struct{}

type assistantMCPCall struct {
	Server    string         `json:"server"`
	Tool      string         `json:"tool,omitempty"`
	Arguments map[string]any `json:"arguments,omitempty"`
	Path      map[string]any `json:"path,omitempty"`
	Query     map[string]any `json:"query,omitempty"`
	Body      any            `json:"body,omitempty"`
}

func assistantOutboundMCPServers(items []domain.MCPServerDefinition, projectID string, userID int64) []domain.MCPServerDefinition {
	out := []domain.MCPServerDefinition{}
	for _, item := range visibleMCPServersForUser(items, userID, nil) {
		if !assistantMCPInProject(item, projectID) {
			continue
		}
		out = append(out, item)
	}
	return out
}

func assistantMCPInProject(item domain.MCPServerDefinition, projectID string) bool {
	if strings.TrimSpace(projectID) == "" {
		return false
	}
	if item.Scope == "personal" {
		return true
	}
	if item.ProjectID != "" {
		return item.ProjectID == projectID
	}
	return item.Scope != "project"
}

type ginH = map[string]any

var assistantPublicOperations = func() map[string]application.Operation {
	out := map[string]application.Operation{}
	for _, op := range application.PublicOperations() {
		out[op.Name] = op
	}
	return out
}()

func assistantPlatformServer(server string) bool {
	return strings.TrimSpace(server) == "" || domain.IsReservedPlatformMCPServerName(server)
}

func assistantReservedPlatformMCP(ref string) bool {
	return strings.TrimSpace(ref) != "" && domain.IsReservedPlatformMCPServerName(ref)
}

func (h *assistantHandlers) dispatchAssistantMCPCall(ctx context.Context, user domain.User, projectID string, call assistantMCPCall) (string, error) {
	if err := h.validateScheduledAssets(ctx, projectID); err != nil {
		return "", err
	}
	// A non-empty platform server name always targets the platform MCP, even
	// when a legacy external row carries the same name.
	if strings.TrimSpace(call.Server) != "" && assistantPlatformServer(call.Server) {
		return h.callAssistantPlatform(ctx, user, projectID, call)
	}
	if h != nil && h.repo != nil {
		if _, ok := h.lookupAssistantMCP(projectID, user.ID, call.Server); ok {
			return h.callAssistantMCP(user, projectID, call)
		}
	}
	tool := strings.TrimSpace(call.Tool)
	if tool == "" || tool == "tools/list" {
		if assistantPlatformServer(call.Server) {
			return h.callAssistantPlatform(ctx, user, projectID, call)
		}
		return h.callAssistantMCP(user, projectID, call)
	}
	if _, ok := assistantPublicOperations[tool]; ok && assistantPlatformServer(call.Server) {
		return h.callAssistantPlatform(ctx, user, projectID, call)
	}
	return h.callAssistantMCP(user, projectID, call)
}

func (h *assistantHandlers) callAssistantPlatform(ctx context.Context, user domain.User, projectID string, call assistantMCPCall) (string, error) {
	if h == nil || h.api == nil {
		return "", fmt.Errorf("未连接数据源")
	}
	if err := h.validateScheduledAssets(ctx, projectID); err != nil {
		return "", err
	}
	tool := strings.TrimSpace(call.Tool)
	if tool == "" || tool == "tools/list" {
		names := make([]string, 0, len(assistantPublicOperations))
		reads := make([]string, 0)
		writes := make([]string, 0)
		for name, op := range assistantPublicOperations {
			names = append(names, name)
			if op.ReadOnly {
				reads = append(reads, name)
			} else {
				writes = append(writes, name)
			}
		}
		sort.Strings(names)
		sort.Strings(reads)
		sort.Strings(writes)
		raw, _ := json.Marshal(ginH{"server": "agentflow", "name": "LoopForge", "tools": names, "readOnly": reads, "write": writes})
		return string(raw), nil
	}
	op, ok := assistantPublicOperations[tool]
	if !ok {
		return "", fmt.Errorf("未知平台工具 %q", tool)
	}
	mode := assistantExecModeFrom(ctx)
	if !op.ReadOnly {
		if !mode.AutoWrite {
			return "", fmt.Errorf("%s 是写入工具，请放入 drafts 供用户确认后再执行", op.Name)
		}
		if mode.ConfirmDangerous && assistantRiskyToolName(op.Name) {
			return "", fmt.Errorf("%s 是危险写入工具（删除/发布/派发/启动类），当前审批模式下需要用户确认：请把它连同完整参数放入 drafts 供用户确认后执行", op.Name)
		}
		if mode.DeferSOP && assistantDeferredSOPTool(op.Name) {
			return "", fmt.Errorf("%s 由平台定时任务在提示词执行结束后进行，本轮已跳过", op.Name)
		}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = context.WithValue(ctx, requestUserContextKey{}, domainUserToAuth(user))
	ctx = context.WithValue(ctx, assistantEditSourceContextKey{}, domain.EvoVersionChatbot)
	input := assistantToolInput(call)
	if op.Name == "runs_start" && projectID != "" {
		if body, ok := input.Body.(map[string]any); ok {
			id, _ := body["projectId"].(string)
			id = strings.TrimSpace(id)
			if id != "" && id != projectID && scheduledAssetsFrom(ctx).Version.ID != "" {
				return "", fmt.Errorf("只能在当前项目启动 LOOP")
			}
			if id == "" {
				body["projectId"] = projectID
			}
		}
	}
	if op.Name == "runs_control_get" {
		run, ok := h.repo.RunState(input.Path["id"])
		if !ok || run.ExecutionContext.ProjectID != projectID {
			return "", fmt.Errorf("只能操作当前项目的任务")
		}
		if scope := assistantControlScopeFrom(ctx); scope.RunID != "" && scope.RunID != run.ID {
			return "", fmt.Errorf("只能操作当前会话绑定的任务")
		}
	}
	if op.Name == "issues_save" || op.Name == "issues_import_tapd" {
		if body, ok := input.Body.(map[string]any); ok {
			normalizeAssistantIssueBranchBody(body)
		}
	}
	if mode.AutoWrite && op.Name == "issues_save" {
		input.Body = h.mergeIssueSaveBody(input.Body, input.Path)
	}
	if !op.ReadOnly {
		input.Body = h.injectAssistantWriteProjectID(op.Name, input, projectID)
	}
	// fields=a,b selects result fields for read tools, and ids=a,b keeps only
	// those items of a list. runs_list filters IDs before paginating.
	var fields, ids []string
	if op.ReadOnly {
		fields = assistantResultFields(input.Query[assistantResultFieldsParam])
		delete(input.Query, assistantResultFieldsParam)
		if strings.HasSuffix(op.Name, "_list") && op.Name != "runs_list" {
			ids = assistantResultFields(input.Query[assistantResultIDsParam])
			delete(input.Query, assistantResultIDsParam)
		}
	}
	if strings.HasSuffix(op.Name, "_list") && strings.TrimSpace(projectID) != "" {
		if input.Query == nil {
			input.Query = map[string]string{}
		}
		input.Query["projectId"] = projectID
		switch op.Name {
		case "skills_list", "workflows_list":
			if _, specified := input.Query["includeShared"]; !specified {
				input.Query["includeShared"] = "true"
			}
		}
	}
	if op.Name == "issues_list" {
		if input.Query == nil {
			input.Query = map[string]string{}
		}
		if strings.TrimSpace(input.Query["limit"]) == "" {
			input.Query["limit"] = strconv.Itoa(issueListDefaultLimit)
		}
	}
	if !op.ReadOnly && mode.ReviewWrites {
		// Review the final merged payload immediately before the real handler.
		review := reviewAssistantAction(withApprovalActionSource(ctx, approvalSourceBuiltinPlatform), op.Name, op.Description, map[string]any{"path": input.Path, "query": input.Query, "body": input.Body})
		if !review.allows() {
			return "", assistantReviewRefusal(op.Name, review)
		}
	}
	result, err := mcpserver.LocalInvoker{Handler: h.api}.Invoke(ctx, op, input)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(result.Body))
	if result.Status < 200 || result.Status >= 300 {
		if text == "" {
			text = fmt.Sprintf("HTTP %d", result.Status)
		}
		return "", fmt.Errorf("%s", truncateRunes(text, 500))
	}
	// Conversations legitimately belong to a project other than the current one;
	// the handler already scopes them by owner / shared run / membership.
	if !assistantSessionReadOperation(op.Name) && !scheduledAssetRead(ctx, projectID, op.Name, input.Path["id"]) {
		if err := assistantRejectForeignProject(projectID, result.Body, op.Name == "workflows_get"); err != nil {
			return "", err
		}
	}
	text = strings.TrimSpace(string(h.assistantRunResult(op.Name, result.Body)))
	// Filter and project only after the foreign-project check above, which
	// needs projectId.
	text = projectAssistantResult(filterAssistantResultIDs(text, ids), fields)
	if observer, ok := ctx.Value(assistantAssetObserverKey{}).(func(domain.AssistantAssetRef)); ok {
		kind := ""
		switch op.Name {
		case "agents_save":
			kind = "role"
		case "workflows_save", "workflows_clone", "workflows_publish":
			kind = "sop"
		case "runs_start", "issues_dispatch":
			kind = "run"
		}
		if kind != "" {
			var asset struct {
				ID     string `json:"id"`
				RunID  string `json:"runId"`
				Name   string `json:"name"`
				Status string `json:"status"`
			}
			if json.Unmarshal(result.Body, &asset) == nil {
				id := asset.ID
				if kind == "run" && asset.RunID != "" {
					id = asset.RunID
				}
				if id != "" {
					observer(domain.AssistantAssetRef{Kind: kind, ID: id, Name: asset.Name, Status: asset.Status, ProjectID: projectID, Tool: op.Name})
				}
			}
		}
	}
	return redactAssistantSecrets(text, user), nil
}

func assistantMCPCallArguments(call assistantMCPCall) map[string]any {
	args := map[string]any{}
	for key, value := range call.Arguments {
		args[key] = value
	}
	if call.Path != nil {
		if _, ok := args["path"]; !ok {
			args["path"] = call.Path
		}
	}
	if call.Query != nil {
		if _, ok := args["query"]; !ok {
			args["query"] = call.Query
		}
	}
	if call.Body != nil {
		if _, ok := args["body"]; !ok {
			args["body"] = call.Body
		}
	}
	return args
}

func assistantToolInput(call assistantMCPCall) mcpserver.ToolInput {
	input := mcpserver.ToolInput{Query: map[string]string{}, Path: map[string]string{}}
	call.Arguments = assistantMCPCallArguments(call)
	if len(call.Arguments) == 0 {
		return input
	}
	if op, ok := assistantPublicOperations[strings.TrimSpace(call.Tool)]; ok {
		call.Arguments = mcpserver.NormalizeToolArguments(op, call.Arguments)
	}
	if path, ok := call.Arguments["path"].(map[string]any); ok {
		for key, value := range path {
			if s := strings.TrimSpace(fmt.Sprint(value)); s != "" && s != "<nil>" {
				input.Path[key] = s
			}
		}
	}
	if query, ok := call.Arguments["query"].(map[string]any); ok {
		for key, value := range query {
			if s := strings.TrimSpace(fmt.Sprint(value)); s != "" && s != "<nil>" {
				input.Query[key] = s
			}
		}
	}
	if body, ok := call.Arguments["body"]; ok {
		input.Body = body
	}
	if len(input.Path) == 0 {
		if id, ok := call.Arguments["id"].(string); ok {
			if id = strings.TrimSpace(id); id != "" {
				input.Path["id"] = id
			}
		}
	}
	return input
}

// injectAssistantWriteProjectID gives a project asset the model creates with a
// direct save (auto approval) the chat's project, the way drafts are scoped.
// Without it a new LOOP saved without projectId belongs to no project and never
// shows up in the chat project's LOOP templates. Updates to an existing asset
// keep the body as sent so the save handler applies its own ownership rules,
// and only projectId is touched so handlers still derive names themselves.
func (h *assistantHandlers) injectAssistantWriteProjectID(tool string, input mcpserver.ToolInput, projectID string) any {
	body := input.Body
	if !assistantProjectScopedSaveTool(tool) {
		return body
	}
	var obj map[string]any
	switch v := body.(type) {
	case nil:
		return body
	case map[string]any:
		obj = make(map[string]any, len(v))
		for key, value := range v {
			obj[key] = value
		}
	default:
		var raw []byte
		switch b := v.(type) {
		case string:
			raw = []byte(b)
		case json.RawMessage:
			raw = b
		default:
			var err error
			if raw, err = json.Marshal(b); err != nil {
				return body
			}
		}
		if json.Unmarshal(raw, &obj) != nil || obj == nil {
			return body
		}
	}
	if !assistantGlobalSaveTool(tool) {
		if existing, _ := obj["projectId"].(string); strings.TrimSpace(existing) != "" || strings.TrimSpace(projectID) == "" {
			return body
		}
		if h.assistantSaveTargetExists(tool, obj) {
			return body
		}
	}
	if !scopeAssistantSaveProjectID(tool, obj, projectID) {
		return body
	}
	return obj
}

// assistantSaveTargetExists reports whether a save updates an asset that is
// already stored. The save routes carry no path id, so the handler resolves
// its target from body.id alone (issues_save merges path.id into the body
// beforehand); a path.id by itself says nothing about the target.
func (h *assistantHandlers) assistantSaveTargetExists(tool string, body map[string]any) bool {
	id, _ := body["id"].(string)
	if id = strings.TrimSpace(id); id == "" || h.deps == nil || h.repo == nil {
		return false
	}
	var ok bool
	switch tool {
	case "workflows_save":
		_, ok = h.repo.Workflow(id)
	case "agents_save":
		_, ok = h.repo.Agent(id)
	case "rules_save":
		_, ok = h.repo.Rule(id)
	case "skills_save":
		_, ok = h.repo.Skill(id)
	case "mcp_servers_save":
		_, ok = h.repo.MCPServer(id)
	case "sandboxes_save":
		_, ok = h.repo.Sandbox(id)
	case "repositories_save":
		_, ok = h.repo.Repository(id)
	case "schedule_jobs_save":
		_, ok = h.repo.ScheduleJob(id)
	case "issues_save":
		_, ok = h.repo.Issue(id)
	}
	return ok
}

func assistantRejectForeignProject(projectID string, body []byte, allowSharedWorkflow bool) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || len(body) == 0 {
		return nil
	}
	var payload any
	if json.Unmarshal(body, &payload) != nil {
		return nil
	}
	value, ok := payload.(map[string]any)
	if !ok {
		return nil
	}
	if shared, _ := value["shared"].(bool); allowSharedWorkflow && shared {
		// workflows_get already authorizes the current catalog definition.
		return nil
	}
	if issue, ok := value["issue"].(map[string]any); ok {
		if err := assistantRejectForeignProjectValue(projectID, issue); err != nil {
			return err
		}
	}
	return assistantRejectForeignProjectValue(projectID, value)
}

func assistantRejectForeignProjectValue(projectID string, value map[string]any) error {
	pid, _ := value["projectId"].(string)
	if strings.TrimSpace(pid) != "" && pid != projectID {
		return fmt.Errorf("该资源不属于当前项目")
	}
	return nil
}

func (h *assistantHandlers) callAssistantMCP(user domain.User, projectID string, call assistantMCPCall) (string, error) {
	return h.callAssistantMCPContext(context.Background(), user, projectID, call)
}

func (h *assistantHandlers) callAssistantMCPContext(ctx context.Context, user domain.User, projectID string, call assistantMCPCall) (string, error) {
	if h == nil || h.repo == nil {
		return "", fmt.Errorf("未连接数据源")
	}
	if strings.TrimSpace(projectID) == "" {
		return "", fmt.Errorf("请先在顶栏选择项目后再调用项目 MCP")
	}
	server, ok := h.lookupAssistantMCP(projectID, user.ID, call.Server)
	if !ok {
		return "", fmt.Errorf("当前项目没有名为 %q 的 MCP，或你无权使用", strings.TrimSpace(call.Server))
	}
	transport := strings.ToLower(strings.TrimSpace(server.Transport))
	if transport == "" && strings.TrimSpace(server.URL) != "" {
		transport = "http"
	}
	if transport != "http" && transport != "sse" {
		return "", fmt.Errorf("%s 是 %s MCP，助手只代调当前项目的 HTTP MCP（如项目安装的 GitHub HTTP MCP），不能启动 stdio 命令", server.Name, transport)
	}
	bound, err := bindAssistantMCP(h.repo, server, user)
	if err != nil {
		return "", err
	}
	target, err := url.Parse(strings.TrimSpace(bound.URL))
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") {
		return "", fmt.Errorf("MCP %s 的 URL 无效", server.Name)
	}
	client := mcpclient.New(bound.URL, bound.Headers).WithTimeout(assistantMCPCallTimeout)
	tool := strings.TrimSpace(call.Tool)
	if tool == "" || tool == "tools/list" {
		tools, err := client.ListToolsContext(ctx)
		if err != nil {
			return "", fmt.Errorf("列出 %s 工具失败: %w", server.Name, err)
		}
		raw, _ := json.Marshal(ginH{"server": server.ID, "name": server.Name, "tools": tools})
		return redactAssistantSecrets(string(raw), user), nil
	}
	text, err := client.CallToolContext(ctx, tool, call.Arguments)
	if err != nil {
		return "", err
	}
	return redactAssistantSecrets(strings.TrimSpace(text), user), nil
}

func (h *assistantHandlers) lookupAssistantMCP(projectID string, userID int64, ref string) (domain.MCPServerDefinition, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return domain.MCPServerDefinition{}, false
	}
	for _, item := range assistantOutboundMCPServers(h.repo.MCPServers(), projectID, userID) {
		if assistantReservedPlatformMCP(item.ID) || assistantReservedPlatformMCP(item.Name) || assistantReservedPlatformMCP(item.MarketID) {
			continue
		}
		if item.ID == ref || strings.EqualFold(item.Name, ref) || strings.EqualFold(item.MarketID, ref) {
			return item, true
		}
	}
	return domain.MCPServerDefinition{}, false
}

func bindAssistantMCP(st *repo.Store, server domain.MCPServerDefinition, user domain.User) (domain.MCPServerDefinition, error) {
	bundle := domain.AgentAssetBundle{MCPServers: []domain.MCPServerDefinition{server}}
	var githubErr error
	githubToken := ""
	if st != nil {
		if credential, ok := st.GitHTTPCredentialForHost(context.Background(), user.ID, "github.com"); ok {
			githubToken = credential.Token
		}
	}
	bundle, githubErr = runtime.BindGitHubMCPHeaders(bundle, githubToken, true)
	if githubErr != nil {
		return domain.MCPServerDefinition{}, githubErr
	}
	// Credential-authenticated MCP servers resolve the responsible user's
	// saved credential (RunCredentials.Extra) here — this entry point serves
	// both tool discovery and actual calls.
	bundle, _, credErr := runtime.BindCredentialMCPHeaders(bundle, runtime.ExtraRunCredentials(user.ID), true)
	if credErr != nil {
		return domain.MCPServerDefinition{}, credErr
	}
	if len(bundle.MCPServers) == 0 {
		return domain.MCPServerDefinition{}, fmt.Errorf("MCP %s 未绑定任何凭证", server.Name)
	}
	server = bundle.MCPServers[0]
	headers, err := runtime.ResolveMCPHeaders(server)
	if err != nil {
		return domain.MCPServerDefinition{}, err
	}
	server.Headers = headers
	return server, nil
}

func redactAssistantSecrets(text string, user domain.User) string {
	claudeSecret, _ := domain.SplitClaudeCodeCredential(user.ClaudeCodeAPIKey)
	for _, secret := range []string{user.CodeBuddyAPIKey, user.CodexAPIKey, claudeSecret, user.GitToken} {
		secret = strings.TrimSpace(secret)
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "[redacted]")
		}
	}
	for _, credential := range runtime.AgentCLIUserCredentials(user) {
		if key := strings.TrimSpace(credential.APIKey); key != "" {
			text = strings.ReplaceAll(text, key, "[redacted]")
		}
	}
	return gitSecretRedactions.redact(text, "[redacted]")
}

// assistantSessionReadOperation marks read-only platform tools that return
// conversation records. Such records carry the project the conversation is
// bound to, so the single-project guard must not reject them after the
// handler has authorized the read.
func assistantSessionReadOperation(name string) bool {
	return name == "assistant_sessions_list" || name == "assistant_sessions_get"
}
