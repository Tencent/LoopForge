package gitwork

import (
	"net/url"
	"strings"

	"agentflow/internal/domain"
)

// HTTPSHostScope returns the canonical host used by the Git credential helper.
func HTTPSHostScope(raw string) (string, error) {
	return domain.HTTPSHostScope(raw)
}

// HTTPSRemoteHost returns the credential host scope of an https:// remote URL.
func HTTPSRemoteHost(remote string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(remote))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return "", false
	}
	host, err := HTTPSHostScope("https://" + u.Host)
	if err != nil {
		return "", false
	}
	return host, true
}

// RemoteRepository reads the HTTPS host and repository path of an HTTPS or
// SSH remote; the host's API is HTTPS whichever protocol Git uses.
func RemoteRepository(remote string) (host, path string, ok bool) {
	remote = strings.TrimSpace(remote)
	// Only HTTPS userinfo is dropped (a token); SSH remotes need their user.
	if u, err := url.Parse(remote); err == nil && strings.EqualFold(u.Scheme, "https") && u.User != nil {
		u.User = nil
		remote = u.String()
	}
	if host, ok = HTTPSRemoteHost(remote); ok {
		u, err := url.Parse(remote)
		if err != nil {
			return "", "", false
		}
		path = u.Path
	} else if parsed, err := ParseSSHRemote(remote); err == nil {
		if host, err = HTTPSHostScope(parsed.Host); err != nil {
			return "", "", false
		}
		path = parsed.Path
	} else {
		return "", "", false
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if strings.Count(path, "/") < 1 || strings.Contains(path, "..") {
		return "", "", false
	}
	return host, path, true
}
