package repo

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestPersonalCredentialIsolationAndRevocation(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	ctx := t.Context()
	wf := domain.WorkflowDefinition{ID: "build", ProjectID: "demo", Revision: 1,
		PersonalCredentialEnv: []domain.PersonalCredentialBinding{{Group: "registry", Field: "token", Variable: "REGISTRY_TOKEN"}},
	}
	secret, private := "first-test-only", "other-test-only"
	input := PersonalCredentialInput{Name: "registry", Fields: map[string]*string{"token": &secret, "unused": &private}, Scopes: []string{wf.PersonalCredentialScope()}}
	first, err := st.SavePersonalCredential(ctx, 1, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SavePersonalCredential(ctx, 1, input); !errors.Is(err, ErrPersonalCredentialConflict) {
		t.Fatalf("duplicate creation: %v", err)
	}
	var row personalCredentialRow
	if err := st.DB.Where("user_id = ?", 1).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(row.Ciphertext, []byte(secret)) || bytes.Contains(mustJSON(first), []byte(secret)) {
		t.Fatal("stored an unencrypted value")
	}
	input.Fields["token"] = &private
	if _, err := st.SavePersonalCredential(ctx, 2, input); err != nil {
		t.Fatal(err)
	}
	check := func(user int64, want string) {
		t.Helper()
		env, err := st.ResolvePersonalCredentialEnv(ctx, user, wf)
		if err != nil || len(env) != 1 || env["REGISTRY_TOKEN"] != want {
			t.Fatalf("wrong field for user %d: %v", user, err)
		}
	}
	check(1, secret)
	check(2, private)
	for _, change := range []func(*domain.WorkflowDefinition){
		func(w *domain.WorkflowDefinition) { w.ProjectID = "different" },
		func(w *domain.WorkflowDefinition) { w.ID = "other" },
		func(w *domain.WorkflowDefinition) { w.Revision++ },
		func(w *domain.WorkflowDefinition) {
			w.PersonalCredentialEnv = []domain.PersonalCredentialBinding{{Group: "registry", Field: "unused", Variable: "REGISTRY_TOKEN"}}
		},
	} {
		other := wf
		change(&other)
		if _, err := st.ResolvePersonalCredentialEnv(ctx, 1, other); err == nil {
			t.Fatal("a grant was reused outside its scope")
		}
	}
	input.Version = first.Version
	input.Fields = map[string]*string{"token": nil}
	kept, err := st.SavePersonalCredential(ctx, 1, input)
	if err != nil || len(kept.Fields) != 1 {
		t.Fatalf("retain a field: %v", err)
	}
	check(1, secret)
	if _, err := st.SavePersonalCredential(ctx, 1, input); !errors.Is(err, ErrPersonalCredentialConflict) {
		t.Fatalf("stale write: %v", err)
	}
	if err := st.DeletePersonalCredential(ctx, 2, first.Name, kept.Version); !errors.Is(err, ErrPersonalCredentialConflict) {
		t.Fatalf("cross-user delete: %v", err)
	}
	input.Version, input.Scopes = kept.Version, nil
	revoked, err := st.SavePersonalCredential(ctx, 1, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ResolvePersonalCredentialEnv(ctx, 1, wf); err == nil {
		t.Fatal("revoked grant resolved")
	}
	// Replacing the grant column alone must not authorize the stored ciphertext.
	if err := st.DB.Model(&personalCredentialRow{}).Where("user_id = ?", 1).Update("scopes", mustJSON(first.Scopes)).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := st.ResolvePersonalCredentialEnv(ctx, 1, wf); !errors.Is(err, ErrPersonalCredentialStorage) {
		t.Fatalf("tampered metadata: %v", err)
	}
	if err := st.DeletePersonalCredential(ctx, 1, first.Name, revoked.Version); err != nil {
		t.Fatal(err)
	}
	check(2, private)
}

func TestPersonalCredentialValidation(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	for _, v := range []string{"", "a\x00b", strings.Repeat("a", domain.ProjectCredentialEnvLimit)} {
		if _, err := st.SavePersonalCredential(t.Context(), 1, PersonalCredentialInput{Name: "registry", Fields: map[string]*string{"token": &v}}); err == nil {
			t.Fatal("accepted invalid value")
		}
	}
	binding := domain.PersonalCredentialBinding{Group: "registry", Field: "token", Variable: "REGISTRY_TOKEN"}
	wf := domain.WorkflowDefinition{ID: "build", ProjectID: "demo", PersonalCredentialEnv: []domain.PersonalCredentialBinding{binding}}
	if wf.ValidatePersonalCredentials([]string{"registry_token"}) == nil {
		t.Fatal("allowed a project variable collision")
	}
	for _, b := range []domain.PersonalCredentialBinding{
		binding, {Group: "registry", Field: "token", Variable: "PATH"}, {Group: "invalid/group", Field: "token", Variable: "OTHER"}, {Group: "registry", Field: "", Variable: "OTHER"},
	} {
		wf.PersonalCredentialEnv = []domain.PersonalCredentialBinding{binding, b}
		if wf.ValidatePersonalCredentials(nil) == nil {
			t.Fatal("accepted invalid or duplicate binding")
		}
	}
}
