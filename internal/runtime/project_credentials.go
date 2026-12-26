package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"agentflow/internal/domain"
)

type projectCredentialEnvKey struct{}

type taskIdentityEnvKey struct{}

// TaskIdentityEnv names the task a command runs for. Every key is set, empty
// where it does not apply, so a profile or inherited value never stands in.
func TaskIdentityEnv(task domain.RunnerTask) map[string]string {
	agent := ""
	if task.Invocation != nil {
		agent = task.Invocation.Agent.ID
	}
	return map[string]string{"AGENTFLOW_RUN_ID": task.RunID, "AGENTFLOW_NODE_ID": task.NodeID,
		"AGENTFLOW_TASK_ID": task.ID, "AGENTFLOW_AGENT_ID": agent}
}

// WithTaskIdentityEnv binds TaskIdentityEnv to every command of one task. A key
// of its own: WithProjectCredentialEnv drops an empty map.
func WithTaskIdentityEnv(ctx context.Context, task domain.RunnerTask) context.Context {
	return context.WithValue(ctx, taskIdentityEnvKey{}, TaskIdentityEnv(task))
}

const dshProjectCredentialKeysEnv = "AGENTFLOW_PROJECT_CREDENTIAL_ENV_KEYS"

// WithProjectCredentialEnv scopes sensitive variables to commands launched
// for one execution. It does not change the sandbox profile or the host env.
func WithProjectCredentialEnv(ctx context.Context, env map[string]string) context.Context {
	if len(env) == 0 {
		return ctx
	}
	return context.WithValue(ctx, projectCredentialEnvKey{}, env)
}

func sandboxCommandEnvironment(ctx context.Context, command CommandSpec, profile map[string]string) (CommandSpec, error) {
	env, _ := ctx.Value(projectCredentialEnvKey{}).(map[string]string)
	// Last in the command layer, which every sandbox merges over the profile.
	if identity, ok := ctx.Value(taskIdentityEnvKey{}).(map[string]string); ok {
		command.environment = mergeEnvironmentMaps(command.environment, identity)
	}
	if command.Provider == AgentCLIDeepSeek {
		var keys []string
		if !command.NetworkIsolated {
			keys = slices.Sorted(maps.Keys(env))
		}
		// Replace an inherited marker even when the invocation has no bindings.
		command.environment = mergeEnvironmentMaps(command.environment, map[string]string{
			dshProjectCredentialKeysEnv: strings.Join(keys, ","),
		})
	}
	if len(env) == 0 {
		return WithCodexShellCredentials(command), nil
	}
	occupied := make(map[string]struct{}, len(profile)+len(command.environment))
	for name := range profile {
		occupied[strings.ToUpper(name)] = struct{}{}
	}
	// Command bindings include empty values to suppress inherited settings.
	for name := range command.environment {
		occupied[strings.ToUpper(name)] = struct{}{}
	}
	for name := range env {
		if err := domain.ValidateProjectCredentialVariable(name); err != nil {
			return CommandSpec{}, err
		}
		if _, exists := occupied[strings.ToUpper(name)]; exists {
			return CommandSpec{}, fmt.Errorf("项目凭据环境变量 %s 与沙箱配置或执行器冲突", name)
		}
	}
	command.projectCredentialEnv = env
	if command.environment["OTEL_LOG_TOOL_DETAILS"] != "" {
		command.environment = mergeEnvironmentMaps(command.environment, map[string]string{"OTEL_LOG_TOOL_DETAILS": "0"})
	}
	return WithCodexShellCredentials(command), nil
}

// RedactProjectCredentials masks the task's project credential values in text
// bound for task events from outside the command's own output.
func RedactProjectCredentials(env map[string]string, text string) string {
	if redact := projectCredentialRedactor(env); redact != nil {
		return redact(text)
	}
	return text
}

// ProjectCredentialRedactor is the masker RedactProjectCredentials applies,
// built once for a caller that masks many lines; nil when env is empty.
func ProjectCredentialRedactor(env map[string]string) func(string) string {
	return projectCredentialRedactor(env)
}

// projectCredentialRedactor filters command output before it is streamed or
// saved. Escaped values matter for CLI events that carry JSON strings.
func projectCredentialRedactor(env map[string]string) func(string) string {
	if len(env) == 0 {
		return nil
	}
	values := make(map[string]bool)
	for _, value := range env {
		for _, part := range strings.Split(value, "\n") {
			part = strings.TrimSuffix(part, "\r")
			if part == "" {
				continue
			}
			values[part] = true
			values[url.QueryEscape(part)] = true
			values[url.PathEscape(part)] = true
			escaped, _ := json.Marshal(part)
			values[string(escaped[1:len(escaped)-1])] = true
		}
	}
	keys := slices.Collect(maps.Keys(values))
	slices.SortFunc(keys, func(a, b string) int { return len(b) - len(a) })
	pairs := make([]string, 0, 2*len(keys))
	for _, value := range keys {
		pairs = append(pairs, value, "[redacted]")
	}
	mask := strings.NewReplacer(pairs...).Replace
	return func(line string) string {
		masked := mask(line)
		trimmed := strings.TrimSpace(line)
		if masked == line || !(strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) {
			return masked
		}
		// Decode structured CLI events before replacing secrets. A password may
		// contain quotes or backslashes used by the JSON envelope itself.
		if !json.Valid([]byte(line)) {
			return masked
		}
		decoder := json.NewDecoder(strings.NewReader(line))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return masked
		}
		data, err := json.Marshal(redactCredentialJSON(value, mask))
		if err != nil {
			return masked
		}
		return string(data)
	}
}

func redactCredentialJSON(value any, mask func(string) string) any {
	switch v := value.(type) {
	case map[string]any:
		for key, field := range v {
			v[key] = redactCredentialJSON(field, mask)
		}
	case []any:
		for index, field := range v {
			v[index] = redactCredentialJSON(field, mask)
		}
	case string:
		return mask(v)
	case json.Number:
		if masked := mask(v.String()); masked != v.String() {
			return masked
		}
	}
	return value
}
