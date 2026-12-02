package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"agentflow/internal/domain"
)

func TestRunCompletionsFollowConversationVisibility(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	owner := domain.User{ID: 230, LoginName: "completion-owner"}
	member := domain.User{ID: 231, LoginName: "completion-member"}
	outsider := domain.User{ID: 232, LoginName: "completion-outsider"}
	for _, user := range []domain.User{owner, member, outsider} {
		if err := f.s.PutUser(user); err != nil {
			t.Fatal(err)
		}
	}
	project := domain.Project{ID: "completion-test", Name: "Completions", OwnerID: owner.ID, Members: []domain.ProjectMember{{UserID: member.ID, Role: "member"}}}
	if err := f.s.PutProject(project); err != nil {
		t.Fatal(err)
	}
	sessions := map[string]domain.AssistantSession{
		"completion-team":     {ID: "completion-team", ProjectID: project.ID, Title: "team"},
		"completion-designer": {ID: "completion-designer", ProjectID: project.ID, Title: "designer", Source: domain.AssistantSourceSOPDesigner},
		"completion-personal": {ID: "completion-personal", Title: "personal"},
	}
	for _, session := range sessions {
		if err := f.s.PutAssistantSession(owner.ID, session); err != nil {
			t.Fatal(err)
		}
	}
	get := func(user domain.User, sessionID string) int {
		t.Helper()
		req := authedRequest(t, httptest.NewRequest(http.MethodGet, "/api/assistant/sessions/"+sessionID+"/run-completions", nil), user)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		return rec.Code
	}
	for _, tc := range []struct {
		user    domain.User
		session string
		want    int
	}{
		{owner, "completion-team", http.StatusOK},
		{owner, "completion-designer", http.StatusOK},
		{owner, "completion-personal", http.StatusOK},
		{member, "completion-team", http.StatusOK},
		{member, "completion-designer", http.StatusNotFound},
		{member, "completion-personal", http.StatusNotFound},
		{outsider, "completion-team", http.StatusNotFound},
	} {
		if got := get(tc.user, tc.session); got != tc.want {
			t.Errorf("%s reading %s: status %d, want %d", tc.user.LoginName, tc.session, got, tc.want)
		}
	}
}
