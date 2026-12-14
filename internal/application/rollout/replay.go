package rollout

import (
	"context"
	"log"
	"maps"
	"slices"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
)

func (h Service) saveFlow(f domain.FlowRollout, now time.Time) bool {
	f.Changed = now
	_, err := h.Store.SaveFlowRollout(context.Background(), f)
	if err != nil && (h.Stale == nil || !h.Stale(err)) {
		log.Printf("flow %s state: %v", f.ID, err)
	}
	return err == nil
}

func (h Service) cancelFlowCheck(f domain.FlowRollout) {
	for _, check := range f.Checks {
		if check.RunID == "" || check.Passed {
			continue
		}
		if r, ok := h.Store.RunState(check.RunID); ok && matchesFlowReplay(r, f, check.ReplayID) && !domain.TerminalRunStatus(r.Status) {
			_ = h.Engine.Cancel(r.ID)
		}
	}
}

// Each monitor may see the same row. The queued -> starting CAS is the only
// path that can spend the owner's model budget. Never reissue an uncertain start.
func (h Service) Sweep(ctx context.Context, now time.Time) error {
	rows, err := h.Store.FlowRollouts(ctx, "")
	if err != nil {
		return err
	}
	for _, f := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		h.advanceFlow(f, now)
	}
	return nil
}

func (h Service) advanceFlow(f domain.FlowRollout, now time.Time) {
	ctx := context.Background()
	stop := func(msg string) {
		f.Stage, f.Reason = domain.FlowClosed, msg
		if h.saveFlow(f, now) {
			h.cancelFlowCheck(f)
		}
	}
	wf, b, err := h.Engine.FlowCandidate(ctx, f)
	if err != nil {
		stop(err.Error())
		return
	}
	if len(f.Checks) == 0 || len(f.Checks) != len(b.Examples) {
		stop("样本版本已不完整")
		return
	}
	if f.Serving() {
		previous := f
		h.scoreFlowTrial(&f, b, now)
		if f.Stage != previous.Stage || f.Trial != previous.Trial || f.Control != previous.Control || !maps.Equal(f.Scores, previous.Scores) {
			h.saveFlow(f, now)
		}
		return
	}
	if f.Stage == domain.FlowVerified {
		return
	}
	if f.Stage == domain.FlowStarting {
		if now.Sub(f.Changed) > h.StartGrace {
			stop("启动结果未确认，已停止。未自动重复执行")
		}
		return
	}
	for i, check := range f.Checks {
		if check.Passed {
			continue
		}
		ex := b.Examples[i]
		if check.SourceID != ex.RunID {
			stop("样本不匹配")
			return
		}
		if f.Stage == domain.FlowQueued {
			if check.RunID != "" || check.ReplayID != "" {
				stop("回放记录与待执行状态不一致，未重复启动")
				return
			}
			source, err := h.flowSource(ctx, f, ex)
			if err != nil {
				stop(err.Error())
				return
			}
			if budget := h.Budget(f.ProjectID, now); budget.Exceeded {
				stop(budget.Reason)
				return
			}
			actor, ok := h.Store.User(f.Actor)
			if !ok || h.Credentials(actor, h.Store.EvoSOPPolicy(f.ProjectID, f.WorkflowID), wf) != nil {
				stop("授权人的模型凭据不可用，请检查个人配置")
				return
			}
			owner, _ := h.Store.User(source.ExecutionContext.ResponsibleUserID)
			source.Input = h.CleanInput(source.Input, owner, actor)
			if ref := check.Baseline; ref != nil {
				original, ok := h.Store.RunState(ref.RunID)
				if !ok || !matchesFlowReplay(original, f, ref.ReplayID) || original.Revision != ref.Revision ||
					original.Status != ref.Status || original.Input != evolution.SanitizeReplayInput(source.Input) {
					stop("对照记录或输入已变化，未启动候选")
					return
				}
			}
			f.Stage, f.Reason, f.Changed = domain.FlowStarting, "准备全流程回放", now
			claimed, err := h.Store.SaveFlowRollout(ctx, f)
			if err != nil {
				return
			}
			f = claimed
			replayID := "flowcheck-" + h.NewID()
			r, err := h.Engine.StartFlowReplay(source, f, replayID)
			if err != nil {
				stop("回放未能启动，请检查执行环境与隔离条件")
				return
			}
			f.Checks[i].RunID, f.Checks[i].ReplayID = r.ID, replayID
			f.Stage, f.Reason = domain.FlowChecking, "整条流程隔离回放中，遇到审批需由指定人员处理"
			if f.Paired {
				f.Reason = "候选流程隔离回放中，遇到审批需由指定人员处理"
				if f.ReplayingBaseline() {
					f.Reason = "原流程隔离回放中，遇到审批需由指定人员处理"
				}
			}
			if !h.saveFlow(f, now) {
				_ = h.Engine.Cancel(r.ID)
			}
			return
		}
		if f.Stage != domain.FlowChecking {
			return
		}
		r, ok := h.Store.RunState(check.RunID)
		if !ok || !matchesFlowReplay(r, f, check.ReplayID) {
			stop("没有对应的隔离回放记录")
			return
		}
		if !domain.TerminalRunStatus(r.Status) {
			if now.Sub(f.Changed) > h.CheckTimeout {
				stop("回放超时，已停止")
			}
			return
		}
		if _, err := h.flowSource(ctx, f, ex); err != nil {
			stop(err.Error())
			return
		}
		measured := h.Measure(r, ex.RunID, b)
		if f.ReplayingBaseline() {
			if r.Status != "succeeded" && r.Status != "failed" {
				stop("原流程回放中断，未启动候选")
				return
			}
			f.Checks[i] = domain.FlowCheck{SourceID: ex.RunID, Baseline: &domain.FlowReference{
				RunID: r.ID, ReplayID: check.ReplayID, Revision: r.Revision, Status: r.Status,
				Checks: measured.Checks, PassedChecks: measured.PassedChecks, Score: measured.ProcessScore,
				Findings: measured.Findings, Reworks: measured.Reworks, Retries: measured.Retries,
			}}
			f.Stage, f.Reason = domain.FlowQueued, "原流程回放已完成，等待验证候选"
			h.saveFlow(f, now)
			return
		}
		if f.Paired {
			ref := check.Baseline
			original, ok := h.Store.RunState(ref.RunID)
			if !ok || original.ID == r.ID || ref.ReplayID == check.ReplayID ||
				!matchesFlowReplay(original, f, ref.ReplayID) || original.Revision != ref.Revision ||
				original.Status != ref.Status || original.Input != r.Input {
				stop("对照记录或输入已变化，保留原流程")
				return
			}
		}
		if ref := check.Baseline; ref != nil {
			check.Improved = ref.Status == "failed" || measured.ProcessScore > ref.Score || measured.Findings < ref.Findings ||
				measured.Reworks < ref.Reworks || measured.Retries < ref.Retries || measured.PassedChecks > ref.PassedChecks
		}
		passed := evolution.RunScore(r) == 2 && flowPasses(measured, ex.Outcome, check.Baseline)
		check.Passed, check.Checks, check.PassedChecks, check.Score = passed, measured.Checks, measured.PassedChecks, measured.ProcessScore
		check.Findings, check.Reworks, check.Retries = measured.Findings, measured.Reworks, measured.Retries
		f.Checks[i] = check
		if !passed {
			stop("回放失败或验收结果退化，保留原流程")
			return
		}
		if i+1 < len(f.Checks) {
			f.Stage, f.Reason = domain.FlowQueued, "等待下一个样本"
		} else if f.EvidenceVersion != 0 && !slices.ContainsFunc(f.Checks, func(c domain.FlowCheck) bool { return c.Improved }) {
			stop("未观察到相对原流程的改善，保留原流程")
			return
		} else if f.Automatic && h.Automatic() {
			beginFlowTrial(&f, now)
		} else {
			f.Stage, f.Reason = domain.FlowVerified, "回放通过，等待维护者确认试用"
		}
		h.saveFlow(f, now)
		return
	}
}

func matchesFlowReplay(r domain.Run, f domain.FlowRollout, replayID string) bool {
	ec := r.ExecutionContext
	return ec.IsEvolutionReplay() && ec.ProjectID == f.ProjectID && r.WorkflowID == f.WorkflowID &&
		ec.ParentRunID == "" && ec.ResponsibleUserID == f.Actor &&
		((!f.Paired && replayID == "") || (replayID != "" && ec.EvolutionReplayID == replayID))
}

func flowPasses(m, history domain.EvoDeliveryOutcome, ref *domain.FlowReference) bool {
	if m.Checks == 0 || m.PassedChecks != m.Checks || m.ProcessScore < history.ProcessScore ||
		m.Findings > history.Findings || m.Rejections > 0 || m.EvalFindings > 0 {
		return false
	}
	return ref == nil || (m.Checks == ref.Checks && m.ProcessScore >= ref.Score &&
		m.Findings <= ref.Findings && m.Reworks <= ref.Reworks && m.Retries <= ref.Retries)
}
