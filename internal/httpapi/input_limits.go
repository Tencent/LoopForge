package httpapi

import (
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// projectKeyMaxRunes matches projects.project_key varchar(64). The shared
// catalog name-column check lives in validateNameLength; the project key has
// its own narrower column and therefore its own limit.
const projectKeyMaxRunes = domain.MaxProjectKeyLength

// projectKeyError reports an over-long project key instead of surfacing the
// database's 1406 error.
func projectKeyError(lang locale.Language, key string) string {
	if !domain.HasVisibleText(key) {
		return lang.Text("请输入有效的项目标识", "Enter a visible project key.")
	}
	if utf8.RuneCountInString(key) <= projectKeyMaxRunes {
		return ""
	}
	return lang.Text("项目 Key 不能超过 64 个字符", "Project key must be 64 characters or fewer.")
}
