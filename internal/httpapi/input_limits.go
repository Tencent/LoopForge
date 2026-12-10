package httpapi

import (
	"unicode/utf8"

	"agentflow/internal/locale"
)

// catalogNameMaxRunes matches the varchar(255) name columns shared by the
// catalog tables (projects, roles, LOOPs, sandboxes, rules, skills, MCP
// servers and repositories). Validating here keeps MySQL's raw 1406 "Data too
// long" error from reaching users and tells them the actual limit.
const catalogNameMaxRunes = 255

// catalogNameError returns a localized validation message when name would
// overflow the varchar(255) column, or "" when it fits.
func catalogNameError(lang locale.Language, name string) string {
	if utf8.RuneCountInString(name) <= catalogNameMaxRunes {
		return ""
	}
	return lang.Text("名称不能超过 255 个字符", "The name cannot exceed 255 characters.")
}

// projectKeyMaxRunes matches projects.project_key varchar(64).
const projectKeyMaxRunes = 64

// projectKeyError reports an over-long project key instead of surfacing the
// database's 1406 error.
func projectKeyError(lang locale.Language, key string) string {
	if utf8.RuneCountInString(key) <= projectKeyMaxRunes {
		return ""
	}
	return lang.Text("项目标识不能超过 64 个字符", "The project key cannot exceed 64 characters.")
}
