package runner

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRunnerResultClippingKeepsChineseWhole(t *testing.T) {
	long := strings.Repeat("执行结果中文", 10000)
	if got := tailString(long, resultTailBytes); !utf8.ValidString(got) || len(got) > resultTailBytes {
		t.Fatalf("tailString: %d bytes, valid=%v", len(got), utf8.ValidString(got))
	}
	b := &eventBatcher{tail: []string{long}}
	if got := b.result(); !utf8.ValidString(got) || len(got) > resultTailBytes {
		t.Fatalf("result: %d bytes, valid=%v", len(got), utf8.ValidString(got))
	}
	if got := b.taskResult(long); !utf8.ValidString(got) || len(got) > resultTailBytes {
		t.Fatalf("taskResult: %d bytes, valid=%v", len(got), utf8.ValidString(got))
	}
}
