package tracker

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

func TestCodeupMRStateMapping(t *testing.T) {
	cases := map[string]string{
		"UNDER_DEV":    "opened",
		"UNDER_REVIEW": "opened",
		"TO_BE_MERGED": "opened",
		"MERGED":       "merged",
		"CLOSED":       "closed",
		"under_review": "opened",
		"UNKNOWN":      "",
		"":             "",
	}
	for state, want := range cases {
		if got := codeupMRState(state); got != want {
			t.Errorf("codeupMRState(%q) = %q want %q", state, got, want)
		}
	}
}

// codeupTestStore wires a project owner with a per-host Codeup credential and a
// codeup repository, mirroring the GitHub adapter test fixtures.
func codeupTestStore(t *testing.T) (*Service, domain.Repository) {
	t.Helper()
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{LoginName: "codeup-owner"}); err != nil {
		t.Fatal(err)
	}
	u, _ := st.UserByLoginName("codeup-owner")
	if err := st.SaveGitHTTPCredential(u.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "Codeup", Host: domain.CodeupRepoHost, Platform: domain.GitPlatformCodeup, Username: "clone-account"},
		Token:             "codeup-pat",
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutProject(domain.Project{ID: "pub", Name: "Pub", OwnerID: u.ID}); err != nil {
		t.Fatal(err)
	}
	r := domain.Repository{ID: "codeup-repo", ProjectID: "pub", Provider: domain.RepositoryProviderCodeup, Name: "app", GongfengProjectID: "codeup:60d54f3daccf2bbd6659f3ad/team/app", DefaultBranch: "master", WebURL: "https://codeup.aliyun.com/60d54f3daccf2bbd6659f3ad/team/app"}
	if err := st.PutRepository(r); err != nil {
		t.Fatal(err)
	}
	s := NewService()
	s.ConfigureWithStore(domain.SyncConfig{}, st)
	return s, r
}

const (
	codeupTestOrg      = "60d54f3daccf2bbd6659f3ad"
	codeupTestRepoBase = "/oapi/v1/codeup/organizations/" + codeupTestOrg + "/repositories/" + codeupTestOrg + "%2Fteam%2Fapp"
	codeupTestListPath = "/oapi/v1/codeup/organizations/" + codeupTestOrg + "/changeRequests"
)

// codeupTestServer simulates the Codeup OpenAPI: repository id resolution, the
// organization-scoped change-request list, create and merge. It records writes
// and the decoded create/merge bodies for assertions.
func codeupTestServer(t *testing.T, listJSON string, compareJSON ...string) (*httptest.Server, *[]string, *map[string]any, *map[string]any) {
	t.Helper()
	var writes []string
	var createBody, mergeBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-yunxiao-token") != "codeup-pat" {
			t.Errorf("missing or wrong Codeup token header: %q", r.Header.Get("x-yunxiao-token"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.EscapedPath() == codeupTestRepoBase:
			_, _ = w.Write([]byte(`{"id":2813489}`))
		case r.Method == http.MethodGet && r.URL.Path == codeupTestListPath:
			if r.URL.Query().Get("projectIds") != "2813489" {
				t.Errorf("list must filter by the resolved repository id, got %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(listJSON))
		case r.Method == http.MethodGet && r.URL.EscapedPath() == codeupTestRepoBase+"/compares":
			if r.URL.Query().Get("from") != "master" || r.URL.Query().Get("to") != "feature/work" || len(compareJSON) != 1 {
				t.Errorf("unexpected comparison: %s", r.URL.RawQuery)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(compareJSON[0]))
		case r.Method == http.MethodGet && r.URL.EscapedPath() == codeupTestRepoBase+"/changeRequests/5/diffs/patches":
			_, _ = w.Write([]byte(`[{"relatedMergeItemType":"MERGE_SOURCE","versionNo":2,"commitId":"current"},{"relatedMergeItemType":"MERGE_SOURCE","versionNo":1,"commitId":"old"},{"relatedMergeItemType":"MERGE_TARGET","versionNo":3,"commitId":"target"}]`))
		case r.Method == http.MethodGet && r.URL.EscapedPath() == codeupTestRepoBase+"/changeRequests/6/diffs/patches":
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost && r.URL.EscapedPath() == codeupTestRepoBase+"/changeRequests":
			writes = append(writes, "POST create")
			_ = json.NewDecoder(r.Body).Decode(&createBody)
			_, _ = w.Write([]byte(`{"sourceProjectId":2813489,"targetProjectId":2813489,"localId":21,"state":"UNDER_REVIEW","sourceBranch":"feature/work","targetBranch":"master","detailUrl":"https://codeup.aliyun.com/` + codeupTestOrg + `/team/app/change/21"}`))
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.EscapedPath(), codeupTestRepoBase+"/changeRequests/") && strings.HasSuffix(r.URL.EscapedPath(), "/merge"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.EscapedPath(), codeupTestRepoBase+"/changeRequests/"), "/merge")
			writes = append(writes, "POST merge "+id)
			_ = json.NewDecoder(r.Body).Decode(&mergeBody)
			_, _ = w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &writes, &createBody, &mergeBody
}

func TestCodeupEnsureAndMergeBranchMR(t *testing.T) {
	project := "codeup:" + codeupTestOrg + "/team/app"

	t.Run("create then merge", func(t *testing.T) {
		s, _ := codeupTestStore(t)
		srv, writes, createBody, mergeBody := codeupTestServer(t, `[]`)
		s.codeupAPIBase = srv.URL
		ref, err := s.EnsureAndMergeBranchMR(project, "feature/work", "master", "Title", "desc")
		if err != nil || ref != "!21" {
			t.Fatalf("ref=%q err=%v", ref, err)
		}
		if len(*writes) != 2 || (*writes)[0] != "POST create" || (*writes)[1] != "POST merge 21" {
			t.Fatalf("writes=%v", *writes)
		}
		if (*createBody)["sourceProjectId"] != float64(2813489) || (*createBody)["targetProjectId"] != float64(2813489) {
			t.Fatalf("create must bind integer repo ids: %v", *createBody)
		}
		if (*createBody)["sourceBranch"] != "feature/work" || (*createBody)["targetBranch"] != "master" || (*createBody)["title"] != "Title" {
			t.Fatalf("create body: %v", *createBody)
		}
		if (*mergeBody)["mergeType"] != "no-fast-forward" || (*mergeBody)["removeSourceBranch"] != false {
			t.Fatalf("merge body: %v", *mergeBody)
		}
	})

	t.Run("merge existing open without create", func(t *testing.T) {
		s, _ := codeupTestStore(t)
		list := `[{"sourceProjectId":2813489,"targetProjectId":2813489,"localId":7,"state":"TO_BE_MERGED","sourceBranch":"feature/work","targetBranch":"master","detailUrl":"https://codeup.aliyun.com/` + codeupTestOrg + `/team/app/change/7"}]`
		srv, writes, _, mergeBody := codeupTestServer(t, list)
		s.codeupAPIBase = srv.URL
		ref, err := s.EnsureAndMergeBranchMR(project, "feature/work", "master", "", "")
		if err != nil || ref != "!7" {
			t.Fatalf("ref=%q err=%v", ref, err)
		}
		if len(*writes) != 1 || (*writes)[0] != "POST merge 7" {
			t.Fatalf("open MR must be merged without re-create: %v", *writes)
		}
		if (*mergeBody)["mergeType"] != "no-fast-forward" {
			t.Fatalf("merge body: %v", *mergeBody)
		}
	})

	t.Run("short-circuit already merged", func(t *testing.T) {
		s, _ := codeupTestStore(t)
		list := `[{"sourceProjectId":2813489,"targetProjectId":2813489,"localId":9,"state":"MERGED","sourceBranch":"feature/work","targetBranch":"master","mergedRevision":"abc"}]`
		srv, writes, _, _ := codeupTestServer(t, list, `{"commits":[]}`)
		s.codeupAPIBase = srv.URL
		ref, err := s.EnsureAndMergeBranchMR(project, "feature/work", "master", "", "")
		if err != nil || ref != "!9" {
			t.Fatalf("ref=%q err=%v", ref, err)
		}
		if len(*writes) != 0 {
			t.Fatalf("merged MR must not be re-created or re-merged: %v", *writes)
		}
	})
}

func TestCodeupFindBranchMRAndInto(t *testing.T) {
	s, r := codeupTestStore(t)
	list := `[
		{"sourceProjectId":2813489,"targetProjectId":2813489,"localId":7,"state":"UNDER_REVIEW","sourceBranch":"feature/work","targetBranch":"master","detailUrl":"https://codeup.aliyun.com/` + codeupTestOrg + `/team/app/change/7"},
		{"sourceProjectId":2813489,"targetProjectId":2813489,"localId":5,"state":"MERGED","sourceBranch":"feature/work","targetBranch":"master","mergedRevision":"old"},
		{"sourceProjectId":2813489,"targetProjectId":2813489,"localId":8,"state":"CLOSED","sourceBranch":"feature/work","targetBranch":"master"},
		{"sourceProjectId":2813489,"targetProjectId":2813489,"localId":9,"state":"UNDER_DEV","sourceBranch":"other","targetBranch":"master"}
	]`
	srv, _, _, _ := codeupTestServer(t, list)
	s.codeupAPIBase = srv.URL

	mr, ok, err := s.FindBranchMR(r.GongfengProjectID, "feature/work")
	if err != nil || !ok {
		t.Fatalf("FindBranchMR ok=%v err=%v", ok, err)
	}
	if mr.IID != 7 || mr.GongfengState != "opened" || mr.URL != "https://codeup.aliyun.com/"+codeupTestOrg+"/team/app/change/7" {
		t.Fatalf("FindBranchMR = %+v", mr)
	}

	into, err := s.FindBranchMRsInto(domain.BranchMRQuery{ProjectID: "pub", RemoteProject: r.GongfengProjectID, SourceBranch: "feature/work", TargetBranch: "master"})
	if err != nil {
		t.Fatal(err)
	}
	if len(into) != 3 {
		t.Fatalf("FindBranchMRsInto = %+v", into)
	}
	for _, mr := range into {
		if mr.TargetBranch != "master" || mr.Project != r.GongfengProjectID {
			t.Fatalf("unexpected MR in result: %+v", mr)
		}
	}
}

func TestCodeupBranchReuseAndForks(t *testing.T) {
	const merged = `{"localId":9,"state":"MERGED","sourceBranch":"feature/work","targetBranch":"master","sourceProjectId":2813489,"targetProjectId":2813489}`
	const fork = `{"localId":33,"state":"UNDER_REVIEW","sourceBranch":"feature/work","targetBranch":"master","sourceProjectId":22,"targetProjectId":2813489}`
	const wrongTarget = `{"localId":34,"state":"UNDER_REVIEW","sourceBranch":"feature/work","targetBranch":"master","sourceProjectId":2813489,"targetProjectId":22}`
	const open = `{"localId":8,"state":"UNDER_REVIEW","sourceBranch":"feature/work","targetBranch":"master","sourceProjectId":2813489,"targetProjectId":2813489}`
	for _, tc := range []struct{ list, comparison, want string }{
		{"[" + merged + "," + fork + "," + wrongTarget + "," + open + "]", "", "POST merge 8"},
		{"[" + merged + "," + fork + "]", `{"commits":[{"id":"new"}]}`, "POST create,POST merge 21"},
		{"[" + fork + "," + wrongTarget + "]", "", "POST create,POST merge 21"},
		{"[" + merged + "]", `{}`, ""},
	} {
		s, r := codeupTestStore(t)
		srv, writes, _, _ := codeupTestServer(t, tc.list, tc.comparison)
		s.codeupAPIBase = srv.URL
		_, err := s.EnsureAndMergeBranchMR(r.GongfengProjectID, "feature/work", "master", "", "")
		if (err != nil) != (tc.want == "") || strings.Join(*writes, ",") != tc.want {
			t.Fatalf("list=%s writes=%v err=%v", tc.list, *writes, err)
		}
	}
}

func TestCodeupGateReadsMergedSourceVersion(t *testing.T) {
	for _, id := range []string{"5", "6"} {
		s, r := codeupTestStore(t)
		list := `[{"localId":7,"sourceProjectId":123,"targetProjectId":2813489,"state":"UNDER_REVIEW","sourceBranch":"feature/work","targetBranch":"master"},
		  {"localId":` + id + `,"sourceProjectId":2813489,"targetProjectId":2813489,"state":"MERGED","sourceBranch":"feature/work","targetBranch":"master","mergedRevision":"merge-result"}]`
		srv, _, _, _ := codeupTestServer(t, list)
		s.codeupAPIBase = srv.URL
		mrs, err := s.FindBranchMRsInto(domain.BranchMRQuery{ProjectID: "pub", RemoteProject: r.GongfengProjectID, SourceBranch: "feature/work", TargetBranch: "master"})
		if id == "6" {
			if err == nil || len(mrs) != 0 {
				t.Fatalf("unknown source accepted: %+v", mrs)
			}
		} else if err != nil || len(mrs) != 1 || mrs[0].HeadSHA != "current" {
			t.Fatalf("unexpected source %+v %v", mrs, err)
		}
	}
}

func TestCodeupRefreshByLocalIDStopsPollingMerged(t *testing.T) {
	s, r := codeupTestStore(t)
	store := s.projectAuth.(*repo.Store)
	project := r.GongfengProjectID
	if err := store.EnsureMRDeliveryState(project, 3001, domain.GongfengMRURL(project, 3001), ""); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.EscapedPath() != codeupTestRepoBase+"/changeRequests/3001" {
			t.Errorf("unexpected lookup: %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"localId":3001,"status":"MERGED","targetBranch":"master","updateTime":"2025-01-01T01:02:03Z"}`))
	}))
	defer srv.Close()
	s.codeupAPIBase = srv.URL
	if err := s.refreshCodeupDelivery(store, project, 3001); err != nil {
		t.Fatal(err)
	}
	key := domain.MRDeliveryKey{Project: project, IID: 3001}
	row := store.MRDeliveryStatesMap([]domain.MRDeliveryKey{key})[key]
	if row.State != "merged" || row.TargetBranch != "master" || !row.MergedAt.IsZero() {
		t.Fatalf("unexpected merged state: %+v", row)
	}
	pending, err := store.MRDeliveryStatesNeedingRefresh(time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, mr := range pending {
		if mr.MRProject == project && mr.MRIID == 3001 {
			t.Fatal("terminal MR was queued again")
		}
	}
}
