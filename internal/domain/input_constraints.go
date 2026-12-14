package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Input contracts belong to the resource. MySQL VARCHAR limits count Unicode
// code points, while legacy TEXT fields have a byte limit.
const (
	MaxIssueTitleLength = 512
	MaxRunInputBytes    = MaxRunTextBytes
)

func HasVisibleText(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool {
		return !unicode.IsSpace(r) && !unicode.IsControl(r) && !unicode.Is(unicode.Cf, r)
	}) >= 0
}

func DisplayName(value string) (string, error) {
	value = strings.TrimSpace(value)
	switch {
	case strings.IndexFunc(value, unicode.IsControl) >= 0:
		return "", errors.New("name must not contain control characters")
	case !HasVisibleText(value):
		return "", errors.New("name is required")
	case utf8.RuneCountInString(value) > MaxDisplayNameLength:
		return "", errors.New("name cannot exceed 255 characters")
	}
	return value, nil
}
