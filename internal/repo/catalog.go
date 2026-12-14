package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// BaselineAlignResolverAgent is the shared platform role for scheduled
// baseline alignment. No project hooks or issue-fix verification gates.
func BaselineAlignResolverAgent() domain.AgentDefinition {
	return domain.AgentDefinition{
		ID:          domain.BaselineAlignAgentID,
		Name:        "基线对齐执行员",
		Version:     1,
		ProjectID:   "platform",
		Shared:      true,
		Description: "全平台共用：把默认分支合入集成分支并解决冲突。不跑项目测试，不写修复报告，不发 MR。",
		Prompt:      "你只做基线对齐，不是需求修复。\n1. 在当前工作分支执行 git fetch 并 merge 默认分支\n2. 逐块解决冲突，保留双方有效实现；拿不准时选对业务影响更小的一侧并在提交说明里写清\n3. git add 冲突文件并创建合并提交，提交说明列出冲突文件与取舍\n4. 不要 push，不要改默认分支，不要跑项目单测或 E2E，不要写 fix-plan.md / fix-report.md / review-report.md\n5. 结束后用几句话说明每个冲突文件的取舍即可",
	}
}

func (r *CatalogRepo) evolutionAsset(tx *gorm.DB, kind, id string) (string, []byte, error) {
	table := "agents"
	if kind == domain.EvoAssetRule {
		table = "rules"
	} else if kind != domain.EvoAssetAgent {
		return "", nil, errors.New("unsupported evolution asset")
	}
	var row struct{ Payload []byte }
	if err := r.locking(tx.Table(table).Where("id = ?", id)).Take(&row).Error; err != nil {
		return "", nil, err
	}
	if kind == domain.EvoAssetAgent {
		var asset domain.AgentDefinition
		if err := json.Unmarshal(row.Payload, &asset); err != nil {
			return "", nil, err
		}
		return asset.Prompt, row.Payload, nil
	}
	var asset domain.RuleDefinition
	if err := json.Unmarshal(row.Payload, &asset); err != nil {
		return "", nil, err
	}
	return asset.Content, row.Payload, nil
}

func (r *CatalogRepo) writeEvolutionAsset(tx *gorm.DB, kind, id, content string, original []byte) error {
	table := "agents"
	var payload []byte
	now := time.Now().UTC()
	if kind == domain.EvoAssetAgent {
		var asset domain.AgentDefinition
		if err := json.Unmarshal(original, &asset); err != nil {
			return err
		}
		asset.Prompt, asset.UpdatedAt = content, now
		payload = mustJSON(asset)
	} else if kind == domain.EvoAssetRule {
		table = "rules"
		var asset domain.RuleDefinition
		if err := json.Unmarshal(original, &asset); err != nil {
			return err
		}
		asset.Content, asset.UpdatedAt = content, now
		payload = mustJSON(asset)
	} else {
		return errors.New("unsupported evolution asset")
	}
	result := tx.Table(table).Where("id = ? AND CAST(payload AS CHAR) = CAST(? AS CHAR)", id, string(original)).Updates(map[string]any{"payload": payload, "updated_at": timePtr(now)})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrEvoStale
	}
	return nil
}

// ---------- Agents ----------

func (r *CatalogRepo) Agents() []domain.AgentDefinition {
	out := payloadList[domain.AgentDefinition](r.DB, "agents", "")
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (r *CatalogRepo) Agent(id string) (domain.AgentDefinition, bool) {
	return payloadOne[domain.AgentDefinition](r.DB, "agents", id)
}

func (r *CatalogRepo) PutAgent(v domain.AgentDefinition) error {
	name, nameErr := domain.DisplayName(v.Name)
	if nameErr != nil {
		return nameErr
	}
	v.Name = name
	if strings.TrimSpace(v.ID) == "" {
		return errors.New("agent id and name are required")
	}
	if v.Loop.Enabled {
		if v.Loop.MaxIterations < 1 || v.Loop.MaxIterations > 12 {
			return errors.New("agent loop maxIterations must be between 1 and 12")
		}
		if v.Loop.ExitCondition == "" {
			v.Loop.ExitCondition = "all_gates_pass"
		}
	}
	for _, output := range v.ArtifactOutputs {
		clean := filepath.Clean(strings.TrimSpace(output.Path))
		if output.Name == "" || clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("invalid agent artifact contract %q", output.Name)
		}
	}
	validStages := map[string]bool{"before_execution": true, "after_execution": true, "before_publish": true, "on_failure": true}
	for _, point := range v.Interventions {
		if point.ID == "" || point.Name == "" || !validStages[point.Stage] {
			return fmt.Errorf("invalid agent intervention point %q", point.ID)
		}
	}
	validHookEvents := map[string]bool{"SessionStart": true, "UserPromptSubmit": true, "PreToolUse": true, "PostToolUse": true, "Stop": true}
	hookIDs := map[string]bool{}
	for index := range v.Hooks {
		hook := &v.Hooks[index]
		hook.ID = strings.TrimSpace(hook.ID)
		hook.Name = strings.TrimSpace(hook.Name)
		hook.Event = strings.TrimSpace(hook.Event)
		hook.Language = strings.ToLower(strings.TrimSpace(hook.Language))
		hook.Script = strings.TrimSpace(hook.Script)
		if hook.ID == "" || hook.ID == "." || hook.ID == ".." || filepath.Base(hook.ID) != hook.ID || strings.ContainsAny(hook.ID, " \\/") {
			return fmt.Errorf("invalid agent hook id %q", hook.ID)
		}
		if hookIDs[hook.ID] {
			return fmt.Errorf("duplicate agent hook %q", hook.ID)
		}
		hookIDs[hook.ID] = true
		if hook.Name == "" || !validHookEvents[hook.Event] {
			return fmt.Errorf("invalid agent hook %q", hook.ID)
		}
		if hook.Language != "shell" && hook.Language != "python" {
			return fmt.Errorf("agent hook %q has invalid language %q", hook.ID, hook.Language)
		}
		if hook.Script == "" {
			return fmt.Errorf("agent hook %q script is required", hook.ID)
		}
		if hook.TimeoutSec == 0 {
			hook.TimeoutSec = 10
		}
		if hook.TimeoutSec < 1 || hook.TimeoutSec > 600 {
			return fmt.Errorf("agent hook %q timeoutSec must be between 1 and 600", hook.ID)
		}
	}
	v.UpdatedAt = time.Now().UTC()
	v.Rules = normalizeRefs(v.Rules, "rules/")
	v.Skills = normalizeRefs(v.Skills, "skills/")
	if old, ok := r.Agent(v.ID); ok {
		v.ProjectID = domain.KeepCatalogProjectID(v.ProjectID, old.ProjectID)
		if err := r.snapshotRevision("agent", old.ID, old.Name, old.Version, 0, old); err != nil {
			return err
		}
	}
	return upsert(r.DB, "agents", map[string]any{
		"id": v.ID, "name": v.Name, "payload": mustJSON(v), "updated_at": timePtr(v.UpdatedAt),
	})
}
