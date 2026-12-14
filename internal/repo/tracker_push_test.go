package repo

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestTrackerPushLease(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	verifyTrackerPushLease(t, s, s)
}

func TestTrackerPushLeaseMySQL(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN not set")
	}
	s, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	peer, err := OpenExisting(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	verifyTrackerPushLease(t, s, peer)
}

func verifyTrackerPushLease(t *testing.T, s, peer *Store) {
	project := fmt.Sprintf("trk-%d", time.Now().UnixNano())
	if err := s.PutUser(domain.User{LoginName: project}); err != nil {
		t.Fatal(err)
	}
	actor, found := s.UserByLoginName(project)
	if !found {
		t.Fatal("missing fixture actor")
	}
	defer s.DB.Where("id = ?", actor.ID).Delete(&userRow{})
	defer s.DB.Where("id = ?", project).Delete(&projectRow{})
	defer s.DB.Where("project_id = ?", project).Delete(&projectMemberRow{})
	defer s.DB.Where("project_id = ?", project).Delete(&issueRow{})
	defer s.DB.Where("project_id = ?", project).Delete(&trackerPushRow{})
	if err := s.PutProject(domain.Project{ID: project, Name: "Tracker", OwnerID: actor.ID}); err != nil {
		t.Fatal(err)
	}
	issue := domain.Issue{ProjectID: project, Source: "jira", ID: "jira-" + project, Title: "original", Status: "backlog", ExternalRef: &domain.ExternalRef{ExternalID: "APP-1", Source: "jira", JiraUpdatedAt: time.Now().UTC(), SourceContentHash: domain.TrackerBodyHash("original", "")}}
	if _, err := s.ImportJira(t.Context(), project, actor, []domain.Issue{issue}); err != nil {
		t.Fatal(err)
	}
	saved, _ := s.Issue(issue.ID)
	saved.Title = "confirmed change"
	if err := s.PutIssue(saved); err != nil {
		t.Fatal(err)
	}
	saved, _ = s.Issue(issue.ID)
	revision := strings.Repeat("0", 64)
	lease, err := s.BeginTrackerPush(t.Context(), saved, actor, revision)
	if err != nil || lease == 0 {
		t.Fatal("lease failed", err)
	}
	if _, err := peer.BeginTrackerPush(t.Context(), saved, actor, revision); err != ErrTrackerBusy {
		t.Fatal("duplicate lease", err)
	}
	if err := peer.DeleteIssue(issue.ID); err != ErrIssueBusy {
		t.Fatal("deletion during write", err)
	}
	later, _ := s.Issue(issue.ID)
	later.Title = "newer local edit"
	if err := s.PutIssue(later); err != nil {
		t.Fatal(err)
	}
	remote := saved
	ref := *saved.ExternalRef
	ref.JiraUpdatedAt = ref.JiraUpdatedAt.Add(time.Minute)
	ref.SourceContentHash = domain.TrackerBodyHash(saved.Title, saved.Description)
	remote.ExternalRef = &ref
	if err := s.FinishTrackerPush(t.Context(), saved, actor, lease, remote, false); err != ErrTrackerChanged {
		t.Fatal("missing concurrent edit warning", err)
	}
	current, _ := s.Issue(issue.ID)
	if current.Title != later.Title || current.ExternalRef.SourceContentHash != ref.SourceContentHash {
		t.Fatal("concurrent local update or remote watermark lost")
	}
	if _, err := peer.BeginTrackerPush(t.Context(), saved, actor, revision); err != ErrTrackerChanged {
		t.Fatal("stale lease accepted", err)
	}
	if err := s.FinishTrackerPush(t.Context(), saved, actor, lease, remote, false); err != ErrTrackerChanged {
		t.Fatal("lease replayed", err)
	}
	if err := s.DeleteIssue(issue.ID); err != nil {
		t.Fatal("lease not released", err)
	}
}
