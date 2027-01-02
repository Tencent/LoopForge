package domain

import (
	"net/url"
	"strings"
)

// StripURLCredentials removes secrets embedded in a repository URL. HTTP(S)
// and git:// userinfo is always a credential (a token is often sent as the
// user name), so it is dropped. An ssh:// user name such as git@ only names
// the account and is kept; any password after it is dropped. scp-like
// `user@host:path` remotes and local paths cannot carry a password and are
// returned unchanged.
func StripURLCredentials(raw string) string {
	s := strings.TrimSpace(raw)
	i := strings.Index(s, "://")
	if i <= 0 || !strings.Contains(s[i+3:], "@") {
		return s
	}
	u, err := url.Parse(s)
	if err != nil || u.User == nil {
		return stripCredentialsText(s, i)
	}
	switch strings.ToLower(u.Scheme) {
	case "ssh", "git+ssh", "ssh+git":
		if _, hasPassword := u.User.Password(); !hasPassword {
			return s
		}
		u.User = url.User(u.User.Username())
	default:
		u.User = nil
	}
	return u.String()
}

// stripCredentialsText removes the userinfo portion of a URL at the text
// level, used as a fallback when url.Parse cannot handle the input.
func stripCredentialsText(s string, schemeEnd int) string {
	rest := s[schemeEnd+3:]
	at := strings.Index(rest, "@")
	if at < 0 {
		return s
	}
	scheme := strings.ToLower(s[:schemeEnd])
	switch scheme {
	case "ssh", "git+ssh", "ssh+git":
		colon := strings.Index(rest[:at], ":")
		if colon < 0 {
			return s
		}
		return s[:schemeEnd+3] + rest[:colon] + "@" + rest[at+1:]
	default:
		return s[:schemeEnd+3] + rest[at+1:]
	}
}

// URLHasCredentials reports whether StripURLCredentials would change raw.
func URLHasCredentials(raw string) bool {
	return StripURLCredentials(raw) != strings.TrimSpace(raw)
}
