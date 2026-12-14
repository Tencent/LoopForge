package web

import (
	"os/exec"
	"testing"
)

// English mode must not leak the Chinese "独立运行" label for a run without a
// requirement; see web/run_breadcrumb_lang_test.js.
func TestRunBreadcrumbStandaloneLabelIsLocalized(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	out, err := exec.Command(node, "run_breadcrumb_lang_test.js").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
