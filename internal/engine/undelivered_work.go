package engine

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

// undeliveredWorkSummary marks the gate result guardUndeliveredWork parks a
// node with. Approving that node accepts the leftover changes; a rerun
// replaces the gate result and checks again.
const undeliveredWorkSummary = "仓库仍有未推送的改动"

const maxUndeliveredFilesListed = 20

// guardUndeliveredWork keeps a LOOP from succeeding while a repository
// checkout in its platform workspace still holds changes no remote branch
// has. Once succeeded, the workspace is reclaimed and those changes survive
// only in its snapshot, with nothing on the run pointing at them. It reports
// whether it parked a node.
func (e *Engine) guardUndeliveredWork(runID string, generation int) bool {
	r, ok := e.repo.RunState(runID)
	if !ok || r.IsWorkspace() || sharesWorkspace(r) || r.ExecutionContext.ParentRunID != "" || e.defaultExecutionRunner(r) != "" {
		return false
	}
	e.runEnvMu.Lock()
	env := e.runEnvs[runID]
	e.runEnvMu.Unlock()
	if env == nil || strings.TrimSpace(env.Workspace()) == "" {
		return false
	}
	wf := workflowForRun(e.repo, r)
	nodeID := lastFinishedNode(wf, r)
	if nodeID == "" {
		return false
	}
	if gate := r.Nodes[nodeID].GateResult; gate != nil && gate.Summary == undeliveredWorkSummary {
		return false
	}
	credentials := env.credentialSnapshot()
	ctx := withGitIdentity(context.Background(), credentials.GitUserName, credentials.GitUserEmail)
	ctx = withRunGitCredentials(ctx, credentials)
	ctx = gitwork.WithSSHKeys(e.withSSHKnownHosts(ctx), credentials.GitSSHKeys)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	var findings []domain.GateFinding
	var names []string
	for _, rc := range r.RepositoryContexts() {
		if rc.ReadOnly {
			continue
		}
		workspace := repositoryWorkspacePath(env.Workspace(), rc)
		if err := applyWorkspaceGitAuth(ctx, workspace); err != nil {
			continue
		}
		files, commits, err := gitwork.UnpushedWork(withRepositoryGit(ctx, rc), workspace, rc.WorkBranch)
		files = withoutArtifactOutputs(wf, rc, files)
		if err != nil || len(files) == 0 && commits == 0 {
			continue
		}
		name := firstNonEmptyString(rc.Name, rc.RepositoryID, rc.WorkspaceDir, "工作区仓库")
		names = append(names, name)
		findings = append(findings, domain.GateFinding{Severity: "high", Title: name, Evidence: describeUndeliveredWork(rc, files, commits)})
	}
	if len(findings) == 0 {
		return false
	}
	reason := fmt.Sprintf("LOOP 各节点已通过，但仓库 %s 仍有未推送到远端的改动，交付并未完成。运行判成功后工作区会被回收，这些改动只留在工作区快照里，所以先停在这里。", strings.Join(names, "、"))
	parked := false
	e.updateRunAt(runID, false, func(current *domain.Run) {
		nr := current.Nodes[nodeID]
		if current.Generation != generation || !e.ownsRun(*current) || nr == nil || nr.Status != "succeeded" {
			return
		}
		nr.Status, nr.Activity, nr.FinishedAt = "waiting_approval", "等待人工确认", time.Now().UTC()
		nr.RecoveryState = domain.RunRecoveryNone
		nr.GateResult = &domain.GateResult{
			Decision: "human", Summary: undeliveredWorkSummary, Reason: reason, Findings: findings,
			ActionRequired: "请从负责提交推送的节点（如「发起 MR」）重跑，或在工作区里提交并推送后再确认；确认通过会按现状结束运行，未推送的改动不会进入远端，之后只能从工作区快照恢复。",
		}
		current.Status = "running"
		e.event(current, nodeID, "delivery.unpushed", reason)
		parked = true
	})
	return parked
}

func describeUndeliveredWork(rc domain.RepositoryContext, files []string, commits int) string {
	var parts []string
	if branch := strings.TrimSpace(rc.WorkBranch); branch != "" {
		parts = append(parts, "工作分支 "+branch)
	}
	if commits > 0 {
		parts = append(parts, fmt.Sprintf("%d 个提交未推送", commits))
	}
	if len(files) > 0 {
		listed := files
		if len(listed) > maxUndeliveredFilesListed {
			listed = listed[:maxUndeliveredFilesListed]
		}
		text := fmt.Sprintf("%d 个文件未提交：%s", len(files), strings.Join(listed, "、"))
		if len(files) > len(listed) {
			text += " 等"
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "；")
}

// withoutArtifactOutputs drops the files nodes declare as artifacts: the
// platform collects those itself. A repository-scoped node declares paths
// inside the checkout, a run-scoped one paths from the run root.
func withoutArtifactOutputs(wf domain.WorkflowDefinition, rc domain.RepositoryContext, files []string) []string {
	declared := map[string]bool{}
	for _, node := range wf.Nodes {
		for _, contract := range node.ArtifactOutputs {
			if p := strings.TrimSpace(contract.Path); p != "" {
				declared[path.Clean(filepath.ToSlash(p))] = true
			}
		}
	}
	if len(declared) == 0 {
		return files
	}
	dir := strings.Trim(filepath.ToSlash(strings.TrimSpace(rc.WorkspaceDir)), "/")
	kept := files[:0:0]
	for _, file := range files {
		if !declared[file] && (dir == "" || !declared[path.Join(dir, file)]) {
			kept = append(kept, file)
		}
	}
	return kept
}

// lastFinishedNode is the succeeded agent or script node that finished last.
func lastFinishedNode(wf domain.WorkflowDefinition, r domain.Run) string {
	id, latest := "", time.Time{}
	for _, node := range wf.Nodes {
		nr := r.Nodes[node.ID]
		if node.Type == "approval" || nr == nil || nr.Status != "succeeded" {
			continue
		}
		if id == "" || nr.FinishedAt.After(latest) {
			id, latest = node.ID, nr.FinishedAt
		}
	}
	return id
}
