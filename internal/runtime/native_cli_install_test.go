package runtime

import (
	"agentflow/internal/domain"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeWorkflowFindsConversationInstall(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("PATH", root)
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", "")
	t.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", root)
	spec := onDemandCLICatalog()["codebuddy"]
	path := onDemandBinary(spec)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	test := func(driver, custom, want string) {
		t.Helper()
		got, lease, err := pinNativeExecutorCLI(t.Context(), driver, "run", domain.ExecutorDefinition{Kind: "codebuddy", Binary: custom})
		if err != nil || got != want || lease != nil {
			t.Fatalf("%s %s: got %q, want %q: %v", driver, custom, got, want, err)
		}
	}
	for _, driver := range []string{"seatbelt", "local", "bwrap"} {
		test(driver, "codebuddy", path)
		test(driver, "", path)
		test(driver, "custom-codebuddy", "")
	}
	test("docker", "", "")
	explicit := filepath.Join(root, "override")
	if err := os.WriteFile(explicit, []byte("override"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_CODEBUDDY_BIN", explicit)
	test("seatbelt", "", explicit)
	test("docker", "", "")
}
