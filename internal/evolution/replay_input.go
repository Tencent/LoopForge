package evolution

import (
	"regexp"
	"strings"

	"agentflow/internal/domain"
)

// The API removes known personal credentials first. Also strip common
// identity and credential-bearing fragments from historical task input.
// This is deliberately not a claim that arbitrary source code is secret-free.
var replaySensitive = []*regexp.Regexp{
	regexp.MustCompile(`(?i)-----BEGIN [^-\n]*PRIVATE KEY-----[\s\S]*?-----END [^-\n]*PRIVATE KEY-----`),
	regexp.MustCompile(`(?i)(?:https?|ssh|git)://[^\s<>"']+`),
	regexp.MustCompile(`(?i)\b[\w.%+\-]+@[\w.\-]+\.[a-z]{2,}\b`),
	regexp.MustCompile(`(?im)\b(?:authorization|password|passwd|(?:[a-z0-9_]*_)?token|secret|api[_-]?key)\s*["']?\s*[:=]\s*[^\r\n]+`),
	regexp.MustCompile(`(?i)\b(?:sk-|gh[opsu]_|github_pat_|glpat-)[a-z0-9_\-]{8,}\b`),
}

func SanitizeReplayInput(input string) string {
	for _, pattern := range replaySensitive {
		input = pattern.ReplaceAllString(input, "[redacted]")
	}
	return domain.TrimEvoText(strings.TrimSpace(input), 12000)
}
