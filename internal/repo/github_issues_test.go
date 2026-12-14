package repo

import (
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestGitHubPullKeepsReviewBaseAndLocalEdits(t *testing.T) {
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err = st.PutProject(domain.Project{ID: "p", Name: "Sample"}); err != nil {
		t.Fatal(err)
	}
	stamp := time.Now().UTC().Truncate(time.Second)
	pull := func(title, body string, n int, closed bool) error {
		state := "open"
		if closed {
			state = "closed"
		}
		v := domain.Issue{ID: "gh-r-7", Number: 7, Source: "github", Status: "todo", RepositoryID: "r", ProjectID: "p", Title: title, Description: body,
			ExternalRef: &domain.ExternalRef{Source: "github", ExternalID: "82", ExternalIID: 7, ExternalState: state, SourceContentHash: domain.TrackerBodyHash(title, body), ProviderUpdatedAt: stamp.Add(time.Duration(n) * time.Second)}}
		return st.PutSyncedIssue(v)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	get := func() domain.Issue {
		t.Helper()
		v, ok := st.Issue("gh-r-7")
		if !ok {
			t.Fatal("issue missing")
		}
		return v
	}
	must(pull("Initial", "body", 1, false))
	v := get()
	v.ExternalRef.SourceContentHash = fmt.Sprintf("%x", sha256.Sum256([]byte(v.Description)))
	v.Title = "Local"
	must(st.PutIssue(v))
	must(pull("Initial", "body", 2, false))
	v = get()
	if v.Title != "Local" || v.ExternalRef.SourceContentHash != domain.TrackerBodyHash("Initial", "body") {
		t.Fatal("lost legacy local title")
	}
	v.Description = "current"
	v.ReferenceRepositoryIDs = []string{"reference"}
	must(st.PutIssue(v))
	must(pull("Remote", "new", 3, false))
	v = get()
	if v.Title != "Local" || v.Description != "current" || v.ExternalRef.SourceContentHash != domain.TrackerBodyHash("Initial", "body") || len(v.ReferenceRepositoryIDs) != 1 {
		t.Fatal("lost merge base or local edits")
	}
	must(pull("Local", "current", 4, false))
	must(pull("Updated", "updated", 5, false))
	must(pull("old", "stale", 2, true))
	if got := get(); got.Title != "Updated" || got.Description != "updated" || got.Status != "todo" {
		t.Fatal("stale result")
	}
	must(pull("Updated", "updated", 6, true))
	if got := get(); got.Status != "closed" || got.CloseSource != "external" {
		t.Fatal("external close")
	}
}
