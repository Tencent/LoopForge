package domain

import (
	"strings"
	"testing"
)

func TestValidateWorkflowDAGRejectsNodeIDLongerThanStorageWidth(t *testing.T) {
	workflow := func(id string) WorkflowDefinition {
		return WorkflowDefinition{Nodes: []WorkflowNode{{ID: id, Name: "实施"}}}
	}

	boundary := strings.Repeat("n", MaxWorkflowNodeIDLength)
	if err := ValidateWorkflowDAG(workflow(boundary)); err != nil {
		t.Fatalf("node id at the storage width must pass: %v", err)
	}

	err := ValidateWorkflowDAG(workflow(boundary + "n"))
	if err == nil || !strings.Contains(err.Error(), "64") {
		t.Fatalf("overlong node id err = %v, want a 64-character limit", err)
	}
}

func TestWorkflowNodeIDLimitCountsCharactersNotBytes(t *testing.T) {
	id := strings.Repeat("节", MaxWorkflowNodeIDLength)
	if err := ValidateWorkflowDAG(WorkflowDefinition{Nodes: []WorkflowNode{{ID: id}}}); err != nil {
		t.Fatalf("%d multi-byte characters must fit: %v", MaxWorkflowNodeIDLength, err)
	}
	if err := ValidateWorkflowDAG(WorkflowDefinition{Nodes: []WorkflowNode{{ID: id + "点"}}}); err == nil {
		t.Fatal("an overlong multi-byte node id must be rejected")
	}
}
