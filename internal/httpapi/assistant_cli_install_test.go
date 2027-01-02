package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

func TestCLIInstallStatusLocalizesFailedJob(t *testing.T) {
	resetCLIInstallJobs(t)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", t.TempDir())
	const original = "安装 Pi 失败：安装脚本下载失败（HTTP 503）"
	cliInstallJobs["pi"] = &cliInstallJob{state: cliInstallResponse{
		Engine: "pi", Status: "failed", Error: original,
	}}
	h := &assistantHandlers{deps: &deps{}}
	for _, tc := range []struct {
		lang locale.Language
		want string
	}{
		{locale.English, "Could not install Pi: Could not download the installation script (HTTP 503)"},
		{locale.Chinese, original},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/assistant/cli-install?engine=pi", nil)
		req.Header.Set("X-LoopForge-Language", string(tc.lang))
		req = req.WithContext(context.WithValue(req.Context(), requestUserContextKey{}, &auth.User{ID: 1}))
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = req
		h.cliInstallStatus(c)
		var got cliInstallResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || got.Status != "failed" || got.Error != tc.want {
			t.Fatalf("language %s: %d %s (%v)", tc.lang, rec.Code, rec.Body, err)
		}
	}
}

func TestMissingCLIErrorOffersInstall(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", "")
	t.Setenv("AGENTFLOW_OPENCODE_BIN", "")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", t.TempDir())

	_, err := resolveAssistantEngineBin("opencode")
	if hostHas("opencode") {
		t.Log("host already has opencode; checking the error text directly")
		err = assistantCLIMissingError{engine: "opencode", binary: "opencode"}
	}
	if !errors.Is(err, errAssistantCLIMissing) || err.Error() != "OpenCode（opencode）没有安装在当前服务器上。安装后即可在对话里使用。" {
		t.Fatalf("opencode: %v", err)
	}
	_, err = resolveCodeBuddyBin()
	if hostHas("codebuddy") {
		err = assistantCLIMissingError{engine: "codebuddy", binary: "codebuddy"}
	}
	if !errors.Is(err, errAssistantCLIMissing) || err.Error() != "CodeBuddy（codebuddy）没有安装在当前服务器上。安装后即可在对话里使用。" {
		t.Fatalf("codebuddy: %v", err)
	}
}

func hostHas(binary string) bool {
	for _, dir := range []string{"/usr/local/bin", "/usr/bin", "/opt/homebrew/bin"} {
		if fileExecutable(filepath.Join(dir, binary)) {
			return true
		}
	}
	return false
}

// withoutGlobalCLIs hides the global install locations from
// resolveAssistantEngineBin for one test, so a CLI preinstalled on the host
// (the platform image ships dsh in /usr/local/bin) does not look installed.
func withoutGlobalCLIs(t *testing.T) {
	t.Helper()
	saved := assistantCLIGlobalDirs
	assistantCLIGlobalDirs = nil
	t.Cleanup(func() { assistantCLIGlobalDirs = saved })
}

func TestInstallCLIRequiresLoginAndAllowlist(t *testing.T) {
	h := &assistantHandlers{deps: &deps{}}
	rec := postCLIInstall(t, h, nil, `{"engine":"opencode"}`)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "请先登录") {
		t.Fatalf("guest: %d %s", rec.Code, rec.Body.String())
	}
	user := domainUserToAuth(domain.User{ID: 1, LoginName: "lab"})
	rec = postCLIInstall(t, h, user, `{"engine":"not-a-cli"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "不能从对话里安装") {
		t.Fatalf("unknown: %d %s", rec.Code, rec.Body.String())
	}
	if assistantInstallEngine("claude") != "claude-code" {
		t.Fatal("claude alias")
	}
}

func TestZCodeCLIStatusCanBeCheckedButNotInstalled(t *testing.T) {
	withoutGlobalCLIs(t)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_ZCODE_BIN", "")
	h := &assistantHandlers{deps: &deps{}}
	user := domainUserToAuth(domain.User{ID: 1, LoginName: "lab"})

	rec := getCLIInstall(t, h, user, "zcode")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"missing"`) {
		t.Fatalf("missing ZCode: %d %s", rec.Code, rec.Body.String())
	}
	bin := filepath.Join(t.TempDir(), "zcode")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_ZCODE_BIN", bin)
	rec = getCLIInstall(t, h, user, "zcode")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"installed"`) {
		t.Fatalf("installed ZCode: %d %s", rec.Code, rec.Body.String())
	}
	rec = postCLIInstall(t, h, user, `{"engine":"zcode"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("automatic ZCode install unexpectedly enabled: %d %s", rec.Code, rec.Body.String())
	}
}

func TestInstallCLIPutsOpenCodeOnTheConversationPath(t *testing.T) {
	if hostHas("opencode") {
		t.Skip("host opencode would hide the on-demand installation")
	}
	root := t.TempDir()
	log := filepath.Join(t.TempDir(), "npm.log")
	npm := t.TempDir()
	if err := os.WriteFile(filepath.Join(npm, "npm"), []byte(genericInstallNPM), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", npm+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_OPENCODE_BIN", "")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_LOG", log)
	t.Setenv("NPM_TEST_BIN", "opencode")

	h := &assistantHandlers{deps: &deps{}}
	user := domainUserToAuth(domain.User{ID: 1, LoginName: "lab"})
	rec := postCLIInstall(t, h, user, `{"engine":"opencode"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("install: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Engine    string `json:"engine"`
		Installed bool   `json:"installed"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Engine != "opencode" || !body.Installed {
		t.Fatalf("body %s", rec.Body.String())
	}
	path, err := resolveAssistantEngineBin("opencode")
	if err != nil || path != filepath.Join(root, "opencode", "current", "node_modules", ".bin", "opencode") {
		t.Fatalf("resolve %q %v", path, err)
	}
}

func TestInstallCLIContinuesAfterTheBrowserGoesAway(t *testing.T) {
	resetCLIInstallJobs(t)
	withoutGlobalCLIs(t)
	root := t.TempDir()
	npm := t.TempDir()
	script := `#!/bin/sh
sleep 0.4
prefix=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "--prefix" ]; then prefix=$arg; fi
  prev=$arg
done
mkdir -p "$prefix/node_modules/.bin"
printf '#!/bin/sh\necho ok\n' > "$prefix/node_modules/.bin/$NPM_TEST_BIN"
chmod 755 "$prefix/node_modules/.bin/$NPM_TEST_BIN"
`
	if err := os.WriteFile(filepath.Join(npm, "npm"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", npm+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_PI_BIN", "")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_BIN", "pi")

	h := &assistantHandlers{deps: &deps{}}
	user := domainUserToAuth(domain.User{ID: 1, LoginName: "lab"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := httptest.NewRequest(http.MethodPost, "/api/assistant/cli-install", strings.NewReader(`{"engine":"pi"}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(ctx, requestUserContextKey{}, user))
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	returned := make(chan struct{})
	go func() {
		h.installCLI(c)
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("handler waited for the install after the browser left")
	}
	cliInstallJobsMu.Lock()
	job := cliInstallJobs["pi"]
	cliInstallJobsMu.Unlock()
	if job == nil {
		t.Fatal("install was not started")
	}
	binary := filepath.Join(root, "pi", "current", "node_modules", ".bin", "pi")
	select {
	case <-job.done:
		if !fileExecutable(binary) {
			t.Fatalf("install did not produce an executable: %s", job.state.Error)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("install stopped when the browser left")
	}
}

func TestInstallStatusSurvivesAReload(t *testing.T) {
	resetCLIInstallJobs(t)
	withoutGlobalCLIs(t)
	root := t.TempDir()
	npm := t.TempDir()
	release := filepath.Join(t.TempDir(), "release")
	logPath := filepath.Join(t.TempDir(), "npm.log")
	script := `#!/bin/sh
printf 'install\n' >> "$NPM_TEST_LOG"
while [ ! -e "$NPM_TEST_RELEASE" ]; do sleep 0.02; done
prefix=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "--prefix" ]; then prefix=$arg; fi
  prev=$arg
done
mkdir -p "$prefix/node_modules/.bin"
printf '#!/bin/sh\necho ok\n' > "$prefix/node_modules/.bin/$NPM_TEST_BIN"
chmod 755 "$prefix/node_modules/.bin/$NPM_TEST_BIN"
`
	if err := os.WriteFile(filepath.Join(npm, "npm"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	// Expose only the shell utilities used by the fake npm. A real dsh in
	// any host binary directory must not satisfy the reload's status probe.
	for _, name := range []string{"sleep", "mkdir", "chmod"} {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(npm, name)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", npm)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_DSH_BIN", "")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_BIN", "dsh")
	t.Setenv("NPM_TEST_LOG", logPath)
	t.Setenv("NPM_TEST_RELEASE", release)

	h := &assistantHandlers{deps: &deps{}}
	user := domainUserToAuth(domain.User{ID: 1, LoginName: "lab"})
	rec := postCLIInstallWithPreference(t, h, user, `{"engine":"dsh"}`, "respond-async")
	cliInstallJobsMu.Lock()
	job := cliInstallJobs["dsh"]
	cliInstallJobsMu.Unlock()
	if job == nil {
		t.Fatalf("no background job: %d %s", rec.Code, rec.Body.String())
	}
	t.Cleanup(func() {
		_ = os.WriteFile(release, nil, 0o600)
		select {
		case <-job.done:
		case <-time.After(3 * time.Second):
			t.Error("install did not finish after release")
		}
	})
	if rec.Code != http.StatusAccepted || rec.Header().Get("Preference-Applied") != "respond-async" {
		t.Fatalf("background submission: %d %s", rec.Code, rec.Body.String())
	}
	var submitted cliInstallResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &submitted); err != nil ||
		submitted.Status != "installing" || submitted.StartedAt.IsZero() {
		t.Fatalf("submission: %s", rec.Body.String())
	}

	deadline := time.Now().Add(3 * time.Second)
	var progress cliInstallResponse
	for time.Now().Before(deadline) {
		status := getCLIInstall(t, h, user, "dsh")
		if status.Code != http.StatusOK || json.Unmarshal(status.Body.Bytes(), &progress) != nil {
			t.Fatalf("reload during install: %d %s", status.Code, status.Body.String())
		}
		if progress.Phase == runtime.CLIInstallInstalling {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if progress.Status != "installing" || progress.Phase != runtime.CLIInstallInstalling ||
		!progress.StartedAt.Equal(submitted.StartedAt) || progress.UpdatedAt.Before(progress.StartedAt) ||
		progress.TotalBytes != 0 {
		t.Fatalf("npm installation progress: %+v", progress)
	}
	rec = postCLIInstallWithPreference(t, h, user, `{"engine":"dsh"}`, "respond-async")
	var duplicate cliInstallResponse
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &duplicate) != nil ||
		!duplicate.StartedAt.Equal(submitted.StartedAt) {
		t.Fatalf("duplicate submission: %d %s", rec.Code, rec.Body.String())
	}

	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-job.done:
	case <-time.After(3 * time.Second):
		t.Fatal("install did not continue after reload")
	}
	status := getCLIInstall(t, h, user, "dsh")
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"status":"installed"`) {
		t.Fatalf("after install: %d %s", status.Code, status.Body.String())
	}
	rec = postCLIInstallWithPreference(t, h, user, `{"engine":"dsh"}`, "respond-async")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"installed"`) {
		t.Fatalf("already installed: %d %s", rec.Code, rec.Body.String())
	}
	if calls, err := os.ReadFile(logPath); err != nil || string(calls) != "install\n" {
		t.Fatalf("npm calls %q: %v", calls, err)
	}
	if err := os.RemoveAll(filepath.Join(root, "dsh", "current")); err != nil {
		t.Fatal(err)
	}
	status = getCLIInstall(t, h, user, "dsh")
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"status":"missing"`) {
		t.Fatalf("after removal: %d %s", status.Code, status.Body.String())
	}
}

func TestInstallCLIClearsTheStoredGenerationFailure(t *testing.T) {
	resetCLIInstallJobs(t)
	if hostHas("kimi") {
		t.Skip("host kimi would hide the on-demand installation")
	}
	root := t.TempDir()
	npm := t.TempDir()
	if err := os.WriteFile(filepath.Join(npm, "npm"), []byte(genericInstallNPM), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", npm+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_KIMI_BIN", "")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_BIN", "kimi")

	store, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	user, err := store.CreateLocalAccount("cli-notice", "secret1", true)
	if err != nil {
		t.Fatal(err)
	}
	missing := "Kimi Code（kimi）没有安装在当前服务器上。安装后即可在对话里使用。"
	notice := "Kimi Code 已安装，请重新发送。"
	if err = store.PutAssistantSession(user.ID, domain.AssistantSession{
		ID: "cli-notice", Model: "kimi:test-model", Executor: "kimi", Title: "hello",
		Messages: []domain.AssistantMessage{
			{Role: "user", Content: "hello"},
			{Role: "assistant", Content: `{"message":""}`, Unfinished: assistantGenerationFailedMessage},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err = store.PutAssistantSession(user.ID, domain.AssistantSession{
		ID: "other-chat", Model: "codebuddy", Executor: "codebuddy", Title: "other",
		Messages: []domain.AssistantMessage{{Role: "assistant", Content: `{"message":""}`, Unfinished: assistantGenerationFailedMessage}},
	}); err != nil {
		t.Fatal(err)
	}
	failed := func(id, sessionID, text string) {
		t.Helper()
		g := domain.AssistantGeneration{ID: id, SessionID: sessionID, UserID: user.ID, Status: "running", StartedAt: time.Now().UTC()}
		if err := store.BeginAssistantGeneration(g); err != nil {
			t.Fatal(err)
		}
		g.Status = "failed"
		g.Error = text
		if err := store.CheckpointAssistantGeneration(g); err != nil {
			t.Fatal(err)
		}
	}
	failed("g1", "cli-notice", missing)
	failed("g2", "other-chat", assistantGenerationFailedMessage)

	h := &assistantHandlers{deps: &deps{repo: store}}
	actor := domainUserToAuth(user)
	before := getCLIInstall(t, h, actor, "kimi")
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `"status":"missing"`) {
		t.Fatalf("before: %d %s", before.Code, before.Body.String())
	}
	rec := postCLIInstall(t, h, actor, `{"engine":"kimi"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("install: %d %s", rec.Code, rec.Body.String())
	}
	saved, ok := store.AssistantGeneration(user.ID, "cli-notice")
	if !ok || saved.Error != notice {
		t.Fatalf("generation failure stayed %q", saved.Error)
	}
	session, ok := store.AssistantSession(user.ID, "cli-notice")
	if !ok || len(session.Messages) != 2 || session.Messages[1].Unfinished != notice {
		t.Fatalf("transcript failure stayed %+v", session.Messages)
	}
	otherGen, _ := store.AssistantGeneration(user.ID, "other-chat")
	otherSession, _ := store.AssistantSession(user.ID, "other-chat")
	if otherGen.Error != assistantGenerationFailedMessage || otherSession.Messages[0].Unfinished != assistantGenerationFailedMessage {
		t.Fatalf("unrelated failure changed: %q %+v", otherGen.Error, otherSession.Messages)
	}
	after := getCLIInstall(t, h, actor, "kimi")
	if after.Code != http.StatusOK || !strings.Contains(after.Body.String(), `"status":"installed"`) {
		t.Fatalf("after: %d %s", after.Code, after.Body.String())
	}
}

func resetCLIInstallJobs(t *testing.T) {
	t.Helper()
	cliInstallJobsMu.Lock()
	cliInstallJobs = map[string]*cliInstallJob{}
	cliInstallJobsMu.Unlock()
	t.Cleanup(func() {
		cliInstallJobsMu.Lock()
		cliInstallJobs = map[string]*cliInstallJob{}
		cliInstallJobsMu.Unlock()
	})
}

func getCLIInstall(t *testing.T, h *assistantHandlers, user *auth.User, engine string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/assistant/cli-install?engine="+engine, nil)
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), requestUserContextKey{}, user))
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	h.cliInstallStatus(c)
	return rec
}

func postCLIInstall(t *testing.T, h *assistantHandlers, user *auth.User, body string) *httptest.ResponseRecorder {
	t.Helper()
	return postCLIInstallWithPreference(t, h, user, body, "")
}

func postCLIInstallWithPreference(t *testing.T, h *assistantHandlers, user *auth.User, body, prefer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/assistant/cli-install", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if prefer != "" {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		req = req.WithContext(ctx)
		req.Header.Set("Prefer", prefer)
	}
	if user != nil {
		req = req.WithContext(context.WithValue(req.Context(), requestUserContextKey{}, user))
	}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = req
	h.installCLI(c)
	return rec
}

const genericInstallNPM = `#!/bin/sh
printf '%s\n' "$*" >> "$NPM_TEST_LOG"
prefix=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "--prefix" ]; then prefix=$arg; fi
  prev=$arg
done
mkdir -p "$prefix/node_modules/.bin"
printf '#!/bin/sh\necho ok\n' > "$prefix/node_modules/.bin/$NPM_TEST_BIN"
chmod 755 "$prefix/node_modules/.bin/$NPM_TEST_BIN"
`

// Discovery before the install cached an empty CodeBuddy catalog; installing
// from the conversation must list the models on the next read, not an hour
// later.
func TestInstallCodeBuddyListsItsModelsImmediately(t *testing.T) {
	if hostHas("codebuddy") {
		t.Skip("host codebuddy would hide the on-demand installation")
	}
	resetCLIInstallJobs(t)
	withoutGlobalCLIs(t)
	root := t.TempDir()
	npm := t.TempDir()
	if err := os.WriteFile(filepath.Join(npm, "npm"), []byte(genericInstallNPM), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", npm+string(os.PathListSeparator)+"/usr/bin:/bin")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", "")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	t.Setenv("NPM_TEST_LOG", filepath.Join(t.TempDir(), "npm.log"))
	t.Setenv("NPM_TEST_BIN", "codebuddy")
	stubCLIModelDiscovery(t)
	discoverCLIModels = func(context.Context, string, string) []string {
		if _, err := resolveCodeBuddyBin(); err != nil {
			return nil
		}
		return []string{"deepseek-v4.1-flash"}
	}

	refreshCLIModels(context.Background(), "ioa", "key")
	if assistantCatalogLists(loadAssistantModels("ioa", "key"), "deepseek-v4.1-flash") {
		t.Fatal("models listed before the CLI exists")
	}
	h := &assistantHandlers{deps: &deps{}}
	user := domainUserToAuth(domain.User{ID: 1, LoginName: "lab"})
	if rec := postCLIInstall(t, h, user, `{"engine":"codebuddy"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"installed":true`) {
		t.Fatalf("install: %d %s", rec.Code, rec.Body.String())
	}
	refreshCLIModels(context.Background(), "ioa", "key")
	if !assistantCatalogLists(loadAssistantModels("ioa", "key"), "deepseek-v4.1-flash") {
		t.Fatalf("models after install: %+v", loadAssistantModels("ioa", "key"))
	}
}
