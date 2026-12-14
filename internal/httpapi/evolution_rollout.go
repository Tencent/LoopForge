package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"slices"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

type flowRequest struct {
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

func (h *evolutionHandlers) flowDecision(c *gin.Context) {
	project, canSave, ok := h.maintenanceScope(c)
	if !ok {
		return
	}
	uid := h.currentUserID(c)
	if !canSave || uid <= 0 || !(domain.CanReviewProjectJoin(project, uid) || h.isPlatformAdmin(c.Request)) {
		c.JSON(403, gin.H{"error": "请由项目负责人或维护者确认这项操作"})
		return
	}
	if !h.requireProjectWriter(c, project.ID) {
		return
	}
	var req flowRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if !decode(c, &req) {
		return
	}
	if !req.Confirmed || req.WorkflowID == "" || req.Digest == "" {
		c.JSON(400, gin.H{"error": "请核对版本与操作范围"})
		return
	}
	ctx := c.Request.Context()
	now := time.Now().UTC()
	f, active := h.repo.ActiveFlowRollout(ctx, project.ID, req.WorkflowID)
	conflict := func(reason string) { c.JSON(409, gin.H{"error": reason}) }
	if req.Action == "start" {
		if req.Automatic && !req.Paired {
			conflict("自动试用需要明确授权原流程与候选各回放一次，请刷新后确认")
			return
		}
		if active {
			conflict("已有正在执行的流程策略，请先查看结果或撤回")
			return
		}
		index, err := h.repo.MaintenanceCatalog(ctx, project.ID)
		if err != nil {
			respond(c, err)
			return
		}
		wf := index.Workflows[req.WorkflowID]

		evidence, err := h.repo.LatestFlowBenchmarks(ctx, project.ID, req.WorkflowID)
		if err != nil {
			respond(c, err)
			return
		}
		review, _ := evolution.ReviewMaintenance(index, wf, project.OwnerID, evidence[wf.ID])
		if review.EvidenceVersion != 0 && (!req.Paired || req.Benchmark != review.EvidenceVersion) {
			conflict("请使用发现问题的评测版本授权对照回放")
			return
		}
		if wf.ProjectID != project.ID || review.Digest != req.Digest || review.Blocker != "" {
			conflict("流程范围已变化，请刷新后复核")
			return
		}
		f = domain.FlowRollout{ID: "flow-" + randomID(), ProjectID: project.ID, WorkflowID: wf.ID, WorkflowName: wf.Name, Steps: review.UpdatedIDs, Instructions: review.Instructions, Digest: req.Digest, Actor: uid, Benchmark: req.Benchmark, EvidenceVersion: review.EvidenceVersion, Paired: req.Paired, Automatic: req.Automatic, Stage: domain.FlowQueued, Started: now, Changed: now, Reason: "等待隔离回放"}
		_, b, err := h.engine.FlowCandidate(ctx, f)
		if err != nil {
			conflict(err.Error())
			return
		}
		if !hasBusinessAssertion(b) {
			conflict("样本需包含对所有运行生效的输出、文件或 JSON 验收规则")
			return
		}
		for _, example := range b.Examples {
			if _, err := h.flowSource(ctx, f, example); err != nil {
				conflict(err.Error())
				return
			}
			f.Checks = append(f.Checks, domain.FlowCheck{SourceID: example.RunID})
		}
		if budget := h.projectBudgetStatus(project.ID, now); budget.Exceeded {
			conflict(budget.Reason)
			return
		}
	} else {
		if !active || f.ID != req.ReleaseID || f.Revision != req.Revision || f.Digest != req.Digest {
			conflict("执行状态已改变，请刷新后重试")
			return
		}
		if req.Action != "stop" {
			if _, _, err := h.engine.FlowCandidate(ctx, f); err != nil {
				conflict(err.Error())
				return
			}
		}
		switch {
		case req.Action == "stop":
			f.Stage, f.Reason = domain.FlowClosed, "维护者已撤回，后续需求使用原流程"
		case req.Action == "trial" && f.Stage == domain.FlowVerified:
			beginFlowTrial(&f, now)
		case req.Action == "release" && f.Stage == domain.FlowReady:
			_, b, err := h.engine.FlowCandidate(ctx, f)
			if err != nil {
				conflict(err.Error())
				return
			}
			h.scoreFlowTrial(&f, b, now)
			if f.Stage != domain.FlowReady {
				if f.Stage == domain.FlowClosed {
					h.saveFlow(f, now)
				}
				conflict("近期样本已变化，请刷新并核对运行结果")
				return
			}
			publishFlow(&f, now)
		default:
			conflict("当前状态不允许此操作")
			return
		}
		f.Changed, f.DecisionBy = now, uid
	}
	saved, err := h.repo.SaveFlowRollout(ctx, f)
	if err != nil {
		if errors.Is(err, repo.ErrEvoStale) || errors.Is(err, repo.ErrEvoBusy) {
			conflict("流程策略已变化，请刷新")
			return
		}
		respond(c, err)
		return
	}
	if saved.Stage == domain.FlowClosed {
		h.cancelFlowCheck(saved)
	}
	c.JSON(200, saved)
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

func (h *evolutionHandlers) flowSource(ctx context.Context, f domain.FlowRollout, b domain.EvoBenchmarkExample) (domain.Run, error) {
	source, ok := h.repo.RunState(b.RunID)
	issue, exists := h.repo.Issue(b.IssueID)
	if !ok || !exists || source.Revision != b.RunRevision || source.WorkflowID != f.WorkflowID || source.ExecutionContext.IssueID != b.IssueID ||
		source.ExecutionContext.ProjectID != f.ProjectID || issue.ProjectID != f.ProjectID || source.ExecutionContext.Purpose != "" || source.ExecutionContext.ScheduleJobID != "" || source.ExecutionContext.SharedScheduleID != "" || source.ExecutionContext.ParentRunID != "" ||
		source.IsWorkspace() || (source.Status != "succeeded" && source.Status != "failed") || benchmarkDigest([]any{source.Input, source.WorkflowSnapshot, source.Repositories}) != b.SourceDigest {
		return domain.Run{}, errors.New("原始样本已变化或超出项目范围，请重新保存评测版本")
	}
	if err := h.preflightReplaySample(ctx, source); err != nil {
		return domain.Run{}, errors.New("样本不满足隔离回放条件，请检查原始提交缓存、节点类型与凭据限制")
	}
	return source, nil
}

func (h *evolutionHandlers) saveFlow(f domain.FlowRollout, now time.Time) bool {
	f.Changed = now
	_, err := h.repo.SaveFlowRollout(context.Background(), f)
	if err != nil && !errors.Is(err, repo.ErrEvoStale) {
		log.Printf("flow %s state: %v", f.ID, err)
	}
	return err == nil
}

func (h *evolutionHandlers) cancelFlowCheck(f domain.FlowRollout) {
	for _, check := range f.Checks {
		if check.RunID == "" || check.Passed {
			continue
		}
		if r, ok := h.repo.RunState(check.RunID); ok && matchesFlowReplay(r, f, check.ReplayID) && !domain.TerminalRunStatus(r.Status) {
			_ = h.engine.Cancel(r.ID)
		}
	}
}

// Each monitor may see the same row. The queued -> starting CAS is the only
// path that can spend the owner's model budget. Never reissue an uncertain start.
func (h *evolutionHandlers) sweepFlowRollouts(now time.Time) {
	rows, err := h.repo.FlowRollouts(context.Background(), "")
	if err != nil {
		log.Printf("flow releases: %v", err)
		return
	}
	for _, f := range rows {
		h.advanceFlow(f, now)
	}
}

func (h *evolutionHandlers) advanceFlow(f domain.FlowRollout, now time.Time) {
	ctx := context.Background()
	stop := func(msg string) {
		f.Stage, f.Reason = domain.FlowClosed, msg
		if h.saveFlow(f, now) {
			h.cancelFlowCheck(f)
		}
	}
	wf, b, err := h.engine.FlowCandidate(ctx, f)
	if err != nil {
		stop(err.Error())
		return
	}
	if len(f.Checks) != len(b.Examples) {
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
		if now.Sub(f.Changed) > evoReplayStartGrace {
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
			source, err := h.flowSource(ctx, f, ex)
			if err != nil {
				stop(err.Error())
				return
			}
			if budget := h.projectBudgetStatus(f.ProjectID, now); budget.Exceeded {
				stop(budget.Reason)
				return
			}
			actor, ok := h.repo.User(f.Actor)
			if !ok || h.sopActorCredentialError(actor, h.repo.EvoSOPPolicy(f.ProjectID, f.WorkflowID), wf) != nil {
				stop("授权人的模型凭据不可用，请检查个人配置")
				return
			}
			owner, _ := h.repo.User(source.ExecutionContext.ResponsibleUserID)
			source.Input = redactSecretValues(redactAgentToolResult(redactAgentToolResult(source.Input, owner), actor))
			if ref := check.Baseline; ref != nil {
				original, ok := h.repo.RunState(ref.RunID)
				if !ok || !matchesFlowReplay(original, f, ref.ReplayID) || original.Revision != ref.Revision ||
					original.Status != ref.Status || original.Input != evolution.SanitizeReplayInput(source.Input) {
					stop("对照记录或输入已变化，未启动候选")
					return
				}
			}
			f.Stage, f.Reason, f.Changed = domain.FlowStarting, "准备全流程回放", now
			claimed, err := h.repo.SaveFlowRollout(ctx, f)
			if err != nil {
				return
			}
			f = claimed
			replayID := "flowcheck-" + randomID()
			r, err := h.engine.StartFlowReplay(source, f, replayID)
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
				_ = h.engine.Cancel(r.ID)
			}
			return
		}
		if f.Stage != domain.FlowChecking {
			return
		}
		r, ok := h.repo.RunState(check.RunID)
		if !ok || !matchesFlowReplay(r, f, check.ReplayID) {
			stop("没有对应的隔离回放记录")
			return
		}
		if !domain.TerminalRunStatus(r.Status) {
			if now.Sub(f.Changed) > evoDefaultReplayTimeout {
				stop("回放超时，已停止")
			}
			return
		}
		if _, err := h.flowSource(ctx, f, ex); err != nil {
			stop(err.Error())
			return
		}
		measured := h.measureBenchmark(r, ex.RunID, b)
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
			original, ok := h.repo.RunState(ref.RunID)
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
		} else if f.Automatic && evolutionAutoEnabled() {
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

func flowScoreKey(pin repo.FlowTerminal) string {
	return fmt.Sprintf("%s/%d/%s", pin.RunID, pin.Revision, pin.Hash)
}

// Fetch one extra revision. If a whole window turned over between sweeps
// a failed candidate may already have fallen out of view. Fail closed
// rather than promote an unobserved batch or query unbounded run payloads.
func flowWindowCovered(pins []repo.FlowTerminal, scores map[string]int) bool {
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

func (h *evolutionHandlers) scoreFlowTrial(f *domain.FlowRollout, b domain.EvoBenchmark, now time.Time) {
	if f.Stage != domain.FlowReleased && now.Sub(f.TrialAt) > 14*24*time.Hour {
		f.Stage, f.Reason = domain.FlowClosed, "试用已到期，恢复原流程"
		return
	}
	var trial, control domain.EvoArmStats
	pins, err := h.repo.FlowTerminals(context.Background(), *f, evolution.TrialRunScanLimit+1)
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
			r, ok := h.repo.RunState(pin.RunID)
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
		if f.Automatic && evolutionAutoEnabled() {
			publishFlow(f, now)
		} else {
			f.Stage, f.Reason = domain.FlowReady, "试用通过，等待维护者确认全量发布"
		}
	} else if f.Stage == domain.FlowReady {
		f.Stage, f.Reason = domain.FlowTrial, "样本不足，继续观察"
	}
}
