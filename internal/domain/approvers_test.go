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
	if !got.Allows(3) || got.Allows(4) || got.Allows(0) {
		t.Fatalf("allows mismatch for %v", got.UserIDs)
	}
	var none *NodeApprovers
	if !none.Empty() || none.Allows(3) {
		t.Fatal("nil approvers designate nobody")
	}
}

func TestValidateWorkflowApprovers(t *testing.T) {
	ok := WorkflowDefinition{Nodes: []WorkflowNode{{ID: "gate", Type: "approval", Approvers: &NodeApprovers{UserIDs: []int64{1}}}, {ID: "code", Type: "agent"}}}
	if err := ValidateWorkflowApprovers(ok); err != nil {
		t.Fatal(err)
	}
	for name, node := range map[string]WorkflowNode{
		"agent node":   {ID: "code", Type: "agent", Approvers: &NodeApprovers{UserIDs: []int64{1}}},
		"invalid user": {ID: "gate", Type: "approval", Approvers: &NodeApprovers{UserIDs: []int64{0}}},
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
