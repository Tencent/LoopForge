package httpapi

import (
	"agentflow/internal/domain"
	"encoding/json"
	"strings"
	"testing"
)

func TestApprovalBadgeScopeAndProjection(t *testing.T) {
	s, client, admin, member := platformSettingsFixture(t)
	user, _ := s.UserByLoginName("member")
	owner, _ := s.UserByLoginName("owner")
	for _, p := range []domain.Project{{ID: "mine", OwnerID: user.ID}, {ID: "hidden", OwnerID: owner.ID}, {ID: "open"}} {
		if err := s.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.PutIssue(domain.Issue{ID: "legacy-issue", ProjectID: "mine", Title: "private-text"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"legacy", "hidden", "open", "mine", "personal", "foreign", "workspace", "group", "replay", "align", "frozen", "done"} {
		r := domain.Run{ID: id, Status: "waiting", Input: "private-text", ExecutionContext: domain.TelemetryContext{ProjectID: "mine"}}
		switch id {
		case "legacy":
			r.ExecutionContext = domain.TelemetryContext{IssueID: "legacy-issue"}
			r.WorkflowSnapshot.Nodes = []domain.WorkflowNode{{ID: "gate", Type: "approval", NodePrompt: "private-text", Approvers: &domain.NodeApprovers{UserIDs: []int64{user.ID}}}}
			r.Nodes = map[string]*domain.NodeRun{"gate": {NodeID: "gate", Status: "waiting_approval", Output: "private-text"}}
		case "hidden", "open":
			r.ExecutionContext.ProjectID = id
		case "mine":
			r.PauseRequested = true
		case "personal":
			r.ExecutionContext = domain.TelemetryContext{ResponsibleUserID: user.ID}
		case "foreign":
			r.ExecutionContext = domain.TelemetryContext{ResponsibleUserID: owner.ID}
		case "workspace":
			r.Kind = domain.RunKindWorkspace
		case "group":
			r.WorkflowSnapshot.CollaborationMode = "group"
		case "replay":
			r.ExecutionContext.Purpose = domain.RunPurposeEvolutionReplay
		case "align":
			r.WorkflowID = domain.BaselineAlignWorkflowID
		case "frozen":
			r.WorkflowSnapshot.ID = domain.BaselineAlignWorkflowID
		case "done":
			r.Status = "succeeded"
		}
		if err := s.PutRun(r); err != nil {
			t.Fatal(err)
		}
	}
	const path = "/api/approvals/badge"
	w := client.call(member, "GET", path, "", "")
	var rows []domain.Run
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &rows) != nil || len(rows) != 4 || strings.Contains(w.Body.String(), "private-text") {
		t.Fatalf("member badge %d %s", w.Code, w.Body.String())
	}
	seen := map[string]domain.Run{}
	for _, r := range rows {
		seen[r.ID] = r
	}
	g := seen["legacy"].Nodes["gate"]
	if seen["legacy"].ExecutionContext.ProjectID != "mine" || g == nil || !g.Approvers.Allows(user.ID, domain.Project{}, 0) || !seen["mine"].PauseRequested || seen["open"].ID == "" || seen["personal"].ID == "" {
		t.Fatalf("lost assignments %s", w.Body.String())
	}
	w = client.call(admin, "GET", path, "", "")
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &rows) != nil || len(rows) != 6 {
		t.Fatalf("admin badge %d %s", w.Code, w.Body.String())
	}
}
