package repo

import (
	"fmt"
	"os"
	"testing"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

func TestReviewProjectJoinRequestChecksLockedProject(t *testing.T) {
	for _, tc := range []struct {
		name     string
		change   func(*Store, domain.Project) error
		reviewer int64
		admin    bool
		approve  bool
		role     string
		want     apperr.Kind
		// settled is the role recorded when the change itself already granted
		// access, which closes the request before anyone reviews it.
		settled string
	}{
		{name: "already viewer", reviewer: 10, approve: true, role: "member", want: apperr.Conflict, settled: "viewer",
			change: func(s *Store, p domain.Project) error {
				p.Members = append(p.Members, domain.ProjectMember{UserID: 30, Role: "viewer"})
				return s.PutProject(p)
			}},
		{name: "already owner", reviewer: 10, admin: true, approve: true, role: "member", want: apperr.Conflict, settled: "member",
			change: func(s *Store, p domain.Project) error { p.OwnerID = 30; return s.PutProject(p) }},
		{name: "archived approval", reviewer: 10, admin: true, approve: true, role: "member", want: apperr.NotFound,
			change: func(s *Store, p domain.Project) error { now := time.Now(); return s.SetProjectArchived(p.ID, &now, 10) }},
		{name: "archived rejection", reviewer: 10, role: "member", want: apperr.NotFound,
			change: func(s *Store, p domain.Project) error { now := time.Now(); return s.SetProjectArchived(p.ID, &now, 10) }},
		{name: "revoked maintainer approval", reviewer: 20, approve: true, role: "member", want: apperr.Forbidden,
			change: func(s *Store, p domain.Project) error { p.Members[0].Role = "member"; return s.PutProject(p) }},
		{name: "revoked maintainer rejection", reviewer: 20, role: "member", want: apperr.Forbidden,
			change: func(s *Store, p domain.Project) error { p.Members[0].Role = "member"; return s.PutProject(p) }},
		{name: "previous owner", reviewer: 10, approve: true, role: "member", want: apperr.Forbidden,
			change: func(s *Store, p domain.Project) error { p.OwnerID = 40; return s.PutProject(p) }},
		{name: "maintainer cannot promote", reviewer: 20, approve: true, role: "maintainer", want: apperr.Forbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := OpenTest()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(s.Close)
			if err := s.PutProject(domain.Project{ID: "p", Name: "P", OwnerID: 10,
				Members: []domain.ProjectMember{{UserID: 20, Role: "maintainer"}}}); err != nil {
				t.Fatal(err)
			}
			req, err := s.CreateProjectJoinRequest("p", 30, "member", "")
			if err != nil {
				t.Fatal(err)
			}
			p, _ := s.Project("p")
			if tc.change != nil {
				if err := tc.change(s, p); err != nil {
					t.Fatal(err)
				}
			}
			before, _ := s.Project("p")
			_, err = s.ReviewProjectJoinRequest(req.ID, tc.reviewer, tc.admin, tc.approve, tc.role)
			if app, ok := apperr.As(err); !ok || app.Kind != tc.want {
				t.Fatalf("want error kind %v, got %v", tc.want, err)
			}
			stored, _ := s.ProjectJoinRequest(req.ID)
			if tc.settled != "" {
				if stored.Status != domain.JoinRequestApproved || stored.ReviewerID != 0 || stored.ReviewedAt == nil || stored.Role != tc.settled {
					t.Fatalf("request not settled by the membership change: %+v", stored)
				}
			} else if stored.Status != domain.JoinRequestPending || stored.ReviewerID != 0 || stored.ReviewedAt != nil || stored.Role != "member" {
				t.Fatalf("failed review changed request: %+v", stored)
			}
			after, _ := s.Project("p")
			if after.MembersVersion != before.MembersVersion {
				t.Fatalf("failed review changed membership: %+v", after.Members)
			}
		})
	}
}

func TestProjectMembersVersionProtectsReplacement(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutProject(domain.Project{ID: "p", Name: "P", OwnerID: 10,
		Members: []domain.ProjectMember{{UserID: 20, Role: "maintainer"}}}); err != nil {
		t.Fatal(err)
	}
	stale, _ := s.Project("p")
	listed := s.Projects()
	for _, p := range listed {
		if p.ID == stale.ID && p.MembersVersion != stale.MembersVersion {
			t.Fatal("list and detail must expose the same snapshot token")
		}
	}
	req, err := s.CreateProjectJoinRequest("p", 30, "member", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReviewProjectJoinRequest(req.ID, 20, false, true, "viewer"); err != nil {
		t.Fatal(err)
	}
	stale.Description = "old draft"
	if err := s.PutProject(stale); err == nil {
		t.Fatal("stale member replacement was accepted")
	}
	fresh, _ := s.Project("p")
	if domain.ProjectMemberRole(fresh, 30) != "viewer" || fresh.Description != "" || fresh.MembersVersion == stale.MembersVersion {
		t.Fatalf("stale draft changed the project: %+v", fresh)
	}
	unversioned := fresh
	unversioned.MembersVersion = ""
	unversioned.Members = []domain.ProjectMember{}
	if err := s.PutProject(unversioned); err == nil {
		t.Fatal("member replacement without a snapshot token was accepted")
	}
	// Settings-only writes read the roster inside the write transaction.
	if err := s.PutProject(domain.Project{ID: "p", Name: "P", Description: "new description"}); err != nil {
		t.Fatal(err)
	}
	current, _ := s.Project("p")
	if current.MembersVersion != fresh.MembersVersion || domain.ProjectMemberRole(current, 30) != "viewer" {
		t.Fatal("settings-only save changed membership")
	}
	// A current token still permits intentional role changes and removals.
	current.Members = []domain.ProjectMember{{UserID: 20, Role: "member"}}
	if err := s.PutProject(current); err != nil {
		t.Fatal(err)
	}
	current, _ = s.Project("p")
	if domain.ProjectMemberRole(current, 30) != "" || domain.ProjectMemberRole(current, 20) != "member" {
		t.Fatalf("intentional member replacement failed: %+v", current.Members)
	}
	if err := s.PutProject(fresh); err == nil {
		t.Fatal("stale roles could overwrite a current member edit")
	}
}

// Adding an applicant from the members list (or making them owner) grants the
// access they asked for, so their pending request must not stay in the review
// queue where approving it can only fail.
func TestProjectSaveSettlesPendingJoinRequestsOfGrantedUsers(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutProject(domain.Project{ID: "p", Name: "P", OwnerID: 10}); err != nil {
		t.Fatal(err)
	}
	added, err := s.CreateProjectJoinRequest("p", 30, "member", "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateProjectJoinRequest("p", 40, "viewer", "")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := s.CreateProjectJoinRequest("p", 50, "member", "")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.Project("p")
	p.Members = append(p.Members, domain.ProjectMember{UserID: 30, Role: "viewer"})
	if err := s.PutProject(p); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProjectJoinRequest(added.ID); got.Status != domain.JoinRequestApproved || got.Role != "viewer" || got.ReviewedAt == nil || got.ReviewerID != 0 {
		t.Fatalf("added member's request = %+v, want approved as viewer", got)
	}
	if got, _ := s.ProjectJoinRequest(other.ID); got.Status != domain.JoinRequestPending || got.Role != "viewer" {
		t.Fatalf("unrelated request changed: %+v", got)
	}
	pending, err := s.ProjectJoinRequests([]string{"p"}, 0, domain.JoinRequestPending)
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending after add = %+v (%v), want requests of users 40 and 50", pending, err)
	}

	p, _ = s.Project("p")
	p.OwnerID = 50
	if err := s.PutProject(p); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProjectJoinRequest(owner.ID); got.Status != domain.JoinRequestApproved || got.Role != "member" {
		t.Fatalf("new owner's request = %+v, want approved", got)
	}

	// Removing the member later must not leave a request that re-adds them;
	// they can ask again instead.
	p, _ = s.Project("p")
	p.Members = []domain.ProjectMember{}
	if err := s.PutProject(p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReviewProjectJoinRequest(added.ID, 50, false, true, "member"); err == nil {
		t.Fatal("settled request was approved again after the member was removed")
	}
	if p, _ := s.Project("p"); p.HasMember(30) {
		t.Fatalf("removed member re-added: %+v", p.Members)
	}
	if _, err := s.CreateProjectJoinRequest("p", 30, "member", "again"); err != nil {
		t.Fatalf("removed member cannot apply again: %v", err)
	}
}

// A project save locks the project row and then settles the applicant's
// pending request, so reviewing that request must take the locks in the same
// order. Hold the project lock, let a review start, and settle the request the
// way a save does: with the request locked first the two transactions
// deadlock and one of them fails with MySQL error 1213.
func TestReviewJoinRequestLocksProjectBeforeRequestOnMySQL(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	st, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	seq := time.Now().UnixNano() % 100_000_000
	projectID := fmt.Sprintf("jr-lock-%d", seq)
	owner, applicant := 910_000_000+seq, 920_000_000+seq
	t.Cleanup(func() {
		st.DB.Where("project_id = ?", projectID).Delete(&projectJoinRequestRow{})
		st.DB.Where("project_id = ?", projectID).Delete(&projectMemberRow{})
		st.DB.Where("id = ?", projectID).Delete(&projectRow{})
	})
	if err := st.PutProject(domain.Project{ID: projectID, Key: fmt.Sprintf("JRL%d", seq), Name: projectID, OwnerID: owner}); err != nil {
		t.Fatal(err)
	}
	request, err := st.CreateProjectJoinRequest(projectID, applicant, domain.ProjectRoleMember, "lock order")
	if err != nil {
		t.Fatal(err)
	}

	save := st.DB.Begin()
	defer save.Rollback()
	var locked string
	if err := save.Raw("SELECT id FROM projects WHERE id = ? FOR UPDATE", projectID).Scan(&locked).Error; err != nil {
		t.Fatal(err)
	}
	reviewed := make(chan error, 1)
	go func() {
		_, err := st.ReviewProjectJoinRequest(request.ID, owner, true, true, domain.ProjectRoleMember)
		reviewed <- err
	}()
	// Give the review time to queue behind the project lock.
	time.Sleep(300 * time.Millisecond)
	if err := save.Model(&projectJoinRequestRow{}).Where("id = ?", request.ID).
		Update("status", domain.JoinRequestApproved).Error; err != nil {
		t.Fatalf("project save could not settle the request it was waiting on: %v", err)
	}
	if err := save.Commit().Error; err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-reviewed:
	case <-time.After(30 * time.Second):
		t.Fatal("review did not finish after the project save committed")
	}
	if app, ok := apperr.As(err); !ok || app.Kind != apperr.Conflict {
		t.Fatalf("review after the save settled the request = %v, want conflict", err)
	}
}
