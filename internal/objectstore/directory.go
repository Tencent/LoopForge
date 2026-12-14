package objectstore

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// A directory is an alternative immutable object destination for a single
// host (or a volume shared by all replicas). The bucket and directory must
// never be selected implicitly based on which one happens to be reachable.
func directoryStore(path string) (*Store, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) == "/" {
		return nil, ErrConfig
	}
	path = filepath.Clean(path)
	mode := os.Getenv("AGENTFLOW_OBJECT_MODE")
	if mode != "" && mode != "write" && mode != "drain" {
		return nil, ErrConfig
	}
	limit := int64(1 << 20)
	if raw := os.Getenv("AGENTFLOW_OBJECT_MIN_BYTES"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 1 || n > MaxBytes {
			return nil, ErrConfig
		}
		limit = n
	}
	return &Store{dir: path, prefix: "loopforge", target: Digest([]byte("file\x00" + path))[:24], threshold: limit, drain: mode == "drain"}, nil
}

// Store only opaque tokens below the configured root. os.Root enforces
// confinement even if a parent directory is replaced during an operation.
func (s *Store) openDirectory(create bool) (*os.Root, error) {
	if create {
		if err := os.MkdirAll(s.dir, 0700); err != nil {
			return nil, ErrUnavailable
		}
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, ErrUnavailable
	}
	return root, nil
}
func localName(key string) string { return filepath.FromSlash(strings.TrimPrefix(key, "loopforge/")) }

func (s *Store) putFile(ctx context.Context, key string, data []byte) error {
	root, err := s.openDirectory(true)
	if err != nil {
		return err
	}
	defer root.Close()
	name := localName(key)
	if err := root.MkdirAll(filepath.Dir(name), 0700); err != nil {
		return ErrUnavailable
	}
	// No SQL row refers to this generation until the read-back succeeds.
	// A failed write has its own queued token and cannot replace a prior one.
	out, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return ErrUnavailable
	}
	if err = ctx.Err(); err == nil {
		var n int
		n, err = out.Write(data)
		if n != len(data) && err == nil {
			err = io.ErrShortWrite
		}
	}
	if err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err != nil || closeErr != nil {
		return ErrUnavailable
	}
	parent, err := root.Open(filepath.Dir(name))
	if err != nil {
		return ErrUnavailable
	}
	defer parent.Close()
	if err = parent.Sync(); err != nil {
		return ErrUnavailable
	}
	return nil
}
func (s *Store) readFile(key string) (io.ReadCloser, error) {
	root, err := s.openDirectory(false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	path := localName(key)
	st, err := root.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return nil, ErrUnavailable
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	return f, nil
}
func (s *Store) deleteFile(key string) error {
	root, err := s.openDirectory(false)
	if err != nil {
		return err
	}
	defer root.Close()
	err = root.Remove(localName(key))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ErrUnavailable
	}
	return nil
}
