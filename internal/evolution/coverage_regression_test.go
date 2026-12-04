package evolution

import (
	"fmt"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

func TestCoverageSOPProblemsPrioritizeEvidenceAndProposalReview(t *testing.T) {
	active := &domain.EvoProposal{
		Title:  "Improve the gate",
		Review: &domain.EvoChangeReview{Changes: []domain.EvoChangePoint{{Title: "Repair flaky validation"}}},
	}
	findings := []domain.EvoFinding{
		{
			AssetName: "Planner", Title: "Planner stalled",
			Clusters: []domain.EvoSignalCluster{
				{Kind: SignalSOPDetection, Label: "Repeated tool use", Count: 3, Runs: 2},
				{Kind: SignalNodeFailed, Label: "", Count: 2, Runs: 1},
			},
		},
		{
			Title: "Invalid output", Summary: "Schema check failed",
			Signals: []domain.EvoSignal{
				{Kind: SignalNodeFailed, Detail: "JSON was invalid", RunID: "run-a"},
				{Kind: SignalNodeFailed, Detail: "JSON was invalid", RunID: "run-b"},
				{Kind: SignalUserFeedback, Detail: "Please fix the response", RunID: "run-b"},
			},
		},
	}
	got := BuildSOPProblems(findings, []domain.EvoSignal{{Kind: SignalEvalLow, RunID: "ignored"}}, []string{domain.EvoPrefClean, domain.EvoPrefTools}, active)
	if len(got) != 4 {
		t.Fatalf("expected four grouped findings, got %+v", got)
	}
	if got[0].Key != domain.EvoPrefClean || got[len(got)-1].Key != domain.EvoPrefTools {
		t.Fatalf("ordered preferences must prioritize clean failures over tool signals: %+v", got)
	}
	for _, item := range got {
		if item.Fix != "Repair flaky validation" || item.Hits < 1 || item.Runs < 1 {
			t.Fatalf("proposal review and evidence quantities must be preserved: %+v", item)
		}
	}
	for _, item := range got {
		if item.Title == "JSON was invalid" {
			if item.Hits != 2 || item.Runs != 2 || item.Detail != "Schema check failed" {
				t.Fatalf("same issue from two runs must combine with exact counts: %+v", item)
			}
			return
		}
	}
	t.Fatal("expected grouped JSON validation problem")
}

func TestCoverageSOPProblemsSignalFallbackAndBoundedResult(t *testing.T) {
	signals := []domain.EvoSignal{
		{Kind: SignalSOPDetection, RunID: "a", Detail: "Tool calls too high"},
		{Kind: SignalNodeFailed, RunID: "b", Detail: "Step errored"},
		{Kind: SignalSOPDetection, RunID: "c", Detail: "Another tool call spike"},
	}
	got := BuildSOPProblems(nil, signals, []string{domain.EvoPrefTools, domain.EvoPrefClean}, &domain.EvoProposal{Title: "Reduce calls"})
	if len(got) != 2 || got[0].Key != domain.EvoPrefTools || got[0].Hits != 2 || got[0].Runs != 2 {
		t.Fatalf("fallback signals should group by type and preference: %+v", got)
	}
	if got[0].Fix != "Reduce calls" {
		t.Fatalf("active proposal title should be used absent review: %+v", got[0])
	}
	many := make([]domain.EvoFinding, 0, 15)
	for n := 0; n < 15; n++ {
		title := fmt.Sprintf("Repeated failure %02d", n)
		many = append(many, domain.EvoFinding{
			Title: title, Summary: "failed",
			Signals: []domain.EvoSignal{{Kind: SignalNodeFailed, RunID: fmt.Sprintf("run-%02d", n), Detail: title}},
		})
	}
	capped := BuildSOPProblems(many, nil, nil, nil)
	if len(capped) != 12 || capped[0].Title != "Repeated failure 00" || capped[11].Title != "Repeated failure 11" {
		t.Fatalf("problem list must cap deterministically at 12: %+v", capped)
	}
}

func TestCoverageLastSOPRunSummaryDistinguishesDetectionSignalsAndOutcome(t *testing.T) {
	if got := LastRunSummaryNote(nil, nil, nil); got != "暂无运行记录" {
		t.Fatalf("nil run: %q", got)
	}
	run := domain.Run{ID: "run-42", Status: "succeeded"}
	failedDetection := &domain.RunEvalRecord{Status: domain.RunEvalSucceeded, Passed: false,
		Result: domain.RunEvalResult{Summary: "Quality regression detected"}}
	if got := LastRunSummaryNote(&run, nil, failedDetection); !strings.Contains(got, "Quality regression detected") {
		t.Fatalf("failed detection summary should take precedence: %q", got)
	}
	failedDetection.Result.Summary = ""
	if got := LastRunSummaryNote(&run, nil, failedDetection); !strings.Contains(got, "LOOP 检测发现效率问题") {
		t.Fatalf("empty detection should use known fallback: %q", got)
	}
	signals := []domain.EvoSignal{
		{Kind: SignalNodeFailed, RunID: "another"},
		{Kind: SignalNodeFailed, RunID: run.ID},
		{Kind: SignalNodeFailed, RunID: run.ID},
		{Kind: SignalRework, RunID: run.ID},
		{Kind: SignalUserFeedback, RunID: run.ID},
	}
	if got := LastRunSummaryNote(&run, signals, nil); !strings.Contains(got, "节点执行失败、节点打回返工") {
		t.Fatalf("must ignore other runs, dedupe, and show only first two labels: %q", got)
	}
	for _, tc := range []struct{ status, want string }{
		{"succeeded", "一次成功"}, {"failed", "运行失败"}, {"running", "进行中"},
	} {
		run.Status = tc.status
		if got := LastRunSummaryNote(&run, nil, nil); !strings.Contains(got, tc.want) {
			t.Errorf("status=%s: got %q, expected %q", tc.status, got, tc.want)
		}
	}
}

func TestCoverageSOPScoreBaselineReusesOnlyValidAnchor(t *testing.T) {
	original := &domain.EvoSOPScoreBaseline{
		BaselineReady: true, ScorerVersion: domain.EvoScorerVersion,
		MedianTokens: 120, BaselineScore: 0,
	}
	cached := EffectiveSOPScoreBaseline(domain.EvoSOPPolicy{ScoreBaseline: original}, nil)
	if cached == original || !cached.BaselineReady || cached.BaselineScore != baselineAnchorScore {
		t.Fatalf("cached ready baseline should be cloned and anchor normalized: %+v", cached)
	}
	if original.BaselineScore != 0 {
		t.Fatal("read-only baseline accessor must not mutate policy")
	}
	invalid := &domain.EvoSOPScoreBaseline{ScorerVersion: "obsolete", BaselineReady: true, MedianTokens: 120}
	recomputed := EffectiveSOPScoreBaseline(domain.EvoSOPPolicy{ScoreBaseline: invalid, BatchSize: 5}, nil)
	if recomputed.BaselineReady || recomputed.ScorerVersion != domain.EvoScorerVersion || recomputed.SampleRuns != 0 {
		t.Fatalf("stale baseline must be replaced by computed anchor: %+v", recomputed)
	}
}
