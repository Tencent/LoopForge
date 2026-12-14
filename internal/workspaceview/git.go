package workspaceview

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

type Change struct {
	Path       string `json:"path"`
	Repository string `json:"repository,omitempty"`
	Index      string `json:"index"`
	Worktree   string `json:"worktree"`
}

type Commit struct {
	ID        string   `json:"id"`
	ParentIDs []string `json:"parentIds"`
	Message   string   `json:"message"`
	Author    string   `json:"author"`
	Timestamp int64    `json:"timestamp"`
}

type CommitFile struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

const logLimit = 80

type Root struct{ Path, Label string }

func RepositoryName(label string) string {
	label = strings.TrimSpace(label)
	if label == "" || label == "." {
		return "workspace"
	}
	return label
}

func RepositoryQuery(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "workspace" {
		return ""
	}
	return name
}

func Repositories(root string, repositories []domain.RepositoryContext) []string {
	names := make([]string, 0, 4)
	seen := map[string]bool{}
	for _, repository := range Roots(root, repositories) {
		if _, err := os.Stat(filepath.Join(repository.Path, ".git")); err != nil {
			continue
		}
		name := RepositoryName(repository.Label)
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

func Roots(root string, repositories []domain.RepositoryContext) []Root {
	if len(repositories) == 0 {
		return []Root{{Path: root}}
	}
	result := make([]Root, 0, len(repositories))
	for _, repository := range repositories {
		dir := filepath.Clean(filepath.FromSlash(repository.WorkspaceDir))
		if dir == "." {
			dir = ""
		}
		if dir == ".." || strings.HasPrefix(dir, ".."+string(filepath.Separator)) {
			continue
		}
		result = append(result, Root{Path: filepath.Join(root, dir), Label: filepath.ToSlash(dir)})
	}
	return result
}

func Changes(ctx context.Context, root string, repositories []domain.RepositoryContext) ([]Change, string) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	changes := []Change{}
	for _, repository := range Roots(root, repositories) {
		if _, err := os.Stat(filepath.Join(repository.Path, ".git")); err != nil {
			continue
		}
		out, err := gitwork.ReadWorkspaceGit(ctx, repository.Path, "status", "--porcelain=v1", "-z", "--untracked-files=all")
		if err != nil {
			return changes, "Git 状态读取失败"
		}
		items := bytes.Split(out, []byte{0})
		for i := 0; i < len(items); i++ {
			item := items[i]
			if len(item) < 4 {
				continue
			}
			// In porcelain -z a rename or copy consumes two records even when
			// its destination is excluded from the view.
			if item[0] == 'R' || item[0] == 'C' || item[1] == 'R' || item[1] == 'C' {
				i++
			}
			path := filepath.ToSlash(filepath.Join(repository.Label, string(item[3:])))
			if !Sensitive(path) {
				changes = append(changes, Change{Path: path, Repository: RepositoryName(repository.Label), Index: string(item[0]), Worktree: string(item[1])})
			}
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes, ""
}

func Diff(ctx context.Context, root string, repositories []domain.RepositoryContext, raw string) (string, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw != "" {
		if _, _, err := Resolve(root, raw, false); err != nil {
			return "", false, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var combined bytes.Buffer
	for _, repository := range Roots(root, repositories) {
		if _, err := os.Stat(filepath.Join(repository.Path, ".git")); err != nil {
			continue
		}
		rel := raw
		if repository.Label != "" {
			prefix := strings.TrimSuffix(repository.Label, "/") + "/"
			if raw != "" && !strings.HasPrefix(raw, prefix) {
				continue
			}
			rel = strings.TrimPrefix(raw, prefix)
		}
		// Browsing must never take .git/index.lock: a concurrent preparation
		// or commit would otherwise fail with "index.lock: File exists".
		args := gitwork.WorkspaceDiffArgs(repository.Label, rel)
		out, err := gitwork.ReadWorkspaceGit(ctx, repository.Path, args...)
		if err != nil {
			return "", false, fmt.Errorf("read git diff: %w", err)
		}
		combined.Write(out)
		if combined.Len() > FileLimit {
			return combined.String()[:FileLimit], true, nil
		}
	}
	return combined.String(), false, nil
}

func BaseFile(ctx context.Context, root string, repositories []domain.RepositoryContext, raw string) (string, bool, error) {
	_, workspaceRel, err := Resolve(root, raw, false)
	if err != nil {
		return "", false, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, repository := range Roots(root, repositories) {
		rel := workspaceRel
		if repository.Label != "" {
			prefix := strings.TrimSuffix(repository.Label, "/") + "/"
			if !strings.HasPrefix(filepath.ToSlash(workspaceRel), prefix) {
				continue
			}
			rel = strings.TrimPrefix(filepath.ToSlash(workspaceRel), prefix)
		}
		if _, err := os.Stat(filepath.Join(repository.Path, ".git")); err != nil {
			continue
		}
		// The base is HEAD's blob. A path HEAD never had (untracked, or
		// registered with `git add -N` by a node) has an empty base.
		if _, err := gitwork.ReadWorkspaceGit(ctx, repository.Path, "cat-file", "-e", "HEAD:"+filepath.ToSlash(rel)); err != nil {
			return "", false, nil
		}
		out, err := gitwork.ReadWorkspaceGit(ctx, repository.Path, "show", "HEAD:"+filepath.ToSlash(rel))
		if err != nil {
			return "", false, fmt.Errorf("read base file: %w", err)
		}
		if len(out) > FileLimit {
			return string(out[:FileLimit]), true, nil
		}
		if bytes.IndexByte(out, 0) >= 0 {
			return "", false, fmt.Errorf("binary files cannot be previewed")
		}
		return string(out), false, nil
	}
	return "", false, nil
}

func ObjectID(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 7 || len(raw) > 64 {
		return "", false
	}
	for _, r := range raw {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' {
			continue
		}
		return "", false
	}
	return raw, true
}

func FindRepository(root string, repositories []domain.RepositoryContext, name string) (path, label string, ok bool) {
	name = RepositoryQuery(name)
	roots := Roots(root, repositories)
	if name == "" {
		for _, repository := range roots {
			if repository.Label == "" {
				return repository.Path, repository.Label, true
			}
		}
		if len(roots) == 1 {
			return roots[0].Path, roots[0].Label, true
		}
		return "", "", false
	}
	for _, repository := range roots {
		if repository.Label == name {
			return repository.Path, repository.Label, true
		}
	}
	return "", "", false
}

func Log(ctx context.Context, root string, repositories []domain.RepositoryContext, name string) (map[string]any, error) {
	path, label, ok := FindRepository(root, repositories, name)
	if !ok {
		return nil, fmt.Errorf("repository not found")
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		return map[string]any{"repository": label, "branch": "", "head": "", "commits": []Commit{}}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	branchOut, _ := gitwork.ReadWorkspaceGit(ctx, path, "rev-parse", "--abbrev-ref", "HEAD")
	headOut, _ := gitwork.ReadWorkspaceGit(ctx, path, "rev-parse", "HEAD")
	out, err := gitwork.ReadWorkspaceGit(ctx, path, "log", "-n", strconv.Itoa(logLimit), "--format=%H%x1f%P%x1f%s%x1f%an%x1f%at")
	if err != nil {
		return map[string]any{"repository": label, "branch": strings.TrimSpace(string(branchOut)), "head": strings.TrimSpace(string(headOut)), "commits": []Commit{}}, nil
	}
	commits := []Commit{}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\x1f")
		if len(parts) < 5 {
			continue
		}
		parents := append([]string{}, strings.Fields(parts[1])...)
		unix, _ := strconv.ParseInt(strings.TrimSpace(parts[4]), 10, 64)
		commits = append(commits, Commit{
			ID: strings.TrimSpace(parts[0]), ParentIDs: parents, Message: parts[2], Author: parts[3], Timestamp: unix * 1000,
		})
	}
	return map[string]any{"repository": label, "branch": strings.TrimSpace(string(branchOut)), "head": strings.TrimSpace(string(headOut)), "commits": commits}, nil
}

func CommitFiles(ctx context.Context, root string, repositories []domain.RepositoryContext, name, id string) ([]CommitFile, error) {
	commit, ok := ObjectID(id)
	if !ok {
		return nil, fmt.Errorf("invalid commit id")
	}
	path, label, found := FindRepository(root, repositories, name)
	if !found {
		return nil, fmt.Errorf("repository not found")
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); err != nil {
		return []CommitFile{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := gitwork.ReadWorkspaceGit(ctx, path, "diff-tree", "--no-commit-id", "--name-status", "-r", "--root", "--no-renames", "-z", commit)
	if err != nil {
		return nil, fmt.Errorf("read commit files: %w", err)
	}
	items := bytes.Split(out, []byte{0})
	files := []CommitFile{}
	for i := 0; i+1 < len(items); i += 2 {
		status := strings.TrimSpace(string(items[i]))
		rel := strings.TrimSpace(string(items[i+1]))
		if status == "" || rel == "" {
			continue
		}
		full := filepath.ToSlash(filepath.Join(label, rel))
		if Sensitive(full) {
			continue
		}
		files = append(files, CommitFile{Path: full, Status: string(status[0])})
	}
	return files, nil
}

func GitBlob(ctx context.Context, root string, repositories []domain.RepositoryContext, raw, ref string) (string, int64, error) {
	object, ok := ObjectID(ref)
	if !ok {
		return "", 0, fmt.Errorf("invalid git ref")
	}
	rel, err := LogicalPath(raw)
	if err != nil {
		return "", 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	for _, repository := range Roots(root, repositories) {
		fileRel := rel
		if repository.Label != "" {
			prefix := strings.TrimSuffix(repository.Label, "/") + "/"
			if !strings.HasPrefix(rel, prefix) && rel != repository.Label {
				continue
			}
			fileRel = strings.TrimPrefix(rel, prefix)
		}
		if _, err := os.Stat(filepath.Join(repository.Path, ".git")); err != nil {
			continue
		}
		out, err := gitwork.ReadWorkspaceGit(ctx, repository.Path, "show", object+":"+fileRel)
		if err != nil {
			return "", 0, nil
		}
		if len(out) > FileLimit {
			return string(out[:FileLimit]), int64(FileLimit), nil
		}
		if bytes.IndexByte(out, 0) >= 0 {
			return "", 0, fmt.Errorf("binary files cannot be previewed")
		}
		return string(out), int64(len(out)), nil
	}
	return "", 0, nil
}
