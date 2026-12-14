package runner

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A runner node's output is capped at resultTailBytes; a Chinese report cut on
// a byte boundary reached the run detail with "�" at the cut.
func TestRunnerResultTailKeepsWholeCharacters(t *testing.T) {
	long := "x" + strings.Repeat("评审结论补充测试用例", resultTailBytes/30+10)
	got := tailString(long, resultTailBytes)
	if !utf8.ValidString(got) || len(got) > resultTailBytes || !strings.HasSuffix(long, got) {
		t.Fatalf("tailString: %d bytes, valid=%v", len(got), utf8.ValidString(got))
	}
}
