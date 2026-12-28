package runtime

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Checkpoints exclude execution credentials and reproducible dependency caches.
// A bounded archive that cannot be saved must never authorize workspace deletion.
const WorkspaceCheckpointMaxBytes = 12 << 20

// Inline RPCs retain their original bound. Large archives use bounded chunks
// and disk-backed streams, never one large JSON value or database cell.
const WorkspaceCheckpointArchiveMaxBytes = 512 << 20
const WorkspaceCheckpointChunkBytes = 4 << 20
const workspaceCheckpointExpandedMax = 2 << 30
const checkpointGitOutputMaxBytes = 16 << 20

var checkpointGitIndexTimeout = 15 * time.Second

// checkpointRestoreExcludedNames are path components a restored archive must
// never contain (and never capture, even if committed inside a repository).
var checkpointRestoreExcludedNames = []string{".agentflow"}

// checkpointExcludedNames are reserved for platform state and existing
// dependency caches. Preserve tracked files except checkpointRestoreExcludedNames.
// Ignored build outputs can still be a user's only copy of a file.
var checkpointExcludedNames = append(slices.Clone(checkpointRestoreExcludedNames), "node_modules", ".cache", "__pycache__", ".zvec-grep", ".next")

// WorkspaceDirHasContent reports whether root already holds user or repository
// files on disk. An empty directory or one containing only the platform's
// runtime .agentflow directory holds no user workspace data.
func WorkspaceDirHasContent(root string) (bool, error) {
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("workspace is not a directory")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.Name() == ".agentflow" && entry.IsDir() {
			continue
		}
		return true, nil
	}
	return false, nil
}

func checkpointPathHasComponent(path string, names []string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if slices.Contains(names, part) {
			return true
		}
	}
	return false
}

func checkpointExcluded(path string) bool {
	return checkpointPathHasComponent(path, checkpointExcludedNames)
}

func checkpointRestoreExcluded(path string) bool {
	return checkpointPathHasComponent(path, checkpointRestoreExcludedNames)
}

func checkpointPath(path string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid checkpoint path")
	}
	return clean, nil
}
func CreateWorkspaceCheckpoint(root string) ([]byte, error) {
	return CreateWorkspaceCheckpointContext(context.Background(), root)
}

func CreateWorkspaceCheckpointContext(ctx context.Context, root string) ([]byte, error) {
	var buffer bytes.Buffer
	err := CreateWorkspaceCheckpointToContext(ctx, root, &checkpointBoundedWriter{writer: &buffer, left: WorkspaceCheckpointMaxBytes})
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), err
}

func CreateWorkspaceCheckpointTo(root string, destination io.Writer) error {
	return CreateWorkspaceCheckpointToContext(context.Background(), root, destination)
}

func CreateWorkspaceCheckpointToContext(ctx context.Context, root string, destination io.Writer) error {
	zipped, err := gzip.NewWriterLevel(&checkpointBoundedWriter{writer: destination, left: WorkspaceCheckpointArchiveMaxBytes}, gzip.BestSpeed)
	if err != nil {
		return err
	}
	writer := tar.NewWriter(&checkpointBoundedWriter{writer: zipped, left: workspaceCheckpointExpandedMax})
	err = visitWorkspaceFiles(ctx, root, false, func(header *tar.Header, file *os.File) error {
		if err := writer.WriteHeader(header); err != nil {
			return err
		}
		if file != nil {
			_, err := io.CopyN(writer, file, header.Size)
			return err
		}
		return nil
	})
	closeTar := writer.Close()
	closeZip := zipped.Close()
	if err != nil {
		return err
	}
	if closeTar != nil {
		return closeTar
	}
	if closeZip != nil {
		return closeZip
	}
	return nil
}

// Snapshot capture tolerates transient files. A handoff comparison must not
// authorize returning unchanged work if a file disappeared during inspection.
func visitWorkspaceFiles(ctx context.Context, root string, strict bool, visit func(*tar.Header, *os.File) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	info, err := os.Lstat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("workspace is not a directory")
	}
	base, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer base.Close()
	var expanded int64
	entries := 0
	tracker := &checkpointGitTracker{ctx: ctx, root: root, base: base}
	return fs.WalkDir(base.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) (err error) {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if walkErr != nil {
			if !strict && path != "." && errors.Is(walkErr, fs.ErrNotExist) {
				return nil
			}
			return walkErr
		}
		if path == "." {
			return nil
		}
		if checkpointExcluded(path) {
			if checkpointRestoreExcluded(path) || !tracker.keeps(path, entry.IsDir()) {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
		}
		info, err := entry.Info()
		if !strict && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		var file *os.File
		if info.Mode().IsRegular() {
			if filepath.Base(path) == ".git" {
				return fmt.Errorf("external Git worktree metadata cannot be checkpointed: %s", path)
			}
			// Open before committing a tar header. A watcher can unlink the
			// path between enumeration and copy; an open file remains readable.
			file, err = base.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
			if !strict && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			defer func() {
				if closeErr := file.Close(); err == nil {
					err = closeErr
				}
			}()
			opened, err := file.Stat()
			if err != nil {
				return err
			}
			if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
				return fmt.Errorf("workspace file changed while opening checkpoint entry: %s", path)
			}
			info = opened
		}
		header, err := checkpointEntryHeader(base, path, info)
		if !strict && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		entries++
		if entries > 100000 {
			return fmt.Errorf("workspace checkpoint exceeds file count limit")
		}
		expanded += header.Size
		if expanded > workspaceCheckpointExpandedMax {
			return fmt.Errorf("workspace checkpoint exceeds expanded size limit")
		}
		return visit(header, file)
	})
}

// checkpointEntryHeader builds the tar header for one workspace entry: symlink
// targets are recorded verbatim, entries other than directories, regular files
// and symlinks are rejected, and ownership is cleared so archives do not depend
// on the host's users.
func checkpointEntryHeader(base *os.Root, path string, info fs.FileInfo) (*tar.Header, error) {
	link := ""
	if info.Mode()&os.ModeSymlink != 0 {
		// Links are archived verbatim, including absolute or external targets
		// that a repository checkout can legitimately contain. Rejecting them
		// left such workspaces unsaved and therefore never reclaimed.
		var err error
		link, err = base.Readlink(path)
		if err != nil {
			return nil, err
		}
	} else if !info.IsDir() && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("unsupported checkpoint file: %s", path)
	}
	header, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return nil, err
	}
	header.Name = filepath.ToSlash(path)
	header.Uid = 0
	header.Gid = 0
	header.Uname = ""
	header.Gname = ""
	return header, nil
}

type checkpointGitIndex struct {
	files map[string]bool
	dirs  map[string]bool
}

type checkpointLimitedBuffer struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (b *checkpointLimitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > b.limit {
		b.overflow = true
		return 0, fmt.Errorf("git output exceeds limit")
	}
	return b.buf.Write(p)
}

// checkpointGitTracker lazily indexes Git-tracked files matching
// checkpointExcludedNames per repository inside root, so tracked files (such
// as committed web/*/node_modules assets) survive snapshots while untracked
// dependency installs are still skipped.
type checkpointGitTracker struct {
	ctx       context.Context
	root      string
	base      *os.Root
	repoFlags map[string]bool
	indexes   map[string]*checkpointGitIndex
}

func (t *checkpointGitTracker) keeps(rel string, isDir bool) bool {
	repoRel, ok := t.findRepo(pathpkg.Dir(filepath.ToSlash(rel)))
	if !ok {
		return false
	}
	idx := t.repoIndex(repoRel)
	// A missing index result is not proof that a file is disposable.
	// In particular, never lose a tracked edit on timeout or overflow.
	if idx.files == nil {
		return true
	}
	repoFile := filepath.ToSlash(rel)
	if repoRel != "." {
		repoFile = strings.TrimPrefix(repoFile, repoRel+"/")
	}
	if isDir {
		return idx.dirs[repoFile] || idx.files[repoFile]
	}
	return idx.files[repoFile]
}

func (t *checkpointGitTracker) findRepo(startDir string) (string, bool) {
	if t.repoFlags == nil {
		t.repoFlags = map[string]bool{}
	}
	for dir := pathpkg.Clean(startDir); ; dir = pathpkg.Dir(dir) {
		if isRepo, checked := t.repoFlags[dir]; checked {
			if isRepo {
				return dir, true
			}
		} else {
			gitPath := ".git"
			if dir != "." {
				gitPath = pathpkg.Join(dir, ".git")
			}
			// Submodules and linked worktrees use a regular .git file (already
			// rejected when referencing external metadata), so only
			// self-contained .git directories are indexed here.
			info, err := t.base.Lstat(filepath.FromSlash(gitPath))
			isRepo = err == nil && info.IsDir()
			t.repoFlags[dir] = isRepo
			if isRepo {
				return dir, true
			}
		}
		if dir == "." || dir == "/" || dir == "" {
			return "", false
		}
	}
}

func (t *checkpointGitTracker) repoIndex(repoRel string) *checkpointGitIndex {
	if t.indexes == nil {
		t.indexes = map[string]*checkpointGitIndex{}
	}
	if idx, cached := t.indexes[repoRel]; cached {
		return idx
	}
	idx := &checkpointGitIndex{}
	t.indexes[repoRel] = idx
	if indexInfo, statErr := t.base.Lstat(filepath.FromSlash(pathpkg.Join(repoRel, ".git/index"))); statErr == nil {
		if !indexInfo.Mode().IsRegular() {
			return idx
		}
	} else {
		if os.IsNotExist(statErr) {
			// An initial checkout with no index has no tracked entries.
			idx.files = map[string]bool{}
		}
		return idx
	}
	repoAbs := t.root
	if repoRel != "." {
		repoAbs = filepath.Join(t.root, filepath.FromSlash(repoRel))
	}
	parentCtx := t.ctx
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	cmdCtx, cancel := context.WithTimeout(parentCtx, checkpointGitIndexTimeout)
	defer cancel()
	// Pin git-dir/work-tree and disable executable repo config keys, matching
	// gitwork.checkoutGit so scanning a sandbox-controlled repo stays safe.
	cmd := exec.CommandContext(cmdCtx, "git",
		"--git-dir="+filepath.Join(repoAbs, ".git"),
		"--work-tree="+repoAbs,
		"-c", "safe.directory=*",
		"-c", "core.fsmonitor=",
		"-c", "core.hooksPath="+os.DevNull,
		"-c", "core.pager=cat",
		"-c", "core.editor=true",
		"-c", "core.askPass=",
		"-c", "credential.helper=",
		"ls-files", "-z", "--",
	)
	// Limit output to the paths we might omit. A large unrelated source
	// tree must not exhaust the bounded index reader.
	for _, name := range checkpointExcludedNames {
		if !checkpointRestoreExcluded(name) {
			cmd.Args = append(cmd.Args, ":(glob)**/"+name, ":(glob)**/"+name+"/**")
		}
	}
	cmd.WaitDelay = time.Second
	cmd.Dir = repoAbs
	env := make([]string, 0, len(os.Environ())+7)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_COMMON_DIR", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
			"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS":
			continue
		}
		env = append(env, entry)
	}
	cmd.Env = append(env,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_PAGER=cat",
		"GIT_ASKPASS=",
		"SSH_ASKPASS=",
	)
	out := &checkpointLimitedBuffer{limit: checkpointGitOutputMaxBytes}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil || out.overflow {
		return idx
	}
	idx.files = map[string]bool{}
	idx.dirs = map[string]bool{}
	for _, raw := range bytes.Split(out.buf.Bytes(), []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		p := filepath.ToSlash(string(raw))
		if !checkpointExcluded(p) || checkpointRestoreExcluded(p) {
			continue
		}
		idx.files[p] = true
		for dir := pathpkg.Dir(p); dir != "." && dir != ""; dir = pathpkg.Dir(dir) {
			if idx.dirs[dir] {
				break
			}
			idx.dirs[dir] = true
		}
	}
	return idx
}

func ensureReplaceableWorkspaceTarget(root string) (bool, error) {
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.IsDir() {
		return false, fmt.Errorf("workspace already exists; refusing to overwrite")
	}
	hasContent, err := WorkspaceDirHasContent(root)
	if err != nil {
		return false, err
	}
	if hasContent {
		return false, fmt.Errorf("workspace already exists; refusing to overwrite")
	}
	return true, nil
}

func replaceRestoredWorkspace(stage, root string) error {
	return replaceRestoredWorkspaceWithRaceHook(stage, root, nil)
}

func replaceRestoredWorkspaceWithRaceHook(stage, root string, beforeRename func()) error {
	exists, err := ensureReplaceableWorkspaceTarget(root)
	if err != nil {
		return err
	}
	if !exists {
		return os.Rename(stage, root)
	}
	if beforeRename != nil {
		beforeRename()
	}
	backupParent, err := os.MkdirTemp(filepath.Dir(root), ".workspace-replace-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(backupParent)
	backup := filepath.Join(backupParent, "prev")
	if err := os.Rename(root, backup); err != nil {
		return err
	}
	hasContent, err := WorkspaceDirHasContent(backup)
	if err != nil || hasContent {
		_ = os.Rename(backup, root)
		if err != nil {
			return err
		}
		return fmt.Errorf("workspace already exists; refusing to overwrite")
	}
	if err := os.Rename(stage, root); err != nil {
		_ = os.Rename(backup, root)
		return err
	}
	return nil
}

func RestoreWorkspaceCheckpoint(root string, content []byte) error {
	if len(content) == 0 || len(content) > WorkspaceCheckpointMaxBytes {
		return fmt.Errorf("invalid workspace checkpoint size")
	}
	return RestoreWorkspaceCheckpointFrom(root, bytes.NewReader(content))
}

func RestoreWorkspaceCheckpointFrom(root string, source io.Reader) error {
	return restoreWorkspaceCheckpointFrom(root, source, syncCheckpointFile)
}

func restoreWorkspaceCheckpointFrom(root string, source io.Reader, syncFile func(*os.File) error) error {
	root = filepath.Clean(root)
	if _, err := ensureReplaceableWorkspaceTarget(root); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(root), 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(root), ".workspace-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	base, err := os.OpenRoot(stage)
	if err != nil {
		return err
	}
	defer base.Close()
	files := checkpointFiles{syncFile: syncFile, done: make(chan error, checkpointSyncLimit)}
	directories, err := unpackWorkspaceCheckpoint(base, source, files.submit)
	// Drain even if parsing failed. No staging file may still be pending
	// when we remove the tree, apply final modes or publish it.
	syncErr := files.wait()
	if err != nil {
		return err
	}
	if syncErr != nil {
		return syncErr
	}
	// Restore descendants before their parents can lose search permission.
	slices.SortFunc(directories, func(a, b checkpointDirectory) int {
		return strings.Compare(b.path, a.path)
	})
	applied := 0
	defer func() {
		// If publishing fails, make the private staging tree removable again.
		for _, directory := range slices.Backward(directories[:applied]) {
			_ = base.Chmod(directory.path, 0700)
		}
	}()
	for _, directory := range directories {
		if err := base.Chmod(directory.path, directory.mode); err != nil {
			return err
		}
		applied++
	}
	if err := replaceRestoredWorkspace(stage, root); err != nil {
		return err
	}
	applied = 0
	return nil
}

type checkpointDirectory struct {
	path string
	mode fs.FileMode
}

// A nil finish validates in a throwaway tree. For a restore, finish
// assumes ownership of each completed regular file, including on error.
func unpackWorkspaceCheckpoint(base *os.Root, source io.Reader, finish func(*os.File) error) ([]checkpointDirectory, error) {
	return visitCheckpointArchive(source, func(path string, header *tar.Header, r io.Reader) error {
		return restoreCheckpointEntry(base, path, header, r, finish)
	})
}

func visitCheckpointArchive(source io.Reader, visit func(string, *tar.Header, io.Reader) error) ([]checkpointDirectory, error) {
	compressed := &io.LimitedReader{R: source, N: WorkspaceCheckpointArchiveMaxBytes + 1}
	zipped, err := gzip.NewReader(compressed)
	if err != nil {
		return nil, err
	}
	defer zipped.Close()
	limited := &io.LimitedReader{R: zipped, N: workspaceCheckpointExpandedMax + 1}
	reader := tar.NewReader(limited)
	var expanded int64
	var directories []checkpointDirectory
	seen := map[string]bool{}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		path, err := checkpointPath(header.Name)
		if err != nil {
			return nil, err
		}
		if checkpointRestoreExcluded(path) || seen[path] {
			return nil, fmt.Errorf("invalid checkpoint entry: %s", path)
		}
		if len(seen) >= 100000 {
			return nil, fmt.Errorf("checkpoint exceeds file count limit")
		}
		seen[path] = true
		expanded += header.Size
		if header.Size < 0 || expanded > workspaceCheckpointExpandedMax {
			return nil, fmt.Errorf("checkpoint expanded size exceeds limit")
		}
		if err = visit(path, header, reader); err != nil {
			return nil, err
		}
		if header.Typeflag == tar.TypeDir {
			directories = append(directories, checkpointDirectory{path: path, mode: fs.FileMode(header.Mode) & 0777})
		}
	}
	// Finish validating the gzip checksum before exposing any restored files.
	if _, err = io.Copy(io.Discard, limited); err != nil {
		return nil, err
	}
	if limited.N == 0 || compressed.N == 0 {
		return nil, fmt.Errorf("checkpoint expanded size exceeds limit")
	}
	return directories, nil
}

// restoreCheckpointEntry materializes one validated tar entry at path inside
// the staging root. Regular file content is read from reader, which must be
// positioned at the entry body.
func restoreCheckpointEntry(base *os.Root, path string, header *tar.Header, reader io.Reader, finish func(*os.File) error) error {
	if err := base.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	mode := os.FileMode(header.Mode) & 0777
	switch header.Typeflag {
	case tar.TypeDir:
		// Keep staging writable until every child has been extracted.
		return base.MkdirAll(path, 0700)
	case tar.TypeReg:
		file, err := base.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		if finish == nil {
			// Keep a real, exclusive placeholder so path collisions and symlink
			// checks exactly match restore. Consume all bytes and verify gzip
			// below without writing another copy to the validation directory.
			if err := file.Close(); err != nil {
				return err
			}
			_, err = io.CopyN(io.Discard, reader, header.Size)
			return err
		}
		if _, err = io.CopyN(file, reader, header.Size); err != nil {
			_ = file.Close()
			return err
		}
		return finish(file)
	case tar.TypeSymlink:
		// The target is restored as inert data, exactly like git checkout
		// does. os.Root refuses to traverse any link leaving the staging
		// root, so later entries can never be written through it.
		return base.Symlink(header.Linkname, path)
	default:
		return fmt.Errorf("unsupported checkpoint entry")
	}
}

func EmptyWorkspaceCheckpoint() []byte {
	var buffer bytes.Buffer
	zipped := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(zipped)
	_ = writer.Close()
	_ = zipped.Close()
	return buffer.Bytes()
}

func ValidateWorkspaceCheckpoint(content []byte) error {
	if len(content) == 0 || len(content) > WorkspaceCheckpointMaxBytes {
		return fmt.Errorf("invalid workspace checkpoint size")
	}
	return ValidateWorkspaceCheckpointFrom(bytes.NewReader(content))
}
func ValidateWorkspaceCheckpointFrom(source io.Reader) error {
	temp, err := os.MkdirTemp("", "workspace-checkpoint-validate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	base, err := os.OpenRoot(temp)
	if err != nil {
		return err
	}
	defer base.Close()
	// Validation does not publish the tree, so leave its directories writable
	// for temporary-file cleanup.
	_, err = unpackWorkspaceCheckpoint(base, source, nil)
	return err
}

// Bound both compressed bytes in memory and the complete tar stream, including
// headers/padding. An archive accepted by capture must fit the restore limit.
type checkpointBoundedWriter struct {
	writer io.Writer
	left   int64
}

func (w *checkpointBoundedWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.left {
		return 0, fmt.Errorf("workspace checkpoint exceeds size limit; keep original workspace")
	}
	n, err := w.writer.Write(p)
	w.left -= int64(n)
	return n, err
}

// IsPermanentWorkspaceCheckpointError reports whether a checkpoint capture
// failure comes from a workspace limit or unsupported filesystem metadata that
// retrying unchanged files cannot resolve on its own.
func IsPermanentWorkspaceCheckpointError(message string) bool {
	for _, needle := range []string{
		"runner checkpoint quota exceeded",
		"workspace checkpoint exceeds size limit",
		"workspace checkpoint exceeds expanded size limit",
		"workspace checkpoint exceeds file count limit",
		"external Git worktree metadata cannot be checkpointed",
		"unsupported checkpoint file",
		"git output exceeds limit",
	} {
		if strings.Contains(message, needle) {
			return true
		}
	}
	return false
}
