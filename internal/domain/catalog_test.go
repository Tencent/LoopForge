package domain

import "testing"

func TestCatalogVisibility(t *testing.T) {
	if !CatalogOwned("gslb", "gslb") {
		t.Fatal("owned item should match its project")
	}
	if CatalogOwned("", "gslb") {
		t.Fatal("legacy global item is not owned by a project")
	}
	if !CatalogSharedWith("", false, "gslb") {
		t.Fatal("legacy global item should appear as shared")
	}
	if CatalogSharedWith("gslb", true, "gslb") {
		t.Fatal("an owned item stays in the project tab even when shared")
	}
	if !CatalogSharedWith("gslb", true, "igtm") {
		t.Fatal("shared item should appear in another project's shared tab")
	}
	if CatalogSharedWith("gslb", false, "igtm") {
		t.Fatal("private item must not leak to another project")
	}
	if !CatalogVisible("gslb", false, "gslb") || CatalogVisible("gslb", false, "igtm") {
		t.Fatal("private catalog visibility is wrong")
	}
	// CatalogVisible is the single visibility rule for chat references,
	// reference pickers, scheduled tasks and run-time injection: an item is
	// visible to its own project, to every project when shared, and always when
	// it is platform-level (no projectId).
	for _, tc := range []struct {
		item, current string
		shared, want  bool
	}{
		{"", "gslb", false, true},
		{"gslb", "gslb", false, true},
		{"igtm", "gslb", false, false},
		{"igtm", "gslb", true, true},
		{"", "", false, true},
		{"igtm", "", false, false},
		{"igtm", "", true, true},
		{" gslb ", "gslb", false, true},
	} {
		if got := CatalogVisible(tc.item, tc.shared, tc.current); got != tc.want {
			t.Fatalf("CatalogVisible(%q, %t, %q) = %t, want %t", tc.item, tc.shared, tc.current, got, tc.want)
		}
	}
	for _, tc := range []struct {
		item   string
		shared bool
		want   bool
	}{
		{"", false, true},
		{"  ", false, true},
		{"gslb", false, false},
		{"gslb", true, true},
	} {
		if got := CatalogSharedAcrossProjects(tc.item, tc.shared); got != tc.want {
			t.Fatalf("CatalogSharedAcrossProjects(%q, %t) = %t, want %t", tc.item, tc.shared, got, tc.want)
		}
	}
	if !AssetVisible("", "gslb") || !AssetVisible("gslb", "gslb") || AssetVisible("igtm", "gslb") {
		t.Fatal("asset visibility is wrong")
	}
	if got := RunProjectID(Run{ExecutionContext: TelemetryContext{ProjectID: "gslb"}}, "other"); got != "gslb" {
		t.Fatalf("run project = %q", got)
	}
	if got := RunProjectID(Run{}, "gslb"); got != "gslb" {
		t.Fatalf("issue-linked run project = %q", got)
	}
	if got := KeepCatalogProjectID("", "gslb"); got != "gslb" {
		t.Fatalf("empty write should keep existing project: %q", got)
	}
	if got := KeepCatalogProjectID("igtm", "gslb"); got != "igtm" {
		t.Fatalf("explicit project should win: %q", got)
	}
}
