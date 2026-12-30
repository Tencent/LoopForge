package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"path/filepath"
	"sort"
	"strings"
)

func isGateGrep(name string) bool {
	switch name {
	case "grep", "egrep", "fgrep", "rg":
		return true
	}
	return false
}

// An explicit input may have any extension or be a quoted shell word. Count
// operands before falling back to the legacy filename heuristic. Common
// options that take a separate value do not make that value an input file.
func gateGrepHasFile(args []string) bool {
	pattern := false
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--":
			return len(args[i+1:]) > 1 || (pattern && i+1 < len(args))
		case "-A", "-B", "-C", "-m", "--after-context", "--before-context", "--context", "--max-count":
			i++
		case "-e", "-f", "--regexp", "--file":
			pattern = true
			i++
		default:
			if arg != "-" && strings.HasPrefix(arg, "-") {
				if strings.HasPrefix(arg, "-e") || strings.HasPrefix(arg, "-f") || strings.HasPrefix(arg, "--regexp=") || strings.HasPrefix(arg, "--file=") {
					pattern = true
				}
				continue
			}
			if pattern {
				return true
			}
			pattern = true
		}
	}
	return false
}

// anchorVerdictGrep makes ALL_GREEN / NEED_HUMAN checks match a conclusion
// line only. Reports quote those tokens while explaining why they do not
// apply; an unanchored grep then treats the explanation as the verdict and
// a human gate stops the run with nothing to answer.
func anchorVerdictGrep(cmd string) string {
	replacements := []struct{ from, to string }{
		{"ALL_GREEN[[:space:]]*=[[:space:]]*true", "^[[:space:]]*ALL_GREEN[[:space:]]*=[[:space:]]*true[[:space:]]*$"},
		{"NEED_HUMAN[[:space:]]*=[[:space:]]*true", "^[[:space:]]*NEED_HUMAN[[:space:]]*=[[:space:]]*true[[:space:]]*$"},
	}
	out := cmd
	for _, item := range replacements {
		if strings.Contains(out, item.to) {
			continue
		}
		out = strings.ReplaceAll(out, item.from, item.to)
	}
	return out
}

// bindGitDiffQuietExcludes keeps analyze-style cleanliness gates from failing
// when the node writes its declared LOOP deliverable over a leftover tracked
// copy (e.g. fix-plan.md committed by a previous run onto the integration branch).
func bindGitDiffQuietExcludes(cmd string, artifacts []domain.ArtifactContract) string {
	fields := strings.Fields(strings.TrimSpace(cmd))
	if len(fields) < 3 || fields[0] != "git" || fields[1] != "diff" {
		return cmd
	}
	quiet := false
	for _, f := range fields[2:] {
		if f == "--quiet" || f == "-q" {
			quiet = true
			break
		}
	}
	if !quiet || strings.Contains(cmd, ":(exclude)") || strings.Contains(cmd, ":!") {
		return cmd
	}
	excludes := map[string]bool{}
	for _, a := range artifacts {
		p := filepath.ToSlash(strings.TrimSpace(a.Path))
		if p != "" && p != "." && !filepath.IsAbs(p) && !strings.HasPrefix(p, "..") {
			excludes[p] = true
		}
	}
	for name := range gitwork.PatchExcludeBasenames {
		excludes[name] = true
	}
	if len(excludes) == 0 {
		return cmd
	}
	paths := make([]string, 0, len(excludes))
	for p := range excludes {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := strings.TrimSpace(cmd)
	if !strings.Contains(out, " -- ") {
		out += " -- ."
	}
	for _, p := range paths {
		out += " ':(exclude)" + p + "'"
	}
	return out
}

// bindGrepToArtifacts appends the node's report files when a bare grep/rg
// command forgot its filename. grep with no file reads empty stdin and always fails.
func bindGrepToArtifacts(cmd string, artifacts []domain.ArtifactContract) string {
	fields := strings.Fields(strings.TrimSpace(cmd))
	if len(fields) == 0 || !isGateGrep(fields[0]) {
		return cmd
	}
	for _, a := range artifacts {
		if p := strings.TrimSpace(a.Path); p != "" && strings.Contains(cmd, p) {
			return cmd
		}
	}
	for _, f := range fields[1:] {
		if strings.HasPrefix(f, "-") {
			continue
		}
		if strings.Contains(f, "/") || strings.HasSuffix(f, ".md") || strings.HasSuffix(f, ".txt") || strings.HasSuffix(f, ".json") {
			return cmd
		}
	}
	var files []string
	seen := map[string]bool{}
	for _, a := range artifacts {
		p := strings.TrimSpace(a.Path)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		files = append(files, p)
	}
	if len(files) == 0 {
		return cmd
	}
	return strings.TrimSpace(cmd) + " " + strings.Join(files, " ")
}
