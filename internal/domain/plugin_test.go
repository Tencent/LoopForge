package domain

import (
	"strings"
	"testing"
)

func TestPluginManifestContract(t *testing.T) {
	m := PluginManifest{API: PluginAPI, ID: "release-review", Version: "1.2.3-beta.1", Name: "发布检查", UI: "https://reviews.example.com:8443/project"}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "http://example.com", "https:payload", "javascript:alert(1)", "data:text/html,x", "//example.com", "https://user:password@example.com", "https://example.com/foo?token=secret", "https://example.com/#secret", "https://example.com/\n", "https://example.com/%0A", "https://example.com:88888", "https://x\\@evil.test/"} {
		copy := m
		copy.UI = bad
		if copy.Validate() == nil {
			t.Errorf("accepted UI %q", bad)
		}
	}
	for _, bad := range []string{"", "plugin/name", "x?..", "..", "ID", "release review", strings.Repeat("a", 65)} {
		if ValidPluginID(bad) {
			t.Errorf("accepted plugin ID %q", bad)
		}
	}
	for _, bad := range []string{"", "1", "1.2", "01.2.3", "1.2.3-beta..1", "1.0.0/.."} {
		if ValidPluginVersion(bad) {
			t.Errorf("accepted plugin version %q", bad)
		}
	}
	m.UI = ""
	m.MCPServerID = "tools"
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	m.API = "loopforge/v2"
	if m.Validate() == nil {
		t.Fatal("accepted unsupported API")
	}
}
