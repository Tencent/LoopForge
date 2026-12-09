package domain

import (
	"strings"
	"testing"

	"agentflow/internal/locale"
)

func dependencyFixture() []Issue {
	return []Issue{
		{ID: "sys", ProjectID: "p", Number: 1, Title: "订单系统", Status: "backlog"},
		{ID: "login", ProjectID: "p", Number: 2, Title: "登录", Status: "in_progress", ParentID: "sys"},
		{ID: "menu", ProjectID: "p", Number: 3, Title: "菜单权限", Status: "done", ParentID: "sys"},
		{ID: "orders", ProjectID: "p", Number: 4, Title: "订单模块", Status: "todo", ParentID: "sys", DependsOn: []string{"login", "menu", "deleted"}},
		{ID: "dropped", ProjectID: "p", Number: 5, Title: "报表", Status: "cancelled", ParentID: "sys"},
		{ID: "other", ProjectID: "q", Number: 1, Title: "别的项目", Status: "todo"},
	}
}

func TestUnmetIssuePrerequisitesListsUnfinishedDependenciesThenChildren(t *testing.T) {
	all := dependencyFixture()
	orders := all[3]
	unmet := UnmetIssuePrerequisites(orders, all)
	if len(unmet) != 1 || unmet[0].ID != "login" || unmet[0].Relation != IssuePrerequisiteDependency {
		t.Fatalf("orders unmet = %+v, want only the unfinished login dependency", unmet)
	}
	reason := IssuePrerequisitesBlockedReason(unmet, locale.Chinese)
	if reason != "前置需求未完成：#2 登录（进行中）" {
		t.Fatalf("reason = %q", reason)
	}

	parent := UnmetIssuePrerequisites(all[0], all)
	if len(parent) != 2 || parent[0].ID != "login" || parent[1].ID != "orders" || parent[0].Relation != IssuePrerequisiteChild {
		t.Fatalf("parent unmet = %+v, want the unfinished children by number without the cancelled one", parent)
	}
	if got := IssuePrerequisitesBlockedReason(parent, locale.English); !strings.HasPrefix(got, "Child requirements not completed: #2 登录 (In progress), #4") {
		t.Fatalf("english reason = %q", got)
	}

	all[1].Status = "done"
	if unmet := UnmetIssuePrerequisites(orders, all); len(unmet) != 0 {
		t.Fatalf("orders still waits for %+v after login finished", unmet)
	}
}

func TestCancelledDependencyStillBlocks(t *testing.T) {
	all := dependencyFixture()
	next := Issue{ID: "next", ProjectID: "p", Number: 6, DependsOn: []string{"dropped"}}
	if unmet := UnmetIssuePrerequisites(next, all); len(unmet) != 1 || unmet[0].ID != "dropped" {
		t.Fatalf("unmet = %+v, want the cancelled dependency", unmet)
	}
}

func TestValidateIssueRelations(t *testing.T) {
	all := dependencyFixture()
	cases := []struct {
		name  string
		issue Issue
		want  string
	}{
		{"standalone", Issue{ID: "new", ProjectID: "p"}, ""},
		{"valid child with dependency", Issue{ID: "new", ProjectID: "p", ParentID: "sys", DependsOn: []string{"orders"}}, ""},
		{"self parent", Issue{ID: "sys", ProjectID: "p", ParentID: "sys"}, "父需求不能是它自己"},
		{"missing parent", Issue{ID: "new", ProjectID: "p", ParentID: "nope"}, "父需求不存在"},
		{"parent in another project", Issue{ID: "new", ProjectID: "p", ParentID: "other"}, "父需求不存在"},
		{"under own child", Issue{ID: "sys", ProjectID: "p", ParentID: "login"}, "不能把需求挂到它自己的子需求下面"},
		{"self dependency", Issue{ID: "login", ProjectID: "p", ParentID: "sys", DependsOn: []string{"login"}}, "需求不能依赖它自己"},
		{"dependency in another project", Issue{ID: "new", ProjectID: "p", DependsOn: []string{"other"}}, "前置需求不存在"},
		{"dependency cycle", Issue{ID: "login", ProjectID: "p", ParentID: "sys", DependsOn: []string{"orders"}}, "依赖会形成循环等待：#2 → #4 → #2"},
		{"child waits for its parent", Issue{ID: "menu", ProjectID: "p", ParentID: "sys", Status: "done", DependsOn: []string{"sys"}}, "依赖会形成循环等待：#3 → #1 → #3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			NormalizeIssueRelations(&tc.issue)
			err := ValidateIssueRelations(tc.issue, all, locale.Chinese)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestValidateIssueRelationsBoundsPrerequisites(t *testing.T) {
	all := []Issue{{ID: "a", ProjectID: "p"}}
	issue := Issue{ID: "b", ProjectID: "p"}
	for i := 0; i <= MaxIssueDependencies; i++ {
		issue.DependsOn = append(issue.DependsOn, "a")
	}
	if err := ValidateIssueRelations(issue, all, locale.Chinese); err == nil {
		t.Fatal("too many prerequisites accepted")
	}
	NormalizeIssueRelations(&issue)
	if len(issue.DependsOn) != 1 {
		t.Fatalf("normalize kept %v", issue.DependsOn)
	}
}
