package httpapi

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"agentflow/internal/domain"

	"github.com/gin-gonic/gin"
)

func TestParseQoderModels(t *testing.T) {
	output := "\u200bModel\u200b\nAuto - default\nUltimate - Ultimate\nFast - Fast\nAuto - duplicate\n\u200b\n"
	want := []domain.CLIModel{{ID: "Auto", Name: "Auto"}, {ID: "Ultimate", Name: "Ultimate"}, {ID: "Fast", Name: "Fast"}}
	if got := parseQoderModels(output); !reflect.DeepEqual(got, want) {
		t.Fatalf("models = %+v, want %+v", got, want)
	}
}

func TestQoderAgentModelsUsesIsolatedEnvironment(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "qoder")
	script := `#!/bin/sh
[ "$*" = "--list-models" ] || exit 3
[ "$QODER_PERSONAL_ACCESS_TOKEN" = "fixture-pat" ] || exit 4
[ "${QODER_SDK+x}" != x ] || exit 5
[ "${QODERCN_TOKEN+x}" != x ] || exit 6
[ -d "$QODER_CONFIG_DIR" ] || exit 7
printf 'Auto\nUltimate\n'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_QODER_BIN", bin)
	t.Setenv("QODER_SDK", "desktop")
	t.Setenv("QODERCN_TOKEN", "legacy")
	models, err := qoderAgentModels(context.Background(), "fixture-pat")
	want := []domain.CLIModel{{ID: "Auto", Name: "Auto"}, {ID: "Ultimate", Name: "Ultimate"}}
	if err != nil || !reflect.DeepEqual(models, want) {
		t.Fatalf("models = %+v, error = %v", models, err)
	}
}

func TestQoderAgentModelsAuthenticationFailure(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "qoder")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'Not logged in' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_QODER_BIN", bin)
	_, err := qoderAgentModels(context.Background(), "bad-pat")
	var credential assistantCredentialError
	if !errors.As(err, &credential) || credential.engine != "qoder" {
		t.Fatalf("error = %v", err)
	}
}

func TestQoderChinaAgentModelsUsesChinaEnvironment(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "qodercn")
	script := `#!/bin/sh
[ "$*" = "--list-models" ] || exit 3
[ "$QODERCN_PERSONAL_ACCESS_TOKEN" = "cn-pat" ] || exit 4
[ -d "$QODERCN_CONFIG_DIR" ] || exit 5
[ "${QODER_PERSONAL_ACCESS_TOKEN+x}" != x ] || exit 6
printf 'Auto\n'
`
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTFLOW_QODERCN_BIN", bin)
	models, err := qoderAgentModels(context.Background(), "cn-pat", "cn")
	if err != nil || len(models) != 1 || models[0].ID != "Auto" {
		t.Fatalf("models = %+v, error = %v", models, err)
	}
}

func TestProbeQoderModelsFallbackAndMissingPAT(t *testing.T) {
	h, owner := workbenchFixture(t)
	handlers := &usersHandlers{deps: h.deps}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Setenv("AGENTFLOW_MANAGED_CLI_ROOT", "")
	t.Setenv("AGENTFLOW_QODER_BIN", filepath.Join(t.TempDir(), "missing-qoder"))
	globalDirs := assistantCLIGlobalDirs
	assistantCLIGlobalDirs = nil
	t.Cleanup(func() { assistantCLIGlobalDirs = globalDirs })
	request := func(body string) (int, string) {
		c, w := workbenchContext(owner, http.MethodPost, "/", bytes.NewBufferString(body))
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(owner.ID, 10)}}
		handlers.probeCLIModels(c)
		return w.Code, w.Body.String()
	}
	fallbackCode, fallbackBody := request(`{"engine":"qoder","apiKey":"fixture-pat"}`)
	if fallbackCode != http.StatusOK || !strings.Contains(fallbackBody, `"source":"builtin"`) || !strings.Contains(fallbackBody, `"id":"Auto"`) {
		t.Fatalf("fallback: %d %s", fallbackCode, fallbackBody)
	}
	missingCode, missingBody := request(`{"engine":"qoder","apiKey":""}`)
	if missingCode != http.StatusOK || !strings.Contains(missingBody, "个人访问令牌（PAT）") {
		t.Fatalf("missing PAT: %d %s", missingCode, missingBody)
	}
}

func TestQoderCredentialSiteIsSavedAndValidated(t *testing.T) {
	h, owner := workbenchFixture(t)
	handlers := &usersHandlers{deps: h.deps}
	request := func(body string) (int, string) {
		c, w := workbenchContext(owner, http.MethodPut, "/", bytes.NewBufferString(body))
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(owner.ID, 10)}}
		handlers.user(c)
		return w.Code, w.Body.String()
	}
	code, body := request(`{"agentCliCredentials":{"qoder":{"apiKey":"cn-secret","environment":"cn"}}}`)
	if code != http.StatusOK || !strings.Contains(body, `"environment":"cn"`) || strings.Contains(body, "cn-secret") {
		t.Fatalf("save: %d %s", code, body)
	}
	saved, ok := h.repo.User(owner.ID)
	if !ok || saved.AgentCLICredentials["qoder"].Environment != "cn" {
		t.Fatalf("stored: %+v", saved.AgentCLICredentials)
	}
	code, _ = request(`{"agentCliCredentials":{"qoder":{"environment":"invalid"}}}`)
	if code != http.StatusBadRequest {
		t.Fatalf("invalid environment status %d", code)
	}
}
