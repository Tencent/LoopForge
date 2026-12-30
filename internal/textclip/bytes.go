// Package textclip cuts text to byte budgets without splitting UTF-8 characters.
package textclip

import "unicode/utf8"

// Prefix returns at most n bytes. Only inspect the cut, not an entire stream.
// For malformed input retain the original byte cut after bounded backtracking.
func Prefix(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for i := n; i > n-utf8.UTFMax && i >= 0; i-- {
		if utf8.RuneStart(s[i]) {
			return s[:i]
		}
	}
	return s[:n]
}

// Suffix keeps at most the last n bytes. A full ring buffer can already
// start mid-rune, so check the boundary even when len(s) == n.
func Suffix(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) < n {
		return s
	}
	i := len(s) - n
	for end := i + min(n, utf8.UTFMax-1); i < end && !utf8.RuneStart(s[i]); i++ {
	}
	return s[i:]
}
