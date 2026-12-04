package domain

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClipUTF8KeepsWholeCharacters(t *testing.T) {
	cases := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"short", "评审通过", 64, "评审通过"},
		{"exact", "评审", 6, "评审"},
		{"inside second CJK char", "评审通过", 5, "评"},
		{"inside first CJK char", "评审", 2, ""},
		{"ascii prefix then CJK", "ok：缺少文件", 4, "ok"},
		{"emoji", "a😀b", 3, "a"},
		{"zero budget", "abc", 0, ""},
		{"negative budget", "abc", -1, ""},
	}
	for _, tc := range cases {
		got := ClipUTF8(tc.in, tc.max)
		if got != tc.want {
			t.Errorf("%s: ClipUTF8(%q, %d) = %q, want %q", tc.name, tc.in, tc.max, got, tc.want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("%s: result %q is not valid UTF-8", tc.name, got)
		}
	}
}

func TestClipUTF8LongChineseStaysValidAndWithinBudget(t *testing.T) {
	// 2,800 CJK characters are 8,400 bytes; 8,000 is not a multiple of 3.
	in := strings.Repeat("评", 2800)
	got := ClipUTF8(in, 8000)
	if !utf8.ValidString(got) || len(got) > 8000 || len(got) != 7998 {
		t.Fatalf("got %d bytes (valid=%v), want 7998 valid bytes", len(got), utf8.ValidString(got))
	}
}

func TestClipUTF8BoundsBackoffOnMalformedInput(t *testing.T) {
	// A run of continuation bytes has no rune start to back off to; keep the
	// byte cut rather than shrinking the result to nothing.
	got := ClipUTF8("x"+strings.Repeat("\x80", 50), 20)
	if len(got) != 20 {
		t.Fatalf("expected a 20-byte cut, got %d bytes", len(got))
	}
}

func TestTailUTF8StartsOnACharacter(t *testing.T) {
	cases := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"short", "评审通过", 64, "评审通过"},
		{"exact", "评审", 6, "评审"},
		{"inside first kept char", "评审通过", 7, "通过"},
		{"emoji", "a😀b", 4, "b"},
		{"zero budget", "abc", 0, ""},
	}
	for _, tc := range cases {
		got := TailUTF8(tc.in, tc.max)
		if got != tc.want || !utf8.ValidString(got) {
			t.Errorf("%s: TailUTF8(%q, %d) = %q, want %q", tc.name, tc.in, tc.max, got, tc.want)
		}
	}
	if got := TailUTF8(strings.Repeat("\x80", 50)+"x", 20); len(got) != 20 {
		t.Fatalf("malformed input: expected a 20-byte cut, got %d bytes", len(got))
	}
}
