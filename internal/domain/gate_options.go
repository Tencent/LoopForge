package domain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxAnswerOptions  = 10
	MaxAnswerLabelLen = 60
)

// NormalizeAnswerOptions is shared by the MCP tool, process monitor and
// engine. Only a free-standing human question may present answer choices.
func NormalizeAnswerOptions(options []string, decision string, hasRoute bool) error {
	if options == nil {
		return nil
	}
	if decision != "human" || hasRoute {
		return fmt.Errorf("answerOptions requires a human question without a route")
	}
	if len(options) < 2 || len(options) > MaxAnswerOptions {
		return fmt.Errorf("answerOptions requires 2 to %d choices", MaxAnswerOptions)
	}
	seen := make(map[string]bool)
	for i, option := range options {
		label := strings.TrimSpace(option)
		if label == "" || seen[label] || utf8.RuneCountInString(label) > MaxAnswerLabelLen || strings.IndexFunc(label, unicode.IsControl) >= 0 {
			return fmt.Errorf("answerOptions must be unique, nonempty single lines of at most %d characters", MaxAnswerLabelLen)
		}
		seen[label] = true
		options[i] = label
	}
	return nil
}
