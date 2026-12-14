package preview

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"agentflow/internal/domain"
)

var (
	ErrUnsafePath       = errors.New("preview path is outside the run workspace")
	ErrUnsupportedEntry = errors.New("preview archive rejected a non-regular file")
	ErrMissingIndex     = errors.New("preview source is missing the entry file")
	ErrLimitExceeded    = errors.New("preview archive exceeded size or file limits")
	ErrInvalidKind      = errors.New("preview kind is not supported")
	ErrPreviewBusy      = errors.New("preview archive already in progress")
	ErrPreviewGone      = errors.New("preview is no longer archiving")
	ErrPreviewNotFound  = errors.New("preview not found")
)

const (
	HTTPPathPrefix = "/preview/"
	tokenHexLen    = 32
)

func PreviewBasePath(token string) string {
	return strings.TrimSuffix(HTTPPathPrefix, "/") + "/" + token
}

func validSessionToken(token string) bool {
	if len(token) != tokenHexLen {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// ParsePreviewPath extracts the session token and archive-relative path from
// /preview/{token}/...
func ParsePreviewPath(raw string) (token, rel string, ok bool) {
	cleaned := path.Clean("/" + strings.TrimSpace(raw))
	rest, found := strings.CutPrefix(cleaned, strings.TrimSuffix(HTTPPathPrefix, "/")+"/")
	if !found {
		return "", "", false
	}
	token, remainder, _ := strings.Cut(rest, "/")
	if !validSessionToken(token) {
		return "", "", false
	}
	return token, remainder, true
}

// SanitizeRelPath guards every workspace-relative path the preview pipeline
// touches. The rule set lives in domain.SanitizeWorkspaceRelPath so the
// preview contract validates saved values with exactly the same rules
// instead of rediscovering them after the run has already executed.
func SanitizeRelPath(raw string) (string, error) {
	clean, err := domain.SanitizeWorkspaceRelPath(raw)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrUnsafePath, err)
	}
	return clean, nil
}

func SanitizeArchiveMember(name string) (string, error) {
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimPrefix(name, "./")
	if name == "" || strings.HasSuffix(name, "/") {
		return "", fmt.Errorf("%w: empty member", ErrUnsafePath)
	}
	if strings.ContainsRune(name, 0) {
		return "", fmt.Errorf("%w: NUL in member", ErrUnsafePath)
	}
	if path.IsAbs(name) || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("%w: absolute member", ErrUnsafePath)
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("%w: %s", ErrUnsafePath, name)
	}
	return clean, nil
}
