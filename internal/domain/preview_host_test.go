package domain

import (
	"strings"
	"testing"
)

func TestDefaultPreviewBaseURLAndHostBlocker(t *testing.T) {
	for _, tc := range []struct {
		ip   string
		port int
		want string
	}{
		{"192.0.2.10", 8088, "http://{id}.192-0-2-10.sslip.io:8088"},
		{"192.0.2.10", 80, "http://{id}.192-0-2-10.sslip.io"},
		{"192.0.2.10", 0, "http://{id}.192-0-2-10.sslip.io"},
		{"", 8088, ""},
		{"2001:db8::1", 8088, ""},
	} {
		if got := DefaultPreviewBaseURL(tc.ip, tc.port); got != tc.want {
			t.Errorf("DefaultPreviewBaseURL(%q, %d) = %q, want %q", tc.ip, tc.port, got, tc.want)
		}
	}
	if (Runner{RunnerVersion: RunnerVersionComposePreview}).PreviewHostBlocker() != "" {
		t.Fatal("0.12.0 runner refused")
	}
	if reason := (Runner{RunnerVersion: RunnerVersionFeishu}).PreviewHostBlocker(); !strings.Contains(reason, RunnerVersionComposePreview) {
		t.Fatalf("old runner reason = %q", reason)
	}
}
