package httpapi

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The product is Loopool. "LoopForge" stays only in internal identifiers and
// compatibility values (see the allowlist), never in text a user or a model
// reads. Mirrors web/brand_test.go. Add a file here when it carries new copy.
var visibleOldBrand = regexp.MustCompile(`(^|[^/A-Za-z0-9_])LoopForge([^A-Za-z0-9_]|$)`)

var brandCopySources = []string{
	"internal/httpapi/assistant.go",
	"internal/httpapi/assistant_workspace_mode.go",
	"internal/httpapi/assistant_sop_designer.go",
	"internal/httpapi/assistant_run_view.go",
	"internal/httpapi/assistant_failure.go",
	"internal/httpapi/assistant_mcp.go",
	"internal/httpapi/assistant_provider.go",
	"internal/httpapi/agent_tool_mcp.go",
	"internal/httpapi/github_auth.go",
	"internal/httpapi/issues.go",
	"internal/httpapi/space_ai.go",
	"internal/httpapi/runs.go",
	"internal/application/operations.go",
	"internal/engine/assets.go",
	"internal/engine/conversation_workspace.go",
	"internal/engine/run_environment.go",
	"internal/mcpserver/server.go",
	"internal/runtime/provider_agentcli.go",
	"internal/runtime/gate_mcp.go",
	"internal/runtime/git_credential_helper.go",
	"cmd/agentflow/main.go",
	"cmd/agentflow-mcp/main.go",
	"cmd/agentflow-runner/main.go",
}

// Lines that may keep the old name: the HTTP User-Agent, and values that must
// still parse or match data written before the rename.
var brandAllowlist = []string{
	`"User-Agent", "LoopForge"`,
	`loopForgeClarificationHeading`,
	`loopForgeEnglishClarificationHeading`,
	`"（LoopForge）", "(LoopForge)"`,
}

func TestUserFacingBackendCopySaysLoopool(t *testing.T) {
	for _, file := range brandCopySources {
		data, err := os.ReadFile("../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		for number, line := range strings.Split(string(data), "\n") {
			if !visibleOldBrand.MatchString(line) || allowedOldBrand(line) {
				continue
			}
			t.Errorf("%s:%d still shows the old product name: %s", file, number+1, strings.TrimSpace(line))
		}
	}
}

func allowedOldBrand(line string) bool {
	for _, allowed := range brandAllowlist {
		if strings.Contains(line, allowed) {
			return true
		}
	}
	return false
}
