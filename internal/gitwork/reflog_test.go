package gitwork

import (
	"slices"
	"testing"
)

func TestReflogFallbackOnlyForPreparation(t *testing.T) {
	t.Setenv("EMAIL", "original@example.test")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"clone", "--progress", "url"}, "loopforge@localhost.invalid"},
		{[]string{"-C", "checkout-path", "checkout", "-B", "test"}, "loopforge@localhost.invalid"},
		{[]string{"-c", "foo.bar=baz", "fetch", "origin"}, "loopforge@localhost.invalid"},
		{[]string{"commit", "-m", "checkout"}, "original@example.test"},
		{[]string{"-C", "clone", "merge", "branch"}, "original@example.test"},
		{[]string{"pull", "origin"}, "original@example.test"},
		{[]string{"tag", "-a", "v1"}, "original@example.test"},
	} {
		c := command(t.Context(), t.TempDir(), nil, tc.args)
		if !slices.Contains(c.Env, "EMAIL="+tc.want) {
			t.Errorf("unexpected email for %v", tc.args)
		}
	}
}
