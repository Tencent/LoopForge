package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ApprovalPolicy matches any listed account or project duty. An empty policy
// uses the existing project write permission.
type ApprovalPolicy struct {
	UserIDs []int64  `json:"userIds,omitempty"`
	Duties  []string `json:"duties,omitempty"`
}

func (p ApprovalPolicy) Restricted() bool {
	return len(p.UserIDs) > 0 || len(p.Duties) > 0
}

func (r Run) ApprovalPolicy(nodeID string) ApprovalPolicy {
	for _, node := range r.WorkflowSnapshot.Nodes {
		if node.ID == nodeID && node.Type == "approval" {
			return node.Approval
		}
	}
	if nr := r.Nodes[nodeID]; nr != nil {
		return nr.Approval
	}
	return ApprovalPolicy{}
}

// ApprovalIdentity is captured at decision time so later roster edits do not
// rewrite the history of who approved and under which project duties.
type ApprovalIdentity struct {
	UserID int64    `json:"userId"`
	Name   string   `json:"name"`
	Duties []string `json:"duties,omitempty"`
}

func (p Project) MemberDuties(userID int64) []string {
	for _, member := range p.Members {
		if member.UserID == userID {
			return member.Duties
		}
	}
	return nil
}

func (p Project) MatchesApprover(policy ApprovalPolicy, userID int64) bool {
	if !p.HasWritableMember(userID) {
		return false
	}
	if slices.Contains(policy.UserIDs, userID) {
		return true
	}
	for _, duty := range p.MemberDuties(userID) {
		if slices.Contains(policy.Duties, duty) {
			return true
		}
	}
	return false
}

func (p Project) HasApprover(policy ApprovalPolicy) bool {
	if !policy.Restricted() {
		return p.OwnerID > 0 || slices.ContainsFunc(p.Members, func(member ProjectMember) bool {
			return p.HasWritableMember(member.UserID)
		})
	}
	if p.OwnerID > 0 && p.MatchesApprover(policy, p.OwnerID) {
		return true
	}
	for _, member := range p.Members {
		if p.MatchesApprover(policy, member.UserID) {
			return true
		}
	}
	return false
}

func ValidateApprovalDuties(duties []string) error {
	if len(duties) > 20 {
		return fmt.Errorf("最多可以设置 20 个职责")
	}
	seen := make(map[string]bool, len(duties))
	for _, duty := range duties {
		if duty == "" || duty != strings.TrimSpace(duty) || utf8.RuneCountInString(duty) > 40 ||
			strings.ContainsAny(duty, ",，") || strings.ContainsFunc(duty, unicode.IsControl) || seen[duty] {
			return fmt.Errorf("职责应为不重复的 1 至 40 字名称，不含逗号或控制字符")
		}
		seen[duty] = true
	}
	return nil
}

func ValidateWorkflowApprovals(w WorkflowDefinition) error {
	for _, node := range w.Nodes {
		policy := node.Approval
		if !policy.Restricted() {
			continue
		}
		if node.Type != "approval" {
			return fmt.Errorf("只有人工确认节点可以指定审批人（节点 %s）", node.ID)
		}
		if err := ValidateApprovalDuties(policy.Duties); err != nil {
			return fmt.Errorf("节点 %s：%w", node.ID, err)
		}
		users := make(map[int64]bool, len(policy.UserIDs))
		for _, userID := range policy.UserIDs {
			if userID <= 0 || users[userID] {
				return fmt.Errorf("节点 %s 的审批人必须为不同的有效用户", node.ID)
			}
			users[userID] = true
		}
	}
	return nil
}
