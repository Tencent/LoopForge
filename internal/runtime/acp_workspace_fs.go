package runtime

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

const (
	acpWorkspaceMaxText  = 1 << 20
	acpWorkspaceMaxFiles = 4096
)

var (
	ErrACPWorkspaceDenied       = errors.New("ACP workspace request denied")
	ErrACPWorkspaceFileNotFound = errors.New("ACP workspace file not found")
	ErrACPWorkspaceConflict     = errors.New("ACP workspace file changed or not read; read it again")
)

// ACPWorkspaceFileBroker is a session-bound filesystem client for an agent
// running in a private directory, not the real workspace. It must be created
// only with a trusted workspace root and held under the platform's exclusive
// workspace execution lease that excludes external filesystem mutation, with
// no untrusted nested mounts. Do not grant a terminal concurrently with these
// operations until the terminal's isolation and lease are independently proven.
type ACPWorkspaceFileBroker struct {
	root          *os.Root
	agentRoot     string
	agentRealRoot string
	sessionID     string
	mu            sync.Mutex
	versions      map[string]string
}

func NewACPWorkspaceFileBroker(workspace, agentRoot, sessionID string) (*ACPWorkspaceFileBroker, error) {
	if !filepath.IsAbs(workspace) || !filepath.IsAbs(agentRoot) || strings.TrimSpace(sessionID) == "" || len(sessionID) > 128 {
		return nil, ErrACPWorkspaceDenied
	}
	workspace, agentRoot = filepath.Clean(workspace), filepath.Clean(agentRoot)
	realWorkspace, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return nil, ErrACPWorkspaceDenied
	}
	realAgent, err := filepath.EvalSymlinks(agentRoot)
	if err != nil || acpPathWithin(realWorkspace, realAgent) || acpPathWithin(realAgent, realWorkspace) {
		return nil, ErrACPWorkspaceDenied
	}
	agentInfo, err := os.Stat(realAgent)
	if err != nil || !agentInfo.IsDir() {
		return nil, ErrACPWorkspaceDenied
	}
	root, err := os.OpenRoot(realWorkspace)
	if err != nil {
		return nil, ErrACPWorkspaceDenied
	}
	info, err := root.Stat(".")
	if err != nil || acpAncestorIdentity(info, realAgent) || acpAncestorIdentity(agentInfo, realWorkspace) {
		root.Close()
		return nil, ErrACPWorkspaceDenied
	}
	return &ACPWorkspaceFileBroker{root: root, agentRoot: agentRoot, agentRealRoot: realAgent, sessionID: sessionID, versions: make(map[string]string)}, nil
}

// Compare filesystem identities as well as strings: macOS volumes may
// resolve case- or normalization-equivalent paths to the same directory.
func acpAncestorIdentity(info os.FileInfo, path string) bool {
	for {
		other, err := os.Stat(path)
		if err != nil || os.SameFile(info, other) {
			return true
		}
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		path = parent
	}
}

func acpPathWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (b *ACPWorkspaceFileBroker) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.root == nil {
		return nil
	}
	err := b.root.Close()
	b.root = nil
	return err
}

// Handle implements only the two ACP text-file operations. No host commands,
// arbitrary environment, project hooks, file deletion or binary reads are
// accepted. Translate ErrACPWorkspaceFileNotFound to ACP ResourceNotFound.
func (b *ACPWorkspaceFileBroker) Handle(method string, raw json.RawMessage) (map[string]any, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.root == nil || len(raw) > 6*acpWorkspaceMaxText+8192 || !json.Valid(raw) {
		return nil, ErrACPWorkspaceDenied
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	switch method {
	case "fs/read_text_file":
		var req struct {
			SessionID string          `json:"sessionId"`
			Path      string          `json:"path"`
			Line      *int            `json:"line"`
			Limit     *int            `json:"limit"`
			Meta      json.RawMessage `json:"_meta"`
		}
		if decoder.Decode(&req) != nil || req.SessionID != b.sessionID ||
			(req.Line != nil && (*req.Line < 1 || *req.Line > acpWorkspaceMaxText+1)) ||
			(req.Limit != nil && (*req.Limit < 0 || *req.Limit > acpWorkspaceMaxText+1)) {
			return nil, ErrACPWorkspaceDenied
		}
		path, err := b.relativePath(req.Path)
		if err != nil {
			return nil, err
		}
		content, _, err := b.readFile(path)
		if err != nil {
			return nil, err
		}
		// An existence probe reveals no content and does not authorize an overwrite.
		if req.Limit != nil && *req.Limit == 0 {
			return map[string]any{"content": ""}, nil
		}
		whole := content
		start := 0
		if req.Line != nil {
			start = *req.Line - 1
		}
		if start != 0 || req.Limit != nil {
			lines := strings.SplitAfter(content, "\n")
			start = min(start, len(lines))
			end := len(lines)
			if req.Limit != nil {
				end = min(end, start+*req.Limit)
			}
			content = strings.Join(lines[start:end], "")
		}
		// A nonempty slice (or a genuinely empty file) may authorize a
		// version-checked edit. An out-of-range read may not.
		if content != "" || (whole == "" && start == 0) {
			if err = b.remember(path, whole); err != nil {
				return nil, err
			}
		}
		return map[string]any{"content": content}, nil
	case "fs/write_text_file":
		var req struct {
			SessionID string          `json:"sessionId"`
			Path      string          `json:"path"`
			Content   *string         `json:"content"`
			Meta      json.RawMessage `json:"_meta"`
		}
		if decoder.Decode(&req) != nil || req.SessionID != b.sessionID || req.Content == nil || !acpWorkspaceText(*req.Content) {
			return nil, ErrACPWorkspaceDenied
		}
		path, err := b.relativePath(req.Path)
		if err != nil {
			return nil, err
		}
		if err = b.writeFile(path, *req.Content); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	default:
		return nil, ErrACPWorkspaceDenied
	}
}

func acpWorkspaceText(s string) bool {
	return len(s) <= acpWorkspaceMaxText && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func (b *ACPWorkspaceFileBroker) relativePath(path string) (string, error) {
	if path == "" || len(path) > 4096 || strings.ContainsAny(path, "\\\x00") {
		return "", ErrACPWorkspaceDenied
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".." {
			return "", ErrACPWorkspaceDenied
		}
	}
	rel := path
	if filepath.IsAbs(path) {
		root := b.agentRoot
		if !acpPathWithin(root, path) {
			root = b.agentRealRoot
		}
		if !acpPathWithin(root, path) {
			return "", ErrACPWorkspaceDenied
		}
		var err error
		rel, err = filepath.Rel(root, path)
		if err != nil {
			return "", ErrACPWorkspaceDenied
		}
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || strings.HasPrefix(part, ".") {
			return "", ErrACPWorkspaceDenied
		}
	}
	return rel, nil
}

// Walk directories using directory descriptors, never a path that can follow
// a symlink between a check and open. The exclusive workspace lease must also
// prevent external rename/mutation of these directories during the turn.
func (b *ACPWorkspaceFileBroker) openParent(path string) (*os.File, string, error) {
	parent, err := b.root.Open(".")
	if err != nil {
		return nil, "", ErrACPWorkspaceDenied
	}
	parts := strings.Split(filepath.ToSlash(path), "/")
	for _, part := range parts[:len(parts)-1] {
		fd, err := unix.Openat(int(parent.Fd()), part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		parent.Close()
		if errors.Is(err, unix.ENOENT) {
			return nil, "", ErrACPWorkspaceFileNotFound
		}
		if err != nil {
			return nil, "", ErrACPWorkspaceDenied
		}
		parent = os.NewFile(uintptr(fd), part)
	}
	return parent, parts[len(parts)-1], nil
}

func acpPlainFile(info os.FileInfo) bool {
	if !info.Mode().IsRegular() || info.Size() > acpWorkspaceMaxText {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}

func (b *ACPWorkspaceFileBroker) readFile(path string) (string, os.FileInfo, error) {
	parent, name, err := b.openParent(path)
	if err != nil {
		return "", nil, err
	}
	defer parent.Close()
	return readACPFileAt(parent, name)
}

func readACPFileAt(parent *os.File, name string) (string, os.FileInfo, error) {
	fd := int(parent.Fd())
	var before unix.Stat_t
	err := unix.Fstatat(fd, name, &before, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return "", nil, ErrACPWorkspaceFileNotFound
	}
	if err != nil || before.Mode&unix.S_IFMT != unix.S_IFREG || before.Size > acpWorkspaceMaxText || before.Nlink != 1 {
		return "", nil, ErrACPWorkspaceDenied
	}
	// No-follow final component, nonblocking open to avoid a raced FIFO,
	// and compare the opened inode before reading a single byte.
	readFD, err := unix.Openat(fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", nil, ErrACPWorkspaceDenied
	}
	f := os.NewFile(uintptr(readFD), name)
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !acpPlainFile(opened) {
		return "", nil, ErrACPWorkspaceDenied
	}
	stat := opened.Sys().(*syscall.Stat_t)
	if uint64(stat.Dev) != uint64(before.Dev) || uint64(stat.Ino) != uint64(before.Ino) {
		return "", nil, ErrACPWorkspaceDenied
	}
	data, err := io.ReadAll(io.LimitReader(f, acpWorkspaceMaxText+1))
	if err != nil || !acpWorkspaceText(string(data)) {
		return "", nil, ErrACPWorkspaceDenied
	}
	return string(data), opened, nil
}

func writeACPFileAt(parent *os.File, name, content string, mode os.FileMode, preserveMode bool) error {
	// New files must honor the Runner's umask. Replacement files are
	// private until complete, then recover the original mode.
	createMode := mode
	if preserveMode {
		createMode = 0600
	}
	fd, err := unix.Openat(int(parent.Fd()), name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, uint32(createMode))
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), name)
	_, err = f.WriteString(content)
	if err == nil && preserveMode {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = unix.Unlinkat(int(parent.Fd()), name, 0)
	}
	return err
}

func (b *ACPWorkspaceFileBroker) remember(path, content string) error {
	if _, ok := b.versions[path]; !ok && len(b.versions) >= acpWorkspaceMaxFiles {
		return ErrACPWorkspaceDenied
	}
	b.versions[path] = WorkspaceContentSHA(content)
	return nil
}

func (b *ACPWorkspaceFileBroker) writeFile(path, content string) error {
	parent, name, err := b.openParent(path)
	if err != nil {
		return err
	}
	defer parent.Close()
	old, info, err := readACPFileAt(parent, name)
	if errors.Is(err, ErrACPWorkspaceFileNotFound) {
		// Only create if still absent. A previously-read file that has
		// disappeared is a conflict, not permission to resurrect it.
		if _, known := b.versions[path]; known {
			return ErrACPWorkspaceConflict
		}
		if len(b.versions) >= acpWorkspaceMaxFiles {
			return ErrACPWorkspaceDenied
		}
		if err := writeACPFileAt(parent, name, content, 0644, false); err != nil {
			return ErrACPWorkspaceConflict
		}
		return b.remember(path, content)
	}
	if err != nil {
		return err
	}
	if b.versions[path] != WorkspaceContentSHA(old) {
		return ErrACPWorkspaceConflict
	}
	// Temporary file, recheck and atomic rename all use the same pinned
	// directory descriptor. The execution lease excludes concurrent writers;
	// no filesystem rename provides a CAS against arbitrary external writers.
	tmp := ".lf-acp-edit-" + rand.Text()
	if err := writeACPFileAt(parent, tmp, content, info.Mode().Perm(), true); err != nil {
		return ErrACPWorkspaceDenied
	}
	defer unix.Unlinkat(int(parent.Fd()), tmp, 0)
	current, latest, err := readACPFileAt(parent, name)
	if err != nil || !os.SameFile(info, latest) || current != old {
		return ErrACPWorkspaceConflict
	}
	if err = unix.Renameat(int(parent.Fd()), tmp, int(parent.Fd()), name); err != nil {
		return ErrACPWorkspaceDenied
	}
	return b.remember(path, content)
}
