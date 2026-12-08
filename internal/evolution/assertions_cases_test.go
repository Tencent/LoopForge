package evolution

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// Each deterministic assertion kind passes on a matching run and fails with
// a reason on a mismatching one.
func TestEvalOneAssertionKinds(t *testing.T) {
	run := domain.Run{
		Status: "succeeded",
		Artifacts: []domain.Artifact{
			{Name: "route", Path: "out/route.json", Content: `{"route":"small","score":3,"ok":true,"meta":{"n":1.5}}`, Attempt: 1},
			{Name: "notes", Path: "notes.md", Content: "release notes: shipped"},
		},
		Nodes: map[string]*domain.NodeRun{
			"a": {Status: "succeeded", Output: "build ok", GateResult: &domain.GateResult{Decision: "pass"}},
		},
	}
	cases := []struct {
		name string
		a    domain.EvoSOPAssertion
		want bool
	}{
		{"artifact found", domain.EvoSOPAssertion{Kind: domain.EvoAssertArtifactExists, Path: "route.json"}, true},
		{"artifact missing", domain.EvoSOPAssertion{Kind: domain.EvoAssertArtifactExists, Path: "missing.txt"}, false},
		{"json valid", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONValid, Path: "route.json", RequiredFields: []string{"route", "meta.n"}}, true},
		{"json required missing", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONValid, Path: "route.json", RequiredFields: []string{"absent"}}, false},
		{"json invalid", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONValid, Path: "notes.md"}, false},
		{"json file missing", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONValid, Path: "nope.json"}, false},
		{"field expected", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "route.json", FieldPath: "route", ExpectedValue: "SMALL"}, true},
		{"field wrong value", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "route.json", FieldPath: "route", ExpectedValue: "large"}, false},
		{"field allowed", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "route.json", FieldPath: "score", AllowedValues: []string{"2", "3"}}, true},
		{"field not allowed", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "route.json", FieldPath: "ok", AllowedValues: []string{"false"}}, false},
		{"field regex", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "route.json", FieldPath: "meta.n", Regex: `^1\.5$`}, true},
		{"field regex miss", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "route.json", FieldPath: "route", Regex: `^l`}, false},
		{"field absent", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "route.json", FieldPath: "absent"}, false},
		{"field bad json", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "notes.md", FieldPath: "x"}, false},
		{"field file missing", domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, Path: "nope.json", FieldPath: "x"}, false},
		{"output contains", domain.EvoSOPAssertion{Kind: domain.EvoAssertOutputRegex, Contains: []string{"build ok"}, Regex: "ok$"}, true},
		{"output missing keyword", domain.EvoSOPAssertion{Kind: domain.EvoAssertOutputRegex, Path: "notes.md", Contains: []string{"rollback"}}, false},
		{"output regex miss", domain.EvoSOPAssertion{Kind: domain.EvoAssertOutputRegex, Path: "notes.md", Regex: "^x"}, false},
		{"output file missing", domain.EvoSOPAssertion{Kind: domain.EvoAssertOutputRegex, Path: "nope.md"}, false},
		{"gate pass", domain.EvoSOPAssertion{Kind: domain.EvoAssertGateVerdict}, true},
		{"gate expected fail", domain.EvoSOPAssertion{Kind: domain.EvoAssertGateVerdict, ExpectedValue: "fail"}, false},
		{"command exit", domain.EvoSOPAssertion{Kind: domain.EvoAssertCommandExit}, true},
		{"unknown kind", domain.EvoSOPAssertion{Kind: "other"}, false},
	}
	for _, tc := range cases {
		got, detail := evalOneAssertion(locale.Chinese, run, tc.a)
		if got != tc.want || detail == "" {
			t.Errorf("%s: got %v %q, want %v", tc.name, got, detail, tc.want)
		}
	}
	failed := run
	failed.Nodes = map[string]*domain.NodeRun{"a": {Status: "failed", Error: "exit 2"}, "b": {Status: "succeeded", GateResult: &domain.GateResult{Decision: "fail", Reason: "tests"}}}
	if ok, _ := evalOneAssertion(locale.Chinese, failed, domain.EvoSOPAssertion{Kind: domain.EvoAssertCommandExit}); ok {
		t.Error("a failed node must fail command_exit")
	}
	failed.Nodes = map[string]*domain.NodeRun{"b": {Status: "succeeded", GateResult: &domain.GateResult{Decision: "fail", Reason: "tests"}}}
	if ok, _ := evalOneAssertion(locale.Chinese, failed, domain.EvoSOPAssertion{Kind: domain.EvoAssertCommandExit}); ok {
		t.Error("a failed gate must fail command_exit")
	}
	if ok, _ := evalOneAssertion(locale.Chinese, domain.Run{Status: "cancelled"}, domain.EvoSOPAssertion{Kind: domain.EvoAssertGateVerdict}); ok {
		t.Error("a cancelled run must fail every assertion")
	}
	// Without a path, the latest artifact is used when no node printed output.
	onlyArtifact := domain.Run{Status: "succeeded", Artifacts: []domain.Artifact{{Name: "r", Content: `{"k":"v"}`}}}
	if ok, detail := evalOneAssertion(locale.Chinese, onlyArtifact, domain.EvoSOPAssertion{Kind: domain.EvoAssertJSONField, FieldPath: "k", ExpectedValue: "v"}); !ok {
		t.Errorf("fallback artifact: %s", detail)
	}
	if ok, _ := evalOneAssertion(locale.Chinese, domain.Run{Status: "succeeded"}, domain.EvoSOPAssertion{Kind: domain.EvoAssertOutputRegex}); ok {
		t.Error("an empty run has nothing to check")
	}
}

func TestStringifyJSONScalar(t *testing.T) {
	for in, want := range map[any]string{" a ": "a", 3.0: "3", 2.5: "2.5", true: "true", false: "false"} {
		if got := stringifyJSONScalar(in); got != want {
			t.Errorf("%v: %q, want %q", in, got, want)
		}
	}
	if got := stringifyJSONScalar([]any{"x"}); got != `["x"]` {
		t.Errorf("list: %q", got)
	}
}

func TestAssertionGenPromptAndResponse(t *testing.T) {
	system, user := BuildAssertionGenPrompt(locale.Chinese, domain.WorkflowDefinition{ID: "wf", Name: "交付"}, "  必须产出 route.json  ",
		[]domain.Run{{Artifacts: []domain.Artifact{{Name: "route", Path: "route.json"}}}})
	if !strings.Contains(system, "Loopool") || strings.Contains(system, "LoopForge") || !strings.Contains(user, "交付") || !strings.HasSuffix(user, "必须产出 route.json") {
		t.Fatalf("prompt:\n%s\n%s", system, user)
	}
	got := ParseAssertionGenResponse("说明```json\n{\"assertions\":[{\"kind\":\"artifact_exists\",\"name\":\"产物\",\"path\":\"route.json\"},{\"kind\":\"bogus\"},{\"kind\":\"json_field\",\"fieldPath\":\"route\",\"allowedValues\":[\"a\"]}]}\n```", "原句")
	if len(got) != 2 || got[0].Prompt != "原句" || !got[0].Enabled || got[1].Kind != domain.EvoAssertJSONField {
		t.Fatalf("parsed = %+v", got)
	}
	if ParseAssertionGenResponse("no json here", "x") != nil || ParseAssertionGenResponse(`{"assertions": 3}`, "x") != nil {
		t.Fatal("invalid replies must yield nothing")
	}
}

// Findings are grouped per kind and title and ordered by the LOOP's
// preferences; with no finding the raw signals are labelled by kind.
func TestBuildSOPProblems(t *testing.T) {
	active := &domain.EvoProposal{Title: "提案", Review: &domain.EvoChangeReview{Changes: []domain.EvoChangePoint{{Title: "改写评审提示"}}}}
	findings := []domain.EvoFinding{
		{Title: "评审反复打回", AssetName: "review", Clusters: []domain.EvoSignalCluster{{Kind: SignalRework, Label: "", Count: 3, Runs: 2}, {Kind: SignalSOPDetection, Label: "工具调用过多", Count: 1, Runs: 1}}},
		{Title: "节点失败", Summary: "测试失败", Signals: []domain.EvoSignal{{Kind: SignalNodeFailed, Detail: "pytest", RunID: "r1"}, {Kind: SignalNodeFailed, Detail: "pytest", RunID: "r2"}}},
	}
	items := BuildSOPProblems(findings, nil, nil, active)
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	for _, item := range items {
		if item.Fix != "改写评审提示" || item.Title == "" {
			t.Fatalf("item = %+v", item)
		}
		if item.Title == "pytest" && (item.Hits != 2 || item.Runs != 2) {
			t.Fatalf("signal item = %+v", item)
		}
	}
	signals := []domain.EvoSignal{{Kind: SignalSOPDetection, RunID: "a"}, {Kind: SignalRework}, {Kind: SignalNodeFailed}, {Kind: SignalEvalLow}, {Kind: SignalUserFeedback}, {Kind: SignalSOPPreference}, {Kind: "other"}}
	items = BuildSOPProblems(nil, signals, []string{domain.EvoPrefTools}, nil)
	if len(items) != len(signals) || items[0].Key != domain.EvoPrefTools {
		t.Fatalf("signal items = %+v", items)
	}
	labels := map[string]bool{}
	for _, item := range items {
		labels[item.Title] = true
	}
	for _, want := range []string{"LOOP 轨迹效率异常", "节点打回返工", "节点执行失败", "评测得分偏低", "人工反馈问题", "执行效率异常"} {
		if !labels[want] {
			t.Errorf("missing label %q in %v", want, labels)
		}
	}
	if got := sopSignalPrefKey(SignalSOPPreference, ""); got != domain.EvoPrefTokens {
		t.Errorf("preference without primary = %q", got)
	}
}

func TestSemanticJudgePromptSwapsOptions(t *testing.T) {
	_, plain := BuildSemanticJudgePrompt(locale.Chinese, "OLD-OUT", "NEW-OUT", false, nil)
	_, swapped := BuildSemanticJudgePrompt(locale.Chinese, "OLD-OUT", "NEW-OUT", true, []string{"准确"})
	if strings.Index(plain, "OLD-OUT") > strings.Index(plain, "NEW-OUT") || strings.Index(swapped, "NEW-OUT") > strings.Index(swapped, "OLD-OUT") || !strings.Contains(swapped, "1. 准确") || !strings.Contains(plain, DefaultSemanticChecklist[0]) {
		t.Fatalf("plain:\n%s\nswapped:\n%s", plain, swapped)
	}
	if got := normalizeErrorSig("  Exit   STATUS 1 \n" + strings.Repeat("x", 100)); len(got) != 80 || !strings.HasPrefix(got, "exit status 1 x") {
		t.Fatalf("normalizeErrorSig = %q", got)
	}
}

// An external edit on the current version splits its runs into before/after
// points; with no earlier run the current point is only annotated.
func TestSplitSOPVersionsWithExternalEdits(t *testing.T) {
	edit := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	wf := domain.WorkflowDefinition{ID: "wf", Version: 2}
	points := []domain.EvoSOPVersionPoint{{Version: "v1"}, {Version: "v2", Current: true}}
	run := func(id string, at time.Time) domain.Run {
		return domain.Run{ID: id, Status: "succeeded", CreatedAt: at, WorkflowSnapshot: domain.WorkflowDefinition{Version: 2}}
	}
	runs := []domain.Run{run("before", edit.Add(-time.Hour)), run("after", edit.Add(time.Hour)), {ID: "queued", Status: "queued"}}
	edits := []domain.EvoSOPExternalEdit{{AssetKind: "agent", AssetID: "review", AssetName: "评审", Version: 3, Source: domain.EvoVersionChatbot, CreatedAt: edit}}
	got := SplitSOPVersionsWithExternalEdits(wf, points, runs, nil, edits, 5)
	if len(got) != 3 || got[1].Current || !got[2].Current || got[1].RollbackVersion != 2 || got[2].Source != domain.EvoVersionChatbot || !strings.Contains(got[2].Version, "Chatbot") || !strings.Contains(got[2].ChangeNote, "评审") {
		t.Fatalf("split = %+v", got)
	}
	edits[0].Source = domain.EvoVersionRollback
	got = SplitSOPVersionsWithExternalEdits(wf, points, runs[1:], nil, edits, 5)
	if len(got) != 2 || !got[1].Current || got[1].AssetID != "review" || !strings.Contains(got[1].ChangeNote, "版本回滚") {
		t.Fatalf("annotate = %+v", got)
	}
	if got := SplitSOPVersionsWithExternalEdits(wf, points, runs, nil, nil, 5); len(got) != 2 {
		t.Fatalf("no edits = %+v", got)
	}
	if got := SplitSOPVersionsWithExternalEdits(wf, []domain.EvoSOPVersionPoint{{Version: "v1"}}, runs, nil, edits, 5); len(got) != 1 {
		t.Fatalf("no current point = %+v", got)
	}
}
