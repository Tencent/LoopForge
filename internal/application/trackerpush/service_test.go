package trackerpush

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

var (
	errBusy    = errors.New("lease already held")
	errRevoked = errors.New("access revoked")
)

type pushStore struct {
	local                          domain.Issue
	revoked, busy                  atomic.Bool
	checks, reservations, finishes atomic.Int32
	uncertain                      bool
	finishErr                      error
}

func (s *pushStore) Issue(id string) (domain.Issue, bool) { return s.local, id == s.local.ID }

func (s *pushStore) CheckTrackerAccess(ctx context.Context, project string, actor domain.User) error {
	s.checks.Add(1)
	if s.revoked.Load() || actor.ID != 7 || project != "project" {
		return errRevoked
	}
	return ctx.Err()
}

func (s *pushStore) BeginTrackerPush(ctx context.Context, local domain.Issue, actor domain.User, revision string) (int64, error) {
	s.reservations.Add(1)
	if ctx.Err() != nil || local.ID != s.local.ID || actor.ID != 7 || revision != strings.Repeat("a", 64) {
		return 0, errors.New("invalid reservation")
	}
	if !s.busy.CompareAndSwap(false, true) {
		return 0, errBusy
	}
	return 42, nil
}

func (s *pushStore) FinishTrackerPush(ctx context.Context, local domain.Issue, actor domain.User, id int64, remote domain.Issue, uncertain bool) error {
	s.finishes.Add(1)
	deadline, bounded := ctx.Deadline()
	if ctx.Err() != nil || !bounded || time.Until(deadline) > 5*time.Second || id != 42 || actor.ID != 7 || local.ID != s.local.ID || !s.busy.Swap(false) {
		return errors.New("invalid finalization")
	}
	s.uncertain = uncertain
	return s.finishErr
}

type pushConnector struct {
	bindingErr error
	read       func()
	write      func() error
}

func (c *pushConnector) Preview(_ context.Context, issue domain.Issue, actor int64) (Preview, error) {
	c.read()
	return Preview{Key: issue.ExternalRef.ExternalID}, nil
}

func (c *pushConnector) CheckBinding() error { return c.bindingErr }

func (c *pushConnector) Apply(_ context.Context, issue domain.Issue, actor int64, revision string, reserve func() error) (domain.Issue, error) {
	if c.read != nil {
		c.read()
	}
	if c.write == nil {
		return issue, nil
	}
	if err := reserve(); err != nil {
		return domain.Issue{}, err
	}
	if err := c.write(); err != nil {
		return domain.Issue{}, err
	}
	return issue, nil
}

func pushFixture() (Service, Target, *pushStore, *pushConnector) {
	s := &pushStore{local: domain.Issue{ID: "local", ProjectID: "project", Source: "jira", ExternalRef: &domain.ExternalRef{ExternalID: "EX-5"}}}
	c := &pushConnector{}
	service := Service{Store: s, Bind: func(source, project string) (Connector, error) {
		if source != "jira" || project != "project" {
			return nil, errors.New("unexpected mapping")
		}
		return c, nil
	}}
	target := Target{ProjectID: " project ", IssueID: "local", Actor: domain.User{ID: 7}}
	return service, target, s, c
}

func TestConcurrentPushOnlyLeaseOwnerWritesAndFinishes(t *testing.T) {
	service, target, store, connector := pushFixture()
	started, release := make(chan struct{}), make(chan struct{})
	var writes atomic.Int32
	connector.write = func() error {
		if writes.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	}
	revision := strings.Repeat("a", 64)
	done := make(chan error, 1)
	go func() {
		out, err := service.Apply(t.Context(), target, revision, true)
		if err == nil && (!out.Synced || out.Unchanged || out.Key != "EX-5") {
			err = errors.New("wrong receipt")
		}
		done <- err
	}()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("owner returned before dispatch: %v", err)
	}
	_, duplicateErr := service.Apply(t.Context(), target, revision, true)
	close(release)
	if err := <-done; err != nil || !errors.Is(duplicateErr, errBusy) {
		t.Fatalf("owner=%v duplicate=%v", err, duplicateErr)
	}
	if store.reservations.Load() != 2 || writes.Load() != 1 || store.finishes.Load() != 1 || store.busy.Load() {
		t.Fatal("lease was not finalized exactly once by its owner")
	}
}

func TestUnverifiedPushSurvivesDisconnect(t *testing.T) {
	service, target, store, connector := pushFixture()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	connector.write = func() error {
		cancel()
		return ErrUnverified
	}
	out, err := service.Apply(ctx, target, strings.Repeat("a", 64), true)
	if err != ErrUnverified || out.Synced || !store.uncertain || store.finishes.Load() != 1 || store.busy.Load() {
		t.Fatalf("lost uncertain audit after cancellation: %+v %v", out, err)
	}
}

func TestPushRechecksAccessBeforeReturningFields(t *testing.T) {
	for _, apply := range []bool{false, true} {
		service, target, store, connector := pushFixture()
		connector.read = func() { store.revoked.Store(true) }
		var err error
		if apply {
			var out Receipt
			out, err = service.Apply(t.Context(), target, strings.Repeat("a", 64), true)
			if out.Synced || out.Key != "" {
				t.Fatal("returned receipt after permission was revoked")
			}
		} else {
			var out Preview
			out, err = service.Preview(t.Context(), target)
			if out.Key != "" {
				t.Fatal("returned preview after permission was revoked")
			}
		}
		var access *AccessError
		if !errors.As(err, &access) || !errors.Is(err, errRevoked) || store.checks.Load() != 2 || store.reservations.Load() != 0 {
			t.Fatalf("apply=%v access guard failed: %v", apply, err)
		}
	}
}

func TestPushFailsClosedOnInvalidReviewBindingOrAudit(t *testing.T) {
	service, target, store, connector := pushFixture()
	revision := strings.Repeat("a", 64)
	_, err := service.Apply(t.Context(), target, revision, false)
	if e, ok := apperr.As(err); !ok || e.Kind != apperr.Invalid || store.checks.Load() != 0 {
		t.Fatalf("accepted unconfirmed request: %v", err)
	}
	connector.bindingErr = errors.New("mapping changed")
	connector.write = func() error { t.Fatal("write despite changed mapping"); return nil }
	_, err = service.Apply(t.Context(), target, revision, true)
	if err != connector.bindingErr || store.reservations.Load() != 0 || store.finishes.Load() != 0 {
		t.Fatalf("reserved after connection rotation: %v", err)
	}
	connector.bindingErr = nil
	connector.write = func() error { return nil }
	store.finishErr = errors.New("stale lease")
	out, err := service.Apply(t.Context(), target, revision, true)
	var finish *FinalizeError
	if !errors.As(err, &finish) || !errors.Is(err, store.finishErr) || out.Synced || store.finishes.Load() != 1 {
		t.Fatalf("failed commit reported success: %+v %v", out, err)
	}
}
