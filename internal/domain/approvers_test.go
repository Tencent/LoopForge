package domain

import (
	"reflect"
	"testing"
)

func TestNodeApproversNormalizeAndAllow(t *testing.T) {
	if NormalizeNodeApprovers(&NodeApprovers{}) != nil || NormalizeNodeApprovers(nil) != nil {
		t.Fatal("an empty approver list must not be stored")
	}
	got := NormalizeNodeApprovers(&NodeApprovers{UserIDs: []int64{7, 3, 7}})
	if !reflect.DeepEqual(got.UserIDs, []int64{7, 3}) {
		t.Fatalf("normalized = %v", got.UserIDs)
	}
	if !got.Allows(3, Project{}, 0) || got.Allows(4, Project{}, 0) || got.Allows(0, Project{}, 0) {
		t.Fatalf("allows mismatch for %v", got.UserIDs)
	}
	var none *NodeApprovers
	if !none.Empty() || none.Allows(3, Project{OwnerID: 3}, 3) {
		t.Fatal("nil approvers designate nobody")
	}
	roles := NormalizeNodeApprovers(&NodeApprovers{Roles: []string{" Owner", "owner", "responsible"}})
	if !reflect.DeepEqual(roles.Roles, []string{"owner", "responsible"}) || roles.UserIDs != nil {
		t.Fatalf("normalized roles = %+v", roles)
	}
}

func TestNodeApproversRoles(t *testing.T) {
	project := Project{OwnerID: 1, Members: []ProjectMember{{UserID: 2, Role: "maintainer"}, {UserID: 3, Role: ""}, {UserID: 4, Role: "viewer"}}}
	for _, tc := range []struct {
		roles   []string
		user    int64
		allowed bool
	}{
		{[]string{ApproverRoleOwner}, 1, true},
		{[]string{ApproverRoleOwner}, 2, false},
		{[]string{ApproverRoleMaintainer}, 2, true},
		{[]string{ApproverRoleMaintainer}, 3, false},
		{[]string{ApproverRoleMember}, 3, true},
		{[]string{ApproverRoleMember}, 4, false},
		{[]string{ApproverRoleResponsible}, 5, true},
		{[]string{ApproverRoleResponsible}, 1, false},
		{[]string{ApproverRoleOwner, ApproverRoleMaintainer}, 2, true},
	} {
		approvers := &NodeApprovers{Roles: tc.roles}
		if got := approvers.Allows(tc.user, project, 5); got != tc.allowed {
			t.Errorf("roles %v user %d: allowed = %v, want %v", tc.roles, tc.user, got, tc.allowed)
		}
	}
	if (&NodeApprovers{Roles: []string{ApproverRoleResponsible}}).Allows(5, project, 0) {
		t.Error("runs without a responsible user designate nobody by that role")
	}
}

func TestValidateWorkflowApprovers(t *testing.T) {
	ok := WorkflowDefinition{Nodes: []WorkflowNode{
		{ID: "gate", Type: "approval", Approvers: &NodeApprovers{UserIDs: []int64{1}}},
		{ID: "handoff", Type: "approval", Approvers: &NodeApprovers{Roles: []string{"maintainer", "responsible"}}},
		{ID: "code", Type: "agent"},
	}}
	if err := ValidateWorkflowApprovers(ok); err != nil {
		t.Fatal(err)
	}
	for name, node := range map[string]WorkflowNode{
		"agent node":   {ID: "code", Type: "agent", Approvers: &NodeApprovers{UserIDs: []int64{1}}},
		"invalid user": {ID: "gate", Type: "approval", Approvers: &NodeApprovers{UserIDs: []int64{0}}},
		"viewer role":  {ID: "gate", Type: "approval", Approvers: &NodeApprovers{Roles: []string{"viewer"}}},
	} {
		if err := ValidateWorkflowApprovers(WorkflowDefinition{Nodes: []WorkflowNode{node}}); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestAttachWaitingApprovers(t *testing.T) {
	approvers := &NodeApprovers{UserIDs: []int64{9}}
	workflow := WorkflowDefinition{Nodes: []WorkflowNode{
		{ID: "gate", Type: "approval", Approvers: approvers},
		{ID: "later", Type: "approval", Approvers: approvers},
		{ID: "open", Type: "approval"},
	}}
	nodes := map[string]*NodeRun{
		"gate":  {Status: "waiting_approval"},
		"later": {Status: "pending"},
		"open":  {Status: "waiting_approval"},
	}
	AttachWaitingApprovers(nodes, workflow)
	if nodes["gate"].Approvers != approvers || nodes["later"].Approvers != nil || nodes["open"].Approvers != nil {
		t.Fatalf("attached = %+v %+v %+v", nodes["gate"].Approvers, nodes["later"].Approvers, nodes["open"].Approvers)
	}
	if workflow.ApprovalNodeApprovers("open") != nil || workflow.ApprovalNodeApprovers("missing") != nil {
		t.Fatal("nodes without approvers stay open to project writers")
	}
}
