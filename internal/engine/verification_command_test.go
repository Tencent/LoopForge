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

func TestShellGateInputAndVerdictBindings(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	dir := t.TempDir()
	for path, data := range map[string]string{
		"report.md":  "PASS\nExample: ALL_GREEN = true\nALL_GREEN = false\n",
		"result.txt": "FAIL\n",
		"result.log": "FAIL\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	artifacts := []domain.ArtifactContract{{Name: "report", Path: "report.md"}}
	const verdict = "grep -Eqi 'ALL_GREEN[[:space:]]*=[[:space:]]*true'"
	for _, tc := range []struct {
		name, script string
		pass         bool
	}{
		{"block stdin", "{\n  grep -q PASS\n} < result.txt", false},
		{"nested stdin", "(\n  {\n    grep -q PASS\n  }\n) 0<result.txt", false},
		{"condition stdin", "if true; then\n  grep -q PASS\nfi < result.txt", false},
		{"duplicated stdin", "grep -q PASS 3<result.txt <&3", false},
		{"block heredoc", "{\n  grep -q PASS\n} <<'END'\nFAIL\nEND", false},
		{"subshell pipe", "printf 'FAIL\\n' | (\n  grep -q PASS\n)", false},
		{"pipe verdict", "cat report.md | " + verdict, false},
		{"conditional verdict", "if " + verdict + " report.md; then exit 0; else exit 1; fi", false},
		{"block verdict", "{\n  " + verdict + "\n} < report.md", false},
		{"stdin verdict", verdict + " < report.md", false},
		{"stderr verdict", verdict + " report.md 2>/dev/null", false},
		{"comment verdict", "\t" + verdict + " report.md   # verdict", false},
		{"positive verdict", "printf 'ALL_GREEN = true\\n' | " + verdict, true},
		{"stderr only", "grep -q PASS 2>&1", true},
		{"explicit file", "grep -q PASS result.log 2>/dev/null", false},
		{"explicit quoted file", "grep -q -e PASS 'result.log' 2>&1", false},
		{"quoted pattern", "grep -q -m 1 'ALL_GREEN = false' 2>&1", true},
		{"interleaved stderr", "grep 2>/dev/null -q PASS", true},
		{"output only", "{\n  grep -q PASS   # check the report\n} > output.log", true},
		{"other fd", "grep -q PASS 3<result.txt", true},
		{"next command", "{\n  grep -q FAIL\n} < result.txt\ngrep -q PASS", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := joinGateCommands([]string{"test -s report.md", tc.script}, artifacts)
			cmd := exec.Command("sh", "-c", script)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.pass || (err != nil && cmd.ProcessState.ExitCode() != 1) {
				t.Fatalf("gate %q: expected pass=%t, output %q, err %v", script, tc.pass, out, err)
			}
		})
	}
}

func TestSingleLineGatePreservesExplicitInput(t *testing.T) {
	artifacts := []domain.ArtifactContract{{Name: "report", Path: "report.md"}}
	for _, script := range []string{
		"grep -q PASS < result",
		"grep -q PASS 0<result",
		"printf 'FAIL\\n' | grep -q PASS",
		"grep -q PASS \\\n  <result",
	} {
		if got := joinGateCommands([]string{script}, artifacts); got != script {
			t.Errorf("explicit input changed from %q to %q", script, got)
		}
	}
}

func TestShellGateRedirectsLeaveLiteralsIntact(t *testing.T) {
	artifacts := []domain.ArtifactContract{{Name: "report", Path: "report.md"}}
	const literal = "ALL_GREEN[[:space:]]*=[[:space:]]*true"
	const prefix = "printf '%s' '" + literal + "'\ncat <<'END'\n" + literal + "\n  grep -q PASS\nEND\n"
	const suffix = "  >/dev/null  # output\n"
	script := joinGateCommands([]string{prefix + "  git diff --quiet" + suffix}, artifacts)
	if !strings.HasPrefix(script, prefix+"  git diff --quiet -- . ") || !strings.Contains(script, ":(exclude)report.md") || !strings.HasSuffix(script, suffix) {
		t.Fatalf("unexpected script %q", script)
	}
}
