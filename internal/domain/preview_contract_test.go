package domain

import (
	"strings"
	"testing"
)

func TestPreviewContractValidateRejectsUnresolvableSourcePath(t *testing.T) {
	// Regression: sourcePath "." passed the old substring check when the
	// workflow was saved, then failed finalization with
	// "preview path is outside the run workspace: ." after the whole run
	// had already executed (run-1796275018382318171).
	for _, sourcePath := range []string{".", "./", "dist/..", "dist/../build", "%2e%2e", "dist/%2e%2e"} {
		contract := &PreviewContract{Enabled: true, Kind: "static", SourcePath: sourcePath}
		err := contract.Validate()
		if err == nil {
			t.Fatalf("Validate() accepted sourcePath %q; want rejection", sourcePath)
		}
		if !strings.Contains(err.Error(), "sourcePath") {
			t.Fatalf("Validate() error for %q must mention sourcePath: %v", sourcePath, err)
		}
	}
}

func TestPreviewContractValidateRejectsUnresolvableIndexFile(t *testing.T) {
	for _, indexFile := range []string{"..", "../index.html", "/index.html", "a\\b.html", "%2e%2e"} {
		contract := &PreviewContract{Enabled: true, Kind: "static", SourcePath: "dist", IndexFile: indexFile}
		err := contract.Validate()
		if err == nil {
			t.Fatalf("Validate() accepted indexFile %q; want rejection", indexFile)
		}
		if !strings.Contains(err.Error(), "indexFile") {
			t.Fatalf("Validate() error for %q must mention indexFile: %v", indexFile, err)
		}
	}
}

func TestPreviewContractValidateAcceptsWorkspaceRelativePaths(t *testing.T) {
	for _, tc := range []struct {
		sourcePath string
		indexFile  string
	}{
		{sourcePath: "", indexFile: ""}, // defaults: dist + index.html
		{sourcePath: "dist", indexFile: "index.html"},
		{sourcePath: "docs/v2", indexFile: "en/index.html"}, // nested index inside the source
		{sourcePath: "./dist", indexFile: ""},               // resolved inside the workspace
		{sourcePath: " dist/ ", indexFile: " 404.html "},
	} {
		contract := &PreviewContract{Enabled: true, Kind: "static", SourcePath: tc.sourcePath, IndexFile: tc.indexFile}
		if err := contract.Validate(); err != nil {
			t.Fatalf("Validate() rejected sourcePath %q indexFile %q: %v", tc.sourcePath, tc.indexFile, err)
		}
		if tc.sourcePath == "" && contract.SourcePath != PreviewDefaultSource {
			t.Fatalf("default sourcePath = %q; want %q", contract.SourcePath, PreviewDefaultSource)
		}
	}
}

func TestAttachPreviewBuildRejectsUnresolvableSourcePath(t *testing.T) {
	wf := WorkflowDefinition{
		ID:      "front",
		Preview: &PreviewContract{Enabled: true, Kind: "static", SourcePath: "."},
		Nodes:   []WorkflowNode{{ID: "impl", Name: "实现", Type: "script"}},
	}
	if _, err := AttachPreviewBuild(wf); err == nil {
		t.Fatal("AttachPreviewBuild accepted preview sourcePath \".\"; want rejection")
	}
}
