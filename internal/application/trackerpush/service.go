// Package trackerpush coordinates reviewed field updates between a local
// issue and a project-bound external tracker.
package trackerpush

import (
	"context"
	"errors"
	"strings"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

// ErrUnverified means a write may have reached the remote tracker. Reconcile
// against the next remote read instead of blindly repeating a PUT.
var ErrUnverified = errors.New("remote update outcome is uncertain")

// AccessError distinguishes a failed membership check from a provider error.
type AccessError struct{ Err error }

func (e *AccessError) Error() string { return e.Err.Error() }
func (e *AccessError) Unwrap() error { return e.Err }

// FinalizeError indicates that the lease was acquired but the local outcome
// could not be recorded cleanly. The transport must not claim success.
type FinalizeError struct{ Err error }

func (e *FinalizeError) Error() string { return e.Err.Error() }
func (e *FinalizeError) Unwrap() error { return e.Err }

type Store interface {
	Issue(id string) (domain.Issue, bool)
	CheckTrackerAccess(context.Context, string, domain.User) error
	BeginTrackerPush(context.Context, domain.Issue, domain.User, string) (int64, error)
	FinishTrackerPush(context.Context, domain.Issue, domain.User, int64, domain.Issue, bool) error
}

// A Connector is bound to one server-side project mapping. Apply must re-read
// the target, verify the reviewed revision, then call reserve immediately
// before its only write. An already matching target needs no reservation.
type Connector interface {
	Preview(context.Context, domain.Issue, int64) (Preview, error)
	Apply(context.Context, domain.Issue, int64, string, func() error) (domain.Issue, error)
	CheckBinding() error
}

type Service struct {
	Store Store
	Bind  func(source, projectID string) (Connector, error)
}

// Target contains only server-resolved actor identity and resource IDs.
// The editable fields always come from the persisted local issue.
type Target struct {
	ProjectID, IssueID string
	Actor              domain.User
}

type Preview struct {
	Provider  string                    `json:"provider"`
	Key       string                    `json:"key"`
	URL       string                    `json:"url"`
	Revision  string                    `json:"revision"`
	Changes   []domain.IssueFieldChange `json:"changes"`
	Unchanged bool                      `json:"unchanged"`
}

type Receipt struct {
	Provider  string `json:"provider"`
	Key       string `json:"key"`
	URL       string `json:"url"`
	Unchanged bool   `json:"unchanged"`
	Synced    bool   `json:"synced"`
}

// ManagedSource identifies providers whose imported issue identity is reserved.
func ManagedSource(source string) bool {
	source = strings.ToLower(strings.TrimSpace(source))
	return source == "jira" || source == "gitlab" || source == "github"
}

func (s Service) access(ctx context.Context, projectID string, actor domain.User) error {
	if err := s.Store.CheckTrackerAccess(ctx, projectID, actor); err != nil {
		return &AccessError{err}
	}
	return nil
}

func (s Service) resolve(ctx context.Context, target Target) (domain.Issue, Connector, error) {
	projectID := strings.TrimSpace(target.ProjectID)
	if projectID == "" {
		return domain.Issue{}, nil, apperr.New(apperr.Invalid, "请选择项目并预览、确认本次变更。")
	}
	if target.Actor.ID <= 0 {
		return domain.Issue{}, nil, apperr.New(apperr.Forbidden, "请先用项目成员账号登录")
	}
	if err := s.access(ctx, projectID, target.Actor); err != nil {
		return domain.Issue{}, nil, err
	}
	local, found := s.Store.Issue(target.IssueID)
	if !found || local.ProjectID != projectID || local.ID != target.IssueID || !ManagedSource(local.Source) {
		return domain.Issue{}, nil, apperr.New(apperr.NotFound, "当前项目中没有可回写的关联需求。")
	}
	conn, err := s.Bind(local.Source, projectID)
	return local, conn, err
}

func (s Service) Preview(ctx context.Context, target Target) (Preview, error) {
	local, conn, err := s.resolve(ctx, target)
	if err != nil {
		return Preview{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	preview, err := conn.Preview(ctx, local, target.Actor.ID)
	if err != nil {
		return Preview{}, err
	}
	if err := s.access(ctx, local.ProjectID, target.Actor); err != nil {
		return Preview{}, err
	}
	return preview, nil
}

func (s Service) Apply(ctx context.Context, target Target, revision string, confirmed bool) (Receipt, error) {
	if !confirmed || len(revision) != 64 {
		return Receipt{}, apperr.New(apperr.Invalid, "请选择项目并预览、确认本次变更。")
	}
	local, conn, err := s.resolve(ctx, target)
	if err != nil {
		return Receipt{}, err
	}
	call, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var lease int64
	reserve := func() error {
		// The remote read may have outlived an operator configuration change.
		if err := conn.CheckBinding(); err != nil {
			return err
		}
		id, err := s.Store.BeginTrackerPush(call, local, target.Actor, revision)
		if err != nil {
			return err
		}
		if id == 0 {
			return errors.New("tracker reservation returned no lease")
		}
		lease = id
		return nil
	}
	remote, pushErr := conn.Apply(call, local, target.Actor.ID, revision, reserve)
	if pushErr == nil && remote.ExternalRef == nil {
		pushErr = ErrUnverified
	}
	if lease != 0 {
		// Disconnects must not erase the audit of a dispatched request.
		commit, stop := context.WithTimeout(context.WithoutCancel(call), 5*time.Second)
		defer stop()
		if err := s.Store.FinishTrackerPush(commit, local, target.Actor, lease, remote, errors.Is(pushErr, ErrUnverified)); err != nil {
			return Receipt{}, &FinalizeError{err}
		}
	}
	if pushErr != nil {
		return Receipt{}, pushErr
	}
	if err := s.access(ctx, local.ProjectID, target.Actor); err != nil {
		return Receipt{}, err
	}
	return Receipt{Provider: local.Source, Key: remote.ExternalRef.ExternalID, URL: remote.ExternalRef.ExternalURL, Unchanged: lease == 0, Synced: true}, nil
}
