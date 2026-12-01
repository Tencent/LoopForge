package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Conversation roots live under a trusted configured base. Open each owned
// namespace through an anchored directory handle; reject symlinks and check
// that an opened directory is the one inspected before opening it.
func conversationRootParent(base, relative string, create bool) (*os.Root, string, error) {
	if filepath.IsAbs(relative) || filepath.Clean(relative) != relative || relative == "." {
		return nil, "", fmt.Errorf("invalid conversation path")
	}
	parts := strings.Split(relative, string(filepath.Separator))
	for _, part := range parts {
		if part == ".." || part == "" {
			return nil, "", fmt.Errorf("invalid conversation path")
		}
	}
	if create {
		if err := os.MkdirAll(base, 0700); err != nil {
			return nil, "", err
		}
	}
	dir, err := os.OpenRoot(base)
	if err != nil {
		return nil, "", err
	}
	for _, part := range parts[:len(parts)-1] {
		info, err := dir.Lstat(part)
		if os.IsNotExist(err) && create {
			if err = dir.Mkdir(part, 0700); err == nil || os.IsExist(err) {
				info, err = dir.Lstat(part)
			}
		}
		if err != nil {
			dir.Close()
			return nil, "", err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			dir.Close()
			return nil, "", fmt.Errorf("conversation namespace is not a real directory")
		}
		next, err := dir.OpenRoot(part)
		if err != nil {
			dir.Close()
			return nil, "", err
		}
		opened, err := next.Stat(".")
		dir.Close()
		if err != nil || !os.SameFile(info, opened) {
			next.Close()
			return nil, "", fmt.Errorf("conversation namespace changed")
		}
		dir = next
	}
	return dir, parts[len(parts)-1], nil
}

func EnsureConversationRootAt(base, relative string) error {
	dir, leaf, err := conversationRootParent(base, relative, true)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err = dir.Mkdir(leaf, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := dir.Lstat(leaf)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("conversation root is not a real directory")
	}
	return nil
}

// RemoveConversationRootAt never resolves a namespace symlink, and RemoveAll
// is relative to the opened parent even if that namespace is renamed later.
func RemoveConversationRootAt(base, relative string) error {
	dir, leaf, err := conversationRootParent(base, relative, false)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer dir.Close()
	info, err := dir.Lstat(leaf)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("conversation root is not a real directory")
	}
	return dir.RemoveAll(leaf)
}

type conversationCleanupRoot struct{ base, relative string }
type conversationCleanupRootKey struct{}

func (bound *conversationCleanupRoot) ensure() error {
	if bound == nil {
		return nil
	}
	if err := EnsureConversationRootAt(bound.base, bound.relative); err != nil {
		return NewConversationStateError("检查会话目录", ".", err)
	}
	return nil
}

// WithConversationCleanupRoot binds transient file operations to the Runner's trusted base;
// no path from the wire can supply or replace this anchor.
func WithConversationCleanupRoot(ctx context.Context, base, relative string) context.Context {
	if absolute, err := filepath.Abs(base); err == nil {
		base = absolute
	}
	return context.WithValue(ctx, conversationCleanupRootKey{}, &conversationCleanupRoot{base, relative})
}
