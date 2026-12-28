package runtime

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestCheckpointRestoreWaitsForBoundedSyncs(t *testing.T) {
	const count = checkpointSyncLimit * 3
	var headers []*tar.Header
	for i := range count {
		headers = append(headers, &tar.Header{Name: fmt.Sprintf("file-%d", i), Mode: 0600, Typeflag: tar.TypeReg})
	}
	data := makeCheckpoint(t, headers...)
	root := filepath.Join(t.TempDir(), "dest")
	started := make(chan struct{}, count)
	release := make(chan struct{})
	var active, peak, done atomic.Int32
	finish := func(file *os.File) error {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		started <- struct{}{}
		<-release
		err := syncCheckpointFile(file)
		done.Add(1)
		return err
	}
	result := make(chan error, 1)
	go func() { result <- restoreWorkspaceCheckpointFrom(root, bytes.NewReader(data), finish) }()
	selectDone := time.After(5 * time.Second)
	for range checkpointSyncLimit {
		select {
		case <-started:
		case <-selectDone:
			close(release)
			t.Fatal("did not overlap file syncs")
		}
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Error("workspace published with pending syncs")
	}
	close(release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if peak.Load() != checkpointSyncLimit || active.Load() != 0 || done.Load() != count {
		t.Fatalf("peak=%d active=%d completed=%d", peak.Load(), active.Load(), done.Load())
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != count {
		t.Fatalf("file count=%d err=%v", len(entries), err)
	}
}

func TestCheckpointRestoreSyncErrorPreventsPublication(t *testing.T) {
	injected := errors.New("sync failed")
	for _, count := range []int{1, checkpointSyncLimit + 5} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			var headers []*tar.Header
			for i := range count {
				headers = append(headers, &tar.Header{Name: fmt.Sprintf("item-%d", i), Mode: 0600, Typeflag: tar.TypeReg})
			}
			data := makeCheckpoint(t, headers...)
			parent := t.TempDir()
			var finished atomic.Int32
			err := restoreWorkspaceCheckpointFrom(filepath.Join(parent, "dest"), bytes.NewReader(data), func(file *os.File) error {
				_ = file.Close()
				finished.Add(1)
				return injected
			})
			if !errors.Is(err, injected) {
				t.Fatalf("sync failure lost: %v", err)
			}
			if n := finished.Load(); n != int32(min(count, checkpointSyncLimit)) {
				t.Fatalf("finished %d files", n)
			}
			if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
				t.Fatalf("partial publication or staging leak: %v %v", entries, err)
			}
		})
	}
}

func TestCheckpointRestoreDrainsSyncBeforeCleaningRejectedArchive(t *testing.T) {
	// The second header is invalid while the first file is still open.
	// Check that cleanup waits for the file even on the parser error path.
	data := makeCheckpoint(t, checkpointTestRegularHeader("item"), checkpointTestRegularHeader("item"))
	parent := t.TempDir()
	root := filepath.Join(parent, "dest")
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		result := make(chan error, 1)
		var started, closed bool
		go func() {
			result <- restoreWorkspaceCheckpointFrom(root, bytes.NewReader(data), func(file *os.File) error {
				started = true
				<-release
				err := file.Close()
				closed = true
				return err
			})
		}()
		synctest.Wait()
		if !started || len(result) != 0 {
			t.Error("restore did not wait for pending file on invalid input")
		}
		entries, err := os.ReadDir(parent)
		if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), ".workspace-restore-") {
			t.Errorf("staging tree was removed or published too early: %v %v", entries, err)
		}
		close(release)
		if err := <-result; err == nil || !strings.Contains(err.Error(), "invalid checkpoint entry") {
			t.Errorf("missing duplicate entry error: %v", err)
		}
		if !closed {
			t.Error("restore returned before file close")
		}
	})
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 0 {
		t.Fatalf("incomplete workspace or staging directory left behind: %v %v", entries, err)
	}
}

func TestCheckpointValidationChecksPathsAndConsumesEveryBody(t *testing.T) {
	base, dir := openCheckpointTestRoot(t)
	header := &tar.Header{Typeflag: tar.TypeReg, Size: 3, Mode: 0600}
	input := strings.NewReader("abcXYZ")
	if err := restoreCheckpointEntry(base, "item", header, input, nil); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "item"))
	if err != nil || info.Size() != 0 || input.Len() != 3 {
		t.Fatalf("expected empty placeholder after consuming 3 bytes, %v", err)
	}
	if err := restoreCheckpointEntry(base, "item/file", header, input, nil); err == nil {
		t.Fatal("file accepted as directory")
	}
	if err := restoreCheckpointEntry(base, "short", header, strings.NewReader("x"), nil); err == nil {
		t.Fatal("short validation read succeeded")
	}
	valid := makeCheckpoint(t, checkpointTestRegularHeader("one"), checkpointTestRegularHeader("two"))
	bad := bytes.Clone(valid)
	bad[len(bad)-5] ^= 0xff
	if err := ValidateWorkspaceCheckpointFrom(bytes.NewReader(bad)); err == nil {
		t.Fatal("damaged gzip validated")
	}
	duplicate := makeCheckpoint(t, checkpointTestRegularHeader("one"), checkpointTestRegularHeader("one"))
	if err := ValidateWorkspaceCheckpointFrom(bytes.NewReader(duplicate)); err == nil {
		t.Fatal("duplicate validated")
	}
}

func checkpointTestRegularHeader(name string) *tar.Header {
	return &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0600}
}
