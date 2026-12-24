package notification

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestWaitingReminderHidesVerificationScript(t *testing.T) {
	for _, mode := range []string{"new", "queued before upgrade", "no public URL", "approved during send"} {
		t.Run(mode, func(t *testing.T) {
			svc, provider, bot, run := serviceFixture(t)
			if err := svc.Store.DB.Where("run_id = ?", run.ID).Delete(&domain.NotificationDelivery{}).Error; err != nil {
				t.Fatal(err)
			}
			if err := svc.Store.PutProject(domain.Project{ID: bot.ProjectID, Key: "DEV", Name: "Project"}); err != nil {
				t.Fatal(err)
			}
			issue := domain.Issue{ID: "issue-1", ProjectID: bot.ProjectID, Number: 1, Title: "更新命令行工具\n[other](https://untrusted.example/) " + domain.NotificationURLMarker}
			if err := svc.Store.PutIssue(issue); err != nil {
				t.Fatal(err)
			}
			run.ID = "test-reminder"
			run.ExecutionContext.IssueID = issue.ID
			run.WorkflowSnapshot.Nodes[0].Name = "独立评审"
			n := run.Nodes["n"]
			n.GateResult = &domain.GateResult{Decision: "pass", Summary: "评审通过，零阻断"}
			n.Error = fmt.Sprintf("verification check command %q: exit status 1 (repo 存在未暂存的修改，请核对后重新评审)", "set -eu\npython3 - <<'PY'\n"+strings.Repeat("print('缺少评审报告')\n", 150)+"PY")
			run.Events[0].Message = "raw waiting event"
			if err := svc.Store.PutRun(run); err != nil {
				t.Fatal(err)
			}
			items, err := svc.Store.NotificationDeliveries(bot.ProjectID)
			if err != nil {
				t.Fatal(err)
			}
			d := requireDeliveryEvent(t, items, domain.NotificationEventWaitingReminder)
			if !strings.Contains(d.Content, "DEV-1") || strings.Contains(d.Content, "python3") || !strings.Contains(d.Content, "存在未暂存的修改") || strings.Count(d.Content, domain.NotificationURLMarker) != 1 {
				t.Fatalf("outbox: %q", d.Content)
			}
			if ok, err := svc.ProcessOne(t.Context()); err != nil || !ok || provider.sent != 1 {
				t.Fatal(ok, err)
			}
			updates := map[string]any{"next_attempt_at": time.Now().UTC().Add(-time.Second)}
			switch mode {
			case "queued before upgrade":
				updates["content"] = "该节点已等待人工处理至少 1 小时。\n\n" + n.Error
			case "no public URL":
				svc.PublicURL = ""
			case "approved during send":
				provider.onSessions = func() {
					n.Status = "succeeded"
					if err := svc.Store.PutRun(run); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := svc.Store.DB.Model(&d).Updates(updates).Error; err != nil {
				t.Fatal(err)
			}
			if ok, err := svc.ProcessOne(t.Context()); !ok || err != nil {
				t.Fatal(ok, err)
			}
			if mode == "approved during send" {
				if provider.sent != 1 {
					t.Fatal("stale reminder delivered")
				}
				return
			}
			if provider.sent != 2 {
				t.Fatalf("sent %d messages", provider.sent)
			}
			body := provider.content
			for _, want := range []string{"### 待办提醒 · DEV-1", "需求：更新命令行工具", "当前节点：独立评审", "至少 1 小时", "存在未暂存的修改"} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %s: %s", want, body)
				}
			}
			for _, bad := range []string{"python3", "verification", "set -eu", "缺少评审报告", "评审通过", "raw waiting event", "https://untrusted", domain.NotificationURLMarker} {
				if strings.Contains(body, bad) {
					t.Errorf("unexpected %s: %s", bad, body)
				}
			}
			if mode == "no public URL" {
				if strings.Contains(body, "](") || !strings.Contains(body, "请在平台运行记录中查看") {
					t.Fatal(body)
				}
			} else if strings.Count(body, "https://") != 1 || !strings.Contains(body, "[查看详情](https://platform.example/#/runs/test-reminder)") {
				t.Fatal(body)
			}
		})
	}
}
