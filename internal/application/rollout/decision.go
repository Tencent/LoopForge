package rollout

import (
	"context"
	"errors"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
)

type Request struct {
	Action     string `json:"action"`
	WorkflowID string `json:"workflowId"`
	Digest     string `json:"digest"`
	Benchmark  int    `json:"benchmark"`
	Confirmed  bool   `json:"confirmed"`
	Paired     bool   `json:"paired"`
	Automatic  bool   `json:"automatic"`
	ReleaseID  string `json:"releaseId"`
	Revision   int    `json:"revision"`
}

var ErrInvalidRequest = errors.New("请核对版本与操作范围")

type Conflict struct{ Reason string }

func (c *Conflict) Error() string { return c.Reason }

// Decide applies an explicit action from an authorized project maintainer.
// The caller authenticates the actor and checks the project's writer scope.
func (h Service) Decide(ctx context.Context, project domain.Project, uid int64, req Request, now time.Time) (domain.FlowRollout, error) {
	if uid <= 0 || project.ID == "" || !req.Confirmed || req.WorkflowID == "" || req.Digest == "" {
		return domain.FlowRollout{}, ErrInvalidRequest
	}
	f, active := h.Store.ActiveFlowRollout(ctx, project.ID, req.WorkflowID)

	if req.Action == "start" {
		if req.Automatic && !req.Paired {
			return domain.FlowRollout{}, &Conflict{"自动试用需要明确授权原流程与候选各回放一次，请刷新后确认"}
		}
		if active {
			return domain.FlowRollout{}, &Conflict{"已有正在执行的流程策略，请先查看结果或撤回"}
		}
		index, err := h.Store.MaintenanceCatalog(ctx, project.ID)
		if err != nil {
			return domain.FlowRollout{}, err
		}
		wf := index.Workflows[req.WorkflowID]

		evidence, err := h.Store.LatestFlowBenchmarks(ctx, project.ID, req.WorkflowID)
		if err != nil {
			return domain.FlowRollout{}, err
		}
		review, _ := evolution.ReviewMaintenance(index, wf, project.OwnerID, evidence[wf.ID])
		if review.EvidenceVersion != 0 && (!req.Paired || req.Benchmark != review.EvidenceVersion) {
			return domain.FlowRollout{}, &Conflict{"请使用发现问题的评测版本授权对照回放"}
		}
		if wf.ProjectID != project.ID || review.Digest != req.Digest || review.Blocker != "" {
			return domain.FlowRollout{}, &Conflict{"流程范围已变化，请刷新后复核"}
		}
		f = domain.FlowRollout{ID: "flow-" + h.NewID(), ProjectID: project.ID, WorkflowID: wf.ID, WorkflowName: wf.Name, Steps: review.UpdatedIDs, Instructions: review.Instructions, Digest: req.Digest, Actor: uid, Benchmark: req.Benchmark, EvidenceVersion: review.EvidenceVersion, Paired: req.Paired, Automatic: req.Automatic, Stage: domain.FlowQueued, Started: now, Changed: now, Reason: "等待隔离回放"}
		_, b, err := h.Engine.FlowCandidate(ctx, f)
		if err != nil {
			return domain.FlowRollout{}, &Conflict{err.Error()}
		}
		if !hasBusinessAssertion(b) {
			return domain.FlowRollout{}, &Conflict{"样本需包含对所有运行生效的输出、文件或 JSON 验收规则"}
		}
		for _, example := range b.Examples {
			if _, err := h.flowSource(ctx, f, example); err != nil {
				return domain.FlowRollout{}, &Conflict{err.Error()}
			}
			f.Checks = append(f.Checks, domain.FlowCheck{SourceID: example.RunID})
		}
		if budget := h.Budget(project.ID, now); budget.Exceeded {
			return domain.FlowRollout{}, &Conflict{budget.Reason}
		}
	} else {
		if !active || f.ID != req.ReleaseID || f.Revision != req.Revision || f.Digest != req.Digest {
			return domain.FlowRollout{}, &Conflict{"执行状态已改变，请刷新后重试"}
		}
		var b domain.EvoBenchmark
		if req.Action != "stop" {
			var err error
			if _, b, err = h.Engine.FlowCandidate(ctx, f); err != nil {
				return domain.FlowRollout{}, &Conflict{err.Error()}
			}
		}
		switch {
		case req.Action == "stop":
			f.Stage, f.Reason = domain.FlowClosed, "维护者已撤回，后续需求使用原流程"
		case req.Action == "trial" && f.Stage == domain.FlowVerified:
			beginFlowTrial(&f, now)
		case req.Action == "release" && f.Stage == domain.FlowReady:
			h.scoreFlowTrial(&f, b, now)
			if f.Stage != domain.FlowReady {
				if f.Stage == domain.FlowClosed {
					h.saveFlow(f, now)
				}
				return domain.FlowRollout{}, &Conflict{"近期样本已变化，请刷新并核对运行结果"}
			}
			publishFlow(&f, now)
		default:
			return domain.FlowRollout{}, &Conflict{"当前状态不允许此操作"}
		}
		f.Changed, f.DecisionBy = now, uid
	}
	saved, err := h.Store.SaveFlowRollout(ctx, f)
	if err == nil && saved.Stage == domain.FlowClosed {
		h.cancelFlowCheck(saved)
	}
	return saved, err
}

func hasBusinessAssertion(b domain.EvoBenchmark) bool {
	for _, a := range b.Assertions {
		if a.Enabled && a.SampleRunID == "" {
			switch a.Kind {
			case domain.EvoAssertArtifactExists, domain.EvoAssertJSONValid, domain.EvoAssertJSONField, domain.EvoAssertOutputRegex:
				return true
			}
		}
	}
	return false
}

func beginFlowTrial(f *domain.FlowRollout, now time.Time) {
	f.Stage, f.TrialAt, f.Reason = domain.FlowTrial, now, "20% 新需求进入试用，每组至少 5 次。试用失败、返工或验收不通过即回退"
}
func publishFlow(f *domain.FlowRollout, now time.Time) {
	f.Stage, f.ReleaseAt, f.Reason = domain.FlowReleased, now, "新需求已全量采用候选指引，验收退化时自动恢复原流程"
}

func (h Service) flowSource(ctx context.Context, f domain.FlowRollout, b domain.EvoBenchmarkExample) (domain.Run, error) {
	source, ok := h.Store.RunState(b.RunID)
	issue, exists := h.Store.Issue(b.IssueID)
	if !ok || !exists || source.Revision != b.RunRevision || source.WorkflowID != f.WorkflowID || source.ExecutionContext.IssueID != b.IssueID ||
		source.ExecutionContext.ProjectID != f.ProjectID || issue.ProjectID != f.ProjectID || source.ExecutionContext.Purpose != "" || source.ExecutionContext.ScheduleJobID != "" || source.ExecutionContext.SharedScheduleID != "" || source.ExecutionContext.ParentRunID != "" ||
		source.IsWorkspace() || (source.Status != "succeeded" && source.Status != "failed") || h.Digest([]any{source.Input, source.WorkflowSnapshot, source.Repositories}) != b.SourceDigest {
		return domain.Run{}, errors.New("原始样本已变化或超出项目范围，请重新保存评测版本")
	}
	if err := h.Preflight(ctx, source); err != nil {
		return domain.Run{}, errors.New("样本不满足隔离回放条件，请检查原始提交缓存、节点类型与凭据限制")
	}
	return source, nil
}
