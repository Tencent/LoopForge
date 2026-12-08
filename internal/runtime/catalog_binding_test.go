package runtime

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"agentflow/internal/domain"
)

func catalogBindingSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// A stored skill snapshot's file references are provenance, not optional
// hints. Never silently materialize a different or partial pinned snapshot.
func TestCatalogBindingRejectsCorruptSkillSnapshot(t *testing.T) {
	body := []byte("---\nname: pinned-skill\ndescription: example\n---\n# reviewed body\n")
	script := []byte("echo reviewed\n")
	skill := domain.SkillDefinition{
		ID: "pinned-skill", Name: "Pinned", Content: "# legacy fallback",
		FileRefs: []domain.SkillFileRef{
			{Path: "SKILL.md", Size: int64(len(body)), SHA256: catalogBindingSHA(body)},
			{Path: "scripts/check.sh", Size: int64(len(script)), SHA256: catalogBindingSHA(script), Mode: 0o755},
		},
	}
	tests := []struct {
		name      string
		files     map[string][]byte
		wantError string
	}{
		{"valid", map[string][]byte{"SKILL.md": body, "scripts/check.sh": script}, ""},
		{"missing body", map[string][]byte{"scripts/check.sh": script}, "SKILL.md"},
		{"missing script", map[string][]byte{"SKILL.md": body}, "scripts/check.sh"},
		{"same size altered body", map[string][]byte{"SKILL.md": bytes.Replace(body, []byte("reviewed"), []byte("modified"), 1), "scripts/check.sh": script}, "SKILL.md"},
		{"altered script", map[string][]byte{"SKILL.md": body, "scripts/check.sh": []byte("echo modified\n")}, "scripts/check.sh"},
		{"truncated body", map[string][]byte{"SKILL.md": body[:len(body)-1], "scripts/check.sh": script}, "SKILL.md"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "skills")
			names, err := WriteSkillTree(root, []domain.SkillDefinition{skill}, map[string]map[string][]byte{skill.ID: tc.files})
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("wanted snapshot error naming %s, got %v", tc.wantError, err)
				}
				if _, err := os.Stat(filepath.Join(root, skill.ID, "SKILL.md")); !os.IsNotExist(err) {
					t.Fatalf("invalid snapshot was made available: %v", err)
				}
				return
			}
			if err != nil || len(names) != 1 || names[0] != skill.ID {
				t.Fatalf("valid snapshot rejected: %v %v", names, err)
			}
			got, err := os.ReadFile(filepath.Join(root, skill.ID, "SKILL.md"))
			if err != nil || !bytes.Equal(got, body) {
				t.Fatalf("valid pinned body changed: %v", err)
			}
		})
	}
}

// The helper must reject unbound servers, bad argument encoding and missing
// credentials before sending any network request. This is a local contract
// test, not live evidence of an approved catalog MCP server.
func TestCatalogBindingRejectsUnauthorizedOrMalformedMCPCall(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	cfg := mcpCallConfigFile{Servers: []mcpCallServer{
		{ID: "bound-read", Name: "Bound read", Transport: "http", URL: server.URL, TimeoutSec: 1},
		{ID: "credential-read", Name: "Credential read", Transport: "http", URL: server.URL, AuthType: MCPAuthCredential, CredentialKind: "fixture-token", TimeoutSec: 1},
	}}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "mcp-servers.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(mcpCallConfigEnv, path)

	for _, args := range [][]string{
		{"unbound-server", "read", "{}"},
		{"credential-read", "read", "{}"},
		{"bound-read", "read", "[1]"},
		{"bound-read", "read", "{bad json}"},
		{"bound-read", " ", "{}"},
	} {
		if err := mcpCallInvoke(args); err == nil {
			t.Fatalf("expected rejection for %v", args)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("rejected calls reached MCP transport: %d", calls.Load())
	}
	if err := domain.ValidateMCPServer(domain.MCPServerDefinition{ID: "invalid", Name: "Invalid", Transport: "http", URL: "file:///etc/passwd"}); err == nil {
		t.Fatal("invalid HTTP MCP transport URL accepted")
	}
}

func TestCatalogBindingMaterializesEveryDraftRoleCoreSkill(t *testing.T) {
	const root = "../../catalog/universal-engineering-v1"
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var pack struct {
		Roles []domain.AgentDefinition `json:"roles"`
	}
	if err := json.Unmarshal(read(filepath.Join(root, "role-pack.json")), &pack); err != nil {
		t.Fatal(err)
	}
	var capability struct {
		Skills []domain.SkillDefinition `json:"skills"`
	}
	if err := json.Unmarshal(read(filepath.Join(root, "capability", "manifest.json")), &capability); err != nil {
		t.Fatal(err)
	}
	if len(pack.Roles) != 14 || len(capability.Skills) != 20 {
		t.Fatalf("unexpected pack count: %d roles, %d skills", len(pack.Roles), len(capability.Skills))
	}
	defs := make(map[string]domain.SkillDefinition, len(capability.Skills))
	allFiles := make(map[string]map[string][]byte, len(capability.Skills))
	for _, skill := range capability.Skills {
		body := read(filepath.Join(root, "capability", "skills", skill.ID, "SKILL.md"))
		skill.FileRefs = []domain.SkillFileRef{{Path: "SKILL.md", Size: int64(len(body)), SHA256: catalogBindingSHA(body)}}
		defs[skill.ID] = skill
		allFiles[skill.ID] = map[string][]byte{"SKILL.md": body}
	}
	used := map[string]bool{}
	for _, role := range pack.Roles {
		t.Run(role.ID, func(t *testing.T) {
			workspace := t.TempDir()
			assets := domain.AgentAssetBundle{SkillFiles: map[string]map[string][]byte{}}
			for _, id := range role.Skills {
				skill, ok := defs[id]
				if !ok || assets.SkillFiles[id] != nil {
					t.Fatalf("missing or duplicate core skill reference %q", id)
				}
				assets.Skills = append(assets.Skills, skill)
				assets.SkillFiles[id] = allFiles[id]
				used[id] = true
			}
			if len(assets.Skills) == 0 || len(role.MCPServers) != 0 || role.PlatformMCP || role.KnowledgeBase {
				t.Fatal("draft role must use core skills without unapproved MCP connections")
			}
			compiled, err := materialize(workspace, "catalog-binding", domain.ExecutorDefinition{Kind: "codex"}, role, assets)
			if err != nil {
				t.Fatal(err)
			}
			if !compiled.HasSkills || compiled.HasMCP {
				t.Fatal("unexpected runtime skill/MCP binding flags")
			}
			systemPath := filepath.Join(workspace, ".agentflow", role.ID, "agent-system.md")
			prompt := string(read(systemPath))
			for id := range defs {
				wantsSkill := assets.SkillFiles[id] != nil
				needle := "name: `" + id + "` (id: " + id + ")"
				if strings.Contains(prompt, needle) != wantsSkill {
					t.Fatalf("skill %s presence in role prompt does not match binding", id)
				}
				p := filepath.Join(workspace, ".agentflow", role.ID, "skills", id, "SKILL.md")
				actual, err := os.ReadFile(p)
				if !wantsSkill {
					if !os.IsNotExist(err) {
						t.Fatalf("unbound skill %s is materialized: %v", id, err)
					}
					continue
				}
				if err != nil || !bytes.Equal(actual, allFiles[id]["SKILL.md"]) {
					t.Fatalf("bound core skill %s did not materialize exact authored bytes: %v", id, err)
				}
			}
		})
	}
	if len(used) != len(defs) {
		t.Fatalf("not every core skill is exercised: %d/%d", len(used), len(defs))
	}
}
