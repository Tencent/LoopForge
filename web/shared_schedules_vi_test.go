package web

import (
	"os/exec"
	"testing"
)

func TestSharedSchedulesVietnameseLabels(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "shared_schedules_vi_test.js").CombinedOutput(); err != nil {
		t.Fatalf("shared schedule localization: %v\n%s", err, out)
	}
}
