package engine

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestReportedOutputsValidateRepositoryScopedContracts(t *testing.T) {
	t.Parallel()
	run := domain.Run{ID: "run-1", Repositories: []domain.RepositoryContext{
		{RepositoryID: "a", Name: "a", WorkspaceDir: "svc-a"},
		{RepositoryID: "b", Name: "b", WorkspaceDir: "svc-b"},
	}}
	node := domain.WorkflowNode{ID: "impl", ExecutionScope: domain.ExecutionScopeRepositories, ArtifactOutputs: []domain.ArtifactContract{{Name: "notes", Path: "notes.md", Required: true}}}
	if got := artifactOutputFiles(run, node); strings.Join(got, ",") != "svc-a/notes.md,svc-b/notes.md" {
		t.Fatalf("output files = %v", got)
	}
	reported := newReportedOutputs(nil)
	reported.absorb(&domain.RunnerTaskOutputs{Files: map[string]string{"svc-a/notes.md": "A"}})
	if err := validateArtifactOutputs(reported, run, node); err == nil || !strings.Contains(err.Error(), "svc-b") {
		t.Fatalf("missing svc-b output not reported: %v", err)
	}
	reported.absorb(&domain.RunnerTaskOutputs{Files: map[string]string{"svc-b/notes.md": "B"}, Patches: map[string]string{"svc-b": "repository-patch summary\nM\tmain.go"}})
	if err := validateArtifactOutputs(reported, run, node); err != nil {
		t.Fatal(err)
	}
	artifacts, err := collectArtifactsMode(reported, run, node, "", false)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]string{}
	for _, artifact := range artifacts {
		byKey[artifact.RepositoryDir+"/"+artifact.Name] = artifact.Content
	}
	if byKey["svc-a/notes"] != "A" || byKey["svc-b/notes"] != "B" || !strings.Contains(byKey["svc-b/repository-patch"], "main.go") {
		t.Fatalf("artifacts = %v", byKey)
	}
	if _, ok := byKey["svc-a/repository-patch"]; ok {
		t.Fatal("unchanged checkout produced a patch")
	}

	reported.reset()
	reported.absorb(&domain.RunnerTaskOutputs{TooLarge: []string{"svc-a/notes.md"}, Files: map[string]string{"svc-b/notes.md": "B"}})
	if err := validateArtifactOutputs(reported, run, node); !errors.Is(err, errLegacyOutputTooLarge) {
		t.Fatalf("oversized output not reported as such: %v", err)
	}
	reported.transfer = true
	if err := validateArtifactOutputs(reported, run, node); !errors.Is(err, errOutputTooLarge) {
		t.Fatalf("streamed oversized output not reported as such: %v", err)
	}
}

func TestReadGateResultFromReportedOutputs(t *testing.T) {
	t.Parallel()
	path := gateResultPath("review", 1)
	reported := newReportedOutputs(nil)
	if result, err := readGateResultFrom(reported, path); err != nil || result != nil {
		t.Fatalf("absent gate result = %+v, %v", result, err)
	}
	reported.absorb(&domain.RunnerTaskOutputs{Files: map[string]string{path: `{"decision":"pass","reason":"ok"}`}})
	result, err := readGateResultFrom(reported, path)
	if err != nil || result == nil || result.Decision != "pass" {
		t.Fatalf("gate result = %+v, %v", result, err)
	}
}

func TestRunnerArtifactInputsMatchWorkspaceMount(t *testing.T) {
	t.Parallel()
	wf := domain.WorkflowDefinition{Edges: []domain.WorkflowEdge{{Source: "impl", Target: "review"}}}
	run := domain.Run{Artifacts: []domain.Artifact{
		{NodeID: "impl", Attempt: 1, Name: "notes", MediaType: "text/markdown", RepositoryDir: "svc-a", Content: "A"},
		{NodeID: "impl", Attempt: 1, Name: "repository-patch", RepositoryDir: "svc-a", Content: "repository-patch summary\nM\tmain.go"},
	}}
	manifest, files, _ := runnerArtifactInputs(wf, domain.WorkflowNode{ID: "review"}, run)
	if len(files) != 1 || files[0].Path != ".agentflow/inputs/impl/svc-a/notes.md" || files[0].Content != "A" {
		t.Fatalf("files = %+v", files)
	}
	if !strings.Contains(manifest, files[0].Path) || !strings.Contains(manifest, "source of truth") {
		t.Fatalf("manifest = %s", manifest)
	}
	dir := t.TempDir()
	local, err := materializeInputs(dir, wf, domain.WorkflowNode{ID: "review"}, run)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(local, files[0].Path) {
		t.Fatalf("local manifest points elsewhere than the mounted file: %s", local)
	}
}

func TestArtifactHandoffRemovesAnOutputOmittedFromTheNewAttempt(t *testing.T) {
	t.Parallel()
	wf := domain.WorkflowDefinition{Edges: []domain.WorkflowEdge{edge("review", "next")}}
	next := domain.WorkflowNode{ID: "next"}
	run := domain.Run{WorkflowSnapshot: wf, Nodes: map[string]*domain.NodeRun{
		"review": {Status: "succeeded", Attempt: 1},
	}}
	oldOptional := domain.Artifact{NodeID: "review", Attempt: 1, Name: "optional", Content: "old"}
	run.Artifacts = []domain.Artifact{oldOptional}
	workspace := t.TempDir()
	if _, err := materializeInputs(workspace, wf, next, run); err != nil {
		t.Fatal(err)
	}

	run.Nodes["review"].Attempt = 2
	run.Artifacts = append(run.Artifacts, domain.Artifact{NodeID: "review", Attempt: 2, Name: "report", Content: "new"})
	manifest, files, stale := runnerArtifactInputs(wf, next, run)
	oldPath := artifactInputRelPath(run, oldOptional)
	if len(files) != 1 || files[0].Content != "new" || strings.Contains(manifest, "optional") ||
		len(stale) != 1 || stale[0] != oldPath {
		t.Fatalf("runner handoff: files=%v stale=%v manifest=%q", files, stale, manifest)
	}
	if _, err := materializeInputs(workspace, wf, next, run); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workspace, oldPath)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("stale file still available: %v", err)
	}
	run.MarkStaleArtifacts()
	if !run.Artifacts[0].Stale || run.Artifacts[1].Stale {
		t.Fatalf("historical artifact flags: %+v", run.Artifacts)
	}
}

func TestArtifactProducerRetiresMountedFilesBeforeReplay(t *testing.T) {
	t.Parallel()
	workflow := domain.WorkflowDefinition{Edges: []domain.WorkflowEdge{
		edge("worker", "check"), edge("independent", "other-check"),
	}}
	worker := domain.WorkflowNode{ID: "worker"}
	check := domain.WorkflowNode{ID: "check"}
	old := domain.Artifact{NodeID: worker.ID, Attempt: 1, Name: "data", MediaType: "text/plain", Content: "v1"}
	retro := domain.Artifact{NodeID: worker.ID, Attempt: 1, Name: "loop-retro", MediaType: "text/markdown", Content: "old notes"}
	sibling := domain.Artifact{NodeID: "independent", Attempt: 1, Name: "data", MediaType: "text/plain", Content: "current"}
	run := domain.Run{
		WorkflowSnapshot: workflow,
		Nodes: map[string]*domain.NodeRun{
			worker.ID:     {Status: "succeeded", Attempt: 1},
			"independent": {Status: "succeeded", Attempt: 1},
		},
		Artifacts: []domain.Artifact{old, retro, sibling},
	}
	workspace := t.TempDir()
	for _, consumer := range []domain.WorkflowNode{check, {ID: "other-check"}} {
		if _, err := materializeInputs(workspace, workflow, consumer, run); err != nil {
			t.Fatal(err)
		}
	}

	run.Nodes[worker.ID] = &domain.NodeRun{Status: "running", Attempt: 2}
	_, _, retired := runnerArtifactInputs(workflow, worker, run)
	if len(retired) != 2 {
		t.Fatalf("runner did not retire the producer's two old inputs: %v", retired)
	}
	if _, err := materializeInputs(workspace, workflow, worker, run); err != nil {
		t.Fatal(err)
	}
	for _, artifact := range []domain.Artifact{old, retro} {
		if _, err := os.Stat(filepath.Join(workspace, artifactInputRelPath(run, artifact))); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("old %s still readable when producer restarted: %v", artifact.Name, err)
		}
	}
	if body, err := os.ReadFile(filepath.Join(workspace, artifactInputRelPath(run, sibling))); err != nil || string(body) != "current" {
		t.Fatalf("independent branch input = %q, %v", body, err)
	}

	run.Nodes[worker.ID].Status = "succeeded"
	refreshed := old
	refreshed.Attempt, refreshed.Content = 2, "v2"
	run.Artifacts = append(run.Artifacts, refreshed)
	if _, err := materializeInputs(workspace, workflow, check, run); err != nil {
		t.Fatal(err)
	}
	if body, err := os.ReadFile(filepath.Join(workspace, artifactInputRelPath(run, old))); err != nil || string(body) != "v2" {
		t.Fatalf("second round input = %q, %v", body, err)
	}
}

func TestReportedReplayArtifactsRequireFreshnessEvidence(t *testing.T) {
	t.Parallel()
	const path = "review.md"
	outputs := newReportedOutputs(nil)
	outputs.previousOutputs = map[string]map[string]bool{path: {
		runtime.WorkspaceContentSHA("same report"):  true,
		runtime.WorkspaceContentSHA("later report"): true,
	}}
	report := &domain.RunnerTaskOutputs{Files: map[string]string{path: "same report"}}
	outputs.absorb(report)
	if _, err := outputs.readFile(path); err == nil {
		t.Fatal("legacy runner accepted the previous attempt's unchanged report")
	}

	report.FreshOutputFiles = []string{path}
	outputs.absorb(report)
	outputs.reset()
	report.FreshOutputFiles = nil
	outputs.absorb(report)
	if got, err := outputs.readFile(path); err != nil || string(got) != "same report" {
		t.Fatalf("rewritten identical report = %q, %v", got, err)
	}
	invocation := domain.RunnerInvocation{OutputFiles: []string{path}}
	outputs.requireFreshOutputs(&invocation)
	if len(invocation.FreshOutputFiles) != 1 || invocation.RetainedOutputSHA256[path] != runtime.WorkspaceContentSHA("same report") {
		t.Fatalf("retained evidence was not scoped to exact report: %+v", invocation)
	}
	outputs.reset()
	report.Files[path] = "later report"
	outputs.absorb(report)
	if _, err := outputs.readFile(path); err == nil {
		t.Fatal("proof for one body authorized a different historical report")
	}
}

func TestWaitingApprovalArtifactIsCurrentButNotHandedOff(t *testing.T) {
	t.Parallel()
	run := domain.Run{
		Nodes: map[string]*domain.NodeRun{"review": {Status: "waiting_approval", Attempt: 2}},
		Artifacts: []domain.Artifact{
			{NodeID: "review", Attempt: 1, Name: "report"},
			{NodeID: "review", Attempt: 2, Name: "report"},
		},
	}
	run.MarkStaleArtifacts()
	if !run.Artifacts[0].Stale || run.Artifacts[1].Stale {
		t.Fatalf("approval artifact history = %+v", run.Artifacts)
	}
	if got := currentNodeArtifacts(run); len(got) != 0 {
		t.Fatalf("unapproved artifacts were handed off: %+v", got)
	}
	run.Nodes["review"].Status = "succeeded"
	if got := currentNodeArtifacts(run); len(got) != 1 || got[0].Attempt != 2 {
		t.Fatalf("approved artifacts = %+v", got)
	}
}

func TestReplayDoesNotRecoverAnUnverifiedWorkspaceCopy(t *testing.T) {
	t.Parallel()
	workspace := t.TempDir()
	copyDir := filepath.Join(workspace, "old")
	if err := os.Mkdir(copyDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copyDir, "report.md"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	baseline, err := runtime.SnapshotArtifactOutputs(workspace, []string{"report.md"})
	if err != nil {
		t.Fatal(err)
	}
	outputs := archivedWorkspaceOutputs{workspaceOutputs: workspaceOutputs(workspace), baseline: baseline}
	node := domain.WorkflowNode{ArtifactOutputs: []domain.ArtifactContract{{Name: "report", Path: "report.md", Required: true}}}
	if got := recoverNodeOutputs(outputs, workspace, "", node); len(got) != 0 {
		t.Fatalf("old copy recovered during replay: %v", got)
	}
	if _, err := os.Stat(filepath.Join(workspace, "report.md")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("failed replay materialized old report: %v", err)
	}
}
