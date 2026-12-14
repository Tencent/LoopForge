package rollout

import (
	"context"
	"fmt"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
)

func flowScoreKey(pin domain.FlowTerminal) string {
	return fmt.Sprintf("%s/%d/%s", pin.RunID, pin.Revision, pin.Hash)
}

// Fetch one extra revision. If a whole window turned over between sweeps
// a failed candidate may already have fallen out of view. Fail closed
// rather than promote an unobserved batch or query unbounded run payloads.
func flowWindowCovered(pins []domain.FlowTerminal, scores map[string]int) bool {
	if len(pins) <= evolution.TrialRunScanLimit {
		return true
	}
	for _, pin := range pins {
		if _, known := scores[flowScoreKey(pin)]; known {
			return true
		}
	}
	return false
}

func (h Service) scoreFlowTrial(f *domain.FlowRollout, b domain.EvoBenchmark, now time.Time) {
	if f.Stage != domain.FlowReleased && now.Sub(f.TrialAt) > 14*24*time.Hour {
		f.Stage, f.Reason = domain.FlowClosed, "试用已到期，恢复原流程"
		return
	}
	var trial, control domain.EvoArmStats
	pins, err := h.Store.FlowTerminals(context.Background(), *f, evolution.TrialRunScanLimit+1)
	if err != nil {
		f.Stage, f.Reason = domain.FlowClosed, "无法核验运行记录，后续需求恢复原流程"
		return
	}
	if !flowWindowCovered(pins, f.Scores) {
		f.Stage, f.Reason = domain.FlowClosed, "新完成的运行超出本次检查范围，无法排除遗漏，已恢复原流程"
		return
	}
	pins = pins[:min(len(pins), evolution.TrialRunScanLimit)]
	next := make(map[string]int, len(pins))
	for _, pin := range pins {
		key := flowScoreKey(pin)
		score, known := f.Scores[key]
		if !known {
			r, ok := h.Store.RunState(pin.RunID)
			if !ok || r.Revision != pin.Revision || r.ExecutionContext.ProjectID != f.ProjectID || r.WorkflowID != f.WorkflowID || r.ExecutionContext.Purpose != "" || r.ExecutionContext.IssueID == "" || r.ExecutionContext.ParentRunID != "" {
				f.Stage, f.Reason = domain.FlowClosed, "运行记录无法核实，后续需求恢复原流程"
				return
			}
			score = evolution.RunScore(r)
			assertions := evolution.EvaluateRunAssertions(r, b.Assertions)
			if assertions.Total == 0 || assertions.Total != assertions.Passed {
				score = 0
			}
		}
		next[key] = score
		switch pin.Hash {
		case domain.ContentHash("control" + f.Digest):
			evolution.AddScore(&control, score)
		case domain.ContentHash("trial" + f.Digest), domain.ContentHash("released" + f.Digest):
			if score < 2 {
				f.Stage, f.Reason = domain.FlowClosed, "验收退化，已恢复原流程。运行 "+pin.RunID
				return
			}
			if pin.Hash == domain.ContentHash("trial"+f.Digest) {
				evolution.AddScore(&trial, score)
			}
		default:
			f.Stage, f.Reason = domain.FlowClosed, "无法核对运行版本，已恢复原流程"
			return
		}
	}
	f.Scores = next
	if f.Stage == domain.FlowReleased {
		return
	}
	f.Trial, f.Control = trial, control
	if trial.Runs >= domain.FlowTrialMinimum && control.Runs >= domain.FlowTrialMinimum && trial.Rate >= control.Rate {
		if f.Automatic && h.Automatic() {
			publishFlow(f, now)
		} else {
			f.Stage, f.Reason = domain.FlowReady, "试用通过，等待维护者确认全量发布"
		}
	} else if f.Stage == domain.FlowReady {
		f.Stage, f.Reason = domain.FlowTrial, "样本不足，继续观察"
	}
}
