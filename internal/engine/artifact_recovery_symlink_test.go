package engine

import (
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

func TestRecoverMisplacedArtifactsRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(workspace, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "nested", "deliverable.md"), []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "out")); err != nil {
		t.Fatal(err)
	}
	node := domain.WorkflowNode{ArtifactOutputs: []domain.ArtifactContract{{Name: "deliverable", Path: "out/deliverable.md", Required: true}}}
	if got := recoverMisplacedArtifacts(workspace, "", node); len(got) != 0 {
		t.Fatalf("recovered through a symlink: %v", got)
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("wrote outside the workspace: %v %v", entries, err)
	}
}

func TestRecoverMisplacedArtifactsSkipsSymlinkSourcesAndDestinations(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(workspace, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "existing.md"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(workspace, "secret.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "existing.md"), filepath.Join(workspace, "out", "existing.md")); err != nil {
		t.Fatal(err)
	}
	node := domain.WorkflowNode{ArtifactOutputs: []domain.ArtifactContract{
		{Name: "secret", Path: "out/secret.md"},
		{Name: "existing", Path: "out/existing.md"},
	}}
	if got := recoverMisplacedArtifacts(workspace, "", node); len(got) != 0 {
		t.Fatalf("recovered via symlink: %v", got)
	}
	if _, err := os.Lstat(filepath.Join(workspace, "out", "secret.md")); !os.IsNotExist(err) {
		t.Fatalf("symlink source was copied into the workspace: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(outside, "existing.md")); err != nil || string(data) != "old" {
		t.Fatalf("symlink destination changed: %q %v", data, err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 2 {
		t.Fatalf("unexpected files outside workspace: %v", entries)
	}
}

func TestRecoverMisplacedArtifactsRejectsSymlinkedSourceDirectory(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	host := filepath.Join(root, "host")
	outside := filepath.Join(root, "outside")
	for _, dir := range []string{workspace, host, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "deliverable.md"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(host, "out")); err != nil {
		t.Fatal(err)
	}
	node := domain.WorkflowNode{ArtifactOutputs: []domain.ArtifactContract{{Name: "deliverable", Path: "out/deliverable.md", Required: true}}}
	if got := recoverMisplacedArtifacts(workspace, host, node); len(got) != 0 {
		t.Fatalf("recovered through a symlinked source directory: %v", got)
	}
	if _, err := os.Lstat(filepath.Join(workspace, "out", "deliverable.md")); !os.IsNotExist(err) {
		t.Fatalf("outside file was copied into the workspace: %v", err)
	}
}
