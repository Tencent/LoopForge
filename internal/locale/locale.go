package locale

import (
	"context"
	"net/http"
	"strings"
	"unicode"

	"golang.org/x/text/language"
)

// Language is the platform language, independent of the language of stored content.
type Language string

const (
	English Language = "en"
	Chinese Language = "zh"
	Cookie           = "loopforge_lang"
)

type languageKey struct{}

// Request uses a browser's explicit preference before its negotiated language.
// Calls without a language retain the legacy default used by integrations.
func Request(r *http.Request) Language {
	if explicit := Language(r.Header.Get("X-LoopForge-Language")); explicit == English || explicit == Chinese {
		return explicit
	}
	if cookie, err := r.Cookie(Cookie); err == nil {
		if explicit := Language(cookie.Value); explicit == English || explicit == Chinese {
			return explicit
		}
	}
	tags, _, err := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	if err != nil {
		return FromContext(r.Context())
	}
	for _, tag := range tags {
		base, _, _ := tag.Raw()
		switch base.String() {
		case "mul", "und": // Wildcards and unspecified languages carry no preference.
			continue
		case "zh":
			return Chinese
		default:
			return English
		}
	}
	return FromContext(r.Context())
}

func WithContext(ctx context.Context, lang Language) context.Context {
	return context.WithValue(ctx, languageKey{}, lang)
}

func FromContext(ctx context.Context) Language {
	if lang, _ := ctx.Value(languageKey{}).(Language); lang == English {
		return English
	}
	return Chinese
}

func (l Language) Text(zh, en string) string {
	if l == English {
		return en
	}
	return zh
}

// ForMessage is used for integrations such as chat bots which have no browser.
func ForMessage(text string) Language {
	if strings.TrimSpace(text) == "" || ContainsHan(text) {
		return Chinese
	}
	return English
}

func ContainsHan(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}
