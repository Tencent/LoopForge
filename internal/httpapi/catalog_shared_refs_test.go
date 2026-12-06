package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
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

	// Both active and stopped subscriptions keep their pinned history usable.
	subscription := domain.ScheduleJob{ID: "direct-subscription", Name: "Subscription", ProjectID: job.ProjectID, SkipDispatch: true, SharedTaskID: version.ID, SharedTaskVersion: version.Version}
	for _, enabled := range []bool{true, false} {
		subscription.Enabled = enabled
		check(f.s.PutScheduleJob(subscription))
		for _, tc := range []struct {
			path string
			body any
		}{
			{"/api/agents", domain.AgentDefinition{ID: agent.ID, Name: agent.Name, ProjectID: agent.ProjectID}},
			{"/api/skills", domain.SkillDefinition{ID: skill.ID, Name: skill.Name, ProjectID: skill.ProjectID}},
			{"/api/workflows", domain.WorkflowDefinition{ID: workflow.ID, Name: workflow.Name, ProjectID: workflow.ProjectID, SandboxProfileID: repo.TestNativeSandboxID}},
		} {
			rec := cvBRequest(t, f, http.MethodPut, tc.path, tc.body, true)
			var response struct {
				Error      string                              `json:"error"`
				References []repo.SharedScheduleAssetReference `json:"references"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusConflict || !strings.Contains(response.Error, "「Shared」v1") || len(response.References) != 1 || response.References[0].SharedTaskID != version.ID || response.References[0].Version != 1 {
				t.Fatalf("unshare %s with enabled=%v subscription = %d: %s", tc.path, enabled, rec.Code, rec.Body.String())
			}
		}
		for _, tc := range []struct{ kind, id, path string }{
			{"agent", agent.ID, "/api/agents/" + agent.ID},
			{"workflow", workflow.ID, "/api/workflows/" + workflow.ID},
		} {
			revisions := f.s.Revisions(tc.kind, tc.id)
			rec := cvBRequest(t, f, http.MethodPost, tc.path+"/revisions/"+revisions[len(revisions)-1].ID+"/restore", nil, true)
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "「Shared」v1") {
				t.Fatalf("restore %s with subscription = %d: %s", tc.kind, rec.Code, rec.Body.String())
			}
		}
		rec := cvBRequest(t, f, http.MethodPut, "/api/workflows", archiveReq, true)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "「Shared」v1") {
			t.Fatalf("archive with subscription = %d: %s", rec.Code, rec.Body.String())
		}
		rec = cvBRequest(t, f, http.MethodDelete, "/api/workflows/"+workflow.ID, nil, true)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "「Shared」v1") {
			t.Fatalf("delete with subscription = %d: %s", rec.Code, rec.Body.String())
		}
	}
	// Updating the last subscription to the latest version releases v1.
	subscription.SharedTaskVersion = version2.Version
	check(f.s.PutScheduleJob(subscription))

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
	first, err := s.PublishSharedSchedule(job.ID, job.ProjectID, domain.SharedScheduleVersion{Name: "Shared", Prompt: "inspect"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	job.References = nil
	if err := s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishSharedSchedule(job.ID, job.ProjectID, domain.SharedScheduleVersion{Name: "Updated", Prompt: "inspect"}, 1); err != nil {
		t.Fatal(err)
	}
	if references, err := s.SharedScheduleAssetReferences("skill", "ssr-skill"); err != nil || len(references) != 0 {
		t.Fatalf("unsubscribed history reference = %+v, err=%v", references, err)
	}
	job.ID = "ssr-subscription"
	job.SharedTaskID = first.ID
	job.SharedTaskVersion = first.Version
	if err := s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	job.ID = "ssr-subscription-copy"
	if err := s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	job.ID = "ssr-agent-job"
	job.SharedTaskID = ""
	job.SharedTaskVersion = 0
	job.References = []domain.AssistantReference{{Type: "agent", ID: "ssr-agent"}}
	if err := s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishSharedSchedule(job.ID, job.ProjectID, domain.SharedScheduleVersion{Name: "Agent", Prompt: "inspect"}, 0); err != nil {
		t.Fatal(err)
	}
	references, err := s.SharedScheduleAssetReferences("skill", "ssr-skill")
	if err != nil {
		t.Fatal(err)
	}
	if len(references) != 1 || references[0].Version != 1 {
		t.Fatalf("shared schedule reference = %+v, want v1 subscription", references)
	}
	if references, err := s.SharedScheduleAssetReferences("rule", "ssr-skill"); err != nil || len(references) != 0 {
		t.Fatalf("unrelated rule reference = %+v, err=%v", references, err)
	}
	if references, err := s.SharedScheduleAssetReferences("skill", "missing"); err != nil || len(references) != 0 {
		t.Fatalf("missing skill reference = %+v, err=%v", references, err)
	}
	if references, err := s.SharedScheduleAssetReferences("agent", "ssr-agent"); err != nil || len(references) != 1 || references[0].Version != 1 {
		t.Fatalf("shared agent reference = %+v, err=%v", references, err)
	}
	for _, subscriptionID := range []string{"ssr-subscription", "ssr-subscription-copy"} {
		if err := s.DeleteScheduleJob(subscriptionID); err != nil {
			t.Fatal(err)
		}
		want := 0
		if subscriptionID == "ssr-subscription" {
			want = 1
		}
		if references, err := s.SharedScheduleAssetReferences("skill", "ssr-skill"); err != nil || len(references) != want {
			t.Fatalf("after deleting %s: references=%+v err=%v, want %d", subscriptionID, references, err, want)
		}
	}
	if err := s.DB.Exec("DROP TABLE shared_schedule_versions").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.SharedScheduleAssetReferences("agent", "ssr-agent"); err == nil {
		t.Fatal("expected db error to be propagated")
	}
}
