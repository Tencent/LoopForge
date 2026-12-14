package httpapi

import (
	"net/http"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

// The issues.title column is VARCHAR(512) and runs.input is TEXT (65,535
// bytes). Values over those limits used to reach MySQL, which answered with
// its raw 1406 "Data too long" error carrying table and column names. Reject
// overlong values at the API boundary with a stable, localized message.
const (
	issueTitleMaxRunes = domain.MaxIssueTitleLength
	runInputMaxBytes   = domain.MaxRunInputBytes
)

func issueTitleTooLong(title string) bool {
	return utf8.RuneCountInString(title) > issueTitleMaxRunes
}

func runInputTooLong(input string) bool {
	return len(input) > runInputMaxBytes
}

func validIssueTitleLength(c *gin.Context, title string) bool {
	if !issueTitleTooLong(title) {
		return true
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": locale.Request(c.Request).Text(
		"标题最多 512 个字符，请缩短后重试",
		"Title must be 512 characters or fewer.",
	)})
	return false
}

func validRunInputLength(c *gin.Context, input string) bool {
	if !runInputTooLong(input) {
		return true
	}
	c.JSON(http.StatusBadRequest, gin.H{"error": locale.Request(c.Request).Text(
		"运行输入最多 64 KB，请精简后重试",
		"Run input must be 64 KB or less.",
	)})
	return false
}
