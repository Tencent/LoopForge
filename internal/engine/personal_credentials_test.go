package engine

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
)

func TestPersonalCredentialsFollowResponsibleUser(t *testing.T) {
	if !runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
		t.Skip("native sandbox unavailable")
	}
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, name := range []string{"build-owner", "build-member"} {
		if err := st.PutUser(domain.User{LoginName: name}); err != nil {
			t.Fatal(err)
		}
	}
	owner, _ := st.UserByLoginName("build-owner")
	member, _ := st.UserByLoginName("build-member")
	project := domain.Project{ID: "build-project", Name: "Build", OwnerID: owner.ID, Members: []domain.ProjectMember{{UserID: member.ID, Role: "member"}}}
	if err := st.PutProject(project); err != nil {
		t.Fatal(err)
	}
	shared := "shared-test-value"
	if _, err := st.SaveProjectCredential(t.Context(), project.ID, "mirror", true, domain.ProjectCredentialInput{
		Name: "Mirror", Kind: domain.ProjectCredentialToken, Fields: []domain.ProjectCredentialVariableInput{{Name: "MIRROR_TOKEN", Value: &shared}},
	}); err != nil {
		t.Fatal(err)
	}
	wf := domain.WorkflowDefinition{ID: "build-loop", Name: "Build", ProjectID: project.ID, SandboxProfileID: repo.TestNativeSandboxID,
		ProjectCredentialIDs:  []string{"mirror"},
		PersonalCredentialEnv: []domain.PersonalCredentialBinding{{Group: "registry", Field: "token", Variable: "REGISTRY_TOKEN"}},
		Nodes: []domain.WorkflowNode{{ID: "script", Name: "Script", Type: "script", MaxAttempts: 1,
			Script: `test -n "$MIRROR_TOKEN" && test -n "$REGISTRY_TOKEN" && printf 'length=%s %s %s\n' "${#REGISTRY_TOKEN}" "$REGISTRY_TOKEN" "$MIRROR_TOKEN"`}},
	}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	wf, _ = st.Workflow(wf.ID)
	eng := New(st, runtime.NewManagerWithLimit(t.TempDir(), 1))
	for _, tc := range []struct {
		userID        int64
		value, marker string
	}{
		{owner.ID, "sample-one", "length=10"},
		{member.ID, "sample-second", "length=13"},
	} {
		scope := domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: tc.userID}
		if _, err := eng.StartWithExecutionContext(wf.ID, "", domain.RepositoryContext{}, scope); err == nil {
			t.Fatal("started without a personal grant")
		}
		if _, err := st.SavePersonalCredential(t.Context(), tc.userID, repo.PersonalCredentialInput{Name: "registry", Fields: map[string]*string{"token": &tc.value}, Scopes: []string{wf.PersonalCredentialScope()}}); err != nil {
			t.Fatal(err)
		}
		run, err := eng.StartWithExecutionContext(wf.ID, "", domain.RepositoryContext{}, scope)
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, st, run.ID, "succeeded")
		finished, _ := st.Run(run.ID)
		saved, _ := json.Marshal(finished)
		output := finished.Nodes["script"].Output
		if !strings.Contains(output, tc.marker) || strings.Count(output, "[redacted]") < 2 || strings.Contains(string(saved), tc.value) || strings.Contains(string(saved), shared) {
			t.Fatal("wrong identity or unredacted output")
		}
		scope.Purpose = domain.RunPurposeEvolutionReplay
		if _, err := eng.ResolveRunProjectCredentialEnv(t.Context(), domain.Run{WorkflowSnapshot: wf, ExecutionContext: scope}); err == nil {
			t.Fatal("replay obtained personal credentials")
		}
	}
	project, _ = st.Project(project.ID)
	project.Members = []domain.ProjectMember{}
	if err := st.PutProject(project); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.ResolveRunProjectCredentialEnv(t.Context(), domain.Run{WorkflowSnapshot: wf, ExecutionContext: domain.TelemetryContext{ProjectID: project.ID, ResponsibleUserID: member.ID}}); err == nil {
		t.Fatal("former project member retained access")
	}
}

func TestPersonalCredentialRetryKeepsAuthorizedNode(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	wf := domain.WorkflowDefinition{ID: "build", ProjectID: "demo", Name: "Build", AutoSelectSandbox: true,
		PersonalCredentialEnv: []domain.PersonalCredentialBinding{{Group: "registry", Field: "token", Variable: "REGISTRY_TOKEN"}},
		Nodes:                 []domain.WorkflowNode{{ID: "publish", Name: "Publish", NodePrompt: "original"}}}
	if err := st.PutWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	frozen, _ := st.Workflow(wf.ID)
	run := domain.Run{WorkflowID: wf.ID, WorkflowSnapshot: frozen}
	latest, _ := st.Workflow(wf.ID)
	latest.Nodes[0].NodePrompt = "new instructions"
	if err := st.PutWorkflow(latest); err != nil {
		t.Fatal(err)
	}
	overlayLatestNodeBindings(st, &run, map[string]bool{"publish": true})
	if run.WorkflowSnapshot.Nodes[0].NodePrompt != "original" {
		t.Fatal("retry combined a personal grant with a different revision")
	}
}
