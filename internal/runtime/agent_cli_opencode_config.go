package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const openCodeConfigContentEnv = "OPENCODE_CONFIG_CONTENT"

// OpenCode reads two documents we generate: the inline credential in
// OPENCODE_CONFIG_CONTENT and the MCP document under HOME. Both change shape
// between major versions, so they are converted here, where the version that
// will actually run is already known.
//
// configHome is where the HOME-nested document sits on the host. Inside Docker
// HOME names a container path, so the caller passes the workspace-backed
// private home instead; an empty value falls back to HOME for native runs.
//
// A document that cannot be converted stops the run. 2.x ignores the 1.x
// permission block and falls back to allowing everything, so a half-converted
// file would silently widen what the CLI may do.
func openCodeV2Config(command CommandSpec, configHome string) (CommandSpec, error) {
	if content := command.environment[openCodeConfigContentEnv]; content != "" {
		if upgraded, ok := openCodeV2ProviderDocument([]byte(content)); ok {
			if command.environment == nil {
				command.environment = map[string]string{}
			}
			command.environment[openCodeConfigContentEnv] = string(upgraded)
		}
	}
	if configHome == "" {
		configHome = command.environment["HOME"]
	}
	if configHome == "" {
		return command, nil
	}
	path := filepath.Join(configHome, ".config", "opencode", "opencode.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return command, nil
	}
	if err != nil {
		return command, fmt.Errorf("读取 OpenCode 配置 %s: %w", path, err)
	}
	upgraded, ok := openCodeV2FileDocument(data)
	if !ok {
		return command, nil
	}
	if err := os.WriteFile(path, upgraded, 0o600); err != nil {
		return command, fmt.Errorf("转换 OpenCode 2.x 配置 %s: %w", path, err)
	}
	return command, nil
}

// openCodeV2ActionOrder fixes the emitted rule order. V2 applies the last
// matching rule, so overlapping V1 names (edit, write, patch) must not land in
// a random order.
var openCodeV2ActionOrder = []string{"edit", "write", "patch", "bash", "webfetch", "websearch", "external_directory", "task"}

// openCodeV2Actions maps the V1 per-tool permission names to the V2 action
// names. doom_loop has no V2 counterpart, so a V1 document that names it keeps
// the behaviour V2 would fall back to anyway: no explicit rule.
var openCodeV2Actions = map[string]string{
	"edit":               "edit",
	"write":              "edit",
	"patch":              "edit",
	"bash":               "shell",
	"webfetch":           "webfetch",
	"websearch":          "websearch",
	"external_directory": "external_directory",
	"task":               "subagent",
}

// openCodeV2FileDocument converts one MCP/permission document. It reports
// false when the document is already in the V2 shape, so a rerun does not
// rewrite the file.
func openCodeV2FileDocument(data []byte) ([]byte, bool) {
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, false
	}
	changed := false
	if servers, ok := document["mcp"].(map[string]any); ok {
		if _, already := servers["servers"]; !already {
			converted := make(map[string]any, len(servers))
			for id, raw := range servers {
				entry, _ := raw.(map[string]any)
				if entry == nil {
					continue
				}
				converted[id] = openCodeV2MCPServer(entry)
			}
			document["mcp"] = map[string]any{"servers": converted}
			changed = true
		}
	}
	if permission, ok := document["permission"].(map[string]any); ok {
		rules := make([]any, 0, len(permission))
		for _, action := range openCodeV2ActionOrder {
			effect, ok := permission[action].(string)
			if !ok {
				continue
			}
			name, ok := openCodeV2Actions[action]
			if !ok {
				continue
			}
			rules = append(rules, map[string]any{"action": name, "resource": "*", "effect": effect})
		}
		document["permissions"] = rules
		delete(document, "permission")
		changed = true
	}
	if autoupdate, ok := document["autoupdate"].(bool); ok {
		delete(document, "autoupdate")
		if !autoupdate {
			document["update"] = "disable"
		}
		changed = true
	}
	if !changed {
		return nil, false
	}
	upgraded, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, false
	}
	return upgraded, true
}

func openCodeV2MCPServer(entry map[string]any) map[string]any {
	server := make(map[string]any, len(entry)+1)
	for key, value := range entry {
		server[key] = value
	}
	if enabled, ok := server["enabled"].(bool); ok {
		delete(server, "enabled")
		server["disabled"] = !enabled
	}
	if _, ok := server["timeout"]; ok {
		// V2 splits the single timeout into catalogue and execution budgets.
		server["timeout"] = map[string]any{"catalog": server["timeout"], "execution": server["timeout"]}
	}
	return server
}

// openCodeV2ProviderDocument converts the inline credential document that
// ApplyAgentCLICredential writes.
func openCodeV2ProviderDocument(data []byte) ([]byte, bool) {
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, false
	}
	provider, ok := document["provider"].(map[string]any)
	if !ok {
		return nil, false
	}
	providers := make(map[string]any, len(provider))
	for id, raw := range provider {
		entry, _ := raw.(map[string]any)
		if entry == nil {
			continue
		}
		providers[id] = openCodeV2Provider(entry)
	}
	document["providers"] = providers
	delete(document, "provider")
	if autoupdate, ok := document["autoupdate"].(bool); ok {
		delete(document, "autoupdate")
		if !autoupdate {
			document["update"] = "disable"
		}
	}
	upgraded, err := json.Marshal(document)
	if err != nil {
		return nil, false
	}
	return upgraded, true
}

func openCodeV2Provider(entry map[string]any) map[string]any {
	provider := make(map[string]any, len(entry)+2)
	for key, value := range entry {
		switch key {
		case "npm":
			// V2 loads providers through the AI SDK loader.
			if name, ok := value.(string); ok && name != "" {
				provider["package"] = "aisdk:" + name
			}
		case "options":
			options, _ := value.(map[string]any)
			settings := map[string]any{}
			for name, option := range options {
				switch name {
				case "baseURL":
					settings["baseURL"] = option
				case "apiKey":
					// V2 resolves custom-provider credentials from the environment
					// variables listed in env, not from an apiKey field. Our own
					// document always names the variable, so keep the reference.
					if reference, ok := option.(string); ok {
						if variable, ok := openCodeEnvReference(reference); ok {
							provider["env"] = []string{variable}
							continue
						}
					}
					settings["apiKey"] = option
				default:
					settings[name] = option
				}
			}
			if len(settings) > 0 {
				provider["settings"] = settings
			}
		case "models":
			models, ok := value.(map[string]any)
			if !ok {
				provider[key] = value
				continue
			}
			provider["models"] = openCodeV2Models(models)
		default:
			provider[key] = value
		}
	}
	return provider
}

// openCodeV2Models replaces the V1 attachment/modalities flags, which V2
// ignores, with the capabilities V2 reads.
func openCodeV2Models(models map[string]any) map[string]any {
	converted := make(map[string]any, len(models))
	for id, raw := range models {
		entry, _ := raw.(map[string]any)
		if entry == nil {
			converted[id] = raw
			continue
		}
		model := make(map[string]any, len(entry)+1)
		capabilities := map[string]any{}
		for key, value := range entry {
			switch key {
			case "attachment":
				if on, _ := value.(bool); on {
					capabilities["input"] = []string{"text", "image"}
				}
			case "modalities":
				modalities, _ := value.(map[string]any)
				if input := openCodeStringList(modalities["input"]); len(input) > 0 {
					capabilities["input"] = input
				}
				if output := openCodeStringList(modalities["output"]); len(output) > 0 {
					capabilities["output"] = output
				}
			default:
				model[key] = value
			}
		}
		if len(capabilities) > 0 {
			if _, ok := capabilities["input"]; !ok {
				capabilities["input"] = []string{"text"}
			}
			model["capabilities"] = capabilities
		}
		converted[id] = model
	}
	return converted
}

// openCodeEnvReference unwraps the {env:NAME} placeholder OpenCode accepts in
// both generations. V2 needs the bare name in the provider's env list.
func openCodeEnvReference(value string) (string, bool) {
	const prefix, suffix = "{env:", "}"
	if !strings.HasPrefix(value, prefix) || !strings.HasSuffix(value, suffix) {
		return "", false
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(value, prefix), suffix))
	return name, name != ""
}

func openCodeStringList(value any) []string {
	items, _ := value.([]any)
	list := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && text != "" {
			list = append(list, text)
		}
	}
	return list
}
