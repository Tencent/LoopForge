package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestPublishSharedSchedulePreviewListsTransitiveAutoSharesAndBlockers(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := New(s, engine.New(s, runtime.NewManager(t.TempDir())), nil, "", "")

	if err := s.PutProject(domain.Project{ID: "proj-pub", Name: "Publish Project"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRule(domain.RuleDefinition{ID: "rule-priv", Name: "私有规则", ProjectID: "proj-pub"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSkill(domain.SkillDefinition{ID: "skill-from-role", Name: "角色绑定技能", ProjectID: "proj-pub"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSkill(domain.SkillDefinition{ID: "skill-already", Name: "已共享技能", ProjectID: "proj-pub", Shared: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgent(domain.AgentDefinition{
		ID: "role-priv", Name: "私有角色", ProjectID: "proj-pub",
		Rules: []string{"rule-priv"}, Skills: []string{"skill-from-role"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutSandbox(domain.SandboxProfile{ID: "sb-priv", Name: "私有沙箱", Driver: "native", ProjectID: "proj-pub", Shared: false}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutWorkflow(domain.WorkflowDefinition{
		ID: "wf-auto", Name: "自动沙箱流程", ProjectID: "proj-pub", AutoSelectSandbox: true,
		Nodes: []domain.WorkflowNode{{ID: "n1", Type: "agent", AgentID: "role-priv"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutWorkflow(domain.WorkflowDefinition{
		ID: "wf-priv-sb", Name: "私有沙箱流程", ProjectID: "proj-pub", SandboxProfileID: "sb-priv",
		Nodes: []domain.WorkflowNode{{ID: "n1", Type: "agent", AgentID: "role-priv"}},
	}); err != nil {
		t.Fatal(err)
	}

	// Case 1: Transitive private SOP -> private role -> private rule + private skill; read-only (must NOT mutate Shared).
	jobAuto := domain.ScheduleJob{
		ID: "job-pub-auto", ProjectID: "proj-pub", Name: "自动共享预检", SkipDispatch: true,
		AssistantPrompt: "巡检", IntervalSec: 3600,
		References: []domain.AssistantReference{
			{Type: "sop", ID: "wf-auto"},
			{Type: "skill", ID: "skill-already"},
		},
	}
	if err := s.PutScheduleJob(jobAuto); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/schedule-jobs/job-pub-auto/publish-preview", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET publish-preview = %d %s", w.Code, w.Body.String())
	}
	var preview domain.SharedSchedulePublishPreview
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if !preview.CanPublish || len(preview.Blockers) != 0 {
		t.Fatalf("expected canPublish=true with 0 blockers, got %+v", preview)
	}
	autoKeys := map[string]string{}
	for _, a := range preview.AutoShared {
		autoKeys[a.Type+"/"+a.ID] = a.Via
	}
	for _, want := range []string{"sop/wf-auto", "agent/role-priv", "rule/rule-priv", "skill/skill-from-role"} {
		if _, ok := autoKeys[want]; !ok {
			t.Fatalf("expected %s in autoShared, got %+v", want, preview.AutoShared)
		}
	}
	if len(preview.AlreadyShared) != 1 || preview.AlreadyShared[0].ID != "skill-already" {
		t.Fatalf("expected skill-already in alreadyShared, got %+v", preview.AlreadyShared)
	}
	// Verify preview is strictly read-only: private assets remain unshared.
	if ag, _ := s.Agent("role-priv"); ag.Shared {
		t.Fatal("publish-preview must not mutate agent Shared state")
	}
	if r, _ := s.Rule("rule-priv"); r.Shared {
		t.Fatal("publish-preview must not mutate rule Shared state")
	}

	// Case 2: Unshared sandbox + unsupported issue reference reported upfront as blockers.
	jobBlocked := domain.ScheduleJob{
		ID: "job-pub-blocked", ProjectID: "proj-pub", Name: "阻塞预检", SkipDispatch: true,
		AssistantPrompt: "巡检", IntervalSec: 3600,
		References: []domain.AssistantReference{
			{Type: "sop", ID: "wf-priv-sb"},
			{Type: "issue", ID: "iss-1"},
		},
	}
	if err := s.PutScheduleJob(jobBlocked); err != nil {
		t.Fatal(err)
	}
	wb := httptest.NewRecorder()
	h.ServeHTTP(wb, httptest.NewRequest(http.MethodGet, "/api/schedule-jobs/job-pub-blocked/publish-preview", nil))
	if wb.Code != http.StatusOK {
		t.Fatalf("GET blocked publish-preview = %d %s", wb.Code, wb.Body.String())
	}
	var blocked domain.SharedSchedulePublishPreview
	if err := json.Unmarshal(wb.Body.Bytes(), &blocked); err != nil {
		t.Fatal(err)
	}
	if blocked.CanPublish || len(blocked.Blockers) != 2 {
		t.Fatalf("expected canPublish=false with 2 blockers, got %+v", blocked)
	}
	var sawSandbox, sawIssue bool
	for _, b := range blocked.Blockers {
		if b.Type == "sandbox" && strings.Contains(b.Message, "私有沙箱") {
			sawSandbox = true
		}
		if b.Type == "issue" && strings.Contains(b.Message, "不支持") {
			sawIssue = true
		}
	}
	if !sawSandbox || !sawIssue {
		t.Fatalf("expected sandbox and unsupported issue blockers, got %+v", blocked.Blockers)
	}
}

// The preview serializes the pinned asset manifest so a client can echo it in
// the publish payload. A publish echoing a different manifest (a client that
// reconstructs the list from the visible auto-shared entries) is refused before
// anything is shared; a publish echoing the manifest its preflight pinned
// succeeds. Without the echo the comparison never ran for API clients at all.
func TestPublishEchoesThePinnedAssetManifest(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	s, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	h := New(s, engine.New(s, runtime.NewManager(t.TempDir())), nil, "", "")
	if err := s.PutProject(domain.Project{ID: "proj-echo", Name: "Echo"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRule(domain.RuleDefinition{ID: "rule-echo", Name: "Rule", ProjectID: "proj-echo"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutAgent(domain.AgentDefinition{ID: "role-echo", Name: "Role", ProjectID: "proj-echo", Rules: []string{"rule-echo"}}); err != nil {
		t.Fatal(err)
	}
	job := domain.ScheduleJob{ID: "job-echo", ProjectID: "proj-echo", Name: "Echo task", SkipDispatch: true, AssistantPrompt: "inspect", IntervalSec: 3600,
		References: []domain.AssistantReference{{Type: "agent", ID: "role-echo"}}}
	if err := s.PutScheduleJob(job); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/schedule-jobs/job-echo/publish-preview", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET publish-preview = %d %s", w.Code, w.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["pinnedAssets"]; !ok {
		t.Fatalf("preview response missing pinnedAssets: %s", w.Body.String())
	}
	var preview domain.SharedSchedulePublishPreview
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	if !preview.CanPublish || len(preview.PinnedAssets) == 0 {
		t.Fatalf("preview = %+v", preview)
	}
	manifestKey := func(a domain.SharedScheduleAsset) string { return a.Type + "/" + a.ID + "/" + a.ProjectID }
	pinned := map[string]bool{}
	for _, asset := range preview.PinnedAssets {
		pinned[manifestKey(asset)] = true
	}
	if !pinned["agent/role-echo/proj-echo"] || !pinned["rule/rule-echo/proj-echo"] {
		t.Fatalf("pinned manifest missing the role or its rule: %+v", preview.PinnedAssets)
	}
	publish := func(assets any) *httptest.ResponseRecorder {
		body, err := json.Marshal(map[string]any{"baseVersion": 0, "name": "Shared", "prompt": "inspect", "assets": assets})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/schedule-jobs/job-echo/publish", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		return out
	}
	// Echoing only the visible direct reference (no dependency, wrong shape)
	// is refused before anything is shared.
	refused := publish([]map[string]string{{"type": "agent", "id": "role-echo"}})
	if refused.Code != 400 || !strings.Contains(refused.Body.String(), "引用的资产在预检之后发生了变化") {
		t.Fatalf("mismatched echo publish = %d %s", refused.Code, refused.Body.String())
	}
	if role, _ := s.Agent("role-echo"); role.Shared {
		t.Fatal("refused publish shared the role")
	}
	if rule, _ := s.Rule("rule-echo"); rule.Shared {
		t.Fatal("refused publish shared the rule")
	}
	// A dependency added after the preview is refused even when the publish
	// echoes the manifest that preview pinned: the replayed preflight pins
	// more than the user saw, so the late rule is never shared unseen.
	if err := s.PutRule(domain.RuleDefinition{ID: "rule-late", Name: "Late rule", ProjectID: "proj-echo"}); err != nil {
		t.Fatal(err)
	}
	role, _ := s.Agent("role-echo")
	role.Rules = append(role.Rules, "rule-late")
	if err := s.PutAgent(role); err != nil {
		t.Fatal(err)
	}
	stale := publish(preview.PinnedAssets)
	if stale.Code != 400 || !strings.Contains(stale.Body.String(), "引用的资产在预检之后发生了变化") {
		t.Fatalf("stale echo publish = %d %s", stale.Code, stale.Body.String())
	}
	if rule, _ := s.Rule("rule-late"); rule.Shared {
		t.Fatal("publish with a stale echo shared the late rule")
	}
	if role, _ := s.Agent("role-echo"); role.Shared {
		t.Fatal("publish with a stale echo shared the role")
	}
	// A fresh preview carries the late rule in its pinned manifest; echoing
	// that manifest publishes with every dependency announced.
	fresh := httptest.NewRecorder()
	h.ServeHTTP(fresh, httptest.NewRequest(http.MethodGet, "/api/schedule-jobs/job-echo/publish-preview", nil))
	var reloaded domain.SharedSchedulePublishPreview
	if err := json.Unmarshal(fresh.Body.Bytes(), &reloaded); err != nil || !reloaded.CanPublish {
		t.Fatalf("fresh preview = %+v err = %v", reloaded, err)
	}
	latePinned := false
	for _, asset := range reloaded.PinnedAssets {
		if asset.Type == "rule" && asset.ID == "rule-late" {
			latePinned = true
		}
	}
	if !latePinned {
		t.Fatalf("fresh preview missing the late rule: %+v", reloaded.PinnedAssets)
	}
	accepted := publish(reloaded.PinnedAssets)
	if accepted.Code != 201 {
		t.Fatalf("echoing publish = %d %s", accepted.Code, accepted.Body.String())
	}
	var published domain.SharedScheduleVersion
	if err := json.Unmarshal(accepted.Body.Bytes(), &published); err != nil {
		t.Fatal(err)
	}
	if published.Version != 1 || !published.HasAsset("agent", "role-echo") {
		t.Fatalf("published version = %+v", published)
	}
	// The pinned manifest's dependency (the role's rule) was shared as a
	// side effect, exactly as the echoed preflight announced.
	if role, _ := s.Agent("role-echo"); !role.Shared {
		t.Fatal("accepted publish did not share the role")
	}
	if rule, _ := s.Rule("rule-echo"); !rule.Shared {
		t.Fatal("accepted publish did not share the role's rule")
	}
	if rule, _ := s.Rule("rule-late"); !rule.Shared {
		t.Fatal("accepted publish did not share the late rule its fresh preflight announced")
	}
}
