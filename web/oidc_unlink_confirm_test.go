package web

import (
	"os/exec"
	"testing"
)

// The profile popover and the login page both unlink through a confirm dialog;
// these two scripts pin that neither deletes before the person says yes.
func TestOIDCUnlinkAsksFirst(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	for _, tc := range []struct {
		name   string
		script string
		source string
	}{
		{"login page", "oidc_unlink_confirm_test.js", "login.js"},
		{"profile popover", "oidc_bind_unlink_confirm_test.js", "app/workbench.js"},
	} {
		if out, err := exec.Command(node, tc.script, tc.source).CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", tc.name, err, out)
		}
	}
}
