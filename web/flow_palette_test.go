package web

import (
	"os"
	"os/exec"
	"testing"
)

func TestFlowDesignerControls(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is required in CI")
		}
		t.Skip("node not installed")
	}
	for _, script := range []string{"flow_palette_test.js", "flow_viewport_test.js"} {
		t.Run(script, func(t *testing.T) {
			if out, err := exec.Command(node, script).CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}
