package engine

import (
	"context"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestStartRejectsOverlongNodeIDBeforeStorage(t *testing.T) {
	e, _ := cvEEngine(t)
	long := strings.Repeat("n", domain.MaxWorkflowNodeIDLength+1)
	wf := domain.WorkflowDefinition{
		ID: "wf-long-node", Name: "Long node", Status: "published", Version: 1, Revision: 1,
		SandboxProfileID: "test-native",
		Nodes:            []domain.WorkflowNode{{ID: long, Name: "实施", Type: "script", ScriptLanguage: "shell", Script: "true"}},
	}
	_, err := e.startWorkflowDefinition(context.Background(), wf, "input", nil, domain.TelemetryContext{}, false)
	if err == nil {
		t.Fatal("an overlong node id must be rejected before storage")
	}
	if !strings.Contains(err.Error(), "64") {
		t.Fatalf("err = %v, want the 64-character limit message", err)
	}
	if strings.Contains(err.Error(), "1406") || strings.Contains(err.Error(), "Data too long") {
		t.Fatalf("storage error leaked instead of a validation message: %v", err)
	}
}
