package locale

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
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

// verbPattern matches one fmt verb without the surrounding text.
var verbPattern = regexp.MustCompile(`%[-+# 0-9.]*[a-zA-Z]`)

// englishTemplate is a dictionary entry whose Chinese key carries fmt verbs:
// the text it produced at runtime has to be matched, then rewritten with the
// same values in the English copy.
type englishTemplate struct {
	pattern *regexp.Regexp
	// english holds the English template split at each verb, so len(english)
	// is one more than the number of captured values.
	english []string
}

// englishTemplates lists the dictionary entries that carry fmt verbs, longest
// key first so a more specific sentence wins over a shorter one it contains.
var englishTemplates = buildEnglishTemplates(englishMessages)

func buildEnglishTemplates(messages map[string]string) []englishTemplate {
	keys := make([]string, 0, len(messages))
	for key := range messages {
		if strings.Contains(key, "%") {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	templates := make([]englishTemplate, 0, len(keys))
	for _, key := range keys {
		zhParts := splitTemplate(key)
		enParts := splitTemplate(messages[key])
		if len(zhParts) < 2 || len(zhParts) != len(enParts) {
			continue
		}
		templates = append(templates, englishTemplate{
			pattern: regexp.MustCompile(`^` + joinTemplatePattern(zhParts) + `$`),
			english: enParts,
		})
	}
	return templates
}

// splitTemplate splits text at each fmt verb; the verbs themselves are dropped.
func splitTemplate(text string) []string {
	parts := make([]string, 0, 4)
	rest := text
	for {
		loc := verbPattern.FindStringIndex(rest)
		if loc == nil {
			break
		}
		parts = append(parts, rest[:loc[0]])
		rest = rest[loc[1]:]
	}
	return append(parts, rest)
}

// joinTemplatePattern turns the literal parts into one anchored pattern that
// captures each verb's runtime value.
func joinTemplatePattern(parts []string) string {
	var b strings.Builder
	for i, part := range parts {
		if i > 0 {
			b.WriteString(`(.*?)`)
		}
		b.WriteString(regexp.QuoteMeta(part))
	}
	return b.String()
}

// EnglishMessageTemplate translates a message that was formatted from a
// dictionary template, keeping the values the template was filled with.
// It is tried after the exact lookup so fixed sentences always win.
func EnglishMessageTemplate(message string) (string, bool) {
	if !ContainsHan(message) {
		return message, false
	}
	for _, template := range englishTemplates {
		matches := template.pattern.FindStringSubmatch(message)
		if matches == nil {
			continue
		}
		var b strings.Builder
		b.WriteString(template.english[0])
		for i, value := range matches[1:] {
			b.WriteString(value)
			b.WriteString(template.english[i+1])
		}
		return b.String(), true
	}
	return "", false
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
