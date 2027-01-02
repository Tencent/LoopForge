package runtime

import (
	goruntime "runtime"
	"testing"
)

func TestStdioMCPCallFallsBackToStructuredContent(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("uses a POSIX shell as the fake MCP server")
	}
	for name, tc := range map[string]struct{ result, want string }{
		"structured only": {`{"content":[],"structuredContent":{"ok":true}}`, `{"ok":true}`},
		"text preferred":  {`{"content":[{"type":"text","text":"done"}],"structuredContent":{"ok":true}}`, "done"},
		"null structured": {`{"content":[],"structuredContent":null}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			script := `read -r _; printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{}}'
read -r _; read -r _; printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":` + tc.result + `}'`
			server := mcpCallServer{Name: "fake", Transport: "stdio", Command: "sh", Args: []string{"-c", script}, TimeoutSec: 5}
			got, err := stdioMCPCall(server, "x", map[string]any{})
			if err != nil || got != tc.want {
				t.Fatalf("stdioMCPCall = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
