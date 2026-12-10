package httpapi

import (
	"unicode/utf8"

	"agentflow/internal/locale"
)

// projectKeyMaxRunes matches projects.project_key varchar(64). The shared
// catalog name-column check lives in validateNameLength; the project key has
// its own narrower column and therefore its own limit.
const projectKeyMaxRunes = 64

// projectKeyError reports an over-long project key instead of surfacing the
// database's 1406 error.
func projectKeyError(lang locale.Language, key string) string {
	if utf8.RuneCountInString(key) <= projectKeyMaxRunes {
		return ""
	}
	return lang.Text("项目标识不能超过 64 个字符", "The project key cannot exceed 64 characters.")
}