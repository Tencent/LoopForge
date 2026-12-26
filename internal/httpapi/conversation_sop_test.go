package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
)

func TestConversationSOPDispatchUsesBoundWorkspace(t *testing.T) {
	type runnerAccess int
	const (
		ownerShared runnerAccess = iota
		ownerAfterUnshare
		borrowerShared
		borrowerAfterUnshare
	)
	const startBody = `{"projectId":"workbench","workflowId":"handoff-sop"}`
	const dispatchPath = "/api/issues/handoff-issue/dispatch"
	for _, tc := range []struct {
		name, path, body string
		native, share    bool
		access           runnerAccess
	}{
		{"confirmed issue dispatch", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"issues_dispatch","arguments":{"path":{"id":"handoff-issue"}}}}`, false, true, ownerShared},
		{"automatic issue dispatch", dispatchPath, `{}`, true, true, ownerShared},
		{"direct LOOP start", "/api/runs", startBody, false, true, ownerShared},
		{"ordinary issue dispatch", dispatchPath, `{}`, false, false, ownerShared},
		{"owner LOOP start after unsharing", "/api/runs", startBody, false, true, ownerAfterUnshare},
		{"owner issue dispatch after unsharing", dispatchPath, `{}`, false, true, ownerAfterUnshare},
		{"borrower LOOP start", "/api/runs", startBody, false, true, borrowerShared},
		{"borrower issue dispatch", dispatchPath, `{}`, false, true, borrowerShared},
		{"revoked LOOP start", "/api/runs", startBody, false, true, borrowerAfterUnshare},
		{"revoked issue dispatch", dispatchPath, `{}`, false, true, borrowerAfterUnshare},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, user, _ := chatSandboxFixture(t)
			h.engine.ConfigureExecution("api", "api", 30*time.Second, false)
			if tc.path != "/api/runs" {
				setTestDispatchRepository(t, h.repo, "workbench")
			}
			wf := domain.WorkflowDefinition{
				ID: "handoff-sop", Name: "LOOP", ProjectID: "workbench", SandboxProfileID: repo.TestNativeSandboxID,
				Nodes: []domain.WorkflowNode{{ID: "check", Name: "Check", Type: "command", Command: "true"}},
			}
			if err := h.repo.PutWorkflow(wf); err != nil {
				t.Fatal(err)
			}
			issue := domain.Issue{ID: "handoff-issue", Title: "Fix", ProjectID: wf.ProjectID, WorkflowID: wf.ID, AssigneeUserID: user.ID}
			if err := h.repo.PutIssue(issue); err != nil {
				t.Fatal(err)
			}
			// Keep the caller and their project permissions unchanged. Only the
			// machine owner and the presence of a sharing grant vary.
			runner := domain.Runner{ID: "conversation-machine", OwnerUserID: user.ID, Status: domain.RunnerStatusOnline, RunnerVersion: domain.RunnerVersionConversationSOPWorkspace}
			if tc.access == borrowerShared || tc.access == borrowerAfterUnshare {
				machineOwner, err := h.repo.CreateLocalAccount("machine-owner", "test-password", false)
				if err != nil {
					t.Fatal(err)
				}
				project, ok := h.repo.Project(wf.ProjectID)
				if !ok {
					t.Fatal("workbench project missing")
				}
				project.Members = append(project.Members, domain.ProjectMember{UserID: machineOwner.ID, Role: domain.ProjectRoleMember})
				if err := h.repo.PutProject(project); err != nil {
					t.Fatal(err)
				}
				runner.OwnerUserID = machineOwner.ID
			}
			if err := h.repo.PutRunner(runner); err != nil {
				t.Fatal(err)
			}
			if err := h.repo.SetRunnerSharedProjects(runner.ID, runner.OwnerUserID, []string{wf.ProjectID}); err != nil {
				t.Fatal(err)
			}
			owner, err := h.engine.StartConversationWorkspace("Conversation", domain.TelemetryContext{
				ProjectID: wf.ProjectID, ResponsibleUserID: user.ID, ExecutionPinned: true, ExecutionRunnerID: runner.ID,
			}, "business")
			if err != nil {
				t.Fatal(err)
			}
			const sessionID = "handoff-chat"
			if err := h.repo.PutAssistantSession(user.ID, domain.AssistantSession{
				ID: sessionID, ProjectID: wf.ProjectID, WorkspaceRunID: owner.ID, OwnWorkspaceRunIDs: []string{owner.ID},
			}); err != nil {
				t.Fatal(err)
			}
			if tc.access == ownerAfterUnshare || tc.access == borrowerAfterUnshare {
				if err := h.repo.SetRunnerSharedProjects(runner.ID, runner.OwnerUserID, nil); err != nil {
					t.Fatal(err)
				}
			}
			api := New(h.repo, h.engine, tracker.NewService(), "", "")
			c, rec := workbenchContext(user, http.MethodPost, tc.path, bytes.NewBufferString(tc.body))
			if tc.native {
				ctx := withConversationSession(context.Background(), sessionID)
				assistant := &assistantHandlers{deps: h.deps, api: api}
				_, err := assistant.callAssistantPlatform(withAssistantExecMode(ctx, assistantExecMode{AutoWrite: true}), user, wf.ProjectID,
					assistantMCPCall{Tool: "issues_dispatch", Arguments: map[string]any{"id": issue.ID}})
				if err != nil {
					t.Fatal(err)
				}
			} else {
				if tc.share {
					c.Request.Header.Set(chatSessionHeader, sessionID)
				}
				api.ServeHTTP(rec, c.Request)
				if tc.access == borrowerAfterUnshare {
					if rec.Code != http.StatusForbidden || !bytes.Contains(rec.Body.Bytes(), []byte(repo.ErrRunnerProjectDenied.Error())) {
						t.Fatalf("dispatch with revoked runner access returned %d: %s", rec.Code, rec.Body)
					}
				} else if rec.Code < 200 || rec.Code >= 300 || bytes.Contains(rec.Body.Bytes(), []byte(`"isError":true`)) {
					t.Fatalf("dispatch returned %d: %s", rec.Code, rec.Body.String())
				}
			}
			var sop domain.Run
			for _, run := range h.repo.Runs() {
				if run.WorkflowID == wf.ID {
					sop = run
				}
			}
			if tc.access == borrowerAfterUnshare {
				if sop.ID != "" || h.repo.IssueHasTaskForWorkflow(issue.ID, wf.ID) {
					t.Fatal("dispatch with revoked runner access left a run or task")
				}
				return
			}
			if sop.ID == "" {
				t.Fatal("LOOP was not started")
			}
			if !tc.share {
				if sop.ExecutionContext.WorkspaceRunID != "" || h.engine.RunExecutionRunner(sop) != "" {
					t.Fatalf("ordinary dispatch shared a workspace: %+v", sop.ExecutionContext)
				}
				return
			}
			if sop.ExecutionContext.WorkspaceRunID != owner.ID || h.engine.RunExecutionRunner(sop) != runner.ID {
				t.Fatalf("LOOP did not use workspace %s on %s: %+v", owner.ID, runner.ID, sop.ExecutionContext)
			}
			var wantPrivateOwner int64
			if tc.access == ownerAfterUnshare {
				wantPrivateOwner = user.ID
			}
			if got := sop.ExecutionContext.PrivateRunnerOwnerID; got != wantPrivateOwner {
				t.Fatalf("private runner owner = %d, want %d", got, wantPrivateOwner)
			}
			if sop.WorkflowSnapshot.SandboxProfileID != wf.SandboxProfileID {
				t.Fatalf("LOOP sandbox was replaced by %s", sop.WorkflowSnapshot.SandboxProfileID)
			}
			if err := h.deleteConversation(user.ID, sessionID); err != nil {
				t.Fatal(err)
			}
			if !h.repo.RunExists(owner.ID) {
				t.Fatal("conversation deletion removed a workspace still used by its LOOP")
			}
		})
	}
}
