package httpapi

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strings"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

// chatSessionHeader names the conversation a browser-confirmed tool call was
// drafted in. The project operation checks write access before resolving the
// conversation and its current workspace.
const chatSessionHeader = "X-AgentFlow-Chat-Session"

type conversationSessionKey struct{}

func withConversationSession(ctx context.Context, sessionID string) context.Context {
	if strings.TrimSpace(sessionID) == "" {
		return ctx
	}
	return context.WithValue(ctx, conversationSessionKey{}, strings.TrimSpace(sessionID))
}

// conversationSessionFrom returns the conversation a browser-confirmed tool
// call was drafted in, or "" for ordinary API and MCP calls.
func conversationSessionFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(conversationSessionKey{}).(string)
	return id
}

// requestConversation returns the ordinary conversation of
// projectID a request was made from.
func requestConversation(d *deps, r *http.Request, userID int64, projectID string) (domain.AssistantSession, bool) {
	id := conversationSessionFrom(r.Context())
	if id == "" {
		id = strings.TrimSpace(r.Header.Get(chatSessionHeader))
	}
	if id == "" || userID == 0 {
		return domain.AssistantSession{}, false
	}
	session, ok := d.repo.AssistantSession(assistantStorageOwner(d.repo, id, userID), id)
	if !ok || session.Shared || session.RunID != "" || session.ProjectID != projectID {
		return domain.AssistantSession{}, false
	}
	return session, true
}

func dispatchConversationWorkspace(d *deps, r *http.Request, userID int64, projectID string) string {
	if projectID == "" {
		return ""
	}
	session, ok := requestConversation(d, r, userID, projectID)
	if !ok || session.WorkspaceRunID == "" || session.Archived {
		return ""
	}
	run, ok := d.repo.RunState(session.WorkspaceRunID)
	if !ok || !run.IsWorkspace() || !conversationMayBind(session, run, projectID) {
		return ""
	}
	return run.ID
}

// linkDispatchingConversation links the conversation an issue was dispatched
// from to that issue, so later turns offer Main Bot the issue's LOOP workspace.
func linkDispatchingConversation(d *deps, r *http.Request, userID int64, issue domain.Issue) {
	session, ok := requestConversation(d, r, userID, issue.ProjectID)
	if !ok || session.IssueID != "" {
		return
	}
	if _, err := d.repo.LinkAssistantSessionIssue(session.UserID, session.ID, issue.ID); err != nil {
		log.Printf("link conversation %s to dispatched issue %s: %v", session.ID, issue.ID, err)
	}
}

// borrowableSOPRun reports whether a top-level LOOP run of projectID can lend
// its workspace to an ordinary conversation.
func borrowableSOPRun(run domain.Run, projectID string) bool {
	return projectID != "" && run.ID != "" && !run.IsWorkspace() && !run.HistoricalGroup() && run.ExecutionContext.ParentRunID == "" && run.ExecutionContext.ProjectID == projectID
}

// ownWorkspaceRunIDs lists the workspaces conv opened itself. A workspace run
// bound before the list existed was necessarily opened by the conversation.
func ownWorkspaceRunIDs(conv domain.AssistantSession) []string {
	ids := append([]string{}, conv.OwnWorkspaceRunIDs...)
	if conv.WorkspaceRunID != "" && !slices.Contains(ids, conv.WorkspaceRunID) {
		ids = append(ids, conv.WorkspaceRunID)
	}
	return ids
}

// conversationMayBind reports whether conv may work in run: a workspace it
// opened that is still usable, or a top-level LOOP run of its project.
func conversationMayBind(conv domain.AssistantSession, run domain.Run, projectID string) bool {
	if run.IsPersonalWorkspace() && (conv.ProjectID != "" || conv.Shared || conv.RunID != "" || conv.UserID <= 0 || conv.UserID != run.ExecutionContext.ResponsibleUserID) {
		return false
	}
	if run.IsWorkspace() {
		return run.ExecutionContext.ProjectID == projectID && !domain.TerminalRunStatus(run.Status) &&
			slices.Contains(ownWorkspaceRunIDs(conv), run.ID)
	}
	return borrowableSOPRun(run, projectID)
}

// sopWorkspaceReadOnly reports whether conv is bound to a LOOP run whose
// workspace the speaker may not write: the turn then stays in platform mode.
func (d deps) sopWorkspaceReadOnly(c *gin.Context, conv domain.AssistantSession, projectID string, userID int64) bool {
	run, ok := d.repo.RunState(conv.WorkspaceRunID)
	return ok && !run.IsWorkspace() && !d.projectWriterAllowed(c, projectID, userID)
}

// loadTurnWorkspace starts a conversation turn in the workspace the
// conversation is bound to; Main Bot switches with workbench_workspace_open.
func loadTurnWorkspace(d *deps, s *AgentToolSession, conv domain.AssistantSession) {
	s.workspaceMu.Lock()
	defer s.workspaceMu.Unlock()
	s.workspaceRunID = ""
	if run, ok := d.repo.RunState(conv.WorkspaceRunID); ok && conversationMayBind(conv, run, s.ProjectID) {
		s.workspaceRunID = run.ID
	}
}

func lastMessageReferences(messages []assistantMessage) []domain.AssistantReference {
	if len(messages) == 0 {
		return nil
	}
	return messages[len(messages)-1].References
}

// turnIssues returns the issues of projectID the message mentions, then the
// conversation's linked issue, without duplicates.
func turnIssues(d *deps, projectID, linkedIssueID string, refs []domain.AssistantReference) []domain.Issue {
	ids := []string{}
	for _, ref := range refs {
		if ref.Type == "issue" {
			ids = append(ids, ref.ID)
		}
	}
	if linkedIssueID != "" {
		ids = append(ids, linkedIssueID)
	}
	issues := []domain.Issue{}
	seen := map[string]bool{}
	for _, id := range ids {
		if issue, ok := d.repo.Issue(id); ok && !seen[id] && issue.ProjectID == projectID {
			seen[id] = true
			issues = append(issues, issue)
		}
	}
	return issues
}

// issueSOPRun returns the newest LOOP run of an issue that can lend its
// workspace to a conversation of projectID.
func issueSOPRun(d *deps, projectID, issueID string) (domain.Run, bool) {
	run, ok := d.repo.LatestIssueSOPRun(issueID)
	return run, ok && borrowableSOPRun(run, projectID)
}

// Only bind a newly created chat requirement when its delivery was selected.
func setChatRequirementDelivery(issue *domain.Issue) {
	if !domain.IsRequirementWorkItem(*issue) || issue.WithoutSOP() ||
		strings.TrimSpace(issue.WorkflowID) != "" || strings.TrimSpace(issue.PlaybookID) != "" {
		return
	}
	if bindings := domain.NormalizeSOPBindings(issue.SOPBindings); len(bindings) > 0 {
		issue.WorkflowID = bindings[0].WorkflowID
		return
	}
	if strings.TrimSpace(issue.SOPMode) == "" {
		issue.SOPMode = domain.IssueSOPNone
	}
}
