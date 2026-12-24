package httpapi

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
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
