// Package squad coordinates durable team actions. Transports authenticate
// and load project membership. Only this layer decides when to dispatch.
package squad

import (
	"context"
	"errors"
	"slices"
	"time"

	"agentflow/internal/application/delivery"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

const (
	QuestionTimeout = 2 * time.Minute
	QuestionExpiry  = QuestionTimeout + 30*time.Second
)

// Save persists this snapshot against its original revision. A failed
// compare-and-swap requires Load, never a retry on the same object.
type Snapshot struct {
	*domain.Squad
	HasMore bool
	Save    func(context.Context) error
}

type Store interface {
	Load(context.Context, string, string) (*Snapshot, error)
	SquadRun(context.Context, string, string, string) (domain.Run, error)
}

type Service struct {
	Store    Store
	Planner  delivery.Planner
	Launch   func(context.Context, domain.Issue, *domain.Squad, domain.SquadTask, int64) error
	Sanitize func(int64, string, int) string
}

type Command struct {
	domain.SquadAction
	Plan          delivery.Request `json:"plan"`
	HandoffDigest string           `json:"handoffDigest"`
}

// Rejection indicates a client-correctable command, distinct from storage failures.
type Rejection struct{ Err error }

func (e *Rejection) Error() string { return e.Err.Error() }
func (e *Rejection) Unwrap() error { return e.Err }

func (h Service) prepare(ctx context.Context, s *domain.Squad, a Access, body Command, lang locale.Language) (string, error) {
	if !a.CanWrite || !a.matches(s) || a.Members.ActorID <= 0 || a.Members.Users[a.Members.ActorID] == "" {
		return "", domain.ErrSquadMember
	}
	if body.Revision == nil || *body.Revision != s.Revision {
		return "", domain.ErrSquadConflict
	}
	switch body.Action {
	case "assemble":
		return h.Planner.Assemble(ctx, a.Issue, s, a.Members, body.Revision, body.Plan, lang)
	case "approve_next":
		if !slices.Contains(s.UserIDs, a.Members.ActorID) {
			return "", domain.ErrSquadMember
		}
		preview, ok := a.Previews(s)[body.TaskID]
		if !ok || preview.Digest != body.HandoffDigest || preview.TaskID != body.NextTaskID {
			return "", domain.ErrSquadConflict
		}
	}
	return s.Apply(body.SquadAction, a.Members, time.Now().UTC())
}

// Submit persists a reservation before invoking the executor exactly once.
// A failed launch can race a successful commit by the worker. Recover a
// durable run by attempt ID before considering a reservation failed.
func (h Service) Submit(ctx context.Context, s *Snapshot, a Access, body Command, lang locale.Language) (*Snapshot, error) {
	id, err := h.prepare(ctx, s.Squad, a, body, lang)
	if err != nil {
		return nil, &Rejection{err}
	}
	if err = s.Save(ctx); err != nil {
		return nil, err
	}
	if id == "" {
		return h.Refresh(ctx, s, a.Members)
	}
	task := s.Task(id)
	if task == nil {
		return nil, domain.ErrSquadConflict
	}
	launchErr := h.Launch(ctx, a.Issue, s.Squad, *task, a.Members.ActorID)
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if launchErr != nil {
		reason := h.Sanitize(a.Members.ActorID, launchErr.Error(), 500)
		s, err = h.resolve(settle, s, *task, "", "", reason)
		if err != nil {
			return nil, err
		}
	}
	return h.Refresh(settle, s, a.Members)
}

// RecordAnswer is safe to call after a timeout, reassignment or API restart.
func (h Service) RecordAnswer(ctx context.Context, projectID, issueID string, reserved domain.SquadTask, name, output, reason string) error {
	if !reserved.Question {
		return domain.ErrSquadConflict
	}
	s, err := h.Store.Load(ctx, projectID, issueID)
	if err != nil {
		return err
	}
	_, err = h.resolve(ctx, s, reserved, name, output, reason)
	return err
}

func (h Service) resolve(ctx context.Context, s *Snapshot, reserved domain.SquadTask, name, output, reason string) (*Snapshot, error) {
	for attempt := 0; attempt < 5; attempt++ {
		task := s.Task(reserved.ID)
		if task == nil || task.Status != "running" || task.AttemptID != reserved.AttemptID || task.Question != reserved.Question || task.RunID != "" {
			return s, nil
		}
		if !task.Question {
			run, err := h.Store.SquadRun(ctx, s.ProjectID, task.AttemptID, "")
			if err != nil {
				return nil, err
			}
			if run.ID != "" {
				return s, nil
			}
		}
		if reason != "" {
			s.Fail(task, reason, time.Now().UTC())
		} else {
			s.Propose(task, name, output, []domain.SquadArtifact{}, time.Now().UTC())
		}
		err := s.Save(ctx)
		if !errors.Is(err, domain.ErrSquadConflict) {
			return s, err
		}
		if attempt == 4 {
			break
		}
		s, err = h.Store.Load(ctx, s.ProjectID, s.IssueID)
		if err != nil {
			return nil, err
		}
	}
	return nil, domain.ErrSquadConflict
}
