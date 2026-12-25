package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestCodeupCandidateDoesNotOverwriteStoredCredential(t *testing.T) {
	base, userID := githubTestHandler(t)
	h := newCodeupHandlers(base.deps)
	const path = "/api/auth/codeup/verify"
	cred := domain.GitHTTPCredentialSecret{
		GitHTTPCredential: domain.GitHTTPCredential{Host: domain.CodeupRepoHost, Name: "Codeup", Platform: domain.GitPlatformCodeup, Username: "clone"},
		Token:             "original",
	}
	if err := h.repo.SaveGitHTTPCredential(userID, "", cred); err != nil {
		t.Fatal(err)
	}
	h.client.Transport = githubTestTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != domain.CodeupAPIBase+"/oapi/v1/platform/user" || req.Method != http.MethodGet {
			t.Fatalf("unexpected endpoint %s", req.URL)
		}
		switch req.Header.Get("x-yunxiao-token") {
		case "valid-candidate":
			return githubTestResponse(`{"username":"clone"}`), nil
		case "rejected":
			res := githubTestResponse(`{}`)
			res.StatusCode = http.StatusUnauthorized
			return res, nil
		case "network-error":
			return nil, errors.New("network-error")
		default:
			t.Fatal("unexpected credential sent")
			return nil, nil
		}
	})
	for _, token := range []string{"rejected", "network-error", "valid-candidate"} {
		c, w := githubTestContext(userID, http.MethodPost, path, `{"username":"clone","token":"`+token+`"}`)
		h.verify(c)
		var result gitTokenVerifyResult
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Valid != (token == "valid-candidate") || (!result.Valid && result.Error == "") || strings.Contains(w.Body.String(), token) {
			t.Fatalf("unexpected verification response: %d %s", w.Code, w.Body.String())
		}
		stored, ok := h.repo.GitHTTPCredentialForHost(t.Context(), userID, domain.CodeupRepoHost)
		if !ok || stored.Token != cred.Token {
			t.Fatal("candidate verification changed the saved token")
		}
	}
	f := cvBNewHTTPFixture(t)
	req := authedRequest(t, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"token":""}`)), f.user)
	req.Header.Set("Origin", "http://"+req.Host)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("empty token: %d %s", w.Code, w.Body.String())
	}
}

func TestCodeupSSHRepositoryBinding(t *testing.T) {
	for _, tc := range []struct{ url, provider string }{
		{"git@codeup.aliyun.com:org/team/app.git", ""},
		{"ssh://git@codeup.aliyun.com:22/org/team/app.git", "codeup"},
		{"codeup:org/team/app", ""},
		{"git@codeup.aliyun.com:org/team/app.git", domain.RepositoryProviderSSH},
	} {
		f := cvBNewHTTPFixture(t)
		resp := cvBRequest(t, f, http.MethodPost, "/api/repositories", map[string]string{"projectId": "platform", "repoUrl": tc.url, "provider": tc.provider}, true)
		var r domain.Repository
		if resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &r) != nil {
			t.Fatalf("save %s: %d %s", tc.url, resp.Code, resp.Body.String())
		}
		stored, ok := f.s.Repository(r.ID)
		if !ok {
			t.Fatal("repository was not persisted")
		}
		if tc.provider == domain.RepositoryProviderSSH {
			if stored.Provider != tc.provider || stored.GongfengProjectID != "" {
				t.Fatalf("explicit SSH changed: %+v", stored)
			}
			continue
		}
		if stored.Provider != domain.RepositoryProviderCodeup || stored.GongfengProjectID != "codeup:org/team/app" || stored.CloneURL != "https://codeup.aliyun.com/org/team/app.git" {
			t.Fatalf("saved %s as %+v", tc.url, stored)
		}
	}
}

func TestCodeupRejectsOtherHosts(t *testing.T) {
	_, err := gitHTTPCredentialFromInput(gitHTTPCredentialInput{Name: "wrong", Host: "github.com", Platform: domain.GitPlatformCodeup, Token: "github-only"})
	if err == nil {
		t.Fatal("Codeup must not accept a GitHub credential")
	}
}
