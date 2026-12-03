package domain

import (
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// SanitizeWorkspaceRelPath validates a workspace-relative path the same way
// for every consumer: the preview contract at workflow save/run time and the
// preview finalizer at archive time. Keeping one rule set means a contract
// that is accepted when saved cannot fail later with a surprise error.
//
// The returned path is cleaned. The error describes only the reason; callers
// wrap it with their own context.
func SanitizeWorkspaceRelPath(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", fmt.Errorf("empty path")
	}
	if strings.ContainsRune(value, 0) || !utf8.ValidString(value) {
		return "", fmt.Errorf("invalid encoding")
	}
	if strings.Contains(value, `\`) {
		return "", fmt.Errorf("backslash is not allowed")
	}
	replaced := strings.NewReplacer("%2e", ".", "%2E", ".", "%2f", "/", "%2F", "/", "%5c", "/", "%5C", "/").Replace(value)
	if replaced != value {
		return "", fmt.Errorf("encoded path traversal")
	}
	if path.IsAbs(value) || strings.HasPrefix(value, "/") {
		return "", fmt.Errorf("absolute path")
	}
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return "", fmt.Errorf("path %q escapes the workspace", raw)
		}
	}
	clean := path.Clean(value)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("path %q escapes the workspace", raw)
	}
	for _, part := range strings.Split(clean, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("path %q escapes the workspace", raw)
		}
	}
	return clean, nil
}
