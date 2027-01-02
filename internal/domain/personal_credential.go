package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// A LOOP only names fields. Each responsible user grants access independently.
type PersonalCredentialBinding struct {
	Group    string `json:"group"`
	Field    string `json:"field"`
	Variable string `json:"variable"`
}

var personalCredentialGroup = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)
var personalCredentialField = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

func ValidPersonalCredentialGroup(group string) bool {
	return personalCredentialGroup.MatchString(group)
}

func ValidPersonalCredentialField(field string) bool {
	return personalCredentialField.MatchString(field)
}

func (w WorkflowDefinition) HasRunCredentials() bool {
	return len(w.ProjectCredentialIDs) > 0 || len(w.PersonalCredentialEnv) > 0
}

func (w WorkflowDefinition) ValidatePersonalCredentials(projectVariables []string) error {
	if len(w.PersonalCredentialEnv) == 0 {
		return nil
	}
	if w.Generic || w.ProjectID == "" || w.ID == "" {
		return fmt.Errorf("请先在项目内创建 LOOP 再绑定个人凭据")
	}
	if len(w.PersonalCredentialEnv) > 64 {
		return fmt.Errorf("最多绑定 64 个个人凭据变量")
	}
	used := make(map[string]bool)
	for _, name := range projectVariables {
		used[strings.ToUpper(name)] = true
	}
	for _, binding := range w.PersonalCredentialEnv {
		if !ValidPersonalCredentialGroup(binding.Group) || !ValidPersonalCredentialField(binding.Field) {
			return fmt.Errorf("请填写有效的个人凭据组和字段名")
		}
		if err := ValidateProjectCredentialVariable(binding.Variable); err != nil {
			return err
		}
		key := strings.ToUpper(binding.Variable)
		if used[key] {
			return fmt.Errorf("凭据环境变量 %s 冲突", binding.Variable)
		}
		used[key] = true
	}
	return nil
}

// Bind consent to a single saved revision, including the creation time so
// deleting and recreating a LOOP with the same ID does not revive an old grant.
func (w WorkflowDefinition) PersonalCredentialScope() string {
	if len(w.PersonalCredentialEnv) == 0 {
		return ""
	}
	payload, _ := json.Marshal([]any{w.ProjectID, w.ID, w.CreatedAt.UTC(), w.UpdatedAt.UTC(), w.Revision, w.PersonalCredentialEnv})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}
