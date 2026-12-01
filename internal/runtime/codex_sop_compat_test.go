package runtime

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"agentflow/internal/domain"
)

func TestPrepareRemoteCodexNativeDriver(t *testing.T) {
	executor := domain.ExecutorDefinition{
		Kind: "codex", Binary: "codex", Args: []string{"exec", "--json", "--sandbox", "workspace-write"},
	}
	prepared, err := NewExecutorRunner().PrepareRemote(t.TempDir(), RemoteInvocation{
		InvocationID: "native-codex", Executor: executor, Driver: domain.SandboxDriverNative,
		Agent: domain.AgentDefinition{ID: "agent", Name: "Agent"}, Prompt: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	command := prepared.Command
	if goruntime.GOOS == "darwin" {
		if command.codexSOP == nil || command.Argv[1] != "app-server" {
			t.Fatalf("native Codex on macOS should use Seatbelt: %v", command.Argv)
		}
	} else if command.codexSOP != nil || !containsArgPair(command.Argv, "--sandbox", "workspace-write") {
		t.Fatalf("raw native changed the existing Codex sandbox on %s: %v", goruntime.GOOS, command.Argv)
	}
}

func TestCodexSeatbeltProfileOptionForms(t *testing.T) {
	for _, args := range [][]string{{"--profile", "work"}, {"--profile=work"}, {"-p", "work"}, {"-p=work"}, {"-pwork"}} {
		ex := domain.ExecutorDefinition{Kind: "codex", Binary: "codex", Args: append([]string{"exec"}, args...)}
		command, err := (codexProvider{}).Prepare(providerInvocation{Executor: ex, Driver: "seatbelt", SOP: true})
		if err != nil || command.codexSOP == nil || command.codexSOP.profile != "work" {
			t.Fatalf("profile flag %v: command=%v, error=%v", args, command.Argv, err)
		}
	}
	for _, flag := range []string{"--profile=../outside", "--trust=false", "--dangerously-bypass-hook-trust=false"} {
		ex := domain.ExecutorDefinition{Kind: "codex", Binary: "codex", Args: []string{"exec", flag}}
		if _, err := (codexProvider{}).Prepare(providerInvocation{Executor: ex, Driver: "seatbelt", SOP: true}); err == nil {
			t.Fatalf("accepted invalid Codex option %s", flag)
		}
	}
}

func TestMergeCodexProfileShellEnvironmentPolicy(t *testing.T) {
	const policy = "shell_environment_policy"
	const inherited = "[shell_environment_policy]\ninherit = 'core'\n"
	for _, test := range []struct {
		name, base, profile, want, wantError string
	}{
		{"replace legacy arrays", "exclude = ['a']\ninclude_only = ['b']\n",
			"filters = {}\n", "filters = {}\n", ""},
		{"replace filters", "filters = {a = 'include'}\n",
			"include_only = []\n", "include_only = []\n", ""},
		{"merge case insensitive patterns", "filters = {A = 'exclude', b = 'include'}\n",
			"filters = {a = 'include'}\n", "filters = {a = 'include', b = 'include'}\n", ""},
		{"preserve distinct Unicode patterns", "filters = {'İ' = 'exclude', i = 'include'}\n",
			"filters = {}\n", "filters = {'i\u0307' = 'exclude', i = 'include'}\n", ""},
		{"preserve inherited filters", "filters = {a = 'include'}\n",
			"ignore_default_excludes = true\n", "filters = {a = 'include'}\nignore_default_excludes = true\n", ""},
		{"reject duplicates in a layer", "filters = {A = 'exclude', a = 'include'}\n",
			"filters = {}\n", "", "duplicate shell environment filter"},
		{"reject mixed forms in a layer", "filters = {}\nexclude = []\n",
			"exclude = []\n", "", "cannot mix filters"},
		{"reject invalid displaced action", "filters = {a = 'unknown'}\n",
			"exclude = []\n", "", "must be include or exclude"},
		{"reject invalid displaced array", "include_only = [1]\n",
			"filters = {}\n", "", "must be an array of strings"},
	} {
		t.Run(test.name, func(t *testing.T) {
			parse := func(raw string) map[string]any {
				t.Helper()
				var config map[string]any
				if err := toml.Unmarshal([]byte(raw), &config); err != nil {
					t.Fatal(err)
				}
				return config
			}
			base := parse(inherited + test.base)
			err := mergeCodexProfileTOML(base, parse("["+policy+"]\n"+test.profile))
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("merge error = %v, want %q", err, test.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := parse(inherited + test.want)
			if !reflect.DeepEqual(base, want) {
				t.Fatalf("merged profile = %#v, want %#v", base, want)
			}
		})
	}
}

func TestCodexProjectTrustLinkedWorktree(t *testing.T) {
	parent := codexTrustPath(t.TempDir())
	main := filepath.Join(parent, "main")
	worktree := filepath.Join(parent, "linked")
	cwd := filepath.Join(worktree, "subdir")
	admin := filepath.Join(main, ".git", "worktrees", "linked")
	for _, dir := range []string{admin, filepath.Join(cwd, ".git")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(worktree, ".git"), "gitdir: ../main/.git/worktrees/linked\n")
	write(filepath.Join(admin, "gitdir"), filepath.Join(worktree, ".git")+"\n")
	write(filepath.Join(admin, "commondir"), "../..\n")
	config := func(projects map[string]any) json.RawMessage {
		t.Helper()
		raw, err := json.Marshal(map[string]any{
			"config": map[string]any{"project_root_markers": []string{}},
			"layers": []map[string]any{
				{"name": map[string]string{"type": "sessionFlags"}, "config": map[string]any{
					"projects": map[string]any{worktree: map[string]string{"trust_level": "trusted"}},
				}},
				{"name": map[string]string{"type": "project"}, "config": map[string]any{
					"project_root_markers": []string{},
				}},
				{"name": map[string]string{"type": "user"}, "config": map[string]any{"projects": projects}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if target, err := codexProjectTrustTarget(cwd, config(nil)); err != nil || target != main {
		t.Fatalf("new linked worktree trust target = %q, %v, want %q", target, err, main)
	}
	alias := filepath.Join(parent, "main-alias")
	if err := os.Symlink(main, alias); err != nil {
		t.Fatal(err)
	}
	saved := map[string]any{alias: map[string]string{"trust_level": "trusted"}}
	if target, err := codexProjectTrustTarget(cwd, config(saved)); err != nil || target != main {
		t.Fatalf("unrelated trust alias = %q, %v, want %q", target, err, main)
	}
	saved[main] = map[string]string{"trust_level": "untrusted"}
	if target, err := codexProjectTrustTarget(cwd, config(saved)); target != "" ||
		err == nil || !strings.Contains(err.Error(), "marked as untrusted") {
		t.Fatalf("linked worktree with saved denial = %q, %v", target, err)
	}
	saved[worktree] = map[string]string{"trust_level": "trusted"}
	if target, err := codexProjectTrustTarget(cwd, config(saved)); err != nil || target != "" {
		t.Fatalf("existing checkout trust = %q, %v", target, err)
	}
	delete(saved, worktree)
	write(filepath.Join(admin, "gitdir"), filepath.Join(parent, "other", ".git")+"\n")
	if target, err := codexProjectTrustTarget(cwd, config(saved)); err != nil || target != worktree {
		t.Fatalf("unregistered worktree trust target = %q, %v, want %q", target, err, worktree)
	}
}

func TestCodexSOPNamedProfileTrustHandshake(t *testing.T) {
	workspace := codexTrustPath(t.TempDir())
	home := filepath.Join(workspace, "codex")
	if err := os.MkdirAll(filepath.Join(home, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(workspace, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const base = "model = 'base'\n[shell_environment_policy]\nexclude = ['FIXTURE']\n"
	for name, content := range map[string]string{
		"config.toml":          base,
		"review.config.toml":   "model = 'review'\n[shell_environment_policy.filters]\nFIXTURE = 'include'\n",
		"sessions/fixture.txt": "previous session",
	} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := &exec.Cmd{Env: []string{"CODEX_HOME=" + home}}
	cleanup, err := prepareCodexSOPProfile(cmd, workspace, "review", true)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	staged := lookupEnvSlice(cmd.Env, "CODEX_HOME")
	if staged == home || lookupEnvSlice(cmd.Env, "CODEX_SQLITE_HOME") != home {
		t.Fatalf("unexpected Codex profile home or SQLite location: %v", cmd.Env)
	}
	if session, err := os.ReadFile(filepath.Join(staged, "sessions", "fixture.txt")); err != nil || string(session) != "previous session" {
		t.Fatalf("staged profile lost the original session: %q, %v", session, err)
	}

	input := &codexSOPTestInput{}
	client := &codexSOPClient{
		input: input, threadMethod: "thread/start", thread: map[string]any{}, turn: map[string]any{},
		workspace: workspace, cwd: workspace, home: home, configHome: staged, profile: "review", trust: true,
	}
	decoder := json.NewDecoder(input)
	expectRequest := func(method string, id int) {
		t.Helper()
		var request struct {
			Method string
			ID     int
		}
		if err := decoder.Decode(&request); err != nil || request.Method != method || request.ID != id {
			t.Fatalf("request = %+v, %v, want %s (%d)", request, err, method, id)
		}
	}
	client.translate(`{"id":1,"result":{}}`)
	expectRequest("initialized", 0)
	expectRequest("config/read", 4)
	if output := client.translate(`{"id":4,"result":{"layers":[]}}`); client.err != nil || output != "" {
		t.Fatalf("saving profile trust failed: %v (%s)", client.err, output)
	}
	expectRequest("thread/start", 2)
	if output := client.translate(`{"id":2,"result":{"thread":{"id":"fixture"},"approvalsReviewer":"user","approvalPolicy":{"granular":{}}}}`); !strings.Contains(output, "thread.started") {
		t.Fatalf("thread did not start with unattended policy: %v (%s)", client.err, output)
	}
	expectRequest("turn/start", 3)

	for _, path := range []string{filepath.Join(staged, "config.toml"), filepath.Join(home, "review.config.toml")} {
		var config struct {
			Model  string
			Policy struct {
				Filters map[string]string
				Exclude []string
			} `toml:"shell_environment_policy"`
			Projects map[string]struct {
				TrustLevel string `toml:"trust_level"`
			}
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := toml.Unmarshal(content, &config); err != nil {
			t.Fatal(err)
		}
		if config.Model != "review" || config.Projects[workspace].TrustLevel != "trusted" ||
			config.Policy.Filters["FIXTURE"] != "include" || config.Policy.Exclude != nil {
			t.Fatalf("profile config did not preserve the selected settings and trust in %s: %+v", path, config)
		}
	}
	if content, err := os.ReadFile(filepath.Join(home, "config.toml")); err != nil || string(content) != base {
		t.Fatalf("named-profile trust modified the base config: %q, %v", content, err)
	}
}

type codexSOPTestInput struct{ bytes.Buffer }

func (*codexSOPTestInput) Close() error { return nil }

func TestCodexSOPDeclinesUnattendedRequests(t *testing.T) {
	input := &codexSOPTestInput{}
	client := &codexSOPClient{input: input}
	decoder := json.NewDecoder(input)
	for _, test := range []struct {
		message  string
		id, code int
		action   string
	}{
		{`{"id":7,"method":"item/commandExecution/requestApproval"}`, 7, -32601, ""},
		{`{"id":8,"method":"mcpServer/elicitation/request"}`, 8, 0, "cancel"},
	} {
		if output := client.translate(test.message); client.err != nil || output != "" {
			t.Fatalf("failed to answer unattended request: %v (%s)", client.err, output)
		}
		var reply struct {
			ID     int
			Error  struct{ Code int }
			Result struct{ Action string }
		}
		if err := decoder.Decode(&reply); err != nil || reply.ID != test.id ||
			reply.Error.Code != test.code || reply.Result.Action != test.action {
			t.Fatalf("unexpected reply to %s: %+v, %v", test.message, reply, err)
		}
	}
}

func TestCodexSeatbeltRestoresExecJSONLEvents(t *testing.T) {
	c := &codexSOPClient{threadID: "thread"}
	for _, tc := range []struct {
		packet, want string
	}{
		{
			`{"method":"item/completed","params":{"threadId":"thread","item":{"id":"change","type":"fileChange","status":"completed","changes":[{"path":"note.txt","kind":{"type":"add"},"diff":"raw diff"}]}}}`,
			`"item":{"changes":[{"kind":"add","path":"note.txt"}],"id":"change","status":"completed","type":"file_change"}`,
		},
		{
			`{"method":"item/completed","params":{"threadId":"thread","item":{"id":"search","type":"webSearch","query":"test","action":{"type":"openPage","url":"https://example.org"}}}}`,
			`"type":"open_page"`,
		},
		{
			`{"method":"turn/plan/updated","params":{"threadId":"thread","turnId":"turn","plan":[{"step":"Prepare","status":"completed"}]}}`,
			`"item":{"id":"turn-plan","items":[{"completed":true,"text":"Prepare"}],"type":"todo_list"}`,
		},
	} {
		if event := c.translate(tc.packet); !strings.Contains(event, tc.want) || strings.Contains(event, "raw diff") {
			t.Fatalf("event = %s, want %s", event, tc.want)
		}
	}
	if completed := c.finishPlan("turn completed"); !strings.Contains(completed, `"type":"item.completed"`) ||
		!strings.HasSuffix(completed, "\nturn completed") {
		t.Fatalf("completed plan = %q", completed)
	}
}
