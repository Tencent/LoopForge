package repo

import (
	"agentflow/internal/domain"
	"agentflow/internal/objectstore"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCheckpointObjectsLeaseSwapAndCollection(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	t.Setenv("AGENTFLOW_OBJECT_DIR", root)
	t.Setenv("AGENTFLOW_OBJECT_MIN_BYTES", "100")
	t.Setenv("AGENTFLOW_S3_ENDPOINT", "")
	st, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const id = "isolated-object-run"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(st.PutRun(domain.Run{ID: id, Status: "succeeded", Nodes: map[string]*domain.NodeRun{}}))
	now := time.Now().UTC()
	token, err := st.BeginWorkspaceUse(id, now)
	must(err)
	value := bytes.Repeat([]byte("快照"), 1<<20)
	publish := func(data []byte) error {
		return st.SaveWorkspaceCheckpointStream(id, token, now, bytes.NewReader(data))
	}
	read := func() ([]byte, error) {
		in, err := st.OpenWorkspaceCheckpointArchive(id)
		if err != nil {
			return nil, err
		}
		defer in.Close()
		return io.ReadAll(in)
	}
	must(publish(value))
	var parts []workspaceCheckpointChunk
	must(st.DB.Where("run_id = ?", id).Find(&parts).Error)
	if len(parts) != 2 {
		t.Fatal(len(parts))
	}
	for _, p := range parts {
		if p.ObjectToken == "" || len(p.Data) != 0 {
			t.Fatal("bytes left in SQL")
		}
	}
	files := func() []string {
		var list []string
		must(filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				list = append(list, path)
			}
			return err
		}))
		return list
	}
	b, err := read()
	must(err)
	if !bytes.Equal(b, value) || len(files()) != 2 {
		t.Fatal("round trip failed")
	}
	t.Setenv("AGENTFLOW_OBJECT_DIR", t.TempDir())
	if _, err := read(); !errors.Is(err, objectstore.ErrUnavailable) {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_OBJECT_DIR", root)
	if err := st.SaveWorkspaceCheckpointStream(id, "lost", now, bytes.NewReader(value)); !errors.Is(err, ErrWorkspaceInUse) {
		t.Fatal(err)
	}
	b, err = read()
	must(err)
	if !bytes.Equal(b, value) {
		t.Fatal("stale writer replaced the manifest")
	}
	must(os.WriteFile(files()[0], []byte("corrupt"), 0600))
	if _, err := read(); !errors.Is(err, objectstore.ErrIntegrity) {
		t.Fatal(err)
	}
	must(publish(value[:500]))
	n, err := CollectObjects(ctx, st.DB, true)
	must(err)
	if n != 2 || len(files()) != 1 {
		t.Fatal(n, files())
	}
	must(st.SaveWorkspaceCheckpoint(id, token, now, []byte("legacy-inline")))
	n, err = CollectObjects(ctx, st.DB, true)
	must(err)
	if n != 1 || len(files()) != 0 {
		t.Fatal(n, files())
	}
	b, err = read()
	must(err)
	if string(b) != "legacy-inline" {
		t.Fatal("inline checkpoint lost")
	}
}
