package squad

import (
	"context"
	"errors"
	"time"

	"agentflow/internal/domain"
)

// A worker may finish while nobody is viewing the group. Folding its durable
// result into the timeline on the next read also works after an API restart.
// Revision comparison prevents duplicate replies from simultaneous pollers.
func (h Service) Refresh(ctx context.Context, s *Snapshot, m domain.SquadMembers) (*Snapshot, error) {
	for range 4 {
		changed := false
		for i := range s.Tasks {
			t := &s.Tasks[i]
			if t.Status != "running" {
				continue
			}
			if t.Question {
				if time.Since(t.UpdatedAt) > QuestionExpiry {
					s.Fail(t, "本次提问已中断，请重试或接手", time.Now().UTC())
					changed = true
				}
				continue
			}
			run, err := h.Store.SquadRun(ctx, s.ProjectID, t.AttemptID, t.RunID)
			if err != nil {
				return nil, err
			}
			now := time.Now().UTC()
			if run.ID == "" {
				if now.Sub(t.UpdatedAt) > 10*time.Minute {
					s.Fail(t, "执行记录不存在，请重试或接手", now)
					changed = true
				}
				continue
			}
			if t.RunID == run.ID && t.RunStatus == run.Status && !domain.TerminalRunStatus(run.Status) {
				continue
			}
			t.RunID, t.RunStatus, t.UpdatedAt = run.ID, run.Status, now
			changed = true
			node := run.Nodes["agent"]
			switch run.Status {
			case "succeeded":
				output := ""
				if node != nil {
					output = h.Sanitize(run.ExecutionContext.ResponsibleUserID, node.Output, 3600)
				}
				if output == "" {
					output = "执行已完成，详情见本次运行。"
				}
				artifacts := []domain.SquadArtifact{}
				for _, a := range run.Artifacts {
					if run.ArtifactIsStale(a) {
						continue
					}
					artifacts = append(artifacts, domain.SquadArtifact{ID: a.ID, Name: a.Name, Path: a.Path, Size: a.Size})
				}
				name := m.Agents[t.AgentID]
				if name == "" {
					name = t.AgentID
				}
				s.Propose(t, name, output, artifacts, now)
			case "failed", "cancelled":
				reason := "执行失败，请打开运行详情查看原因"
				if run.Status == "cancelled" {
					reason = "本次运行已取消"
				} else if node != nil && node.Error != "" {
					reason = h.Sanitize(run.ExecutionContext.ResponsibleUserID, node.Error, 500)
				}
				s.Fail(t, reason, now)
			}
		}
		if !changed {
			return s, nil
		}
		err := s.Save(ctx)
		if !errors.Is(err, domain.ErrSquadConflict) {
			return s, err
		}
		s, err = h.Store.Load(ctx, s.ProjectID, s.IssueID)
		if err != nil {
			return nil, err
		}
	}
	return nil, domain.ErrSquadConflict
}
