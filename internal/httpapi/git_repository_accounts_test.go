package httpapi

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitegress"
)

// gitRepositoryAccountFixture creates one project with one GitHub repository
// and one GitLab repository, plus a personal github.com account for the
// fixture user.
func gitRepositoryAccountFixture(t *testing.T) (cvBHTTPFixture, string) {
	t.Helper()
	f := cvBNewHTTPFixture(t)
	if err := f.s.PutProject(domain.Project{ID: "proj-repo-account", Name: "Repo Account", OwnerID: f.user.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRepository(domain.Repository{
		ID: "repo-gh", ProjectID: "proj-repo-account", Name: "api", Provider: "github",
		GongfengProjectID: "github:Acme/API", CloneURL: "https://github.com/Acme/API.git", DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PutRepository(domain.Repository{
		ID: "repo-gl", ProjectID: "proj-repo-account", Name: "gl", Provider: "gitlab",
		GongfengProjectID: "group/app", CloneURL: "https://gitlab.example.org/group/app.git", DefaultBranch: "main",
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SaveGitHTTPCredential(f.user.ID, "", domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · alice-corp", Host: "github.com", Platform: domain.GitPlatformGitHub},
		Token:             "ghp_fixture",
	}); err != nil {
		t.Fatal(err)
	}
	credentials, err := f.s.GitHTTPCredentials(f.user.ID)
	if err != nil || len(credentials) != 1 {
		t.Fatalf("credentials = %+v (%v)", credentials, err)
	}
	return f, credentials[0].ID
}

// stubGitHubAccess routes api.github.com to a test server, so the handler sees
// the same URL it uses in production.
func stubGitHubAccess(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	old := gitHTTPVerifyClient
	t.Cleanup(func() { gitHTTPVerifyClient = old })
	gitHTTPVerifyClient = func(gitegress.HTTPSHostLookup) *http.Client {
		transport := srv.Client().Transport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{RootCAs: transport.TLSClientConfig.RootCAs, ServerName: "example.com"}
		transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
		}
		return &http.Client{Transport: transport}
	}
}

func TestGitRepositoryAccountsOwnerOnly(t *testing.T) {
	f, _ := gitRepositoryAccountFixture(t)
	if err := f.s.PutUser(domain.User{ID: 2, LoginName: "someone-else"}); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/users/%d/git-repository-accounts", f.user.ID)
	if resp := cvBRequest(t, f, http.MethodGet, path, nil, true); resp.Code != http.StatusOK || strings.TrimSpace(resp.Body.String()) != "[]" {
		t.Fatalf("empty list = %d %s", resp.Code, resp.Body.String())
	}
	if resp := cvBRequest(t, f, http.MethodGet, "/api/users/2/git-repository-accounts", nil, true); resp.Code != http.StatusForbidden {
		t.Fatalf("another user's choices = %d", resp.Code)
	}
	if resp := cvBRequest(t, f, http.MethodPut, "/api/users/2/git-repository-accounts", map[string]any{"repositoryId": "repo-gh", "credentialId": ""}, true); resp.Code != http.StatusForbidden {
		t.Fatalf("another user's save = %d", resp.Code)
	}
	if resp := cvBRequest(t, f, http.MethodPut, path, map[string]any{"repositoryId": "repo-gh", "credentialId": ""}, false); resp.Code == http.StatusOK {
		t.Fatal("an unauthenticated save must not succeed")
	}
}

func TestSaveGitRepositoryAccountRequestProblems(t *testing.T) {
	f, _ := gitRepositoryAccountFixture(t)
	path := fmt.Sprintf("/api/users/%d/git-repository-accounts", f.user.ID)
	cases := []struct {
		name string
		body map[string]any
		want int
		code string
	}{
		{"gitlab", map[string]any{"repositoryId": "repo-gl", "credentialId": ""}, http.StatusBadRequest, domain.GitAccountNotGitHub},
		{"missing repository", map[string]any{"repositoryId": "repo-missing", "credentialId": ""}, http.StatusNotFound, domain.GitAccountRepositoryMissing},
		{"unknown account", map[string]any{"repositoryId": "repo-gh", "credentialId": "git-account-nope"}, http.StatusNotFound, domain.GitAccountAccountMissing},
		{"empty repository", map[string]any{"repositoryId": "", "credentialId": ""}, http.StatusBadRequest, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := cvBRequest(t, f, http.MethodPut, path, c.body, true)
			if resp.Code != c.want {
				t.Fatalf("status = %d %s", resp.Code, resp.Body.String())
			}
			var body map[string]any
			_ = json.Unmarshal(resp.Body.Bytes(), &body)
			if got, _ := body["code"].(string); got != c.code {
				t.Fatalf("code = %q, want %q (%s)", got, c.code, resp.Body.String())
			}
		})
	}
	// Another member's account is invisible: the same answer as an unknown id.
	if err := f.s.PutUser(domain.User{ID: 2, LoginName: "other-member"}); err != nil {
		t.Fatal(err)
	}
	otherAccount := saveForeignGitHubAccount(t, f, 2)
	resp := cvBRequest(t, f, http.MethodPut, path, map[string]any{"repositoryId": "repo-gh", "credentialId": otherAccount}, true)
	if resp.Code != http.StatusNotFound || !strings.Contains(resp.Body.String(), domain.GitAccountAccountMissing) {
		t.Fatalf("foreign account = %d %s", resp.Code, resp.Body.String())
	}
}

func saveForeignGitHubAccount(t *testing.T, f cvBHTTPFixture, userID int64) string {
	t.Helper()
	// Two accounts: the second gets a random id that cannot collide with the
	// caller's host-derived first-account id.
	for _, token := range []string{"ghp_foreign", "ghp_foreign_two"} {
		if err := f.s.SaveGitHTTPCredential(userID, "", domain.GitHTTPCredentialSecret{
			GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · somebody", Host: "github.com", Platform: domain.GitPlatformGitHub},
			Token:             token,
		}); err != nil {
			t.Fatal(err)
		}
	}
	credentials, err := f.s.GitHTTPCredentials(userID)
	if err != nil || len(credentials) != 2 {
		t.Fatalf("foreign credentials = %+v (%v)", credentials, err)
	}
	return credentials[1].ID
}

func TestSaveGitRepositoryAccountChecksAccess(t *testing.T) {
	f, credentialID := gitRepositoryAccountFixture(t)
	path := fmt.Sprintf("/api/users/%d/git-repository-accounts", f.user.ID)
	body := map[string]any{"repositoryId": "repo-gh", "credentialId": credentialID}
	cases := []struct {
		name      string
		handler   http.HandlerFunc
		want      int
		code      string
		warning   string
		selection bool
	}{
		{
			name: "writable",
			handler: func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/acme/api":
					_, _ = w.Write([]byte(`{"permissions":{"push":true}}`))
				default:
					http.NotFound(w, r)
				}
			},
			want: http.StatusOK, selection: true,
		},
		{
			name: "read only",
			handler: func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/acme/api":
					_, _ = w.Write([]byte(`{"permissions":{"push":false}}`))
				default:
					http.NotFound(w, r)
				}
			},
			want: http.StatusOK, warning: domain.GitAccountReadOnlyWarning, selection: true,
		},
		{
			name: "expired",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
			},
			want: http.StatusUnprocessableEntity, code: domain.GitAccountExpired,
		},
		{
			name: "no access",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNotFound)
			},
			want: http.StatusUnprocessableEntity, code: domain.GitAccountNoAccess,
		},
		{
			name: "forbidden repository",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusForbidden)
			},
			want: http.StatusUnprocessableEntity, code: domain.GitAccountNoAccess,
		},
		{
			name: "server error",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			want: http.StatusBadGateway, code: domain.GitAccountUnreachable,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := f.s.SaveGitRepositoryAccount(f.user.ID, "github.com", "acme/api", ""); err != nil {
				t.Fatal(err)
			}
			stubGitHubAccess(t, c.handler)
			resp := cvBRequest(t, f, http.MethodPut, path, body, true)
			if resp.Code != c.want {
				t.Fatalf("status = %d %s", resp.Code, resp.Body.String())
			}
			var decoded struct {
				Code       string                       `json:"code"`
				Error      string                       `json:"error"`
				Warning    string                       `json:"warning"`
				WarningTag string                       `json:"warningCode"`
				RepoPath   string                       `json:"repoPath"`
				Selection  *domain.GitRepositoryAccount `json:"selection"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &decoded); err != nil {
				t.Fatalf("decode %s: %v", resp.Body.String(), err)
			}
			if c.code != "" && decoded.Code != c.code {
				t.Fatalf("code = %q, want %q (%s)", decoded.Code, c.code, resp.Body.String())
			}
			if c.code != "" && decoded.Error == "" {
				t.Fatalf("an error response must carry a message: %s", resp.Body.String())
			}
			if c.warning != "" && (decoded.WarningTag != c.warning || decoded.Warning == "") {
				t.Fatalf("warning = %q %q", decoded.WarningTag, decoded.Warning)
			}
			if c.selection {
				if decoded.Selection == nil || decoded.Selection.RepoPath != "acme/api" || decoded.Selection.CredentialID != credentialID {
					t.Fatalf("selection = %+v", decoded.Selection)
				}
				// The choice is listed for the owner.
				list := cvBRequest(t, f, http.MethodGet, path, nil, true)
				var selections []domain.GitRepositoryAccount
				if err := json.Unmarshal(list.Body.Bytes(), &selections); err != nil || len(selections) != 1 {
					t.Fatalf("list = %s", list.Body.String())
				}
			} else {
				list := cvBRequest(t, f, http.MethodGet, path, nil, true)
				if strings.TrimSpace(list.Body.String()) != "[]" {
					t.Fatalf("a rejected choice must not be saved: %s", list.Body.String())
				}
			}
		})
	}
}

// A network failure is reported as unreachable and nothing is written.
func TestSaveGitRepositoryAccountUnreachable(t *testing.T) {
	f, credentialID := gitRepositoryAccountFixture(t)
	path := fmt.Sprintf("/api/users/%d/git-repository-accounts", f.user.ID)
	old := gitHTTPVerifyClient
	t.Cleanup(func() { gitHTTPVerifyClient = old })
	gitHTTPVerifyClient = func(gitegress.HTTPSHostLookup) *http.Client {
		return &http.Client{Transport: failingTransport{}}
	}
	resp := cvBRequest(t, f, http.MethodPut, path, map[string]any{"repositoryId": "repo-gh", "credentialId": credentialID}, true)
	if resp.Code != http.StatusBadGateway || !strings.Contains(resp.Body.String(), domain.GitAccountUnreachable) {
		t.Fatalf("unreachable = %d %s", resp.Code, resp.Body.String())
	}
	list := cvBRequest(t, f, http.MethodGet, path, nil, true)
	if strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatalf("unreachable must not save: %s", list.Body.String())
	}
}

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("network unreachable")
}

func TestGitRepositoryAccountFollowCurrentAndDelete(t *testing.T) {
	f, credentialID := gitRepositoryAccountFixture(t)
	path := fmt.Sprintf("/api/users/%d/git-repository-accounts", f.user.ID)
	stubGitHubAccess(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"permissions":{"push":true}}`))
	})
	if resp := cvBRequest(t, f, http.MethodPut, path, map[string]any{"repositoryId": "repo-gh", "credentialId": credentialID}, true); resp.Code != http.StatusOK {
		t.Fatalf("save = %d %s", resp.Code, resp.Body.String())
	}
	resp := cvBRequest(t, f, http.MethodPut, path, map[string]any{"repositoryId": "repo-gh", "credentialId": ""}, true)
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"selection":null`) || !strings.Contains(resp.Body.String(), `"repoPath":"acme/api"`) {
		t.Fatalf("follow current = %d %s", resp.Code, resp.Body.String())
	}
	list := cvBRequest(t, f, http.MethodGet, path, nil, true)
	if strings.TrimSpace(list.Body.String()) != "[]" {
		t.Fatalf("follow current must leave no record: %s", list.Body.String())
	}
}

func TestGitHTTPCredentialsExposeAuthKindOverHTTP(t *testing.T) {
	f, _ := gitRepositoryAccountFixture(t)
	path := fmt.Sprintf("/api/users/%d/git-http-credentials", f.user.ID)
	resp := cvBRequest(t, f, http.MethodGet, path, nil, true)
	if resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), `"authKind":"token"`) {
		t.Fatalf("authKind = %d %s", resp.Code, resp.Body.String())
	}
}

func TestVerifyGitHTTPCredentialExpiredCode(t *testing.T) {
	f, credentialID := gitRepositoryAccountFixture(t)
	stubGitHubAccess(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	path := fmt.Sprintf("/api/users/%d/git-http-credentials/%s/verify", f.user.ID, credentialID)
	resp := cvBRequest(t, f, http.MethodPost, path, map[string]any{}, true)
	if resp.Code != http.StatusOK {
		t.Fatalf("verify = %d %s", resp.Code, resp.Body.String())
	}
	var body struct {
		Valid bool   `json:"valid"`
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Valid || body.Code != domain.GitAccountExpired || body.Error == "" {
		t.Fatalf("verify result = %+v", body)
	}
}
