package httpapi

import (
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func TestCloneAgentMCPServersKeepsUploadedTree(t *testing.T) {
	store, _ := newMCPCloneTestServer(t)
	workspace := t.TempDir()
	eng := engine.New(store, runtime.NewManager(workspace))
	h := New(store, eng, tracker.NewService(), "", "")
	if err := store.PutMCPServer(domain.MCPServerDefinition{
		ID: "tools", Name: "Tools", Scope: "project", ProjectID: "source", Transport: "stdio", Command: "bin/start",
	}); err != nil {
		t.Fatal(err)
	}
	const data = "\x00\xff\x01"
	zip := zipBytes(t, map[string]string{"bin/start": "#!/bin/sh\n", "assets/data": data}, map[string]fs.FileMode{"bin/start": 0o755})
	rec := requestMultipart(t, h, http.MethodPost, "/api/mcp-servers/tools/files", func(w *multipart.Writer) {
		addFilePart(w, "files", "tools.zip", zip)
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	if err := store.PutAgent(domain.AgentDefinition{ID: "role", Name: "Role", ProjectID: "source", MCPServers: []string{"tools"}}); err != nil {
		t.Fatal(err)
	}
	clone := func() domain.AgentDefinition {
		return requestJSON[domain.AgentDefinition](t, h, http.MethodPost, "/api/agents/role/clone", map[string]string{
			"id": "copy", "name": "Copy", "projectId": "target",
		}, http.StatusCreated)
	}
	assets := eng.RoleAssets(clone(), "target", 0)
	if len(assets.MCPServers) != 1 || len(assets.MCPServers[0].FileRefs) != 2 || assets.MCPServers[0].ProjectID != "target" {
		t.Fatalf("invalid cloned MCP: %+v", assets.MCPServers)
	}
	if err := runtime.ProvisionMCPAssets(t.Context(), nil, workspace, assets, nil); err != nil {
		t.Fatal(err)
	}
	id := assets.MCPServers[0].ID
	got, err := os.ReadFile(filepath.Join(workspace, ".agentflow", "mcp", id, "assets/data"))
	if err != nil || string(got) != data {
		t.Fatalf("cloned binary: %q, %v", got, err)
	}
	if refs := store.MCPFileRefs(id); len(refs) != 2 || refs[1].Path != "bin/start" || refs[1].Mode != 0o755 {
		t.Fatalf("missing executable: %+v", refs)
	}
	if err := store.PutMCPFiles(id, []repo.SkillFileInput{{Path: "bin/start", Content: []byte("custom")}}); err != nil {
		t.Fatal(err)
	}
	clone()
	if data, _ := store.MCPFileContent(id, "bin/start"); string(data) != "custom" {
		t.Fatal("repeated clone replaced the target's files")
	}
}

func TestCloneAgentMCPServersRollsBackIncompleteTree(t *testing.T) {
	store, catalog := newMCPCloneTestServer(t)
	for _, id := range []string{"complete", "partial"} {
		source := domain.MCPServerDefinition{ID: id, Name: id, Scope: "project", ProjectID: "source", Transport: "stdio", Command: "start"}
		if err := store.PutMCPServer(source); err != nil {
			t.Fatal(err)
		}
		if err := store.PutMCPFiles(id, []repo.SkillFileInput{{Path: "start", Content: []byte("start")}}); err != nil {
			t.Fatal(err)
		}
	}
	partial, _ := store.MCPServer("partial")
	partial.FileRefs = append(partial.FileRefs, domain.MCPFileRef{Path: "missing.txt"})
	if err := store.PutMCPServer(partial); err != nil {
		t.Fatal(err)
	}
	_, err := catalog.cloneAgentMCPServers([]string{"complete", "partial"}, "target", 0, func(id string) bool { return id == "source" })
	if err == nil || !strings.Contains(err.Error(), "missing.txt") {
		t.Errorf("expected an error identifying the missing file, got %v", err)
	}
	for _, id := range []string{"complete", "partial"} {
		target := mcpInstallID("clone-"+id, "project", "target")
		if _, ok := store.MCPServer(target); ok || len(store.MCPFileRefs(target)) != 0 {
			t.Errorf("partial batch left %s in target", target)
		}
	}
}
