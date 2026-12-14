package httpapi

import (
	"net/http"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

// Mirror domain limits before dispatch or resolving potentially expensive resources.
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
		"运行输入最多 256 KiB，请精简后重试",
		"Run input must be 256 KiB or less.",
	)})
	return false
}
