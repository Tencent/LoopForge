package web

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestLanguageSwitchOptionsAreRadios(t *testing.T) {
	attr := func(node *html.Node, key string) string {
		for _, a := range node.Attr {
			if a.Key == key {
				return a.Val
			}
		}
		return ""
	}
	for path, want := range map[string][]string{"index.html": {"langToggle", "workbenchLangToggle"}, "login.html": {"loginLang"}} {
		doc, err := html.Parse(strings.NewReader(readThemeSource(t, path)))
		if err != nil {
			t.Fatal(err)
		}
		var groups []string
		for group := range doc.Descendants() {
			if !slices.Contains(strings.Fields(attr(group, "class")), "lang-switch") {
				continue
			}
			id := attr(group, "id")
			groups = append(groups, id)
			if attr(group, "role") != "radiogroup" {
				t.Errorf("%s #%s should expose role=radiogroup", path, id)
			}
			var languages []string
			checked := 0
			for button := range group.Descendants() {
				value := attr(button, "data-lang-value")
				if button.Data != "button" || value == "" {
					continue
				}
				languages = append(languages, value)
				state := attr(button, "aria-checked")
				if attr(button, "role") != "radio" || (state != "true" && state != "false") {
					t.Errorf("%s #%s %s should expose role=radio and a valid aria-checked", path, id, value)
				}
				if state == "true" {
					checked++
				}
			}
			slices.Sort(languages)
			if !slices.Equal(languages, []string{"en", "zh"}) || checked != 1 {
				t.Errorf("%s #%s has languages %v and %d selected; want English and Chinese with one selected", path, id, languages, checked)
			}
		}
		slices.Sort(groups)
		if !slices.Equal(groups, want) {
			t.Errorf("%s language switches = %v; want %v", path, groups, want)
		}
	}
}
