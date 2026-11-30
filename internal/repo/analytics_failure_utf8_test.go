package repo

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Failure reasons on the usage page are grouped by a 160-byte prefix; a Chinese
// agent verdict used to be cut inside a character and shown with "�".
func TestNormalizeFailureKeepsWholeCharacters(t *testing.T) {
	msg := "agent submitted terminal failure: v0.2.0 " + strings.Repeat("发布门禁不通过缺少变更日志", 10)
	got := normalizeFailure(msg)
	if !utf8.ValidString(got) || len(got) > 160 || !strings.HasPrefix(msg, got) {
		t.Fatalf("normalizeFailure = %q (%d bytes)", got, len(got))
	}
}
