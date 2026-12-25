package engine

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

// Only code-delivery gates get an automatic pin. Do not turn every question,
// human intervention, or post-delivery approval into a Git requirement.
func (e *Engine) isMRStep(wf domain.WorkflowDefinition, node domain.WorkflowNode) bool {
	if node.Type == "approval" {
		return false
	}
	if node.ID == "mr" {
		return true
	}
	outputs := node.ArtifactOutputs
	if node.AgentID != "" {
		if a, ok := workflowAgent(e.repo, wf, node.AgentID); ok {
			for _, g := range a.Verification {
				if strings.EqualFold(g.Mode, domain.VerificationModeMR) {
					return true
				}
			}
			outputs = mergeArtifactContracts(a.ArtifactOutputs, outputs)
		}
	}
	for _, out := range outputs {
		if out.Name == "mr-body" {
			return true
		}
	}
	return false
}

func (e *Engine) codeGate(wf domain.WorkflowDefinition, id string) bool {
	// Stop at the next approval or development step; earlier requirements
	// approvals do not authorize code that has not yet been developed.
	seen := map[string]bool{id: true}
	queue := []string{id}
	for len(queue) > 0 {
		src := queue[0]
		queue = queue[1:]
		for _, edge := range wf.Edges {
			if edge.Source != src || seen[edge.Target] {
				continue
			}
			seen[edge.Target] = true
			for _, next := range wf.Nodes {
				if next.ID != edge.Target || next.Type == "approval" {
					continue
				}
				if e.isMRStep(wf, next) {
					return true
				}
				if next.MetricStage != "development" {
					queue = append(queue, next.ID)
				}
			}
		}
	}
	return false
}

func (e *Engine) localDeliveryCheck(ctx context.Context, run domain.Run, rc domain.RepositoryContext) domain.RunnerWorkspaceResponse {
	req := domain.RunnerWorkspaceRequest{
		RunID: workspaceRunID(run), RunStatus: run.Status, WorkspaceLayout: run.ExecutionContext.RunnerWorkspaceLayout,
		Operation:     domain.RunnerWorkspaceOperationWorkingReview,
		Repositories:  []domain.RepositoryContext{{Name: rc.Name, RepositoryID: rc.RepositoryID, WorkspaceDir: rc.WorkspaceDir, WorkBranch: rc.WorkBranch}},
		WorkingReview: &domain.WorkingReviewRequest{Scope: "staged", VersionOnly: true},
	}
	if e.RunExecutionRunner(run) != "" {
		if e.WorkspaceCheckpointTransport != nil {
			resp, err := e.WorkspaceCheckpointTransport(ctx, run, req)
			if err == nil {
				return resp
			}
		}
		return domain.RunnerWorkspaceResponse{Status: 503}
	}
	root, reason := e.LocalRunWorkspace(run)
	if reason != "" {
		return domain.RunnerWorkspaceResponse{Status: 409}
	}
	data, _ := json.Marshal(gitwork.WorkspaceWorkingReview(ctx, root, rc, *req.WorkingReview))
	return domain.RunnerWorkspaceResponse{Status: 200, Payload: data}
}

func (e *Engine) deliveryCheck(ctx context.Context, run domain.Run, rc domain.RepositoryContext) (gitwork.WorkingReview, error) {
	var resp domain.RunnerWorkspaceResponse
	var err error
	remote := e.RunExecutionRunner(run) != ""
	if (remote && e.WorkspaceCheckpointTransport == nil) || (!remote && e.foreignWorkspaceBind(run)) {
		resp, err = e.requestWorkspaceCheckpoint(ctx, run, domain.RunnerWorkspaceRequest{
			RunID: run.ID, Operation: domain.RunnerWorkspaceOperationWorkingReview,
			Repositories:  []domain.RepositoryContext{{RepositoryID: rc.RepositoryID}},
			WorkingReview: &domain.WorkingReviewRequest{Scope: "staged", VersionOnly: true},
		})
	} else {
		resp = e.localDeliveryCheck(ctx, run, rc)
	}
	var check gitwork.WorkingReview
	if err != nil || resp.Status >= 400 || resp.Error != "" || json.Unmarshal(resp.Payload, &check) != nil || check.Repository != rc.Name || check.Scope != "staged" || check.Problem != "" || len(check.State) != 64 || check.HeadSHA == "" {
		return check, apperr.Newf(apperr.Conflict, "无法核实仓库 %s 的交付版本，请确认工作区和执行机器可用后重试", rc.Name)
	}
	return check, nil
}

// Nil expected means capture. A non-nil proof must cover every writable
// repository exactly once. No patch, token or mutable file path is persisted.
func (e *Engine) checkDelivery(ctx context.Context, run domain.Run, expected map[string]string, retry bool) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	changed := apperr.New(apperr.Conflict, "工作提交或暂存内容已变化，请重新查看代码变更并确认；已进入交付时请退回重新验收")
	got := map[string]string{}
	for _, rc := range run.RepositoryContexts() {
		if rc.ReadOnly || rc.AlignOnly || rc.RepositoryID == "" {
			continue
		}
		if _, dup := got[rc.RepositoryID]; dup {
			return nil, changed
		}
		check, err := e.deliveryCheck(ctx, run, rc)
		if err != nil {
			return nil, err
		}
		got[rc.RepositoryID] = check.State
		if expected != nil {
			want := expected[rc.RepositoryID]
			if want == "" || want != check.State && (!retry || want != check.CommittedState) {
				return nil, changed
			}
		}
	}
	if expected != nil && len(expected) != len(got) {
		return nil, changed
	}
	return got, nil
}

// A fresh preview can replace the gate snapshot; chat/IM and clients without
// a preview use the server's persisted gate version, never the latest by fiat.
// Called under stateMu. Remote I/O must not hold that lock. The existing
// PutRunAtRevision fence rejects concurrent pause, retry and cancellation.
func (e *Engine) verifyCodeApproval(ctx context.Context, r domain.Run, wf domain.WorkflowDefinition, nodeID string, viewed map[string]string) error {
	nr := r.Nodes[nodeID]
	want := nr.DeliveryReview
	if viewed != nil {
		want = viewed
	}
	if len(nr.DeliveryReview) == 0 {
		approval := false
		for _, n := range wf.Nodes {
			if n.ID == nodeID {
				approval = n.Type == "approval"
				break
			}
		}
		if !approval || !e.codeGate(wf, nodeID) {
			return nil
		}
		if viewed == nil {
			for _, rc := range r.RepositoryContexts() {
				if rc.RepositoryID != "" && !rc.ReadOnly && !rc.AlignOnly {
					return apperr.New(apperr.Conflict, "本轮还没有交付快照，请在网页重新查看代码变更后确认")
				}
			}
			return nil
		}
	}
	e.stateMu.Unlock()
	defer e.stateMu.Lock()
	pin, err := e.checkDelivery(ctx, r, want, false)
	if err != nil {
		return err
	}
	nr.DeliveryReview = pin
	return ctx.Err()
}

// Walk backwards to the nearest approval on each active delivery path.
func deliveryPins(r domain.Run, wf domain.WorkflowDefinition, node domain.WorkflowNode) (map[string]string, error) {
	var pin map[string]string
	seen := map[string]bool{node.ID: true}
	queue := []string{node.ID}
	for len(queue) > 0 {
		dst := queue[0]
		queue = queue[1:]
		for i, edge := range wf.Edges {
			if edge.Target != dst || seen[edge.Source] {
				continue
			}
			up := r.Nodes[edge.Source]
			if up == nil || up.Status != "succeeded" || (up.RouteDecision != nil && !routeEdgeSelected(up.RouteDecision, edge, i)) {
				continue
			}
			seen[edge.Source] = true
			if len(up.DeliveryReview) > 0 {
				if pin != nil && !maps.Equal(pin, up.DeliveryReview) {
					return nil, apperr.New(apperr.Conflict, "上游验收的交付版本不一致，请重新验收")
				}
				pin = up.DeliveryReview
				continue
			}
			queue = append(queue, edge.Source)
		}
	}
	return pin, nil
}
