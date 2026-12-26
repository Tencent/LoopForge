package runtime

import (
	"agentflow/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteSkillTreeKeepsReportedChineseSkillIDsDistinct(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "skills")
	ids := []string{"mk-prd生成需求文档", "mk-生成测试用例", "mk-执行测试用例"}
	var skills []domain.SkillDefinition
	for _, id := range ids {
		skills = append(skills, domain.SkillDefinition{ID: id, Content: "# " + id})
	}
	names, err := WriteSkillTree(dir, skills, nil)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(ids) {
		t.Fatalf("three selected skills produced %d directories: %v", len(entries), names)
	}
	for _, id := range ids {
		body, err := os.ReadFile(filepath.Join(dir, SkillName(id), "SKILL.md"))
		if err != nil {
			t.Fatalf("%s missing: %v", id, err)
		}
		name, _ := parseSkillFrontmatter(body)
		if name != SkillName(id) || !strings.Contains(string(body), "# "+id) {
			t.Fatalf("%s has inconsistent name or content: %s", id, body)
		}
	}
}

func TestSkillNameKeepsUnicodeIDsStableAndASCIICompatible(t *testing.T) {
	if name := SkillName("Gen_Tests"); name != "gentests" {
		t.Fatalf("ASCII skill name changed: %s", name)
	}
	seen := map[string]bool{}
	for _, id := range []string{"生成测试", "执行测试", strings.Repeat("a", 48) + "生成", strings.Repeat("a", 48) + "执行"} {
		name := SkillName(id)
		if name == "" || len(name) > 48 || name != SkillName(id) || seen[name] {
			t.Fatalf("invalid or duplicate skill name for %q: %q", id, name)
		}
		seen[name] = true
	}
}
