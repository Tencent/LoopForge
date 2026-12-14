// Package integrations exposes capability discovery without leaking transport
// details, credentials or API endpoints. Operations stay in their own domains.
package integrations

import (
	"context"

	"agentflow/internal/domain"
	"agentflow/internal/tracker"
)

type Catalog struct {
	ProjectID string    `json:"projectId"`
	CanWrite  bool      `json:"canWrite"`
	CanManage bool      `json:"canManage"`
	Services  []Service `json:"services"`
}
type Service struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Configured   bool     `json:"configured"`
	Repositories int      `json:"repositories,omitempty"`
	Capabilities []string `json:"capabilities"`
	WriteEnabled bool     `json:"writeEnabled,omitempty"`
}
type RepositoryIndex interface {
	ProjectProviderCounts(context.Context, string) (map[string]int, error)
}

// ProjectCatalog is a local inventory. A binding is not a health check and
// never authorizes an operation. The write endpoints recheck membership.
func ProjectCatalog(ctx context.Context, store RepositoryIndex, project domain.Project, userID int64, admin bool) (Catalog, error) {
	counts, err := store.ProjectProviderCounts(ctx, project.ID)
	if err != nil {
		return Catalog{}, err
	}
	out := Catalog{ProjectID: project.ID, CanWrite: admin || project.HasWritableMember(userID), CanManage: admin || project.OwnerID == userID}
	for _, spec := range tracker.IssueConnectors() {
		binding := spec.Binding(project, counts[spec.Provider])
		item := Service{ID: spec.Provider, Name: binding.Name, Kind: "tracker", Configured: binding.Configured, WriteEnabled: binding.WriteBack && out.CanWrite}
		if binding.Repository {
			item.Kind = "repository"
			item.Repositories = counts[spec.Provider]
			item.Capabilities = []string{"git", "merge"}
		}
		if spec.Pull {
			item.Capabilities = append(item.Capabilities, "import")
		}
		if spec.Scheduled {
			item.Capabilities = append(item.Capabilities, "schedule")
		}
		if spec.Clarification {
			item.Capabilities = append(item.Capabilities, "comment")
		}
		if spec.WriteBack {
			item.Capabilities = append(item.Capabilities, "fields")
		}
		out.Services = append(out.Services, item)
	}
	n := counts[domain.RepositoryProviderSSH] + counts[domain.RepositoryProviderHTTPS] + counts[domain.RepositoryProviderHTTP]
	out.Services = append(out.Services, Service{ID: "git", Name: "Git", Kind: "repository", Configured: n > 0, Repositories: n, Capabilities: []string{"git"}})
	return out, nil
}
