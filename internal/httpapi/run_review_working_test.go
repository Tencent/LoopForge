package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestWorkingReviewHTTPSeparatesScopesAndPinsPages(t *testing.T) {
	f, run, _, head := targetReviewFixture(t)
	root, reason := f.e.LocalRunWorkspace(run)
	if reason != "" {
		t.Fatal(reason)
	}
	dir := filepath.Join(root, "app")
	mustWriteWorkspaceFile(t, filepath.Join(dir, "ours.go"), "staged version\n")
	mustRunWorkspaceGit(t, dir, "add", "ours.go")
	mustWriteWorkspaceFile(t, filepath.Join(dir, "ours.go"), "unstaged version\n")
	mustWriteWorkspaceFile(t, filepath.Join(dir, "new.go"), "new file\n")
	path := "/api/runs/" + run.ID + "/workspace/diff?base=working"
	read := func(query string) workingSection {
		t.Helper()
		rec := cvBRequest(t, f, http.MethodGet, path+query, nil, true)
		var data struct {
			Base, Scope  string
			Repositories []workingSection
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &data) != nil || data.Base != "working" || len(data.Repositories) != 1 {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
		return data.Repositories[0]
	}
	staged := read("&scope=staged&maxBytes=32")
	if staged.Problem != "" || staged.HeadSHA != head || staged.State == "" || staged.NextOffset == 0 {
		t.Fatal(staged)
	}
	page := "&scope=staged&repositoryId=repo-a&offset=" + strconv.Itoa(staged.NextOffset) + "&headSha=" + head + "&state=" + staged.State
	more := read(page)
	full := read("&scope=staged")
	if staged.Diff+more.Diff != full.Diff || !strings.Contains(full.Diff, "+staged version") || strings.Contains(full.Diff, "unstaged version") {
		t.Fatal("incorrect staged result", full)
	}
	unstaged := read("&scope=unstaged")
	if unstaged.Problem != "" || !strings.Contains(unstaged.Diff, "+unstaged version") || !strings.Contains(unstaged.Diff, "new.go") {
		t.Fatal(unstaged)
	}
	firstUnstaged := read("&scope=unstaged&maxBytes=32")
	if firstUnstaged.NextOffset == 0 {
		t.Fatal("unstaged diff did not paginate")
	}
	unstagedPage := "&scope=unstaged&repositoryId=repo-a&offset=" + strconv.Itoa(firstUnstaged.NextOffset) + "&headSha=" + head + "&state=" + firstUnstaged.State
	mustWriteWorkspaceFile(t, filepath.Join(dir, "ours.go"), "changed during review\n")
	changed := read("&scope=unstaged")
	if changed.State == unstaged.State {
		t.Fatal("working state did not change")
	}
	if rec := cvBRequest(t, f, http.MethodGet, path+unstagedPage, nil, true); rec.Code != http.StatusConflict {
		t.Fatal("stale unstaged page accepted", rec.Code)
	}
	mustWriteWorkspaceFile(t, filepath.Join(dir, "ours.go"), "changed and staged\n")
	mustRunWorkspaceGit(t, dir, "add", "ours.go")
	if rec := cvBRequest(t, f, http.MethodGet, path+page, nil, true); rec.Code != http.StatusConflict {
		t.Fatal("stale page accepted", rec.Code, rec.Body.String())
	}
	if rec := cvBRequest(t, f, http.MethodGet, path+"&scope=unstaged&repositoryId=other", nil, true); rec.Code != http.StatusNotFound {
		t.Fatal(rec.Code)
	}
	if rec := cvBRequest(t, f, http.MethodGet, path+"&scope=unstaged&offset=12", nil, true); rec.Code != http.StatusBadRequest {
		t.Fatal(rec.Code)
	}
	if rec := cvBRequest(t, f, http.MethodGet, path+"&scope=unstaged", nil, false); rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Fatal("unauthorized review", rec.Code)
	}
}

func TestWorkingReviewRejectsStaleApprovalHTTP(t *testing.T) {
	f, run, _, _ := targetReviewFixture(t)
	run.WorkflowSnapshot = domain.WorkflowDefinition{ID: "delivery", Nodes: []domain.WorkflowNode{{ID: "accept", Type: "approval"}, {ID: "mr", Type: "agent"}}, Edges: []domain.WorkflowEdge{{Source: "accept", Target: "mr"}}}
	run.Nodes = map[string]*domain.NodeRun{"accept": {NodeID: "accept", Status: "waiting_approval", Attempt: 1, DeliveryReview: map[string]string{"repo-a": strings.Repeat("1", 64)}}}
	if err := f.s.PutRun(run); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"nodeId": "accept", "expected": map[string]any{"status": "waiting_approval", "attempt": 1, "reworkCount": 0}, "reviewedCode": map[string]string{"repo-a": strings.Repeat("2", 64)}}
	rec := cvBRequest(t, f, http.MethodPost, "/api/runs/"+run.ID+"/approve", body, true)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "暂存") {
		t.Fatal(rec.Code, rec.Body.String())
	}
	stored, _ := f.s.RunState(run.ID)
	if stored.Nodes["accept"].Status != "waiting_approval" {
		t.Fatal("stale approval persisted")
	}
}
