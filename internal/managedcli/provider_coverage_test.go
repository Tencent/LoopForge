package managedcli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestProviderCoverageVersionsAndUpdaterEnvironment(t *testing.T) {
	cases := []struct {
		provider string
		want     map[string]string
	}{
		{"claude-code", map[string]string{"DISABLE_AUTOUPDATER": "1", "DISABLE_UPDATES": "1"}},
		{"codebuddy", map[string]string{"DISABLE_AUTOUPDATER": "1", "DISABLE_UPDATES": "1"}},
		{"opencode", map[string]string{"OPENCODE_DISABLE_AUTOUPDATE": "1"}},
		{"kimi", map[string]string{"KIMI_CODE_NO_AUTO_UPDATE": "1"}},
		{"codex", nil}, {"agy", nil}, {"cursor", nil}, {"dsh", nil}, {"pi", nil},
	}
	for _, tc := range cases {
		t.Run(tc.provider, func(t *testing.T) {
			got := AutoUpdateEnvironment(tc.provider)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("managed updater environment for %s = %v, want %v", tc.provider, got, tc.want)
			}
		})
	}
	versions := []struct {
		provider, version string
		valid             bool
	}{
		{"cursor", "2026.12.03-aabbccd", true},
		{"cursor", "2026.13.03-aabbccd", false},
		{"cursor", "2026.12.03-INVALID", false},
		{"dsh", "1.2.3-rc.0", true},
		{"dsh", "1.2.3-rc.9", true},
		{"dsh", "1.2.3-rc.01", false},
		{"dsh", "1.2.3-rc.", false},
		{"dsh", "1.2.3", true},
		{"codex", "1.2.3-rc.0", false},
	}
	for _, tc := range versions {
		if got := validProviderVersion(tc.provider, tc.version); got != tc.valid {
			t.Errorf("%s %s validity = %v, want %v", tc.provider, tc.version, got, tc.valid)
		}
	}
	compare := []struct {
		left, right string
		want        int
	}{
		{"1.2.3-rc.1", "1.2.3-rc.2", -1},
		{"1.2.3", "1.2.3-rc.2", 1},
		{"1.2.3-rc.2", "1.2.3", -1},
		{"1.2.3-rc.2", "1.2.3-rc.2", 0},
		{"1.2.3", "1.2.4", -1},
	}
	for _, tc := range compare {
		got := compareVersions(tc.left, tc.right)
		if got < 0 && tc.want != -1 || got > 0 && tc.want != 1 || got == 0 && tc.want != 0 {
			t.Errorf("compareVersions(%q, %q) = %d, want sign %d", tc.left, tc.right, got, tc.want)
		}
	}
	inv := Inventory{"codex": {Version: "1.2.3", Binary: "/managed/codex"}, "agy": {Version: "1.2.3"}}
	if binary, ok := inv.BinaryFor("codex"); !ok || binary != "/managed/codex" {
		t.Fatalf("codex binary %q %v", binary, ok)
	}
	if binary, ok := inv.BinaryFor("agy"); ok || binary != "" {
		t.Fatalf("empty AGY binary %q %v", binary, ok)
	}
	if binary, ok := inv.BinaryFor("other"); ok || binary != "" {
		t.Fatalf("unsupported binary %q %v", binary, ok)
	}
}

func TestProviderCoverageVendorPreflightRejectsUntrustedMetadata(t *testing.T) {
	ctx := context.Background()
	t.Run("cursor-invalid-release", func(t *testing.T) {
		f := newUpdaterFixture(t)
		f.versions["cursor"] = "not-a-build"
		if _, err := f.manager.vendorCandidate(ctx, "cursor"); err == nil || !strings.Contains(err.Error(), "supported release") {
			t.Fatalf("unexpected Cursor malformed release result: %v", err)
		}
	})
	t.Run("agy-invalid-version", func(t *testing.T) {
		f := newUpdaterFixture(t)
		f.versions["agy"] = "not-a-version"
		if _, err := f.manager.vendorCandidate(ctx, "agy"); err == nil || !strings.Contains(err.Error(), "manifest") {
			t.Fatalf("unexpected AGY malformed version result: %v", err)
		}
	})
	t.Run("cursor-missing-publication", func(t *testing.T) {
		f := newUpdaterFixture(t)
		f.published = time.Time{}
		if _, err := f.manager.vendorCandidate(ctx, "cursor"); err == nil || !strings.Contains(err.Error(), "publication time") {
			t.Fatalf("undated Cursor release accepted: %v", err)
		}
	})
	t.Run("unsupported-vendor", func(t *testing.T) {
		f := newUpdaterFixture(t)
		if _, err := f.manager.vendorCandidate(ctx, "codex"); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Fatalf("non-vendor provider accepted: %v", err)
		}
	})
	t.Run("invalid-vendor-request", func(t *testing.T) {
		f := newUpdaterFixture(t)
		if _, err := f.manager.vendorRequest(ctx, http.MethodHead, ":not-a-url", ""); err == nil {
			t.Fatal("invalid vendor URL accepted")
		}
	})
	t.Run("pinned-etag", func(t *testing.T) {
		f := newUpdaterFixture(t)
		url := cursorArchiveURL(f.versions["cursor"])
		if _, err := f.manager.vendorRequest(ctx, http.MethodGet, url, "\"unexpected\""); err == nil || !strings.Contains(err.Error(), "candidate") {
			t.Fatalf("release download ignored mismatched If-Match: %v", err)
		}
	})
	t.Run("unknown-vendor-origin", func(t *testing.T) {
		f := newUpdaterFixture(t)
		if _, err := f.manager.vendorRequest(ctx, http.MethodGet, "https://unknown.example.invalid/no-release", ""); err == nil || !strings.Contains(err.Error(), "unexpected production registry URL") {
			t.Fatalf("invalid vendor release source accepted: %v", err)
		}
	})
}

type providerArchiveMember struct {
	name string
	kind byte
	link string
	body string
}

func providerArchiveFixture(t *testing.T, members ...providerArchiveMember) string {
	t.Helper()
	var buffer bytes.Buffer
	zip := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(zip)
	for _, m := range members {
		kind := m.kind
		if kind == 0 {
			kind = tar.TypeReg
		}
		h := &tar.Header{Name: m.name, Typeflag: kind, Mode: 0700, Size: int64(len(m.body)), Linkname: m.link}
		if kind != tar.TypeReg {
			h.Size = 0
		}
		if err := writer.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if kind == tar.TypeReg {
			if _, err := writer.Write([]byte(m.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "vendor.tar.gz")
	if err := os.WriteFile(path, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestProviderCoverageVendorArchiveRejectsUnsafeMembers(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name, provider string
		members        []providerArchiveMember
		want           string
	}{
		{"agy-non-regular", "agy", []providerArchiveMember{{name: "antigravity", kind: tar.TypeSymlink, link: "outside"}}, "not a regular file"},
		{"cursor-escape", "cursor", []providerArchiveMember{{name: "other/cli", body: "hello"}}, "escapes its distribution directory"},
		{"cursor-traversal", "cursor", []providerArchiveMember{{name: "dist-package/../../outside", body: "hello"}}, "escapes its distribution directory"},
		{"unsupported-type", "cursor", []providerArchiveMember{{name: "dist-package/cli", kind: tar.TypeChar}}, "unsupported vendor archive entry type"},
		{"symlink-escape", "cursor", []providerArchiveMember{{name: "dist-package/cli", kind: tar.TypeSymlink, link: "../../outside"}}, "symlink escapes"},
		{"duplicate-entry", "cursor", []providerArchiveMember{{name: "dist-package/cli", body: "first"}, {name: "dist-package/cli", body: "second"}}, "file exists"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := providerArchiveFixture(t, tc.members...)
			err := extractVendorArchive(ctx, tc.provider, source, filepath.Join(t.TempDir(), "unpacked"))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("unexpected archive result: %v (want %q)", err, tc.want)
			}
		})
	}
	t.Run("skip-unrelated-agy", func(t *testing.T) {
		source := providerArchiveFixture(t, providerArchiveMember{name: "unrelated", body: "ignored"}, providerArchiveMember{name: "antigravity", body: "real"})
		dest := filepath.Join(t.TempDir(), "unpacked")
		if err := extractVendorArchive(ctx, "agy", source, dest); err != nil {
			t.Fatal(err)
		}
		if body, err := os.ReadFile(filepath.Join(dest, "agy")); err != nil || string(body) != "real" {
			t.Fatalf("AGY artifact = %q, %v", body, err)
		}
		if _, err := os.Stat(filepath.Join(dest, "unrelated")); !os.IsNotExist(err) {
			t.Fatalf("unrelated archive file extracted: %v", err)
		}
	})
	t.Run("canceled", func(t *testing.T) {
		source := providerArchiveFixture(t, providerArchiveMember{name: "dist-package/cli", body: "real"})
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if err := extractVendorArchive(canceled, "cursor", source, filepath.Join(t.TempDir(), "unpacked")); !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled extraction = %v", err)
		}
	})
	t.Run("missing-archive", func(t *testing.T) {
		if err := extractVendorArchive(ctx, "cursor", filepath.Join(t.TempDir(), "absent"), filepath.Join(t.TempDir(), "unpacked")); !os.IsNotExist(err) {
			t.Fatalf("missing archive = %v", err)
		}
	})
	t.Run("invalid-gzip", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "invalid.tar.gz")
		if err := os.WriteFile(path, []byte("not gzip"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := extractVendorArchive(ctx, "cursor", path, filepath.Join(t.TempDir(), "unpacked")); err == nil {
			t.Fatal("invalid gzip accepted")
		}
	})
	t.Run("destination-must-be-new", func(t *testing.T) {
		source := providerArchiveFixture(t, providerArchiveMember{name: "dist-package/cli", body: "real"})
		if err := extractVendorArchive(ctx, "cursor", source, t.TempDir()); err == nil {
			t.Fatal("existing destination accepted")
		}
	})
	t.Run("file-member-cannot-replace-existing", func(t *testing.T) {
		rootPath := t.TempDir()
		root, err := os.OpenRoot(rootPath)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		if err := os.WriteFile(filepath.Join(rootPath, "cli"), []byte("original"), 0600); err != nil {
			t.Fatal(err)
		}
		h := &tar.Header{Name: "cli", Typeflag: tar.TypeReg, Mode: 0700, Size: 1}
		if err := extractVendorMember(root, strings.NewReader("x"), "cli", h); err == nil {
			t.Fatal("archive replaced an existing executable")
		}
		b, err := os.ReadFile(filepath.Join(rootPath, "cli"))
		if err != nil || string(b) != "original" {
			t.Fatalf("existing executable changed: %q %v", b, err)
		}
	})
	t.Run("file-member-cannot-write-short-payload", func(t *testing.T) {
		root, err := os.OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		h := &tar.Header{Name: "cli", Typeflag: tar.TypeReg, Mode: 0700, Size: 5}
		if err := extractVendorMember(root, io.LimitReader(strings.NewReader("x"), 1), "cli", h); !errors.Is(err, io.EOF) {
			t.Fatalf("truncated payload: %v", err)
		}
	})
}

func TestProviderCoveragePinRejectsCorruptStateAndPins(t *testing.T) {
	root := t.TempDir()
	if _, err := PinInventory(root, " "); err == nil || !strings.Contains(err.Error(), "run key") {
		t.Fatalf("blank run key = %v", err)
	}
	if _, err := PinInventory(root, "valid-key"); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("valid-key"))
	path := filepath.Join(root, "pins", hex.EncodeToString(sum[:])+".json")
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PinInventory(root, "valid-key"); err == nil {
		t.Fatal("corrupt pin reused")
	}
	if err := os.WriteFile(path, []byte("null"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := PinInventory(root, "valid-key"); err == nil || !strings.Contains(err.Error(), "JSON object") {
		t.Fatalf("null pin accepted: %v", err)
	}
}

func TestProviderCoverageCorruptCurrentStateBlocksNewPins(t *testing.T) {
	root := t.TempDir()
	statePath := filepath.Join(root, "state.json")
	if err := os.WriteFile(statePath, []byte("null"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadState(root); err == nil || !strings.Contains(err.Error(), "JSON object") {
		t.Fatalf("null state accepted: %v", err)
	}
	if err := os.WriteFile(statePath, []byte(`{"current":{"unknown-cli":{"version":"1.0.0"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadState(root); err == nil || !strings.Contains(err.Error(), "current inventory") {
		t.Fatalf("foreign provider in current inventory accepted: %v", err)
	}
	if _, err := PinInventory(root, "new-run"); err == nil || !strings.Contains(err.Error(), "unknown managed CLI provider") {
		t.Fatalf("corrupt current inventory was snapshotted: %v", err)
	}
	symlink := filepath.Join(t.TempDir(), "root-alias")
	if err := os.Symlink(root, symlink); err != nil {
		t.Fatal(err)
	}
	if _, err := PinInventory(symlink, "new-run"); err == nil {
		t.Fatal("symlink root accepted while preparing new pin")
	}
}
