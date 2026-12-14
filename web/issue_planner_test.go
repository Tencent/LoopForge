package web

import (
	"os/exec"
	"testing"
)

func TestIssuePlanReview(t *testing.T) {
	if out, err := exec.Command("node", "issue_planner_test.js").CombinedOutput(); err != nil {
		t.Fatalf("issue_planner_test.js failed: %v\n%s", err, out)
	}
}
