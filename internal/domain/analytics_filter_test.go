package domain

import "testing"

func TestAnalyticsFilterMatchesProject(t *testing.T) {
	cases := []struct {
		name   string
		filter AnalyticsFilter
		id     string
		want   bool
	}{
		{name: "unrestricted", filter: AnalyticsFilter{}, id: "p1", want: true},
		{name: "empty scope means no projects", filter: AnalyticsFilter{ProjectIDs: []string{}}, id: "p1", want: false},
		{name: "in scope", filter: AnalyticsFilter{ProjectIDs: []string{"p0", "p1"}}, id: "p1", want: true},
		{name: "out of scope", filter: AnalyticsFilter{ProjectIDs: []string{"p0"}}, id: "p1", want: false},
		{name: "exact match only", filter: AnalyticsFilter{ProjectIDs: []string{"P1"}}, id: "p1", want: false},
		{name: "project id narrows", filter: AnalyticsFilter{ProjectID: "p0"}, id: "p1", want: false},
		{name: "project id matches", filter: AnalyticsFilter{ProjectID: "p1"}, id: "p1", want: true},
		{name: "project id still needs scope", filter: AnalyticsFilter{ProjectID: "p1", ProjectIDs: []string{"p0"}}, id: "p1", want: false},
		{name: "project id and scope", filter: AnalyticsFilter{ProjectID: "p1", ProjectIDs: []string{"p1"}}, id: "p1", want: true},
	}
	for _, tc := range cases {
		if got := tc.filter.MatchesProject(tc.id); got != tc.want {
			t.Errorf("%s: MatchesProject(%q) = %v, want %v", tc.name, tc.id, got, tc.want)
		}
	}
}

func TestAnalyticsFilterMatchesPersonalScope(t *testing.T) {
	ownScope := AnalyticsFilter{ProjectIDs: []string{"p1"}, PersonalOwnerID: 7}
	if !ownScope.MatchesPersonalSession("p1", 8) {
		t.Fatal("project session in allowed project should match")
	}
	if !ownScope.MatchesPersonalSession("", 7) {
		t.Fatal("caller's own project-less session should match")
	}
	if ownScope.MatchesPersonalSession("", 8) {
		t.Fatal("another user's project-less session must not match")
	}
	if !ownScope.MatchesPersonalRun("", true, 7) {
		t.Fatal("caller's own project-less workspace run should match")
	}
	if ownScope.MatchesPersonalRun("", false, 7) {
		t.Fatal("non-workspace project-less run must not match personal scope")
	}
	if ownScope.MatchesPersonalRun("", true, 8) {
		t.Fatal("another user's project-less workspace run must not match")
	}

	excluded := AnalyticsFilter{PersonalOwnerID: -1}
	if excluded.MatchesPersonalSession("", 7) || excluded.MatchesPersonalRun("", true, 7) {
		t.Fatal("PersonalOwnerID < 0 must exclude project-less personal records even when ProjectIDs is nil")
	}
	if !excluded.MatchesPersonalSession("p1", 7) {
		t.Fatal("PersonalOwnerID < 0 must still allow project-scoped records")
	}

	projectPinned := AnalyticsFilter{ProjectID: "p1", PersonalOwnerID: 7}
	if projectPinned.MatchesPersonalSession("", 7) || projectPinned.MatchesPersonalRun("", true, 7) {
		t.Fatal("explicit ProjectID must never pull in project-less records")
	}
}
