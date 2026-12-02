package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

var errWorkspaceOutsideAllowlist = errors.New("工作区路径超出执行机器的目录白名单")

// The machine operator owns this separate file. Online settings may select a
// new default only within these roots, and never change the allowlist itself.
func loadWorkspaceAllowlist(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("read workspace allowlist: %w", err)
	}
	var roots []string
	if err := json.Unmarshal(raw, &roots); err != nil {
		return nil, fmt.Errorf("parse workspace allowlist: %w", err)
	}
	if len(roots) == 0 {
		return nil, errors.New("workspace allowlist must contain at least one absolute directory path")
	}
	for i, root := range roots {
		if !filepath.IsAbs(root) || strings.IndexFunc(root, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("workspace allowlist entry %d must be an absolute directory path", i+1)
		}
		canonical, err := canonicalWorkspaceRoot(filepath.Clean(root))
		if err != nil {
			return nil, fmt.Errorf("resolve workspace allowlist entry %d: %w", i+1, err)
		}
		info, err := os.Stat(canonical)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("check workspace allowlist entry %d: %w", i+1, err)
		}
		if info != nil && !info.IsDir() {
			return nil, fmt.Errorf("workspace allowlist entry %d must be a directory", i+1)
		}
		roots[i] = canonical
	}
	slices.Sort(roots)
	return slices.Compact(roots), nil
}

func (r *workspaceRoots) allows(canonical string) bool {
	if r == nil || len(r.allowed) == 0 {
		return true
	}
	return slices.ContainsFunc(r.allowed, func(root string) bool {
		return workspacePathWithin(root, canonical)
	})
}

// checkAccess applies to Runner-managed workspace roots. Command filesystem
// permissions are controlled separately by the selected sandbox driver.
func (r *workspaceRoots) checkAccess(path string) error {
	if r == nil || len(r.allowed) == 0 {
		return nil
	}
	canonical, err := canonicalWorkspaceRoot(filepath.Clean(path))
	if err != nil || !r.allows(canonical) {
		return errWorkspaceOutsideAllowlist
	}
	return nil
}
