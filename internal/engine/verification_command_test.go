package engine

import (
	"encoding/json"
	"os/exec"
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
