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
	script := strings.Join(commands[first:last+1], "\n")
	if !strings.Contains(script, "\n") {
		return bindVerificationCommand(script, artifacts)
	}
	script = bindShellGateScript(script, artifacts)
	if first != last {
		return "set -e\n" + script
	}
	return script
}

// Bind only whole, single-line commands. Offsets in the original source
// keep heredocs, quoted strings, indentation and continuations intact.
func bindShellGateScript(script string, artifacts []domain.ArtifactContract) string {
	file, err := syntax.NewParser().Parse(strings.NewReader(script), "")
	if err != nil {
		// The configured shell owns syntax diagnostics and dialect extensions.
		return script
	}
	var out strings.Builder
	offset := 0
	syntax.Walk(file, func(node syntax.Node) bool {
		switch cmd := node.(type) {
		case *syntax.Redirect, *syntax.Word:
			return false
		case *syntax.BinaryCmd:
			// A pipeline supplies its own input, including when its right
			// side is a block or is written on a separate line.
			return cmd.Op != syntax.Pipe && cmd.Op != syntax.PipeAll
		case *syntax.Stmt:
			if _, ok := cmd.Cmd.(*syntax.CallExpr); !ok {
				return true
			}
			// Include a leading ! for verdict checks. Never redirect an
			// explicit input or append arguments after a shell terminator.
			if len(cmd.Redirs) > 0 || cmd.Semicolon.IsValid() || cmd.Pos().Line() != cmd.End().Line() {
				return false
			}
			start, end := int(cmd.Pos().Offset()), int(cmd.End().Offset())
			if start < offset || end > len(script) || start >= end {
				return false
			}
			lineStart := strings.LastIndexByte(script[:start], '\n') + 1
			trailing, _, _ := strings.Cut(script[end:], "\n")
			if strings.TrimSpace(script[lineStart:start]) != "" || strings.TrimSpace(trailing) != "" {
				return false
			}
			original := script[start:end]
			if bound := bindVerificationCommand(original, artifacts); bound != original {
				out.WriteString(script[offset:start])
				out.WriteString(bound)
				offset = end
			}
			return false
		}
		return true
	})
	if offset == 0 {
		return script
	}
	out.WriteString(script[offset:])
	return out.String()
}
