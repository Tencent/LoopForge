package locale

import (
	_ "embed"
	"encoding/json"
)

//go:embed messages.en.json
var englishJSON []byte

var englishMessages = loadEnglishMessages()

func loadEnglishMessages() map[string]string {
	var messages map[string]string
	if err := json.Unmarshal(englishJSON, &messages); err != nil {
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

// Message translates recognized platform copy and preserves unknown text.
func (l Language) Message(text string) string {
	if l == English {
		if translated, ok := EnglishMessage(text); ok {
			return translated
		}
	}
	return text
}
