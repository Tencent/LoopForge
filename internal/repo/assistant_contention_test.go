package repo

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// A competing request supplies an entire transcript. It should be rejected
// before encoding or writing that transcript while another generation runs.
func BenchmarkAssistantBusyAdmission(b *testing.B) {
	for _, mode := range []string{"dual", "rows"} {
		b.Run(mode, func(b *testing.B) {
			b.Setenv("AGENTFLOW_ASSISTANT_STORAGE", mode)
			s, item := assistantMessageFixture(b, 1000, 4096)
			g := domain.AssistantGeneration{ID: item.ID + "-g", SessionID: item.ID, UserID: item.UserID, Status: "running"}
			if err := s.BeginAssistantGeneration(g); err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { g.Status = "completed"; _ = s.CheckpointAssistantGeneration(g) })
			item.Messages = append(item.Messages, domain.AssistantMessage{Role: "user", Content: "busy"})
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := s.BeginAssistantGeneration(g, item); err == nil || !strings.Contains(err.Error(), "正在生成") {
					b.Fatalf("unexpected admission: %v", err)
				}
			}
		})
	}
}

// Explicitly opt in with a duration and a disposable MySQL database. Exercise
// real InnoDB transactions and verify the persisted sequence after the load.
func TestAssistantTranscriptMySQLSoak(t *testing.T) {
	duration, err := time.ParseDuration(os.Getenv("LOOPFORGE_TEST_TRANSCRIPT_LOAD"))
	if os.Getenv("AGENTFLOW_QUERY_TEST_MYSQL_DSN") == "" || err != nil || duration < time.Second {
		t.Skip("requires isolated MySQL and LOOPFORGE_TEST_TRANSCRIPT_LOAD duration")
	}
	t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", "rows")
	s, item := assistantMessageFixture(t, 1000, 2048)
	db, err := s.DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(6)
	db.SetMaxIdleConns(6)
	start := time.Now()
	deadline := start.Add(duration)
	var wg sync.WaitGroup
	worker := func(name string, pause time.Duration, fn func(int) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var elapsed []time.Duration
			for i := 0; time.Now().Before(deadline); i++ {
				began := time.Now()
				if err := fn(i); err != nil {
					t.Errorf("%s iteration %d: %v", name, i, err)
					return
				}
				elapsed = append(elapsed, time.Since(began))
				time.Sleep(pause)
			}
			slices.Sort(elapsed)
			n := len(elapsed)
			if n == 0 {
				t.Errorf("%s made no progress", name)
				return
			}
			t.Logf("%s n=%d p50=%v p95=%v p99=%v max=%v", name, n, elapsed[n/2], elapsed[n*95/100], elapsed[n*99/100], elapsed[n-1])
		}()
	}
	const initial = 1000
	writer := item
	writer.Messages = slices.Clone(item.Messages)
	worker("turn", 15*time.Millisecond, func(n int) error {
		g := domain.AssistantGeneration{ID: fmt.Sprintf("%s-g-%d", item.ID, n), SessionID: item.ID, UserID: item.UserID, Status: "running"}
		writer.Messages = append(writer.Messages, domain.AssistantMessage{Role: "user", Content: fmt.Sprintf("q-%d", n)})
		if err := s.BeginAssistantGeneration(g, writer); err != nil {
			return err
		}
		// A duplicate send must never commit while the real writer is busy.
		if err := s.BeginAssistantGeneration(g, writer); err == nil || !strings.Contains(err.Error(), "正在生成") {
			return fmt.Errorf("duplicate admission: %v", err)
		}
		reply := domain.AssistantMessage{Role: "assistant", Content: fmt.Sprintf("a-%d", n)}
		writer.Messages = append(writer.Messages, reply)
		if n%10 == 0 {
			if ok, err := s.AppendUnfinishedAssistantReply(item.UserID, item.ID, g.ID, len(writer.Messages)-1, reply); !ok || err != nil {
				return fmt.Errorf("partial reply: %v %v", ok, err)
			}
		} else if err := s.PutAssistantGenerationReply(item.UserID, g.ID, writer); err != nil {
			return err
		}
		g.Status = "completed"
		return s.CheckpointAssistantGeneration(g)
	})
	for i := 0; i < 3; i++ {
		last := initial
		worker(fmt.Sprintf("tail-%d", i), 16*time.Millisecond, func(int) error {
			page, total, ok := s.AssistantSessionRecent(item.UserID, item.ID, 30)
			if !ok || total < last || len(page.Messages) != 30 {
				return fmt.Errorf("torn read %d -> %d", last, total)
			}
			last = total
			for j, m := range page.Messages {
				pos := total - 30 + j
				if pos >= initial && m.Content != fmt.Sprintf("%s-%d", []string{"q", "a"}[pos%2], (pos-initial)/2) {
					return fmt.Errorf("mismatch at %d", pos)
				}
			}
			return nil
		})
	}
	worker("metadata", 23*time.Millisecond, func(i int) error {
		return s.SetAssistantSessionTitle(item.UserID, item.ID, item.ProjectID, fmt.Sprintf("load-%d", i))
	})
	worker("list", 25*time.Millisecond, func(i int) error {
		list := s.ListAssistantSessions(item.UserID)
		if len(list) != 1 || list[0].ID != item.ID || len(list[0].Messages) != 0 {
			return fmt.Errorf("bad summary")
		}
		if _, _, ok := s.AssistantSessionRecent(item.UserID+1, item.ID, 30); ok {
			return fmt.Errorf("unauthorized read")
		}
		return nil
	})
	wg.Wait()
	got, ok := s.AssistantSession(item.UserID, item.ID)
	if !ok || len(got.Messages) != len(writer.Messages) || !strings.HasPrefix(got.Title, "load-") {
		t.Fatalf("stored %d want %d", len(got.Messages), len(writer.Messages))
	}
	for i, m := range got.Messages {
		if m.Content != writer.Messages[i].Content || m.Role != writer.Messages[i].Role {
			t.Fatalf("unexpected row %d", i)
		}
	}
	t.Logf("verified messages=%d wall=%v poolWait=%v", len(got.Messages), time.Since(start), db.Stats().WaitDuration)
}

func TestAssistantTranscriptAdmissionConflict(t *testing.T) {
	for _, mode := range []string{"rows", "dual"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", mode)
			s, item := assistantMessageFixture(t, 10, 512)
			g := domain.AssistantGeneration{ID: item.ID + "-g", SessionID: item.ID, UserID: item.UserID, Status: "running"}
			stale := item
			stale.IssueID = "different"
			if err := s.BeginAssistantGeneration(g, stale); err == nil || !strings.Contains(err.Error(), "关联需求") {
				t.Fatalf("stale issue: %v", err)
			}
			if err := s.BeginAssistantGeneration(g, item); err != nil {
				t.Fatal(err)
			}
			defer func() { g.Status = "completed"; _ = s.CheckpointAssistantGeneration(g) }()
			var bytesRead int
			cb := s.DB.Callback().Query()
			if err := cb.After("gorm:query").Register("test:measure_busy_admission", func(tx *gorm.DB) {
				switch row := tx.Statement.Dest.(type) {
				case *assistantSessionRow:
					bytesRead += len(row.Payload)
				case *assistantGenerationRow:
					bytesRead += len(row.Payload)
				}
			}); err != nil {
				t.Fatal(err)
			}
			defer cb.Remove("test:measure_busy_admission")
			if err := s.BeginAssistantGeneration(g, stale); err == nil || !strings.Contains(err.Error(), "正在生成") || bytesRead != 0 {
				t.Fatalf("duplicate send: %v, read %d payload bytes", err, bytesRead)
			}
		})
	}
}

func TestAssistantTranscriptRejectAmbiguousRows(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", "rows")
	s, item := assistantMessageFixture(t, 3, 64)
	var row assistantSessionRow
	if err := s.DB.Where("id = ?", item.ID).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	set := func(body []byte) {
		if err := s.DB.Model(&assistantSessionRow{}).Where("id = ?", item.ID).UpdateColumn("payload", body).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, patch := range []map[string]any{
		{"_messageRowsV2": nil}, {"_messageRowsV2": 0}, {"_messageRowsV2": 1},
		{"_messageRowsV1": 3}, {"messages": []domain.AssistantMessage{}},
	} {
		var meta map[string]any
		if err := json.Unmarshal(row.Payload, &meta); err != nil {
			t.Fatal(err)
		}
		for k, v := range patch {
			meta[k] = v
		}
		set(mustJSON(meta))
		if _, ok := s.AssistantSession(item.UserID, item.ID); ok {
			t.Fatalf("full read ignored %v", patch)
		}
		if _, _, ok := s.AssistantSessionRecent(item.UserID, item.ID, 1); ok {
			t.Fatalf("tail read ignored %v", patch)
		}
		if err := s.PutAssistantSession(item.UserID, item); err == nil {
			t.Fatalf("write ignored %v", patch)
		}
	}
	set(row.Payload)
	if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ? AND position = 2", item.ID).UpdateColumn("payload", []byte("{}")).Error; err != nil {
		t.Fatal(err)
	}
	item.Messages = item.Messages[:2]
	if err := s.PutAssistantSession(item.UserID, item); err == nil {
		t.Fatal("truncation erased a corrupt row")
	}
}

// SQL-migrated messages retain their normalized encoding. Mismatches can
// span multiple noncontiguous batches mixed with native Go JSON.
func TestAssistantTranscriptMigratedPrefixBatches(t *testing.T) {
	t.Setenv("AGENTFLOW_ASSISTANT_STORAGE", "rows")
	s, item := assistantMessageFixture(t, 211, 128)
	for i := 0; i < len(item.Messages); i += 2 {
		body, err := json.MarshalIndent(item.Messages[i], "", " ")
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256(body)
		if err := s.DB.Model(&assistantMessageRow{}).Where("session_id = ? AND position = ?", item.ID, i).
			UpdateColumns(map[string]any{"payload": body, "digest": digest[:]}).Error; err != nil {
			t.Fatal(err)
		}
	}
	g := domain.AssistantGeneration{ID: item.ID + "-g", SessionID: item.ID, UserID: item.UserID, Status: "running"}
	stale := item
	stale.Messages = slices.Clone(item.Messages)
	stale.Messages[len(item.Messages)-1].Content = "stale"
	if err := s.BeginAssistantGeneration(g, stale); err == nil {
		t.Fatal("mismatched final batch admitted")
	}
	item.Messages = append(item.Messages, domain.AssistantMessage{Role: "user", Content: "question"})
	if err := s.BeginAssistantGeneration(g, item); err != nil {
		t.Fatal(err)
	}
	g.Status = "completed"
	if err := s.CheckpointAssistantGeneration(g); err != nil {
		t.Fatal(err)
	}
}
