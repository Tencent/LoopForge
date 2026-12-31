package textclip

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBudgets(t *testing.T) {
	const input = "中a🚀éZ文"
	for n := -1; n <= len(input)+1; n++ {
		head, tail := Prefix(input, n), Suffix(input, n)
		if !utf8.ValidString(head) || !utf8.ValidString(tail) || !strings.HasPrefix(input, head) || !strings.HasSuffix(input, tail) || max(len(head), len(tail)) > max(0, n) {
			t.Errorf("n=%d: head=%q, tail=%q", n, head, tail)
		}
		_, next := utf8.DecodeRuneInString(input[len(head):])
		_, prev := utf8.DecodeLastRuneInString(input[:len(input)-len(tail)])
		if (next > 0 && len(head)+next <= n) || (prev > 0 && len(tail)+prev <= n) {
			t.Errorf("n=%d dropped whole characters", n)
		}
	}
}
