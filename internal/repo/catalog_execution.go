package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// ---------- Executors ----------

func (r *CatalogRepo) Executors() []domain.ExecutorDefinition {
	return payloadList[domain.ExecutorDefinition](r.DB, "executors", "")
}

func (r *CatalogRepo) Executor(id string) (domain.ExecutorDefinition, bool) {
	return payloadOne[domain.ExecutorDefinition](r.DB, "executors", id)
}

func (r *CatalogRepo) PutExecutor(v domain.ExecutorDefinition) error {
	if strings.TrimSpace(v.ID) == "" || strings.TrimSpace(v.Name) == "" || strings.TrimSpace(v.Kind) == "" {
		return errors.New("executor id, name and kind are required")
	}
	return upsert(r.DB, "executors", map[string]any{
		"id": v.ID, "name": v.Name, "kind": v.Kind, "payload": mustJSON(v),
	})
}

// BuiltInExecutors is the complete user-selectable CLI catalog. Executor
// definitions remain persisted for historical snapshots and compatibility,
// but they are no longer a user-managed runtime asset.
func BuiltInExecutors() []domain.ExecutorDefinition {
	return []domain.ExecutorDefinition{
		{ID: "codebuddy", Name: "CodeBuddy", Kind: "codebuddy", Binary: "codebuddy", Args: []string{"-p", "--output-format", "stream-json", "--include-partial-messages", "-y", "--setting-sources", "none"}, Protocol: "stream-json"},
		{ID: "codex", Name: "Codex", Kind: "codex", Binary: "codex", Args: []string{"exec", "--json", "--sandbox", "workspace-write", "--skip-git-repo-check"}, Protocol: "jsonl"},
		{ID: "claude", Name: "Claude Code", Kind: "claude-code", Binary: "claude", Args: []string{"-p", "--output-format", "stream-json", "--permission-mode", "dontAsk"}, Protocol: "stream-json"},
		{ID: "opencode", Name: "OpenCode", Kind: "opencode", Binary: "opencode", Protocol: "stream-json"},
		{ID: "cursor", Name: "Cursor CLI", Kind: "cursor", Binary: "cursor-agent", Protocol: "stream-json"},
		{ID: "agy", Name: "Antigravity", Kind: "agy", Binary: "agy", Protocol: "stream-json"},
		{ID: "kimi", Name: "Kimi Code", Kind: "kimi", Binary: "kimi", Protocol: "stream-json"},
		{ID: "pi", Name: "Pi", Kind: "pi", Binary: "pi", Protocol: "stream-json"},
		{ID: "dsh", Name: "DeepSeek Harness", Kind: "dsh", Binary: "dsh", Protocol: "stream-json"},
		{ID: "zcode", Name: "ZCode", Kind: "zcode", Binary: "zcode", Protocol: "stream-json"},
	}
}

func BuiltInExecutor(id string) (domain.ExecutorDefinition, bool) {
	for _, executor := range BuiltInExecutors() {
		if executor.ID == strings.TrimSpace(id) {
			return executor, true
		}
	}
	return domain.ExecutorDefinition{}, false
}

func BuiltInExecutorForKind(kind string) (domain.ExecutorDefinition, bool) {
	for _, executor := range BuiltInExecutors() {
		if executor.Kind == strings.TrimSpace(kind) {
			return executor, true
		}
	}
	return domain.ExecutorDefinition{}, false
}

// ---------- Sandboxes ----------

func (r *CatalogRepo) Sandboxes() []domain.SandboxProfile {
	profiles := payloadList[domain.SandboxProfile](r.DB, "sandboxes", "")
	profiles = slices.DeleteFunc(profiles, func(profile domain.SandboxProfile) bool {
		return isDefaultSandboxID(profile.ID) && !platformSandboxOwner(profile.ProjectID)
	})
	for i := range profiles {
		profiles[i] = platformSandboxProfile(profiles[i])
	}
	for _, profile := range profiles {
		if profile.ID == DefaultSandboxProfileID {
			return profiles
		}
	}
	if profile, ok := r.Sandbox(DefaultSandboxProfileID); ok {
		profiles = append(profiles, profile)
	}
	return profiles
}

// SandboxDockerfiles reads the catalog's build inputs for image reclamation.
// An unreadable recipe makes the keep set incomplete and must prevent deletion.
func (r *CatalogRepo) SandboxDockerfiles() ([]domain.DockerfileDefinition, error) {
	var rows []sandboxRow
	if err := r.DB.Select("id", "payload").Find(&rows).Error; err != nil {
		return nil, err
	}
	dockerfiles := make([]domain.DockerfileDefinition, 0, len(rows)+1)
	for _, row := range rows {
		var payload struct {
			Dockerfile *domain.SandboxDockerfile `json:"dockerfile"`
		}
		if err := json.Unmarshal(row.Payload, &payload); err != nil {
			return nil, fmt.Errorf("decode sandbox %q Dockerfile: %w", row.ID, err)
		}
		if d := payload.Dockerfile; d != nil && strings.TrimSpace(d.Content) != "" {
			dockerfiles = append(dockerfiles, domain.DockerfileDefinition{Content: d.Content, Files: d.Files})
		}
	}
	if fallback := domain.RunnerSandbox(GenericDockerSandbox()).Dockerfile; fallback != nil {
		dockerfiles = append(dockerfiles, *fallback)
	}
	return dockerfiles, nil
}

func (r *CatalogRepo) Sandbox(id string) (domain.SandboxProfile, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return domain.SandboxProfile{}, false
	}
	isDefault := isDefaultSandboxID(id)
	if isDefault {
		id = DefaultSandboxProfileID
	}
	var profile domain.SandboxProfile
	var row struct {
		Payload         []byte
		PlatformDefault bool
	}
	err := r.DB.Table("sandboxes").Select("payload, id = ? AS platform_default", DefaultSandboxProfileID).
		Where("id = ?", id).Take(&row).Error
	// A missing row may use the built-in default. Database failures or invalid
	// stored configuration must not silently switch a run's execution policy.
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if reserved, err := r.IsReservedSandboxID(id); err == nil && reserved {
			return GenericDockerSandbox(), true
		}
		return domain.SandboxProfile{}, false
	}
	if err != nil || json.Unmarshal(row.Payload, &profile) != nil {
		return domain.SandboxProfile{}, false
	}
	if isDefault || row.PlatformDefault {
		if !platformSandboxOwner(profile.ProjectID) {
			// A project profile on an installation awaiting migration cannot
			// replace the platform-wide default.
			return GenericDockerSandbox(), true
		}
		profile.ID = DefaultSandboxProfileID
	}
	return platformSandboxProfile(profile), true
}

// WorkflowSandbox resolves a stored workflow's sandbox profile for execution.
// Pre-041 workflows that still reference the removed built-in "local" default
// fall back to DefaultSandboxProfileID only when no "local" row exists in the
// catalog; a stored "local" row, corrupt payload, or database error is never
// masked. An empty or blank id is a configuration error and stays not found.
func (r *CatalogRepo) WorkflowSandbox(id string) (domain.SandboxProfile, bool) {
	id = strings.TrimSpace(id)
	if profile, ok := r.Sandbox(id); ok {
		return profile, true
	}
	if !strings.EqualFold(id, domain.SandboxDriverLocal) {
		return domain.SandboxProfile{}, false
	}
	var row struct{ ID string }
	err := r.DB.Table("sandboxes").Select("id").Where("id = ?", id).Take(&row).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.SandboxProfile{}, false
	}
	return r.Sandbox(DefaultSandboxProfileID)
}

func isDefaultSandboxID(id string) bool {
	return strings.EqualFold(strings.TrimSpace(id), DefaultSandboxProfileID)
}

// IsReservedSandboxID recognizes the default ID and its MySQL equivalents.
// The catalog uses utf8mb4_unicode_ci for its primary keys.
func (r *CatalogRepo) IsReservedSandboxID(id string) (bool, error) {
	if isDefaultSandboxID(id) {
		return true, nil
	}
	if id == "" || !r.isMySQL() {
		return false, nil
	}
	var reserved bool
	err := r.DB.Raw("SELECT CONVERT(? USING utf8mb4) COLLATE utf8mb4_unicode_ci = ?", id, DefaultSandboxProfileID).Scan(&reserved).Error
	return reserved, err
}

// Stored platform defaults are projectless, including operator overrides.
func platformSandboxOwner(projectID string) bool {
	return projectID == ""
}

// platformSandboxProfile keeps the built-in generic Docker sandbox shared:
// conversation workspaces fall back to it, and rows seeded before it carried
// the shared flag would otherwise hide it from every project. A row still
// marked local reads as native, never as the runtime's unisolated driver.
func platformSandboxProfile(profile domain.SandboxProfile) domain.SandboxProfile {
	if isDefaultSandboxID(profile.ID) && platformSandboxOwner(profile.ProjectID) {
		profile.ID = DefaultSandboxProfileID
		profile.ProjectID = "platform"
		profile.Shared = true
	}
	if strings.TrimSpace(profile.Driver) == domain.SandboxDriverLocal {
		profile = normalizeSandboxProfile(profile)
	}
	return profile
}

func (r *CatalogRepo) PutSandbox(v domain.SandboxProfile) error {
	if strings.TrimSpace(v.ID) == "" || strings.TrimSpace(v.Name) == "" {
		return errors.New("sandbox id and name are required")
	}
	reserved, err := r.IsReservedSandboxID(v.ID)
	if err != nil {
		return err
	}
	if reserved {
		if v.ProjectID != "" && v.ProjectID != "platform" {
			return fmt.Errorf("沙箱标识 %s 保留给平台默认沙箱", DefaultSandboxProfileID)
		}
		v.ID, v.ProjectID = DefaultSandboxProfileID, ""
	}
	if err := domain.ValidateEnvironmentVariables(v.Environment); err != nil {
		return fmt.Errorf("sandbox environment: %w", err)
	}
	if strings.TrimSpace(v.Driver) == domain.SandboxDriverLocal {
		return errors.New("local 沙箱已移除，请改用 native 沙箱")
	}
	stored := normalizeSandboxProfile(v)
	if err := domain.ValidateSandboxAssets(stored); err != nil {
		return err
	}
	return upsert(r.DB, "sandboxes", map[string]any{
		"id": stored.ID, "name": stored.Name, "payload": mustJSON(stored),
	})
}

func (r *CatalogRepo) DeleteSandbox(id string) error {
	id = strings.TrimSpace(id)
	reserved, err := r.IsReservedSandboxID(id)
	if err != nil {
		return err
	}
	if reserved {
		return errors.New("默认运行沙箱不能删除；可编辑配置或新建其他沙箱")
	}
	profile, ok := r.Sandbox(id)
	if !ok {
		return fmt.Errorf("sandbox not found")
	}
	if profile.ID != "" {
		id = profile.ID
	}
	return r.DB.Table("sandboxes").Where("id = ?", id).Delete(nil).Error
}
