package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func encodeOpenCodeDocument(t *testing.T, document map[string]any) []byte {
	t.Helper()
	data, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decodeOpenCodeDocument(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	return document
}

// The MCP document we write for 1.x must become the V2 shape before a 2.x
// binary reads it, and converting twice must not change it again.
func TestOpenCodeV2FileDocumentConvertsPermissionsAndServers(t *testing.T) {
	v1 := map[string]any{
		"$schema": "https://opencode.ai/config.json",
		"mcp": map[string]any{
			"agentflow_session": map[string]any{"type": "remote", "url": "http://127.0.0.1/mcp", "enabled": true, "timeout": 600000},
		},
		"permission": map[string]any{"edit": "allow", "bash": "allow", "webfetch": "allow", "external_directory": "allow", "doom_loop": "allow"},
		"autoupdate": false,
		"share":      "disabled",
	}
	converted, ok := openCodeV2FileDocument(encodeOpenCodeDocument(t, v1))
	if !ok {
		t.Fatal("document reported unchanged")
	}
	document := decodeOpenCodeDocument(t, converted)
	if _, exists := document["permission"]; exists {
		t.Fatal("permission survived")
	}
	if _, exists := document["autoupdate"]; exists {
		t.Fatal("autoupdate survived")
	}
	if document["update"] != "disable" {
		t.Fatalf("update %v", document["update"])
	}
	servers, _ := document["mcp"].(map[string]any)
	entries, _ := servers["servers"].(map[string]any)
	server, _ := entries["agentflow_session"].(map[string]any)
	if server == nil || server["disabled"] != false {
		t.Fatalf("mcp server %v", entries)
	}
	timeout, _ := server["timeout"].(map[string]any)
	if timeout["catalog"] == nil || timeout["execution"] == nil {
		t.Fatalf("timeout %v", server["timeout"])
	}
	rules, _ := document["permissions"].([]any)
	seen := map[string]string{}
	for _, raw := range rules {
		rule, _ := raw.(map[string]any)
		action, _ := rule["action"].(string)
		effect, _ := rule["effect"].(string)
		seen[action] = effect
	}
	if seen["shell"] != "allow" || seen["edit"] != "allow" || seen["subagent"] != "" {
		t.Fatalf("rules %v", seen)
	}
	if _, ok := openCodeV2FileDocument(converted); ok {
		t.Fatal("conversion is not idempotent")
	}
}

func TestOpenCodeV2FileDocumentKeepsReadOnlyDeny(t *testing.T) {
	v1 := map[string]any{
		"mcp":        map[string]any{},
		"permission": map[string]any{"edit": "deny", "bash": "deny", "webfetch": "deny", "websearch": "deny", "external_directory": "deny", "task": "deny"},
	}
	converted, ok := openCodeV2FileDocument(encodeOpenCodeDocument(t, v1))
	if !ok {
		t.Fatal("document reported unchanged")
	}
	document := decodeOpenCodeDocument(t, converted)
	for _, raw := range document["permissions"].([]any) {
		rule := raw.(map[string]any)
		if rule["effect"] != "deny" {
			t.Fatalf("read-only rule widened: %v", rule)
		}
	}
}

func TestOpenCodeV2FileDocumentMapsWriteAndPatch(t *testing.T) {
	v1 := map[string]any{"permission": map[string]any{"write": "deny", "patch": "deny"}}
	converted, ok := openCodeV2FileDocument(encodeOpenCodeDocument(t, v1))
	if !ok {
		t.Fatal("document reported unchanged")
	}
	rules, _ := decodeOpenCodeDocument(t, converted)["permissions"].([]any)
	if len(rules) != 2 {
		t.Fatalf("rules %v", rules)
	}
	for _, raw := range rules {
		rule, _ := raw.(map[string]any)
		if rule["action"] != "edit" || rule["effect"] != "deny" {
			t.Fatalf("rule %v", rule)
		}
	}
}

// The inline credential document carries the provider and model capability
// fields; V2 reads neither `provider` nor `attachment`.
func TestOpenCodeV2ProviderDocumentConvertsProviderAndCapabilities(t *testing.T) {
	v1 := map[string]any{
		"provider": map[string]any{"agentflow": map[string]any{
			"npm":  "@ai-sdk/openai-compatible",
			"name": "AgentFlow",
			"options": map[string]any{
				"baseURL": "https://gw.example/v1",
				"apiKey":  "{env:AGENTFLOW_CLI_API_KEY}",
			},
			"models": map[string]any{"m": map[string]any{
				"name":       "m",
				"attachment": true,
				"modalities": map[string]any{"input": []any{"text", "image"}, "output": []any{"text"}},
			}},
		}},
		"model":      "agentflow/m",
		"autoupdate": false,
		"share":      "disabled",
	}
	converted, ok := openCodeV2ProviderDocument(encodeOpenCodeDocument(t, v1))
	if !ok {
		t.Fatal("document reported unchanged")
	}
	document := decodeOpenCodeDocument(t, converted)
	if _, exists := document["provider"]; exists {
		t.Fatal("provider survived")
	}
	if document["update"] != "disable" {
		t.Fatalf("update %v", document["update"])
	}
	providers, _ := document["providers"].(map[string]any)
	provider, _ := providers["agentflow"].(map[string]any)
	if provider["package"] != "aisdk:@ai-sdk/openai-compatible" {
		t.Fatalf("package %v", provider["package"])
	}
	settings, _ := provider["settings"].(map[string]any)
	if settings["baseURL"] != "https://gw.example/v1" {
		t.Fatalf("settings %v", settings)
	}
	options, _ := provider["options"].(map[string]any)
	if options != nil {
		t.Fatalf("options should be gone, got %v", options)
	}
	env, _ := provider["env"].([]any)
	if len(env) != 1 || env[0] != "AGENTFLOW_CLI_API_KEY" {
		t.Fatalf("env %v", provider["env"])
	}
	models, _ := provider["models"].(map[string]any)
	model, _ := models["m"].(map[string]any)
	if _, exists := model["attachment"]; exists {
		t.Fatal("attachment survived")
	}
	capabilities, _ := model["capabilities"].(map[string]any)
	input, _ := capabilities["input"].([]any)
	if len(input) != 2 || input[1] != "image" {
		t.Fatalf("capabilities %v", capabilities)
	}
}

// prepareOpenCodeCommand applies both documents when the binary is 2.x and
// leaves a 1.x run untouched.
func TestPrepareOpenCodeCommandConvertsDocumentsForV2(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".config", "opencode", "opencode.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	v1File := encodeOpenCodeDocument(t, map[string]any{
		"mcp":        map[string]any{"s": map[string]any{"type": "remote", "url": "http://127.0.0.1/mcp", "enabled": true}},
		"permission": map[string]any{"bash": "allow"},
		"autoupdate": false,
	})
	if err := os.WriteFile(path, v1File, 0o600); err != nil {
		t.Fatal(err)
	}
	v1Inline := string(encodeOpenCodeDocument(t, map[string]any{
		"provider": map[string]any{"agentflow": map[string]any{"npm": "@ai-sdk/openai-compatible"}},
		"model":    "agentflow/m",
	}))
	command := CommandSpec{
		Provider:    AgentCLIOpenCode,
		Argv:        []string{"opencode", "run", "--format", "json", "--thinking", "-m", "agentflow/m", "--variant", "high", "hello"},
		AgentCLI:    AgentCLIOptions{Model: "m", Effort: "high"},
		environment: map[string]string{"HOME": home, openCodeConfigContentEnv: v1Inline},
	}
	got, err := prepareOpenCodeCommand(command, "", func() string { return "2.4.4" })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(got.Argv, " "), "--variant") {
		t.Fatalf("variant flag survived: %v", got.Argv)
	}
	if !strings.Contains(strings.Join(got.Argv, " "), "agentflow/m#high") {
		t.Fatalf("variant not folded into the model: %v", got.Argv)
	}
	fileDocument := decodeOpenCodeDocument(t, mustReadFile(t, path))
	if _, exists := fileDocument["permission"]; exists {
		t.Fatal("1.x permission survived on disk")
	}
	inlineDocument := decodeOpenCodeDocument(t, []byte(got.environment[openCodeConfigContentEnv]))
	if _, exists := inlineDocument["provider"]; exists {
		t.Fatal("1.x provider survived in env")
	}
}

func TestPrepareOpenCodeCommandLeavesV1Alone(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".config", "opencode", "opencode.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	v1File := encodeOpenCodeDocument(t, map[string]any{"permission": map[string]any{"bash": "allow"}})
	if err := os.WriteFile(path, v1File, 0o600); err != nil {
		t.Fatal(err)
	}
	command := CommandSpec{
		Provider:    AgentCLIOpenCode,
		Argv:        []string{"opencode", "run", "--format", "json", "--thinking", "-m", "agentflow/m", "--variant", "high", "hello"},
		AgentCLI:    AgentCLIOptions{Model: "m", Effort: "high"},
		environment: map[string]string{"HOME": home},
	}
	got, err := prepareOpenCodeCommand(command, "", func() string { return "1.19.6" })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(got.Argv, " "), "--variant high") {
		t.Fatalf("1.x argv changed: %v", got.Argv)
	}
	document := decodeOpenCodeDocument(t, mustReadFile(t, path))
	if _, exists := document["permissions"]; exists {
		t.Fatal("1.x document rewritten")
	}
}

// An unreadable version leaves the approval hook shape unknown. 2.x ignores
// the V1 export, so the run has to stop instead of executing tools unapproved.
func TestPrepareOpenCodeCommandStopsApprovalWhenVersionUnknown(t *testing.T) {
	command := CommandSpec{
		Provider:    AgentCLIOpenCode,
		Argv:        []string{"opencode", "run", "--format", "json", "--thinking", "-m", "agentflow/m", "hello"},
		environment: map[string]string{openCodeApprovalVersionEnv: "1"},
	}
	if _, err := prepareOpenCodeCommand(command, "", func() string { return "" }); err == nil {
		t.Fatal("unknown version ran with an approval hook")
	}
	withoutApproval := command
	withoutApproval.environment = map[string]string{}
	if _, err := prepareOpenCodeCommand(withoutApproval, "", func() string { return "" }); err != nil {
		t.Fatalf("plain run blocked: %v", err)
	}
}

// A deployment can pin the generation. The override has to win over the probe
// in both directions, otherwise a broken probe still blocks the run.
func TestPrepareOpenCodeCommandHonorsVersionOverride(t *testing.T) {
	home := t.TempDir()
	command := CommandSpec{
		Provider:    AgentCLIOpenCode,
		Argv:        []string{"opencode", "run", "--format", "json", "--thinking", "-m", "agentflow/m", "--variant", "high", "hello"},
		AgentCLI:    AgentCLIOptions{Model: "m", Effort: "high"},
		environment: map[string]string{"HOME": home, openCodeApprovalVersionEnv: "1"},
	}

	t.Setenv(openCodeVersionOverrideEnv, "2")
	got, err := prepareOpenCodeCommand(command, "", func() string { return "" })
	if err != nil {
		t.Fatalf("override did not replace a failed probe: %v", err)
	}
	if joined := strings.Join(got.Argv, " "); strings.Contains(joined, "--variant") || !strings.Contains(joined, "agentflow/m#high") {
		t.Fatalf("override 2 did not rewrite argv: %v", got.Argv)
	}

	t.Setenv(openCodeVersionOverrideEnv, "1")
	kept, err := prepareOpenCodeCommand(command, "", func() string { return "2.4.4" })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(kept.Argv, " "), "--variant high") {
		t.Fatalf("override 1 did not keep the V1 argv: %v", kept.Argv)
	}

	t.Setenv(openCodeVersionOverrideEnv, "3")
	if _, err := prepareOpenCodeCommand(command, "", func() string { return "2.4.4" }); err == nil {
		t.Fatal("invalid override accepted")
	}
}

// Docker rewrites HOME to the container path while the file itself stays on
// the host below the workspace, so the conversion has to read the host home it
// was handed instead of HOME.
func TestPrepareOpenCodeCommandConvertsHostConfigForDocker(t *testing.T) {
	hostHome := t.TempDir()
	path := filepath.Join(hostHome, ".config", "opencode", "opencode.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	v1File := encodeOpenCodeDocument(t, map[string]any{
		"permission": map[string]any{"bash": "deny", "webfetch": "deny"},
		"mcp":        map[string]any{"s": map[string]any{"type": "remote", "url": "http://127.0.0.1/mcp", "enabled": true}},
	})
	if err := os.WriteFile(path, v1File, 0o600); err != nil {
		t.Fatal(err)
	}
	containerHome := "/workspace/.agentflow/private-home/opencode-agent"
	command := CommandSpec{
		Provider:    AgentCLIOpenCode,
		Argv:        []string{"opencode", "run", "--format", "json", "--thinking", "-m", "agentflow/m", "hello"},
		AgentCLI:    AgentCLIOptions{Model: "m"},
		environment: map[string]string{"HOME": containerHome},
	}
	got, err := prepareOpenCodeCommand(command, hostHome, func() string { return "2.4.4" })
	if err != nil {
		t.Fatal(err)
	}
	document := decodeOpenCodeDocument(t, mustReadFile(t, path))
	if _, exists := document["permission"]; exists {
		t.Fatal("1.x permission survived in the host document")
	}
	servers, _ := document["mcp"].(map[string]any)
	if _, ok := servers["servers"]; !ok {
		t.Fatalf("mcp document not converted: %v", document["mcp"])
	}
	for _, raw := range document["permissions"].([]any) {
		if raw.(map[string]any)["effect"] != "deny" {
			t.Fatalf("deny widened: %v", raw)
		}
	}
	if got.environment["HOME"] != containerHome {
		t.Fatalf("HOME rewritten to %q", got.environment["HOME"])
	}
}

// A document that exists but cannot be read stops the run: 2.x would fall back
// to allowing everything instead of honouring the deny rules.
func TestPrepareOpenCodeCommandStopsWhenConfigUnreadable(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".config", "opencode", "opencode.json")
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	command := CommandSpec{
		Provider:    AgentCLIOpenCode,
		Argv:        []string{"opencode", "run", "--format", "json", "--thinking", "-m", "agentflow/m", "hello"},
		AgentCLI:    AgentCLIOptions{Model: "m"},
		environment: map[string]string{"HOME": home},
	}
	if _, err := prepareOpenCodeCommand(command, "", func() string { return "2.4.4" }); err == nil {
		t.Fatal("unreadable configuration started a 2.x run")
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
