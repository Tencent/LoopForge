//go:build clilive

package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClipLiveKeepsMultiByteRunesWhole(t *testing.T) {
	// 700 bytes is not a multiple of 3, so the byte cut lands inside a rune.
	got := clipLive(strings.Repeat("失", 300))
	if !utf8.ValidString(got) {
		t.Fatalf("clipped live output is not valid UTF-8: %q", got[len(got)-8:])
	}
	if !strings.HasSuffix(got, "…") || len(got) > 700+len("…") {
		t.Fatalf("expected clipped live output of at most 700 bytes, got %d bytes", len(got))
	}
}

func TestLiveGatewayConfig(t *testing.T) {
	item := liveCLIConfig{Key: "opaque-test-credential", BaseURL: "http://127.0.0.1:11223/prefix", Environment: "internal"}
	cred := liveRunCredentials("codebuddy", item).CodeBuddy
	if cred.BaseURL != item.BaseURL || cred.APIKey != item.Key || cred.InternetEnvironment != item.Environment {
		t.Fatal("CodeBuddy live check lost custom gateway settings")
	}
	for _, key := range []string{item.Key, "Bearer " + item.Key} {
		diagnostic := (liveCLIConfig{Key: key}).diagnostic("request failed with token " + item.Key)
		if strings.Contains(diagnostic, item.Key) || !strings.Contains(diagnostic, "[redacted]") {
			t.Fatal("gateway token present in diagnostics")
		}
	}
}

func TestLiveGatewayFileProof(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, liveProofFilename)
	proof := newAgentCLISessionID()
	if verifyLiveProof(dir, proof) == nil {
		t.Fatal("accepted a missing file")
	}
	for _, tc := range []struct {
		text string
		ok   bool
	}{
		{proof, true}, {proof + "\n", true}, {proof + "\r\n", true},
		{proof + "\n\n", false}, {newAgentCLISessionID(), false}, {proof + " trailing text", false},
	} {
		if err := os.WriteFile(path, []byte(tc.text), 0600); err != nil {
			t.Fatal(err)
		}
		if err := verifyLiveProof(dir, proof); (err == nil) != tc.ok {
			t.Fatalf("unexpected verification result: %v", err)
		}
	}
	target := filepath.Join(dir, "target")
	if err := os.Rename(path, target); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(proof), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target", path); err != nil {
		t.Fatal(err)
	}
	if verifyLiveProof(dir, proof) == nil {
		t.Fatal("accepted a symlink as the proof file")
	}
}

func TestLiveGatewaySyntheticCLI(t *testing.T) {
	useFakeCommands(t, map[string]string{"codebuddy": `#!/bin/sh
set -eu
test "$CODEBUDDY_BASE_URL" = 'http://127.0.0.1:11223/prefix' || exit 3
test "$CODEBUDDY_API_KEY" = "fixture-gateway-credential" || exit 4
test -z "$CLI_LIVE_CONFIG" && test "$DISABLE_AUTOUPDATER" = 1 || exit 6
for arg do last=$arg; done
case "$last" in
  "Write exactly one line to ./loopforge-live-proof.txt"*)
    printf '%s\n' "$last" | tail -n 1 > loopforge-live-proof.txt ;;
  "Reply with exactly the single word pong.") ;;
  *) exit 5 ;;
esac
printf '%s\n' '{"type":"result","result":"pong","is_error":false}'
`})
	t.Setenv("DOCKER_CONFIG", t.TempDir())
	for _, driver := range []string{"local", "native"} {
		t.Run(driver, func(t *testing.T) {
			// Linux bwrap hides the temporary directory containing the fixture.
			if driver == "native" && !NativeSandboxAvailable("seatbelt") {
				t.Skip("requires macOS Seatbelt for the temporary CLI")
			}
			for _, mode := range []string{"0", "1"} {
				t.Run(mode, func(t *testing.T) {
					t.Setenv("CLI_LIVE_FILE", mode)
					runLiveSOP(t, t.TempDir(), "codebuddy", driver, liveCLIConfig{
						Key: "fixture-gateway-credential", BaseURL: "http://127.0.0.1:11223/prefix", Model: "deepseek-flash",
					})
				})
			}
		})
	}
}
