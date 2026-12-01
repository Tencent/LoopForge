package runtime

import (
	goruntime "runtime"
	"strings"
	"testing"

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
