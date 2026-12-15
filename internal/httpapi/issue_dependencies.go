package httpapi

import (
	"context"
	"log"
	"strings"
	"time"

	"agentflow/internal/domain"
)

const (
	issueDependencyDispatchInterval = 30 * time.Second
	// issueDependencyTriggerOrigin marks LOOPs the platform started because
	// every prerequisite of the requirement completed.
	issueDependencyTriggerOrigin = "dependency"
)

// applyIssueRelationEdit keeps the stored parent, prerequisites and automatic
// start on an edit that omits them, and applies explicit values.
func applyIssueRelationEdit(v *domain.Issue, req issueWriteRequest, existing domain.Issue, found bool) {
	switch {
	case req.ParentID != nil:
		v.ParentID = *req.ParentID
	case found:
		v.ParentID = existing.ParentID
	}
	switch {
	case req.DependsOn != nil:
		v.DependsOn = *req.DependsOn
	case found:
		v.DependsOn = existing.DependsOn
	}
	switch {
	case req.AutoDispatch != nil:
		v.AutoDispatch = *req.AutoDispatch
	case found:
		v.AutoDispatch = existing.AutoDispatch
	}
	domain.NormalizeIssueRelations(v)
}

// startDependencyDispatcher schedules a requirement breakdown: every sweep
// starts the LOOP of requirements that opted into AutoDispatch and whose
// prerequisites have all completed, however they completed (MR merged,
// marked done by hand, closed). Task reservation keeps each start unique
// across instances.
func (h *issuesHandlers) startDependencyDispatcher(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(issueDependencyDispatchInterval)
		defer ticker.Stop()
		reported := map[string]string{}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				h.dispatchReadyDependents(reported)
			}
		}
	}()
}

// dispatchReadyDependents starts every requirement whose prerequisites are
// met and returns the started tasks. reported holds the last failure per
// requirement so a start that keeps failing is recorded once, not every sweep.
func (h issuesHandlers) dispatchReadyDependents(reported map[string]string) []domain.Task {
	byProject := map[string][]domain.Issue{}
	for _, issue := range h.repo.Issues() {
		byProject[issue.ProjectID] = append(byProject[issue.ProjectID], issue)
	}
	var started []domain.Task
	for _, issues := range byProject {
		for _, issue := range issues {
			if !autoDispatchReady(issue, issues) || h.repo.IssueHasTask(issue.ID) {
				continue
			}
			task, err := dispatchIssue(h.deps, dispatchRequest{IssueID: issue.ID, runnerTriggerUserID: issue.AutoDispatchUserID, TriggerOrigin: issueDependencyTriggerOrigin})
			if err != nil {
				if h.startedElsewhere(issue.ID) || reported[issue.ID] == err.Error() {
					continue
				}
				reported[issue.ID] = err.Error()
				log.Printf("issue %s: automatic start after prerequisites failed: %v", issue.ID, err)
				h.recordDependencyOperation(issue.ID, "自动触发 LOOP 失败："+err.Error())
				continue
			}
			delete(reported, issue.ID)
			h.recordDependencyOperation(issue.ID, "前置需求全部完成，自动触发 LOOP")
			started = append(started, task)
		}
	}
	return started
}

// autoDispatchReady reports whether issue opted into an automatic start,
// declares at least one prerequisite and none of them is still unfinished.
// A cancelled child left the parent's scope, so it is not something the
// parent waited for: a parent whose children were all cancelled has nothing
// delivered to integrate.
func autoDispatchReady(issue domain.Issue, projectIssues []domain.Issue) bool {
	if !issue.AutoDispatch || issue.Completed() || issue.Status == "cancelled" || issue.WithoutSOP() || issue.ExecutionBlockedReason() != "" {
		return false
	}
	declared := len(issue.DependsOn) > 0
	for _, other := range projectIssues {
		if !declared && strings.TrimSpace(other.ParentID) == issue.ID && other.ID != issue.ID && other.Status != "cancelled" {
			declared = true
		}
	}
	return declared && len(domain.UnmetIssuePrerequisites(issue, projectIssues)) == 0
}

// startedElsewhere reports whether a failed start lost the reservation to
// another instance. A start whose run never began leaves a failed task and a
// blocked requirement, and that failure must still be recorded.
func (h issuesHandlers) startedElsewhere(issueID string) bool {
	current, ok := h.repo.Issue(issueID)
	if !ok || current.LatestTaskID == "" {
		return false
	}
	task, ok := h.repo.Task(current.LatestTaskID)
	return ok && task.Status != "failed"
}

func (h issuesHandlers) recordDependencyOperation(issueID, detail string) {
	if _, err := h.repo.PatchIssue(issueID, func(current *domain.Issue) error {
		current.AppendOperation(domain.IssueOperation{Actor: "LoopForge", Action: "dispatch", Detail: detail})
		return nil
	}); err != nil {
		log.Printf("issue %s: record automatic start: %v", issueID, err)
	}
}
