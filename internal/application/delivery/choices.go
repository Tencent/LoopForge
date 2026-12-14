package delivery

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

type Request struct {
	AI            bool      `json:"ai,omitempty"`
	Squad         bool      `json:"squad,omitempty"`
	DesignRole    string    `json:"designRole,omitempty"`
	Goal          string    `json:"goal"`
	Acceptance    string    `json:"acceptance"`
	WorkflowID    string    `json:"workflowId,omitempty"`
	Generate      bool      `json:"generate,omitempty"`
	BuildRole     string    `json:"buildRole,omitempty"`
	TestRole      string    `json:"testRole,omitempty"`
	RepositoryIDs *[]string `json:"repositoryIds,omitempty"`
	Confirmed     bool      `json:"confirmed,omitempty"`
	Digest        string    `json:"digest,omitempty"`
}

type Choice struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Version  int      `json:"version"`
	Revision int      `json:"revision"`
	Status   string   `json:"status"`
	Bound    bool     `json:"bound,omitempty"`
	Runs     int      `json:"runs"`
	Success  int      `json:"success"`
	Risk     bool     `json:"rsiReview,omitempty"`
	Matched  []string `json:"matched,omitempty"`
	score    int
}

type Role struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Risk      bool   `json:"rsiReview,omitempty"`
	summary   string
	score, qa int
}

// Use project-specific matches, then delivery evidence for this exact
// revision. A newer draft cannot inherit an older version's success count.
var loopTopics = [][]string{
	{"界面", "前端", "页面", "frontend", "front-end", "web", "ui"},
	{"后端", "接口", "backend", "api", "service"},
	{"修复", "故障", "缺陷", "bug", "fix", "repair"},
	{"产品", "原型", "prd", "product"},
	{"测试", "验证", "回归", "test", "qa", "verify"},
	{"评审", "审查", "review"},
	{"文档", "说明书", "docs", "documentation"},
	{"数据", "分析", "报表", "data", "analytics"},
	{"设计", "方案", "design", "architect"},
}

func loopMatches(text string, terms ...string) bool {
	text = strings.ToLower(text)
	for _, term := range terms {
		if term == "ui" || term == "qa" || term == "api" {
			if slices.Contains(strings.FieldsFunc(text, func(r rune) bool { return r < 'a' || r > 'z' }), term) {
				return true
			}
			continue
		}
		if strings.Contains(text, term) {
			return true
		}
	}
	return false
}

func loopMatchScore(text, target string) (int, []string) {
	var hits []string
	for _, group := range loopTopics {
		if loopMatches(text, group...) && loopMatches(target, group...) {
			hits = append(hits, group[0])
		}
	}
	score := len(hits) * 14
	for _, term := range strings.FieldsFunc(strings.ToLower(target), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		if len([]rune(term)) >= 2 && len([]rune(term)) <= 20 && loopMatches(text, term) {
			score += 3
		}
	}
	return score, hits
}

func truncateRunes(text string, max int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max]) + "…"
}

func WorkflowVisibleToProject(wf domain.WorkflowDefinition, project string) bool {
	project = strings.TrimSpace(project)
	return project != "" && (wf.Generic || wf.ProjectID == project || wf.Shared)
}

func WorkflowCanUseRole(role domain.AgentDefinition, projectID string) bool {
	owner := strings.TrimSpace(role.ProjectID)
	return owner != "" && (owner == strings.TrimSpace(projectID) || role.Shared)
}

func reusableIssueLoops(issue domain.Issue, project domain.Project, text string, workflows []domain.WorkflowDefinition, history []Outcome, risks map[string]bool, lang locale.Language) []Choice {
	bound := map[string]bool{issue.WorkflowID: true}
	for _, b := range domain.ResolveSOPBindings(issue, project) {
		bound[b.WorkflowID] = true
	}
	var choices []Choice
	for _, wf := range workflows {
		if !WorkflowVisibleToProject(wf, issue.ProjectID) || wf.Status == "archived" || len(wf.Nodes) == 0 || domain.ValidateWorkflowDAG(wf) != nil || wf.ID == domain.BaselineAlignWorkflowID {
			continue
		}
		view := wf.LocalizedTemplate(lang)
		c := Choice{ID: wf.ID, Name: view.Name, Version: wf.Version, Revision: wf.Revision, Status: wf.Status, Bound: bound[wf.ID]}
		c.score, c.Matched = loopMatchScore(text, wf.Name+" "+view.Name+" "+wf.SOPLane+" "+strings.Join(wf.Tags, " "))
		if slices.ContainsFunc(wf.Nodes, func(n domain.WorkflowNode) bool { return n.Type == "agent" && risks[n.AgentID] }) {
			c.Risk = true
			c.score -= 15
		}
		if wf.Status == "published" || wf.Generic {
			c.score += 6
		}
		if wf.ProjectID == issue.ProjectID {
			c.score += 4
		}
		if c.Bound {
			c.score += 18
		}
		for _, o := range history {
			if o.WorkflowID != wf.ID || o.Revision != wf.Revision || o.Version != wf.Version {
				continue
			}
			c.Runs++
			if o.Status == "succeeded" {
				c.Success++
			}
		}
		if c.Runs > 0 {
			c.score += 12*c.Success/c.Runs + min(c.Success, 5) - min(c.Runs-c.Success, 5)
		}
		choices = append(choices, c)
	}
	sort.Slice(choices, func(i, j int) bool {
		if choices[i].score != choices[j].score {
			return choices[i].score > choices[j].score
		}
		return choices[i].ID < choices[j].ID
	})
	return choices
}

func issuePlannerRoles(projectID, text string, agents []domain.AgentDefinition, risks map[string]bool) ([]Role, string, string) {
	var roles []Role
	highest, testing := -1000, -1000
	var build, test string
	agents = slices.Clone(agents)
	slices.SortFunc(agents, func(a, b domain.AgentDefinition) int { return cmp.Compare(a.ID, b.ID) })
	for _, a := range agents {
		if !WorkflowCanUseRole(a, projectID) || domain.IsPreviewBuildAgent(a.ID) || a.ID == domain.BaselineAlignAgentID {
			continue
		}

		target := a.Name + " " + a.Description + " " + strings.Join(a.Skills, " ")
		score, _ := loopMatchScore(text, target)
		if a.ProjectID == projectID {
			score += 5
		}
		qa := score / 5
		if loopMatches(target, loopTopics[4]...) {
			qa += 50
			score -= 20
		}
		if loopMatches(target, loopTopics[5]...) {
			qa += 15
		}
		if len(a.Verification) > 0 {
			qa += 8
			score += 2
		}
		if loopMatches(target, "开发", "实现", "developer", "implement") {
			score += 9
		}
		if risks[a.ID] {
			score -= 25
			qa -= 25
		}
		roles = append(roles, Role{ID: a.ID, Name: a.Name, Risk: risks[a.ID], summary: truncateRunes(a.Description+" "+strings.Join(a.Skills, " "), 200), score: score, qa: qa})
		if score > highest {
			build = a.ID
			highest = score
		}
		if qa > testing {
			test = a.ID
			testing = qa
		}
	}
	if test == build && len(roles) > 1 {
		testing = -1000
		for _, r := range roles {
			if r.ID != build && r.qa > testing && (!r.Risk || risks[build]) {
				test, testing = r.ID, r.qa
			}
		}
	}
	slices.SortStableFunc(roles, func(a, b Role) int { return cmp.Compare(max(b.score, b.qa), max(a.score, a.qa)) })
	return roles, build, test
}
