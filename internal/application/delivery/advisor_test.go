package delivery

import (
	"encoding/json"
	"testing"

	"agentflow/internal/domain"
)

func TestIssuePlannerModelConstraintsAndRSI(t *testing.T) {
	agents := []domain.AgentDefinition{{ID: "a", ProjectID: "p", Name: "前端开发"}, {ID: "b", ProjectID: "p", Name: "开发"}, {ID: "c", ProjectID: "p", Name: "测试验证"}, {ID: "d", ProjectID: "private", Name: "private"}}
	roles, build, verify := issuePlannerRoles("p", "前端", agents, map[string]bool{"a": true})
	if build != "b" || verify != "c" || len(roles) != 3 {
		t.Fatalf("bad role ranking %+v %s %s", roles, build, verify)
	}
	choices := []Choice{{ID: "safe"}}
	in := Request{}
	apply := func(raw string) bool {
		var reply map[string]any
		if err := json.Unmarshal([]byte(raw), &reply); err != nil {
			t.Fatal(err)
		}
		return applyIssueAdvice(reply, roles, choices, &in)
	}
	for _, raw := range []string{`{"workflowId":"private"}`, `{"workflowId":"safe","command":"x"}`, `{"buildRole":"a","testRole":"d"}`, `{"buildRole":"a","testRole":"c","script":"foo"}`} {
		if apply(raw) {
			t.Fatalf("accepted %s", raw)
		}
	}
	if !apply(`{"workflowId":"safe"}`) || in.WorkflowID != "safe" {
		t.Fatal("valid workflow rejected")
	}
	in.Squad = true
	if apply(`{"workflowId":"safe"}`) {
		t.Fatal("model switched mode")
	}
	if !apply(`{"buildRole":"b","testRole":"c","designRole":"a"}`) || in.DesignRole != "a" || !in.Generate || !in.Squad || in.WorkflowID != "" {
		t.Fatal("valid roles rejected")
	}
}
