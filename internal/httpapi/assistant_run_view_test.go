package httpapi

import (
	"encoding/json"
	"fmt"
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

func TestAssistantRunListKeepsFilteredPageAndPagingHint(t *testing.T) {
	runs := make([]domain.Run, 0, 35)
	for i := 0; i < 35; i++ {
		run := diagnosisTestRun()
		run.ID = "run-paged-" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		run.Status = "failed"
		runs = append(runs, run)
	}
	raw, err := json.Marshal(runListPage{Items: runs, Total: 60, Offset: 30, Limit: 35, HasMore: true})
	if err != nil {
		t.Fatal(err)
	}
	out := (&assistantHandlers{}).assistantRunResult("runs_list", raw)
	var list struct {
		Total   int                 `json:"total"`
		Shown   int                 `json:"shown"`
		Offset  int                 `json:"offset"`
		Limit   int                 `json:"limit"`
		HasMore bool                `json:"hasMore"`
		Note    string              `json:"note"`
		Runs    []assistantRunBrief `json:"runs"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		t.Fatalf("not a paged assistant result: %v: %s", err, out)
	}
	if list.Total != 60 || list.Shown != 35 || len(list.Runs) != 35 || list.Offset != 30 || list.Limit != 35 || !list.HasMore {
		t.Fatalf("list = %+v", list)
	}
	if !strings.Contains(list.Note, "offset") {
		t.Fatalf("paging hint missing: %q", list.Note)
	}
}

func TestAssistantRunListAcceptsLegacyNull(t *testing.T) {
	for _, op := range []string{"runs_list", "issues_runs_list"} {
		out := (&assistantHandlers{}).assistantRunResult(op, []byte(" null "))
		var list struct {
			Total *int
			Shown *int
			Runs  []assistantRunBrief
		}
		if err := json.Unmarshal(out, &list); err != nil || list.Total == nil || *list.Total != 0 ||
			list.Shown == nil || *list.Shown != 0 || list.Runs == nil || len(list.Runs) != 0 {
			t.Fatalf("%s legacy null result: %s (%v)", op, out, err)
		}
	}
}

func TestAssistantRunListGatewayContinuesAfterOutputCropping(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const count = 150
	base := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for i := range count {
		ts := base.Add(time.Duration(i) * time.Minute)
		run := domain.Run{
			ID: fmt.Sprintf("run-%03d", i), WorkflowID: "large-page", Status: "failed",
			WorkflowSnapshot: domain.WorkflowDefinition{ID: "large-page", Name: "Regression coverage for failed runs"},
			CreatedAt:        ts, UpdatedAt: ts,
			ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID},
			Nodes:            map[string]*domain.NodeRun{},
		}
		for j := range 3 {
			id := fmt.Sprintf("check-%d", j)
			run.Nodes[id] = &domain.NodeRun{NodeID: id, Status: "failed", Error: strings.Repeat("业务错误", 45)}
		}
		if err := f.s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	gw := &agentToolGateway{deps: &deps{repo: f.s, engine: f.e, api: f.h}}
	session := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "platform", User: f.user, UserID: f.user.ID}
	tool := agentToolDescriptor{Kind: "agentflow", UpstreamName: "runs_list"}
	for _, filterByID := range []bool{false, true} {
		name := "unfiltered"
		query := map[string]any{"workflowId": "large-page", "status": "failed", "limit": count}
		var expected []string
		for i := count - 1; i >= 0; i-- {
			if !filterByID || i%2 == 0 {
				expected = append(expected, fmt.Sprintf("run-%03d", i))
			}
		}
		if filterByID {
			name = "sparse IDs"
			query["ids"] = strings.Join(expected, ",") + ",run-missing, " + expected[0]
		}
		t.Run(name, func(t *testing.T) {
			offset := 0
			for pageIndex := 0; pageIndex < len(expected); pageIndex++ {
				query["offset"] = offset
				text, err := gw.dispatch(t.Context(), session, tool, map[string]any{"query": query})
				if err != nil {
					t.Fatal(err)
				}
				type result struct {
					Total, Shown, Offset, NextOffset int
					HasMore                          bool
					Runs                             []assistantRunBrief
				}
				var page result
				if len(text) > assistantToolResultBudget {
					t.Fatalf("oversized page: %d bytes", len(text))
				}
				if err := json.Unmarshal([]byte(text), &page); err != nil {
					t.Fatal(err)
				}
				if page.Shown == 0 {
					var cropped struct {
						Notice string
						Result result
					}
					if err := json.Unmarshal([]byte(text), &cropped); err != nil {
						t.Fatal(err)
					}
					page = cropped.Result
					if !strings.Contains(cropped.Notice, fmt.Sprintf("offset=%d", page.NextOffset)) || page.Shown >= len(expected) {
						t.Fatalf("first page should be cropped with a continuation hint: %q, shown=%d", cropped.Notice, page.Shown)
					}
				} else if pageIndex == 0 {
					t.Fatal("expected the first page to be cropped")
				}
				if page.Total != len(expected) || page.Offset != offset || page.Shown <= 0 || page.Shown != len(page.Runs) ||
					page.HasMore != (offset+page.Shown < len(expected)) {
					t.Fatalf("inconsistent pagination: total=%d offset=%d shown=%d actual=%d more=%v", page.Total, page.Offset, page.Shown, len(page.Runs), page.HasMore)
				}
				for i, run := range page.Runs {
					if want := expected[offset+i]; run.ID != want {
						t.Fatalf("run at %d = %q, want %q", offset+i, run.ID, want)
					}
				}
				offset += page.Shown
				if !page.HasMore {
					if offset != len(expected) {
						t.Fatalf("only recovered %d of %d runs", offset, len(expected))
					}
					return
				}
				if page.NextOffset != offset {
					t.Fatalf("next offset = %d, want %d", page.NextOffset, offset)
				}
			}
			t.Fatal("pagination did not complete")
		})
	}
}

func TestAssistantRunListGatewayRetriesOversizedFirstItem(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	const workflowID = "oversized-run"
	base := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for i := range 2 {
		ts := base.Add(time.Duration(i) * time.Minute)
		run := domain.Run{
			ID: fmt.Sprintf("run-oversized-%d", i), WorkflowID: workflowID, Status: "failed",
			WorkflowSnapshot: domain.WorkflowDefinition{ID: workflowID, Name: "Oversized run"},
			CreatedAt:        ts, UpdatedAt: ts,
			ExecutionContext: domain.TelemetryContext{ProjectID: "platform", ResponsibleUserID: f.user.ID},
			Nodes:            map[string]*domain.NodeRun{},
		}
		if i == 0 {
			for j := range 300 {
				id := fmt.Sprintf("check-%d", j)
				run.Nodes[id] = &domain.NodeRun{NodeID: id, Status: "failed", Error: strings.Repeat("业务错误", 45)}
			}
		}
		if err := f.s.PutRun(run); err != nil {
			t.Fatal(err)
		}
	}
	gw := &agentToolGateway{deps: &deps{repo: f.s, engine: f.e, api: f.h}}
	session := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "platform", User: f.user, UserID: f.user.ID}
	tool := agentToolDescriptor{Kind: "agentflow", UpstreamName: "runs_list"}
	query := map[string]any{"workflowId": workflowID, "limit": 1, "offset": 1}
	args := map[string]any{"query": query}
	text, err := gw.dispatch(t.Context(), session, tool, args)
	if err != nil {
		t.Fatal(err)
	}
	if len(text) > assistantToolResultBudget {
		t.Fatalf("oversized page: %d bytes", len(text))
	}
	type runPage struct {
		Total, Shown, Offset, Limit int
		NextOffset, RetryOffset     *int
		HasMore                     bool
		Runs                        []assistantRunBrief
	}
	var cropped struct {
		Notice string
		Result runPage
	}
	if err := json.Unmarshal([]byte(text), &cropped); err != nil {
		t.Fatal(err)
	}
	page := cropped.Result
	if page.Total != 2 || page.Shown != 0 || page.Offset != 1 || page.Limit != 1 ||
		page.Runs == nil || len(page.Runs) != 0 || !page.HasMore || page.NextOffset != nil ||
		page.RetryOffset == nil || *page.RetryOffset != 1 || !strings.Contains(cropped.Notice, "fields=id,status") {
		t.Fatalf("expected a retry hint for the same offset: %s", text)
	}

	query["fields"] = "id,status"
	query["offset"] = *page.RetryOffset
	text, err = gw.dispatch(t.Context(), session, tool, args)
	if err != nil {
		t.Fatal(err)
	}
	var retry runPage
	if err := json.Unmarshal([]byte(text), &retry); err != nil {
		t.Fatal(err)
	}
	if retry.Offset != 1 || retry.Shown != 1 || retry.HasMore || len(retry.Runs) != 1 ||
		retry.Runs[0].ID != "run-oversized-0" || retry.Runs[0].Status != "failed" {
		t.Fatalf("expected the original run at offset 1: %s", text)
	}
}
