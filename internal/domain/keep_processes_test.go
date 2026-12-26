package domain

import "testing"

func TestValidateKeepProcesses(t *testing.T) {
	workflow := func(typ string, keep bool) WorkflowDefinition {
		return WorkflowDefinition{ID: "wf", Nodes: []WorkflowNode{
			{ID: "node", Name: "Node", Type: typ, KeepProcesses: keep},
		}}
	}
	for _, tc := range []struct {
		name    string
		wf      WorkflowDefinition
		wantErr bool
	}{
		{name: "script node keeps processes", wf: workflow("script", true)},
		{name: "command node keeps processes", wf: workflow("command", true)},
		{name: "script node without the flag", wf: workflow("script", false)},
		{name: "approval node with the flag", wf: workflow("approval", true), wantErr: true},
		{name: "agent node with the flag", wf: workflow("agent", true), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateKeepProcesses(tc.wf)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}
