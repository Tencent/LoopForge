package tracker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"agentflow/internal/application/trackerpush"
	"agentflow/internal/domain"
)

var (
	ErrPushDisabled   = errors.New("connector is read-only")
	ErrPushConflict   = errors.New("a local or remote change requires review")
	ErrPushFormat     = errors.New("external description cannot be safely round-tripped")
	ErrPushUnverified = trackerpush.ErrUnverified
	ErrPushRejected   = errors.New("remote field change was rejected")
)

type ImportConnector interface {
	Search(context.Context, []string, string) (TrackerPage, error)
}

// FieldConnector binds one server-selected project. Drivers validate identity
// and representable fields. The service handles revisions, leases and read-back.
type FieldConnector interface {
	latest(context.Context, domain.Issue) (fieldSnapshot, error)
	put(context.Context, fieldSnapshot, PushPreview) error
}

type PushPreview = trackerpush.Preview

// Capabilities are derived from the same dispatch table used by scheduled
// pulls, clarification comments and field previews. Runtime authorization
// and the operator's per-project write switch are separate checks.
type IssueConnectorSpec struct {
	Provider      string `json:"provider"`
	Pull          bool   `json:"pull"`
	Scheduled     bool   `json:"scheduled"`
	Clarification bool   `json:"clarification"`
	WriteBack     bool   `json:"writeBack"`
}

type issueDriver struct {
	provider      string
	name          string
	repository    func(*Service, IssueStoreAdapter, domain.Repository) (int, error)
	pool          func(*Service, IssueStoreAdapter) (int, error)
	scheduledPool func(*Service, IssueStoreAdapter, domain.ScheduleJob) (int, []string, error)
	comment       func(*Service, IssueStoreAdapter, domain.Issue, string) error
	writer        func(string) (FieldConnector, error)
	bind          func(string) (ImportConnector, FieldConnector, error)
}

var issueDrivers = [...]issueDriver{
	{provider: "github", name: "GitHub", repository: (*Service).pullGitHubIssues, writer: githubWriter},
	{provider: "gongfeng", name: "工蜂", repository: (*Service).pullGongfengRepository, comment: (*Service).commentGongfeng},
	{provider: "tapd", name: "TAPD", pool: (*Service).pullTAPDStories, scheduledPool: (*Service).scheduledTAPD, comment: (*Service).commentTAPD},
	{provider: "gitlab", name: "GitLab", bind: func(id string) (ImportConnector, FieldConnector, error) {
		c, err := GitLabForProject(id)
		return boundTracker(c, c.WriteBack, err)
	}},
	{provider: "jira", name: "Jira", bind: func(id string) (ImportConnector, FieldConnector, error) {
		c, err := JiraForProject(id)
		return boundTracker(c, c.WriteBack, err)
	}},
}

// Return a writer only when the project mapping explicitly grants it.
// Resolving the reader and writer together avoids inconsistent policy if
// the operator rotates the configuration file during a catalog request.
func boundTracker[T interface {
	ImportConnector
	FieldConnector
}](c T, write bool, err error) (ImportConnector, FieldConnector, error) {
	if err != nil {
		return nil, nil, err
	}
	if !write {
		return c, nil, nil
	}
	return c, c, nil
}

type ProjectBinding struct {
	Name       string
	Repository bool
	Configured bool
	WriteBack  bool
}

// Binding never sends a probe or returns credentials to the caller.
func (spec IssueConnectorSpec) Binding(p domain.Project, repositories int) ProjectBinding {
	d := issueConnector(spec.Provider)
	b := ProjectBinding{Name: d.name, Repository: d.repository != nil}
	switch {
	case d.bind != nil:
		reader, writer, err := d.bind(p.ID)
		b.Configured = err == nil && reader != nil
		b.WriteBack = b.Configured && writer != nil
	case d.repository != nil:
		b.Configured = repositories > 0
		if b.Configured && d.writer != nil {
			writer, err := d.writer(p.ID)
			b.WriteBack = err == nil && writer != nil
		}
	case d.provider == "tapd":
		b.Configured = strings.TrimSpace(p.TAPDWorkspaceID) != ""
	}
	return b
}

func issueConnector(source string) issueDriver {
	for _, d := range issueDrivers {
		if d.provider == source {
			return d
		}
	}
	return issueDriver{}
}

func IssueConnectors() []IssueConnectorSpec {
	out := make([]IssueConnectorSpec, 0, len(issueDrivers))
	for _, d := range issueDrivers {
		out = append(out, IssueConnectorSpec{
			Provider: d.provider, Pull: d.repository != nil || d.pool != nil || d.bind != nil,
			Scheduled: d.repository != nil || d.scheduledPool != nil, Clarification: d.comment != nil, WriteBack: d.bind != nil || d.writer != nil,
		})
	}
	return out
}

func FieldConnectorFor(source, projectID string) (FieldConnector, error) {
	d := issueConnector(source)
	if d.writer != nil {
		return d.writer(projectID)
	}
	if d.bind == nil {
		return nil, ErrPushDisabled
	}
	_, writer, err := d.bind(projectID)
	if err == nil && writer == nil {
		return nil, ErrPushDisabled
	}
	return writer, err
}

func (s *Service) pullGongfengRepository(store IssueStoreAdapter, repo domain.Repository) (int, error) {
	if repo.GongfengProjectID == "" {
		return 0, nil
	}
	client, source, err := s.trackerClientForProject("gongfeng", repo.ProjectID)
	if err != nil {
		return 0, err
	}
	n, err := s.pullGongfengIssues(client, store, repo)
	if err != nil {
		return n, errors.New(s.authError("工蜂", source, err))
	}
	return n, nil
}

func (s *Service) pullRepositories(store IssueStoreAdapter, source, projectID string) (int, error) {
	count := 0
	var last error
	for _, repo := range store.Repositories() {
		if (source != "" && repo.Provider != source) || (projectID != "" && repo.ProjectID != projectID) {
			continue
		}
		driver := issueConnector(repo.Provider)
		if driver.repository == nil {
			continue
		}
		started := time.Now().UTC()
		n, err := driver.repository(s, store, repo)
		if repo.Provider == "github" {
			status, message := "success", fmt.Sprintf("GitHub: imported %d work items", n)
			if err != nil {
				status, message = "failed", err.Error()
			}
			s.addLog(domain.SyncLog{ID: fmt.Sprintf("sync-%d", started.UnixNano()), Direction: "pull", Source: repo.Provider, Action: "sync_issues", Status: status, Message: message, ProjectID: repo.ProjectID, StartedAt: started, FinishedAt: time.Now().UTC()})
		}
		count += n
		if err != nil {
			last = err
		}
	}
	return count, last
}

func (s *Service) scheduledTAPD(store IssueStoreAdapter, job domain.ScheduleJob) (int, []string, error) {
	if strings.TrimSpace(job.TAPDWorkspaceID) == "" || strings.TrimSpace(job.TAPDIterationID) == "" {
		return 0, nil, fmt.Errorf("schedule job needs TAPD workspace and iteration")
	}
	return s.pullScheduledTAPDPool(store, job)
}

func ImportConnectorFor(source, projectID string) (ImportConnector, error) {
	d := issueConnector(source)
	if d.bind == nil {
		return nil, ErrTrackerConfig
	}
	reader, _, err := d.bind(projectID)
	return reader, err
}
