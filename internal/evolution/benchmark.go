package evolution

import (
	"sort"
	"time"

	"agentflow/internal/domain"
)

// BenchmarkOutcome applies the same frozen L1 baseline and L2 assertions to
// the historical run and its replay. Golden checks refer to the SOURCE ID.
// The caller supplies the project's redactor for short evidence labels.
func BenchmarkOutcome(run domain.Run, source string, b domain.EvoBenchmark, eval *domain.RunEvalRecord, clean func(string) string) domain.EvoDeliveryOutcome {
	checks := EvaluateRunAssertionsForSource(run, source, b.Assertions)
	out := domain.EvoDeliveryOutcome{
		Status: run.Status, ProcessScore: ScoreRunProcess(run, b.Baseline).Score,
		Checks: checks.Total, PassedChecks: checks.Passed, Artifacts: max(run.ArtifactCount, len(run.Artifacts)),
		Tokens: run.Usage.TotalTokens,
	}
	add := func(s string) {
		if len(out.Evidence) < 8 && s != "" {
			out.Evidence = append(out.Evidence, clean(s))
		}
	}
	if run.Usage.CostStatus == "reported" || run.Usage.CostStatus == "estimated" {
		out.CostUSD = &run.Usage.CostUSD
		out.CostStatus = run.Usage.CostStatus
	}
	if !run.CreatedAt.IsZero() && !run.UpdatedAt.Before(run.CreatedAt) {
		timing := domain.ComputeRunTiming(run, run.Events, run.UpdatedAt)
		out.CycleMs = &timing.WallMs
	}
	for _, check := range checks.Results {
		if !check.Passed {
			add("验收未通过 · " + check.Name)
		}
	}
	waiting := map[string]time.Time{}
	var elapsed int64
	paired := 0
	for _, ev := range run.Events {
		switch ev.Type {
		case "gate.waiting":
			waiting[ev.NodeID] = ev.Timestamp
		case "gate.rejected", "gate.approved":
			out.Decisions++
			if ev.Type == "gate.rejected" {
				out.Rejections++
				add("打回 · " + ev.Message)
			}
			if start := waiting[ev.NodeID]; !start.IsZero() && !ev.Timestamp.Before(start) {
				elapsed += ev.Timestamp.Sub(start).Milliseconds()
				paired++
			}
			delete(waiting, ev.NodeID)
		case "gate.auto_approved":
			delete(waiting, ev.NodeID)
		}
	}
	if paired > 0 && paired == out.Decisions {
		out.ApprovalWaitMs = &elapsed
	}
	for _, id := range sortedRunNodeIDs(run) {
		n := run.Nodes[id]
		if n == nil {
			continue
		}
		out.Reworks += n.ReworkCount
		out.Retries += max(0, n.Attempt-1-n.ReworkCount)
		if n.Status == "failed" {
			add("失败节点 · " + nodeDisplayName(run, id))
		}
		if g := n.GateResult; g != nil {
			out.Findings += len(g.Findings)
			for _, finding := range g.Findings {
				add("Review · " + finding.Title)
			}
			if g.Decision == "rework" || g.Decision == "fail" {
				add("门禁 · " + g.Reason)
			}
		}
	}
	if eval != nil && eval.Status == domain.RunEvalSucceeded && eval.RunID == run.ID {
		out.Evaluation = &eval.Score
		out.EvalFindings = len(eval.Result.Findings)
		for _, finding := range eval.Result.Findings {
			add("评测 · " + finding.Message)
		}
	}
	return out
}

type BenchmarkSummary struct {
	EffortSamples      int      `json:"effortSamples"`
	SetupMinutes       int      `json:"setupMinutes"`
	MaintenanceMinutes int      `json:"maintenanceMinutes"`
	HandlingMinutes    int      `json:"handlingMinutes"`
	Runs               int      `json:"runs"`
	Succeeded          int      `json:"succeeded"`
	Checked            int      `json:"checked"`
	Accepted           int      `json:"accepted"`
	FirstPass          int      `json:"firstPass"`
	Reworks            int      `json:"reworks"`
	Rejections         int      `json:"rejections"`
	Decisions          int      `json:"decisions"`
	Findings           int      `json:"findings"`
	Artifacts          int      `json:"artifacts"`
	Score              *float64 `json:"score,omitempty"`
	MedianCycleMs      *int64   `json:"medianCycleMs,omitempty"`
	CycleSamples       int      `json:"cycleSamples"`
	MedianMergeMs      *int64   `json:"medianMergeMs,omitempty"`
	MergeSamples       int      `json:"mergeSamples"`
	ApprovalWaitMs     *int64   `json:"approvalWaitMs,omitempty"`
	WaitSamples        int      `json:"waitSamples"`
	CostPerSuccess     *float64 `json:"costPerSuccess,omitempty"`
	Priced             int      `json:"priced"`
	Estimated          int      `json:"estimated"`
}

func benchmarkMedian(values []int64) *int64 {
	if len(values) == 0 {
		return nil
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	i := len(values) / 2
	value := values[i]
	if len(values)%2 == 0 {
		value = values[i-1] + (value-values[i-1])/2
	}
	return &value
}

// Cost per successful run includes failed attempts. Incomplete pricing must
// not make a candidate look cheaper. Human waiting is measured per gate,
// not inferred as all wall time outside execution.
func SummarizeBenchmark(rows []domain.EvoDeliveryOutcome) BenchmarkSummary {
	out := BenchmarkSummary{Runs: len(rows)}
	var cycles, merges []int64
	var costs, scores float64
	var waits int64
	for _, v := range rows {
		if e := v.Effort; e != nil && e.Setup != nil && e.Maintenance != nil && e.Handling != nil {
			out.EffortSamples++
			out.SetupMinutes += *e.Setup
			out.MaintenanceMinutes += *e.Maintenance
			out.HandlingMinutes += *e.Handling
		}
		if v.Status == "succeeded" {
			out.Succeeded++
		}
		if v.Checks > 0 {
			out.Checked++
			if v.Status == "succeeded" && v.Checks == v.PassedChecks {
				out.Accepted++
				if v.Reworks+v.Retries+v.Rejections == 0 {
					out.FirstPass++
				}
			}
		}
		out.Reworks += v.Reworks
		out.Rejections += v.Rejections
		out.Decisions += v.Decisions
		out.Findings += v.Findings
		out.Artifacts += v.Artifacts
		scores += float64(v.ProcessScore)
		if v.CycleMs != nil {
			cycles = append(cycles, *v.CycleMs)
		}
		if v.MergeMs != nil {
			merges = append(merges, *v.MergeMs)
		}
		if v.ApprovalWaitMs != nil {
			waits += *v.ApprovalWaitMs
			out.WaitSamples++
		}
		if v.CostUSD != nil {
			out.Priced++
			costs += *v.CostUSD
			if v.CostStatus == "estimated" {
				out.Estimated++
			}
		}
	}
	if out.Runs > 0 {
		score := scores / float64(out.Runs)
		out.Score = &score
	}
	if out.WaitSamples > 0 {
		out.ApprovalWaitMs = &waits
	}
	if out.Priced == out.Runs && out.Succeeded > 0 {
		cost := costs / float64(out.Succeeded)
		out.CostPerSuccess = &cost
	}
	out.MedianCycleMs = benchmarkMedian(cycles)
	out.CycleSamples = len(cycles)
	out.MedianMergeMs = benchmarkMedian(merges)
	out.MergeSamples = len(merges)
	return out
}
