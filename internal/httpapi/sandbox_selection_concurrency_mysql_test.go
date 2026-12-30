package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/tracker"
)

func doHTTPJSON(h http.Handler, method, path string, body any) (int, map[string]any, error) {
	var raw []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		raw = b
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var decoded map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &decoded); err != nil {
		return rec.Code, nil, fmt.Errorf("decode %s %s response %d (%s): %w", method, path, rec.Code, rec.Body.String(), err)
	}
	return rec.Code, decoded, nil
}

// TestFR002ConcurrentShareAndUnshareMySQL exercises the real HTTP handlers on
// two independent connection pools against real MySQL. It guards NFR-003 and
// AC-12 under concurrency: a shared LOOP explicitly bound to a sandbox implies
// that sandbox is shared. Sandboxes and LOOPs are isolated per round and
// cleaned up so other MySQL tests on the same schema are unaffected.
func TestFR002ConcurrentShareAndUnshareMySQL(t *testing.T) {
	dsn := os.Getenv("AGENTFLOW_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("AGENTFLOW_TEST_MYSQL_DSN is not set")
	}
	t.Setenv("AGENTFLOW_SCHEDULER_ENABLED", "false")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "fr002-race-session-secret")

	s1, err := repo.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s1.Close()
	s2, err := repo.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()

	h1 := New(s1, engine.New(s1, runtime.NewManager(filepath.Join(t.TempDir(), "ws1"))), tracker.NewService(), "", "")
	h2 := New(s2, engine.New(s2, runtime.NewManager(filepath.Join(t.TempDir(), "ws2"))), tracker.NewService(), "", "")

	prefix := fmt.Sprintf("f2r-%x-", time.Now().UnixNano()%0xfffffffe)
	projID := prefix + "p"
	if err := s1.PutProject(domain.Project{ID: projID, Name: "race project"}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, cleanup := range []struct {
			table string
			where string
		}{
			{"workflows", "id LIKE ?"},
			{"sandboxes", "id LIKE ?"},
			{"projects", "id = ?"},
		} {
			arg := any(prefix + "%")
			if cleanup.table == "projects" {
				arg = projID
			}
			if err := s1.DB.Table(cleanup.table).Where(cleanup.where, arg).Delete(nil).Error; err != nil {
				t.Errorf("cleanup %s: %v", cleanup.table, err)
			}
		}
	}()

	recipe := &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}
	modes := []struct {
		name          string
		key           string
		startSharedSB bool
		confirmShare  bool
		rounds        int
	}{
		{name: "confirm-share-private-sandbox", key: "a", startSharedSB: false, confirmShare: true, rounds: 30},
		{name: "share-loop-with-already-shared-sandbox", key: "b", startSharedSB: true, confirmShare: false, rounds: 30},
	}

	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			for round := 0; round < mode.rounds; round++ {
				sbID := fmt.Sprintf("%s%s-%d", prefix, mode.key, round)
				loopID := sbID + "-loop"
				mustSeed := func(p domain.SandboxProfile) {
					if err := s1.PutSandbox(p); err != nil {
						t.Fatalf("round %d seed sandbox: %v", round, err)
					}
				}
				mustSeed(domain.SandboxProfile{ID: sbID, Name: sbID, ProjectID: projID, Driver: domain.SandboxDriverMicrosandbox, Shared: mode.startSharedSB, Dockerfile: recipe})

				if mode.startSharedSB {
					// Seed a private LOOP bound to the shared sandbox first.
					seedWf := map[string]any{"id": loopID, "name": loopID, "projectId": projID, "shared": false, "sandboxProfileId": sbID, "autoSelectSandbox": false, "revision": 0}
					if code, body, err := doHTTPJSON(h1, http.MethodPut, "/api/workflows", seedWf); err != nil || code != http.StatusOK {
						t.Fatalf("round %d seed LOOP: code=%d body=%v err=%v", round, code, body, err)
					}
				}

				loopBody := map[string]any{
					"id": loopID, "name": loopID, "projectId": projID, "shared": true,
					"sandboxProfileId": sbID, "autoSelectSandbox": false, "revision": 0,
				}
				if mode.confirmShare {
					loopBody["confirmShareSandbox"] = true
				} else {
					if wf, ok := s1.Workflow(loopID); ok {
						loopBody["revision"] = wf.Revision
					}
				}
				storedSB, _ := s1.Sandbox(sbID)
				storedSB.Shared = false

				start := make(chan struct{})
				var wg sync.WaitGroup
				var shareCode, unshareCode int
				var shareBody, unshareBody map[string]any
				var shareErr, unshareErr error
				wg.Add(2)
				go func() {
					defer wg.Done()
					<-start
					shareCode, shareBody, shareErr = doHTTPJSON(h1, http.MethodPut, "/api/workflows", loopBody)
				}()
				go func() {
					defer wg.Done()
					<-start
					unshareCode, unshareBody, unshareErr = doHTTPJSON(h2, http.MethodPut, "/api/sandboxes", storedSB)
				}()
				close(start)
				wg.Wait()

				if shareErr != nil {
					t.Fatalf("round %d share request error: %v", round, shareErr)
				}
				if unshareErr != nil {
					t.Fatalf("round %d unshare request error: %v", round, unshareErr)
				}
				// Without confirmShareSandbox, a share serialized after the unshare
				// legitimately gets 409 sandbox-share-confirmation-required and
				// writes nothing. A confirmed share always serializes safely (200).
				shareBlocked := shareCode == http.StatusConflict && unshareCode == http.StatusOK && shareBody["code"] == domain.SandboxShareConfirmationRequiredCode
				if shareCode != http.StatusOK && !(shareBlocked && !mode.confirmShare) {
					t.Fatalf("round %d unexpected share LOOP status = %d, body = %v", round, shareCode, shareBody)
				}
				if unshareCode != http.StatusOK && unshareCode != http.StatusConflict {
					t.Fatalf("round %d unshare status = %d, body = %v", round, unshareCode, unshareBody)
				}
				if unshareCode == http.StatusConflict && unshareBody["error"] != unshareConflictZh {
					t.Fatalf("round %d unshare 409 error = %v, want %q", round, unshareBody["error"], unshareConflictZh)
				}

				// Read through the other pool to avoid any connection-local state.
				afterSB, sbOK := s2.Sandbox(sbID)
				afterLoop, loopOK := s2.Workflow(loopID)
				if !sbOK || !loopOK {
					t.Fatalf("round %d missing rows after race: sandbox=%v loop=%v", round, sbOK, loopOK)
				}
				if shareBlocked {
					if afterLoop.Shared || afterSB.Shared {
						t.Fatalf("round %d rejected share must leave both private: loopShared=%v sbShared=%v", round, afterLoop.Shared, afterSB.Shared)
					}
					continue
				}
				if !afterLoop.Shared || afterLoop.SandboxProfileID != sbID {
					t.Fatalf("round %d committed LOOP missing after race: %+v", round, afterLoop)
				}
				if afterLoop.Shared && !afterLoop.AutoSelectSandbox && afterLoop.SandboxProfileID == sbID && !afterSB.Shared {
					t.Fatalf("round %d invariant violated: shared LOOP references private sandbox (share=%d unshare=%d)", round, shareCode, unshareCode)
				}
			}
		})
	}
}
