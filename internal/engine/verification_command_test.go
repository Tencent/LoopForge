package engine

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestVerificationCommandPythonGate(t *testing.T) {
	var gate domain.VerificationGate
	if err := json.Unmarshal([]byte(`{"mode":"command","executionScope":"run","scriptLanguage":"python","commands":["if True:\n    print('ok $HOME')\n\n    assert 1\n"]}`), &gate); err != nil {
		t.Fatal(err)
	}
	if err := domain.ValidateVerificationGate(gate); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	run := func() ([]byte, error) {
		return exec.Command("sh", "-c", verificationCommand(gate, nil)).CombinedOutput()
	}
	if out, err := run(); err != nil || string(out) != "ok $HOME\n" {
		t.Fatalf("Python gate: %q, %v", out, err)
	}
	gate.Commands = []string{"raise SystemExit(7)"}
	_, err := run()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 7 {
		t.Fatalf("gate exit: %v", err)
	}
	gate.Commands = []string{"  "}
	if got := verificationCommand(gate, nil); got != "" {
		t.Fatalf("empty gate produced %q", got)
	}
	gate.ScriptLanguage = ""
	gate.Commands = []string{"echo one", "echo two"}
	if got := verificationCommand(gate, nil); got != "set -e\necho one\necho two" {
		t.Fatalf("legacy shell gate: %q", got)
	}
}

func TestShellGatePreservesHereDocumentsAndBindsCommands(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "report.md"), []byte("PASS\n"), 0600); err != nil {
		t.Fatal(err)
	}
	artifacts := []domain.ArtifactContract{{Name: "report", Path: "report.md"}}
	const data = "  first\n\n  grep -q PASS\ngit diff --quiet\nlast  \n"
	const script = "grep -q PASS\ncat <<'TEXT'\n" + data + "TEXT\ngrep -q PASS\n"
	for _, commands := range [][]string{{script}, strings.Split(script, "\n"), {"grep -q PASS", "cat <<'TEXT'\n" + data + "TEXT", "grep -q PASS"}} {
		joined := joinGateCommands(commands, artifacts)
		cmd := exec.Command("sh", "-c", joined)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil || string(out) != data || strings.Count(joined, "report.md") != 2 {
			t.Fatalf("unexpected gate %q, output %q, err %v", joined, out, err)
		}
	}
}

func TestShellGateCommandBoundaries(t *testing.T) {
	artifacts := []domain.ArtifactContract{{Name: "report", Path: "report.md"}}
	for _, commands := range [][]string{{"git diff --quiet", "test yes = yes"}, {"git diff --quiet\ntest yes = yes"}} {
		cmd := joinGateCommands(commands, artifacts)
		if !strings.HasSuffix(cmd, "\ntest yes = yes") || !strings.Contains(cmd, ":(exclude)report.md") {
			t.Fatalf("paths bound to wrong command in %q", cmd)
		}
	}
	if got := joinGateCommands([]string{"  ", "\t"}, nil); got != "" {
		t.Fatalf("blank gate %q", got)
	}
	// Legacy single-script gates did not opt into fail-fast.
	if got := joinGateCommands([]string{"false\ntrue"}, nil); got != "false\ntrue" {
		t.Fatalf("single script changed %q", got)
	}
	if got := joinGateCommands([]string{"false", "true"}, nil); got != "set -e\nfalse\ntrue" {
		t.Fatalf("lost fail-fast %q", got)
	}
}

func TestShellGatePreservesVerdictsAndPipedInput(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	dir := t.TempDir()
	artifacts := []domain.ArtifactContract{{Name: "report", Path: "report.md"}}
	if err := os.WriteFile(filepath.Join(dir, "report.md"), []byte("Example: NEED_HUMAN = true\nPASS\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		commands []string
		pass     bool
	}{
		{[]string{"test -f report.md", "! grep -Eqi 'NEED_HUMAN[[:space:]]*=[[:space:]]*true' report.md"}, true},
		{[]string{"printf 'FAIL\\n' |\ngrep -q PASS"}, false},
		{[]string{"printf 'FAIL\\n' | {\ngrep -q PASS\n}"}, false},
		{[]string{"printf 'PASS\\n' |\ngrep -q PASS"}, true},
	} {
		script := verificationCommand(domain.VerificationGate{Commands: tc.commands}, artifacts)
		cmd := exec.Command("sh", "-c", script)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); (err == nil) != tc.pass {
			t.Errorf("gate %q: expected pass=%t, output %q, err %v", script, tc.pass, out, err)
		}
	}
}
