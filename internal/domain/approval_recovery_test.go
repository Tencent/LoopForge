package domain

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestHumanGateRecoveryClassification(t *testing.T) {
	for _, tc := range []struct {
		name    string
		node    NodeRun
		kind    string
		retry   bool
		summary string
	}{
		{"legacy repository mismatch", NodeRun{Status: "failed", Error: "origin differs from the frozen clone URL"}, RunRecoveryRepositoryMismatch, false, "仓库地址"},
		{"legacy result storage", NodeRun{Status: "waiting_approval", Error: "clear submit_gate_result: permission denied"}, RunRecoveryResultStorage, false, "无法保存"},
		{"legacy missing result", NodeRun{Status: "waiting_approval", Error: "未收到 submit_gate_result，恢复 CLI session 后仍未提交"}, RunRecoveryMissingResult, false, "没有提交可验证的节点结果"},
		{"legacy invalid result", NodeRun{Status: "failed", Error: "submit_gate_result payload is invalid"}, RunRecoveryInvalidResult, false, "未通过校验"},
		{"legacy artifact contract", NodeRun{Status: "failed", Error: "artifact contract: internal path"}, RunRecoveryArtifactContract, false, "产物"},
		{"legacy automated gate failure", NodeRun{Status: "failed", Error: "verification checks: exit 1"}, RunRecoveryVerification, false, "自动校验"},
		{"verification failure parked for a human", NodeRun{Status: "waiting_approval", RecoveryState: RunRecoveryVerification}, "", false, ""},
		{"typed invalid result", NodeRun{Status: "waiting_approval", RecoveryState: RunRecoveryInvalidResult}, RunRecoveryInvalidResult, false, "未通过校验"},
		{"typed genuine approval with arbitrary feedback", NodeRun{Status: "waiting_approval", RecoveryState: RunRecoveryNone, Error: "Please inspect the submit_gate_result payload"}, "", false, ""},
		{"legacy exhausted turns", NodeRun{Status: "waiting_approval", Activity: "轮次用尽，是否重试"}, "", true, ""},
		{"retry decision after completion", NodeRun{Status: "succeeded", RecoveryState: RunRecoveryRetryDecision}, "", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.node.RecoveryKind(); got != tc.kind {
				t.Fatalf("recovery kind = %q, want %q", got, tc.kind)
			}
			if got := tc.node.AwaitingRetryDecision(); got != tc.retry {
				t.Fatalf("awaits retry = %t, want %t", got, tc.retry)
			}
			reason, next := tc.node.RecoverySummary()
			if tc.summary == "" && (reason != "" || next != "") {
				t.Fatalf("a genuine approval got recovery advice: %q %q", reason, next)
			}
			if tc.summary != "" && (!strings.Contains(reason, tc.summary) || next == "") {
				t.Fatalf("recovery advice = %q %q", reason, next)
			}
		})
	}
	cause := errors.New("synthetic verification failure")
	err := fmt.Errorf("node failed: %w", WithRunRecovery(cause, RunRecoveryVerification))
	if !errors.Is(err, cause) || RunRecoveryForError(err) != RunRecoveryVerification || RunRecoveryForError(cause) != RunRecoveryNone {
		t.Fatal("recovery classification must preserve the underlying execution error")
	}
}
