package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// fakeAgentCLI writes a stand-in CLI whose `<subcommand> --help` prints help.
func fakeAgentCLI(t *testing.T, subcommand, help string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "opencode")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"" + subcommand + "\" ] && [ \"$2\" = \"--help\" ]; then\n" +
		"  printf '%s\\n' '" + help + "'\n" +
		"  exit 0\n" +
		"fi\n" +
		"exit 1\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func openCodeArgv(binary string) []string {
	return []string{binary, "run", "--format", "json", "--thinking", "-m", "agentflow/deepseek-v4.1-flash", "--variant", "medium", "prompt"}
}

// An OpenCode build that predates --variant must not receive it: the CLI exits
// with "Unrecognized flag" before doing any work.
func TestDropUnsupportedAgentCLIFlagsForOlderOpenCode(t *testing.T) {
	binary := fakeAgentCLI(t, "run", "--format --thinking --model --session")
	got := dropUnsupportedAgentCLIFlags(AgentCLIOpenCode, openCodeArgv(binary))
	if slices.Contains(got, "--variant") || slices.Contains(got, "medium") {
		t.Fatalf("unsupported --variant survived: %v", got)
	}
	if !slices.Contains(got, "--thinking") || !slices.Contains(got, "prompt") {
		t.Fatalf("supported arguments were lost: %v", got)
	}
}

func TestDropUnsupportedAgentCLIFlagsKeepsAdvertisedFlag(t *testing.T) {
	binary := fakeAgentCLI(t, "run", "--format --thinking --model --session --variant")
	got := dropUnsupportedAgentCLIFlags(AgentCLIOpenCode, openCodeArgv(binary))
	if !slices.Contains(got, "--variant") || !slices.Contains(got, "medium") {
		t.Fatalf("advertised --variant was dropped: %v", got)
	}
}

// An unprobeable binary keeps the flag: the caller only drops optional
// arguments, so an unknown CLI must keep the previous behaviour.
func TestDropUnsupportedAgentCLIFlagsFailOpen(t *testing.T) {
	got := dropUnsupportedAgentCLIFlags(AgentCLIOpenCode, openCodeArgv("/nonexistent/opencode"))
	if !slices.Contains(got, "--variant") {
		t.Fatalf("unprobeable CLI lost --variant: %v", got)
	}
	// Other CLIs are never filtered here.
	binary := fakeAgentCLI(t, "run", "--help")
	if unchanged := dropUnsupportedAgentCLIFlags(AgentCLIPi, openCodeArgv(binary)); !slices.Contains(unchanged, "--variant") {
		t.Fatalf("non-OpenCode argv was filtered: %v", unchanged)
	}
}

// ApplyAgentCLICredential is the execution-side choke point for both chats and
// LOOP tasks, so the filter must run there and still bind the credential.
func TestApplyAgentCLICredentialDropsUnsupportedOpenCodeVariant(t *testing.T) {
	home := t.TempDir()
	binary := fakeAgentCLI(t, "run", "--format --thinking --model --session")
	argv, env, err := ApplyAgentCLICredential(AgentCLIOpenCode, ProviderCredential{APIKey: "test-key", BaseURL: "https://gw.example/v1"}, AgentCLIOptions{Model: "deepseek-v4.1-flash"}, HostAgentCLIHome(home), home, openCodeArgv(binary))
	if err != nil {
		t.Fatalf("ApplyAgentCLICredential: %v", err)
	}
	if slices.Contains(argv, "--variant") {
		t.Fatalf("unsupported --variant survived: %v", argv)
	}
	if env[agentCLIKeyEnv] != "test-key" {
		t.Fatalf("credential env was not bound: %v", env)
	}
}
