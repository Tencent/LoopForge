package evolution

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestBenchmarkOutcomeSeparatesUnknownCostsAndHumanWait(t *testing.T) {
	at := time.Now().UTC()
	run := domain.Run{ID: "x", Status: "succeeded", CreatedAt: at, UpdatedAt: at.Add(60 * time.Second), Nodes: map[string]*domain.NodeRun{"review": {NodeID: "review", Status: "succeeded", ReworkCount: 1, Attempt: 2, GateResult: &domain.GateResult{Findings: []domain.GateFinding{{Title: "unhandled error"}}}}},
		Usage: domain.TokenUsage{CostStatus: "reported", CostUSD: 0.5}, Events: []domain.RunEvent{
			{Type: "gate.waiting", NodeID: "review", Timestamp: at.Add(3 * time.Second)},
			{Type: "gate.rejected", NodeID: "review", Timestamp: at.Add(10 * time.Second), Message: "sensitive"},
			{Type: "gate.waiting", NodeID: "review", Timestamp: at.Add(11 * time.Second)},
			{Type: "gate.auto_approved", NodeID: "review", Timestamp: at.Add(13 * time.Second)},
			{Type: "run.succeeded", Timestamp: at.Add(30 * time.Second)},
		}}
	evaluation := domain.RunEvalRecord{RunID: "x", Score: 55, Status: domain.RunEvalSucceeded}
	o := BenchmarkOutcome(run, "x", domain.EvoBenchmark{}, &evaluation, func(string) string { return "redacted" })
	if o.Rejections != 1 || o.Decisions != 1 || o.Reworks != 1 || o.Findings != 1 || o.Evaluation == nil || *o.Evaluation != 55 || o.ApprovalWaitMs == nil || *o.ApprovalWaitMs != 7000 || o.Evidence[0] != "redacted" {
		t.Fatalf("bad evidence %+v", o)
	}
	o.Checks, o.PassedChecks = 1, 1
	failure := domain.EvoDeliveryOutcome{Status: "failed", Checks: 1}
	s := SummarizeBenchmark([]domain.EvoDeliveryOutcome{o, failure})
	if s.CostPerSuccess != nil || s.Priced != 1 || s.FirstPass != 0 || s.Accepted != 1 || s.MedianCycleMs == nil || *s.MedianCycleMs != 30000 {
		t.Fatalf("incorrect metrics %+v", s)
	}
	failure.CostUSD = o.CostUSD
	s = SummarizeBenchmark([]domain.EvoDeliveryOutcome{o, failure})
	if s.CostPerSuccess == nil || *s.CostPerSuccess != 1 {
		t.Fatalf("failed attempt dropped from cost %+v", s)
	}
}
