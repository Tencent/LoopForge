package runtime

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestCheckpointLimitStagesReportExactBudget(t *testing.T) {
	for _, tc := range []struct {
		stage string
		limit int64
	}{
		{"inline RPC", WorkspaceCheckpointMaxBytes},
		{"compressed archive", WorkspaceCheckpointArchiveMaxBytes},
		{"expanded tar", workspaceCheckpointExpandedMax},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			// Simulate an almost-full stream without allocating multi-GiB fixtures.
			w := &checkpointBoundedWriter{writer: io.Discard, stage: tc.stage, left: 1, written: tc.limit - 1}
			n, err := w.Write([]byte("ab"))
			var limit *WorkspaceCheckpointLimitError
			if n != 0 || !errors.As(err, &limit) || limit.Stage != tc.stage || limit.Limit != tc.limit || limit.Observed != tc.limit+1 {
				t.Fatalf("wrong limit: %d, %#v, %v", n, limit, err)
			}
			if !IsPermanentWorkspaceCheckpointError(err.Error()) {
				t.Fatalf("admission release no longer recognizes limit: %v", err)
			}
		})
	}
}

func TestCheckpointCaptureLimitIncludesBoundedObservedSources(t *testing.T) {
	root := t.TempDir()
	data := make([]byte, 4096)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "large.bin"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".agentflow"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".agentflow", "private.bin"), data, 0600); err != nil {
		t.Fatal(err)
	}
	err := CreateWorkspaceCheckpointToContext(context.Background(), root, &checkpointBoundedWriter{writer: io.Discard, left: 1024, stage: "inline RPC"})
	var limit *WorkspaceCheckpointLimitError
	if !errors.As(err, &limit) || limit.Stage != "inline RPC" || limit.Limit != 1024 {
		t.Fatalf("capture did not preserve typed error: %v", err)
	}
	if len(limit.LargestFiles) != 1 || limit.LargestFiles[0].Path != "large.bin" || limit.LargestFiles[0].Bytes != 4096 {
		t.Fatalf("wrong sources: %#v", limit.LargestFiles)
	}
	if strings.Contains(err.Error(), root) || strings.Contains(err.Error(), "private.bin") {
		t.Fatalf("diagnostic disclosed excluded/root path: %v", err)
	}
	var largest []CheckpointFileSize
	for i := int64(1); i <= 100; i++ {
		largest = recordCheckpointFile(largest, "file\nname", i)
	}
	if len(largest) != 5 || largest[0].Bytes != 100 || largest[4].Bytes != 96 {
		t.Fatalf("unbounded or unsorted diagnostic: %#v", largest)
	}
	quoted := checkpointSources(checkpointLimit("archive entries", 100000, 100001, "entries"), largest).Error()
	if strings.Contains(quoted, "\n") || !strings.Contains(quoted, "100000 entries") {
		t.Fatalf("unsafe/incomplete diagnostic: %s", quoted)
	}
}

func TestCheckpointTransferLimitRejectsBeforeWriting(t *testing.T) {
	root := t.TempDir()
	p := &CheckpointTransfers{}
	_, err := p.handle(context.Background(), root, domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationCheckpointUpload, CheckpointTransfer: &domain.WorkspaceCheckpointTransfer{Size: WorkspaceCheckpointArchiveMaxBytes + 1}})
	var limit *WorkspaceCheckpointLimitError
	if !errors.As(err, &limit) || limit.Stage != "compressed archive" {
		t.Fatalf("wrong manifest error: %v", err)
	}
	file, err := os.CreateTemp(t.TempDir(), "transfer-")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	p.items = map[string]*checkpointTransfer{"transfer": {runID: "run", root: root, mode: domain.RunnerWorkspaceOperationCheckpointUpload, file: file, used: time.Now(), info: domain.WorkspaceCheckpointTransfer{Size: 8 << 20}}}
	_, err = p.handle(context.Background(), root, domain.RunnerWorkspaceRequest{RunID: "run", Operation: domain.RunnerWorkspaceOperationCheckpointAppend, CheckpointTransfer: &domain.WorkspaceCheckpointTransfer{ID: "transfer", Data: make([]byte, WorkspaceCheckpointChunkBytes+1)}})
	if !errors.As(err, &limit) || limit.Stage != "transfer chunk" || limit.Limit != WorkspaceCheckpointChunkBytes {
		t.Fatalf("wrong chunk error: %v", err)
	}
	info, _ := file.Stat()
	if info.Size() != 0 {
		t.Fatal("oversized chunk was partially written")
	}
}
