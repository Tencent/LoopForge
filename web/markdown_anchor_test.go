package web

import (
	"os/exec"
	"testing"
)

func TestMarkdownHeadingAnchorsAndInternalLinks(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "markdown_anchor_test.js", appBundlePath(t)).CombinedOutput(); err != nil {
		t.Fatalf("markdown anchors: %v\n%s", err, out)
	}
}
