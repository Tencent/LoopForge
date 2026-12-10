package mcpserver

import (
	"agentflow/internal/application"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestToolContractsCoverManifest(t *testing.T) {
	for _, op := range application.PublicOperations() {
		schema := ToolInputSchema(op)
		if _, err := json.Marshal(schema); err != nil {
			t.Fatalf("%s: %v", op.Name, err)
		}
		found := false
		for path, v := range contractObject(contract["paths"]) {
			if normalizeContractPath(path) == normalizeContractPath(op.Path) && contractObject(v)[strings.ToLower(op.Method)] != nil {
				found = true
			}
		}
		if !found {
			t.Errorf("missing HTTP contract %s %s (%s)", op.Method, op.Path, op.Name)
		}
	}
}
func TestDraftContractRejectsMissingImportURLAndAcceptsRepositoryPaste(t *testing.T) {
	ops := map[string]application.Operation{}
	for _, op := range application.PublicOperations() {
		ops[op.Name] = op
	}
	if err := ValidateToolInput(ops["issues_import_tapd"], map[string]any{"body": map[string]any{"projectId": "p"}}); err == nil || !strings.Contains(err.Error(), "url") {
		t.Fatalf("missing URL accepted: %v", err)
	}
	if err := ValidateToolInput(ops["repositories_save"], map[string]any{"body": map[string]any{"projectId": "p", "url": "https://git.example.com/example/login"}}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateToolInput(ops["repositories_save"], map[string]any{"body": map[string]any{"projectId": "p", "name": "login"}}); err == nil {
		t.Fatal("repository without identity accepted")
	}
}

func TestPublicRepositoryToolSupportsGitHub(t *testing.T) {
	for _, op := range application.PublicOperations() {
		if op.Name != "repositories_save" {
			continue
		}
		if !strings.Contains(op.Description, "GitHub") || strings.Contains(op.Description, "Gongfeng") {
			t.Fatalf("misleading public tool description: %s", op.Description)
		}
		if err := ValidateToolInput(op, map[string]any{"body": map[string]any{
			"projectId": "p", "repoUrl": "https://github.com/Tencent/LoopForge", "provider": "github",
		}}); err != nil {
			t.Fatalf("public GitHub tool call rejected: %v", err)
		}
		return
	}
	t.Fatal("repositories_save is missing")
}

// A requirement can opt out of LOOP delivery only through sopMode, so the
// issues_save contract must offer it; otherwise agents cannot create one.
func TestIssueSaveContractOffersSOPMode(t *testing.T) {
	var save application.Operation
	for _, op := range application.PublicOperations() {
		if op.Name == "issues_save" {
			save = op
		}
	}
	body := contractObject(contractObject(ToolInputSchema(save)["properties"])["body"])
	found := false
	for _, part := range body["allOf"].([]any) {
		if mode, ok := contractObject(contractObject(part)["properties"])["sopMode"]; ok {
			found = true
			if !strings.Contains(fmt.Sprint(contractObject(mode)["enum"]), "none") {
				t.Fatalf("sopMode enum = %v", contractObject(mode)["enum"])
			}
		}
	}
	if !found {
		t.Fatalf("issues_save body lacks sopMode: %v", body)
	}
	for _, mode := range []string{"none", "sop", ""} {
		if err := ValidateToolInput(save, map[string]any{"body": map[string]any{"projectId": "p", "title": "t", "sopMode": mode}}); err != nil {
			t.Fatalf("sopMode %q rejected: %v", mode, err)
		}
	}
	if err := ValidateToolInput(save, map[string]any{"body": map[string]any{"projectId": "p", "title": "t", "sopMode": "off"}}); err == nil {
		t.Fatal("undocumented sopMode accepted")
	}
}

// A script node that runs tests or git commands has to start in the
// repository checkout, so the LOOP contract agents read must offer the scope.
func TestWorkflowSaveContractOffersScriptExecutionScope(t *testing.T) {
	var save application.Operation
	for _, op := range application.PublicOperations() {
		if op.Name == "workflows_save" {
			save = op
		}
	}
	schema, _ := json.Marshal(ToolInputSchema(save))
	if !strings.Contains(string(schema), `"executionScope"`) || !strings.Contains(string(schema), `"repositories"`) {
		t.Fatalf("workflows_save body lacks the script executionScope: %s", schema)
	}
	node := map[string]any{"id": "test", "name": "npm test", "type": "script", "script": "npm test", "executionScope": "repositories"}
	if err := ValidateToolInput(save, map[string]any{"body": map[string]any{"id": "wf", "name": "WF", "nodes": []any{node}, "edges": []any{}}}); err != nil {
		t.Fatalf("repository-scoped script node rejected: %v", err)
	}
	node["executionScope"] = "workspace"
	if err := ValidateToolInput(save, map[string]any{"body": map[string]any{"id": "wf", "name": "WF", "nodes": []any{node}, "edges": []any{}}}); err == nil {
		t.Fatal("undocumented executionScope accepted")
	}
}
