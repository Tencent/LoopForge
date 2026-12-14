package domain

import (
	"errors"
	"slices"
	"time"
)

// SquadHandoff describes one explicit, bounded delegation. A human's
// acceptance is the only event that may authorize a new launch.
type SquadHandoff struct {
	TaskID string `json:"taskId"`
	Others int    `json:"others,omitempty"`
}

// Handoffs computes all review-to-assignment edges in one pass over the
// dependency lists. New work can only follow a direct, last outstanding
// prerequisite. Questions, retries, and already-ready work stay manual.
func (s *Squad) Handoffs(agents map[string]string) map[string]SquadHandoff {
	if !s.AutoHandoff {
		return nil
	}
	states := make(map[string]string, len(s.Tasks))
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if !t.Question || t.Status == "done" {
			states[t.ID] = t.Status
		}
	}
	options := make(map[string]SquadHandoff)
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if t.Status != "blocked" || t.Question || t.UserID != 0 || t.AgentID == "" ||
			agents[t.AgentID] == "" || !slices.Contains(s.AgentIDs, t.AgentID) {
			continue
		}
		review := ""
		for _, id := range t.DependsOn {
			if states[id] == "done" {
				continue
			}
			if states[id] != "review" || review != "" {
				review = ""
				break
			}
			review = id
		}
		if review == "" {
			continue
		}
		// The repository reads tasks by creation position. Limit fan-out to
		// the first eligible task and expose remaining choices to the user.
		next := options[review]
		if next.TaskID == "" {
			next.TaskID = t.ID
		} else {
			next.Others++
		}
		options[review] = next
	}
	return options
}

func (s *Squad) setCoordination(enabled *bool, m SquadMembers, now time.Time) error {
	if enabled == nil {
		return errors.New("请选择是否启用 PM 自动交接")
	}
	if s.AutoHandoff == *enabled {
		return ErrSquadConflict
	}
	s.AutoHandoff = *enabled
	note := "关闭了 PM 自动交接，后续任务需手动启动"
	if s.AutoHandoff {
		note = "启用了 PM 自动交接，人工验收时可直接启动下一项 AI 任务"
	}
	s.note("system", m.ActorID, "", m.Users[m.ActorID], note, nil, now)
	return nil
}

// Apply reserves both changes in the caller's request-local snapshot. The
// repository commits them with a single revision check before any effects.
func (s *Squad) approveAndDispatch(a SquadAction, m SquadMembers, now time.Time) (string, error) {
	next, ok := s.Handoffs(m.Agents)[a.TaskID]
	if !ok || next.TaskID != a.NextTaskID {
		return "", ErrSquadConflict
	}
	a.Action = "approve"
	if _, err := s.Apply(a, m, now); err != nil {
		return "", err
	}
	return s.reserve(s.Task(next.TaskID), m, now, true)
}
