package repo

import (
	"errors"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// The requirement composer sets no maxlength, and dispatch freezes the
// requirement into runs.input. A 65,536-character Chinese description is
// 196,608 UTF-8 bytes and used to be rejected by the TEXT column with
// "Data too long for column 'input'".
func TestWriteRunStoresLongChineseInput(t *testing.T) {
	r, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	input := strings.Repeat("这是一段需求说明", 8192) // 65,536 characters = 196,608 UTF-8 bytes, three times TEXT's 65,535-byte cap
	run := domain.Run{ID: "run-long-input", WorkflowID: "wf", Status: "queued", Input: input}
	if err := r.PutRun(run); err != nil {
		t.Fatalf("PutRun with a 65,536-character input (196,608 bytes): %v", err)
	}
	stored, ok := r.Run(run.ID)
	if !ok || stored.Input != input {
		t.Fatalf("stored input differs (ok=%v, bytes=%d)", ok, len(stored.Input))
	}
	// Later writes refresh the header through the upsert path too.
	run.Status = "succeeded"
	if err := r.PutRun(run); err != nil {
		t.Fatalf("update with long input: %v", err)
	}
	if updated, _ := r.Run(run.ID); updated.Status != "succeeded" || updated.Input != input {
		t.Fatalf("update lost the long input (status=%q, bytes=%d)", updated.Status, len(updated.Input))
	}
}

func TestWriteRunRejectsTextAboveTheStoredBound(t *testing.T) {
	r, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	tooLong := strings.Repeat("a", domain.MaxRunTextBytes+1)
	err = r.PutRun(domain.Run{ID: "run-too-long", WorkflowID: "wf", Status: "queued", Input: tooLong})
	if !errors.Is(err, ErrRunTextTooLong) {
		t.Fatalf("want ErrRunTextTooLong, got %v", err)
	}
	if _, ok := r.Run("run-too-long"); ok {
		t.Fatal("an over-long run must not be stored")
	}
	if err := r.PutRun(domain.Run{ID: "run-long-context", WorkflowID: "wf", Status: "queued", HumanContext: tooLong}); !errors.Is(err, ErrRunTextTooLong) {
		t.Fatalf("want ErrRunTextTooLong for human context, got %v", err)
	}
}
