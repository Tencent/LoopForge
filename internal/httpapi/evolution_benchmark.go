package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (h *evolutionHandlers) benchmarkScope(c *gin.Context, write bool) (string, string, bool) {
	p, w := strings.TrimSpace(c.Query("projectId")), strings.TrimSpace(c.Query("workflowId"))
	if !h.requireProjectReader(c, p) || (write && !h.requireProjectWriter(c, p)) {
		return "", "", false
	}
	if project, exists := h.repo.Project(p); !exists || !h.projectReadAllowed(c.Request, project) {
		c.JSON(403, gin.H{"error": "只有项目成员可以查看评测记录"})
		return "", "", false
	}
	if wf, ok := h.repo.Workflow(w); !ok || !workflowVisibleToProject(wf, p) {
		c.JSON(404, gin.H{"error": "当前项目找不到此 LOOP"})
		return "", "", false
	}
	c.Header("Cache-Control", "private, no-store")
	return p, w, true
}

func (h *evolutionHandlers) benchmarks(c *gin.Context) {
	p, w, ok := h.benchmarkScope(c, false)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	versions, err := h.repo.EvoBenchmarkVersions(ctx, p, w)
	if err != nil {
		respond(c, err)
		return
	}
	runs, err := h.repo.BenchmarkSources(ctx, p, w)
	if err != nil {
		respond(c, err)
		return
	}
	candidates, err := h.repo.BenchmarkCandidates(ctx, p, w)
	if err != nil {
		respond(c, err)
		return
	}
	assertions := evolution.ActiveSOPAssertions(h.repo.EvoSOPPolicy(p, w).Assertions)
	c.JSON(200, gin.H{"versions": versions, "runs": runs, "candidates": candidates, "checks": len(assertions)})
}

func benchmarkDigest(v any) string {
	data, _ := json.Marshal(v)
	return domain.ContentHash(string(data))
}

func (h *evolutionHandlers) measureBenchmark(run domain.Run, source string, b domain.EvoBenchmark) domain.EvoDeliveryOutcome {
	var evaluation *domain.RunEvalRecord
	for _, ev := range h.repo.ListRunEvals(run.ID) {
		if ev.Status == domain.RunEvalSucceeded {
			evaluation = &ev
			break
		}
	}
	u, _ := h.repo.User(run.ExecutionContext.ResponsibleUserID)
	return evolution.BenchmarkOutcome(run, source, b, evaluation, func(text string) string {
		return domain.TrimEvoText(redactSecretValues(redactAgentToolResult(text, u)), 160)
	})
}

func (h *evolutionHandlers) benchmarkExample(id, issueID string, b domain.EvoBenchmark) (domain.EvoBenchmarkExample, error) {
	var item domain.EvoBenchmarkExample
	r, ok := h.repo.RunState(id)
	issue, exists := h.repo.Issue(r.ExecutionContext.IssueID)
	if !ok || !exists || issueID != issue.ID || issue.ProjectID != b.ProjectID || domain.RunProjectID(r, issue.ProjectID) != b.ProjectID || r.WorkflowID != b.WorkflowID ||
		r.IsWorkspace() || r.ExecutionContext.Purpose != "" || r.ExecutionContext.ParentRunID != "" || (r.Status != "succeeded" && r.Status != "failed") {
		return item, HTTPError{409, "只能选取本项目、本流程中成功或失败的真实需求运行"}
	}
	outcome := h.measureBenchmark(r, r.ID, b)
	// Use only a confirmed tracker write-back followed by an observed merge.
	// Do not substitute issue creation / generic closure for either endpoint.
	if start := issue.Clarification.WriteBackAt; !start.IsZero() && issue.Clarification.WriteBackStatus == "succeeded" &&
		issue.DeliveryMRState == "merged" && !issue.CompletedAt.Before(start) && !issue.CompletedAt.Before(r.CreatedAt) && r.Status == "succeeded" {
		ms := issue.CompletedAt.Sub(start).Milliseconds()
		outcome.MergeMs = &ms
	}
	item = domain.EvoBenchmarkExample{IssueID: issue.ID, RunID: r.ID, WorkflowVersion: r.WorkflowSnapshot.Version, Revision: r.WorkflowSnapshot.Revision,
		RunRevision: r.Revision, SourceDigest: benchmarkDigest([]any{r.Input, r.WorkflowSnapshot, r.Repositories}), Outcome: outcome}
	return item, nil
}

func (h *evolutionHandlers) createBenchmark(c *gin.Context) {
	project, workflow, ok := h.benchmarkScope(c, true)
	if !ok {
		return
	}
	var req struct {
		Name        string                      `json:"name"`
		BaseVersion int                         `json:"baseVersion"`
		RunIDs      []string                    `json:"runIds"`
		Effort      map[string]domain.EvoEffort `json:"effort"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 12<<10)
	if !decode(c, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len([]rune(req.Name)) > 100 || len(req.RunIDs) == 0 || len(req.RunIDs) > 30 || req.BaseVersion < 0 {
		c.JSON(400, gin.H{"error": "请填写样本集名称，并选择 1 至 30 条运行"})
		return
	}
	policy := h.repo.EvoSOPPolicy(project, workflow)
	b := domain.EvoBenchmark{ProjectID: project, WorkflowID: workflow, Name: req.Name, CreatedBy: h.currentUserID(c), Scorer: domain.EvoScorerVersion,
		Baseline: policy.ScoreBaseline, Assertions: evolution.ActiveSOPAssertions(policy.Assertions)}
	b.PolicyHash = benchmarkDigest([]any{b.Scorer, b.Baseline, b.Assertions})
	seen := map[string]bool{}
	for i, id := range req.RunIDs {
		if c.Request.Context().Err() != nil {
			return
		}
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			c.JSON(400, gin.H{"error": "样本为空或重复"})
			return
		}
		seen[id] = true
		req.RunIDs[i] = id
	}
	// A measured zero is valid. Never turn an unfinished entry into zero effort.
	for id, e := range req.Effort {
		if !seen[id] {
			c.JSON(400, gin.H{"error": "工时记录必须对应已选运行"})
			return
		}
		for _, n := range []*int{e.Setup, e.Maintenance, e.Handling} {
			if n == nil || *n < 0 || *n > 525600 {
				c.JSON(400, gin.H{"error": "每项实际工时请填写 0 到 525600 之间的整数分钟，未记录时请全部留空"})
				return
			}
		}
	}
	// Validate task ownership in one query before loading any artifact content.
	sources, err := h.repo.BenchmarkSources(c.Request.Context(), project, workflow, req.RunIDs...)
	if err != nil {
		respond(c, err)
		return
	}
	eligible := map[string]string{}
	for _, row := range sources {
		eligible[row.RunID] = row.IssueID
	}
	if len(eligible) != len(req.RunIDs) {
		c.JSON(409, gin.H{"error": "只能选取本项目、本流程中成功或失败的真实需求运行"})
		return
	}
	for _, id := range req.RunIDs {
		if c.Request.Context().Err() != nil {
			return
		}
		item, err := h.benchmarkExample(id, eligible[id], b)
		if err != nil {
			respond(c, err)
			return
		}
		if e, recorded := req.Effort[id]; recorded {
			item.Outcome.Effort = &e
		}
		b.Examples = append(b.Examples, item)
	}
	saved, err := h.repo.AppendEvoBenchmark(c.Request.Context(), b, req.BaseVersion)
	if errors.Is(err, repo.ErrBenchmarkConflict) {
		c.JSON(409, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		respond(c, err)
		return
	}
	c.JSON(201, gin.H{"version": saved.Version, "samples": len(saved.Examples), "policyHash": saved.PolicyHash})
}

type benchmarkPair struct {
	SourceID    string                     `json:"sourceId"`
	CandidateID string                     `json:"candidateId,omitempty"`
	Reason      string                     `json:"reason,omitempty"`
	Outcome     *domain.EvoDeliveryOutcome `json:"outcome,omitempty"`
}

func (h *evolutionHandlers) benchmarkPair(b domain.EvoBenchmark, s domain.EvoBenchmarkExample, p domain.EvoProposal) benchmarkPair {
	pair := benchmarkPair{SourceID: s.RunID}
	if b.Scorer != domain.EvoScorerVersion {
		pair.Reason = "评分器已变更，请建立新版本"
		return pair
	}
	var found []domain.EvoReplay
	for _, r := range p.Replays {
		if r.SourceRunID == s.RunID && r.ProposalID == p.ID && (r.ProjectID == "" || r.ProjectID == b.ProjectID) {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		pair.Reason = "缺少唯一对应的回放"
		return pair
	}
	replay := found[0]
	if len(replay.ReusedNodes) > 0 {
		pair.Reason = "部分节点复用，无法作整轮比较"
		return pair
	}
	if replay.RunID == "" || replay.FinishedAt.IsZero() || replay.Outcome == domain.EvoOutcomeBlocked || (replay.Status != "succeeded" && replay.Status != "failed") {
		pair.Reason = "回放未完成或受阻"
		return pair
	}
	source, ok := h.repo.RunProgress(s.RunID)
	if !ok || h.runProject(source) != b.ProjectID || source.Revision != s.RunRevision || benchmarkDigest([]any{source.Input, source.WorkflowSnapshot, source.Repositories}) != s.SourceDigest {
		pair.Reason = "历史运行已变更或删除"
		return pair
	}
	r, ok := h.repo.RunState(replay.RunID)
	if !ok || h.runProject(r) != b.ProjectID || r.WorkflowID != b.WorkflowID || r.Status != replay.Status ||
		!r.ExecutionContext.IsEvolutionReplay() || r.ExecutionContext.EvolutionReplayID != replay.ID || r.ExecutionContext.ParentRunID != "" {
		pair.Reason = "回放来源或状态不一致"
		return pair
	}
	o := h.measureBenchmark(r, s.RunID, b)
	if o.Checks != s.Outcome.Checks {
		pair.Reason = "验收项不一致"
		return pair
	}
	pair.CandidateID = r.ID
	pair.Outcome = &o
	return pair
}

func (h *evolutionHandlers) benchmarkReport(c *gin.Context) {
	p, w, ok := h.benchmarkScope(c, false)
	if !ok {
		return
	}
	version, err := strconv.Atoi(c.Query("version"))
	if err != nil || version < 1 {
		c.JSON(400, gin.H{"error": "请选择样本版本"})
		return
	}
	b, err := h.repo.EvoBenchmark(c.Request.Context(), p, w, version)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "未找到样本版本"})
		return
	}
	if err != nil {
		respond(c, err)
		return
	}
	var all, before, after []domain.EvoDeliveryOutcome
	for _, s := range b.Examples {
		all = append(all, s.Outcome)
	}
	out := gin.H{"version": b.Version, "name": b.Name, "createdAt": b.CreatedAt, "createdBy": b.CreatedBy, "scorer": b.Scorer, "policyHash": b.PolicyHash,
		"checks": len(b.Assertions), "examples": b.Examples, "baseline": evolution.SummarizeBenchmark(all)}
	id := strings.TrimSpace(c.Query("proposalId"))
	if id == "" {
		c.JSON(200, out)
		return
	}
	proposal, ok := h.repo.EvoProposal(id)
	if !ok || proposal.ProjectID != p || (proposal.WorkflowID != "" && proposal.WorkflowID != w) {
		c.JSON(404, gin.H{"error": "候选提案不可用"})
		return
	}
	var pairs []benchmarkPair
	for _, s := range b.Examples {
		if c.Request.Context().Err() != nil {
			return
		}
		pair := h.benchmarkPair(b, s, proposal)
		pairs = append(pairs, pair)
		if pair.Outcome != nil {
			before = append(before, s.Outcome)
			after = append(after, *pair.Outcome)
		}
	}
	a, z := evolution.SummarizeBenchmark(before), evolution.SummarizeBenchmark(after)
	out["pairs"], out["before"], out["after"] = pairs, a, z
	out["proposalId"], out["proposalRevision"] = id, proposal.Revision
	reason := ""
	switch {
	case len(before) != len(all):
		reason = fmt.Sprintf("只有 %d/%d 条完整配对，需补齐回放", len(before), len(all))
	case z.Checked != z.Runs:
		reason = "部分样本缺少可执行验收规则，不能判断达标"
	case !proposal.Summary.Passed || proposal.Summary.Regressed > 0:
		reason = "提案原有回放门禁未通过或存在退化"
	case z.Succeeded != z.Runs || z.Accepted != z.Runs:
		reason = "仍有失败或验收未通过的样本"
	case z.FirstPass < a.FirstPass || z.Findings > a.Findings || z.Reworks > a.Reworks:
		reason = "首次验收、Review 发现数或返工有退化，需复核"
	case proposal.Status != domain.EvoProposalPending:
		reason = "提案不处于待确认状态"
	default:
		reason = "本批样本通过，可提交试用评审"
	}
	out["assessment"] = reason
	c.JSON(200, out)
}
