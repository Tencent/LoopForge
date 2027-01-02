package engine

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"agentflow/internal/domain"
)

func TestRepeatedHumanFeedbackKeepsRecentContextAndIndividualArtifacts(t *testing.T) {
	r := domain.Run{ID: "repeat"}
	var notes []string
	for i := range 10 {
		note := strconv.Itoa(i) + strings.Repeat("请复核", 880)
		notes = append(notes, note)
		recordHumanContext(&r, "review", "", note)
	}
	if len(r.HumanContext) > 65535 || !utf8.ValidString(r.HumanContext) || !strings.HasSuffix(r.HumanContext, strings.Join(notes[2:], "\n\n---\n")) {
		t.Fatalf("invalid accumulated feedback (%d bytes)", len(r.HumanContext))
	}
	if len(r.Artifacts) != len(notes) {
		t.Fatalf("got %d artifacts", len(r.Artifacts))
	}
	for i, artifact := range r.Artifacts {
		if !strings.Contains(artifact.Content, notes[i]) {
			t.Errorf("lost original note %d", i)
		}
	}
}

func TestHumanFeedbackRespectsUTF8ByteLimits(t *testing.T) {
	gate := strings.Repeat("a", 299)
	if got := clipHumanGateDetail("  " + gate + "界还有更多  "); got != gate+"…" {
		t.Errorf("unexpected gate detail %q", got)
	}
	detail := strings.Repeat("交", 3000)
	r := domain.Run{}
	note := recordHumanContext(&r, "review", "需要补充", detail)
	if len(r.HumanContext) > maxHumanContextBytes || !utf8.ValidString(note) || !strings.HasSuffix(note, r.HumanContext) || !utf8.ValidString(r.Artifacts[0].Content) {
		t.Errorf("feedback, stored context and artifact must end at the same rune")
	}
	if got := boundedLogBody(strings.Repeat("错", 22000)); !utf8.ValidString(got) || !strings.HasSuffix(got, "[log truncated]") {
		t.Error("log splits a character")
	}
}
