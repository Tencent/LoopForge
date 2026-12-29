package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

const maxSOPNesting = 6

var errSOPArtifactWrite = errors.New("保存子 LOOP 产物失败")

type sopArtifactWriteError struct {
	msg   string
	cause error
}

func (e sopArtifactWriteError) Error() string { return e.msg + ": " + e.cause.Error() }
func (e sopArtifactWriteError) Unwrap() error { return e.cause }
func (e sopArtifactWriteError) Is(target error) bool {
	return target == errSOPArtifactWrite
}

func (e *Engine) executeSOPNode(ctx context.Context, runID string, wf domain.WorkflowDefinition, node domain.WorkflowNode, attempt, generation int) {
	fail := func(err error) {
		if err == nil {
			return
		}
		if ctx.Err() != nil {
			return
		}
		e.nodeFailedAt(runID, node, attempt, generation, err, nodeRejects(node))
	}
	parent, ok := e.repo.RunState(runID)
	if !ok {
		fail(fmt.Errorf("parent run disappeared"))
		return
	}
	lang := locale.Language(parent.ExecutionContext.Language)
	childID := strings.TrimSpace(node.SOPWorkflowID)
	if childID == "" {
		fail(errors.New(lang.Text("LOOP 节点未选择要跑的流程", "Select a child LOOP for this node.")))
		return
	}
	if err := e.guardSOPCycle(parent, childID); err != nil {
		fail(err)
		return
	}
	childWorkflow, found := e.repo.Workflow(childID)
	if !found {
		fail(fmt.Errorf(lang.Text("LOOP 流程 %q 不存在", "Child LOOP %q was not found."), childID))
		return
	}
	parentProject := strings.TrimSpace(parent.ExecutionContext.ProjectID)
	if parentProject == "" {
		parentProject = strings.TrimSpace(parent.WorkflowSnapshot.ProjectID)
	}
	if !nestedLOOPVisibleFor(childWorkflow, parent.WorkflowSnapshot, parentProject) {
		fail(errors.New(lang.Text("只能在当前项目运行其私有 LOOP", "Run private LOOPs only in their own project.")))
		return
	}
	// A LOOP node does not acquire a sandbox itself. Restore the checkout
	// before its child can start in it.
	if !parent.WorkspaceCleanedAt.IsZero() {
		if err := e.restoreCheckpointForExecution(ctx, parent, nil); err != nil {
			fail(err)
			return
		}
	}
	var child domain.Run
	if nr := parent.Nodes[node.ID]; nr != nil && nr.ChildRunID != "" {
		// A deploy, pause or lease takeover interrupted the parent while its
		// child kept going (or finished); keep following that child, including
		// its outcome, instead of starting the LOOP over. Reset paths that want a
		// fresh child clear ChildRunID.
		if prev, ok := e.repo.RunState(nr.ChildRunID); ok {
			if prev.WorkflowID == childID {
				child = prev
			} else if isLiveStatus(prev.Status) {
				// The node was re-pointed to another LOOP (RefreshRunSOP); the old
				// child's work does not belong to this node any more.
				_ = e.Cancel(prev.ID)
			}
		}
	}
	if child.ID == "" {
		// A pool run binds its execution machine at its first non-LOOP node.
		// Bind it now so the child inherits the machine holding the shared
		// checkout instead of picking its own.
		bound, err := e.bindPoolRunner(ctx, parent, node.ID)
		if err != nil {
			fail(err)
			return
		}
		parent = bound
		childInput := sopChildInput(parent, node)
		exec := parent.ExecutionContext
		exec.ParentRunID = parent.ID
		exec.ParentNodeID = node.ID
		// The child works in the parent's checkout, so its code changes are
		// there when the parent continues; nothing goes through the remote.
		exec.WorkspaceRunID = workspaceRunID(parent)
		exec.RunID = ""
		exec.TraceID = parent.ExecutionContext.TraceID
		started, err := e.StartWithRepositories(ctx, childID, childInput, parent.RepositoryContexts(), exec)
		if err != nil {
			fail(fmt.Errorf(lang.Text("启动子 LOOP：%w", "Start the child LOOP: %w"), err))
			return
		}
		child = started
		e.updateRun(runID, func(r *domain.Run) {
			if nr := r.Nodes[node.ID]; nr != nil {
				nr.ChildRunID = child.ID
				nr.Activity = lang.Text("正在执行子 LOOP ", "Running child LOOP ") + childID
			}
			e.event(r, node.ID, "sop.started", node.Name+lang.Text(" 启动子流程 ", " started child LOOP ")+childID)
		})
		e.observe(runID, node.ID, domain.TelemetryEvent{
			Category: "orchestration", Name: "sop.child.started", Phase: "start",
			Message:    lang.Text("子 LOOP 已启动", "Child LOOP started."),
			Attributes: map[string]any{"childRunId": child.ID, "sopWorkflowId": childID},
		})
	} else {
		if nr := parent.Nodes[node.ID]; nr != nil && isResumePausedChildActivity(nr.Activity) && child.Status == "waiting" && child.PauseRequested {
			if err := e.ResumePausedContext(ctx, child.ID, nr.Feedback); err != nil {
				fail(fmt.Errorf(lang.Text("继续子 LOOP %s：%w", "Resume child LOOP %s: %w"), child.ID, err))
				return
			}
		}
		e.updateRun(runID, func(r *domain.Run) {
			if nr := r.Nodes[node.ID]; nr != nil {
				nr.Activity = lang.Text("正在执行子 LOOP ", "Running child LOOP ") + childID
			}
		})
		e.observe(runID, node.ID, domain.TelemetryEvent{
			Category: "orchestration", Name: "sop.child.reattached", Phase: "start",
			Message:    lang.Text("重新接上仍在运行的子 LOOP", "Reattached to the running child LOOP."),
			Attributes: map[string]any{"childRunId": child.ID, "sopWorkflowId": childID},
		})
	}
	finished, err := e.waitChildRun(ctx, runID, child.ID, lang)
	if err != nil {
		fail(err)
		return
	}
	if finished.Status != "succeeded" {
		if detail := childFailureDetail(finished, lang); detail != "" {
			fail(fmt.Errorf(lang.Text("子 LOOP %s %s：%s", "Child LOOP %s finished with status %s: %s"), childID, finished.Status, detail))
		} else {
			fail(fmt.Errorf(lang.Text("子 LOOP %s %s", "Child LOOP %s finished with status %s."), childID, finished.Status))
		}
		return
	}
	imported, err := importChildArtifacts(parent.ID, node, attempt, finished, lang)
	if err != nil {
		fail(err)
		return
	}
	applied := false
	err = e.updateRunErr(runID, func(r *domain.Run) {
		nr := r.Nodes[node.ID]
		if !shouldCommitNodeOutcome(*r, nr, generation, attempt, true) {
			return
		}
		applied = true
		nr.ChildRunID = finished.ID
		r.Artifacts = append(r.Artifacts, imported...)
		nr.Output = fmt.Sprintf(lang.Text("子 LOOP %s 已完成，交接 %d 个产物", "Child LOOP %s completed and handed off %d artifacts."), childID, len(imported))
		nr.Error = ""
		nr.Status = "succeeded"
		nr.FinishedAt = time.Now().UTC()
		e.event(r, node.ID, "node.succeeded", node.Name+lang.Text(" 已完成", " completed"))
	})
	if !applied {
		return
	}
	if err != nil {
		if ctx.Err() == nil {
			prefix := lang.Text(errSOPArtifactWrite.Error(), "Could not save child LOOP artifacts")
			e.nodeFailedAt(runID, node, attempt, generation, sopArtifactWriteError{msg: prefix, cause: err}, false)
		}
		return
	}
	for _, artifact := range imported {
		e.observe(runID, node.ID, domain.TelemetryEvent{
			Category: "artifact", Name: "artifact.published", Phase: "finish",
			Message: artifact.Name, Attributes: map[string]any{"artifactId": artifact.ID, "path": artifact.Path, "childRunId": finished.ID},
		})
	}
}

func (e *Engine) guardSOPCycle(parent domain.Run, childWorkflowID string) error {
	lang := locale.Language(parent.ExecutionContext.Language)
	childWorkflowID = strings.TrimSpace(childWorkflowID)
	seen := map[string]bool{}
	depth := 0
	current := parent
	for {
		wfID := strings.TrimSpace(current.WorkflowID)
		if wfID != "" {
			if wfID == childWorkflowID {
				return fmt.Errorf(lang.Text("LOOP 节点不能循环引用流程 %q", "LOOP node cannot circularly reference workflow %q."), childWorkflowID)
			}
			if seen[wfID] {
				return errors.New(lang.Text("LOOP 嵌套链出现循环", "Circular LOOP nesting detected."))
			}
			seen[wfID] = true
		}
		depth++
		if depth >= maxSOPNesting {
			return fmt.Errorf(lang.Text("LOOP 嵌套超过 %d 层", "LOOP nesting exceeds the limit of %d levels."), maxSOPNesting)
		}
		parentID := strings.TrimSpace(current.ExecutionContext.ParentRunID)
		if parentID == "" {
			return nil
		}
		next, ok := e.repo.RunState(parentID)
		if !ok {
			return nil
		}
		current = next
	}
}

func sopChildInput(parent domain.Run, node domain.WorkflowNode) string {
	input := strings.TrimSpace(parent.Input)
	prior := ancestors(parent.WorkflowSnapshot, node.ID)
	var names []string
	seen := map[string]bool{}
	for _, art := range parent.Artifacts {
		if art.Name == "" || art.Name == "repository-patch" || seen[art.Name] {
			continue
		}
		if len(prior) > 0 && !prior[art.NodeID] {
			continue
		}
		seen[art.Name] = true
		names = append(names, art.Name)
	}
	if len(node.ArtifactOutputs) > 0 {
		input += "\n\nThis LOOP node will publish these artifacts to the next parent step: " + joinArtifactNames(node.ArtifactOutputs)
	}
	if len(names) == 0 {
		return input
	}
	input += "\n\nHandoff from previous nodes in the parent flow:"
	for _, name := range names {
		input += "\n- " + name
	}
	input += "\nContinue from those deliverables; do not redo the previous LOOP."
	return input
}

func joinArtifactNames(contracts []domain.ArtifactContract) string {
	names := make([]string, 0, len(contracts))
	for _, c := range contracts {
		if name := strings.TrimSpace(c.Name); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

func (e *Engine) waitChildRun(ctx context.Context, parentID, childID string, languages ...locale.Language) (domain.Run, error) {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			// Drain, pause or lease loss: the child is resumed on its own and the
			// parent re-attaches to it. Only an explicit parent cancel stops it.
			if parent, ok := e.repo.RunState(parentID); ok && (parent.CancelRequested || parent.Status == "cancelled") {
				_ = e.Cancel(childID)
			}
			return domain.Run{}, ctx.Err()
		case <-ticker.C:
			if parent, ok := e.repo.RunProgress(parentID); ok && (parent.CancelRequested || parent.Status == "cancelled") {
				_ = e.Cancel(childID)
				return domain.Run{}, errors.New(lang.Text("父流程已取消", "Parent LOOP was canceled."))
			}
			// Poll without artifact bodies; the handoff reads them once.
			child, ok := e.repo.RunProgress(childID)
			if !ok {
				return domain.Run{}, errors.New(lang.Text("子 LOOP 运行消失", "Child LOOP run was not found."))
			}
			if domain.TerminalRunStatus(child.Status) {
				if child, ok = e.repo.RunState(childID); !ok {
					return domain.Run{}, fmt.Errorf(lang.Text("读取子 LOOP %s 的产物失败", "Could not read artifacts from child LOOP %s."), childID)
				}
				return child, nil
			}
		}
	}
}

func importChildArtifacts(parentID string, node domain.WorkflowNode, attempt int, child domain.Run, languages ...locale.Language) ([]domain.Artifact, error) {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	want := map[string]bool{}
	for _, contract := range node.ArtifactOutputs {
		if name := strings.TrimSpace(contract.Name); name != "" {
			want[name] = true
		}
	}
	now := time.Now().UTC()
	// A reworked child node publishes the same name again; hand off the newest.
	latest := map[string]domain.Artifact{}
	var order []string
	for _, art := range child.Artifacts {
		if ref := child.WorkflowSnapshot.GroupSOPHandoff; ref != nil && art.NodeID == groupSOPHandoffNode && (art.ID == ref.SummaryArtifactID || art.ID == ref.TranscriptArtifactID) {
			continue // inherited context is not a child deliverable
		}
		name := strings.TrimSpace(art.Name)
		if name == "" || name == "repository-patch" {
			continue
		}
		if len(want) > 0 && !want[name] {
			continue
		}
		prev, seen := latest[name]
		if !seen {
			order = append(order, name)
		}
		if !seen || art.CreatedAt.After(prev.CreatedAt) {
			latest[name] = art
		}
	}
	imported := make([]domain.Artifact, 0, len(order))
	have := map[string]bool{}
	for _, name := range order {
		art := latest[name]
		have[name] = true
		// Keep the key stable for this handoff and within run_artifacts.id's 64 characters.
		key := fmt.Sprintf("%q/%q/%d/%q/%q", parentID, node.ID, attempt, child.ID, name)
		sum := sha256.Sum256([]byte(key))
		art.ID = fmt.Sprintf("art-%x", sum[:20])
		art.RunID = parentID
		art.NodeID = node.ID
		art.Attempt = attempt
		art.CreatedAt = now
		imported = append(imported, art)
	}
	for name := range want {
		if !have[name] {
			return nil, fmt.Errorf(lang.Text("子 LOOP 没有交出产物 %q", "Child LOOP did not produce required artifact %q."), name)
		}
	}
	return imported, nil
}

const maxChildFailureErrorRunes = 400

func childFailureDetail(child domain.Run, lang locale.Language) string {
	var picked *domain.NodeRun
	var label string
	for _, n := range child.WorkflowSnapshot.Nodes {
		nr := child.Nodes[n.ID]
		if nr != nil && (nr.Status == "failed" || nr.Status == "timed_out") && strings.TrimSpace(nr.Error) != "" {
			picked = nr
			label = strings.TrimSpace(n.Name)
			if label == "" {
				label = n.ID
			}
			break
		}
	}
	if picked == nil {
		var bestID string
		for id, nr := range child.Nodes {
			if nr == nil || (nr.Status != "failed" && nr.Status != "timed_out") || strings.TrimSpace(nr.Error) == "" {
				continue
			}
			if bestID == "" || id < bestID {
				bestID = id
				picked = nr
				label = id
			}
		}
	}
	if picked == nil {
		return ""
	}
	msg := strings.Join(strings.Fields(picked.Error), " ")
	runes := []rune(msg)
	if len(runes) > maxChildFailureErrorRunes {
		msg = string(runes[:maxChildFailureErrorRunes]) + "..."
	}
	return fmt.Sprintf(lang.Text("节点「%s」失败：%s", "node %q failed: %s"), label, msg)
}
