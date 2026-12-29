package gitwork

import (
	"errors"
	"testing"
	"time"
)

func TestGitNetworkTimeout(t *testing.T) {
	t.Setenv(NetworkTimeoutEnv, "")
	if got := gitNetworkTimeout(); got != defaultNetworkTimeout {
		t.Fatalf("empty = %v, want %v", got, defaultNetworkTimeout)
	}

	for _, bad := range []string{"0", "0s", "-5s", "invalid"} {
		t.Setenv(NetworkTimeoutEnv, bad)
		if got := gitNetworkTimeout(); got != defaultNetworkTimeout {
			t.Fatalf("invalid %q = %v, want %v", bad, got, defaultNetworkTimeout)
		}
	}

	t.Setenv(NetworkTimeoutEnv, "45s")
	if got := gitNetworkTimeout(); got != 45*time.Second {
		t.Fatalf("45s = %v, want 45s", got)
	}

	t.Setenv(NetworkTimeoutEnv, "90")
	if got := gitNetworkTimeout(); got != 90*time.Second {
		t.Fatalf("90 = %v, want 90s", got)
	}
}

func TestIsGitPushArgs(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"push", "origin", "HEAD"}, true},
		{[]string{"-c", "foo=bar", "push", "origin"}, true},
		{[]string{"-C", "/repo", "push"}, true},
		{[]string{"fetch", "origin"}, false},
		{[]string{"status"}, false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := isGitPushArgs(tc.args); got != tc.want {
			t.Fatalf("isGitPushArgs(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestClassifyAndRetryPushError(t *testing.T) {
	cases := []struct {
		err       string
		wantKind  string
		wantRetry bool
	}{
		{"context deadline exceeded", "timeout", true},
		{"Operation too slow. Less than 1000 bytes/sec transferred the last 30 seconds (low speed limit)", "timeout", true},
		{"fatal: unable to access: Could not resolve host: example.com", "network", true},
		{"fatal: TLS handshake timeout", "timeout", true},
		{"fatal: Authentication failed for 'https://example.com/repo.git/'", "auth", false},
		{"remote: Permission denied to repo", "auth", false},
		{"error: failed to push some refs: non-fast-forward", "non_fast_forward", false},
		{"context canceled", "canceled", false},
		{"fatal: remote rejected hook declined", "unknown", false},
	}
	for _, tc := range cases {
		err := errors.New(tc.err)
		if got := classifyPushError(err); got != tc.wantKind {
			t.Fatalf("classifyPushError(%q) = %q, want %q", tc.err, got, tc.wantKind)
		}
		if got := isRetryablePushError(err); got != tc.wantRetry {
			t.Fatalf("isRetryablePushError(%q) = %v, want %v", tc.err, got, tc.wantRetry)
		}
	}
}
