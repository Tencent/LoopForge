package web

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func placeholderReadCSS(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// placeholderRuleBody returns the declarations of the first rule whose selector is exactly selector.
func placeholderRuleBody(t *testing.T, css, selector string) string {
	t.Helper()
	m := regexp.MustCompile(`(?:^|[}\n])\s*` + regexp.QuoteMeta(selector) + `\s*\{([^}]*)\}`).FindStringSubmatch(css)
	if m == nil {
		t.Fatalf("missing CSS rule %q", selector)
	}
	return m[1]
}

func placeholderDecl(body, property string) string {
	m := regexp.MustCompile(`(?:^|[;{\s])` + regexp.QuoteMeta(property) + `\s*:\s*([^;]+)`).FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func placeholderLuminance(t *testing.T, hex string) float64 {
	t.Helper()
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		t.Fatalf("expected #rrggbb color, got %q", hex)
	}
	var channels [3]float64
	for i := range channels {
		v, err := strconv.ParseUint(hex[i*2:i*2+2], 16, 8)
		if err != nil {
			t.Fatalf("bad color %q: %v", hex, err)
		}
		c := float64(v) / 255
		if c <= 0.03928 {
			c /= 12.92
		} else {
			c = math.Pow((c+0.055)/1.055, 2.4)
		}
		channels[i] = c
	}
	return 0.2126*channels[0] + 0.7152*channels[1] + 0.0722*channels[2]
}

func placeholderContrast(t *testing.T, fg, bg string) float64 {
	a, b := placeholderLuminance(t, fg), placeholderLuminance(t, bg)
	return (math.Max(a, b) + 0.05) / (math.Min(a, b) + 0.05)
}

// Placeholders must stay readable (WCAG AA 4.5:1) on every dark surface they can sit on, and the
// command palette placeholder must not fall back to the tertiary token (2.79:1 light, 3.65:1 dark).
func TestPlaceholderTextKeepsReadableContrast(t *testing.T) {
	frame := placeholderReadCSS(t, "app/frame.css")
	dark := placeholderRuleBody(t, frame, `html[data-theme="dark"]`)
	placeholder := placeholderDecl(dark, "--placeholder")
	if placeholder == "" {
		t.Fatal(`html[data-theme="dark"] must define --placeholder`)
	}
	for _, surface := range []string{"--bg", "--bg-soft", "--panel", "--panel-2", "--panel-3"} {
		bg := placeholderDecl(dark, surface)
		if got := placeholderContrast(t, placeholder, bg); got < 4.5 {
			t.Errorf("dark placeholder %s on %s %s contrast %.2f, want >= 4.5", placeholder, surface, bg, got)
		}
	}
	// Light mode keeps main's placeholder colour: the fallback only kicks in when --placeholder is unset.
	if light := placeholderRuleBody(t, frame, `html[data-theme="light"]`); placeholderDecl(light, "--placeholder") != "" {
		t.Error(`html[data-theme="light"] must not override --placeholder`)
	}

	styles := placeholderReadCSS(t, "styles.css")
	if !strings.Contains(styles, "input::placeholder,textarea::placeholder{color:var(--placeholder,var(--muted-2))}") {
		t.Error("generic input/textarea placeholder must use var(--placeholder,var(--muted-2))")
	}

	product := placeholderReadCSS(t, "product-v3.css")
	if got := placeholderDecl(placeholderRuleBody(t, product, ".command-search input::placeholder"), "color"); !strings.HasPrefix(got, "var(--hui-muted") {
		t.Errorf(".command-search input::placeholder color = %q, want var(--hui-muted,…)", got)
	}
	harness := placeholderReadCSS(t, "app/harness-ui.css")
	for _, theme := range []string{":root", `html[data-theme="dark"]`} {
		body := placeholderRuleBody(t, harness, theme)
		muted, surface := placeholderDecl(body, "--hui-muted"), placeholderDecl(body, "--hui-surface")
		if got := placeholderContrast(t, muted, surface); got < 4.5 {
			t.Errorf("%s command palette placeholder %s on %s contrast %.2f, want >= 4.5", theme, muted, surface, got)
		}
	}
}
