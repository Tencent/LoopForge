package rollout

import (
	"fmt"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/evolution"
)

func TestFlowRolloutRequiresBusinessAssertion(t *testing.T) {
	for _, assertion := range []domain.EvoSOPAssertion{
		{Kind: domain.EvoAssertCommandExit, Enabled: true},
		{Kind: domain.EvoAssertGateVerdict, Enabled: true},
		{Kind: domain.EvoAssertOutputRegex, Enabled: true, SampleRunID: "example"},
		{Kind: domain.EvoAssertArtifactExists, Enabled: false},
	} {
		if hasBusinessAssertion(domain.EvoBenchmark{Assertions: []domain.EvoSOPAssertion{assertion}}) {
			t.Fatal("non-business assertion accepted")
		}
	}
}

func TestFlowPairGate(t *testing.T) {
	history := domain.EvoDeliveryOutcome{ProcessScore: 30, Findings: 1}
	measured := domain.EvoDeliveryOutcome{Checks: 2, PassedChecks: 2, ProcessScore: 80}
	ref := domain.FlowReference{Score: 80, Checks: 2}
	if !flowPasses(measured, history, &ref) || !flowPasses(measured, history, nil) {
		t.Fatal("valid comparison failed")
	}
	for _, mutate := range []func(*domain.EvoDeliveryOutcome){
		func(m *domain.EvoDeliveryOutcome) { m.Checks = 1; m.PassedChecks = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.PassedChecks = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.ProcessScore = 79 },
		func(m *domain.EvoDeliveryOutcome) { m.Findings = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.Reworks = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.Retries = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.Rejections = 1 },
		func(m *domain.EvoDeliveryOutcome) { m.EvalFindings = 1 },
	} {
		m := measured
		mutate(&m)
		if flowPasses(m, history, &ref) {
			t.Fatalf("accepted regression: %+v", m)
		}
	}
	history.ProcessScore = 90
	if flowPasses(measured, history, &ref) {
		t.Fatal("regression against historical sample accepted")
	}
}

func TestFlowRolloutMonitoringGap(t *testing.T) {
	var pins []domain.FlowTerminal
	for i := 0; i <= evolution.TrialRunScanLimit; i++ {
		pins = append(pins, domain.FlowTerminal{RunID: fmt.Sprintf("run-%d", i), Revision: 1, Hash: "trial"})
	}
	last := len(pins) - 1
	cache := map[string]int{flowScoreKey(pins[last]): 2}
	if !flowWindowCovered(pins[:last], nil) || !flowWindowCovered(pins, cache) {
		t.Fatal("complete coverage rejected")
	}
	pins[last].Revision++
	if flowWindowCovered(pins, cache) {
		t.Fatal("stale score accepted as coverage")
	}
}
