package rollout

import (
	"context"
	"errors"
	"testing"
	"time"

	"agentflow/internal/domain"
)

// Unimplemented Store and Engine methods panic if a rejected transition
// accidentally reaches another dependency, notably StartFlowReplay.
type releaseProbe struct {
	Store
	Engine
	current domain.FlowRollout
	saves   int
}

func (p *releaseProbe) ActiveFlowRollout(context.Context, string, string) (domain.FlowRollout, bool) {
	return p.current, true
}
func (p *releaseProbe) FlowRollouts(context.Context, string) ([]domain.FlowRollout, error) {
	return []domain.FlowRollout{p.current}, nil
}
func (p *releaseProbe) FlowCandidate(context.Context, domain.FlowRollout) (domain.WorkflowDefinition, domain.EvoBenchmark, error) {
	return domain.WorkflowDefinition{}, domain.EvoBenchmark{Examples: []domain.EvoBenchmarkExample{{RunID: "source"}}}, nil
}
func (p *releaseProbe) RunState(string) (domain.Run, bool) { return domain.Run{}, false }
func (p *releaseProbe) SaveFlowRollout(_ context.Context, f domain.FlowRollout) (domain.FlowRollout, error) {
	p.saves++
	p.current = f
	return f, nil
}

func TestStaleOrUnconfirmedActionNeverStartsOrAltersRelease(t *testing.T) {
	probe := &releaseProbe{current: domain.FlowRollout{ID: "active", WorkflowID: "flow", Revision: 4, Digest: "approved", Stage: domain.FlowReady}}
	service := Service{Store: probe, Engine: probe}
	project := domain.Project{ID: "p"}
	req := Request{WorkflowID: "flow", ReleaseID: "active", Revision: 4, Digest: "approved", Action: "release"}
	if _, err := service.Decide(t.Context(), project, 1, req, time.Now()); !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("unconfirmed action: %v", err)
	}
	req.Confirmed = true
	for _, change := range []func(*Request){
		func(r *Request) { r.ReleaseID = "prior" },
		func(r *Request) { r.Revision-- },
		func(r *Request) { r.Digest = "other" },
		func(r *Request) { r.Action = "start"; r.Automatic = true; r.Paired = false },
	} {
		r := req
		change(&r)
		var conflict *Conflict
		if _, err := service.Decide(t.Context(), project, 1, r, time.Now()); !errors.As(err, &conflict) {
			t.Fatalf("action %+v: %v", r, err)
		}
	}
	if probe.saves != 0 {
		t.Fatalf("persisted %d unauthorized changes", probe.saves)
	}
}

func TestUncertainStartsCannotSpendTwice(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name, stage, run, replay string
		age                      time.Duration
		closed                   bool
	}{
		{"in flight", domain.FlowStarting, "", "", time.Second, false},
		{"lost receipt", domain.FlowStarting, "", "", 6 * time.Minute, true},
		{"queued with run", domain.FlowQueued, "already-running", "", 0, true},
		{"queued with replay", domain.FlowQueued, "", "claimed", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &releaseProbe{current: domain.FlowRollout{Stage: tc.stage, Changed: now.Add(-tc.age), Checks: []domain.FlowCheck{{SourceID: "source", RunID: tc.run, ReplayID: tc.replay}}}}
			service := Service{Store: p, Engine: p, StartGrace: 5 * time.Minute}
			if err := service.Sweep(t.Context(), now); err != nil {
				t.Fatal(err)
			}
			if (tc.closed && (p.saves != 1 || p.current.Stage != domain.FlowClosed)) || (!tc.closed && p.saves != 0) {
				t.Fatalf("saves=%d stage=%s", p.saves, p.current.Stage)
			}
		})
	}
}
