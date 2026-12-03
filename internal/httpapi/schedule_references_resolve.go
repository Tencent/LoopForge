package httpapi

import (
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

type scheduleSharedVersionKey struct {
	id      string
	version int
}

type scheduleCachedIssue struct {
	item domain.Issue
	ok   bool
}

type scheduleCachedRun struct {
	item domain.Run
	ok   bool
}

// scheduleReferenceResolver batch-loads catalog metadata once per HTTP request
// and resolves each schedule reference independently so one missing asset never
// degrades sibling chips to raw IDs, and subscribed shared schedules always
// show current asset names.
type scheduleReferenceResolver struct {
	repo           *repo.Store
	projectsLoaded bool
	projects       map[string]domain.Project
	agentsLoaded   bool
	agents         map[string]domain.AgentDefinition
	skillsLoaded   bool
	skills         map[string]domain.SkillDefinition
	workflowsLoad  bool
	workflows      map[string]domain.WorkflowDefinition
	reposLoaded    bool
	repos          map[string]domain.Repository
	issues         map[string]scheduleCachedIssue
	runs           map[string]scheduleCachedRun
	sharedVersions map[scheduleSharedVersionKey]*domain.SharedScheduleVersion
}

func newScheduleReferenceResolver(store *repo.Store) *scheduleReferenceResolver {
	return &scheduleReferenceResolver{repo: store}
}

func (r *scheduleReferenceResolver) projectName(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || r.repo == nil {
		return ""
	}
	if !r.projectsLoaded {
		r.projectsLoaded = true
		items := r.repo.Projects()
		r.projects = make(map[string]domain.Project, len(items))
		for _, p := range items {
			r.projects[p.ID] = p
		}
	}
	return r.projects[id].Name
}

func (r *scheduleReferenceResolver) agent(id string) (domain.AgentDefinition, bool) {
	if r.repo == nil {
		return domain.AgentDefinition{}, false
	}
	if !r.agentsLoaded {
		r.agentsLoaded = true
		items := r.repo.Agents()
		r.agents = make(map[string]domain.AgentDefinition, len(items))
		for _, item := range items {
			r.agents[item.ID] = item
		}
	}
	v, ok := r.agents[id]
	return v, ok
}

func (r *scheduleReferenceResolver) skill(id string) (domain.SkillDefinition, bool) {
	if r.repo == nil {
		return domain.SkillDefinition{}, false
	}
	if !r.skillsLoaded {
		r.skillsLoaded = true
		items := r.repo.Skills()
		r.skills = make(map[string]domain.SkillDefinition, len(items))
		for _, item := range items {
			r.skills[item.ID] = item
		}
	}
	v, ok := r.skills[id]
	return v, ok
}

func (r *scheduleReferenceResolver) workflow(id string) (domain.WorkflowDefinition, bool) {
	if r.repo == nil {
		return domain.WorkflowDefinition{}, false
	}
	if !r.workflowsLoad {
		r.workflowsLoad = true
		items := r.repo.Workflows()
		r.workflows = make(map[string]domain.WorkflowDefinition, len(items))
		for _, item := range items {
			// CatalogRepo.Workflow gives generic templates precedence over stored rows.
			if _, exists := r.workflows[item.ID]; !exists || item.Generic {
				r.workflows[item.ID] = item
			}
		}
	}
	v, ok := r.workflows[id]
	return v, ok
}

func (r *scheduleReferenceResolver) repository(id string) (domain.Repository, bool) {
	if r.repo == nil {
		return domain.Repository{}, false
	}
	if !r.reposLoaded {
		r.reposLoaded = true
		items := r.repo.Repositories()
		r.repos = make(map[string]domain.Repository, len(items))
		for _, item := range items {
			r.repos[item.ID] = item
		}
	}
	v, ok := r.repos[id]
	return v, ok
}

func (r *scheduleReferenceResolver) issue(id string) (domain.Issue, bool) {
	if r.repo == nil {
		return domain.Issue{}, false
	}
	if r.issues == nil {
		r.issues = map[string]scheduleCachedIssue{}
	}
	if cached, ok := r.issues[id]; ok {
		return cached.item, cached.ok
	}
	v, ok := r.repo.Issue(id)
	r.issues[id] = scheduleCachedIssue{item: v, ok: ok}
	return v, ok
}

func (r *scheduleReferenceResolver) run(id string) (domain.Run, bool) {
	if r.repo == nil {
		return domain.Run{}, false
	}
	if r.runs == nil {
		r.runs = map[string]scheduleCachedRun{}
	}
	if cached, ok := r.runs[id]; ok {
		return cached.item, cached.ok
	}
	v, ok := r.repo.RunState(id)
	r.runs[id] = scheduleCachedRun{item: v, ok: ok}
	return v, ok
}

func (r *scheduleReferenceResolver) sharedVersion(id string, version int) (domain.SharedScheduleVersion, bool) {
	if r.repo == nil || id == "" || version < 1 {
		return domain.SharedScheduleVersion{}, false
	}
	if r.sharedVersions == nil {
		r.sharedVersions = map[scheduleSharedVersionKey]*domain.SharedScheduleVersion{}
	}
	key := scheduleSharedVersionKey{id: id, version: version}
	if cached, seen := r.sharedVersions[key]; seen {
		if cached == nil {
			return domain.SharedScheduleVersion{}, false
		}
		return *cached, true
	}
	v, err := r.repo.SharedScheduleVersion(id, version)
	if err != nil {
		r.sharedVersions[key] = nil
		return domain.SharedScheduleVersion{}, false
	}
	copyVal := v
	r.sharedVersions[key] = &copyVal
	return v, true
}

// resolveJobReferences resolves each reference of a standalone schedule job
// independently against the current catalog/project state. Missing or
// inaccessible references are flagged with Missing=true without discarding
// resolved metadata for sibling references.
func (r *scheduleReferenceResolver) resolveJobReferences(projectID string, refs []domain.AssistantReference) []domain.AssistantReference {
	if len(refs) == 0 {
		return nil
	}
	allowed := func(owner string, shared bool) bool { return projectID != "" && (owner == projectID || shared) }
	out := make([]domain.AssistantReference, 0, len(refs))
	for _, raw := range refs {
		ref := domain.AssistantReference{
			Type:        strings.TrimSpace(raw.Type),
			ID:          strings.TrimSpace(raw.ID),
			Name:        raw.Name,
			ProjectID:   raw.ProjectID,
			ProjectName: raw.ProjectName,
			Element:     raw.Element,
		}
		ownerProject := projectID
		found := false
		switch ref.Type {
		case "issue":
			if v, ok := r.issue(ref.ID); ok && projectID != "" && v.ProjectID == projectID {
				ref.Name = v.Title
				ownerProject = v.ProjectID
				found = true
			}
		case "run":
			if v, ok := r.run(ref.ID); ok && projectID != "" && v.ExecutionContext.ProjectID == projectID {
				ref.Name = v.WorkflowSnapshot.Name + " · " + v.ID
				ownerProject = v.ExecutionContext.ProjectID
				found = true
			}
		case "repository":
			if v, ok := r.repository(ref.ID); ok && projectID != "" && v.ProjectID == projectID {
				ref.Name = v.Name
				ownerProject = v.ProjectID
				found = true
			}
		case "agent":
			if v, ok := r.agent(ref.ID); ok && allowed(v.ProjectID, v.Shared) {
				ref.Name = v.Name
				if v.Shared {
					ownerProject = v.ProjectID
				}
				found = true
			}
		case "skill":
			if v, ok := r.skill(ref.ID); ok && allowed(v.ProjectID, v.Shared) {
				ref.Name = v.Name
				if v.Shared {
					ownerProject = v.ProjectID
				}
				found = true
			}
		case "sop":
			if v, ok := r.workflow(ref.ID); ok && ((v.Generic && projectID != "") || allowed(v.ProjectID, v.Shared)) {
				ref.Name = v.Name
				if (v.Shared || v.Generic) && v.ProjectID != "" {
					ownerProject = v.ProjectID
				}
				found = true
			}
		}
		if found {
			ref.ProjectID = ownerProject
			ref.ProjectName = r.projectName(ownerProject)
			ref.Missing = false
		} else {
			ref.Missing = true
		}
		out = append(out, ref)
	}
	return out
}

// resolveSharedVersionReferences refreshes a shared schedule version's direct
// references against the live catalog so renamed assets display current names
// and deleted/unshared/re-owned assets are marked Missing=true.
func (r *scheduleReferenceResolver) resolveSharedVersionReferences(v domain.SharedScheduleVersion) []domain.AssistantReference {
	if len(v.References) == 0 {
		return nil
	}
	pinnedOwner := make(map[string]string, len(v.Assets))
	hasPinned := len(v.Assets) > 0
	for _, a := range v.Assets {
		pinnedOwner[a.Type+"\x00"+a.ID] = a.ProjectID
	}
	out := make([]domain.AssistantReference, 0, len(v.References))
	for _, raw := range v.References {
		ref := domain.AssistantReference{
			Type:        strings.TrimSpace(raw.Type),
			ID:          strings.TrimSpace(raw.ID),
			Name:        raw.Name,
			ProjectID:   raw.ProjectID,
			ProjectName: raw.ProjectName,
			Element:     raw.Element,
		}
		var liveName, liveProject string
		var liveShared, found bool
		switch ref.Type {
		case "agent":
			if item, ok := r.agent(ref.ID); ok {
				liveName, liveProject, liveShared, found = item.Name, item.ProjectID, item.Shared, true
			}
		case "skill":
			if item, ok := r.skill(ref.ID); ok {
				liveName, liveProject, liveShared, found = item.Name, item.ProjectID, item.Shared, true
			}
		case "sop":
			if item, ok := r.workflow(ref.ID); ok {
				liveName, liveProject, liveShared, found = item.Name, item.ProjectID, item.Shared || item.Generic, true
			}
		}
		ownerOK := true
		if hasPinned {
			expected, pinned := pinnedOwner[ref.Type+"\x00"+ref.ID]
			ownerOK = pinned && expected == liveProject
		}
		if found && liveShared && ownerOK {
			ref.Name = liveName
			ref.ProjectID = liveProject
			ref.ProjectName = r.projectName(liveProject)
			ref.Missing = false
		} else {
			ref.Missing = true
		}
		out = append(out, ref)
	}
	return out
}
