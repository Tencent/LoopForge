package domain

import "unicode/utf8"

// ClipUTF8 cuts s to at most maxBytes bytes without splitting a UTF-8
// sequence. Byte-indexed slicing (s[:n]) can stop inside a multi-byte
// character: the half character then shows as U+FFFD once encoded to JSON, and
// a strict MySQL/MariaDB utf8mb4 column rejects the whole write with
// "Incorrect string value". Callers keep their byte budgets; only the cut
// point moves back to the previous character boundary.
//
// It backs off at most utf8.UTFMax-1 bytes, so malformed input cannot shrink
// the result to nothing; in that case the plain byte cut is kept.
func ClipUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	end := maxBytes
	for i := 0; i < utf8.UTFMax-1 && end > 0 && !utf8.RuneStart(s[end]); i++ {
		end--
	}
	if !utf8.RuneStart(s[end]) {
		end = maxBytes
	}
	return s[:end]
}

// TailUTF8 keeps at most maxBytes bytes from the end of s, starting on a
// character boundary. It is the tail-side counterpart of ClipUTF8 and moves
// forward at most utf8.UTFMax-1 bytes for the same reason.
func TailUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	start := len(s) - maxBytes
	for i := 0; i < utf8.UTFMax-1 && start < len(s) && !utf8.RuneStart(s[start]); i++ {
		start++
	}
	if start >= len(s) {
		return ""
	}
	if !utf8.RuneStart(s[start]) {
		start = len(s) - maxBytes
	}
	return s[start:]
}
