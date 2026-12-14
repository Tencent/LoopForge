package workspaceview

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"agentflow/internal/domain"
)

func TestReadProjectsOnlyVisibleFiles(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"notes.txt", ".env", ".env.prod", ".env.example"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("visible text"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(op, path string) map[string]any {
		t.Helper()
		response, err := Read(context.Background(), root, &domain.RunnerWorkspaceRequest{Operation: op, Path: path, Query: "visible"})
		if err != nil {
			t.Fatal(err)
		}
		return response.(map[string]any)
	}
	tree := read(domain.RunnerWorkspaceOperationTree, "")
	entries := tree["entries"].([]Entry)
	if len(entries) != 2 || tree["truncated"] != false {
		t.Fatalf("unexpected tree: %v", tree)
	}
	hits := read(domain.RunnerWorkspaceOperationSearch, "")["results"].([]SearchResult)
	if len(hits) != 2 {
		t.Fatalf("search and tree visibility differ: %v", hits)
	}
	for _, hit := range hits {
		if hit.Path != "notes.txt" && hit.Path != ".env.example" {
			t.Fatalf("unexpected file: %s", hit.Path)
		}
		file := read(domain.RunnerWorkspaceOperationFile, hit.Path)
		if file["content"] != "visible text" || file["sha256"] == "" || file["sha256"] == nil {
			t.Fatalf("incomplete file: %v", file)
		}
	}
	for _, bad := range []domain.RunnerWorkspaceRequest{
		{Operation: domain.RunnerWorkspaceOperationFile, Path: ".env"},
		{Operation: domain.RunnerWorkspaceOperationFile, Path: "../notes.txt"},
		{Operation: domain.RunnerWorkspaceOperationSearch, Query: "单"},
		{Operation: domain.RunnerWorkspaceOperationRestore},
	} {
		if _, err := Read(context.Background(), root, &bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
