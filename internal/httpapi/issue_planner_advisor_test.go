package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// Exercise the normal authenticated HTTP -> tool-free CLI -> preview ->
// confirmation path with an isolated CodeBuddy stream-json protocol peer.
// The API-only fixture persists the run without launching external workers.
func TestIssuePlannerModelProjectContextDraftAndReuse(t *testing.T) {
	f, in := planningFixture(t)
	cvBGiveCodeBuddyKey(t, &f)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	project, _ := f.s.Project("platform")
	project.OwnerID = f.user.ID
	project.Description = "ledger-project-brief"
	must(f.s.PutProject(project))
	for scope, text := range map[string]string{"platform": "project-convention-decimal", "": "personal-memory-should-not-leak"} {
		_, err := f.s.SaveMemory(t.Context(), f.user.ID, "", domain.MemoryInput{ProjectID: scope, Kind: "convention", Content: text, Confirmed: true})
		must(err)
	}
	dev, _ := f.s.Agent("developer")
	if len(dev.Skills) == 0 {
		t.Fatal("fixture role must bind a skill")
	}
	dev.Description = "ledger-skilled-implementer"
	dev.Prompt = "private-role-prompt"
	dev.ExecutorID = "codebuddy"
	must(f.s.PutAgent(dev))
	reviewer, _ := f.s.Agent("reviewer")
	reviewer.ExecutorID = "codebuddy"
	must(f.s.PutAgent(reviewer))
	must(f.s.PutAgent(domain.AgentDefinition{ID: "private-agent", Name: "out-of-scope-role", ProjectID: "other"}))
	must(f.s.PutEvoFinding(domain.EvoFinding{ID: "issue-planner-risk", ProjectID: "platform", AssetKind: domain.EvoAssetAgent, AssetID: "reviewer", Status: domain.EvoFindingOpen, Severity: "medium", Summary: "raw-rsi-trace-should-not-leak"}))
	base, _ := f.s.Workflow("plan-approved")
	must(f.s.PutIssue(domain.Issue{ID: "prior-issue", ProjectID: "platform", Title: "Previous delivery"}))
	must(f.s.PutRun(domain.Run{ID: "earlier-run", WorkflowID: base.ID, WorkflowSnapshot: base, Status: "succeeded", ExecutionContext: domain.TelemetryContext{ProjectID: "platform", IssueID: "prior-issue"}}))
	must(f.s.PutTask(domain.Task{ID: "earlier-task", WorkflowID: base.ID, IssueID: "prior-issue", RunID: "earlier-run", Status: "succeeded"}))
	dir := t.TempDir()
	exe := filepath.Join(dir, "codebuddy")
	inputPath := filepath.Join(dir, "requests")
	// Sandbox selection uses a separate helper and should not count as
	// planning. It must never obtain a valid workflow response from this peer.
	fixture := func(result string) {
		payload, err := json.Marshal(map[string]string{"type": "result", "result": result})
		must(err)
		script := fmt.Sprintf(`#!/bin/sh
for arg in "$@"; do input=$arg; done
if [ "$input" = -- ]; then input=$(cat); fi
case "$input" in *project-convention-decimal*) ;; *) exit 2 ;; esac
printf '%%s\n' "$input" >> %q
printf '%%s\n' '%s'
`, inputPath, payload)
		must(os.WriteFile(exe, []byte(script), 0700))
	}
	fixture(`{"buildRole":"developer","testRole":"reviewer","designRole":"reviewer"}`)
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", exe)
	call := func(path string, body, reply any, status int) {
		t.Helper()
		r := cvBRequest(t, f, "POST", "/api/issues/"+path, body, true)
		if r.Code != status {
			t.Fatalf("POST %s: %d want %d %.400s", path, r.Code, status, r.Body.String())
		}
		must(json.Unmarshal(r.Body.Bytes(), reply))
	}
	in.AI = true
	var plan issueLoopPreview
	call("planning-issue/loop-plan", in, &plan, 200)
	if plan.Source != "model" || plan.Request.AI || plan.Request.Digest == "" || plan.Draft == nil || len(plan.Draft.Nodes) != 5 || plan.Draft.Nodes[0].AgentID != "reviewer" || plan.Draft.Nodes[1].Type != "approval" || plan.Draft.Nodes[4].Type != "approval" {
		t.Fatalf("invalid model preview: source=%s blocker=%s", plan.Source, plan.Check.Blocker)
	}
	if _, ok := f.s.Workflow(plan.WorkflowID); ok {
		t.Fatal("draft persisted before review")
	}
	captured, err := os.ReadFile(inputPath)
	must(err)
	for _, part := range []string{"ledger-project-brief", "ledger-skilled-implementer", "project-convention-decimal", in.Goal, in.Acceptance, base.ID, dev.Skills[0], `"success":1`, `"RSIReview":true`} {
		if !strings.Contains(string(captured), part) {
			t.Errorf("missing planning input %q", part)
		}
	}
	for _, part := range []string{"personal-memory-should-not-leak", "private-role-prompt", "out-of-scope-role", "raw-rsi-trace-should-not-leak", f.user.CodeBuddyAPIKey} {
		if strings.Contains(string(captured), part) {
			t.Error("unnecessary private data reached model")
		}
	}
	plan.Request.Confirmed = true
	var task domain.Task
	call("planning-issue/dispatch", map[string]any{"workflowId": plan.WorkflowID, "plan": plan.Request}, &task, 201)
	saved, ok := f.s.Workflow(plan.WorkflowID)
	if !ok || len(saved.Nodes) != 5 || saved.Shared || saved.Status != "draft" || saved.ProjectID != "platform" || saved.Nodes[0].AgentID != "reviewer" || saved.Nodes[2].AgentID != "developer" || saved.Nodes[3].AgentID != "reviewer" {
		t.Fatal("model-selected assignments not saved as reviewed")
	}
	after, err := os.ReadFile(inputPath)
	must(err)
	if string(after) != string(captured) {
		t.Fatal("confirmation repeated planning")
	}
	must(f.s.PutIssue(domain.Issue{ID: "next-issue", Title: "Another ledger delivery", ProjectID: "platform", AssigneeUserID: f.user.ID, SkipDefaultRepository: true, Status: "todo"}))
	fixture(fmt.Sprintf(`{"workflowId":%q}`, saved.ID))
	var reuse issueLoopPreview
	call("next-issue/loop-plan", in, &reuse, 200)
	if reuse.Source != "model" || reuse.WorkflowID != saved.ID || reuse.Draft != nil || reuse.Request.Digest == "" {
		t.Fatalf("did not reuse saved draft: %s %s", reuse.Source, reuse.Check.Blocker)
	}
	reuse.Request.Confirmed = true
	var reused domain.Task
	call("next-issue/dispatch", map[string]any{"workflowId": reuse.WorkflowID, "plan": reuse.Request}, &reused, 201)
	run, ok := f.s.Run(reused.RunID)
	if !ok || run.WorkflowSnapshot.ID != saved.ID || run.WorkflowSnapshot.Revision != saved.Revision || run.ID == task.RunID {
		t.Fatal("wrong workflow revision or reused a previous run")
	}

	// The same CLI can suggest a team without selecting or starting another LOOP.
	must(f.s.PutIssue(domain.Issue{ID: "team-issue", Title: "Reconcile ledger exports", ProjectID: "platform", AssigneeUserID: f.user.ID, SkipDefaultRepository: true, Status: "todo"}))
	fixture(`{"buildRole":"developer","testRole":"reviewer","designRole":"reviewer"}`)
	in.Squad = true
	var team issueLoopPreview
	call("team-issue/loop-plan", in, &team, 200)
	if team.Source != "model" || !team.Request.Squad || team.Request.Digest == "" || len(team.Check.Steps) != 3 {
		t.Fatalf("invalid team preview %s %s", team.Source, team.Check.Blocker)
	}
	team.Request.Confirmed = true
	var assembled squadView
	call("team-issue/squad", map[string]any{"action": "assemble", "revision": team.SquadRevision, "plan": team.Request}, &assembled, 200)
	if assembled.Squad == nil || len(assembled.Tasks) != 3 || assembled.Tasks[0].AgentID != "reviewer" || assembled.Tasks[1].AgentID != "developer" || assembled.Tasks[2].AgentID != "reviewer" || assembled.Tasks[0].Status != "running" || assembled.Tasks[1].Status != "blocked" || f.s.IssueHasTask("team-issue") {
		t.Fatal("team assignments did not match the model preview")
	}
}
