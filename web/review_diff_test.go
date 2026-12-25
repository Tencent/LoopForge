package web

import (
	"os/exec"
	"testing"
)

func TestReviewDiffRendering(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "review_diff_test.js", "app/review-diff.js").CombinedOutput(); err != nil {
		t.Fatalf("review diff rendering: %v\n%s", err, out)
	}
}
