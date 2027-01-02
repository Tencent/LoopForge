package tracker

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"agentflow/internal/domain"
)

func TestImportTAPDStoryMapsStatusByWorkspaceAndWorkitemType(t *testing.T) {
	for _, tc := range []struct{ workspace, category, response, want string }{
		{"10000001", "1110000000000000001", `{"status":1,"data":{"status_4":"待评审"}}`, "in_review"},
		{"10000001", "1110000000000000002", `{"status":1,"data":{"status_4":"已完成"}}`, "done"},
		{"10000002", "1110000000000000001", `{"status":1,"data":{"status_4":"已完成"}}`, "done"},
		{"10000003", "1110000000000000001", `{"status":1,"data":{}}`, "backlog"},
		{"10000004", "1110000000000000001", `{"status":0,"data":{"status_4":"已完成"}}`, "backlog"},
		{"10000005", "1110000000000000001", "unsupported tool", "backlog"},
		{"10000006", "1110000000000000001", `{"status_4":"待评审"}`, "in_review"},
		{"10000007", "1110000000000000001", `{"status":"1","data":{"status_4":"实现中","other":42}}`, "in_progress"},
		{"10000008", "1110000000000000001", `{"status":1,"data":{"status_4":"待验收"}}`, "backlog"},
	} {
		t.Run(tc.workspace+"/"+tc.category, func(t *testing.T) {
			gateway := mockTAPDGatewayResponse(t, func(params json.RawMessage) string {
				var req struct {
					Arguments struct {
						Tool string         `json:"tool_name"`
						Args map[string]any `json:"tool_args"`
					} `json:"arguments"`
				}
				if err := json.Unmarshal(params, &req); err != nil {
					t.Error(err)
					return ""
				}
				args := req.Arguments.Args
				if args["workspace_id"] != tc.workspace {
					t.Errorf("wrong workspace: %v", args)
				}
				switch req.Arguments.Tool {
				case "stories_get":
					if !strings.Contains(fmt.Sprint(args["fields"]), "workitem_type_id") {
						t.Error("missing category field")
					}
					return fmt.Sprintf(`{"data":[{"id":"2001","name":"story","status":"status_4","workitem_type_id":%q}]}`, tc.category)
				case "workflows_status_map_get":
					if args["system"] != "story" || args["workitem_type_id"] != tc.category {
						t.Errorf("wrong workflow: %v", args)
					}
					return tc.response
				default:
					t.Errorf("unexpected tool %s", req.Arguments.Tool)
					return ""
				}
			})
			defer gateway.Close()
			svc := NewService()
			svc.Configure(domain.SyncConfig{TAPDMCPURL: gateway.URL})
			store := &memIssueStore{projects: map[string]domain.Project{"dp": {ID: "dp"}}}
			url := "https://tapd.example.com/tapd_fe/" + tc.workspace + "/story/detail/2001"
			issue, err := svc.ImportTAPDStory(store, "dp", url, 0)
			if err != nil {
				t.Fatal(err)
			}
			stored, ok := store.Issue(issue.ID)
			if !ok || issue.Status != tc.want || stored.Status != tc.want || stored.ExternalRef == nil || stored.ExternalRef.ExternalState != "status_4" {
				t.Fatalf("want %s with raw status_4, got %+v", tc.want, stored)
			}
			stored.Status = "in_progress"
			store.issues[issue.ID] = stored
			updated, err := svc.ImportTAPDStory(store, "dp", url, 0)
			if err != nil || updated.Status != "in_progress" {
				t.Fatalf("reimport changed local status: %q, err=%v", updated.Status, err)
			}
		})
	}
}

func TestTAPDPoolCachesWorkflowLookups(t *testing.T) {
	var success, failed atomic.Int32
	gateway := mockTAPDGatewayResponse(t, func(params json.RawMessage) string {
		var req struct {
			Arguments struct {
				Tool string         `json:"tool_name"`
				Args map[string]any `json:"tool_args"`
			}
		}
		if err := json.Unmarshal(params, &req); err != nil {
			t.Error(err)
			return ""
		}
		switch req.Arguments.Tool {
		case "stories_get":
			return `{"data":[
				{"id":"1","name":"a","status":"Status_4","workitem_type_id":1110000000000000001},
				{"id":"2","name":"b","status":"status_4","workitem_type_id":"1110000000000000001"},
				{"id":"3","name":"c","status":"status_4","workitem_type_id":0},
				{"id":"4","name":"d","status":"status_4"}
			]}`
		case "bugs_get":
			return `{"data":[]}`
		case "workflows_status_map_get":
			if category, ok := req.Arguments.Args["workitem_type_id"]; ok {
				if category != "1110000000000000001" {
					t.Errorf("unexpected category %v", category)
				}
				success.Add(1)
				return `{"status_4":"待评审"}`
			}
			failed.Add(1)
			return `{"status":0}`
		}
		t.Errorf("unexpected tool %s", req.Arguments.Tool)
		return ""
	})
	defer gateway.Close()
	store := &memIssueStore{projects: map[string]domain.Project{"dp": {ID: "dp"}}}
	pool := tapdPool{ProjectID: "dp", WorkspaceID: "10000001", IterationID: "1"}
	n, err := NewService().pullTAPDPool(NewMCPClient(gateway.URL, nil), store, pool, map[string]bool{})
	if err != nil || n != 4 || success.Load() != 1 || failed.Load() != 1 {
		t.Fatalf("count=%d err=%v successful calls=%d failed calls=%d", n, err, success.Load(), failed.Load())
	}
	for id, want := range map[string]string{"1": "in_review", "2": "in_review", "3": "backlog", "4": "backlog"} {
		if got, ok := store.Issue("tapd-" + id); !ok || got.Status != want {
			t.Errorf("story %s status=%q want %q", id, got.Status, want)
		}
	}
}
