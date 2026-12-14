package observability

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Tool summaries in the live trace were cut at 180 bytes and ended in "��…"
// when the cut landed inside a Chinese character.
func TestClipKeepsWholeCharacters(t *testing.T) {
	msg := "Bash 完成: git commit -m \"fix: 支持 d 单位\" -m \"" + strings.Repeat("新增单位换算与非法输入校验", 20)
	got := clip(msg, 180)
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "…") || len(got) > 180+len("…") {
		t.Fatalf("clip = %q (%d bytes)", got, len(got))
	}
	summary := summarizeHookTool("Bash", map[string]any{"command": "cat >> test-report.md <<'EOF' " + strings.Repeat("人工补充要求：三条用例的实际输出", 12)}, nil, true)
	if !utf8.ValidString(summary) {
		t.Fatalf("hook summary is not valid UTF-8: %q", summary)
	}
}
