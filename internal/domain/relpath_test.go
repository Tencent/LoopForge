package domain

import "testing"

func TestSanitizeWorkspaceRelPath(t *testing.T) {
	cases := []struct {
		raw   string
		clean string
		ok    bool
	}{
		{raw: "dist", clean: "dist", ok: true},
		{raw: " docs/v2 ", clean: "docs/v2", ok: true},
		{raw: "frontend/dist", clean: "frontend/dist", ok: true},
		{raw: "dist/index.html", clean: "dist/index.html", ok: true},
		{raw: "dist/./x", clean: "dist/x", ok: true},
		{raw: "dist/.", clean: "dist", ok: true},
		{raw: "./dist", clean: "dist", ok: true},
		{raw: "", ok: false},
		{raw: "   ", ok: false},
		// "." is accepted by a plain substring check but rejected when the
		// path is actually resolved — the run-1796275018382318171 failure.
		{raw: ".", ok: false},
		{raw: "./", ok: false},
		{raw: "..", ok: false},
		{raw: "../dist", ok: false},
		{raw: "dist/..", ok: false},
		{raw: "dist/../build", ok: false},
		{raw: "/dist", ok: false},
		{raw: "a\\b", ok: false},
		{raw: "\\", ok: false},
		{raw: "%2e%2e", ok: false},
		{raw: "dist/%2e%2e", ok: false},
		{raw: "a\x00b", ok: false},
	}
	for _, tc := range cases {
		clean, err := SanitizeWorkspaceRelPath(tc.raw)
		if tc.ok {
			if err != nil || clean != tc.clean {
				t.Fatalf("SanitizeWorkspaceRelPath(%q) = %q, %v; want %q, nil", tc.raw, clean, err, tc.clean)
			}
			continue
		}
		if err == nil {
			t.Fatalf("SanitizeWorkspaceRelPath(%q) = %q, nil; want an error", tc.raw, clean)
		}
	}
}
