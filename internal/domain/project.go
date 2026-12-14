package domain

import (
	"fmt"
	"strings"
	"time"

	"agentflow/internal/config"
)

// NormalizeProjectKey canonicalizes the requirement prefix. An empty or
// all-whitespace key falls back to the project id, matching the historical
// default, so requirement references never render as "-12".
func NormalizeProjectKey(key, id string) string {
	key = strings.ToUpper(strings.TrimSpace(key))
	if key == "" {
		return strings.ToUpper(strings.TrimSpace(id))
	}
	return key
}

// MaxProjectKeyLength matches the width of projects.project_key
// (varchar(64)). The key is the display prefix of a project's requirements,
// not part of an API path, so only its storage width constrains it.
const MaxProjectKeyLength = 64

type Project struct {
	BusinessDomainID string `json:"businessDomainId,omitempty"`
	ID               string `json:"id"`
	Key              string `json:"key"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Color            string `json:"color"`
	WorkflowID       string `json:"workflowId,omitempty"`
	// SOPPlaybooks are named requirement combos (e.g. 完整需求 / 仅后端).
	// A requirement picks one; it does not inherit a single project-wide chain.
	SOPPlaybooks []SOPPlaybook `json:"sopPlaybooks,omitempty"`
	// SOPBindings is the legacy single playbook. Empty SOPPlaybooks still
	// expose it as the default combo so old projects keep working.
	SOPBindings             []IssueSOPBinding `json:"sopBindings,omitempty"`
	DefaultRepositoryID     string            `json:"defaultRepositoryId,omitempty"`
	DefaultSandboxProfileID string            `json:"defaultSandboxProfileId,omitempty"`
	OwnerID                 int64             `json:"ownerId,omitempty"`
	Members                 []ProjectMember   `json:"members,omitempty"`
	// MembersVersion is an opaque snapshot token for replacing the member list.
	MembersVersion  string              `json:"membersVersion,omitempty"`
	RunEval         RunEvalPolicy       `json:"runEval,omitempty"`
	SOPDetection    *SOPDetectionConfig `json:"sopDetection,omitempty"`
	EvolutionBudget *EvoBudgetConfig    `json:"evolutionBudget,omitempty"`
	// Deprecated project-level credential fields are kept only so old payloads
	// can be decoded and scrubbed by the schema migration.
	GitToken                     string    `json:"-"`
	GitHubCredentialConfigured   bool      `json:"-"`
	CodeBuddyAPIKey              string    `json:"-"`
	CodeBuddyAPIKeyConfigured    bool      `json:"-"`
	CodeBuddyInternetEnvironment string    `json:"-"`
	TAPDWorkspaceID              string    `json:"tapdWorkspaceId,omitempty"`
	TAPDIterationID              string    `json:"tapdIterationId,omitempty"`
	CreatedAt                    time.Time `json:"createdAt,omitzero"`
	UpdatedAt                    time.Time `json:"updatedAt,omitzero"`
	// ArchivedAt marks a deleted project. It is hidden from project lists and
	// syncs but its requirements, runs and settings are kept so it can be
	// restored; the id stays taken.
	ArchivedAt *time.Time `json:"archivedAt,omitempty"`
	ArchivedBy int64      `json:"archivedBy,omitempty"`
	// Restricted is set only in directory/discovery listings (e.g. GET /api/projects?scope=all)
	// for projects the caller has not joined yet; sensitive project details are stripped.
	Restricted bool `json:"restricted,omitempty"`
}

func PublicProject(p Project) Project {
	p.GitToken = ""
	p.GitHubCredentialConfigured = false
	p.CodeBuddyAPIKey = ""
	p.CodeBuddyAPIKeyConfigured = false
	p.SOPDetection = nil // RSI exposes only the public detection controls.
	p.Restricted = false
	return p
}

// PublicProjectSummary returns the minimal card fields needed to discover and
// request to join a project without exposing description, members,
// repositories, SOPs, or tracker configuration to non-members.
func PublicProjectSummary(p Project) Project {
	return Project{
		ID:         p.ID,
		Key:        p.Key,
		Name:       p.Name,
		Color:      p.Color,
		OwnerID:    p.OwnerID,
		Restricted: true,
	}
}

func PublicProjects(items []Project) []Project {
	out := make([]Project, len(items))
	for i, p := range items {
		out[i] = PublicProject(p)
	}
	return out
}

type ProjectMember struct {
	UserID int64  `json:"userId"`
	Role   string `json:"role"` // maintainer, member, viewer
}

const (
	ProjectRoleMaintainer = "maintainer"
	ProjectRoleMember     = "member"
	ProjectRoleViewer     = "viewer"
)

// NormalizeProjectMemberRole maps an empty role to member and reports whether
// the role is one of maintainer, member or viewer.
func NormalizeProjectMemberRole(role string) (string, bool) {
	switch r := strings.ToLower(strings.TrimSpace(role)); r {
	case "":
		return ProjectRoleMember, true
	case ProjectRoleMaintainer, ProjectRoleMember, ProjectRoleViewer:
		return r, true
	default:
		return r, false
	}
}

// HasMember checks explicit project membership, including the owner and viewer role.
func (p Project) HasMember(userID int64) bool {
	if userID <= 0 {
		return false
	}
	if p.OwnerID == userID {
		return true
	}
	for _, member := range p.Members {
		if member.UserID == userID {
			return true
		}
	}
	return false
}

// HasWritableMember checks explicit project membership, including the owner.
func (p Project) HasWritableMember(userID int64) bool {
	if userID <= 0 {
		return false
	}
	if p.OwnerID == userID {
		return true
	}
	for _, member := range p.Members {
		if member.UserID == userID && !strings.EqualFold(strings.TrimSpace(member.Role), ProjectRoleViewer) {
			return true
		}
	}
	return false
}

// RepositoryProviderSSH uses Git transport only; it has no hosting API adapter.
const RepositoryProviderSSH = "ssh"

// RepositoryProviderHTTPS uses Git transport without a hosting API adapter.
const RepositoryProviderHTTPS = "https"

// RepositoryProviderHTTP uses plaintext Git transport without a hosting API adapter.
const RepositoryProviderHTTP = "http"

func GitOnlyRepositoryProvider(provider string) bool {
	return provider == RepositoryProviderSSH || provider == RepositoryProviderHTTPS || provider == RepositoryProviderHTTP
}

type Repository struct {
	ID                         string    `json:"id"`
	ProjectID                  string    `json:"projectId"`
	Provider                   string    `json:"provider"`
	Name                       string    `json:"name"`
	GongfengProjectID          string    `json:"gongfengProjectId"`
	WebURL                     string    `json:"webUrl,omitempty"`
	CloneURL                   string    `json:"cloneUrl,omitempty"`
	DefaultBranch              string    `json:"defaultBranch"`
	LocalPath                  string    `json:"localPath,omitempty"`
	GitToken                   string    `json:"-"` // deprecated; credentials belong to users
	GitHubCredentialConfigured bool      `json:"-"`
	PipelineProjectID          int       `json:"pipelineProjectId,omitempty"`
	PipelineDefID              int       `json:"pipelineDefId,omitempty"`
	PipelineURLPattern         string    `json:"pipelineUrlPattern,omitempty"`
	IntegrateBranch            string    `json:"integrateBranch,omitempty"`
	CreatedAt                  time.Time `json:"createdAt"`
	UpdatedAt                  time.Time `json:"updatedAt"`

	WorkBranchNaming *WorkBranchNaming `json:"workBranchNaming,omitempty"`
	// PreferredSandboxID applies to LOOPs that select their sandbox automatically.
	PreferredSandboxID string `json:"preferredSandboxId,omitempty"`
}

// PublicRepository strips the git token for API responses. Clone/push still
// reads the live Studio record; run snapshots never copy GitToken.
func PublicRepository(r Repository) Repository {
	r.GitHubCredentialConfigured = false
	r.GitToken = ""
	// Rows saved before credentials were rejected may still embed them.
	r.CloneURL = StripURLCredentials(r.CloneURL)
	r.WebURL = StripURLCredentials(r.WebURL)
	return r
}

// PublicRepositoryContext drops URL credentials from a run or task snapshot
// shown to readers; the stored snapshot keeps them so legacy clones work.
func PublicRepositoryContext(rc RepositoryContext) RepositoryContext {
	rc.CloneURL = StripURLCredentials(rc.CloneURL)
	rc.WebURL = StripURLCredentials(rc.WebURL)
	return rc
}

func PublicRepositories(items []Repository) []Repository {
	out := make([]Repository, len(items))
	for i, r := range items {
		out[i] = PublicRepository(r)
	}
	return out
}

type RepositoryContext struct {
	// CheckoutCommit is captured by the engine before a fresh checkout is
	// handed to the first node. API requests never choose the starting SHA.
	CheckoutCommit    string `json:"checkoutCommit,omitempty"`
	RepositoryID      string `json:"repositoryId"`
	Provider          string `json:"provider"`
	Name              string `json:"name"`
	GongfengProjectID string `json:"gongfengProjectId,omitempty"`
	WebURL            string `json:"webUrl,omitempty"`
	CloneURL          string `json:"cloneUrl,omitempty"`
	BaseBranch        string `json:"baseBranch"`
	WorkBranch        string `json:"workBranch,omitempty"`
	// RequireExistingWorkBranch resumes the named remote branch and forbids
	// creating a replacement when that branch is missing.
	RequireExistingWorkBranch bool   `json:"requireExistingWorkBranch,omitempty"`
	DefaultBranch             string `json:"defaultBranch,omitempty"`
	IntegrateBranch           string `json:"integrateBranch,omitempty"`
	IntegrationReworks        int    `json:"integrationReworks,omitempty"`
	LocalPath                 string `json:"localPath,omitempty"`
	PipelineProjectID         int    `json:"pipelineProjectId,omitempty"`
	PipelineDefID             int    `json:"pipelineDefId,omitempty"`
	PipelineURLPattern        string `json:"pipelineUrlPattern,omitempty"`
	AlignOnly                 bool   `json:"alignOnly,omitempty"`
	// CreateNewWorkBranch creates WorkBranch from the base branch and refuses a
	// same-named remote branch: the caller asked for a new branch, so an
	// existing one belongs to other work and must not be resumed silently.
	CreateNewWorkBranch bool `json:"createNewWorkBranch,omitempty"`
	// ReadOnly checks BaseBranch out without a work branch: the repository can
	// be read, built and tested, but is never committed or pushed. It is the
	// only way to sit on a shared branch such as preview.
	ReadOnly bool `json:"readOnly,omitempty"`
	// ReferenceOnly marks the detached, shallow issue checkout. A read-only
	// conversation can still request a full branch checkout.
	ReferenceOnly bool `json:"referenceOnly,omitempty"`
	// WorkspaceDir is the workspace-relative checkout path. New checkouts
	// default to a first-level directory. An existing checkout can be at the
	// workspace root (empty) or in a nested directory.
	WorkspaceDir string `json:"workspaceDir,omitempty"`
}

// GongfengRepoHost identifies links in older repository and run records.
const GongfengRepoHost = "git.example.com"

func GongfengRepositoryHost() string {
	if host := config.GongfengHost(); host != "" {
		return host
	}
	return GongfengRepoHost
}

func IsGongfengHost(host string) bool {
	return strings.EqualFold(host, GongfengRepositoryHost()) || strings.EqualFold(host, GongfengRepoHost)
}

// GongfengRepoInfo carries the repository identity parsed out of a pasted
// Gongfeng link, so a repository can be configured with a single URL.
type GongfengRepoInfo struct {
	Project  string // group/repository, i.e. the GongfengProjectID
	Name     string // repository (last path segment)
	WebURL   string // https://git.example.com/group/repository
	CloneURL string // https://git.example.com/group/repository.git
}

// gongfengRepoSubpages are URL suffixes that point at a sub page of a
// repository (tree view, MR list, issue, ...). Everything before the first
// marker is the project path.
var gongfengRepoSubpages = []string{
	"/-/", "/tree/", "/blob/", "/commit/", "/commits/", "/merge_requests/",
	"/issues/", "/snippets/", "/wikis/", "/releases/", "/tags/",
}

// ParseGongfengRepoURL parses a Gongfeng (TGit) repository reference into the
// project path plus normalized URLs. Accepted inputs:
//   - https://git.example.com/group/repository
//   - https://git.example.com/group/repository/-/tree/master
//   - https://git.example.com/group/repository/merge_requests/12
//   - git@git.example.com:group/repository.git
//   - ssh://git@git.example.com:22/group/repository.git
//   - git.example.com/group/repository
//   - group/repository (bare project path, no URL decoration)
func ParseGongfengRepoURL(raw string) (GongfengRepoInfo, bool) {
	s := strings.Trim(strings.TrimSpace(raw), `"'`)
	if len(s) >= 10 && strings.EqualFold(s[:10], "git clone ") {
		s = strings.Trim(strings.TrimSpace(s[10:]), `"'`)
		if i := strings.IndexAny(s, " \t"); i >= 0 {
			s = s[:i]
		}
	}
	if s == "" {
		return GongfengRepoInfo{}, false
	}
	if strings.ContainsAny(s, " \t\"'<>()") {
		return GongfengRepoInfo{}, false
	}
	sshClone := strings.HasPrefix(strings.ToLower(s), "git@") || strings.HasPrefix(strings.ToLower(s), "ssh://")
	s = strings.TrimSuffix(s, "/")
	// Strip scheme and userinfo so ssh / https / scp forms converge.
	pathSource := s
	if i := strings.Index(pathSource, "://"); i >= 0 {
		pathSource = pathSource[i+3:]
	}
	if i := strings.LastIndex(pathSource, "@"); i >= 0 {
		pathSource = pathSource[i+1:]
	}
	path := ""
	for _, host := range []string{GongfengRepositoryHost(), GongfengRepoHost} {
		if len(pathSource) <= len(host) || !strings.EqualFold(pathSource[:len(host)], host) {
			continue
		}
		tail := pathSource[len(host):]
		switch tail[0] {
		case '/':
			path = tail[1:]
		case ':':
			path = tail[1:]
			if j := strings.Index(path, "/"); j >= 0 && isAllDigits(path[:j]) {
				path = path[j+1:]
			}
		}
		if path != "" {
			break
		}
	}
	if path == "" && !strings.ContainsAny(s, ":@") {
		// Trusted callers can still normalize saved project IDs.
		path = pathSource
	}
	if path == "" {
		return GongfengRepoInfo{}, false
	}
	project := normalizeGongfengProjectPath(path)
	if project == "" {
		return GongfengRepoInfo{}, false
	}
	info := GongfengRepoInfo{Project: project}
	info.Name = project[strings.LastIndex(project, "/")+1:]
	host := GongfengRepositoryHost()
	info.WebURL = "https://" + host + "/" + project
	info.CloneURL = info.WebURL + ".git"
	if sshClone && !strings.Contains(host, ":") {
		info.CloneURL = "git@" + host + ":" + project + ".git"
	}
	return info, true
}

// normalizeGongfengProjectPath strips clone suffixes and sub page markers from
// a repository path and validates the remaining "group/repository" shape.
func normalizeGongfengProjectPath(path string) string {
	p := strings.TrimSpace(path)
	if strings.HasPrefix(p, "/") || strings.Contains(p, "..") {
		// absolute local paths are never repository paths
		return ""
	}
	if strings.HasSuffix(strings.ToLower(p), ".git") {
		p = p[:len(p)-4]
	}
	for _, marker := range gongfengRepoSubpages {
		if i := strings.Index(p, marker); i >= 0 {
			p = p[:i]
		}
	}
	p = strings.Trim(p, "/")
	if p == "" || !strings.Contains(p, "/") {
		// must look like group/repository (at least two segments)
		return ""
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || strings.ContainsAny(seg, " \t\\?#") {
			return ""
		}
	}
	return p
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// IsSafeGongfengProjectID reports whether s is a safe, single-segment legacy
// Gongfeng project identifier. Repository paths and links must instead pass
// ParseGongfengRepoURL; this compatibility path is intentionally limited so
// malformed paths cannot bypass that parser.
func IsSafeGongfengProjectID(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || s == "." || s == ".." || strings.Contains(s, "..") {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}

// IsZero reports whether the context carries no usable repository at all.
func (rc RepositoryContext) IsZero() bool {
	return strings.TrimSpace(rc.RepositoryID) == "" &&
		strings.TrimSpace(rc.CloneURL) == "" &&
		strings.TrimSpace(rc.GongfengProjectID) == "" &&
		strings.TrimSpace(rc.LocalPath) == ""
}

// NormalizeRepositoryDirName converts a repository name into a safe,
// single-level directory name used as the checkout under the run workspace.
func NormalizeRepositoryDirName(rc RepositoryContext) string {
	name := strings.TrimSpace(rc.Name)
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = strings.TrimSpace(rc.RepositoryID)
	}
	if out == "" {
		out = "repo"
	}
	return out
}

// AssignRepositoryDirs fills WorkspaceDir so every bound repository is
// checked out into a unique first-level sub-directory of the run workspace.
// LOOP deliverables such as fix-plan.md stay at the run root and never enter
// a git checkout.
func AssignRepositoryDirs(repositories []RepositoryContext) {
	used := map[string]bool{}
	for i := range repositories {
		base := NormalizeRepositoryDirName(repositories[i])
		dir := base
		for n := 2; used[dir]; n++ {
			dir = fmt.Sprintf("%s-%d", base, n)
		}
		used[dir] = true
		repositories[i].WorkspaceDir = dir
	}
}
