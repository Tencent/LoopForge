package repo

import (
	"strings"

	"agentflow/internal/domain"
)

// sandboxReferenceMatch reports whether a stored sandbox reference points at
// the requested asset id, matching case-insensitively against both the raw id
// and the canonical stored id (catalog keys use a case-insensitive collation
// on MySQL).
func sandboxReferenceMatch(ref, id, canonicalID string) bool {
	return strings.EqualFold(strings.TrimSpace(ref), id) || strings.EqualFold(strings.TrimSpace(ref), canonicalID)
}

// SandboxReferences collects every workflow, enabled schedule job and
// repository that uses the sandbox (D7). Only enabled jobs count as actual
// dependencies; disabling or unbinding one releases the block. Conversation
// hand-picks and soft preferences are not scanned and never block.
func (r *CatalogRepo) SandboxReferences(id string) (domain.SandboxReferences, error) {
	id = strings.TrimSpace(id)
	canonicalID := id
	if profile, ok := r.Sandbox(id); ok && strings.TrimSpace(profile.ID) != "" {
		canonicalID = strings.TrimSpace(profile.ID)
	}
	out := domain.SandboxReferences{}
	for _, workflow := range r.Workflows() {
		if workflow.AutoSelectSandbox {
			continue
		}
		if sandboxReferenceMatch(workflow.SandboxProfileID, id, canonicalID) {
			out.Loops = append(out.Loops, domain.SandboxLoopReference{ID: workflow.ID, Name: workflow.Name, Shared: workflow.Shared})
		}
	}
	jobs, err := r.enabledScheduleJobDependencies(id, canonicalID)
	if err != nil {
		return out, err
	}
	out.ScheduleJobs = jobs
	for _, repository := range r.Repositories() {
		if sandboxReferenceMatch(repository.PreferredSandboxID, id, canonicalID) {
			out.Repositories = append(out.Repositories, domain.SandboxRepositoryReference{ID: repository.ID, Name: repository.Name})
		}
	}
	return out, nil
}

// enabledScheduleJobDependencies resolves the enabled schedule jobs that
// depend on the sandbox through their LOOP: trigger jobs via WorkflowID and
// shared tasks via the published version's sop references.
func (r *CatalogRepo) enabledScheduleJobDependencies(id, canonicalID string) ([]domain.SandboxScheduleJobReference, error) {
	loopBound := func(workflowID string) (bool, error) {
		workflow, ok := r.Workflow(strings.TrimSpace(workflowID))
		if !ok || workflow.AutoSelectSandbox {
			return false, nil
		}
		return sandboxReferenceMatch(workflow.SandboxProfileID, id, canonicalID), nil
	}
	var out []domain.SandboxScheduleJobReference
	for _, job := range r.ScheduleJobs() {
		if !job.Enabled {
			continue
		}
		switch {
		case job.WorkflowID != "" && !job.UseIssueWorkflow:
			bound, err := loopBound(job.WorkflowID)
			if err != nil {
				return nil, err
			}
			if bound {
				out = append(out, domain.SandboxScheduleJobReference{ID: job.ID, Name: job.Name, Kind: "trigger"})
			}
		case job.SharedTaskID != "":
			// The subscriber pins a version; a job saved before pinning reads
			// the latest published one.
			version := job.SharedTaskVersion
			published, err := r.SharedScheduleVersion(job.SharedTaskID, version)
			if err != nil {
				if version != 0 {
					continue // the pinned version vanished; the dependency is gone
				}
				tasks, err := r.SharedScheduleTasks()
				if err != nil {
					return nil, err
				}
				found := false
				for _, task := range tasks {
					if task.ID == job.SharedTaskID {
						published, found = task, true
						break
					}
				}
				if !found {
					continue
				}
			}
			depends := false
			for _, ref := range published.References {
				if strings.TrimSpace(ref.Type) != "sop" {
					continue
				}
				bound, err := loopBound(ref.ID)
				if err != nil {
					return nil, err
				}
				if bound {
					depends = true
					break
				}
			}
			if depends {
				out = append(out, domain.SandboxScheduleJobReference{ID: job.ID, Name: job.Name, Kind: "shared"})
			}
		}
	}
	return out, nil
}
