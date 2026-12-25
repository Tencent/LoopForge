package repo

import (
	"strings"
	"testing"
	"unicode/utf8"

	"agentflow/internal/domain"
)

func TestNormalizeFailureKeepsMultiByteRunesWhole(t *testing.T) {
	msg := normalizeFailure("保存节点等待确认状态失败（run_events write: Error 1366）：" + strings.Repeat("证据", 100))
	if !utf8.ValidString(msg) {
		t.Fatalf("normalized failure is not valid UTF-8: %q", msg)
	}
	if len(msg) > 160 {
		t.Fatalf("normalized failure = %d bytes, want <= 160", len(msg))
	}
	if msg == "" || msg == "unknown failure" {
		t.Fatalf("normalized failure = %q", msg)
	}
}

func TestSummarizeNodeClipsErrorOnRuneBoundary(t *testing.T) {
	summary := summarizeNode(domain.NodeRun{Error: strings.Repeat("失败", 100)}, "n", "failed", 1)
	if !utf8.ValidString(summary.Error) || len(summary.Error) > 160 {
		t.Fatalf("summary error = %d bytes, valid=%v", len(summary.Error), utf8.ValidString(summary.Error))
	}
}
