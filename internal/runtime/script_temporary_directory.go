package runtime

import (
	"crypto/rand"
	"errors"
	"log"
	"os"
	"path/filepath"
)

const scriptTemporaryRoot = "script-tmp"

// WithScriptTemporaryDirectory gives each invocation a disposable directory.
// Scripts opt in by writing intermediates there. The ordinary working
// directory and TMPDIR are still shared with the rest of the workflow.
func WithScriptTemporaryDirectory(workspace string, sandbox Sandbox, command CommandSpec) (CommandSpec, func()) {
	dir, err := EnsureControlDirectory(workspace, scriptTemporaryRoot)
	if err != nil {
		return command, func() {}
	}
	root, rel, err := openWorkspacePath(workspace, dir)
	if err != nil {
		return command, func() {}
	}
	rel = filepath.Join(rel, rand.Text())
	if err := root.Mkdir(rel, 0700); err != nil {
		root.Close()
		return command, func() {}
	}
	path := filepath.Join(root.Name(), rel)
	if sandboxDriver(sandbox) == "docker" {
		path = filepath.Join("/workspace", rel)
	}
	return WithCommandEnvironment(command, map[string]string{"LOOPFORGE_NODE_TMPDIR": path}), func() {
		defer root.Close()
		if err := removeScriptTemporaryTree(root, rel); err != nil {
			log.Printf("remove script temporary directory %s: %v", rel, err)
		}
	}
}

func removeScriptTemporaryTree(root *os.Root, rel string) error {
	err := root.RemoveAll(rel)
	if !errors.Is(err, os.ErrPermission) {
		return err
	}
	info, statErr := root.Lstat(rel)
	if statErr != nil || !info.IsDir() {
		return err
	}
	dir, openErr := root.OpenRoot(rel)
	if openErr != nil {
		return errors.Join(err, openErr)
	}
	defer dir.Close()
	opened, statErr := dir.Stat(".")
	if statErr != nil || !os.SameFile(info, opened) {
		return err
	}
	if modeErr := makeRootDirectoriesOwnerWritable(dir); modeErr != nil {
		return errors.Join(err, modeErr)
	}
	return root.RemoveAll(rel)
}
