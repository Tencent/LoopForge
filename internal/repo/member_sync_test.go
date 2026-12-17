package repo

import (
	"errors"
	"testing"

	"agentflow/internal/domain"
)

func TestConcurrentMemberSync(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	testConcurrentMemberSync(t, s)
}

func testConcurrentMemberSync(t *testing.T, s *Store) {
	t.Helper()
	t.Setenv(platformAdminsEnv, "")
	var users []domain.User
	for _, login := range []string{"left", "right"} {
		if err := s.PutUser(domain.User{LoginName: login}); err != nil {
			t.Fatal(err)
		}
		u, ok := s.UserByLoginName(login)
		if !ok {
			t.Fatal(login)
		}
		users = append(users, u)
	}
	t.Setenv(platformAdminsEnv, "LEFT")
	if err := s.SetUserPlatformRole(users[1].ID, domain.PlatformRoleAdmin); err != nil {
		t.Fatal(err)
	}
	p := domain.Project{ID: "parallel", Name: "Parallel", OwnerID: 10000}
	if err := s.PutProject(p); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	ready := make(chan struct{}, 2)
	disable := make(chan struct{})
	for i, u := range users {
		go func() {
			<-start
			patch := ProjectMemberPatch{Upsert: []domain.ProjectMember{{UserID: u.ID, Role: "member"}}}
			_, err := s.PatchProjectMembers(p.ID, p.OwnerID, false, patch)
			ready <- struct{}{}
			<-disable
			if err != nil {
				results <- err
				return
			}
			results <- s.SetPlatformAccountDisabled(users[1-i].ID, true, u.ID, u.LoginName)
		}()
	}
	close(start)
	<-ready
	<-ready
	close(disable)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, ErrLastActiveAdmin) {
		t.Fatalf("expected exactly one disable and one refusal, got %v and %v", first, second)
	}
	got, _ := s.Project(p.ID)
	if !got.HasMember(users[0].ID) || !got.HasMember(users[1].ID) {
		t.Fatalf("lost independent update: %+v", got.Members)
	}
	left, _ := s.User(users[0].ID)
	right, _ := s.User(users[1].ID)
	if left.Disabled() == right.Disabled() {
		t.Fatal("expected one remaining active admin")
	}
}
