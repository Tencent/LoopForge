package repo

import (
	"encoding/json"
	"testing"

	"agentflow/internal/domain"
)

func TestHasProjectWorkflow(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	const project = "hint-project"
	const id = "hint-template"
	if err := st.PutGenericTemplate(GenericTemplate{Workflow: domain.WorkflowDefinition{ID: id, Name: "Template"}}); err != nil {
		t.Fatal(err)
	}
	add := func(key, payloadID string) {
		t.Helper()
		v := domain.WorkflowDefinition{ID: payloadID, Name: "Project workflow", ProjectID: project}
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.DB.Table(workflowRow{}.TableName()).Create(map[string]any{"id": key, "name": v.Name, "payload": string(raw)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	add(id, id)
	add("mismatch", "wrong-id")
	if st.HasProjectWorkflow(project) || st.HasProjectWorkflow("") {
		t.Fatal("orphaned or reserved definition counted")
	}
	add("custom", "custom")
	if !st.HasProjectWorkflow(project) || st.HasProjectWorkflow("unrelated") {
		t.Fatal("project hint does not match stored definition")
	}
}
