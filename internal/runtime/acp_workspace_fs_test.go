package runtime

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestACPWorkspaceFileBrokerBoundSessionAndTextEdits(t *testing.T) {
	root, modelRoot := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n// original\n"), 0640); err != nil {
		t.Fatal(err)
	}
	broker, err := NewACPWorkspaceFileBroker(root, modelRoot, "session-1")
	if err != nil {
		t.Fatal(err)
	}
	defer broker.Close()
	call := func(method, session, path string, fields map[string]any) (map[string]any, error) {
		t.Helper()
		params := map[string]any{"sessionId": session, "path": path}
		for k, v := range fields {
			params[k] = v
		}
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		return broker.Handle(method, raw)
	}
	if _, err := call("fs/read_text_file", "foreign", "main.go", nil); !errors.Is(err, ErrACPWorkspaceDenied) {
		t.Fatalf("foreign session: %v", err)
	}
	if _, err := call("fs/write_text_file", "session-1", "main.go", map[string]any{"content": "unauthorized replacement"}); !errors.Is(err, ErrACPWorkspaceConflict) {
		t.Fatalf("blind overwrite: %v", err)
	}
	got, err := call("fs/read_text_file", "session-1", filepath.Join(modelRoot, "main.go"), map[string]any{"line": 2, "limit": 1})
	if err != nil || got["content"] != "// original\n" {
		t.Fatalf("read: %v %v", got, err)
	}
	got, err = call("fs/read_text_file", "session-1", "main.go", map[string]any{"limit": 0})
	if err != nil || got["content"] != "" {
		t.Fatalf("exists probe: %v %v", got, err)
	}
	if _, err := call("fs/write_text_file", "session-1", "main.go", map[string]any{"content": "package main\n// edited\n"}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(root, "main.go"))
	if err != nil || string(body) != "package main\n// edited\n" {
		t.Fatalf("write: %s %v", body, err)
	}
	if info, err := os.Stat(filepath.Join(root, "main.go")); err != nil || info.Mode().Perm() != 0640 {
		t.Fatalf("mode changed: %v %v", info, err)
	}
	if _, err := call("fs/write_text_file", "session-1", "new.go", map[string]any{"content": "package main\n"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "pkg"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := call("fs/write_text_file", "session-1", "pkg/code.go", map[string]any{"content": "package pkg\n"}); err != nil {
		t.Fatal(err)
	}
	if got, err := call("fs/read_text_file", "session-1", "pkg/code.go", nil); err != nil || got["content"] != "package pkg\n" {
		t.Fatalf("nested read: %v %v", got, err)
	}

	if _, err := call("fs/read_text_file", "session-1", "missing-dir/missing.go", nil); !errors.Is(err, ErrACPWorkspaceFileNotFound) {
		t.Fatalf("missing directory: %v", err)
	}
	if _, err := call("fs/read_text_file", "session-1", "missing.go", nil); !errors.Is(err, ErrACPWorkspaceFileNotFound) {
		t.Fatalf("missing file: %v", err)
	}
	if _, err := call("terminal/create", "session-1", "main.go", nil); !errors.Is(err, ErrACPWorkspaceDenied) {
		t.Fatalf("unsupported terminal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("changed externally"), 0640); err != nil {
		t.Fatal(err)
	}
	if _, err := call("fs/write_text_file", "session-1", "main.go", map[string]any{"content": "stale"}); !errors.Is(err, ErrACPWorkspaceConflict) {
		t.Fatalf("stale write: %v", err)
	}
}

func TestACPWorkspaceFileBrokerRejectsEscapesAndNonText(t *testing.T) {
	root, modelRoot, outside := t.TempDir(), t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".private"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".private", "secret"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"escape": secret, "folder": outside, "hidden": ".env", "hidden-dir": ".private"} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(secret, filepath.Join(root, "hardlink")); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{".env": "secret", "id_rsa": "private", "ID_ED25519": "private", "binary": "\x00", "large": strings.Repeat("x", 1<<20+1), "safe": "public"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := NewACPWorkspaceFileBroker(root, modelRoot, "session")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, path := range []string{"../secret", secret, filepath.Join(root, "safe"), "folder/secret", "escape", "hidden", "hidden-dir/secret", ".env", "safe/../safe", "hardlink", "id_rsa", "ID_ED25519", "binary", "large"} {
		t.Run(path, func(t *testing.T) {
			params, _ := json.Marshal(map[string]any{"sessionId": "session", "path": path})
			if _, err := b.Handle("fs/read_text_file", params); !errors.Is(err, ErrACPWorkspaceDenied) {
				t.Fatalf("read accepted or leaked host details: %v", err)
			}
			params, _ = json.Marshal(map[string]any{"sessionId": "session", "path": path, "content": "changed"})
			if _, err := b.Handle("fs/write_text_file", params); !errors.Is(err, ErrACPWorkspaceDenied) {
				t.Fatalf("write accepted or wrong error: %v", err)
			}
		})
	}
	if got, err := os.ReadFile(secret); err != nil || string(got) != "private" {
		t.Fatalf("outside file modified: %s %v", got, err)
	}
}

func TestACPWorkspaceFileBrokerRejectsMalformedRequests(t *testing.T) {
	b, err := NewACPWorkspaceFileBroker(t.TempDir(), t.TempDir(), "session")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, raw := range []string{
		`{"sessionId":"session","path":"a","line":0}`,
		`{"sessionId":"session","path":"a","limit":-1}`,
		`{"sessionId":"session","path":"a","env":{"HOME":"/secret"}}`,
		`{"sessionId":"session","path":"a"}{}`,
		`{"sessionId":"session","path":null}`,
	} {
		if _, err := b.Handle("fs/read_text_file", json.RawMessage(raw)); !errors.Is(err, ErrACPWorkspaceDenied) {
			t.Fatalf("malformed read accepted: %s: %v", raw, err)
		}
	}
	if _, err := b.Handle("fs/write_text_file", json.RawMessage(`{"sessionId":"session","path":"a"}`)); !errors.Is(err, ErrACPWorkspaceDenied) {
		t.Fatalf("missing content accepted: %v", err)
	}
}

func TestACPWorkspaceFileBrokerEmptyProbeDoesNotAuthorizeOverwrite(t *testing.T) {
	root, modelRoot := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "code.go"), []byte("secret old text\n"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := NewACPWorkspaceFileBroker(root, modelRoot, "session")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, raw := range []string{
		`{"sessionId":"session","path":"code.go","line":99,"limit":1}`,
		`{"sessionId":"session","path":"code.go","line":2,"limit":1}`,
		`{"sessionId":"session","path":"code.go","limit":0}`,
	} {
		got, err := b.Handle("fs/read_text_file", json.RawMessage(raw))
		if err != nil || got["content"] != "" {
			t.Fatalf("empty probe: %v %v", got, err)
		}
		if _, err := b.Handle("fs/write_text_file", json.RawMessage(`{"sessionId":"session","path":"code.go","content":"clobber"}`)); !errors.Is(err, ErrACPWorkspaceConflict) {
			t.Fatalf("empty probe authorized overwrite: %s %v", raw, err)
		}
	}
}

func TestACPWorkspaceFileBrokerRejectsAliasedRoots(t *testing.T) {
	root := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	for _, roots := range [][2]string{{root, alias}, {alias, root}} {
		if b, err := NewACPWorkspaceFileBroker(roots[0], roots[1], "session"); !errors.Is(err, ErrACPWorkspaceDenied) {
			if b != nil {
				b.Close()
			}
			t.Fatalf("aliased roots accepted: %v", err)
		}
	}
}

func TestACPWorkspaceFileBrokerRejectsCallsAfterClose(t *testing.T) {
	b, err := NewACPWorkspaceFileBroker(t.TempDir(), t.TempDir(), "session")
	if err != nil {
		t.Fatal(err)
	}
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
	if err = b.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = b.Handle("fs/write_text_file", json.RawMessage(`{"sessionId":"session","path":"new.go","content":"package main"}`)); !errors.Is(err, ErrACPWorkspaceDenied) {
		t.Fatalf("closed broker accepted request: %v", err)
	}
}

func TestACPWorkspaceNewFileRespectsRunnerUmask(t *testing.T) {
	root, modelRoot := t.TempDir(), t.TempDir()
	b, err := NewACPWorkspaceFileBroker(root, modelRoot, "session")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	old := unix.Umask(0077)
	defer unix.Umask(old)
	if _, err = b.Handle("fs/write_text_file", json.RawMessage(`{"sessionId":"session","path":"new.go","content":"private text"}`)); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, "new.go"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("new file exposed beyond umask: %v %v", info, err)
	}
}
