package web

import (
	"os"
	"strings"
	"testing"
)

// 编辑需求弹窗两列布局中，长仓库名不能撑开左列挤压右侧「继续开发分支」。
func TestIssueModalFormGridColumnsCanShrink(t *testing.T) {
	css, err := os.ReadFile("platform.css")
	if err != nil {
		t.Fatal(err)
	}
	const ruleSelector = ".form-grid{"
	start := strings.Index(string(css), ruleSelector)
	if start < 0 {
		t.Fatalf("platform.css is missing %q", ruleSelector)
	}
	rule := string(css[start:])
	rule = rule[:strings.Index(rule, "}")]
	if !strings.Contains(rule, "grid-template-columns:minmax(0,1fr) minmax(0,1fr)") {
		t.Fatalf(".form-grid must use shrinkable minmax(0,1fr) columns: %s", rule)
	}
	if !strings.Contains(string(css), ".form-grid>*{min-width:0}") {
		t.Fatal("platform.css must reset min-width on .form-grid children")
	}

	v4, err := os.ReadFile("product-v4.css")
	if err != nil {
		t.Fatal(err)
	}
	if body := cssRuleBody(t, string(v4), ".repo-checks"); !strings.Contains(body, "min-width:0") {
		t.Fatalf(".repo-checks must allow shrinking inside the grid: %s", body)
	}
}
