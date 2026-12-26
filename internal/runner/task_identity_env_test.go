package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"agentflow/internal/domain"
)

func TestHostCommandCarriesTaskIdentity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	d := &Daemon{
		cfg:             Config{DefaultWorkspaceRoot: t.TempDir()},
		client:          NewClient(server.URL),
		controls:        map[string]chan string{},
		pendingControls: map[string]string{},
	}
	t.Setenv("AGENTFLOW_RUN_ID", "inherited")
	t.Setenv("AGENTFLOW_AGENT_ID", "inherited")
	task := domain.RunnerTask{ID: "task-1", RunID: "run-1", NodeID: "node-1"}
	result := d.executeProcess(context.Background(), task, []string{"sh", "-c",
		`printf '%s|%s|%s|%s' "$AGENTFLOW_RUN_ID" "$AGENTFLOW_NODE_ID" "$AGENTFLOW_TASK_ID" "${AGENTFLOW_AGENT_ID-unset}"`},
		map[string]string{"AGENTFLOW_NODE_ID": "extra"})
	if result.status != domain.RunnerTaskSuccess || result.result != "run-1|node-1|task-1|" {
		t.Fatalf("host env = %+v", result)
	}
}
