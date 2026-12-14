package repo

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestPublishWorkflowRejectsOverlongNodeID(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.PutSandbox(domain.SandboxProfile{ID: "node-id-native", Name: "Native", Driver: "native"}); err != nil {
		t.Fatal(err)
	}

	workflow := func(id, nodeID string) domain.WorkflowDefinition {
		return domain.WorkflowDefinition{
			ID: id, Name: "Node id length", Status: "draft", Version: 1, Revision: 1,
			SandboxProfileID: "node-id-native",
			Nodes:            []domain.WorkflowNode{{ID: nodeID, Name: "实施", Type: "script", ScriptLanguage: "shell", Script: "true"}},
		}
	}

	long := strings.Repeat("n", domain.MaxWorkflowNodeIDLength+1)
	if err := s.PutWorkflow(workflow("wf-node-id-long", long)); err != nil {
		t.Fatalf("saving the draft must keep working: %v", err)
	}
	if _, err := s.PublishWorkflow("wf-node-id-long"); err == nil || !strings.Contains(err.Error(), "64") {
		t.Fatalf("publishing an overlong node id err = %v, want a 64-character limit", err)
	}

	boundary := strings.Repeat("n", domain.MaxWorkflowNodeIDLength)
	if err := s.PutWorkflow(workflow("wf-node-id-boundary", boundary)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishWorkflow("wf-node-id-boundary"); err != nil {
		t.Fatalf("a node id at the storage width must publish: %v", err)
	}
}
func TestRunArtifactKeepsFullMultibyteNodeID(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	nodeID := strings.Repeat("节", domain.MaxWorkflowNodeIDLength)
	run := domain.Run{
		ID: "run-node-id-cn", Status: "succeeded",
		Nodes:     map[string]*domain.NodeRun{nodeID: {NodeID: nodeID, Status: "succeeded"}},
		Artifacts: []domain.Artifact{{ID: "art-node-id-cn", NodeID: nodeID, Name: "report", Path: "report.md", Content: "ok", Size: 2}},
	}
	if err := s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	stored, ok := s.Run("run-node-id-cn")
	if !ok || len(stored.Artifacts) != 1 {
		t.Fatalf("run artifacts = %#v (ok=%v)", stored.Artifacts, ok)
	}
	if got := stored.Artifacts[0].NodeID; got != nodeID {
		t.Fatalf("artifact node id = %d characters, want the full %d-character id", len([]rune(got)), domain.MaxWorkflowNodeIDLength)
	}
}
