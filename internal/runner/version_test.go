package runner

import (
	"testing"

	"agentflow/internal/domain"
)

// A runner built from this module must satisfy the capability gates it ships.
// 0.13.5 once shipped with a self-reported 0.13.4: the engine refused every run
// that used a repository-specific GitHub account ("upgrade to 0.13.5", which
// was the running build) and the credential filter dropped every
// "github.com/owner/repo" key, so the relay never received the chosen account.
func TestVersionReportsEveryCapabilityTheRunnerShips(t *testing.T) {
	if Version() != domain.LatestRunnerVersion {
		t.Fatalf("runner reports %s, the newest capability is %s", Version(), domain.LatestRunnerVersion)
	}
	self := domain.Runner{RunnerVersion: Version()}
	for _, support := range []struct {
		feature string
		ok      bool
	}{
		{"project shared git credentials", self.SupportsProjectSharedGitCredentials()},
		{"GitHub repository accounts", self.SupportsGitHubRepositoryAccounts()},
	} {
		if !support.ok {
			t.Fatalf("this runner (%s) does not support %s", Version(), support.feature)
		}
	}
}

// The same version gate decides whether repository keys reach the execution
// machine relay; a current runner must forward them untouched.
func TestCurrentRunnerKeepsRepositoryCredentialKeys(t *testing.T) {
	self := domain.Runner{RunnerVersion: Version()}
	key := domain.GitRepositoryCredentialKey(domain.GitRepositoryHostGitHub, "acme/api")
	credentials := map[string]domain.GitHTTPExecutionCredential{
		domain.GitRepositoryHostGitHub: {GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · current", Host: domain.GitRepositoryHostGitHub}, Token: "current-token"},
		key:                            {GitHTTPCredential: domain.GitHTTPCredential{Name: "GitHub · chosen", Host: domain.GitRepositoryHostGitHub}, Token: "chosen-token"},
	}
	filtered := self.FilterGitHTTPCredentials(credentials)
	if got := filtered[key].Token; got != "chosen-token" {
		t.Fatalf("repository key %q = %q, want the chosen account", key, got)
	}
	if got := filtered[domain.GitRepositoryHostGitHub].Token; got != "current-token" {
		t.Fatalf("host key = %q", got)
	}
}
