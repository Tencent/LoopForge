package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/runtime"
)

func putMemoryTestSkills(t *testing.T, h *assistantHandlers) {
	t.Helper()
	if err := h.repo.PutProject(domain.Project{ID: "elsewhere", Name: "Elsewhere", OwnerID: 999999}); err != nil {
		t.Fatal(err)
	}
	for _, skill := range []domain.SkillDefinition{
		{ID: "workbench-deploy", Name: "Deploy", ProjectID: "workbench"},
		{ID: "elsewhere-review", Name: "Review", ProjectID: "elsewhere", Shared: true},
		{ID: "elsewhere-secret", Name: "Secret", ProjectID: "elsewhere"},
	} {
		if err := h.repo.PutSkill(skill); err != nil {
			t.Fatal(err)
		}
	}
}

func savePreferences(t *testing.T, h *assistantHandlers, user domain.User, body string) (int, domain.AssistantPreferences) {
	t.Helper()
	c, rec := workbenchContext(user, "PUT", "/api/assistant/preferences", bytes.NewBufferString(body))
	h.preferences(c)
	var out domain.AssistantPreferences
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

// Main Bot can be bound to skills the user can see; settings saved by an
// older client keep the bound skills and memory.
func TestAssistantPreferencesBindSkillsAndMemory(t *testing.T) {
	h, user := workbenchFixture(t)
	putMemoryTestSkills(t, h)
	if code, _ := savePreferences(t, h, user, `{"skills":["elsewhere-secret"]}`); code != 400 {
		t.Fatalf("another project's private skill was bound: %d", code)
	}
	if code, _ := savePreferences(t, h, user, `{"skills":["missing"]}`); code != 400 {
		t.Fatalf("an unknown skill was bound: %d", code)
	}
	if code, _ := savePreferences(t, h, user, `{"memory":"`+strings.Repeat("记", domain.AssistantPreferencesMemoryMax+1)+`"}`); code != 400 {
		t.Fatalf("oversized memory accepted: %d", code)
	}
	code, saved := savePreferences(t, h, user, `{"skills":["workbench-deploy"," elsewhere-review ","workbench-deploy"],"memoryEnabled":true,"memory":"  用 Go  "}`)
	if code != 200 || !slices.Equal(saved.Skills, []string{"workbench-deploy", "elsewhere-review"}) || !saved.MemoryEnabled || saved.Memory != "用 Go" {
		t.Fatalf("save: %d %+v", code, saved)
	}
	code, saved = savePreferences(t, h, user, `{"proactiveRoles":true,"instructions":"先给结论"}`)
	if code != 200 || len(saved.Skills) != 2 || !saved.MemoryEnabled || saved.Memory != "用 Go" || !saved.ProactiveRoles {
		t.Fatalf("an older client dropped skills or memory: %d %+v", code, saved)
	}
	code, saved = savePreferences(t, h, user, `{"skills":[],"memoryEnabled":false}`)
	if code != 200 || len(saved.Skills) != 0 || saved.MemoryEnabled || saved.Memory != "用 Go" {
		t.Fatalf("unbinding: %d %+v", code, saved)
	}
}

// Bound skills join every turn where they are visible and memory joins only
// when it is on.
func TestBoundSkillsAndMemoryJoinTheTurn(t *testing.T) {
	h, user := workbenchFixture(t)
	putMemoryTestSkills(t, h)
	if _, err := h.repo.PutAssistantPreferences(user.ID, domain.AssistantPreferences{Skills: []string{"workbench-deploy", "elsewhere-review", "gone"}, Memory: "用户偏好 Go"}); err != nil {
		t.Fatal(err)
	}
	build := func(projectID string) assistantRequest {
		t.Helper()
		req := assistantRequest{ProjectID: projectID, language: locale.Chinese, Messages: []assistantMessage{{Role: "user", Content: "hi"}}}
		c, _ := workbenchContext(user, "POST", "/", bytes.NewBuffer(nil))
		if err := h.prepareWorkbenchContext(c, &req, user); err != nil {
			t.Fatal(err)
		}
		return req
	}
	skillIDs := func(req assistantRequest) []string {
		var ids []string
		for _, skill := range req.skills {
			ids = append(ids, skill.ID)
		}
		return ids
	}
	req := build("workbench")
	if !slices.Equal(skillIDs(req), []string{"workbench-deploy", "elsewhere-review"}) {
		t.Fatalf("bound skills not staged: %v", skillIDs(req))
	}
	if !strings.Contains(req.contextText, "## 你绑定的技能") || !strings.Contains(req.contextText, "skill="+runtime.SkillName("workbench-deploy")) {
		t.Fatalf("bound skills not named:\n%s", req.contextText)
	}
	if strings.Contains(req.contextText, "## 你的记忆") || strings.Contains(req.contextText, "用户偏好 Go") {
		t.Fatal("memory joined the turn while it is off")
	}
	personal := build("")
	if !slices.Equal(skillIDs(personal), []string{"elsewhere-review"}) {
		t.Fatalf("a project skill left its project: %v", skillIDs(personal))
	}
	prefs := h.repo.AssistantPreferences(user.ID)
	prefs.MemoryEnabled = true
	if _, err := h.repo.PutAssistantPreferences(user.ID, prefs); err != nil {
		t.Fatal(err)
	}
	req = build("workbench")
	if !strings.Contains(req.contextText, "## 你的记忆") || !strings.Contains(req.contextText, "用户偏好 Go") || !strings.Contains(req.contextText, assistantMemoryTool) {
		t.Fatalf("memory missing from the turn:\n%s", req.contextText)
	}
	if text := assistantMemoryContext(domain.AssistantPreferences{MemoryEnabled: true}, locale.English); !strings.Contains(text, "Nothing is remembered yet") {
		t.Fatalf("empty memory: %s", text)
	}
}

// Only Main Bot, and only with memory on, gets the tool that rewrites memory.
func TestMemoryToolSavesOnlyWhenEnabled(t *testing.T) {
	h, user := workbenchFixture(t)
	gateway := &agentToolGateway{deps: h.deps}
	session := &AgentToolSession{Mode: AgentToolAssistant, UserID: user.ID}
	hasTool := func(runtimeMode string) bool {
		// The catalog is fixed for a turn, so each check starts a new one.
		turn := &AgentToolSession{Mode: AgentToolAssistant, UserID: user.ID, RuntimeMode: runtimeMode}
		return slices.ContainsFunc(gateway.buildCatalog(context.Background(), turn), func(tool agentToolDescriptor) bool { return tool.Name == assistantMemoryTool })
	}
	if hasTool("") || hasTool(domain.AssistantModeWorkspace) {
		t.Fatal("memory tool offered while memory is off")
	}
	res, err := gateway.saveMemory(session, json.RawMessage(`{"memory":"x"}`))
	if err != nil || res["isError"] != true {
		t.Fatalf("saved while memory is off: %v %v", res, err)
	}
	if _, err := h.repo.PutAssistantPreferences(user.ID, domain.AssistantPreferences{MemoryEnabled: true, Instructions: "keep"}); err != nil {
		t.Fatal(err)
	}
	if !hasTool("") || !hasTool(domain.AssistantModeWorkspace) {
		t.Fatal("memory tool missing while memory is on")
	}
	designer := &AgentToolSession{Mode: AgentToolAssistant, UserID: user.ID, Surface: assistantSurfaceSOPDesigner}
	if gateway.memoryToolOffered(designer) || gateway.memoryToolOffered(&AgentToolSession{Mode: AgentToolClarify, UserID: user.ID}) {
		t.Fatal("memory tool offered outside Main Bot")
	}
	if res, _ := gateway.saveMemory(session, json.RawMessage(`{"memory":"`+strings.Repeat("记", domain.AssistantPreferencesMemoryMax+1)+`"}`)); res["isError"] != true {
		t.Fatal("oversized memory saved")
	}
	if res, _ := gateway.saveMemory(session, json.RawMessage(`{}`)); res["isError"] != true {
		t.Fatal("missing memory accepted")
	}
	if res, err := gateway.saveMemory(session, json.RawMessage(`{"memory":" 提交信息用英文 "}`)); err != nil || res["isError"] == true {
		t.Fatalf("save memory: %v %v", res, err)
	}
	prefs := h.repo.AssistantPreferences(user.ID)
	if prefs.Memory != "提交信息用英文" || prefs.Instructions != "keep" || !prefs.MemoryEnabled {
		t.Fatalf("memory save touched other settings: %+v", prefs)
	}
	if !slices.Contains(subagentBlockedTools, "mcp__agentflow_session__"+assistantMemoryTool) {
		t.Fatal("subagents can rewrite Main Bot's memory")
	}
}
