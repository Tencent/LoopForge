package repo

import (
	"errors"
	"strconv"
	"testing"

	"agentflow/internal/domain"
)

func TestMySQLIssueAttachmentQuotaAndRunSnapshot(t *testing.T) {
	stores, issueID := admissionMySQLStores(t)
	issue := domain.Issue{ID: issueID, ProjectID: issueID, Title: "Concurrent attachments"}
	if err := stores[0].PutIssue(issue); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores[0].DeleteIssue(issue.ID); err != nil {
			t.Errorf("delete test issue: %v", err)
		}
	})

	start := make(chan struct{})
	results := make(chan error, len(stores))
	for i, store := range stores {
		go func() {
			<-start
			_, err := store.AddIssueAttachments(issue.ID, []IssueAttachment{{
				ID: strconv.Itoa(i), Name: "prototype.html", Kind: IssueAttachmentKindHTML,
				MediaType: "text/html", Data: []byte("<p>Prototype</p>"),
			}}, 1, 1024)
			results <- err
		}()
	}
	close(start)
	first, second := <-results, <-results
	if !((first == nil && errors.Is(second, ErrIssueAttachmentCountLimit)) ||
		(second == nil && errors.Is(first, ErrIssueAttachmentCountLimit))) {
		t.Fatalf("concurrent uploads = %v and %v, want one success and one quota error", first, second)
	}
	items, err := stores[1].IssueAttachments(issue.ID)
	if err != nil || len(items) != 1 {
		t.Fatalf("stored attachments: %v, %v", items, err)
	}

	run := domain.Run{ID: issue.ID + "-run", Status: "succeeded", ExecutionContext: domain.TelemetryContext{IssueID: issue.ID}}
	if err := stores[0].PutRun(run); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stores[0].DeleteRun(run.ID); err != nil {
			t.Errorf("delete test run: %v", err)
		}
	})
	if deleted, err := stores[1].DeleteIssueAttachment(issue.ID, items[0].ID); err != nil || !deleted {
		t.Fatalf("delete original attachment: %v, %v", deleted, err)
	}
	asset, err := stores[1].RunIssueAsset(run.ID, items[0].ID, false)
	if err != nil || string(asset.Data) != "<p>Prototype</p>" {
		t.Fatalf("frozen attachment after deletion: %v, %v", asset, err)
	}
}
