package engine

import (
	"strings"
	"testing"
	"time"

	"agentflow/internal/previewenv"
)

// ComposePreview is the one reader of the preview runner, URL template and
// secret: explicit (environment) configuration wins over the preview host
// chosen on the runners page, and the version follows rotations.
func TestComposePreviewSourcePriority(t *testing.T) {
	e, st := cvEEngine(t)
	if cfg := e.ComposePreview(); cfg.Source != "" || !strings.Contains(cfg.Problem(), "执行机器") {
		t.Fatalf("unconfigured = %+v %q", cfg, cfg.Problem())
	}
	secret := strings.Repeat("d", 64)
	if _, err := st.SetComposePreviewHost("db-host", "http://{id}.192-0-2-10.sslip.io:8088", secret, 1); err != nil {
		t.Fatal(err)
	}
	cfg := e.ComposePreview()
	if cfg.Source != ComposePreviewSourceSettings || cfg.RunnerID != "db-host" || string(cfg.Secret) != secret || cfg.Version != 1 || cfg.Problem() != "" {
		t.Fatalf("settings = %+v %q", cfg, cfg.Problem())
	}
	ticket, err := cfg.TicketURL("pe-0123456789", time.Now())
	if err != nil || !strings.HasPrefix(ticket, "http://pe-0123456789.192-0-2-10.sslip.io:8088/?"+previewenv.TicketParam+"=") {
		t.Fatalf("ticket = %q %v", ticket, err)
	}
	if _, err := st.RotateComposePreviewSecret("db-host", strings.Repeat("r", 64), 1, false); err != nil {
		t.Fatal(err)
	}
	if cfg := e.ComposePreview(); cfg.Version != 2 || string(cfg.Secret) == secret {
		t.Fatalf("after rotate = %+v", cfg)
	}
	// A settings problem names the page field, not an environment variable.
	if p := (ComposePreviewConfig{RunnerID: "r", BaseURL: "http://fixed:8088", Secret: []byte(secret), Source: ComposePreviewSourceSettings}).Problem(); !strings.Contains(p, "预览主机访问地址模板") || strings.Contains(p, "AGENTFLOW_COMPOSE_PREVIEW_BASE_URL") {
		t.Fatalf("settings problem = %q", p)
	}

	env := ComposePreviewConfig{RunnerID: "env-host", BaseURL: "http://{id}.env.example:8088", Secret: []byte(strings.Repeat("e", 32))}
	e.SetComposePreview(env)
	got := e.ComposePreview()
	if got.Source != ComposePreviewSourceEnv || got.RunnerID != "env-host" || got.Version <= 0 {
		t.Fatalf("env = %+v", got)
	}
	e.SetComposePreview(env)
	if again := e.ComposePreview(); again.Version != got.Version {
		t.Fatalf("env version not stable: %d %d", again.Version, got.Version)
	}
	e.SetComposePreview(ComposePreviewConfig{RunnerID: "env-host", BaseURL: env.BaseURL, Secret: []byte(strings.Repeat("f", 32))})
	if changed := e.ComposePreview(); changed.Version == got.Version {
		t.Fatal("env version did not change with the secret")
	}
	// Clearing the explicit configuration falls back to the settings.
	e.SetComposePreview(ComposePreviewConfig{})
	if back := e.ComposePreview(); back.Source != ComposePreviewSourceSettings || back.RunnerID != "db-host" {
		t.Fatalf("fallback = %+v", back)
	}
	if err := st.ClearComposePreviewHost("db-host", 1); err != nil {
		t.Fatal(err)
	}
	if off := e.ComposePreview(); off.Source != "" || off.Problem() == "" {
		t.Fatalf("cleared = %+v", off)
	}
}
