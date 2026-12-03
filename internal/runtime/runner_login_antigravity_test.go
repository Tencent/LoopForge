package runtime

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	goRuntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const agyOriginalLogin = `{"token":{"access_token":"old-access","refresh_token":"original-refresh","expiry":"2026-11-01T00:00:00Z"},"auth_method":"consumer","id_token_email":"owner@example.test"}`

var agyRefreshedExpiry = time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
var agyRefreshedLogin = `{"token":{"access_token":"new-access","refresh_token":"original-refresh","token_type":"Bearer","expiry":"` + agyRefreshedExpiry + `"},"auth_method":"consumer","id_token_email":"owner@example.test"}`

func sameAgyFixtureJSON(a, b []byte) bool {
	var left, right any
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}

func TestAntigravityRefreshKeepsTrustedMetadata(t *testing.T) {
	setAgyIdentityFixture(t, "owner@example.test")
	var candidate map[string]any
	_ = json.Unmarshal([]byte(agyRefreshedLogin), &candidate)
	candidate["id_token"] = "sandbox-forged-identity"
	candidate["extra_setting"] = "sandbox-setting"
	raw, _ := json.Marshal(candidate)
	canonical, err := canonicalAntigravityRefresh([]byte(agyOriginalLogin), raw)
	if err != nil || !sameAgyFixtureJSON(canonical, []byte(agyRefreshedLogin)) {
		t.Fatal("sandbox metadata entered trusted source")
	}
}

func TestAntigravityIdentityFailureKeepsHost(t *testing.T) {
	before := antigravityIdentityClient
	antigravityIdentityClient = &http.Client{Transport: agyIdentityFixtureTransport(func(*http.Request) (*http.Response, error) { return nil, errors.New("offline") })}
	t.Cleanup(func() { antigravityIdentityClient = before })
	stored, writes := agyOriginalLogin, 0
	_, keep, err := antigravityKeyringLogin(func() (string, error) { return stored, nil }, func(value string) error { stored = value; writes++; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := keep([]byte(agyRefreshedLogin)); err == nil || writes != 0 || stored != agyOriginalLogin {
		t.Fatal("unverified access token replaced host login")
	}
}

type agyIdentityFixtureTransport func(*http.Request) (*http.Response, error)

func (f agyIdentityFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func setAgyIdentityFixture(t *testing.T, email string) {
	t.Helper()
	previous := antigravityIdentityClient
	antigravityIdentityClient = &http.Client{Transport: agyIdentityFixtureTransport(func(r *http.Request) (*http.Response, error) {
		owner := email
		if strings.Contains(r.Header.Get("Authorization"), "foreign-access") {
			owner = "other@example.test"
		}
		body, _ := json.Marshal(map[string]any{"sub": "fixture-subject-" + owner, "email": owner, "email_verified": true})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body))), Header: make(http.Header)}, nil
	})}
	t.Cleanup(func() { antigravityIdentityClient = previous })
}

func agyFileLoginFixture(t *testing.T) string {
	t.Helper()
	setAgyIdentityFixture(t, "owner@example.test")
	host := t.TempDir()
	t.Setenv("HOME", host)
	t.Setenv("SSH_CONNECTION", "test-remote-session")
	path := filepath.Join(host, ".gemini", "antigravity-cli", antigravityTokenFile)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(agyOriginalLogin), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAntigravityRunnerLoginLifecycle(t *testing.T) {
	source := agyFileLoginFixture(t)
	root := t.TempDir()
	login, _ := runnerLoginSpec(AgentCLIAntigravity)
	settings := filepath.Join(root, "home", login.dir, "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"modelProvider":"gemini"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cleanup, env, err := prepareConversationRunnerLogin(root, login, true)
	if err != nil {
		t.Fatal(err)
	}
	if env["SSH_CONNECTION"] == "" {
		t.Fatal("sandbox did not select official file authentication")
	}
	for _, key := range []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "AGY_ADC_AUTH", "AGY_LLM_GATEWAY_API_KEY"} {
		if value, present := env[key]; !present || value != "" {
			t.Fatalf("host credential %s was not cleared", key)
		}
	}
	if raw, err := os.ReadFile(settings); err != nil || string(raw) != "{}" {
		t.Fatal("previous API billing mode was retained")
	}
	copy := filepath.Join(root, "home", login.dir, login.file)
	if info, err := os.Stat(copy); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("login copy must be private")
	}
	if err := os.WriteFile(copy, []byte(agyRefreshedLogin), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cleanup(); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(source); err != nil || !sameAgyFixtureJSON(raw, []byte(agyRefreshedLogin)) {
		t.Fatal("refreshed login was not saved to its source")
	}
	if _, err := os.Stat(copy); !os.IsNotExist(err) {
		t.Fatal("isolated credential copy survived cleanup")
	}
	cleanup, _, err = prepareConversationRunnerLogin(root, login, true)
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(copy); !sameAgyFixtureJSON(raw, []byte(agyRefreshedLogin)) {
		t.Fatal("next invocation did not use the refreshed source")
	}
	if err := cleanup(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copy, []byte(agyOriginalLogin), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := prepareConversationRunnerLogin(root, login, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copy); !os.IsNotExist(err) {
		t.Fatal("API-key mode retained an account credential")
	}
	if err := os.WriteFile(copy, []byte(agyOriginalLogin), 0600); err != nil {
		t.Fatal(err)
	}
	_, keyEnv, err := ApplyAgentCLICredential(AgentCLIAntigravity, ProviderCredential{APIKey: "personal-key"}, AgentCLIOptions{Model: "gemini-test"}, HostAgentCLIHome(filepath.Join(root, "home")), filepath.Join(root, "home"), []string{"agy", "-p", "test"})
	if err != nil || keyEnv["GEMINI_API_KEY"] != "personal-key" {
		t.Fatalf("API-key configuration failed: %v", err)
	}
	if _, err := os.Stat(copy); !os.IsNotExist(err) {
		t.Fatal("API-key binding retained a credential from an interrupted account-login run")
	}
}

func TestAntigravityKeyringLoginRefresh(t *testing.T) {
	setAgyIdentityFixture(t, "owner@example.test")
	expiryField := `"expiry":"` + agyRefreshedExpiry + `"`
	for _, tc := range []struct {
		name, concurrent, refreshed string
		wantWrite, wantError        bool
	}{
		{name: "refresh", refreshed: agyRefreshedLogin, wantWrite: true},
		{name: "host switched accounts", concurrent: "different-host-login", refreshed: agyRefreshedLogin},
		{name: "host logged out", concurrent: "missing", refreshed: agyRefreshedLogin},
		{name: "sandbox switched accounts", refreshed: strings.ReplaceAll(agyRefreshedLogin, "owner@example.test", "other@example.test"), wantError: true},
		{name: "sandbox changed only refresh token", refreshed: strings.ReplaceAll(agyOriginalLogin, "original-refresh", "foreign-refresh"), wantError: true},
		{name: "sandbox forged local identity", refreshed: strings.ReplaceAll(agyRefreshedLogin, "new-access", "foreign-access"), wantError: true},
		{name: "unchanged", refreshed: agyOriginalLogin},
		{name: "unchanged access with updated metadata", refreshed: strings.Replace(agyRefreshedLogin, "new-access", "old-access", 1)},
		{name: "refresh with malformed expiry", refreshed: strings.Replace(agyRefreshedLogin, expiryField, `"expiry":"invalid"`, 1), wantError: true},
		{name: "refresh with missing expiry", refreshed: strings.Replace(agyRefreshedLogin, ","+expiryField, "", 1), wantError: true},
		{name: "refresh with null expiry", refreshed: strings.Replace(agyRefreshedLogin, expiryField, `"expiry":null`, 1), wantError: true},
		{name: "refresh with already expired metadata", refreshed: strings.Replace(agyRefreshedLogin, expiryField, `"expiry":"2000-01-01T00:00:00Z"`, 1), wantError: true},
		{name: "refresh with invalid token type", refreshed: strings.Replace(agyRefreshedLogin, `"Bearer"`, `"unsupported"`, 1), wantError: true},
		{name: "refresh without token type", refreshed: strings.Replace(agyRefreshedLogin, `"token_type":"Bearer",`, "", 1), wantWrite: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stored, writes := agyOriginalLogin, 0
			read := func() (string, error) {
				if stored == "missing" {
					return "", os.ErrNotExist
				}
				return stored, nil
			}
			write := func(value string) error { stored = value; writes++; return nil }
			_, keep, err := antigravityKeyringLogin(read, write)
			if err != nil {
				t.Fatal(err)
			}
			if tc.concurrent != "" {
				stored = tc.concurrent
			}
			err = keep([]byte(tc.refreshed))
			if (err != nil) != tc.wantError || (writes == 1) != tc.wantWrite {
				t.Fatalf("writes=%d error=%v", writes, err)
			}
		})
	}
	t.Run("credential errors do not expose secrets", func(t *testing.T) {
		_, _, err := antigravityKeyringLogin(func() (string, error) { return "", errors.New("private-keychain-diagnostic") }, func(string) error { return nil })
		if err == nil || strings.Contains(err.Error(), "private-keychain-diagnostic") {
			t.Fatal("raw keychain error exposed")
		}
	})
}

func TestAntigravityFileLoginIgnoresMetadataOnlyUpdate(t *testing.T) {
	path := agyFileLoginFixture(t)
	original, keep, err := readAntigravityRunnerLogin()
	if err != nil {
		t.Fatal(err)
	}
	candidate := strings.Replace(string(original), "2026-11-01T00:00:00Z", "invalid", 1)
	if err := keep([]byte(candidate)); err != nil {
		t.Fatal(err)
	}
	current, err := os.ReadFile(path)
	if err != nil || string(current) != string(original) {
		t.Fatal("metadata-only update changed the host credential file")
	}
}

func TestAntigravityLoginIdentityMigration(t *testing.T) {
	claims := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"owner@example.test"}`))
	var original map[string]any
	if err := json.Unmarshal([]byte(agyOriginalLogin), &original); err != nil {
		t.Fatal(err)
	}
	delete(original, "id_token_email")
	original["id_token"] = "header." + claims + ".signature"
	raw, _ := json.Marshal(original)
	if !sameAntigravityLogin(raw, []byte(agyRefreshedLogin)) {
		t.Fatal("official id_token to id_token_email migration rejected")
	}
	if sameAntigravityLogin(raw, []byte(strings.ReplaceAll(agyRefreshedLogin, "owner@example.test", "other@example.test"))) {
		t.Fatal("another account accepted")
	}
}

func TestAntigravityAccountModelsSaveRefreshedLogin(t *testing.T) {
	source := agyFileLoginFixture(t)
	bin := filepath.Join(t.TempDir(), "agy")
	script := `#!/bin/sh
set -eu
test "$1" = models
test -n "$SSH_CONNECTION"
test -z "${GEMINI_API_KEY:-}${GOOGLE_API_KEY:-}${AGY_ADC_AUTH:-}"
test -f "$HOME/.gemini/antigravity-cli/antigravity-oauth-token"
printf '%s' '` + agyRefreshedLogin + `' > "$HOME/.gemini/antigravity-cli/antigravity-oauth-token"
printf 'gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)\n'
printf 'gemini-4-hydrogen-high\tDuplicate\n'
printf 'Fetching available models...\n' >&2
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	models, err := DiscoverRunnerLoginModels(context.Background(), AgentCLIAntigravity, bin)
	if err != nil || len(models) != 1 || models[0].ID != "gemini-4-hydrogen-high" {
		t.Fatalf("models=%+v error=%v", models, err)
	}
	if raw, _ := os.ReadFile(source); !sameAgyFixtureJSON(raw, []byte(agyRefreshedLogin)) {
		t.Fatal("model query lost its refreshed credential")
	}
}

// The production Runner can inherit SSH variables from its launch shell even
// though the logged-in desktop user has an accessible local credential store.
// A missing file must not hide that account, while an existing file remains
// authoritative and other login environments retain their original behavior.
func TestAntigravityRunnerLoginSSHSourceSelection(t *testing.T) {
	if goRuntime.GOOS != "linux" {
		t.Skip("Linux local session bus required")
	}
	for _, path := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(path); err == nil {
			t.Skip("container sessions must not use desktop credential fallback")
		}
	}
	const bus = "unix:path=/run/user/1000/bus,guid=fixture"
	keyringFixture := strings.ReplaceAll(agyOriginalLogin, "old-access", "keyring-access")
	for _, tc := range []struct {
		name, file, bus, wsl             string
		wantFile, wantKeyring, wantError bool
	}{
		{name: "missing file uses desktop keyring", bus: bus, wantKeyring: true},
		{name: "valid file takes priority", file: agyOriginalLogin, bus: bus, wantFile: true},
		{name: "malformed file is authoritative", file: "{invalid", bus: bus, wantError: true},
		{name: "file lacks refresh token", file: `{"token":{}}`, bus: bus, wantError: true},
		{name: "dangling symlink never falls back", file: "symlink", bus: bus, wantError: true},
		{name: "directory never falls back", file: "directory", bus: bus, wantError: true},
		{name: "no session bus", wantError: true},
		{name: "remote tcp session bus", bus: "tcp:host=localhost,port=12345", wantError: true},
		{name: "ambiguous bus", bus: bus + ";tcp:host=localhost,port=12345", wantError: true},
		{name: "WSL keeps file-only login", bus: bus, wsl: "test", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("SSH_CONNECTION", "test-ssh-shell")
			t.Setenv("SSH_CLIENT", "")
			t.Setenv("SSH_TTY", "")
			t.Setenv("WSL_DISTRO_NAME", tc.wsl)
			t.Setenv("WSL_INTEROP", "")
			t.Setenv("DBUS_SESSION_BUS_ADDRESS", tc.bus)
			path := filepath.Join(os.Getenv("HOME"), ".gemini", "antigravity-cli", antigravityTokenFile)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			switch tc.file {
			case "":
			case "symlink":
				if err := os.Symlink("missing-target", path); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.WriteFile(path, []byte(tc.file), 0600); err != nil {
					t.Fatal(err)
				}
			}
			reads, writes := 0, 0
			stored := keyringFixture
			read := func() (string, error) { reads++; return stored, nil }
			write := func(value string) error { writes++; stored = value; return nil }
			login, keep, err := readAntigravityRunnerLoginWithKeyring(read, write, func() bool { return true })
			if (err != nil) != tc.wantError {
				t.Fatalf("login error = %v, want error %t", err, tc.wantError)
			}
			if tc.wantError || tc.wantFile {
				if reads != 0 || writes != 0 {
					t.Fatal("file-only path unexpectedly accessed desktop keyring")
				}
			}
			if tc.wantFile && string(login) != agyOriginalLogin {
				t.Fatal("existing file was not selected")
			}
			if tc.wantKeyring {
				if reads != 1 || string(login) != keyringFixture || keep == nil {
					t.Fatal("desktop keyring source not selected")
				}
				setAgyIdentityFixture(t, "owner@example.test")
				if err := keep([]byte(agyRefreshedLogin)); err != nil || writes != 1 || !sameAgyFixtureJSON([]byte(stored), []byte(agyRefreshedLogin)) {
					t.Fatal("verified refresh was not saved to the selected desktop keyring")
				}
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("keyring refresh created a host credential file")
				}
			}
		})
	}
}

func TestAntigravityRunnerLoginSSHKeyringFailureIsSanitized(t *testing.T) {
	if goRuntime.GOOS != "linux" {
		t.Skip("Linux local session bus required")
	}
	for _, path := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(path); err == nil {
			t.Skip("container sessions must not use desktop credential fallback")
		}
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SSH_CONNECTION", "test-ssh-shell")
	t.Setenv("WSL_DISTRO_NAME", "")
	t.Setenv("WSL_INTEROP", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/run/user/1000/bus")
	reads := 0
	_, keep, err := readAntigravityRunnerLoginWithKeyring(func() (string, error) {
		reads++
		return "", errors.New("private-keyring-diagnostic")
	}, func(string) error { t.Fatal("failed keyring source cannot be updated"); return nil }, func() bool { return true })
	if reads != 1 || keep != nil || err == nil || strings.Contains(err.Error(), "private-keyring-diagnostic") {
		t.Fatal("missing file did not use sanitized keyring failure")
	}
}

func TestAntigravityRunnerLoginSSHGuardDeniesUnavailableKeyring(t *testing.T) {
	setAgyIdentityFixture(t, "owner@example.test")
	if goRuntime.GOOS != "linux" {
		t.Skip("Linux local session bus required")
	}
	for _, path := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(path); err == nil {
			t.Skip("container sessions must not use desktop credential fallback")
		}
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SSH_CONNECTION", "test-ssh-shell")
	t.Setenv("WSL_DISTRO_NAME", "")
	t.Setenv("WSL_INTEROP", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/run/user/1000/bus")
	for _, tc := range []struct {
		name             string
		availableAtStart bool
	}{
		{name: "locked at start"},
		{name: "locked before refresh", availableAtStart: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ready := tc.availableAtStart
			reads, writes := 0, 0
			login, keep, err := readAntigravityRunnerLoginWithKeyring(func() (string, error) { reads++; return agyOriginalLogin, nil }, func(string) error { writes++; return nil }, func() bool { return ready })
			if !tc.availableAtStart {
				if err == nil || keep != nil || len(login) != 0 || reads != 0 || writes != 0 {
					t.Fatal("locked or unavailable keyring was accessed")
				}
				return
			}
			if err != nil || keep == nil || reads != 1 {
				t.Fatal("unlocked source unavailable")
			}
			ready = false
			if err := keep([]byte(agyRefreshedLogin)); err != nil || reads != 1 || writes != 0 {
				t.Fatal("cleanup accessed newly unavailable keyring")
			}
		})
	}
}

func TestAntigravityKeyringMetadataReadiness(t *testing.T) {
	const login = dbus.ObjectPath("/org/freedesktop/secrets/collection/login")
	const defaultCollection = dbus.ObjectPath("/org/freedesktop/secrets/aliases/default")
	const item = dbus.ObjectPath("/org/freedesktop/secrets/collection/login/1")
	for _, tc := range []struct {
		name                                              string
		hasLogin, collectionLocked, itemLocked, malformed bool
		matches                                           int
		failAt                                            string
		want                                              bool
	}{
		{name: "login collection unlocked", hasLogin: true, matches: 1, want: true},
		{name: "default collection unlocked", matches: 1, want: true},
		{name: "locked collection", hasLogin: true, collectionLocked: true, matches: 1},
		{name: "locked item", hasLogin: true, itemLocked: true, matches: 1},
		{name: "missing item", hasLogin: true},
		{name: "ambiguous items", hasLogin: true, matches: 2},
		{name: "service unavailable", failAt: "Collections"},
		{name: "search unavailable", hasLogin: true, failAt: "SearchItems"},
		{name: "malformed lock state", hasLogin: true, matches: 1, malformed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			collection := defaultCollection
			if tc.hasLogin {
				collection = login
			}
			got := antigravityKeyringMetadataReady(func(path dbus.ObjectPath, method string, args []any, dest ...any) error {
				if method == "org.freedesktop.Secret.Collection.SearchItems" {
					if tc.failAt == "SearchItems" {
						return errors.New("unavailable")
					}
					if path != collection || !reflect.DeepEqual(args, []any{map[string]string{"username": "antigravity", "service": "gemini"}}) {
						t.Fatal("unexpected collection/attributes searched")
					}
					for i := 0; i < tc.matches; i++ {
						*dest[0].(*[]dbus.ObjectPath) = append(*dest[0].(*[]dbus.ObjectPath), item)
					}
					return nil
				}
				if method != "org.freedesktop.DBus.Properties.Get" || len(args) != 2 {
					t.Fatal("unexpected or state-changing keyring operation")
				}
				v := dest[0].(*dbus.Variant)
				switch args[1] {
				case "Collections":
					if path != "/org/freedesktop/secrets" || args[0] != "org.freedesktop.Secret.Service" {
						t.Fatal("unexpected collection inventory request")
					}
					if tc.failAt == "Collections" {
						return errors.New("unavailable")
					}
					paths := []dbus.ObjectPath{}
					if tc.hasLogin {
						paths = append(paths, login)
					}
					*v = dbus.MakeVariant(paths)
				case "Locked":
					switch path {
					case collection:
						if args[0] != "org.freedesktop.Secret.Collection" {
							t.Fatal("unexpected collection lock request")
						}
						*v = dbus.MakeVariant(tc.collectionLocked)
					case item:
						if args[0] != "org.freedesktop.Secret.Item" {
							t.Fatal("unexpected item lock request")
						}
						if tc.malformed {
							*v = dbus.MakeVariant("not-a-bool")
						} else {
							*v = dbus.MakeVariant(tc.itemLocked)
						}
					default:
						t.Fatal("unexpected item path")
					}
				default:
					t.Fatal("unexpected property")
				}
				return nil
			})
			if got != tc.want {
				t.Fatalf("readiness=%t, want %t", got, tc.want)
			}
		})
	}
}
