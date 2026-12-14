// Package issuequery keeps the paged and unpaged search contracts identical.
package issuequery

import (
	"strconv"
	"strings"
	"unicode"

	"agentflow/internal/domain"
)

type Query struct {
	ProjectID string
	Status    string
	Source    string
	Q         string
	Assignee  string
}

type Matcher struct {
	Query
	needle, normalized string
	tokens             []string
}

// Compile normalizes the user's query once per request, independent of page size.
func (q Query) Compile() Matcher {
	needle := strings.ToLower(strings.TrimSpace(q.Q))
	return Matcher{q, needle, NormalizeTitle(needle), strings.FieldsFunc(needle, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })}
}

func (m Matcher) Matches(i domain.Issue) bool {
	return (m.ProjectID == "" || i.ProjectID == m.ProjectID) && ContainsFold(m.Status, i.Status) &&
		ContainsFold(m.Source, i.Source) && (m.Assignee == "" || MatchesAssignee(i, m.Assignee)) && m.MatchesText(i)
}

func (m Matcher) MatchesText(i domain.Issue) bool {
	if m.needle == "" || strings.Contains(strings.ToLower(i.Title), m.needle) {
		return true
	}
	hay := i.Title + " " + i.ID + " " + strconv.Itoa(i.Number) + " " + i.RequirementTAPDID()
	if i.ExternalRef != nil {
		hay += " " + i.ExternalRef.ExternalID
	}
	return strings.Contains(strings.ToLower(hay), m.needle) || m.MatchesTitle(i.Title)
}

func (m Matcher) MatchesTitle(title string) bool {
	if m.normalized == "" {
		return false
	}
	normalized := NormalizeTitle(title)
	if strings.Contains(normalized, m.normalized) {
		return true
	}
	for _, token := range m.tokens {
		if !strings.Contains(normalized, token) {
			return false
		}
	}
	return len(m.tokens) > 0
}

// MatchesAssignee reports whether item matches a non-empty assignee
// filter: "unassigned" (case-insensitive) selects issues with no assignee,
// otherwise the value matches the numeric user ID or the AssigneeID.
func MatchesAssignee(item domain.Issue, assignee string) bool {
	if strings.EqualFold(assignee, "unassigned") {
		return item.AssigneeUserID == 0 && strings.TrimSpace(item.AssigneeID) == ""
	}
	if item.AssigneeUserID > 0 && strconv.FormatInt(item.AssigneeUserID, 10) == assignee {
		return true
	}
	return strings.EqualFold(item.AssigneeID, assignee)
}

func NormalizeTitle(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ContainsFold(csv, value string) bool {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return true
	}
	value = strings.ToLower(strings.TrimSpace(value))
	for _, part := range strings.Split(csv, ",") {
		if strings.ToLower(strings.TrimSpace(part)) == value {
			return true
		}
	}
	return false
}
