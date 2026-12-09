package web

import (
	"os"
	"strings"
	"testing"
)

// 凭证向导「确认并保存」摘要里，长 Base URL 只能在值列内折行，不能把整列撑出卡片。
func TestCredentialSummaryWrapsLongValues(t *testing.T) {
	css, err := os.ReadFile("platform.css")
	if err != nil {
		t.Fatal(err)
	}
	rule := func(selector string) string {
		start := strings.Index(string(css), selector)
		if start < 0 {
			t.Fatalf("platform.css is missing %q", selector)
		}
		body := string(css[start:])
		return body[:strings.Index(body, "}")]
	}
	for selector, wants := range map[string][]string{
		".credential-summary dl{": {"grid-template-columns:auto minmax(0,1fr)"},
		".credential-summary dt{": {"white-space:nowrap"},
		".credential-summary dd{": {"min-width:0", "overflow-wrap:anywhere"},
	} {
		got := rule(selector)
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("credential summary values must stay inside the card, missing %q in %s", want, got)
			}
		}
	}
}
