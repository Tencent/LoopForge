package repo

import (
	"strings"
	"testing"

	"agentflow/internal/domain"
)

// Blank, whitespace-only and control-character names used to reach the text
// columns unchanged, so the catalog listed an unnamed asset and a NUL byte
// ended up in the payload. Every write path must reject them, and a padded
// name must be stored trimmed.
func TestCatalogNameRejectsBlankAndControlCharacters(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	for _, name := range []string{
		"", "   ", "\t\n ", "a\x00b", "a\u0007b",
		// Invisible-only names: NBSP alone, a zero-width space, a mix of
		// zero-width/format characters, bidi marks, and a word joiner.
		"\u00a0", "\u200b", " \u200b\u200c\ufeff ", "\u200e\u200f", "\u2060",
	} {
		if err := s.PutRule(domain.RuleDefinition{ID: "bad-rule", Name: name, ProjectID: "p1"}); err == nil {
			t.Fatalf("PutRule accepted name %q", name)
		}
		if err := s.PutSkill(domain.SkillDefinition{ID: "bad-skill", Name: name, ProjectID: "p1"}); err == nil {
			t.Fatalf("PutSkill accepted name %q", name)
		}
		if err := s.PutAgent(domain.AgentDefinition{ID: "bad-agent", Name: name, ProjectID: "p1"}); err == nil {
			t.Fatalf("PutAgent accepted name %q", name)
		}
	}
	if _, ok := s.Rule("bad-rule"); ok {
		t.Fatal("a rejected rule was stored")
	}
	if _, ok := s.Skill("bad-skill"); ok {
		t.Fatal("a rejected skill was stored")
	}
	if _, ok := s.Agent("bad-agent"); ok {
		t.Fatal("a rejected agent was stored")
	}

	if err := s.PutRule(domain.RuleDefinition{ID: "padded-rule", Name: "  审查规则  ", ProjectID: "p1"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Rule("padded-rule"); got.Name != "审查规则" {
		t.Fatalf("rule name = %q, want it trimmed", got.Name)
	}
	if err := s.PutSkill(domain.SkillDefinition{ID: "padded-skill", Name: "\n 数据分析 \t", ProjectID: "p1"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Skill("padded-skill"); got.Name != "数据分析" {
		t.Fatalf("skill name = %q, want it trimmed", got.Name)
	}
	if err := s.PutAgent(domain.AgentDefinition{ID: "padded-agent", Name: "  开发工程师 ", ProjectID: "p1"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Agent("padded-agent"); got.Name != "开发工程师" {
		t.Fatalf("agent name = %q, want it trimmed", got.Name)
	}

	// The content-bearing create and the SkillHub snapshot install paths are
	// separate writers and must reject the same names.
	for _, name := range []string{"   ", "\u200b", "a\x00b"} {
		if err := s.CreateSkill(domain.SkillDefinition{ID: "bad-create", Name: name, ProjectID: "p1"}); err == nil {
			t.Fatalf("CreateSkill accepted name %q", name)
		}
		if err := s.CreateSkill(domain.SkillDefinition{ID: "bad-create-body", Name: name, Content: "# body", ProjectID: "p1"}); err == nil {
			t.Fatalf("CreateSkill with content accepted name %q", name)
		}
		if err := s.PutSkillSnapshot(domain.SkillDefinition{ID: "bad-snapshot", Name: name, ProjectID: "p1"}, []SkillFileInput{{Path: "SKILL.md", Content: []byte("x")}}, true); err == nil {
			t.Fatalf("PutSkillSnapshot accepted name %q", name)
		}
	}
	if _, ok := s.Skill("bad-create"); ok {
		t.Fatal("a rejected skill was stored")
	}
	if _, ok := s.Skill("bad-snapshot"); ok {
		t.Fatal("a rejected snapshot skill was stored")
	}

	// A real emoji sequence contains ZWJ and must not be mistaken for an
	// invisible name.
	emoji := "👨‍👩‍👧"
	if err := s.PutRule(domain.RuleDefinition{ID: "emoji-rule", Name: emoji, ProjectID: "p1"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Rule("emoji-rule"); got.Name != emoji {
		t.Fatalf("rule name = %q, want %q", got.Name, emoji)
	}

	// A name that is only whitespace around an interior control character is
	// still rejected after trimming.
	if err := s.PutSkill(domain.SkillDefinition{ID: "nul-skill", Name: " \x00 ", ProjectID: "p1"}); err == nil ||
		!strings.Contains(err.Error(), "control characters") {
		t.Fatalf("PutSkill error = %v, want a control-character rejection", err)
	}
}
