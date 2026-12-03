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
	for version, want := range map[string]bool{"": false, "dev": false, "0.13.0": false, "0.13.1": true, "v0.13.1": true, "0.14.0": true} {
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

func TestFilterGitHTTPCredentialsWithholdsProjectSharedTokensFromOlderRunners(t *testing.T) {
	credentials := map[string]GitHTTPExecutionCredential{
		"scm.example.test":          {Token: "shared-secret", ProjectShared: true},
		"personal.example.test":     {Token: "personal-secret"},
		"http://plain.example.test": {Token: "plain-secret"},
	}
	for version, want := range map[string][]string{
		"0.12.0":                                 {"personal.example.test"},
		"0.12.1":                                 {"personal.example.test"},
		"0.12.4":                                 {"personal.example.test", "http://plain.example.test"},
		"0.13.3":                                 {"personal.example.test", "http://plain.example.test"},
		RunnerVersionProjectSharedGitCredentials: {"scm.example.test", "personal.example.test", "http://plain.example.test"},
	} {
		got := (Runner{RunnerVersion: version}).FilterGitHTTPCredentials(credentials)
		if len(got) != len(want) {
			t.Errorf("FilterGitHTTPCredentials(%q) = %v, want scopes %v", version, got, want)
			continue
		}
		for _, scope := range want {
			if _, ok := got[scope]; !ok {
				t.Errorf("FilterGitHTTPCredentials(%q) dropped %q", version, scope)
			}
		}
	}
	if len(credentials) != 3 {
		t.Fatal("FilterGitHTTPCredentials mutated the caller's map")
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
