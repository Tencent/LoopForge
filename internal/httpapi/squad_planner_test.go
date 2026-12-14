package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func (cl *squadClient) plan(login string, in issueLoopRequest, want int) issueLoopPreview {
	cl.t.Helper()
	data, _ := json.Marshal(in)
	r := httptest.NewRequest("POST", "http://localhost/api/issues/squad-i/loop-plan", bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://localhost")
	r.AddCookie(cl.sessions[login])
	w := httptest.NewRecorder()
	cl.api.ServeHTTP(w, r)
	if w.Code != want {
		cl.t.Fatalf("preview %d want %d %.500s", w.Code, want, w.Body.String())
	}
	var out issueLoopPreview
	if w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			cl.t.Fatal(err)
		}
	}
	return out
}

func TestSquadPlannerAssembly(t *testing.T) {
	c := newSquadClient(t)
	in := issueLoopRequest{Squad: true, Goal: "重构导入", Acceptance: "金额精度保持不变", BuildRole: "author", TestRole: "expert", AI: true}
	c.plan("reader", in, 403)
	plan := c.plan("owner", in, 200)
	if plan.Source != "fallback" || plan.Request.AI || plan.Request.Digest == "" || plan.SquadRevision != 0 || len(plan.Check.Steps) != 3 {
		t.Fatalf("preview %+v", plan)
	}
	c.call("owner", "", nil, 200)
	if len(c.view.Tasks) != 0 || c.view.Revision != 0 {
		t.Fatal("preview mutated squad")
	}
	cmd := map[string]any{"action": "assemble", "plan": plan.Request, "revision": plan.SquadRevision}
	c.call("owner", "", cmd, 400)
	req := plan.Request
	req.Confirmed = true
	cmd["plan"] = req
	c.call("writer", "", cmd, 409)
	req.Goal = "other"
	cmd["plan"] = req
	c.call("owner", "", cmd, 409)
	req.Goal = in.Goal
	cmd["plan"] = req
	c.call("owner", "", cmd, 200)
	c.call("owner", "", cmd, 409)
	if len(c.view.Tasks) != 3 || len(c.view.AgentIDs) != 2 || !slices.Contains(c.view.UserIDs, c.members["owner"]) {
		t.Fatalf("wrong team %+v", c.view.Squad)
	}
	tasks := c.view.Tasks
	if tasks[0].Status == "failed" || tasks[1].Status != "blocked" || tasks[2].AgentID != "expert" || !slices.Equal(tasks[1].DependsOn, []string{tasks[0].ID}) || !slices.Equal(tasks[2].DependsOn, []string{tasks[1].ID}) || !strings.Contains(tasks[1].Description, in.Acceptance) {
		t.Fatalf("wrong assignments %+v", tasks)
	}
	blocked := c.plan("owner", in, 200)
	if blocked.Check.Blocker == "" || blocked.Request.Digest != "" {
		t.Fatal("duplicate team allowed")
	}
	for start := time.Now(); time.Since(start) < 12*time.Second; {
		c.call("owner", "", nil, 200)
		if c.view.Tasks[0].Status == "review" {
			c.call("owner", "", map[string]any{"action": "approve", "taskId": tasks[0].ID}, 200)
			if c.view.Tasks[1].Status != "ready" || c.view.Tasks[2].Status != "blocked" {
				t.Fatal("handoff did not respect dependencies")
			}
			return
		}
		if c.view.Tasks[0].Status == "failed" {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("first job not started: %+v", c.view.Tasks[0])
}
