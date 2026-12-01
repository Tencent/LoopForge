package runtime

import (
	"encoding/json"
	"os"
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
