package engine

import (
	"strings"

	"agentflow/internal/domain"
	"mvdan.cc/sh/v3/syntax"
)

func verificationCommand(gate domain.VerificationGate, artifacts []domain.ArtifactContract) string {
	if gate.ScriptLanguage != "python" {
		return joinGateCommands(gate.Commands, artifacts)
	}
	// Python indentation and blank lines are significant. Do not apply shell
	// command rewrites to Python source.
	script := strings.Join(gate.Commands, "\n")
	if strings.TrimSpace(script) == "" {
		return ""
	}
	return "python3 -c " + shellSingleQuote(script)
}

// Legacy command arrays fail fast, while a single script controls its own
// exit status. Blank lines inside a script can be part of a literal.
func joinGateCommands(commands []string, artifacts []domain.ArtifactContract) string {
	first, last := -1, -1
	for i, command := range commands {
		if strings.TrimSpace(command) != "" {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return ""
	}
	script := bindVerificationCommand(strings.Join(commands[first:last+1], "\n"), artifacts)
	if first != last {
		return "set -e\n" + script
	}
	return script
}

// Edit just the matching words and the end of an argument list. Reprinting
// the tree would change whitespace, comments, continuations and heredocs.
func bindVerificationCommand(script string, artifacts []domain.ArtifactContract) string {
	file, err := syntax.NewParser().Parse(strings.NewReader(script), "")
	if err != nil {
		// The configured shell owns syntax diagnostics and dialect extensions.
		return script
	}
	var out strings.Builder
	offset := 0
	replace := func(start, end int, text string) {
		if start < offset || end < start || end > len(script) {
			return
		}
		out.WriteString(script[offset:start])
		out.WriteString(text)
		offset = end
	}
	walkGateCalls(file, false, func(stmt *syntax.Stmt, call *syntax.CallExpr, stdin bool) {
		if len(call.Args) < 2 {
			return
		}
		name := call.Args[0].Lit()
		if isGateGrep(name) {
			// A verdict is a whole line regardless of where grep reads it.
			for _, word := range call.Args[1:] {
				if word.Pos().Line() != word.End().Line() {
					continue
				}
				start, end := int(word.Pos().Offset()), int(word.End().Offset())
				raw := script[start:end]
				if anchored := anchorVerdictGrep(raw); anchored != raw {
					replace(start, end, anchored)
				}
			}
			if stdin {
				return
			}
		} else if name != "git" {
			return
		}

		if extra := gateArtifactArgs(script, stmt, call, artifacts); extra != "" {
			pos := int(call.End().Offset())
			replace(pos, pos, extra)
		}
	})
	if offset == 0 {
		return script
	}
	out.WriteString(script[offset:])
	return out.String()
}

// Only infer files for standalone single-line commands. Use argument words so
// output paths and comments cannot be mistaken for existing input filenames.
func gateArtifactArgs(script string, stmt *syntax.Stmt, call *syntax.CallExpr, artifacts []domain.ArtifactContract) string {
	if stmt.Semicolon.IsValid() || stmt.Negated || len(call.Assigns) != 0 || stmt.Pos().Line() != stmt.End().Line() {
		return ""
	}
	start, end := int(stmt.Pos().Offset()), int(stmt.End().Offset())
	lineStart := strings.LastIndexByte(script[:start], '\n') + 1
	trailing, _, _ := strings.Cut(script[end:], "\n")
	trailing = strings.TrimSpace(trailing)
	if strings.TrimSpace(script[lineStart:start]) != "" || (trailing != "" && !strings.HasPrefix(trailing, "#")) {
		return ""
	}
	args := make([]string, len(call.Args))
	for i, word := range call.Args {
		args[i] = script[word.Pos().Offset():word.End().Offset()]
	}
	command := strings.TrimSpace(strings.Join(args, " "))
	bind := bindGrepToArtifacts
	if args[0] == "git" {
		bind = bindGitDiffQuietExcludes
	} else if gateGrepHasFile(args) {
		return ""
	}
	if extra, ok := strings.CutPrefix(bind(command, artifacts), command); ok {
		return extra
	}
	return ""
}

// A redirected block passes its input to its children. A pipe only supplies
// the right side. Neither changes the input of the following statement.
func walkGateCalls(root syntax.Node, stdin bool, visit func(*syntax.Stmt, *syntax.CallExpr, bool)) {
	syntax.Walk(root, func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.Redirect, *syntax.Word:
			return false
		case *syntax.BinaryCmd:
			if n.Op == syntax.Pipe || n.Op == syntax.PipeAll {
				walkGateCalls(n.X, stdin, visit)
				walkGateCalls(n.Y, true, visit)
				return false
			}
		case *syntax.Stmt:
			input := stdin || redirectsGateInput(n.Redirs)
			if call, ok := n.Cmd.(*syntax.CallExpr); ok {
				visit(n, call, input)
				return false
			}
			if input != stdin && n.Cmd != nil {
				walkGateCalls(n.Cmd, input, visit)
				return false
			}
		}
		return true
	})
}

func redirectsGateInput(redirs []*syntax.Redirect) bool {
	for _, r := range redirs {
		if r.N != nil {
			if r.N.Value == "0" {
				return true
			}
			continue
		}
		switch r.Op {
		case syntax.RdrIn, syntax.RdrInOut, syntax.DplIn, syntax.Hdoc, syntax.DashHdoc, syntax.WordHdoc:
			return true
		}
	}
	return false
}
