package domain

import (
	"strings"
	"testing"
)

func TestValidateVerificationGateRequiresScopeForCommands(t *testing.T) {
	err := ValidateVerificationGate(VerificationGate{ID: "plan", Commands: []string{`test -f fix-plan.md`}})
	if err == nil || !strings.Contains(err.Error(), "executionScope") {
		t.Fatalf("empty command gate must be rejected, got %v", err)
	}
	if err := ValidateVerificationGate(VerificationGate{ID: "plan", Commands: []string{`test -f fix-plan.md`}, ExecutionScope: ExecutionScopeRun}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateVerificationGate(VerificationGate{ID: "human", Mode: "manual", Required: true}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateVerificationGate(VerificationGate{ID: "verdict", Mode: "submit", Required: true}); err == nil {
		t.Fatal("submit is an engine-owned terminal protocol, not a configurable gate")
	}
	if err := ValidateVerificationGate(VerificationGate{ID: "mr-opened", Mode: VerificationModeMR, Required: true}); err != nil {
		t.Fatalf("mr gate without scope or commands: %v", err)
	}
	if err := ValidateVerificationGate(VerificationGate{ID: "mr-opened", Mode: VerificationModeMR, Commands: []string{"true"}, ExecutionScope: ExecutionScopeRun}); err == nil {
		t.Fatal("an mr gate is checked by the engine and takes no commands")
	}
}

func TestSplitVerificationGatesSeparatesGitFromDeliverables(t *testing.T) {
	gates := SplitVerificationGates([]VerificationGate{{
		ID: "fix-gate", Name: "修复证据门禁", Mode: "command", Required: true, OnFailure: "loop",
		Commands: []string{
			`test "$(wc -l < fix-report.md)" -ge 10`,
			`grep -Eqi 'build|构建' fix-report.md`,
			`git diff --quiet -- . ':!fix-report.md'`,
			`test "$(git rev-parse HEAD)" != "$(cat .git/agentflow-baseline)"`,
			`if test -f .agentflow/inputs/mr/mr-body.md || test -f .agentflow/inputs/checkers/checkers-report.md; then git push -u origin HEAD && grep -Eqi "PUSHED_SHA=$(git rev-parse HEAD)" fix-report.md; fi`,
		},
	}})
	if len(gates) != 2 {
		t.Fatalf("gates = %#v", gates)
	}
	if gates[0].ExecutionScope != ExecutionScopeRun || strings.Join(gates[0].Commands, "\n") != "test \"$(wc -l < fix-report.md)\" -ge 10\ngrep -Eqi 'build|构建' fix-report.md" {
		t.Fatalf("run gate = %#v", gates[0])
	}
	if gates[1].ID != "fix-gate-git" || gates[1].Name != "修复证据门禁 · Git 检查" || gates[1].ExecutionScope != ExecutionScopeRepositories {
		t.Fatalf("git gate = %#v", gates[1])
	}
	joined := strings.Join(gates[1].Commands, "\n")
	if !strings.Contains(joined, "git diff --quiet") || !strings.Contains(joined, ".git/agentflow-baseline") {
		t.Fatalf("git commands = %s", joined)
	}
	if !strings.Contains(joined, `$AGENTFLOW_WORKSPACE/.agentflow/inputs/mr/mr-body.md`) {
		t.Fatalf("run-root inputs must keep using AGENTFLOW_WORKSPACE: %s", joined)
	}
	if !strings.Contains(joined, `$AGENTFLOW_WORKSPACE/fix-report.md`) {
		t.Fatalf("run-root report must keep using AGENTFLOW_WORKSPACE: %s", joined)
	}
}

func TestSplitVerificationGatesLeavesExplicitScopeAlone(t *testing.T) {
	in := []VerificationGate{{
		ID: "php-lint-gate", ExecutionScope: ExecutionScopeRepositories,
		Commands: []string{`files=$(git diff --name-only); php -l $files`},
	}}
	got := SplitVerificationGates(in)
	if len(got) != 1 || got[0].ID != "php-lint-gate" || got[0].ExecutionScope != ExecutionScopeRepositories {
		t.Fatalf("explicit gate was rewritten: %#v", got)
	}
}

func TestCommandNeedsRepository(t *testing.T) {
	if CommandNeedsRepository(`test "$(wc -l < fix-plan.md)" -ge 15`) {
		t.Fatal("deliverable check must stay at run scope")
	}
	if !CommandNeedsRepository(`git diff --quiet -- . ':!fix-plan.md'`) {
		t.Fatal("git prefix must be repository-scoped")
	}
	if !CommandNeedsRepository(`test "$(git rev-parse HEAD)" != "$(cat .git/agentflow-baseline)"`) {
		t.Fatal("git metadata check must be repository-scoped")
	}
	if !CommandNeedsRepository(`! git ls-files --others --exclude-standard | grep -Eq '_e2e_test\.go$'`) {
		t.Fatal("negated git commands must be repository-scoped")
	}

	if CommandNeedsRepository(`echo legit work`) {
		t.Fatal("'legit' must not false-positive on substring 'git'")
	}
	if CommandNeedsRepository(`digital signing check`) {
		t.Fatal("'digital' must not false-positive on substring 'git'")
	}
	if !CommandNeedsRepository(`git`) {
		t.Fatal("bare 'git' must match")
	}
	if !CommandNeedsRepository("echo ok\ngit diff") {
		t.Fatal("'git' after newline must match")
	}
	if !CommandNeedsRepository(`/usr/bin/git status`) {
		t.Fatal("absolute path '/usr/bin/git' must match")
	}
	if !CommandNeedsRepository(`git.exe status`) {
		t.Fatal("'git.exe' must match")
	}
}

func TestPartitionGateCommandsSkipsBlankAndRewritesRepoCommands(t *testing.T) {
	runCmds, repoCmds := partitionGateCommands([]string{"", "   ", "test -f report.md", `git log -1 && test -s fix-report.md`})
	if len(runCmds) != 1 || runCmds[0] != "test -f report.md" {
		t.Fatalf("run commands = %#v", runCmds)
	}
	if len(repoCmds) != 1 || repoCmds[0] != "git log -1 && test -s $AGENTFLOW_WORKSPACE/fix-report.md" {
		t.Fatalf("repo commands = %#v", repoCmds)
	}
	if runCmds, repoCmds := partitionGateCommands(nil); runCmds != nil || repoCmds != nil {
		t.Fatalf("empty input = %#v %#v", runCmds, repoCmds)
	}
}

func TestRepositoryGitGateReservesUniqueIDAndFallsBack(t *testing.T) {
	used := map[string]bool{"fix-git": true}
	gate := repositoryGitGate(VerificationGate{ID: " fix ", Name: " 修复 ", Required: true, ExecutionScope: ""}, []string{"git status"}, used)
	if gate.ID != "fix-git-2" || !used["fix-git-2"] || gate.Name != "修复 · Git 检查" || !gate.Required {
		t.Fatalf("gate = %#v used = %#v", gate, used)
	}
	if gate.ExecutionScope != ExecutionScopeRepositories || len(gate.Commands) != 1 || gate.Commands[0] != "git status" {
		t.Fatalf("gate scope/commands = %#v", gate)
	}
	blank := repositoryGitGate(VerificationGate{}, []string{"git status"}, used)
	if blank.ID != "gate-git" || blank.Name != "Git 检查" || !used["gate-git"] {
		t.Fatalf("blank gate = %#v", blank)
	}
}
