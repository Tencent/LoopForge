package domain

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestFrozenNativeSandboxCarriesLegacyEnvironmentVariables(t *testing.T) {
	for _, driver := range []string{"native", "seatbelt", "bwrap", "docker", "local"} {
		t.Run(driver, func(t *testing.T) {
			raw := `{
				"profile":{"driver":"` + driver + `","environment":{"HTTPS_PROXY":"inline"}},
				"environment":{"id":"tools","variables":{
					"JAVA_HOME":"/opt/java","HTTPS_PROXY":"legacy","PATH":"old-path",
					"BIN":"${PREFIX}/bin","LIB":"$AGENTFLOW_ENVIRONMENT_ROOT/lib"
				},"installScript":"old script"}
			}`
			var spec RunnerSandboxSpec
			if err := json.Unmarshal([]byte(raw), &spec); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"HTTPS_PROXY": "inline"}
			if driver == "native" || driver == "seatbelt" || driver == "bwrap" {
				want["JAVA_HOME"] = "/opt/java"
			}
			if !reflect.DeepEqual(spec.Profile.Environment, want) {
				t.Fatalf("environment = %v, want %v", spec.Profile.Environment, want)
			}
		})
	}
}

// TestPublicRunnerTaskScrubsMultiRepositoryTokens verifies that management
// responses strip GitToken from every repository entry (legacy single field
// and the multi-repository list) and never mutate the caller's task.
func TestPublicRunnerTaskScrubsMultiRepositoryTokens(t *testing.T) {
	task := RunnerTask{
		ID: "task-1",
		Invocation: &RunnerInvocation{
			CodeBuddyAPIKey: "cb-secret",
			Repository: &RunnerRepository{
				CloneURL: "git@example.com:a.git",
				GitToken: "single-token",
			},
			Repositories: []RunnerRepository{
				{CloneURL: "git@example.com:a.git", GitToken: "token-a"},
				{CloneURL: "git@example.com:b.git", GitToken: "token-b"},
			},
		},
	}
	public := PublicRunnerTask(task)
	inv := public.Invocation
	if inv.CodeBuddyAPIKey != "" {
		t.Fatal("CodeBuddyAPIKey must be scrubbed")
	}
	if inv.Repository == nil || inv.Repository.GitToken != "" {
		t.Fatal("legacy repository GitToken must be scrubbed")
	}
	if len(inv.Repositories) != 2 {
		t.Fatalf("repositories length = %d", len(inv.Repositories))
	}
	for i, repo := range inv.Repositories {
		if repo.GitToken != "" {
			t.Fatalf("repositories[%d].GitToken must be scrubbed", i)
		}
		if repo.CloneURL == "" {
			t.Fatalf("repositories[%d].CloneURL must be preserved", i)
		}
	}
	// The original task must keep its credentials: the runner claim endpoint
	// still needs them after a management response was rendered.
	if task.Invocation.Repositories[0].GitToken != "token-a" || task.Invocation.Repositories[1].GitToken != "token-b" {
		t.Fatal("PublicRunnerTask must not mutate the source task repositories")
	}
	if task.Invocation.Repository.GitToken != "single-token" {
		t.Fatal("PublicRunnerTask must not mutate the source task repository")
	}
}

func TestPublicRunnerTaskStripsCloneURLCredentials(t *testing.T) {
	const legacyURL = "https://user:s3cret-token@github.com/acme/app.git"
	task := RunnerTask{ID: "task-legacy", Invocation: &RunnerInvocation{
		Repository:   &RunnerRepository{CloneURL: legacyURL},
		Repositories: []RunnerRepository{{CloneURL: legacyURL}, {CloneURL: "https://ghp_tokenAsUser@github.com/acme/b.git"}},
	}}
	inv := PublicRunnerTask(task).Invocation
	if inv.Repository.CloneURL != "https://github.com/acme/app.git" {
		t.Fatalf("repository clone URL = %q", inv.Repository.CloneURL)
	}
	if inv.Repositories[0].CloneURL != "https://github.com/acme/app.git" || inv.Repositories[1].CloneURL != "https://github.com/acme/b.git" {
		t.Fatalf("repositories clone URLs = %+v", inv.Repositories)
	}
	if task.Invocation.Repository.CloneURL != legacyURL || task.Invocation.Repositories[0].CloneURL != legacyURL {
		t.Fatal("the claiming runner still needs the stored clone URL")
	}
}

func TestAgentCLIRuntimeAuthModeIsPersonal(t *testing.T) {
	r := Runner{Runtimes: []RunnerRuntime{
		{Provider: "opencode", AuthMode: RuntimeAuthLocal},
		{Provider: "codex", AuthMode: RuntimeAuthLocal},
	}}
	if r.RuntimeAuthMode("opencode") != RuntimeAuthPersonal {
		t.Fatal("agent CLI must use personal credentials even when a local mode is stored")
	}
	if r.RuntimeAuthMode("codex") != RuntimeAuthLocal {
		t.Fatal("codex local login must stay local")
	}
	if r.RuntimeAuthMode("codebuddy") != RuntimeAuthPersonal {
		t.Fatal("codebuddy still defaults to personal credentials")
	}
	if r.RuntimeAuthMode("agy") != RuntimeAuthLocal {
		t.Fatal("Antigravity supports local account login")
	}
	r.Runtimes = append(r.Runtimes, RunnerRuntime{Provider: "agy", AuthMode: RuntimeAuthPersonal})
	if r.RuntimeAuthMode("agy") != RuntimeAuthPersonal {
		t.Fatal("Antigravity API-key preference was ignored")
	}
}

func TestRunnerSupportsWorkBranchSync(t *testing.T) {
	for version, want := range map[string]bool{
		"": false, "dev": false, "0.1.0": false, "0.1.9": false,
		"0.2.0": true, "v0.2.0": true, "0.2": true, "0.10.0": true, "1.0.0": true,
	} {
		if got := (Runner{RunnerVersion: version}).SupportsWorkBranchSync(); got != want {
			t.Errorf("SupportsWorkBranchSync(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestRunnerSupportsConversationCLIWithInterruptibleSnapshots(t *testing.T) {
	for version, want := range map[string]bool{"": false, "dev": false, "0.9.9": false, "0.10.0": false, "0.10.1": true, "v0.10.1": true, "0.11.0": true} {
		if got := (Runner{RunnerVersion: version}).SupportsConversationCLI(); got != want {
			t.Errorf("SupportsConversationCLI(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestRunnerSupportsConversationSOPWorkspaceWithNestedCheckouts(t *testing.T) {
	for version, want := range map[string]bool{"0.12.2": false, "0.12.3": true, "0.13.0": true} {
		if got := (Runner{RunnerVersion: version}).SupportsConversationSOPWorkspace(); got != want {
			t.Errorf("SupportsConversationSOPWorkspace(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestRunnerSupportsEvolutionReplayDisableBrowser(t *testing.T) {
	for version, want := range map[string]bool{"": false, "dev": false, "0.13.0": false, "0.13.1": true, "v0.13.1": true, "0.14.0": false, "0.15.0": true} {
		if got := (Runner{RunnerVersion: version}).SupportsEvolutionReplayDisableBrowser(); got != want {
			t.Errorf("SupportsEvolutionReplayDisableBrowser(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestRunnerSupportsCreateNewWorkBranch(t *testing.T) {
	for version, want := range map[string]bool{
		"": false, "dev": false, "0.9.0": false, "0.9.1": true, "0.10.0": true, "1.0.0": true,
	} {
		if got := (Runner{RunnerVersion: version}).SupportsCreateNewWorkBranch(); got != want {
			t.Errorf("SupportsCreateNewWorkBranch(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestRunnerSupportsExistingWorkBranch(t *testing.T) {
	for version, want := range map[string]bool{
		"": false, "dev": false, "0.6.0": false, "0.6.99": false,
		"0.7.0": true, "v0.7.0": true, "0.7": true, "0.10.0": true, "1.0.0": true,
	} {
		if got := (Runner{RunnerVersion: version}).SupportsExistingWorkBranch(); got != want {
			t.Errorf("SupportsExistingWorkBranch(%q) = %v, want %v", version, got, want)
		}
	}
}

func TestPublicRunnerRepositoryScrubsCredentialsOnly(t *testing.T) {
	source := RunnerRepository{
		RepositoryID: "repo-1",
		Name:         "app",
		CloneURL:     "https://user:s3cret@github.com/acme/app.git",
		Ref:          "main",
		WorkBranch:   "feature/x",
		GitToken:     "token",
		UseSSH:       true,
		Dir:          "app",
	}
	got := publicRunnerRepository(source)
	want := source
	want.GitToken = ""
	want.CloneURL = "https://github.com/acme/app.git"
	if got != want {
		t.Fatalf("publicRunnerRepository() = %+v, want %+v", got, want)
	}
	if source.GitToken != "token" || source.CloneURL != "https://user:s3cret@github.com/acme/app.git" {
		t.Fatal("publicRunnerRepository must not mutate its argument")
	}
}

// Fork capability numbers sit above every upstream runner version, and
// runners built before the renumbering (0.11.3/0.11.4) keep Feishu.
func TestRunnerSupportsFeishuAboveUpstreamVersions(t *testing.T) {
	for version, want := range map[string]bool{
		"0.11.2": false, "0.11.3": true, "v0.11.4": true, "0.11.5": false,
		"0.12.0": false, "0.13.2": false, "0.13.9": false,
		RunnerVersionFeishu: true, RunnerVersionSessionReclaim: true, "0.15.0": true,
	} {
		if got := (Runner{RunnerVersion: version}).SupportsFeishu(); got != want {
			t.Errorf("SupportsFeishu(%q) = %v, want %v", version, got, want)
		}
	}
	if !versionAtLeast(RunnerVersionFeishu, "0.14.0") || !versionAtLeast(RunnerVersionSessionReclaim, RunnerVersionFeishu) {
		t.Fatal("fork runner versions must stay at or above 0.14.0 in capability order")
	}
}

// Fork runners 0.14.x predate the upstream v0.4.3 sync: they keep the fork
// capabilities but none of upstream's 0.12–0.13 ones. The synced runner
// (RunnerVersionUpstreamSync) has both.
func TestPreSyncForkRunnersLackUpstreamCapabilities(t *testing.T) {
	type caps struct{ repoCache, projectCreds, plainHTTP, sopWorkspace, limits, artifacts, replay, privileged, codebuddyURL, feishu, compose, workspaceRoot bool }
	check := func(version string) caps {
		r := Runner{RunnerVersion: version}
		return caps{
			repoCache: versionAtLeast(version, RunnerVersionRepositoryCache), projectCreds: r.SupportsProjectCredentials(),
			plainHTTP: r.SupportsGitPlainHTTP(), sopWorkspace: r.SupportsConversationSOPWorkspace(),
			limits: r.SupportsDockerSandboxLimits(), artifacts: r.SupportsArtifactTransfer(),
			replay: r.SupportsEvolutionReplayDisableBrowser(), privileged: r.SupportsPrivilegedSandboxSettings(),
			codebuddyURL: r.SupportsCodeBuddyBaseURL(), feishu: r.SupportsFeishu(), compose: r.SupportsComposePreview(),
			workspaceRoot: r.SupportsWorkspaceRootSettings(),
		}
	}
	none := caps{codebuddyURL: true}
	for _, version := range []string{"0.14.0", "0.14.1", "v0.14.2", "0.14.9"} {
		got := check(version)
		want := none
		want.feishu = true
		want.compose = version != "0.14.0" && version != "0.14.1"
		if got != want {
			t.Errorf("%s: got %+v, want %+v", version, got, want)
		}
	}
	for _, version := range []string{"0.11.3", "0.11.4"} {
		if got, want := check(version), (caps{codebuddyURL: true, feishu: true}); got != want {
			t.Errorf("%s: got %+v, want %+v", version, got, want)
		}
	}
	all := caps{true, true, true, true, true, true, true, true, true, true, true, true}
	// 0.15.x carries upstream v0.4.3 (through 0.13.2) but not upstream main's
	// online workspace root settings (0.13.3).
	v043 := all
	v043.workspaceRoot = false
	for _, version := range []string{RunnerVersionUpstreamSync, "0.15.9"} {
		if got := check(version); got != v043 {
			t.Errorf("%s: got %+v, want %+v", version, got, v043)
		}
	}
	for _, version := range []string{RunnerVersionUpstreamMainSync, RunnerVersionUpstreamV045Sync} {
		if got := check(version); got != all {
			t.Errorf("%s: got %+v, want every capability", version, got)
		}
	}
	// 0.16.x carries upstream main 88de4c63 (through 0.13.3), not v0.4.5's
	// rework artifacts runner (0.13.5).
	if versionAtLeast(RunnerVersionUpstreamMainSync, RunnerVersionReworkArtifacts) || versionAtLeast("0.16.9", RunnerVersionReworkArtifacts) {
		t.Error("0.16.x must not claim upstream 0.13.5")
	}
	if !versionAtLeast(RunnerVersionUpstreamV045Sync, RunnerVersionReworkArtifacts) {
		t.Error("the v0.4.5 sync runner must include upstream 0.13.5")
	}
	if got := check("0.13.3"); !got.workspaceRoot || got.feishu {
		t.Errorf("upstream 0.13.3: got %+v", got)
	}
	if got := check("0.13.2"); got.feishu || got.compose || !got.privileged {
		t.Errorf("upstream 0.13.2: got %+v", got)
	}
	if !versionAtLeast(RunnerVersionUpstreamV045Sync, RunnerVersionComposePreview) || !versionAtLeast(RunnerVersionUpstreamV045Sync, RunnerVersionReworkArtifacts) {
		t.Fatal("the synced runner version must stay above every capability threshold")
	}
}

func TestPublicRunnerReportsPrivilegedSandboxSupport(t *testing.T) {
	for version, want := range map[string]bool{"0.14.2": false, "0.13.2": true, RunnerVersionUpstreamSync: true, RunnerVersionUpstreamMainSync: true, RunnerVersionUpstreamV045Sync: true, "0.11.4": false} {
		if got := PublicRunner(Runner{RunnerVersion: version}).PrivilegedSandboxSupported; got != want {
			t.Errorf("%s: privilegedSandboxSupported = %v, want %v", version, got, want)
		}
	}
}
