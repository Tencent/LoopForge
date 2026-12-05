package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

func TestHandleCLILoginValidationAndPTYFlow(t *testing.T) {
	tempHome := t.TempDir()
	t.Setenv("HOME", tempHome)

	fakeBinDir := t.TempDir()
	fakeAgy := filepath.Join(fakeBinDir, "agy")
	script := "#!/bin/sh\necho 'OPEN_OAUTH_URL https://accounts.example.test/oauth'\nIFS= read -r code\necho \"GOT:$code\"\nexit 0\n"
	if err := os.WriteFile(fakeAgy, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	d := &Daemon{
		cfg: Config{
			ExtraBinaries: map[string]string{"agy": fakeAgy},
		},
		runtimes: []domain.RunnerRuntime{
			{Provider: "agy", BinaryPath: fakeAgy, Status: domain.RuntimeStatusOnline},
		},
	}
	t.Cleanup(func() { d.cliLoginTerminals.CloseAll() })

	badProvider := d.handleCLILogin(context.Background(), &domain.RunnerCLILoginRequest{
		Provider: "bash", Operation: "open",
	})
	if badProvider.Status != http.StatusBadRequest {
		t.Fatalf("bad provider status = %d, want 400", badProvider.Status)
	}

	badOp := d.handleCLILogin(context.Background(), &domain.RunnerCLILoginRequest{
		Provider: "agy", Operation: "exec",
	})
	if badOp.Status != http.StatusBadRequest {
		t.Fatalf("bad op status = %d, want 400", badOp.Status)
	}

	openResp := d.handleCLILogin(context.Background(), &domain.RunnerCLILoginRequest{
		Provider: "agy", Operation: "open", Cols: 100, Rows: 30,
	})
	if openResp.Error != "" {
		t.Fatalf("open error = %q", openResp.Error)
	}
	var openRes runtime.TerminalResult
	if err := json.Unmarshal(openResp.Payload, &openRes); err != nil || openRes.ID == "" {
		t.Fatalf("invalid open payload: %s (%v)", openResp.Payload, err)
	}

	inResp := d.handleCLILogin(context.Background(), &domain.RunnerCLILoginRequest{
		Provider: "agy", Operation: "input", ID: openRes.ID, Data: "auth-code-123\n",
	})
	if inResp.Error != "" {
		t.Fatalf("input error = %q", inResp.Error)
	}

	var collected strings.Builder
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		readResp := d.handleCLILogin(context.Background(), &domain.RunnerCLILoginRequest{
			Provider: "agy", Operation: "read", ID: openRes.ID,
		})
		if readResp.Error != "" {
			t.Fatalf("read error = %q", readResp.Error)
		}
		var res runtime.TerminalResult
		if err := json.Unmarshal(readResp.Payload, &res); err != nil {
			t.Fatal(err)
		}
		collected.Write(res.Data)
		if res.Exited && strings.Contains(collected.String(), "GOT:auth-code-123") {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	out := collected.String()
	if !strings.Contains(out, "https://accounts.example.test/oauth") || !strings.Contains(out, "GOT:auth-code-123") {
		t.Fatalf("unexpected PTY output: %q", out)
	}

	if info, err := os.Stat(tempHome); err != nil || !info.IsDir() {
		t.Fatalf("HOME directory must never be deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tempHome, ".gemini", "antigravity-cli")); err != nil {
		t.Fatalf("expected antigravity config dir to be created: %v", err)
	}
}
