package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// Local archive IDs fit the existing 64-character column. Old MySQL IDs
// consist entirely of hex digits. The frozen execution target supplies the
// actual Runner ID; the prefix prevents following a different machine.
func RunnerCheckpointPrefix(runnerID string) string {
	sum := sha256.Sum256([]byte(runnerID))
	return "rc1" + hex.EncodeToString(sum[:12])
}

// A new generation is never republished once replaced. This makes delayed
// acknowledgements for garbage collection safe across restarts.
func NewRunnerCheckpointKey(runnerID string) string {
	var nonce [16]byte
	rand.Read(nonce[:])
	return RunnerCheckpointPrefix(runnerID) + hex.EncodeToString(nonce[:])
}

func OwnsRunnerCheckpoint(runnerID, key string) bool {
	if runnerID == "" || len(key) != 59 || !strings.HasPrefix(key, RunnerCheckpointPrefix(runnerID)) || key != strings.ToLower(key) {
		return false
	}
	_, err := hex.DecodeString(key[27:])
	return err == nil
}

const RunnerCheckpointBatch = 64

// Only the authenticated owner may request a collection decision. Never
// accept a path from the server, even in a positive reply.
type RunnerCheckpointCandidate struct {
	RunID string `json:"runId"`
	Key   string `json:"key"`
}
