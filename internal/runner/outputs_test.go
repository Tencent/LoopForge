package runner

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestPrepareTaskInvocationReusesOnlyVerifiedInput(t *testing.T) {
	var downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		_, _ = w.Write([]byte("plan"))
	}))
	defer server.Close()
	d := &Daemon{client: NewClient(server.URL)}
	workspace := t.TempDir()
	const rel = ".agentflow/inputs/plan/result.md"
	input := domain.RunnerInputFile{Path: rel, ArtifactID: "plan", SHA256: runtime.WorkspaceContentSHA("plan")}
	inv := &domain.RunnerInvocation{ArtifactTransfer: true, Inputs: []domain.RunnerInputFile{input}}
	name := filepath.Join(workspace, rel)
	prepare := func(id string, want int32) {
		t.Helper()
		task := domain.RunnerTask{ID: id, Invocation: inv}
		if err := d.prepareTaskInvocation(t.Context(), workspace, task); err != nil {
			t.Fatal(err)
		}
		if n := downloads.Load(); n != want {
			t.Fatalf("%s: got %d transfers, want %d", id, n, want)
		}
		if !runtime.ArtifactInputMatches(workspace, rel, input.SHA256) {
			t.Fatalf("%s: missing or incorrect handoff", id)
		}
	}
	prepare("first", 1)
	prepare("later", 1)
	if err := os.Chmod(name, 0o644); err != nil {
		t.Fatal(err)
	}
	prepare("writable", 2)
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("edit"), 0o444); err != nil {
		t.Fatal(err)
	}
	prepare("same-size-edit", 3)
	inv.StaleInputs = []string{rel}
	prepare("retired", 4)
	inv.StaleInputs = nil
	inv.Inputs[0].SHA256 = ""
	prepare("legacy", 5)
}

func TestPrepareInvocationWorkspaceWritesInputsAndClearsGateResult(t *testing.T) {
	workspace := t.TempDir()
	gate := ".agentflow/gate-results/review/attempt-1.json"
	if err := os.MkdirAll(filepath.Join(workspace, filepath.Dir(gate)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, gate), []byte(`{"decision":"pass"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	inv := &domain.RunnerInvocation{
		GateResultPath: gate,
		Inputs:         []domain.RunnerInputFile{{Path: ".agentflow/inputs/plan/plan.md", Content: "v1"}},
	}
	if err := prepareInvocationWorkspace(workspace, inv); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workspace, gate)); !os.IsNotExist(err) {
		t.Fatalf("stale gate result survived: %v", err)
	}
	inv.Inputs[0].Content = "v2"
	if err := prepareInvocationWorkspace(workspace, inv); err != nil {
		t.Fatalf("rewriting a read-only input: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(workspace, ".agentflow/inputs/plan/plan.md"))
	if string(got) != "v2" {
		t.Fatalf("input = %q", got)
	}
	for _, bad := range []string{"../escape.md", ".agentflow/other/x.md", "/etc/passwd"} {
		err := prepareInvocationWorkspace(workspace, &domain.RunnerInvocation{Inputs: []domain.RunnerInputFile{{Path: bad}}})
		if err == nil {
			t.Fatalf("input path %q accepted", bad)
		}
	}
}

func TestCollectTaskOutputsReportsOnlyRegularFilesInsideWorkspace(t *testing.T) {
	workspace := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "report.md"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, maxArtifactUploadBytes+1)
	if err := os.WriteFile(filepath.Join(workspace, "big.md"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(workspace, "nested", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "nested", "deep", "misplaced.md"), []byte("found"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := collectTaskOutputs(workspace, &domain.RunnerInvocation{
		ReportOutputs:  true,
		RecoverOutputs: true,
		OutputFiles:    []string{"report.md", "link.md", "big.md", "missing.md", "misplaced.md", "../outside.md"},
	})
	if out == nil || out.Files["report.md"] != "ok" {
		t.Fatalf("outputs = %+v", out)
	}
	if _, ok := out.Files["link.md"]; ok {
		t.Fatal("symlink target was uploaded")
	}
	if len(out.TooLarge) != 1 || out.TooLarge[0] != "big.md" {
		t.Fatalf("tooLarge = %v", out.TooLarge)
	}
	if out.Files["misplaced.md"] != "found" || len(out.Recovered) != 1 || !strings.Contains(out.Recovered[0], "nested/deep/misplaced.md") {
		t.Fatalf("recovery = %v, files = %v", out.Recovered, out.Files)
	}
	if out.Facts == nil {
		t.Fatal("workspace facts missing")
	}
	if collectTaskOutputs(workspace, &domain.RunnerInvocation{}) != nil {
		t.Fatal("outputs reported without ReportOutputs")
	}
}

func TestRunnerReplayOutputsReportOnlyFreshFiles(t *testing.T) {
	t.Parallel()
	workspace := t.TempDir()
	for _, path := range []string{"old.md", "rewritten.md"} {
		if err := os.WriteFile(filepath.Join(workspace, path), []byte("report"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(workspace, "old"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "old", "missing.md"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	inv := &domain.RunnerInvocation{
		ReportOutputs: true, RecoverOutputs: true, OutputFiles: []string{"old.md", "rewritten.md", "missing.md"},
		FreshOutputFiles: []string{"old.md", "rewritten.md", "missing.md"},
	}
	baseline, err := runtime.SnapshotArtifactOutputs(workspace, inv.FreshOutputFiles)
	if err != nil {
		t.Fatal(err)
	}
	replacement := filepath.Join(workspace, "new-report.md")
	if err := os.WriteFile(replacement, []byte("report"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, filepath.Join(workspace, "rewritten.md")); err != nil {
		t.Fatal(err)
	}
	out := collectTaskOutputs(workspace, inv, baseline)
	if out.FileErrors["old.md"] == "" || out.Files["old.md"] != "" ||
		out.Files["rewritten.md"] != "report" || len(out.FreshOutputFiles) != 1 ||
		out.FreshOutputFiles[0] != "rewritten.md" || len(out.Recovered) != 0 || out.Files["missing.md"] != "" {
		t.Fatalf("incorrect replay report: %+v", out)
	}
	nextBaseline, err := runtime.SnapshotArtifactOutputs(workspace, inv.FreshOutputFiles)
	if err != nil {
		t.Fatal(err)
	}
	inv.RetainedOutputSHA256 = map[string]string{"rewritten.md": runtime.WorkspaceContentSHA("report")}
	out = collectTaskOutputs(workspace, inv, nextBaseline)
	if out.Files["rewritten.md"] != "report" || out.FileErrors["rewritten.md"] != "" || len(out.FreshOutputFiles) != 0 {
		t.Fatalf("same verified body was lost between invocations: %+v", out)
	}
}
