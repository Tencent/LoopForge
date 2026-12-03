package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func diagnosisTestRun() domain.Run {
	prompt := strings.Repeat("节点任务说明，", 400)
	wf := domain.WorkflowDefinition{ID: "wf", Name: "通用后端交付 LOOP"}
	for _, n := range []struct{ id, name, typ string }{
		{"requirement", "需求分析", "agent"}, {"design", "方案设计", "agent"}, {"implement", "代码实现", "agent"},
		{"review", "代码评审", "agent"}, {"mr", "提交 MR", "agent"}, {"approve", "上线确认", "approval"},
	} {
		wf.Nodes = append(wf.Nodes, domain.WorkflowNode{ID: n.id, Name: n.name, Type: n.typ, TaskPrompt: prompt})
	}
	return domain.Run{
		ID: "run-1", WorkflowID: "wf", WorkflowSnapshot: wf, Status: "failed",
		ExecutionContext: domain.TelemetryContext{ProjectID: "p", IssueNumber: 7},
		Nodes: map[string]*domain.NodeRun{
			"requirement": {NodeID: "requirement", Status: "succeeded", Attempt: 1, Output: strings.Repeat("需求产出", 2000)},
			"design": {NodeID: "design", Status: "failed", Attempt: 2,
				Error: "repository checkout: git clone https://git.example.com/a/b.git: exit status 128 (fatal: could not read Username for 'https://git.example.com': terminal prompts disabled) (exit 0)"},
			"mr": {NodeID: "mr", Status: "waiting_approval", Attempt: 1,
				Error:      "agent requested human confirmation: 推送被拒绝",
				GateResult: &domain.GateResult{Decision: "human", Reason: "运行账号对仓库没有写权限", ActionRequired: "把运行账号加为 Developer 后重跑"}},
			"approve": {NodeID: "approve", Status: "waiting_approval"},
		},
		UpdatedAt: time.Now(),
	}
}

func TestAssistantRunDetailKeepsDiagnosis(t *testing.T) {
	run := diagnosisTestRun()
	raw, _ := json.Marshal(run)
	if !strings.Contains(string(raw), "could not read Username") {
		t.Fatal("fixture missing git error")
	}
	out := string((&assistantHandlers{}).assistantRunResult("runs_get", raw))
	if len(out) >= len(raw) || !strings.Contains(out, "could not read Username") {
		t.Fatal("diagnosis view must drop the bulky snapshot and keep the git error")
	}
	var view assistantRunView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatal(err)
	}
	if view.WorkflowName != "通用后端交付 LOOP" || len(view.Nodes) != 6 || view.Nodes[1].ID != "design" || view.Nodes[1].Name != "方案设计" {
		t.Fatalf("nodes must follow workflow order with names: %+v", view.Nodes)
	}
	if len(view.Problems) != 3 {
		t.Fatalf("problems = %+v", view.Problems)
	}
	design, mr, approve := view.Problems[0], view.Problems[1], view.Problems[2]
	if design.NodeName != "方案设计" || design.Kind != "failed" || !strings.Contains(design.Reason, "could not read Username") {
		t.Fatalf("design problem = %+v", design)
	}
	if design.Credential == nil || design.Credential.Field != "gitToken" || !strings.Contains(strings.Join(design.Credential.Steps, ""), "Pull requests") {
		t.Fatalf("git failure must carry the token fix: %+v", design.Credential)
	}
	if mr.Kind != "waiting_approval" || !strings.Contains(mr.Reason, "没有写权限") || !strings.Contains(mr.Reason, "Developer") {
		t.Fatalf("human gate must explain what it waits for: %+v", mr)
	}
	// The preceding MR step is itself waiting for approval.
	if !strings.Contains(approve.Reason, "人工门禁，需要有权限的成员确认，确认后运行结束。") {
		t.Fatalf("approval node reason = %q", approve.Reason)
	}
}

func TestAssistantRunListIsCompactAndNewestFirst(t *testing.T) {
	old, recent := diagnosisTestRun(), diagnosisTestRun()
	old.ID, old.UpdatedAt, old.Status = "run-old", time.Now().Add(-time.Hour), "succeeded"
	recent.ID = "run-new"
	raw, _ := json.Marshal([]domain.Run{old, recent})
	out := (&assistantHandlers{}).assistantRunResult("runs_list", raw)
	var list struct {
		Total int                 `json:"total"`
		Runs  []assistantRunBrief `json:"runs"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 || list.Runs[0].ID != "run-new" || list.Runs[0].Progress != "1/6" {
		t.Fatalf("list = %+v", list)
	}
	if len(list.Runs[0].Problems) != 3 || list.Runs[0].Problems[0].Credential == nil || len(list.Runs[1].Problems) != 0 {
		t.Fatalf("problems = %+v / %+v", list.Runs[0].Problems, list.Runs[1].Problems)
	}
	if len(out) > len(raw)/4 {
		t.Fatalf("list view should drop snapshots: %d of %d bytes", len(out), len(raw))
	}
}

func TestAssistantRunResultPassesOtherPayloadsThrough(t *testing.T) {
	body := []byte(`{"id":"x"}`)
	if got := (&assistantHandlers{}).assistantRunResult("issues_get", body); string(got) != string(body) {
		t.Fatalf("got %s", got)
	}
	if got := (&assistantHandlers{}).assistantRunResult("runs_get", []byte(`not json`)); string(got) != "not json" {
		t.Fatalf("got %s", got)
	}
}

func TestAssistantCredentialProblemMatchesGitToken(t *testing.T) {
	fix := assistantCredentialProblem("fatal: could not read Username for 'https://github.com': terminal prompts disabled", "alice")
	if fix == nil || fix.Field != "gitToken" || fix.Owner != "alice" || fix.HelpURL != "https://github.com/settings/tokens" {
		t.Fatalf("fix = %+v", fix)
	}
	if fix := assistantCredentialProblem("当前责任人未配置个人令牌", ""); fix != nil {
		t.Fatalf("unknown credential errors must not point at a hidden credential: %+v", fix)
	}
	if fix := assistantCredentialProblem("MCP GitHub 需要 GitHub Git Token：请先在个人凭证中配置", ""); fix == nil || fix.Field != "gitToken" {
		t.Fatalf("MCP GitHub token errors must point at the Git token: %+v", fix)
	}
	if assistantCredentialProblem("单元测试失败：expected 1 got 2", "") != nil {
		t.Fatal("ordinary failures must not suggest credentials")
	}
}

func TestAssistantCredentialProblemPointsCodeBuddyAtEveryKeyPage(t *testing.T) {
	fix := assistantCredentialProblem(errAssistantCredentialRejected.Error(), "")
	if fix == nil || fix.Field != "codeBuddyApiKey" || fix.HelpURL != "https://www.codebuddy.ai/profile/keys" {
		t.Fatalf("fix = %+v", fix)
	}
	steps := strings.Join(fix.Steps, "\n")
	for _, want := range []string{"https://www.codebuddy.ai/profile/keys", "https://copilot.tencent.com/profile/", "https://tencent.sso.copilot.tencent.com/profile/keys", "网络环境", "第三方"} {
		if !strings.Contains(steps, want) {
			t.Fatalf("CodeBuddy steps miss %q: %s", want, steps)
		}
	}
}

// The GitHub account rules must win over the generic Git Token rule, and a
// recorded credentialIssue picks the page without guessing.
func TestAssistantCredentialProblemGitHubAccountRules(t *testing.T) {
	raw := "repository checkout: fatal: Authentication failed"
	for _, text := range []string{
		"GitHub 账号 GitHub · alice 授权已过期，请重新连接。原始错误：" + raw,
		"运行责任人未连接可用的 GitHub 账号，无法访问 acme/api。原始错误：" + raw,
	} {
		fix := assistantCredentialProblem(text, "alice")
		if fix == nil || fix.Field != "gitHttpCredentials" {
			t.Fatalf("%q -> %+v", text, fix)
		}
	}
	noAccess := assistantCredentialProblem("GitHub 账号 GitHub · alice 无权访问 acme/api。原始错误："+raw, "alice")
	if noAccess == nil || noAccess.Field != "gitHttpCredentials" {
		t.Fatalf("no_access text -> %+v", noAccess)
	}
	repoFix := assistantCredentialFixFor("boom", &domain.CredentialIssue{
		Code: domain.GitAccountNoAccess, Host: "github.com", RepoPath: "acme/api",
		RepositoryID: "repo-8d1c", ProjectID: "proj-42",
	}, "alice")
	if repoFix == nil || repoFix.Field != "githubRepoAccount" || repoFix.Settings != "项目设置 → 仓库 → 我的账号" {
		t.Fatalf("repository issue -> %+v", repoFix)
	}
	personalFix := assistantCredentialFixFor("boom", &domain.CredentialIssue{
		Code: domain.GitAccountExpired, Host: "github.com", RepoPath: "acme/api",
	}, "alice")
	if personalFix == nil || personalFix.Field != "gitHttpCredentials" {
		t.Fatalf("expired issue -> %+v", personalFix)
	}
	// No issue: the existing regex path still answers.
	if fix := assistantCredentialFixFor("fatal: could not read Username for 'https://github.com'", nil, ""); fix == nil || fix.Field != "gitToken" {
		t.Fatalf("regex fallback -> %+v", fix)
	}
	// An unknown reason is not guessed at: the text rules win, and with no
	// matching text there is no fix to offer.
	if fix := assistantCredentialFixFor("GitHub 账号 GitHub · alice 授权已过期，请重新连接", &domain.CredentialIssue{
		Code: "something_new", Host: "github.com", RepoPath: "acme/api",
	}, "alice"); fix == nil || fix.Field != "gitHttpCredentials" {
		t.Fatalf("unknown code with matching text -> %+v", fix)
	}
	if fix := assistantCredentialFixFor("boom", &domain.CredentialIssue{
		Code: "something_new", Host: "github.com", RepoPath: "acme/api",
	}, "alice"); fix != nil {
		t.Fatalf("unknown code without matching text -> %+v", fix)
	}
}
