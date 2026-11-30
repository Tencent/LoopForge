package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// toServer sends every request to srv, keeping path and headers.
type toServer struct{ srv *httptest.Server }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	target, _ := url.Parse(t.srv.URL)
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = target.Scheme, target.Host
	return http.DefaultTransport.RoundTrip(r)
}

func TestVerifyGitLabRepositoryOnlyToken(t *testing.T) {
	selfStatus, selfBody := http.StatusOK, `{"active":true,"revoked":false,"scopes":["read_repository","write_repository"]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "glpat-x" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v4/user":
			w.WriteHeader(http.StatusForbidden)
		case "/api/v4/personal_access_tokens/self":
			w.WriteHeader(selfStatus)
			_, _ = w.Write([]byte(selfBody))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	client := &http.Client{Transport: toServer{srv}}
	cred := domain.GitHTTPCredentialSecret{GitHTTPCredential: domain.GitHTTPCredential{Platform: domain.GitPlatformGitLab, Host: "gitlab.example.test"}, Token: "glpat-x"}
	ctx := context.Background()

	// /user 403 but the token has repository scopes: valid for Git.
	got := verifyGitHTTPToken(ctx, cred, client)
	if !got.Valid || got.Error != "" || !strings.Contains(got.Note, "仓库读写") || len(got.Scopes) != 2 {
		t.Fatalf("repository token = %+v", got)
	}
	// GitLab will not describe the token either: unverified, not invalid.
	selfStatus = http.StatusForbidden
	if got := verifyGitHTTPToken(ctx, cred, client); got.Valid || got.Error != "" || !strings.Contains(got.Note, "无法在线确认") {
		t.Fatalf("undescribed token = %+v", got)
	}
	// No repository scope or revoked: invalid.
	selfStatus, selfBody = http.StatusOK, `{"active":true,"scopes":["read_registry"]}`
	if got := verifyGitHTTPToken(ctx, cred, client); got.Valid || !strings.Contains(got.Error, "没有仓库读写范围") {
		t.Fatalf("registry-only token = %+v", got)
	}
	selfBody = `{"active":false,"revoked":true,"scopes":["read_repository"]}`
	if got := verifyGitHTTPToken(ctx, cred, client); got.Valid || !strings.Contains(got.Error, "已撤销") {
		t.Fatalf("revoked token = %+v", got)
	}
	// A wrong token still fails on /user.
	cred.Token = "wrong"
	if got := verifyGitHTTPToken(ctx, cred, client); got.Valid || !strings.Contains(got.Error, "401") {
		t.Fatalf("wrong token = %+v", got)
	}
}
