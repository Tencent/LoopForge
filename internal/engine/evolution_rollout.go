package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
	"agentflow/internal/repo"
)

// FlowCandidate recreates the proposal from server-owned assets. Only an
// additive verification instruction is eligible; no client graph, branch,
// credential, model or approver is accepted as a runtime override.
func (e *Engine) FlowCandidate(ctx context.Context, f domain.FlowRollout) (domain.WorkflowDefinition, domain.EvoBenchmark, error) {
	var empty domain.WorkflowDefinition
	var b domain.EvoBenchmark
	if f.Actor <= 0 {
		return empty, b, errors.New("流程未获授权")
	}
	if f.Automatic {
		enabled, _ := strconv.ParseBool(os.Getenv("AGENTFLOW_EVOLUTION_AUTO_ENABLED"))
		if !enabled {
			return empty, b, errors.New("部署已禁用自动发布")
		}
	}
	project, ok := e.repo.Project(f.ProjectID)
	if !ok || project.ArchivedAt != nil {
		return empty, b, errors.New("项目已归档或不可用")
	}
	for _, id := range []int64{f.Actor, f.DecisionBy} {
		if id == 0 {
			continue
		}
		user, ok := e.repo.User(id)
		if !ok || user.Disabled() || (!domain.CanReviewProjectJoin(project, id) && !e.repo.IsPlatformAdmin(user.LoginName)) {
			return empty, b, errors.New("授权人已失去项目管理权限")
		}
	}
	index, err := e.repo.FlowRolloutCatalog(ctx, f.ProjectID, f.WorkflowID)
	if err != nil {
		return empty, b, errors.New("无法核实项目资产")
	}
	wf, ok := index.Workflows[f.WorkflowID]
	if !ok || wf.Generic || wf.Shared || wf.ProjectID != project.ID || wf.Status != "published" || wf.Revision != wf.PublishedRevision || wf.Preview.Static() {
		return empty, b, errors.New("仅支持已发布且没有未发布修改的项目私有流程")
	}
	b, err = e.repo.EvoBenchmark(ctx, project.ID, wf.ID, f.Benchmark)
	if err != nil || len(b.Examples) == 0 || len(b.Examples) > 3 || len(b.Assertions) == 0 {
		return empty, b, errors.New("请选择带验收规则且包含 1 至 3 个样本的评测版本")
	}
	var evidence domain.EvoBenchmark
	if f.EvidenceVersion != 0 {
		if !f.Paired || f.EvidenceVersion != b.Version {
			return empty, b, errors.New("原评测版本不匹配")
		}
		evidence = b
	}
	review, _ := evolution.ReviewMaintenance(index, wf, project.OwnerID, evidence)
	if len(review.UpdatedIDs) == 0 || review.Blocker != "" || review.Digest != f.Digest || review.Instructions != f.Instructions || !slices.Equal(review.UpdatedIDs, f.Steps) {
		return empty, b, errors.New("流程或项目资产已变化，请重新核对")
	}
	policy := e.repo.EvoSOPPolicy(project.ID, wf.ID)
	hash, _ := json.Marshal([]any{domain.EvoScorerVersion, policy.ScoreBaseline, evolution.ActiveSOPAssertions(policy.Assertions)})
	if domain.ContentHash(string(hash)) != b.PolicyHash {
		return empty, b, errors.New("验收规则或评测口径已变化，请重新创建样本版本")
	}
	if err := e.repo.ValidateWorkflowAgentScopes(wf); err != nil {
		return empty, b, errors.New("角色授权已变化")
	}
	for i, n := range wf.Nodes {
		if n.Type == "approval" {
			continue
		}
		if n.Type != "agent" || n.AgentID == "" {
			return empty, b, errors.New("该节点类型需人工复核，请改用项目草稿")
		}
		if slices.Contains(f.Steps, n.ID) {
			wf.Nodes[i].NodePrompt = strings.TrimSpace(n.NodePrompt + "\n" + review.Instructions)
		}
	}
	return wf, b, nil
}

// The candidate is frozen into the run, not looked up when a node executes.
// A missing or stale release always leaves the incoming definition unchanged.
func (e *Engine) applyFlowRollout(ctx context.Context, wf *domain.WorkflowDefinition, ec domain.TelemetryContext, runID string, now time.Time) *domain.RunAssetPin {
	if e.repo.EvolutionRepo == nil || ec.IssueID == "" || ec.ProjectID == "" || wf.ProjectID != ec.ProjectID || ec.Purpose != "" || ec.ParentRunID != "" || ec.ScheduleJobID != "" || ec.SharedScheduleID != "" || ec.WorkspaceRunID != "" || len(ec.EvolutionCanaryIDs) != 0 || wf.Generic || wf.Shared {
		return nil
	}
	f, found := e.repo.ActiveFlowRollout(ctx, ec.ProjectID, wf.ID)
	if !found || !f.Serving() {
		return nil
	}
	if issue, ok := e.repo.Issue(ec.IssueID); !ok || issue.ProjectID != f.ProjectID {
		return nil
	}
	if f.Stage != domain.FlowReleased && now.Sub(f.TrialAt) > 14*24*time.Hour {
		return nil
	}
	original, ok := e.repo.Workflow(wf.ID)
	if !ok || original.Revision != wf.Revision || !reflect.DeepEqual(original.Nodes, wf.Nodes) || !slices.EqualFunc(original.Edges, wf.Edges, func(a, b domain.WorkflowEdge) bool { return reflect.DeepEqual(a, b) }) {
		return nil
	}
	patch, _, err := e.FlowCandidate(ctx, f)
	if err != nil || patch.Revision != wf.Revision || len(patch.Nodes) != len(wf.Nodes) {
		return nil
	}
	arm := "control"
	if f.Stage == domain.FlowReleased || evolution.CanaryBucket(runID, f.ID) < domain.FlowTrialPercent {
		wf.Nodes = slices.Clone(wf.Nodes)
		for i, n := range wf.Nodes {
			if slices.Contains(f.Steps, n.ID) {
				wf.Nodes[i].NodePrompt = patch.Nodes[i].NodePrompt
			}
		}
		arm = "trial"
		if f.Stage == domain.FlowReleased {
			arm = "released"
		}
	}
	return &domain.RunAssetPin{RunID: runID, AssetKind: "flow", AssetID: f.ID, Hash: domain.ContentHash(arm + f.Digest), Version: f.Revision, CreatedAt: now}
}

// StartFlowReplay uses the existing isolated replay admission and replays all
// nodes. It cannot substitute an edited workflow supplied by the client.
func (e *Engine) StartFlowReplay(source domain.Run, f domain.FlowRollout, checkID string) (domain.Run, error) {
	current, ok := e.repo.ActiveFlowRollout(context.Background(), f.ProjectID, source.WorkflowID)
	if !ok || current.ID != f.ID || current.Revision != f.Revision || current.Stage != domain.FlowStarting || source.ExecutionContext.ProjectID != f.ProjectID || source.ExecutionContext.IsEvolutionReplay() || checkID == "" {
		return domain.Run{}, fmt.Errorf("流程回放未获授权或已取消")
	}
	next := slices.IndexFunc(current.Checks, func(check domain.FlowCheck) bool { return !check.Passed })
	if next < 0 || current.Checks[next].SourceID != source.ID || current.Checks[next].RunID != "" {
		return domain.Run{}, errors.New("待验证样本已改变")
	}
	ec := domain.TelemetryContext{ProjectID: current.ProjectID, ResponsibleUserID: current.Actor, Purpose: domain.RunPurposeEvolutionReplay, EvolutionReplayID: checkID}
	run, _, err := e.startEvolutionReplay(source, evolution.ReplayRepositories(source, checkID), ec, nil, &current)
	return run, err
}

func (e *Engine) closeUntrackedFlow(run domain.Run, pin domain.RunAssetPin) {
	ctx := context.Background()
	f, ok := e.repo.ActiveFlowRollout(ctx, run.ExecutionContext.ProjectID, run.WorkflowID)
	if !ok || f.ID != pin.AssetID {
		return
	}
	f.Stage, f.Changed, f.Reason = domain.FlowClosed, time.Now().UTC(), "运行版本无法记录，后续需求恢复原流程"
	if _, err := e.repo.SaveFlowRollout(ctx, f); err != nil {
		log.Printf("cannot stop untracked release %s: %v", f.ID, err)
	}
}

// A replay or a measured rollout arm must retain the graph it was scored
// against, even after the release has been stopped or superseded.
func frozenEvolutionSnapshot(st *repo.Store, run *domain.Run) (bool, error) {
	if run.ExecutionContext.IsEvolutionReplay() {
		return true, nil
	}
	if st.EvolutionRepo == nil || run.ID == "" {
		return false, nil
	}
	return st.HasFlowPin(context.Background(), run.ID)
}
