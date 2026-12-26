package engine

import (
	"errors"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

const giteaTestProject = "gitea:gitea.example.com/team/app"

func giteaTestRun() domain.Run {
	return domain.Run{ID: "run-1", ExecutionContext: domain.TelemetryContext{ProjectID: "proj", ResponsibleUserID: 7, IssueID: "ISSUE-1"}, Repositories: []domain.RepositoryContext{
		{RepositoryID: "app", Name: "app", Provider: domain.RepositoryProviderHTTPS, CloneURL: "https://gitea.example.com/team/app.git", WorkspaceDir: "app", WorkBranch: "feat", DefaultBranch: "master"},
		{RepositoryID: "ssh", Name: "ssh", Provider: domain.RepositoryProviderSSH, CloneURL: "git@gitea.example.com:team/ssh.git", WorkspaceDir: "ssh", WorkBranch: "feat", DefaultBranch: "master"},
	}}
}

func giteaTestProjects(t *testing.T, resolved *[]string) func(string, int64) string {
	return func(cloneURL string, userID int64) string {
		*resolved = append(*resolved, cloneURL)
		if cloneURL == "https://gitea.example.com/team/app.git" && userID == 7 {
			return giteaTestProject
		}
		t.Errorf("unexpected project lookup %q as %d", cloneURL, userID)
		return ""
	}
}

// An HTTPS repository on a Gitea host is verified like a GitHub repository;
// an SSH repository still goes to a person.
func TestMRGateVerifiesGiteaRepositories(t *testing.T) {
	t.Parallel()
	run := giteaTestRun()
	run.Repositories = run.Repositories[:1]
	var resolved, looked []string
	var mrs []domain.DeliveryMR
	e := &Engine{ExternalMRProject: giteaTestProjects(t, &resolved), FindBranchMRsInto: func(q domain.BranchMRQuery) ([]domain.DeliveryMR, error) {
		looked = append(looked, q.RemoteProject+"@"+q.SourceBranch+"->"+q.TargetBranch)
		return mrs, nil
	}}
	pending := func(domain.RepositoryContext) (pushedWork, error) { return pushedWork{Tip: "tip", Ahead: 1}, nil }

	if err := e.verifyRunMRs(run, "", pending); err == nil || errors.Is(err, errMRUnverifiable) || !strings.Contains(err.Error(), "在托管平台上没有 MR/PR") {
		t.Fatalf("a missing Gitea PR is for the agent to fix: %v", err)
	}
	if strings.Join(looked, ",") != giteaTestProject+"@feat->master" {
		t.Fatalf("lookups = %v", looked)
	}
	mrs = []domain.DeliveryMR{{URL: "https://gitea.example.com/team/app/pulls/57", GongfengState: "opened", HeadSHA: "tip"}}
	if err := e.verifyRunMRs(run, "", pending); err != nil {
		t.Fatalf("a Gitea PR carrying the tip passes: %v", err)
	}

	ssh := giteaTestRun()
	ssh.Repositories = ssh.Repositories[1:]
	resolved = nil
	if err := e.verifyRunMRs(ssh, "", pending); !errors.Is(err, errMRUnverifiable) || len(resolved) != 0 {
		t.Fatalf("an SSH repository is not resolved to a Gitea project: %v %v", err, resolved)
	}
	unresolved := &Engine{ExternalMRProject: func(string, int64) string { return "" }, FindBranchMRsInto: e.FindBranchMRsInto}
	if err := unresolved.verifyRunMRs(run, "", pending); !errors.Is(err, errMRUnverifiable) {
		t.Fatalf("a host without a Gitea credential goes to a person: %v", err)
	}
}

// The delivery of a succeeded LOOP names the Gitea PR of each HTTPS
// repository: the newest open or merged one, else the newest closed one.
func TestDeliveryMRsFromRunResolvesGiteaPullRequests(t *testing.T) {
	t.Parallel()
	run := giteaTestRun()
	var resolved []string
	var mrs []domain.DeliveryMR
	e := &Engine{ExternalMRProject: giteaTestProjects(t, &resolved), FindBranchMRsInto: func(q domain.BranchMRQuery) ([]domain.DeliveryMR, error) {
		if q.RemoteProject != giteaTestProject || q.SourceBranch != "feat" || q.TargetBranch != "master" || q.ResponsibleUserID != 7 {
			t.Errorf("unexpected query %+v", q)
		}
		return mrs, nil
	}}
	pr := func(iid int, state string) domain.DeliveryMR {
		return domain.DeliveryMR{Project: giteaTestProject, IID: iid, URL: domain.GongfengMRURL(giteaTestProject, iid), GongfengState: state}
	}
	for _, c := range []struct {
		mrs  []domain.DeliveryMR
		want int
	}{
		{[]domain.DeliveryMR{pr(56, "closed"), pr(57, "opened"), pr(55, "merged")}, 57},
		{[]domain.DeliveryMR{pr(58, "closed"), pr(55, "merged")}, 55},
		{[]domain.DeliveryMR{pr(54, "closed"), pr(56, "closed")}, 56},
	} {
		mrs = c.mrs
		got := e.deliveryMRsFromRun(run)
		if len(got) != 1 || got[0].Project != giteaTestProject || got[0].IID != c.want || got[0].RepositoryID != "app" {
			t.Fatalf("delivery = %+v, want #%d", got, c.want)
		}
	}
	if run.Repositories[0].GongfengProjectID != "" {
		t.Fatal("resolution must not give the run repository a hosting project")
	}
	mrs = nil
	if got := e.deliveryMRsFromRun(run); len(got) != 0 {
		t.Fatalf("no PR, no delivery: %+v", got)
	}
}

// The responsible user registers the run's Gitea PRs, so polling can refresh
// them with that user's credential.
func TestSucceededLoopRegistersGiteaDeliveryForPolling(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutProject(domain.Project{ID: "proj", Name: "P", Key: "P"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutIssue(domain.Issue{ID: "ISSUE-1", ProjectID: "proj", Title: "README", Status: "in_progress"}); err != nil {
		t.Fatal(err)
	}
	var resolved []string
	e := New(st, runtime.NewManager(t.TempDir()))
	e.ExternalMRProject = giteaTestProjects(t, &resolved)
	e.FindBranchMRsInto = func(domain.BranchMRQuery) ([]domain.DeliveryMR, error) {
		return []domain.DeliveryMR{{Project: giteaTestProject, IID: 57, URL: domain.GongfengMRURL(giteaTestProject, 57), GongfengState: "opened", TargetBranch: "master"}}, nil
	}
	run := giteaTestRun()
	run.Repositories = run.Repositories[:1]
	e.markSOPDelivery(run, time.Now().UTC())

	issue, _ := st.Issue("ISSUE-1")
	if list := issue.DeliveryMRList(); len(list) != 1 || list[0].URL != "https://gitea.example.com/team/app/pulls/57" || list[0].State != "opened" {
		t.Fatalf("issue delivery = %+v", list)
	}
	key := domain.MRDeliveryKey{Project: giteaTestProject, IID: 57}
	if state := st.MRDeliveryStatesMap([]domain.MRDeliveryKey{key})[key]; state.RegisteredBy != 7 || state.IssueID != "ISSUE-1" {
		t.Fatalf("delivery state = %+v", state)
	}
}

// A scheduled LOOP lands an HTTPS Gitea repository on its integration branch
// through a pull request merged as the responsible user. A failed merge is
// never replaced by a direct push; without a Gitea credential for the host,
// or for an SSH repository, the integration branch is pushed as before.
func TestScheduledIntegrationMergesGiteaPullRequests(t *testing.T) {
	e, st := cvEEngine(t)
	run := giteaTestRun()
	run.ExecutionContext.ScheduleJobID = "job-1"
	if err := st.PutRun(run); err != nil {
		t.Fatal(err)
	}
	rc, ssh := run.Repositories[0], run.Repositories[1]
	rc.IntegrateBranch, ssh.IntegrateBranch = "integ", "integ"
	var resolved []string
	e.ExternalMRProject = giteaTestProjects(t, &resolved)
	e.MergeIntoBranch = func(string, string, string, string, string) (string, error) {
		t.Fatal("a Gitea repository has no Gongfeng or GitHub project")
		return "", nil
	}
	var merges []domain.BranchMRMerge
	e.MergeBranchMRInto = func(m domain.BranchMRMerge) (string, error) {
		merges = append(merges, m)
		return "#3", nil
	}
	noPush := func() error {
		t.Fatal("pushed the integration branch directly")
		return nil
	}
	if err := e.mergeWorkBranchIntoIntegrate(run.ID, run, rc, "feat", "integ", noPush); err != nil {
		t.Fatal(err)
	}
	if len(merges) != 1 || merges[0].RemoteProject != giteaTestProject || merges[0].SourceBranch != "feat" || merges[0].TargetBranch != "integ" ||
		merges[0].ResponsibleUserID != 7 || merges[0].ProjectID != "proj" || merges[0].Title == "" || merges[0].Description == "" {
		t.Fatalf("merges = %+v", merges)
	}
	e.MergeBranchMRInto = func(domain.BranchMRMerge) (string, error) { return "", nil }
	if err := e.mergeWorkBranchIntoIntegrate(run.ID, run, rc, "feat", "integ", noPush); err != nil {
		t.Fatal(err)
	}
	current, _ := st.RunState(run.ID)
	var landed []string
	for _, event := range current.Events {
		if event.Type == "integration.succeeded" {
			landed = append(landed, event.Message)
		}
	}
	if len(landed) != 2 || !strings.Contains(landed[0], "已通过 MR #3 合入 integ") || !strings.Contains(landed[1], "没有新提交") {
		t.Fatalf("integration events = %q", landed)
	}

	e.MergeBranchMRInto = func(domain.BranchMRMerge) (string, error) { return "", errors.New("refused") }
	if err := e.mergeWorkBranchIntoIntegrate(run.ID, run, rc, "feat", "integ", noPush); err == nil {
		t.Fatal("a failed merge was ignored")
	}

	pushes := 0
	push := func() error { pushes++; return nil }
	resolved = nil
	if err := e.mergeWorkBranchIntoIntegrate(run.ID, run, ssh, "feat", "integ", push); err != nil || pushes != 1 || len(resolved) != 0 {
		t.Fatalf("SSH repository: pushes=%d resolved=%v err=%v", pushes, resolved, err)
	}
	e.ExternalMRProject = func(string, int64) string { return "" }
	if err := e.mergeWorkBranchIntoIntegrate(run.ID, run, rc, "feat", "integ", push); err != nil || pushes != 2 {
		t.Fatalf("without a Gitea credential: pushes=%d err=%v", pushes, err)
	}
}
