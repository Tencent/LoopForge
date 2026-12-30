package domain

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// dockerfileDirectives is the known instruction set of the B-level offline
// check (Q20): unknown instructions, malformed lines and statically
// recognizable structural errors are rejected; the check never executes an
// instruction, touches the network or builds an image (Q7/Q17).
var dockerfileDirectives = map[string]bool{
	"FROM": true, "RUN": true, "CMD": true, "LABEL": true, "EXPOSE": true,
	"ENV": true, "ADD": true, "COPY": true, "ENTRYPOINT": true, "VOLUME": true,
	"USER": true, "WORKDIR": true, "ARG": true, "ONBUILD": true,
	"STOPSIGNAL": true, "HEALTHCHECK": true, "SHELL": true, "MAINTAINER": true,
}

// dockerfileLogicalInstruction is one instruction after comments, blank lines
// and line continuations have been merged.
type dockerfileLogicalInstruction struct {
	line    int    // 1-based physical line where the instruction starts
	name    string // upper-cased directive name, empty when the line is not one
	content string // everything after the directive name
}

// ValidateDockerfileSyntax runs the B-level syntax and structure check on an
// embedded Dockerfile and returns the first problem found, located at its
// line whenever possible. Locked image versions and the root user are not
// checked; user instructions are never executed.
func ValidateDockerfileSyntax(content string) error {
	instructions, err := parseDockerfileInstructions(content)
	if err != nil {
		return err
	}
	return validateDockerfileInstructions(instructions)
}

// parseDockerfileInstructions merges physical lines into logical instructions.
// Heredoc bodies (`<<EOF` … terminator) are consumed without being parsed.
func parseDockerfileInstructions(content string) ([]dockerfileLogicalInstruction, error) {
	var out []dockerfileLogicalInstruction
	var current *dockerfileLogicalInstruction
	heredocTerminator := ""
	for i, physical := range strings.Split(content, "\n") {
		line := i + 1
		trimmed := strings.TrimSpace(physical)
		if heredocTerminator != "" {
			if trimmed == heredocTerminator {
				heredocTerminator = ""
			}
			continue
		}
		if current == nil {
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			// Strip one trailing comment so `RUN x  # note` keeps parsing.
			body := stripDockerfileTrailingComment(trimmed)
			name, rest := splitDockerfileDirective(body)
			current = &dockerfileLogicalInstruction{line: line, name: name, content: rest}
			if strings.HasSuffix(physical, "\\") || strings.HasSuffix(body, "\\") {
				continue
			}
			heredocTerminator = dockerfileHeredocTerminator(*current)
			out = append(out, *current)
			current = nil
			continue
		}
		// Blank and whole-line comment lines are removed by the Dockerfile
		// parser before continuation joining (comments do not continue even
		// when ending in `\`). Strip the CR of CRLF endings and trailing
		// spaces/tabs on content lines so a trailing `\` is still recognized.
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		raw := strings.TrimRight(strings.TrimSuffix(physical, "\r"), " \t")
		current.content += " " + strings.TrimSpace(strings.TrimSuffix(raw, "\\"))
		if !strings.HasSuffix(raw, "\\") {
			heredocTerminator = dockerfileHeredocTerminator(*current)
			out = append(out, *current)
			current = nil
		}
	}
	if current != nil {
		return nil, fmt.Errorf("Dockerfile 第 %d 行：结构错误：续行以 \\ 结束但没有后续内容", current.line)
	}
	return out, nil
}

// dockerfileHeredocTerminator returns the word that ends a `<<EOF` heredoc
// started by the instruction, or "" when the instruction has none.
var dockerfileHeredocPattern = regexp.MustCompile(`<<-?["']?([A-Za-z_][A-Za-z0-9_-]*)["']?`)

func dockerfileHeredocTerminator(instr dockerfileLogicalInstruction) string {
	match := dockerfileHeredocPattern.FindStringSubmatch(instr.content)
	if match == nil {
		return ""
	}
	return match[1]
}

// stripDockerfileTrailingComment removes a ` # ...` comment that sits outside
// quotes of a single physical line.
func stripDockerfileTrailingComment(line string) string {
	inQuotes := false
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuotes = !inQuotes
		case '#':
			if !inQuotes && i > 0 && (line[i-1] == ' ' || line[i-1] == '\t') {
				return strings.TrimRight(line[:i], " \t")
			}
		}
	}
	return line
}

// splitDockerfileDirective splits the directive name from its arguments.
func splitDockerfileDirective(line string) (name, rest string) {
	fields := strings.Fields(line)
	if len(fields) == 0 || strings.HasPrefix(fields[0], "-") {
		return "", line
	}
	rest = strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
	return strings.ToUpper(fields[0]), rest
}

// validateDockerfileInstructions applies the B-level syntax and structure
// rules to the merged instructions.
func validateDockerfileInstructions(instructions []dockerfileLogicalInstruction) error {
	stages := 0
	stageNames := map[string]bool{}
	seenFROM := false
	for _, instr := range instructions {
		if instr.name == "" {
			return fmt.Errorf("Dockerfile 第 %d 行：无法识别的指令语法", instr.line)
		}
		if !dockerfileDirectives[instr.name] {
			return fmt.Errorf("Dockerfile 第 %d 行：未知指令 %s", instr.line, instr.name)
		}
		args := splitDockerfileArgs(instr.content)
		if len(args) == 0 {
			return fmt.Errorf("Dockerfile 第 %d 行：指令 %s 缺少参数", instr.line, instr.name)
		}
		if err := checkDockerfileQuotes(instr); err != nil {
			return err
		}
		if instr.name == "CMD" || instr.name == "ENTRYPOINT" {
			if err := checkDockerfileExecArray(instr); err != nil {
				return err
			}
		}
		if instr.name == "FROM" {
			seenFROM = true
			if image := firstDockerfileImageArg(args); image == "" {
				return fmt.Errorf("Dockerfile 第 %d 行：FROM 缺少镜像名称", instr.line)
			}
			if name, ok := dockerfileStageName(args); ok {
				stageNames[strings.ToLower(name)] = true
			}
			stages++
			continue
		}
		if !seenFROM && instr.name != "ARG" {
			return fmt.Errorf("缺少有效 FROM：第一条 FROM 之前只允许 ARG 与注释（第 %d 行的 %s）", instr.line, instr.name)
		}
		if instr.name == "COPY" || instr.name == "ADD" {
			if index, ok := dockerfileCopyFromNumeric(args); ok && index >= stages {
				return fmt.Errorf("Dockerfile 第 %d 行：结构错误：COPY --from=%d 引用了不存在的构建阶段（当前共 %d 个阶段）", instr.line, index, stages)
			}
		}
	}
	if !seenFROM {
		return fmt.Errorf("缺少有效 FROM：Dockerfile 必须至少包含一条 FROM 指令")
	}
	return nil
}

// splitDockerfileArgs splits instruction arguments on whitespace. Flags
// (COPY --from=0) stay in the list; callers pick what they need.
func splitDockerfileArgs(content string) []string {
	return strings.Fields(content)
}

// firstDockerfileImageArg returns the image reference of a FROM, skipping
// build flags such as `--platform=...`.
func firstDockerfileImageArg(args []string) string {
	for _, arg := range args {
		if strings.HasPrefix(arg, "--") {
			continue
		}
		return arg
	}
	return ""
}

// dockerfileStageName extracts the `AS name` alias of a FROM instruction.
func dockerfileStageName(args []string) (string, bool) {
	for i, arg := range args {
		if !strings.EqualFold(arg, "AS") || i+1 >= len(args) {
			continue
		}
		return args[i+1], true
	}
	return "", false
}

// dockerfileCopyFromNumeric reports the numeric stage index of --from=N.
func dockerfileCopyFromNumeric(args []string) (int, bool) {
	for _, arg := range args {
		value, ok := strings.CutPrefix(arg, "--from=")
		if !ok || value == "" || value[0] == '-' || strings.Trim(value, "0123456789") != "" {
			continue
		}
		index := 0
		for _, digit := range value {
			index = index*10 + int(digit-'0')
		}
		return index, true
	}
	return 0, false
}

// checkDockerfileQuotes rejects an instruction whose double quotes never
// close; single quotes, heredoc bodies and escaped quotes (`\"`) are left
// alone.
func checkDockerfileQuotes(instr dockerfileLogicalInstruction) error {
	count := strings.Count(strings.ReplaceAll(instr.content, `\"`, ""), `"`)
	if count%2 != 0 {
		return fmt.Errorf("Dockerfile 第 %d 行：%s 的引号不成对", instr.line, instr.name)
	}
	return nil
}

// checkDockerfileExecArray validates the JSON exec form of CMD / ENTRYPOINT.
func checkDockerfileExecArray(instr dockerfileLogicalInstruction) error {
	args := splitDockerfileArgs(instr.content)
	if len(args) == 0 || !strings.HasPrefix(args[0], "[") {
		return nil
	}
	var array []any
	if err := json.Unmarshal([]byte(instr.content), &array); err != nil {
		return fmt.Errorf("Dockerfile 第 %d 行：%s 的 JSON 数组形式不合法", instr.line, instr.name)
	}
	return nil
}
