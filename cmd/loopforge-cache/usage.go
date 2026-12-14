package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"syscall"
)

// Count regular files only. st_blocks measures 512-byte units on supported
// Linux and Darwin hosts. It does not measure exclusive extents on CoW disks.
type size struct {
	Logical   int64 `json:"logicalBytes"`
	Allocated int64 `json:"allocatedBytes"`
}

func (s *size) add(n size) { s.Logical += n.Logical; s.Allocated += n.Allocated }
func (s size) String() string {
	return fmt.Sprintf("%d logical bytes, %d allocated bytes", s.Logical, s.Allocated)
}

type entryUsage struct {
	Name string `json:"name"`
	size
}

type usage struct {
	Total   size            `json:"total"`
	ByKind  map[string]size `json:"byKind"`
	Largest []entryUsage    `json:"largest,omitempty"`
	Skipped int             `json:"skippedEntries"`
}

func (u *usage) print(out io.Writer, title string) {
	if u == nil {
		return
	}
	fmt.Fprintf(out, "%s: %s, skipped %d entries\n", title, u.Total, u.Skipped)
	for _, k := range []string{"git", "dependencies", "build", "other", "mirror", "staging", "metadata"} {
		if n, ok := u.ByKind[k]; ok {
			fmt.Fprintf(out, "  %s: %s\n", k, n)
		}
	}
	for _, e := range u.Largest {
		fmt.Fprintf(out, "  %q: %s\n", e.Name, e.size)
	}
}

// Classes describe likely sources of disk use, never deletion criteria.
// Prefer the outermost recognized component, e.g. node_modules/pkg/dist.
func category(path string, cache bool) string {
	if cache {
		name, _, _ := strings.Cut(path, "/")
		switch {
		case strings.HasSuffix(name, ".git"):
			return "mirror"
		case strings.Contains(name, ".git.tmp-"):
			return "staging"
		default:
			return "metadata"
		}
	}
	for part := range strings.SplitSeq(path, "/") {
		switch part {
		case ".git":
			return "git"
		case "node_modules", ".venv", ".gradle", ".m2", ".npm", ".pnpm-store", "vendor", "__pycache__":
			return "dependencies"
		case "target", "build", "dist", ".next", ".nuxt", "coverage":
			return "build"
		}
	}
	return "other"
}

func measure(ctx context.Context, root string, top int, cache bool) (*usage, error) {
	u := &usage{ByKind: map[string]size{}}
	info, err := os.Lstat(root)
	if cache && errors.Is(err, fs.ErrNotExist) {
		return u, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("report root must be a directory, not a link or file")
	}
	base, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer base.Close()
	opened, err := base.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return nil, fmt.Errorf("report root changed during inspection")
	}
	device := info.Sys().(*syscall.Stat_t).Dev
	seen := make(map[uint64]bool)
	// WalkDir visits top-level entries contiguously in lexical order. Keep only
	// the requested largest entries and inode IDs of multiply linked files.
	var current entryUsage
	compare := func(a, b entryUsage) int {
		if n := cmp.Compare(b.Allocated, a.Allocated); n != 0 {
			return n
		}
		return strings.Compare(a.Name, b.Name)
	}
	flush := func() {
		if top == 0 || current.Name == "" {
			return
		}
		pos, _ := slices.BinarySearchFunc(u.Largest, current, compare)
		if pos < top {
			u.Largest = slices.Insert(u.Largest, pos, current)
			u.Largest = u.Largest[:min(len(u.Largest), top)]
		}
	}
	err = fs.WalkDir(base.FS(), ".", func(path string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if path != "." && errors.Is(walkErr, fs.ErrNotExist) {
				u.Skipped++
				return nil
			}
			return walkErr
		}
		if path == "." {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			u.Skipped++
			return nil
		}
		fi, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			u.Skipped++
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if err != nil {
			return err
		}
		stat := fi.Sys().(*syscall.Stat_t)
		if stat.Dev != device || (!fi.Mode().IsRegular() && !fi.IsDir()) {
			u.Skipped++
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if fi.IsDir() {
			return nil
		}
		if stat.Nlink > 1 {
			if seen[stat.Ino] {
				u.Skipped++
				return nil
			}
			seen[stat.Ino] = true
		}
		n := size{fi.Size(), stat.Blocks * 512}
		u.Total.add(n)
		k := category(path, cache)
		subtotal := u.ByKind[k]
		subtotal.add(n)
		u.ByKind[k] = subtotal
		if top > 0 {
			name, _, _ := strings.Cut(path, "/")
			if current.Name != name {
				flush()
				current = entryUsage{Name: name}
			}
			current.add(n)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	flush()
	return u, nil
}
