package httpapi

import (
	"bytes"
	"context"
	"log"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

const personalSandboxForbiddenMessage = "个人对话不支持手动指定沙箱，请使用 AI 助手中的沙箱偏好设置。"

func msbSessionSandbox(t *testing.T, s interface {
	AssistantSession(int64, string) (domain.AssistantSession, bool)
}, userID int64, id string) domain.AssistantSession {
	t.Helper()
	got, ok := s.AssistantSession(userID, id)
	if !ok {
		t.Fatalf("session %s missing", id)
	}
	return got
}

func sessionPayloadWithSandbox(s domain.AssistantSession, sbID string) string {
	s.SandboxProfileID = sbID
	raw, _ := json.Marshal(s)
	return string(raw)
}

func TestConversationMicrosandboxSelectionAndLockHTTP(t *testing.T) {
	fx := newSelFixture(t)
	f := fx.f

	// Inject an invalid microsandbox profile (no Dockerfile) directly past PutSandbox.
	bad := domain.SandboxProfile{
		ID: "sel-msb-no-recipe", Name: "Bad Recipe", ProjectID: selProj1, Driver: domain.SandboxDriverMicrosandbox,
		Environment: map[string]string{"API_TOKEN": "SECRET_TOKEN_VALUE_999"},
	}
	raw, _ := json.Marshal(bad)
	if err := f.s.DB.Table("sandboxes").Create(map[string]any{"id": bad.ID, "name": bad.Name, "payload": string(raw)}).Error; err != nil {
		t.Fatal(err)
	}

	// AC-02: new project conversation saves and echoes microsandbox via PUT session + GET.
	newID := "msb-new-proj-chat"
	rec := selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+newID, map[string]any{
		"id": newID, "projectId": selProj1, "sandboxProfileId": fx.msbA.ID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("create project session with microsandbox: %d %s", rec.Code, rec.Body.String())
	}
	rec = selReq(t, f, fx.owner, http.MethodGet, "/api/assistant/sessions/"+newID, nil)
	var got struct {
		SandboxProfileID string `json:"sandboxProfileId"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.SandboxProfileID != fx.msbA.ID {
		t.Fatalf("GET echo after create: code=%d body=%s", rec.Code, rec.Body.String())
	}
	if stored := msbSessionSandbox(t, f.s, fx.owner.ID, newID); stored.SandboxProfileID != fx.msbA.ID {
		t.Fatalf("stored sandboxProfileId = %q", stored.SandboxProfileID)
	}

	// AC-03 / AC-04 / R7.3: existing normal project conversation switches to shared microsandbox then back to auto.
	rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+newID+"/sandbox", map[string]any{"sandboxProfileId": fx.sharedMSB.ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("select shared microsandbox: %d %s", rec.Code, rec.Body.String())
	}
	if got := msbSessionSandbox(t, f.s, fx.owner.ID, newID).SandboxProfileID; got != fx.sharedMSB.ID {
		t.Fatalf("after shared switch sandboxProfileId = %q", got)
	}
	rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+newID+"/sandbox", map[string]any{"sandboxProfileId": fx.msbB.ID})
	if rec.Code != http.StatusOK || msbSessionSandbox(t, f.s, fx.owner.ID, newID).SandboxProfileID != fx.msbB.ID {
		t.Fatalf("switch to second microsandbox failed: %d", rec.Code)
	}
	rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+newID+"/sandbox", map[string]any{"sandboxProfileId": ""})
	if rec.Code != http.StatusOK || msbSessionSandbox(t, f.s, fx.owner.ID, newID).SandboxProfileID != "" {
		t.Fatalf("restore auto choice failed: %d", rec.Code)
	}
	// Restore a known binding for rejection tests.
	if rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+newID+"/sandbox", map[string]any{"sandboxProfileId": fx.docker.ID}); rec.Code != http.StatusOK {
		t.Fatalf("seed docker binding: %d", rec.Code)
	}

	// AC-05: private foreign, nonexistent and invalid microsandbox rejected, original binding kept, no detail leak.
	var serverLogs bytes.Buffer
	prevLogWriter := log.Writer()
	log.SetOutput(&serverLogs)
	defer log.SetOutput(prevLogWriter)
	for _, target := range []string{fx.foreignPriv.ID, "nonexistent-msb-id", bad.ID} {
		rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+newID+"/sandbox", map[string]any{"sandboxProfileId": target})
		if rec.Code >= 200 && rec.Code < 300 {
			t.Fatalf("invalid sandbox %s accepted: %d", target, rec.Code)
		}
		if strings.Contains(rec.Body.String(), foreignPrivSBName) || strings.Contains(rec.Body.String(), fx.foreignPriv.ID) || strings.Contains(rec.Body.String(), "SECRET_TOKEN_VALUE_999") {
			t.Fatalf("error leaked private/sensitive data for %s: %s", target, rec.Body.String())
		}
		if got := msbSessionSandbox(t, f.s, fx.owner.ID, newID); got.SandboxProfileID != fx.docker.ID {
			t.Fatalf("rejected choice mutated binding: %+v", got)
		}
	}

	if strings.Contains(serverLogs.String(), "SECRET_TOKEN_VALUE_999") || strings.Contains(serverLogs.String(), foreignPrivSBName) {
		t.Fatal("server logs leaked secret env value or private asset name")
	}
	// R6.4: workbench workspace open / gateway bind rejects invalid IDs without creating runs or changing binding.
	h, u, _ := chatSandboxFixture(t)
	for _, p := range []domain.SandboxProfile{
		{ID: "wb-msb", Name: "WB Micro", ProjectID: "workbench", Driver: domain.SandboxDriverMicrosandbox, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}},
		{ID: "wb-msb-other-priv", Name: "Other Secret MSB", ProjectID: "other", Driver: domain.SandboxDriverMicrosandbox, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}},
		{ID: "wb-msb-bad", Name: "WB Bad Micro", ProjectID: "workbench", Driver: domain.SandboxDriverMicrosandbox},
	} {
		raw, _ := json.Marshal(p)
		if err := h.repo.DB.Table("sandboxes").Create(map[string]any{"id": p.ID, "name": p.Name, "payload": string(raw)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := h.repo.PutAssistantSession(u.ID, domain.AssistantSession{ID: "wb-msb-chat", ProjectID: "workbench", SandboxProfileID: "wb-msb"}); err != nil {
		t.Fatal(err)
	}
	sess := &AgentToolSession{Mode: AgentToolAssistant, ProjectID: "workbench", UserID: u.ID, User: u, ChatSessionID: "wb-msb-chat", ChatOwnerID: u.ID}
	gw := agentToolGateway{deps: h.deps}
	firstBound, err := gw.bindConversationWorkspace(context.Background(), sess, workspaceOpenChoice{SandboxID: "wb-msb"})
	if err != nil {
		t.Fatalf("valid microsandbox workspace open failed: %v", err)
	}
	againBound, err := gw.bindConversationWorkspace(context.Background(), sess, workspaceOpenChoice{SandboxID: "wb-msb"})
	if err != nil || !againBound.Reused || againBound.Run.ID != firstBound.Run.ID {
		t.Fatalf("microsandbox workspace not reused on repeat open: %+v %v", againBound, err)
	}
	runsBefore := len(h.repo.Runs())
	for _, target := range []string{"wb-msb-other-priv", "wb-msb-missing", "wb-msb-bad"} {
		_, err := gw.bindConversationWorkspace(context.Background(), sess, workspaceOpenChoice{SandboxID: target})
		if err == nil {
			t.Fatalf("bindConversationWorkspace accepted invalid %s", target)
		}
		if strings.Contains(err.Error(), "Other Secret MSB") {
			t.Fatal("private name leaked")
		}
		// End-to-end workbench_workspace_open tool argument entry point (R6.4).
		if _, toolErr := gw.openConversationWorkspace(context.Background(), sess, map[string]any{"sandboxProfileId": target}); toolErr == nil {
			t.Fatalf("workbench_workspace_open accepted invalid %s", target)
		}
		after, _ := h.repo.AssistantSession(u.ID, "wb-msb-chat")
		if after.WorkspaceRunID != firstBound.Run.ID {
			t.Fatalf("failed workspace open changed session workspace binding: got %q want %q", after.WorkspaceRunID, firstBound.Run.ID)
		}
	}
	if len(h.repo.Runs()) != runsBefore {
		t.Fatal("rejected workspace open created runs")
	}
	// Personal session Agent choices keep shared microsandbox and are not filtered by nativeAvailable on runner.
	sharedMSB := domain.SandboxProfile{ID: "wb-shared-msb", Name: "Shared MSB", ProjectID: "other", Shared: true, Driver: domain.SandboxDriverMicrosandbox, Dockerfile: &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}}
	if err := h.repo.PutSandbox(sharedMSB); err != nil {
		t.Fatal(err)
	}
	if err := h.repo.PutRunner(domain.Runner{ID: "no-native-runner", OS: "linux", NativeSandboxAvailable: false}); err != nil {
		t.Fatal(err)
	}
	psess := &AgentToolSession{Mode: AgentToolAssistant, UserID: u.ID, User: u, ExecutionRunnerID: "no-native-runner"}
	choices, _ := gw.conversationSandboxChoices(psess)
	foundShared := false
	for _, p := range choices {
		if p.ID == "wb-shared-msb" {
			foundShared = conversationSandboxKind(p) == domain.SandboxDriverMicrosandbox
		}
	}
	if !foundShared {
		t.Fatal("shared microsandbox filtered out or folded in conversationSandboxChoices")
	}
	guide := workspaceSandboxGuide([]domain.SandboxProfile{sharedMSB}, "wb-shared-msb")
	if !strings.Contains(guide, "倾向 Microsandbox 沙箱") {
		t.Fatalf("microsandbox preference guide = %s", guide)
	}

	// AC-12: task session, non-member read-only and running generation refuse switching; binding unchanged.
	taskChat := domain.AssistantSession{ID: "msb-task-chat", ProjectID: selProj1, RunID: "task-run-1", SandboxProfileID: fx.docker.ID}
	if err := f.s.PutAssistantSession(fx.owner.ID, taskChat); err != nil {
		t.Fatal(err)
	}
	rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+taskChat.ID+"/sandbox", map[string]any{"sandboxProfileId": fx.msbA.ID})
	if rec.Code != http.StatusForbidden || msbSessionSandbox(t, f.s, fx.owner.ID, taskChat.ID).SandboxProfileID != fx.docker.ID {
		t.Fatalf("task conversation switch not forbidden or changed binding: %d", rec.Code)
	}

	sharedChat := domain.AssistantSession{ID: "msb-shared-chat", ProjectID: selProj1, Shared: true, SandboxProfileID: fx.docker.ID}
	if err := f.s.PutAssistantSession(fx.owner.ID, sharedChat); err != nil {
		t.Fatal(err)
	}
	if stored, ok := f.s.AssistantSession(fx.owner.ID, sharedChat.ID); ok && stored.Shared {
		rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+sharedChat.ID+"/sandbox", map[string]any{"sandboxProfileId": fx.msbA.ID})
		if rec.Code != http.StatusForbidden || msbSessionSandbox(t, f.s, fx.owner.ID, sharedChat.ID).SandboxProfileID != fx.docker.ID {
			t.Fatalf("shared read-only conversation switch not forbidden: %d", rec.Code)
		}
	}

	// Non-project member is refused by conversationScope.
	otherProjSession := domain.AssistantSession{ID: "msb-owner-only-chat", ProjectID: selProj1, UserID: fx.owner.ID, SandboxProfileID: fx.docker.ID}
	if err := f.s.PutAssistantSession(fx.owner.ID, otherProjSession); err != nil {
		t.Fatal(err)
	}
	rec = selReq(t, f, fx.nonMember, http.MethodPut, "/api/assistant/sessions/"+otherProjSession.ID+"/sandbox", map[string]any{"sandboxProfileId": fx.msbA.ID})
	if rec.Code != http.StatusForbidden || msbSessionSandbox(t, f.s, fx.owner.ID, otherProjSession.ID).SandboxProfileID != fx.docker.ID {
		t.Fatalf("non-member switch not forbidden: %d", rec.Code)
	}

	genChat := domain.AssistantSession{ID: "msb-gen-chat", ProjectID: selProj1, SandboxProfileID: fx.docker.ID}
	if err := f.s.PutAssistantSession(fx.owner.ID, genChat); err != nil {
		t.Fatal(err)
	}
	if err := f.s.BeginAssistantGeneration(domain.AssistantGeneration{ID: "msb-gen", SessionID: genChat.ID, UserID: fx.owner.ID, Status: "running", StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+genChat.ID+"/sandbox", map[string]any{"sandboxProfileId": fx.msbA.ID})
	if rec.Code != http.StatusConflict || msbSessionSandbox(t, f.s, fx.owner.ID, genChat.ID).SandboxProfileID != fx.docker.ID {
		t.Fatalf("generation-running switch not conflicted or changed binding: %d", rec.Code)
	}
}

func TestPersonalConversationNewSandboxValidationHTTP(t *testing.T) {
	fx := newSelFixture(t)
	f := fx.f

	targets := map[string]string{
		"microsandbox": fx.msbA.ID,
		"docker":       fx.docker.ID,
		"native":       fx.native.ID,
		"shared":       fx.sharedMSB.ID,
		"nonexistent":  "no-such-sandbox-12345",
	}
	idx := 0
	for name, id := range targets {
		idx++
		sessionID := "personal-forbidden-" + name
		rec := selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+sessionID, map[string]any{
			"id": sessionID, "projectId": "", "sandboxProfileId": id,
		})
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s: expected 403, got %d body=%s", name, rec.Code, rec.Body.String())
		}
		_, msg := selDecodeError(t, rec)
		if msg != personalSandboxForbiddenMessage {
			t.Fatalf("%s: error message = %q, want %q", name, msg, personalSandboxForbiddenMessage)
		}
		if _, ok := f.s.AssistantSession(fx.owner.ID, sessionID); ok {
			t.Fatalf("%s: forbidden personal session was persisted", name)
		}
		rec = selReq(t, f, fx.owner, http.MethodGet, "/api/assistant/sessions/"+sessionID, nil)
		if rec.Code == http.StatusOK {
			t.Fatalf("%s: GET returned created forbidden session", name)
		}
	}

	// Omitted or empty sandboxProfileId creates normally.
	for _, body := range []map[string]any{
		{"id": "personal-omitted", "projectId": ""},
		{"id": "personal-empty", "projectId": "", "sandboxProfileId": ""},
	} {
		id := body["id"].(string)
		rec := selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/"+id, body)
		if rec.Code != http.StatusOK {
			t.Fatalf("normal personal creation %s failed: %d %s", id, rec.Code, rec.Body.String())
		}
		if s, ok := f.s.AssistantSession(fx.owner.ID, id); !ok || s.SandboxProfileID != "" {
			t.Fatalf("normal personal session wrong sandbox: %+v ok=%v", s, ok)
		}
	}

	// Existing personal conversation keeps edit restrictions: /sandbox 403, generic PUT keeps stored value.
	if err := f.s.PutAssistantSession(fx.owner.ID, domain.AssistantSession{ID: "personal-with-shared", SandboxProfileID: fx.sharedMSB.ID}); err != nil {
		t.Fatal(err)
	}
	rec := selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/personal-with-shared/sandbox", map[string]any{"sandboxProfileId": fx.msbA.ID})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("existing personal /sandbox not forbidden: %d", rec.Code)
	}
	rec = selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/sessions/personal-with-shared", map[string]any{
		"id": "personal-with-shared", "projectId": "", "sandboxProfileId": fx.msbA.ID,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("existing personal generic PUT status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := msbSessionSandbox(t, f.s, fx.owner.ID, "personal-with-shared").SandboxProfileID; got != fx.sharedMSB.ID {
		t.Fatalf("generic PUT changed existing personal sandbox: %q", got)
	}
}

func TestAssistantMicrosandboxPreferencesHTTP(t *testing.T) {
	fx := newSelFixture(t)
	f := fx.f

	prefDriver := func(user domain.User, method string, body any) (int, string) {
		t.Helper()
		rec := selReq(t, f, user, method, "/api/assistant/preferences", body)
		var out struct {
			WorkspaceDriver string `json:"workspaceDriver"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out.WorkspaceDriver
	}

	for _, value := range []string{"microsandbox", "docker", "native", ""} {
		code, got := prefDriver(fx.owner, http.MethodPut, map[string]any{"workspaceDriver": value})
		if code != http.StatusOK || got != value {
			t.Fatalf("PUT workspaceDriver=%q: code=%d got=%q", value, code, got)
		}
		code, got = prefDriver(fx.owner, http.MethodGet, nil)
		if code != http.StatusOK || got != value {
			t.Fatalf("GET workspaceDriver after PUT %q: code=%d got=%q", value, code, got)
		}
	}

	// Set back to microsandbox; invalid values return 400 without overwriting.
	if code, _ := prefDriver(fx.owner, http.MethodPut, map[string]any{"workspaceDriver": "microsandbox"}); code != 200 {
		t.Fatalf("save microsandbox preference failed: %d", code)
	}
	for _, bad := range []string{"seatbelt", "bwrap", "invalid", "local"} {
		rec := selReq(t, f, fx.owner, http.MethodPut, "/api/assistant/preferences", map[string]any{"workspaceDriver": bad})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid preference %q accepted: %d", bad, rec.Code)
		}
		if _, msg := selDecodeError(t, rec); !strings.Contains(msg, "microsandbox") {
			t.Fatalf("invalid preference error message does not mention microsandbox: %q", msg)
		}
		if _, got := prefDriver(fx.owner, http.MethodGet, nil); got != "microsandbox" {
			t.Fatalf("invalid preference %q overwrote stored value: %q", bad, got)
		}
	}

	// Omitted or null workspaceDriver keeps saved value (old client compatibility).
	for _, body := range []map[string]any{{}, {"workspaceDriver": nil}, {"instructions": "keep my preference"}} {
		code, got := prefDriver(fx.owner, http.MethodPut, body)
		if code != http.StatusOK || got != "microsandbox" {
			t.Fatalf("omitted/null workspaceDriver body %v: code=%d got=%q", body, code, got)
		}
	}

	// AC-09: per-user isolation.
	if code, got := prefDriver(fx.otherOwner, http.MethodPut, map[string]any{"workspaceDriver": "native"}); code != 200 || got != "native" {
		t.Fatalf("user B preference save failed: %d %q", code, got)
	}
	if _, got := prefDriver(fx.owner, http.MethodGet, nil); got != "microsandbox" {
		t.Fatalf("user B changed user A preference: %q", got)
	}
	if _, got := prefDriver(fx.otherOwner, http.MethodGet, nil); got != "native" {
		t.Fatalf("user B preference not retained: %q", got)
	}
}

// R5.4 / NFR-002: 快照中的敏感配置仅对有权限者可见，无权用户读取被拒绝且响应不含敏感值。
func TestMicrosandboxSnapshotAccessProtectedHTTP(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	fx := newSelFixture(t)
	f := fx.f
	secretEnv := "SNAPSHOT_SECRET_ENV_7788"
	msb := domain.SandboxProfile{
		ID: "sel-msb-secret", Name: "Secret MSB", ProjectID: selProj1, Driver: domain.SandboxDriverMicrosandbox,
		Dockerfile:  &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n", Files: map[string]string{"run.sh": "SECRET_FILE_CONTENT_7788"}},
		Environment: map[string]string{"SECRET": secretEnv},
	}
	if err := f.s.PutSandbox(msb); err != nil {
		t.Fatal(err)
	}
	ws, err := f.e.StartConversationWorkspace("secret workspace", domain.TelemetryContext{ProjectID: selProj1}, msb.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Outsider (not a member of selProj1) cannot read run or workspace endpoints.
	for _, suffix := range []string{"", "/workspace/tree", "/logs"} {
		rec := selReq(t, f, fx.nonMember, http.MethodGet, "/api/runs/"+ws.ID+suffix, nil)
		if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), secretEnv) || strings.Contains(rec.Body.String(), "SECRET_FILE_CONTENT_7788") {
			t.Fatalf("non-member leaked snapshot config at %s: code=%d body=%s", suffix, rec.Code, rec.Body.String())
		}
	}
	// Project member/owner can read frozen microsandbox snapshot.
	rec := selReq(t, f, fx.owner, http.MethodGet, "/api/runs/"+ws.ID, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"driver":"microsandbox"`) {
		t.Fatalf("project owner cannot read frozen microsandbox run: code=%d", rec.Code)
	}
}
