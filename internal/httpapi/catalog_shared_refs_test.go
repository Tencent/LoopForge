package httpapi

import (
	"errors"
	"net/http"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestSharedAgentReferences(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	agents := []domain.AgentDefinition{
		{ID: "sar-shared", Name: "Shared", Version: 1, Shared: true, Rules: []string{"sar-rule-a", "sar-rule-b"}, Skills: []string{"sar-skill-a"}},
		{ID: "sar-private", Name: "Private", Version: 1, ProjectID: "sar-p", Rules: []string{"sar-rule-private"}, Skills: []string{"sar-skill-private"}},
	}
	for _, a := range agents {
		if err := s.PutAgent(a); err != nil {
			t.Fatal(err)
		}
	}
	h := &catalogHandlers{deps: &deps{repo: s}}
	cases := []struct {
		kind, id string
		want     bool
	}{
		{"rule", "sar-rule-a", true},
		{"rule", "sar-rule-b", true},
		{"skill", "sar-skill-a", true},
		{"rule", "sar-skill-a", false},
		{"skill", "sar-rule-a", false},
		{"rule", "sar-rule-private", false},
		{"skill", "sar-skill-private", false},
		{"rule", "sar-missing", false},
	}
	for _, c := range cases {
		if got := h.sharedAgentReferences(c.kind, c.id); got != c.want {
			t.Errorf("sharedAgentReferences(%q, %q) = %v, want %v", c.kind, c.id, got, c.want)
		}
	}
}

func TestSharedScheduleDirectReferenceUnshareAndRestoreGuards(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(f.s.PutProject(domain.Project{ID: "direct-refs", Name: "References", OwnerID: f.user.ID}))
	agent := domain.AgentDefinition{ID: "direct-agent", Name: "Agent", ProjectID: "direct-refs"}
	check(f.s.PutAgent(agent))
	agent.Shared = true
	check(f.s.PutAgent(agent))
	workflow := domain.WorkflowDefinition{ID: "direct-sop", Name: "LOOP", ProjectID: "direct-refs", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval"}}}
	check(f.s.PutWorkflow(workflow))
	workflow, _ = f.s.Workflow(workflow.ID)
	workflow.Shared = true
	check(f.s.PutWorkflow(workflow))
	skill := domain.SkillDefinition{ID: "direct-skill", Name: "Skill", ProjectID: "direct-refs", Shared: true}
	check(f.s.PutSkill(skill))
	job := domain.ScheduleJob{ID: "direct-job", Name: "Job", ProjectID: "direct-refs", SkipDispatch: true, AssistantPrompt: "inspect", References: []domain.AssistantReference{{Type: "agent", ID: agent.ID}, {Type: "skill", ID: skill.ID}, {Type: "sop", ID: workflow.ID}}}
	check(f.s.PutScheduleJob(job))
	version, err := f.s.PublishSharedSchedule(job.ID, job.ProjectID, domain.SharedScheduleVersion{Name: "Shared", Prompt: "inspect"}, 0)
	check(err)
	for _, tc := range []struct {
		path string
		body any
	}{
		{"/api/agents", domain.AgentDefinition{ID: agent.ID, Name: agent.Name, ProjectID: agent.ProjectID}},
		{"/api/skills", domain.SkillDefinition{ID: skill.ID, Name: skill.Name, ProjectID: skill.ProjectID}},
		{"/api/workflows", domain.WorkflowDefinition{ID: workflow.ID, Name: workflow.Name, ProjectID: workflow.ProjectID, SandboxProfileID: repo.TestNativeSandboxID}},
	} {
		if rec := cvBRequest(t, f, http.MethodPut, tc.path, tc.body, true); rec.Code != http.StatusConflict {
			t.Fatalf("unshare %s = %d: %s", tc.path, rec.Code, rec.Body.String())
		}
	}
	for _, tc := range []struct{ kind, id, path string }{
		{"agent", agent.ID, "/api/agents/" + agent.ID},
		{"workflow", workflow.ID, "/api/workflows/" + workflow.ID},
	} {
		revisions := f.s.Revisions(tc.kind, tc.id)
		if len(revisions) != 1 {
			t.Fatalf("expected one private revision for %s: %+v", tc.kind, revisions)
		}
		if rec := cvBRequest(t, f, http.MethodPost, tc.path+"/revisions/"+revisions[0].ID+"/restore", nil, true); rec.Code != http.StatusConflict {
			t.Fatalf("restore %s = %d: %s", tc.kind, rec.Code, rec.Body.String())
		}
	}
	check(f.s.ValidateSharedScheduleAssets(version))

	// Archiving a referenced LOOP is also blocked while the latest version still references it.
	archiveReq, _ := f.s.Workflow(workflow.ID)
	archiveReq.Status = "archived"
	if rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", archiveReq, true); rec.Code != http.StatusConflict {
		t.Fatalf("archive referenced workflow = %d: %s", rec.Code, rec.Body.String())
	}

	// Publishing a newer version without those references releases the lock so
	// the assets can be restored to private, archived, unshared, and deleted.
	job.References = nil
	check(f.s.PutScheduleJob(job))
	version2, err := f.s.PublishSharedSchedule(job.ID, job.ProjectID, domain.SharedScheduleVersion{Name: "Shared v2", Prompt: "inspect"}, 1)
	check(err)

	for _, tc := range []struct{ kind, id, path string }{
		{"agent", agent.ID, "/api/agents/" + agent.ID},
		{"workflow", workflow.ID, "/api/workflows/" + workflow.ID},
	} {
		revisions := f.s.Revisions(tc.kind, tc.id)
		if rec := cvBRequest(t, f, http.MethodPost, tc.path+"/revisions/"+revisions[len(revisions)-1].ID+"/restore", nil, true); rec.Code != http.StatusOK {
			t.Fatalf("restore %s after v2 = %d: %s", tc.kind, rec.Code, rec.Body.String())
		}
	}
	// Re-share agent and workflow to also verify direct PUT unshare, archive, and DELETE.
	agent, _ = f.s.Agent(agent.ID)
	agent.Shared = true
	check(f.s.PutAgent(agent))
	workflow, _ = f.s.Workflow(workflow.ID)
	workflow.Shared = true
	check(f.s.PutWorkflow(workflow))
	workflow, _ = f.s.Workflow(workflow.ID)
	workflow.Shared = false
	workflow.Status = "archived"

	for _, tc := range []struct {
		path string
		body any
	}{
		{"/api/agents", domain.AgentDefinition{ID: agent.ID, Name: agent.Name, ProjectID: agent.ProjectID}},
		{"/api/skills", domain.SkillDefinition{ID: skill.ID, Name: skill.Name, ProjectID: skill.ProjectID}},
		{"/api/workflows", workflow},
	} {
		if rec := cvBRequest(t, f, http.MethodPut, tc.path, tc.body, true); rec.Code != http.StatusOK {
			t.Fatalf("unshare %s after v2 = %d: %s", tc.path, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{
		"/api/agents/" + agent.ID,
		"/api/skills?id=" + skill.ID,
		"/api/workflows/" + workflow.ID,
	} {
		if rec := cvBRequest(t, f, http.MethodDelete, path, nil, true); rec.Code != http.StatusNoContent {
			t.Fatalf("delete %s after unshare = %d: %s", path, rec.Code, rec.Body.String())
		}
	}
	if err := f.s.ValidateSharedScheduleAssets(version); !errors.Is(err, repo.ErrSharedScheduleReferences) {
		t.Fatalf("expected v1 asset validation to fail after deletion, got %v", err)
	}
	check(f.s.ValidateSharedScheduleAssets(version2))
}

func TestSharedSchedulePinnedHistoricalVersionProtectsSkillUnshare(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(f.s.PutProject(domain.Project{ID: "pin-project", Name: "Pinned", OwnerID: f.user.ID}))
	skill := domain.SkillDefinition{ID: "pin-skill", Name: "Pinned Skill", ProjectID: "pin-project", Shared: true}
	check(f.s.PutSkill(skill))
	source := domain.ScheduleJob{
		ID: "pin-source", Name: "Source", ProjectID: "pin-project", SkipDispatch: true,
		AssistantPrompt: "inspect", References: []domain.AssistantReference{{Type: "skill", ID: skill.ID}},
	}
	check(f.s.PutScheduleJob(source))
	v1, err := f.s.PublishSharedSchedule(source.ID, source.ProjectID, domain.SharedScheduleVersion{Name: "Pinned v1", Prompt: "inspect"}, 0)
	check(err)
	source.References = nil
	check(f.s.PutScheduleJob(source))
	_, err = f.s.PublishSharedSchedule(source.ID, source.ProjectID, domain.SharedScheduleVersion{Name: "Latest v2", Prompt: "inspect"}, 1)
	check(err)

	// A subscriber deliberately stays on v1 after the publisher releases the
	// reference in v2. Removing the skill would break the pinned job on its
	// next run, even when the subscriber is currently disabled.
	subscriber := domain.ScheduleJob{
		ID: "pin-subscriber", Name: "Subscriber", ProjectID: "pin-project", SkipDispatch: true,
		SharedTaskID: v1.ID, SharedTaskVersion: v1.Version,
	}
	check(f.s.PutScheduleJob(subscriber))
	if rec := cvBRequest(t, f, http.MethodPut, "/api/skills", domain.SkillDefinition{
		ID: skill.ID, Name: skill.Name, ProjectID: skill.ProjectID,
	}, true); rec.Code != http.StatusConflict {
		t.Fatalf("pinned v1 skill unshare = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	// A LOOP run freezes the v1 version in its execution context. Deleting
	// or upgrading the schedule job must not invalidate a run mid-flight.
	activeRun := domain.Run{
		ID: "pin-active-run", Status: "running", Nodes: map[string]*domain.NodeRun{},
		ExecutionContext: domain.TelemetryContext{SharedScheduleID: v1.ID, SharedScheduleVersion: v1.Version},
	}
	check(f.s.PutRun(activeRun))
	check(f.s.DeleteScheduleJob(subscriber.ID))
	if rec := cvBRequest(t, f, http.MethodPut, "/api/skills", domain.SkillDefinition{
		ID: skill.ID, Name: skill.Name, ProjectID: skill.ProjectID,
	}, true); rec.Code != http.StatusConflict {
		t.Fatalf("in-flight v1 skill unshare = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	activeRun.Status = "succeeded"
	check(f.s.PutRun(activeRun))
	if rec := cvBRequest(t, f, http.MethodPut, "/api/skills", domain.SkillDefinition{
		ID: skill.ID, Name: skill.Name, ProjectID: skill.ProjectID,
	}, true); rec.Code != http.StatusOK {
		t.Fatalf("unshare after subscriber removed and run terminal = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

func TestSharedScheduleReferenceDBErrorReturns500(t *testing.T) {
	f := cvBNewHTTPFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(f.s.PutProject(domain.Project{ID: "err-refs", Name: "Errors", OwnerID: f.user.ID}))
	agent := domain.AgentDefinition{ID: "err-agent", Name: "Agent", ProjectID: "err-refs"}
	check(f.s.PutAgent(agent))
	agent.Shared = true
	check(f.s.PutAgent(agent))
	workflow := domain.WorkflowDefinition{ID: "err-sop", Name: "LOOP", ProjectID: "err-refs", SandboxProfileID: repo.TestNativeSandboxID, Nodes: []domain.WorkflowNode{{ID: "approval", Name: "Approval", Type: "approval"}}}
	check(f.s.PutWorkflow(workflow))
	workflow, _ = f.s.Workflow(workflow.ID)
	workflow.Shared = true
	check(f.s.PutWorkflow(workflow))
	skill := domain.SkillDefinition{ID: "err-skill", Name: "Skill", ProjectID: "err-refs", Shared: true}
	check(f.s.PutSkill(skill))

	check(f.s.DB.Exec("DROP TABLE shared_schedule_versions").Error)

	archiveWorkflow, _ := f.s.Workflow(workflow.ID)
	archiveWorkflow.Status = "archived"
	for _, tc := range []struct {
		name string
		path string
		body any
	}{
		{"unshare agent", "/api/agents", domain.AgentDefinition{ID: agent.ID, Name: agent.Name, ProjectID: agent.ProjectID}},
		{"unshare skill", "/api/skills", domain.SkillDefinition{ID: skill.ID, Name: skill.Name, ProjectID: skill.ProjectID}},
		{"unshare workflow", "/api/workflows", domain.WorkflowDefinition{ID: workflow.ID, Name: workflow.Name, ProjectID: workflow.ProjectID, SandboxProfileID: repo.TestNativeSandboxID}},
		{"archive workflow", "/api/workflows", archiveWorkflow},
	} {
		if rec := cvBRequest(t, f, http.MethodPut, tc.path, tc.body, true); rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s on db error = %d, want 500: %s", tc.name, rec.Code, rec.Body.String())
		}
	}
	for _, tc := range []struct{ kind, id, path string }{
		{"agent", agent.ID, "/api/agents/" + agent.ID},
		{"workflow", workflow.ID, "/api/workflows/" + workflow.ID},
	} {
		revisions := f.s.Revisions(tc.kind, tc.id)
		if len(revisions) != 1 {
			t.Fatalf("expected one private revision for %s: %+v", tc.kind, revisions)
		}
		if rec := cvBRequest(t, f, http.MethodPost, tc.path+"/revisions/"+revisions[0].ID+"/restore", nil, true); rec.Code != http.StatusInternalServerError {
			t.Fatalf("restore %s on db error = %d, want 500: %s", tc.kind, rec.Code, rec.Body.String())
		}
	}
}

func TestSharedScheduleReferences(t *testing.T) {
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutSkill(domain.SkillDefinition{ID: "ssr-skill", Name: "Shared skill", ProjectID: "ssr-project", Shared: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgent(domain.AgentDefinition{ID: "ssr-agent", Name: "Shared agent", ProjectID: "ssr-project", Shared: true}); err != nil {
		t.Fatal(err)
	}
	job := domain.ScheduleJob{ID: "ssr-job", Name: "Shared task", ProjectID: "ssr-project", SkipDispatch: true, AssistantPrompt: "inspect", References: []domain.AssistantReference{{Type: "skill", ID: "ssr-skill"}}}
	if err := s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishSharedSchedule(job.ID, job.ProjectID, domain.SharedScheduleVersion{Name: "Shared", Prompt: "inspect"}, 0); err != nil {
		t.Fatal(err)
	}
	job.References = nil
	if err := s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishSharedSchedule(job.ID, job.ProjectID, domain.SharedScheduleVersion{Name: "Updated", Prompt: "inspect"}, 1); err != nil {
		t.Fatal(err)
	}
	job.ID = "ssr-agent-job"
	job.References = []domain.AssistantReference{{Type: "agent", ID: "ssr-agent"}}
	if err := s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishSharedSchedule(job.ID, job.ProjectID, domain.SharedScheduleVersion{Name: "Agent", Prompt: "inspect"}, 0); err != nil {
		t.Fatal(err)
	}
	h := &catalogHandlers{deps: &deps{repo: s}}
	if ref, err := h.sharedScheduleReferences("skill", "ssr-skill"); err != nil || ref {
		t.Fatalf("historical shared schedule reference should not lock asset: ref=%v err=%v", ref, err)
	}
	if ref, err := h.sharedScheduleReferences("agent", "ssr-agent"); err != nil || !ref {
		t.Fatalf("latest shared schedule reference was not detected: ref=%v err=%v", ref, err)
	}
	for _, tc := range []struct{ kind, id string }{{"rule", "ssr-skill"}, {"skill", "missing"}} {
		if ref, err := h.sharedScheduleReferences(tc.kind, tc.id); err != nil || ref {
			t.Fatalf("unrelated shared schedule reference (%s, %s): ref=%v err=%v", tc.kind, tc.id, ref, err)
		}
	}
	if err := s.DB.Exec("DROP TABLE shared_schedule_versions").Error; err != nil {
		t.Fatal(err)
	}
	if ref, err := h.sharedScheduleReferences("agent", "ssr-agent"); err == nil || ref {
		t.Fatalf("expected db error to be propagated, got ref=%v err=%v", ref, err)
	}
}
