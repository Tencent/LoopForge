package runtime

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestRunnerCheckpointQuotaAndIntegrity(t *testing.T) {
	base, root := t.TempDir(), t.TempDir()
	owner, id := "runner", "run"
	buf := make([]byte, 650<<10)
	rand.Read(buf)
	if err := os.WriteFile(filepath.Join(root, "note"), buf, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	save := func(key string, limit int64) (domain.WorkspaceCheckpointTransfer, error) {
		return SaveRunnerCheckpoint(ctx, base, root, owner, id, domain.WorkspaceCheckpointTransfer{LocalKey: key}, limit)
	}
	var wg sync.WaitGroup
	var refs [2]domain.WorkspaceCheckpointTransfer
	var errs [2]error
	for i := range refs {
		wg.Go(func() { refs[i], errs[i] = save(domain.NewRunnerCheckpointKey(owner), 1<<20) })
	}
	wg.Wait()
	if errs[0] != nil {
		refs[0], refs[1] = refs[1], refs[0]
		errs[0], errs[1] = errs[1], errs[0]
	}
	if errs[0] != nil || !errors.Is(errs[1], ErrRunnerCheckpointQuota) {
		t.Fatalf("concurrent writers exceeded budget: %v", errs)
	}
	ref := refs[0]
	dir := filepath.Join(base, runnerCheckpointDir)
	path := filepath.Join(dir, checkpointFilename(id, ref.LocalKey))
	if stat, err := os.Stat(path); err != nil || stat.Mode().Perm() != 0600 || stat.Size() != ref.Size {
		t.Fatalf("published file %v %v", stat, err)
	}
	if _, err := save(ref.LocalKey, 4<<20); err == nil {
		t.Fatal("generation overwritten")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("leaked staging file %v %v", entries, err)
	}
	if err := ReadRunnerCheckpoint(ctx, base, "", owner, id, ref); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "restore")
	reject := func(runner, run string) {
		t.Helper()
		if err := ReadRunnerCheckpoint(ctx, base, target, runner, run, ref); err == nil {
			t.Fatal("untrusted restore succeeded")
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Fatal("invalid archive published")
		}
	}
	reject("other", id)
	reject(owner, "other")
	archive, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other")
	if err := os.Rename(path, other); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", path); err != nil {
		t.Fatal(err)
	}
	reject(owner, id)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	archive[len(archive)/2] ^= 1
	if err := os.WriteFile(path, archive, 0600); err != nil {
		t.Fatal(err)
	}
	reject(owner, id)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := SaveRunnerCheckpoint(canceled, base, root, owner, id, domain.WorkspaceCheckpointTransfer{LocalKey: domain.NewRunnerCheckpointKey(owner)}, 4<<20); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestRunnerCheckpointSweepFences(t *testing.T) {
	base, owner := t.TempDir(), "r"
	dir := filepath.Join(base, runnerCheckpointDir)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	create := func(runner, suffix string, age time.Duration) string {
		name := checkpointFilename("run", domain.NewRunnerCheckpointKey(runner)) + suffix
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("file"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
		return name
	}
	stale := create(owner, ".partial", 2*time.Hour)
	fresh := create(owner, ".partial", 0)
	other := create("different", "", 2*time.Hour)
	old := create(owner, "", 2*time.Hour)
	young := create(owner, "", 0)
	ref, _ := checkpointCandidate(old, owner)
	var sweep CheckpointSweep
	defer sweep.Close()
	batch := sweep.Candidates(base, owner, now)
	if len(batch) != 1 || batch[0] != ref {
		t.Fatalf("candidates %v", batch)
	}
	if _, err := os.Stat(filepath.Join(dir, stale)); !os.IsNotExist(err) {
		t.Fatal("stale partial retained")
	}
	sweep.Discard(base, owner, batch, nil)
	sweep.Discard(base, owner, batch, []string{domain.NewRunnerCheckpointKey(owner)})
	sweep.Discard(base, "different", batch, []string{ref.Key})
	for _, name := range []string{fresh, other, old, young} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	blocked, err := openCheckpointDir(base, false)
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	lock := tryCheckpointSweepLock(blocked)
	if lock == nil {
		t.Fatal("lock")
	}
	sweep.Discard(base, owner, batch, []string{ref.Key})
	lock.Close()
	if _, err := os.Stat(filepath.Join(dir, old)); err != nil {
		t.Fatal("deleted during publication")
	}
	sweep.Discard(base, owner, batch, []string{ref.Key})
	if _, err := os.Stat(filepath.Join(dir, old)); !os.IsNotExist(err) {
		t.Fatal("confirmed garbage retained")
	}
	offer := domain.WorkspaceCheckpointTransfer{LocalKey: domain.NewRunnerCheckpointKey(owner)}
	_, err = SaveRunnerCheckpoint(t.Context(), base, t.TempDir(), owner, "new", offer, 8)
	if !errors.Is(err, ErrRunnerCheckpointQuota) || !strings.Contains(err.Error(), "4 bytes from other Runner identities") {
		t.Fatalf("missing rebind diagnostic: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, other)); err != nil || string(b) != "file" {
		t.Fatal("quota recovery lost another Runner's copy")
	}
}
