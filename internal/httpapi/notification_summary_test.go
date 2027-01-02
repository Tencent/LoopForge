package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestNotificationDeliverySummaryMCP(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(domain.Project{ID: "summary", Name: "Summary", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	for i := 0; i < 105; i++ {
		row := domain.NotificationDelivery{ID: fmt.Sprintf("msg-%d", i), ProjectID: "summary", RunID: "run", BotID: "bot", Status: "failed", EventType: "failed", TargetType: "group", TargetName: "Test group", CreatedAt: now.Add(time.Duration(i) * time.Second), Content: "hidden-content", LastError: "hidden-token", Attempts: 3}
		switch {
		case i == 0:
			row.TargetName = "hidden-person"
			row.TargetType = "single"
		case i == 2:
			row.ProjectID = "other"
		case i == 3:
			row.BotID = "other"
		case i == 4:
			row.RunID = "other"
		case i >= 5:
			row.Status = "sent"
			row.SentAt = &now
		}
		if err := f.s.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	q := map[string]string{"projectId": "summary", "runId": "run", "botId": "bot", "status": "failed", "limit": "1"}
	query := func(want int) ([]map[string]any, bool) {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "notification_deliveries_list", "arguments": map[string]any{"query": q}}}, true)
		if strings.Contains(rec.Body.String(), "hidden-") {
			t.Fatal("private notification details exposed")
		}
		var rpc struct {
			Result struct {
				Content struct {
					Status int
					Data   struct {
						Items   []map[string]any
						HasMore bool
					}
				} `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rpc); err != nil || rpc.Result.Content.Status != want {
			t.Fatalf("summary %d: %s", want, rec.Body.String())
		}
		return rpc.Result.Content.Data.Items, rpc.Result.Content.Data.HasMore
	}
	if rows, more := query(200); len(rows) != 1 || rows[0]["id"] != "msg-1" || rows[0]["targetName"] != "Test group" || rows[0]["reason"] == nil || !more {
		t.Fatalf("first %v more=%v", rows, more)
	}
	q["offset"] = "1"
	if rows, more := query(200); len(rows) != 1 || rows[0]["id"] != "msg-0" || rows[0]["targetName"] != nil || more {
		t.Fatalf("second %v more=%v", rows, more)
	}
	q["since"] = now.Add(time.Second).Format(time.RFC3339)
	if rows, _ := query(200); len(rows) != 0 {
		t.Fatalf("since not applied: %v", rows)
	}
	q["since"] = "invalid"
	query(400)
	delete(q, "since")
	q["limit"] = "101"
	query(400)
	q["limit"] = "1"
	q["status"] = "bad"
	query(400)
	q["status"] = "sent"
	q["offset"] = "0"
	if rows, _ := query(200); len(rows) != 1 || rows[0]["sentAt"] == nil {
		t.Fatalf("sentAt missing: %v", rows)
	}
	if err := f.s.PutUser(domain.User{LoginName: "outsider"}); err != nil {
		t.Fatal(err)
	}
	f.user, _ = f.s.UserByLoginName("outsider")
	query(403)
}
