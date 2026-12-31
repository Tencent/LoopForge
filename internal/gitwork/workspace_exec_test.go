package gitwork

import "testing"

func TestWorkspacePushRemoteKeepsNamedOrigin(t *testing.T) {
	const https = "https://git.example.invalid/app.git"
	const ssh = "git@git.example.invalid:team/other.git"
	ctx := WithHTTPRemote(t.Context(), https)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"push", "origin", "HEAD:refs/heads/topic"}, https},
		{[]string{"push", "--force-with-lease=refs/heads/topic:abcd", "origin", "HEAD:refs/heads/topic"}, https},
		{[]string{"push", "--", ssh, ":refs/heads/topic"}, ssh},
		{[]string{"clone", "--branch", "origin", "--", ssh, "."}, ssh},
	} {
		if got := WorkspaceRemote(ctx, tc.args); got != tc.want {
			t.Errorf("remote for %v = %q, want %q", tc.args, got, tc.want)
		}
	}
}
