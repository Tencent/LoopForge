package repo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"agentflow/internal/domain"
)

func TestProjectSharedGitCredentials(t *testing.T) {
	t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	ctx := t.Context()
	const project, other, host, token = "shared-git", "other-shared-git", "scm.example.test", "synthetic-shared-test-token"
	const member, viewer, outsider = 301, 302, 303
	for i, login := range []string{"shared-git-writer", "shared-git-reader", "shared-git-outsider"} {
		if err := store.PutUser(domain.User{ID: int64(member + i), LoginName: login}); err != nil {
			t.Fatal(err)
		}
	}
	for _, definition := range []domain.Project{
		{ID: project, Name: "Shared", Members: []domain.ProjectMember{{UserID: member, Role: "member"}, {UserID: viewer, Role: "viewer"}}},
		{ID: other, Name: "Other", Members: []domain.ProjectMember{{UserID: outsider, Role: "member"}}},
	} {
		if err := store.PutProject(definition); err != nil {
			t.Fatal(err)
		}
	}
	remote := "https://" + host + "/team/repo.git"
	plainRemote := "http://plain.example.test/team/repo.git"
	for _, repository := range []domain.Repository{
		{ID: "shared-repo", Name: "Private repo", ProjectID: project, CloneURL: remote},
		{ID: "other-repo", Name: "Other repo", ProjectID: other, CloneURL: remote},
		{ID: "plain-repo", Name: "Plain repo", ProjectID: project, CloneURL: plainRemote},
		{ID: "ssh-only-repo", Name: "SSH repo", ProjectID: project, CloneURL: "git@ssh.example.test:group/repo.git"},
	} {
		if err := store.PutRepository(repository); err != nil {
			t.Fatal(err)
		}
	}
	input := domain.ProjectGitCredentialInput{Host: host, Username: "project-service", Token: token}
	listed, err := store.SaveProjectGitCredential(ctx, project, input)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"not-bound.example.test", "http://plain.example.test"} {
		unauthorized := input
		unauthorized.Host = invalid
		if _, err := store.SaveProjectGitCredential(ctx, project, unauthorized); !errors.Is(err, ErrProjectGitHostNotBound) {
			t.Fatalf("expected an unapproved host to be rejected: %v", err)
		}
	}
	var sealed projectGitCredentialRow
	if err := store.DB.Where("project_id = ? AND id = ?", project, listed.ID).Take(&sealed).Error; err != nil {
		t.Fatal(err)
	}
	if len(sealed.Ciphertext) == 0 || bytes.Contains(sealed.Ciphertext, []byte(token)) {
		t.Fatal("Git token was not sealed at rest")
	}
	metadata, err := store.ProjectGitCredentials(ctx, project)
	jsonMetadata, _ := json.Marshal(metadata)
	if err != nil || len(metadata) != 1 || bytes.Contains(jsonMetadata, []byte(token)) {
		t.Fatal("public metadata did not omit the token")
	}

	for _, test := range []struct {
		name, project string
		user          int64
		remotes       []string
		want          bool
	}{
		{"project member", project, member, []string{remote}, true},
		{"read-only project member", project, viewer, []string{remote}, false},
		{"outsider", project, outsider, []string{remote}, false},
		{"same host on another project", other, outsider, []string{remote}, false},
		{"missing repository binding", project, member, nil, false},
		{"different scheme", project, member, []string{"http://" + host + "/team/repo.git"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := store.ExecutionGitHTTPCredentials(ctx, test.project, test.user, test.remotes)[host]
			if test.want && (got.Token != token || got.GitUsername() != "project-service" || !got.ProjectShared) {
				t.Fatal("project-scoped Git fallback was not resolved")
			}
			if !test.want && got.Token != "" {
				t.Fatal("a shared credential was resolved outside its project and transport")
			}
		})
	}
	if !slices.Equal(store.ProjectGitCredentialWorkspaceHosts(ctx, project, member), []string{host}) {
		t.Fatal("workspace helper did not advertise the authorized Git endpoint")
	}
	t.Run("rotation keeps the existing token until the write succeeds", func(t *testing.T) {
		rotated := domain.ProjectGitCredentialInput{Host: host, Username: "rotated-service", Token: "synthetic-rotated-test-token"}
		checkOriginal := func() {
			t.Helper()
			got, ok := store.ProjectGitCredentialForEndpoint(ctx, project, member, host)
			if !ok || got.Token != token || got.GitUsername() != input.Username {
				t.Fatal("failed rotation changed the stored credential")
			}
		}
		for _, invalid := range []domain.ProjectGitCredentialInput{
			{Host: "invalid host", Username: rotated.Username, Token: rotated.Token},
			{Host: host, Username: "invalid\nname", Token: rotated.Token},
			{Host: host, Username: rotated.Username},
		} {
			if _, err := store.SaveProjectGitCredential(ctx, project, invalid); err == nil {
				t.Fatal("invalid rotation was accepted")
			}
		}
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := store.SaveProjectGitCredential(cancelled, project, rotated); err == nil {
			t.Fatal("cancelled rotation was accepted")
		}
		if err := store.DeleteProjectGitCredential(cancelled, project, listed.ID); err == nil {
			t.Fatal("cancelled delete was accepted")
		}
		t.Run("key unavailable", func(t *testing.T) {
			t.Setenv("AGENTFLOW_PROJECT_CREDENTIAL_KEY", "")
			if _, err := store.SaveProjectGitCredential(ctx, project, rotated); !errors.Is(err, ErrProjectCredentialKey) {
				t.Fatalf("unexpected key error: %v", err)
			}
			if _, ok := store.ProjectGitCredentialForEndpoint(ctx, project, member, host); ok {
				t.Fatal("credential resolved with the encryption key unavailable")
			}
		})
		checkOriginal()
		replacement, err := store.SaveProjectGitCredential(ctx, project, rotated)
		got, available := store.ProjectGitCredentialForEndpoint(ctx, project, member, host)
		if err != nil || replacement.ID != listed.ID || !available || got.Token != rotated.Token || got.GitUsername() != rotated.Username {
			t.Fatal("successful rotation did not replace the credential in place")
		}
	})

	t.Run("plaintext endpoint trust is enforced on every resolution", func(t *testing.T) {
		const scope = "http://plain.example.test"
		entry := PlatformGitHTTPHost{Host: "plain.example.test"}
		if err := store.CreatePlatformGitHTTPHost(ctx, &entry); err != nil {
			t.Fatal(err)
		}
		plain, err := store.SaveProjectGitCredential(ctx, project, domain.ProjectGitCredentialInput{Host: scope, Token: "synthetic-plain-test-token"})
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := store.ProjectGitCredentialForEndpoint(ctx, project, member, scope); !ok || got.Host != scope {
			t.Fatal("trusted bound endpoint did not resolve")
		}
		if err := store.DeletePlatformGitHTTPHost(ctx, entry.Host, entry.Revision); err != nil {
			t.Fatal(err)
		}
		if _, ok := store.ProjectGitCredentialForEndpoint(ctx, project, member, scope); ok {
			t.Fatal("credential resolved after its endpoint authorization was revoked")
		}
		if slices.Contains(store.ProjectGitCredentialWorkspaceHosts(ctx, project, member), scope) {
			t.Fatal("workspace advertised a revoked endpoint")
		}
		if err := store.DeleteProjectGitCredential(ctx, project, plain.ID); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a disabled project member cannot resolve credentials", func(t *testing.T) {
		if _, err := store.SetUserDisabled(member, true, "test-admin"); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := store.SetUserDisabled(member, false, "test-admin"); err != nil {
				t.Error(err)
			}
		}()
		if _, ok := store.ProjectGitCredentialForEndpoint(ctx, project, member, host); ok || len(store.ProjectGitCredentialWorkspaceHosts(ctx, project, member)) != 0 {
			t.Fatal("disabled member received access to project credentials")
		}
	})

	if err := store.SaveGitHTTPCredential(member, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Host: host, Name: "Account", Platform: domain.GitPlatformOther},
		Token:             "synthetic-personal-test-token",
	}); err != nil {
		t.Fatal(err)
	}
	if got := store.ExecutionGitHTTPCredentials(ctx, project, member, []string{remote})[host]; got.ProjectShared || got.Token != "synthetic-personal-test-token" {
		t.Fatal("shared credentials overrode the personal account")
	}
	if err := store.DeleteProjectGitCredential(ctx, project, listed.ID); err != nil {
		t.Fatal(err)
	}
	if _, available := store.ProjectGitCredentialForEndpoint(ctx, project, member, host); available {
		t.Fatal("deleted token still available through the credential helper")
	}
	if err := store.DeleteProjectGitCredential(ctx, project, listed.ID); !errors.Is(err, ErrProjectCredentialUnavailable) {
		t.Fatalf("repeated delete should report an unavailable credential: %v", err)
	}
}
