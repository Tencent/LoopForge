package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

const (
	qoderConfigPath      = ".qoder/settings.json"
	qoderMCPPath         = ".qoder/mcp.json"
	qoderDisallowedTools = "AskUserQuestion EnterPlanMode ExitPlanMode"
)

const qoderCleanupScript = `set -f
saved_ifs=$IFS
IFS='
'
for entry in $(env); do
  case "$entry" in
    QODER_*=*|QODERCN_*=*) unset "${entry%%=*}" ;;
  esac
done
IFS=$saved_ifs
set +f
if [ "$AGENTFLOW_QODER_SITE" = cn ]; then
  export QODERCN_PERSONAL_ACCESS_TOKEN="$AGENTFLOW_CLI_API_KEY"
  export QODERCN_CONFIG_DIR="$HOME/.qoder"
else
  export QODER_PERSONAL_ACCESS_TOKEN="$AGENTFLOW_CLI_API_KEY"
  export QODER_CONFIG_DIR="$HOME/.qoder"
fi
unset AGENTFLOW_CLI_API_KEY
unset AGENTFLOW_QODER_SITE
exec "$@"`

func qoderMCPServer(entry map[string]any) map[string]any {
	if url, _ := entry["url"].(string); url != "" {
		server := map[string]any{"type": "http", "url": url}
		for _, key := range []string{"headers", "timeout", "trust", "includeTools", "excludeTools", "disabled", "alwaysAllow"} {
			if nonEmpty(entry[key]) {
				server[key] = entry[key]
			}
		}
		return server
	}
	server := map[string]any{"type": "stdio", "command": entry["command"]}
	for _, key := range []string{"args", "env", "cwd", "timeout", "trust", "includeTools", "excludeTools", "disabled", "alwaysAllow"} {
		if nonEmpty(entry[key]) {
			server[key] = entry[key]
		}
	}
	return server
}

func updateQoderSettings(home AgentCLIHome, update func(map[string]any)) error {
	root, err := openAgentCLIHome(home)
	if err != nil {
		return err
	}
	data, err := root.ReadFile(qoderConfigPath)
	root.Close()
	document := map[string]any{}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(data, &document); err != nil {
			return fmt.Errorf("解析 Qoder 配置失败：%w", err)
		}
	}
	update(document)
	data, err = json.MarshalIndent(document, "", "  ")
	if err != nil {
		return err
	}
	return writeAgentCLIFile(home, qoderConfigPath, data)
}

func qoderSettingsSection(document map[string]any, name string) map[string]any {
	section, _ := document[name].(map[string]any)
	if section == nil {
		section = map[string]any{}
		document[name] = section
	}
	return section
}

func applyQoderCredential(home AgentCLIHome, homeEnv, key, environment string, argv []string) ([]string, map[string]string, error) {
	if environment != "" && environment != "cn" {
		return nil, nil, fmt.Errorf("Qoder 网络环境无效：%s", environment)
	}
	if environment == "cn" && len(argv) > 0 && filepath.Base(argv[0]) != "qodercn" && filepath.Base(argv[0]) != "qoderclicn" {
		argv = append([]string(nil), argv...)
		argv[0] = "qodercn"
	}
	if err := updateQoderSettings(home, func(document map[string]any) {
		qoderSettingsSection(document, "general")["enableAutoUpdate"] = false
		qoderSettingsSection(document, "privacy")["usageStatisticsEnabled"] = false
		qoderSettingsSection(document, "aiCodeStatistics")["enabled"] = false
	}); err != nil {
		return nil, nil, err
	}
	config := strings.TrimRight(filepath.ToSlash(homeEnv), "/") + "/" + qoderMCPPath
	for i, arg := range argv {
		if arg == "--" {
			argv = append(append(append([]string{}, argv[:i]...), "--mcp-config", config, "--strict-mcp-config"), argv[i:]...)
			return append([]string{"sh", "-c", qoderCleanupScript, "qoder"}, argv...), map[string]string{agentCLIKeyEnv: key, "AGENTFLOW_QODER_SITE": environment}, nil
		}
	}
	argv = append(argv, "--mcp-config", config, "--strict-mcp-config")
	return append([]string{"sh", "-c", qoderCleanupScript, "qoder"}, argv...), map[string]string{agentCLIKeyEnv: key, "AGENTFLOW_QODER_SITE": environment}, nil
}

type qoderStream struct{}

func (q *qoderStream) translate(s *ClaudeStream, raw map[string]any) []string {
	switch stringValue(raw["type"]) {
	case "system":
		if stringValue(raw["subtype"]) == "init" {
			return s.Init(stringValue(raw["session_id"]), stringValue(raw["model"]))
		}
	case "assistant":
		message, _ := raw["message"].(map[string]any)
		if text, ok := message["content"].(string); ok {
			return s.Text(text)
		}
		var out []string
		for _, item := range sliceValue(message["content"]) {
			part, _ := item.(map[string]any)
			switch stringValue(part["type"]) {
			case "text":
				out = append(out, s.Text(stringValue(part["text"]))...)
			case "thinking":
				out = append(out, s.Thinking(stringValue(part["thinking"]))...)
			case "tool_use":
				out = append(out, s.ToolUse(stringValue(part["id"]), stringValue(part["name"]), part["input"])...)
			}
		}
		return out
	case "user":
		message, _ := raw["message"].(map[string]any)
		var out []string
		for _, item := range sliceValue(message["content"]) {
			part, _ := item.(map[string]any)
			if stringValue(part["type"]) == "tool_result" {
				failed, _ := part["is_error"].(bool)
				out = append(out, s.ToolResult(stringValue(part["tool_use_id"]), failed, contentText(part["content"]))...)
			}
		}
		return out
	case "result":
		if session := stringValue(raw["session_id"]); session != "" {
			s.SessionID = session
		}
		usage, _ := raw["usage"].(map[string]any)
		s.SetUsage(
			int64Value(usage["input_tokens"]), int64Value(usage["output_tokens"]),
			int64Value(usage["cache_read_input_tokens"]), int64Value(usage["cache_creation_input_tokens"]),
			int64Value(usage["reasoning_tokens"]),
		)
		failed, _ := raw["is_error"].(bool)
		if subtype := stringValue(raw["subtype"]); subtype != "" && subtype != "success" {
			failed = true
		}
		text := stringValue(raw["result"])
		if failed && strings.TrimSpace(text) == "" {
			text = errorText(raw["errors"])
			if text == "" {
				text = errorText(raw["error"])
			}
			if text == "" {
				text = "Qoder CLI 运行失败"
			}
		}
		return s.Result(text, failed)
	}
	return nil
}
