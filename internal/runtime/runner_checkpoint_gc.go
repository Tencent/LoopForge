package runtime

import (
	"os"
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
)

// CheckpointSweep walks at most one directory page per heartbeat. Never
// expire a completed file by local age alone, even on a full disk.
type CheckpointSweep struct {
	mu     sync.Mutex
	cursor *os.File
	next   time.Time
}

func (s *CheckpointSweep) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cursor != nil {
		s.cursor.Close()
		s.cursor = nil
	}
}

func (s *CheckpointSweep) Candidates(base, runnerID string, now time.Time) []domain.RunnerCheckpointCandidate {
	s.mu.Lock()
	defer s.mu.Unlock()
	if base == "" || runnerID == "" || now.Before(s.next) {
		return nil
	}
	dir, err := openCheckpointDir(base, false)
	if err != nil {
		s.next = now.Add(time.Hour)
		return nil
	}
	defer dir.Close()
	if s.cursor == nil {
		s.cursor, err = dir.Open(".")
		if err != nil {
			return nil
		}
	}
	entries, err := s.cursor.Readdir(domain.RunnerCheckpointBatch)
	if err != nil || len(entries) < domain.RunnerCheckpointBatch {
		s.cursor.Close()
		s.cursor = nil
		s.next = now.Add(time.Hour)
	}
	var candidates []domain.RunnerCheckpointCandidate
	for _, item := range entries {
		if !item.Mode().IsRegular() || now.Sub(item.ModTime()) < checkpointOrphanGrace {
			continue
		}
		name := item.Name()
		ref, ok := checkpointCandidate(strings.TrimSuffix(name, ".partial"), runnerID)
		if !ok {
			continue
		}
		if strings.HasSuffix(name, ".partial") {
			if lock := tryCheckpointSweepLock(dir); lock != nil {
				_ = dir.Remove(name)
				lock.Close()
			}
			continue
		}
		candidates = append(candidates, ref)
	}
	return candidates
}

func (s *CheckpointSweep) Discard(base, runnerID string, sent []domain.RunnerCheckpointCandidate, released []string) {
	if len(sent) == 0 || len(released) == 0 || len(released) > domain.RunnerCheckpointBatch {
		return
	}
	dir, err := openCheckpointDir(base, false)
	if err != nil {
		return
	}
	defer dir.Close()
	lock := tryCheckpointSweepLock(dir)
	if lock == nil {
		return
	}
	defer lock.Close()
	allowed := make(map[string]bool, len(released))
	for _, key := range released {
		allowed[key] = true
	}
	for _, c := range sent {
		if allowed[c.Key] && domain.OwnsRunnerCheckpoint(runnerID, c.Key) {
			_ = dir.Remove(checkpointFilename(c.RunID, c.Key))
		}
	}
}
