package runtime

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"agentflow/internal/domain"
)

// checkpointFS limits the loose origin refs and their reflogs in a managed
// LOOP checkout to the run's branches. A broad fetch can otherwise add tens
// of thousands of small files and exhaust the checkpoint deadline. Keep the
// index, objects, packed refs, local branches, stash and local reflogs intact.
type checkpointFS struct {
	fs.FS
	root     *os.Root
	children map[string][]string
}

func workspaceCheckpointFS(root *os.Root, repos []domain.RepositoryContext) fs.FS {
	tree := checkpointFS{FS: root.FS(), root: root, children: make(map[string][]string)}
	for _, repo := range repos {
		dir := filepath.ToSlash(repo.WorkspaceDir)
		if dir != "" && !fs.ValidPath(dir) {
			continue
		}
		gitDir := path.Join(dir, ".git")
		info, err := root.Lstat(filepath.FromSlash(path.Join(gitDir, "agentflow-baseline")))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		for _, branch := range []string{repo.BaseBranch, repo.DefaultBranch, repo.IntegrateBranch, repo.WorkBranch} {
			branch = strings.TrimSpace(branch)
			if !domain.ValidGitBranchName(branch) {
				continue
			}
			for _, subdir := range []string{"refs/remotes/origin", "logs/refs/remotes/origin"} {
				parent := path.Join(gitDir, subdir)
				if _, ok := tree.children[parent]; !ok {
					tree.children[parent] = []string{"HEAD"}
					tree.children[path.Join(parent, "HEAD")] = nil
				}
				for part := range strings.SplitSeq(branch, "/") {
					if !slices.Contains(tree.children[parent], part) {
						tree.children[parent] = append(tree.children[parent], part)
					}
					parent = path.Join(parent, part)
					if _, ok := tree.children[parent]; !ok {
						tree.children[parent] = nil
					}
				}
			}
		}
	}
	if len(tree.children) == 0 {
		return tree.FS
	}
	return tree
}

// ReadDir looks up only the requested paths, even when all branches are
// siblings in a single directory. Lstat preserves WalkDir's symlink handling.
func (tree checkpointFS) ReadDir(dir string) ([]fs.DirEntry, error) {
	names, scoped := tree.children[dir]
	if !scoped {
		return fs.ReadDir(tree.FS, dir)
	}
	slices.Sort(names)
	var entries []fs.DirEntry
	for _, name := range names {
		info, err := tree.root.Lstat(filepath.FromSlash(path.Join(dir, name)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		entries = append(entries, fs.FileInfoToDirEntry(info))
	}
	return entries, nil
}
