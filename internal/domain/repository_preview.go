package domain

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"path"
	"strconv"
	"strings"
)

const (
	RepositoryPreviewSitesDir = "_loopforge-sites"
	repositoryPreviewBuildDir = ".agentflow/previews"
)

type PreviewRepository struct {
	Name         string `json:"name"`
	WorkspaceDir string `json:"workspaceDir"`
}

// RepositoryPreviewBuild is sent to the machine that holds the checkouts.
// Each attempt stages only its own sites, even when child LOOPs share a workspace.
type RepositoryPreviewBuild struct {
	SourcePath   string              `json:"sourcePath"`
	IndexFile    string              `json:"indexFile"`
	Repositories []PreviewRepository `json:"repositories"`
}

func (r Run) RepositoryPreviewBuild(attempt int) *RepositoryPreviewBuild {
	contract := r.WorkflowSnapshot.Preview
	repos := r.RepositoryContexts()
	if !contract.Static() || len(repos) < 2 || attempt <= 0 {
		return nil
	}
	build := &RepositoryPreviewBuild{
		SourcePath: path.Join(repositoryPreviewBuildDir, repositoryPreviewPrefix(r.ID)+strconv.Itoa(attempt)),
		IndexFile:  contract.Index(),
	}
	for _, repo := range repos {
		name := cmp.Or(strings.TrimSpace(repo.Name), repo.WorkspaceDir, repo.RepositoryID, "工作区")
		build.Repositories = append(build.Repositories, PreviewRepository{Name: name, WorkspaceDir: repo.WorkspaceDir})
	}
	return build
}

func RepositoryPreviewSiteDir(repositoryIndex int) string {
	return fmt.Sprintf("%s/%d", RepositoryPreviewSitesDir, repositoryIndex+1)
}

func (b *RepositoryPreviewBuild) Artifact() ArtifactContract {
	return ArtifactContract{Name: "frontend-preview", Path: path.Join(b.SourcePath, b.IndexFile), Required: true}
}

// BuiltPreviewSource uses the persisted artifact to distinguish repository
// builds from older runs that already produced a single site in SourcePath.
func (r Run) BuiltPreviewSource() string {
	if node := r.Nodes[PreviewBuildNodeID]; node != nil {
		if build := r.RepositoryPreviewBuild(node.Attempt); build != nil {
			artifact := build.Artifact()
			for _, result := range r.Artifacts {
				if result.NodeID == PreviewBuildNodeID && result.Attempt == node.Attempt && result.Name == artifact.Name && result.Path == artifact.Path {
					return build.SourcePath
				}
			}
		}
	}
	if contract := r.WorkflowSnapshot.Preview; contract != nil {
		return contract.SourcePath
	}
	return ""
}

func (p RunPreview) HasRepositorySites() bool {
	if path.Dir(p.SourcePath) != repositoryPreviewBuildDir {
		return false
	}
	attempt, ok := strings.CutPrefix(path.Base(p.SourcePath), repositoryPreviewPrefix(p.RunID))
	n, err := strconv.Atoi(attempt)
	return ok && err == nil && n > 0
}

func repositoryPreviewPrefix(runID string) string {
	sum := sha256.Sum256([]byte(runID))
	return fmt.Sprintf("%x-", sum[:8])
}
