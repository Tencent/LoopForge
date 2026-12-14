package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiskReportReadOnly(t *testing.T) {
	root := t.TempDir()
	write := func(name string, n int) string {
		t.Helper()
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, bytes.Repeat([]byte("x"), n), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	repo := write("first/repo/.git/objects/pack/demo.pack", 4096)
	write("first/repo/src/main.go", 32)
	write("second/web/node_modules/x/dist/index.js", 131072)
	write("second/web/dist/index.js", 2048)
	if err := os.Link(repo, filepath.Join(root, "second", "linked.pack")); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "sensitive"), []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "foreign")); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(root, "sparse"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(1 << 26); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	args := []string{"-report", "-workspace-root", root, "-json", "-top", "1", "-target-bytes", "65536"}
	o, err := parse(args, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run(t.Context(), o, &out); err != nil {
		t.Fatal(err)
	}
	t.Log(out.String())
	var got result
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Action != "preview" || !got.Complete || got.Shortfall != 65536 || len(got.Candidates) != 0 || got.Cache.Total.Logical != 0 {
		t.Fatalf("unexpected result: %+v", got)
	}
	u := got.Workspace
	if u.Skipped != 2 || u.ByKind["dependencies"].Logical != 131072 || u.ByKind["build"].Logical != 2048 || u.ByKind["git"].Logical != 4096 || u.ByKind["other"].Logical != 32+(1<<26) {
		t.Fatalf("invalid breakdown: %+v", u)
	}
	if len(u.Largest) != 1 || u.Largest[0].Name != "second" || u.Total.Allocated >= u.Total.Logical {
		t.Fatalf("sparse file counted as allocated: %+v", u)
	}
	if _, err := os.Stat(repo); err != nil {
		t.Fatal(err)
	}
	if _, err := measure(t.Context(), filepath.Join(root, "foreign"), 1, false); err == nil {
		t.Fatal("followed a linked root")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := measure(ctx, root, 1, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	u, err = measure(t.Context(), root, 0, false)
	if err != nil || len(u.Largest) != 0 {
		t.Fatalf("top=0 exposes path names: %+v %v", u, err)
	}
}

func TestDiskCommandRejectsInvalidRequests(t *testing.T) {
	for _, args := range []string{"-apply -report", "-apply -target-bytes 0", "-target-bytes -1", "-apply -idle 1h", "-top -1", "-apply extraneous"} {
		if _, err := parse(strings.Fields("-workspace-root /example "+args), io.Discard); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}

func TestDiskReportStagingIsInformational(t *testing.T) {
	for name, want := range map[string]string{"repo.git.tmp-321/objects/test": "staging", "repo.git.lock": "metadata", "repo.git/objects/test": "mirror"} {
		if got := category(name, true); got != want {
			t.Errorf("%s=%s, want %s", name, got, want)
		}
	}
}
