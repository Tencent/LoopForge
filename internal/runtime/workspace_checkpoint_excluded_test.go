package runtime

import "testing"

func TestCheckpointExclusionNames(t *testing.T) {
	cases := []struct {
		path             string
		capture, restore bool
	}{
		{"src/main.go", false, false},
		{".agentflow", true, true},
		{"repo/.agentflow/token", true, true},
		{"a/node_modules/x.js", true, false},
		{"pkg/.cache/blob", true, false},
		{"py/__pycache__/m.pyc", true, false},
		{".zvec-grep/index", true, false},
		{"deep/.zvec-grep", true, false},
		{"app/.next/server/chunk.js", true, false},
		{"web/src/.umi/core/routes.ts", true, false},
		{"web/src/.umi-production/umi.ts", true, false},
		{"web/.mfsu/mf-dep____vendor.js", true, false},
		{"web/.nuxt/dist/server.mjs", true, false},
		{".turbo/cache/abc.tar.zst", true, false},
		{"web/.vite/deps/react.js", true, false},
		{"web/.parcel-cache/data", true, false},
		{".cache2/file", false, false},
		{"my_node_modules/a", false, false},
		{"docs/.agentflow.md", false, false},
	}
	for _, tc := range cases {
		if got := checkpointExcluded(tc.path); got != tc.capture {
			t.Errorf("checkpointExcluded(%q) = %v, want %v", tc.path, got, tc.capture)
		}
		if got := checkpointRestoreExcluded(tc.path); got != tc.restore {
			t.Errorf("checkpointRestoreExcluded(%q) = %v, want %v", tc.path, got, tc.restore)
		}
	}
}

func TestCheckpointExcludedNamesDoNotAliasRestoreNames(t *testing.T) {
	if len(checkpointRestoreExcludedNames) != 1 || len(checkpointExcludedNames) != 13 {
		t.Fatalf("unexpected exclusion lists: restore=%v capture=%v", checkpointRestoreExcludedNames, checkpointExcludedNames)
	}
}
