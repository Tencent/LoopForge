package web

import (
	"os/exec"
	"testing"
)

func TestLoopImportPackage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "loop_import_test.js").CombinedOutput(); err != nil {
		t.Fatalf("import package: %v\n%s", err, out)
	}
}
