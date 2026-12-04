package locale

import (
	_ "embed"
	"encoding/json"
)

//go:embed messages.en.json
var englishJSON []byte

//go:embed messages.vi.json
var vietnameseJSON []byte

var englishMessages = loadMessages(englishJSON)
var vietnameseMessages = loadMessages(vietnameseJSON)

func loadMessages(raw []byte) map[string]string {
	var messages map[string]string
	if err := json.Unmarshal(raw, &messages); err != nil {
		panic(err)
	}
	return messages
}

// EnglishMessage looks up a platform-authored message. Callers keep structured
// data and provide an appropriate fallback when a message is unknown.
func EnglishMessage(message string) (string, bool) {
	translated, ok := englishMessages[message]
	return translated, ok
}

// VietnameseMessage translates only known platform copy; a new English key
// remains available while its Vietnamese translation is being prepared.
func VietnameseMessage(text string) (string, bool) {
	if translated, ok := vietnameseMessages[text]; ok {
		return translated, true
	}
	return EnglishMessage(text)
}

// Message translates recognized platform copy and preserves unknown provider
// diagnostics and user-authored text byte for byte.
func (l Language) Message(text string) string {
	switch l {
	case English:
		if translated, ok := EnglishMessage(text); ok {
			return translated
		}
	case Vietnamese:
		if translated, ok := VietnameseMessage(text); ok {
			return translated
		}
	}
	return text
}
