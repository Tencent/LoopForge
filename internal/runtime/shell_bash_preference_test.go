package runtime

import (
	"strings"
	"testing"
)

func TestPreferBashShellArgvRewritesShellPayloadOnly(t *testing.T) {
	argv := PreferBashShellArgv([]string{"sh", "-lc", "set -o pipefail && printf ok"})
	if len(argv) != 3 || argv[0] != "sh" || argv[1] != "-lc" {
		t.Fatalf("shell prefix changed: %v", argv)
	}
	payload := argv[2]
	if !strings.HasPrefix(payload, bashShellRelayPrefix) {
		t.Fatalf("payload is not relayed: %q", payload)
	}
	if !strings.Contains(payload, "set -o pipefail && printf ok") {
		t.Fatalf("payload lost the script: %q", payload)
	}
	// The fallback must still run the original payload when bash is absent.
	if !strings.HasSuffix(payload, "\nfi\nset -o pipefail && printf ok") {
		t.Fatalf("missing sh fallback: %q", payload)
	}

	for _, untouched := range [][]string{
		{"codex", "-c", "model_provider=agentflow_user"},
		{"sh", "-lc"},
		{"sh", "script.sh"},
		{"bash", "-lc", "printf ok"},
	} {
		got := PreferBashShellArgv(append([]string{}, untouched...))
		if strings.Join(got, "\x00") != strings.Join(untouched, "\x00") {
			t.Fatalf("%v rewritten to %v", untouched, got)
		}
	}
}

func TestPreferBashShellArgvIsIdempotent(t *testing.T) {
	once := PreferBashShellArgv([]string{"sh", "-lc", "printf ok"})
	twice := PreferBashShellArgv(once)
	if strings.Join(once, "\x00") != strings.Join(twice, "\x00") {
		t.Fatalf("relay applied twice: %v", twice)
	}
}
