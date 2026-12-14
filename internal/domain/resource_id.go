package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxResourceIDLength matches the id columns of the catalog tables (varchar(64)).
const MaxResourceIDLength = 64

// MaxDisplayNameLength matches the name columns of the catalog tables
// (varchar(255)): projects, agents, workflows, sandboxes, repositories,
// rules, skills, MCP servers, schedule jobs and business domains.
const MaxDisplayNameLength = 255

// resourceIDReserved are characters a URL path segment cannot carry literally.
// A project or role id is a segment of its own API path (/api/projects/:id,
// /api/agents/:id), so an id holding one of them creates a record that can no
// longer be opened, edited or deleted.
const resourceIDReserved = `/\?#%`

// ValidateResourceID checks an identifier chosen for a new project or role.
// Existing records are not re-validated, so older ids stay editable.
func ValidateResourceID(id string) error {
	if id == "" {
		return errors.New("标识不能为空")
	}
	if utf8.RuneCountInString(id) > MaxResourceIDLength {
		return errors.New("标识不能超过 64 个字符")
	}
	// Clients percent-encode ".", ".." (%2E / %2E%2E); the router then
	// normalizes or rejects the path and the record is unreachable through
	// its own /api/projects/:id and /api/agents/:id endpoints.
	if id == "." || id == ".." {
		return errors.New("标识不能为 . 或 ..")
	}
	for _, r := range id {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(resourceIDReserved, r) {
			return errors.New("标识不能包含空格或 / \\ ? # % 字符")
		}
	}
	return nil
}
