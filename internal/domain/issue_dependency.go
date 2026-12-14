package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"agentflow/internal/locale"
)

// MaxIssueDependencies bounds how many prerequisites one requirement lists.
const MaxIssueDependencies = 50

const (
	// IssuePrerequisiteDependency is a requirement listed in DependsOn.
	IssuePrerequisiteDependency = "dependency"
	// IssuePrerequisiteChild is a child the parent integrates.
	IssuePrerequisiteChild = "child"
)

// IssuePrerequisite is one unfinished requirement another one waits for.
type IssuePrerequisite struct {
	ID       string `json:"id"`
	Number   int    `json:"number"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Relation string `json:"relation"`
}

// NormalizeIssueRelations trims the parent and drops blank or repeated
// prerequisites.
func NormalizeIssueRelations(issue *Issue) {
	issue.ParentID = strings.TrimSpace(issue.ParentID)
	issue.DependsOn = compactStrings(issue.DependsOn)
}

// UnmetIssuePrerequisites lists what issue still waits for among
// projectIssues: unfinished DependsOn entries in their listed order, then the
// unfinished children by number. A deleted prerequisite no longer blocks. A
// cancelled child left the parent's scope, while a cancelled dependency still
// blocks because the downstream requirement lost an input someone must replace.
func UnmetIssuePrerequisites(issue Issue, projectIssues []Issue) []IssuePrerequisite {
	byID := make(map[string]Issue, len(projectIssues))
	for _, other := range projectIssues {
		if other.ProjectID == issue.ProjectID {
			byID[other.ID] = other
		}
	}
	var out []IssuePrerequisite
	for _, id := range issue.DependsOn {
		dep, ok := byID[strings.TrimSpace(id)]
		if !ok || dep.ID == issue.ID || dep.Completed() {
			continue
		}
		out = append(out, issuePrerequisite(dep, IssuePrerequisiteDependency))
	}
	var children []IssuePrerequisite
	for _, child := range byID {
		if child.ID == issue.ID || strings.TrimSpace(child.ParentID) != issue.ID || child.Completed() || child.Status == "cancelled" {
			continue
		}
		children = append(children, issuePrerequisite(child, IssuePrerequisiteChild))
	}
	sort.Slice(children, func(i, j int) bool { return children[i].Number < children[j].Number })
	return append(out, children...)
}

func issuePrerequisite(issue Issue, relation string) IssuePrerequisite {
	return IssuePrerequisite{ID: issue.ID, Number: issue.Number, Title: issue.Title, Status: issue.Status, Relation: relation}
}

// IssuePrerequisitesBlockedReason explains why a requirement waiting for
// unmet cannot start a LOOP yet. It is empty when nothing is unmet.
func IssuePrerequisitesBlockedReason(unmet []IssuePrerequisite, lang locale.Language) string {
	var deps, children []string
	for _, p := range unmet {
		label := fmt.Sprintf("#%d %s%s", p.Number, shortIssueTitle(p.Title), lang.Text("（"+issueStatusText(p.Status, lang)+"）", " ("+issueStatusText(p.Status, lang)+")"))
		if p.Relation == IssuePrerequisiteChild {
			children = append(children, label)
		} else {
			deps = append(deps, label)
		}
	}
	sep := lang.Text("、", ", ")
	var parts []string
	if len(deps) > 0 {
		parts = append(parts, lang.Text("前置需求未完成：", "Prerequisites not completed: ")+strings.Join(deps, sep))
	}
	if len(children) > 0 {
		parts = append(parts, lang.Text("子需求未完成：", "Child requirements not completed: ")+strings.Join(children, sep))
	}
	return strings.Join(parts, lang.Text("；", "; "))
}

func shortIssueTitle(title string) string {
	runes := []rune(strings.TrimSpace(title))
	if len(runes) > 40 {
		return string(runes[:40]) + "…"
	}
	return string(runes)
}

func issueStatusText(status string, lang locale.Language) string {
	switch status {
	case "backlog":
		return lang.Text("待规划", "Backlog")
	case "todo":
		return lang.Text("待处理", "Todo")
	case "in_progress":
		return lang.Text("进行中", "In progress")
	case "in_review":
		return lang.Text("评审中", "In review")
	case "blocked":
		return lang.Text("已阻塞", "Blocked")
	case "cancelled":
		return lang.Text("已取消", "Cancelled")
	case "":
		return lang.Text("未开始", "Not started")
	}
	return status
}

// ValidateIssueRelations checks the parent and prerequisites of a
// normalized issue against the other requirements of its project.
// projectIssues may still hold the stored copy of issue; issue replaces it.
func ValidateIssueRelations(issue Issue, projectIssues []Issue, lang locale.Language) error {
	byID := make(map[string]Issue, len(projectIssues)+1)
	for _, other := range projectIssues {
		if other.ProjectID == issue.ProjectID {
			byID[other.ID] = other
		}
	}
	if issue.ID != "" {
		if stored, ok := byID[issue.ID]; ok && issue.Number == 0 {
			issue.Number = stored.Number
		}
		byID[issue.ID] = issue
	}
	if len(issue.DependsOn) > MaxIssueDependencies {
		return errors.New(lang.Text(fmt.Sprintf("前置需求最多 %d 条", MaxIssueDependencies), fmt.Sprintf("A requirement can list at most %d prerequisites", MaxIssueDependencies)))
	}
	if issue.ParentID != "" {
		if issue.ParentID == issue.ID {
			return errors.New(lang.Text("父需求不能是它自己", "A requirement cannot be its own parent"))
		}
		if _, ok := byID[issue.ParentID]; !ok {
			return errors.New(lang.Text("父需求不存在或不属于当前项目："+issue.ParentID, "The parent requirement does not exist in this project: "+issue.ParentID))
		}
		seen := map[string]bool{}
		for id := issue.ParentID; id != ""; id = strings.TrimSpace(byID[id].ParentID) {
			if id == issue.ID {
				return errors.New(lang.Text("不能把需求挂到它自己的子需求下面", "A requirement cannot be placed under one of its own children"))
			}
			if seen[id] {
				break
			}
			seen[id] = true
		}
	}
	for _, id := range issue.DependsOn {
		if id == issue.ID {
			return errors.New(lang.Text("需求不能依赖它自己", "A requirement cannot depend on itself"))
		}
		if _, ok := byID[id]; !ok {
			return errors.New(lang.Text("前置需求不存在或不属于当前项目："+id, "The prerequisite does not exist in this project: "+id))
		}
	}
	if cycle := issueWaitCycle(issue.ID, byID); len(cycle) > 0 {
		labels := make([]string, 0, len(cycle))
		for _, id := range cycle {
			labels = append(labels, fmt.Sprintf("#%d", byID[id].Number))
		}
		return errors.New(lang.Text("依赖会形成循环等待：", "The dependencies would wait on each other: ") + strings.Join(labels, " → "))
	}
	return nil
}

// issueWaitCycle returns a path start → … → start through the wait-for
// graph, where a requirement waits for its DependsOn and its children. Every
// edge an edit adds touches the edited requirement, so a new cycle passes
// through start.
func issueWaitCycle(start string, byID map[string]Issue) []string {
	if start == "" {
		return nil
	}
	children := map[string][]string{}
	for id, issue := range byID {
		if parent := strings.TrimSpace(issue.ParentID); parent != "" {
			children[parent] = append(children[parent], id)
		}
	}
	for _, ids := range children {
		sort.Strings(ids)
	}
	waits := func(id string) []string {
		return append(append([]string(nil), byID[id].DependsOn...), children[id]...)
	}
	visited := map[string]bool{}
	var path []string
	var walk func(id string) bool
	walk = func(id string) bool {
		for _, next := range waits(id) {
			if _, ok := byID[next]; !ok {
				continue
			}
			if next == start {
				path = append(path, next)
				return true
			}
			if visited[next] {
				continue
			}
			visited[next] = true
			path = append(path, next)
			if walk(next) {
				return true
			}
			path = path[:len(path)-1]
		}
		return false
	}
	path = []string{start}
	if walk(start) {
		return path
	}
	return nil
}

// DropIssueRelations removes every link pointing at one requirement so deleting
// it cannot leave other requirements waiting for, or parented under, a record
// that no longer exists. Prerequisites are filtered out of DependsOn; a child
// of the deleted requirement keeps its other fields and becomes top-level.
// ok reports whether the issue changed and needs writing back.
func DropIssueRelations(issue *Issue, deletedID string) bool {
	if issue == nil || deletedID == "" || issue.ID == deletedID {
		return false
	}
	changed := false
	if strings.TrimSpace(issue.ParentID) == deletedID {
		issue.ParentID = ""
		changed = true
	}
	if len(issue.DependsOn) > 0 {
		kept := make([]string, 0, len(issue.DependsOn))
		for _, id := range issue.DependsOn {
			if strings.TrimSpace(id) == deletedID {
				changed = true
				continue
			}
			kept = append(kept, id)
		}
		if changed {
			issue.DependsOn = kept
		}
	}
	return changed
}
