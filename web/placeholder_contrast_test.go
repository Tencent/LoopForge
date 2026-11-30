package web

import (
	"math"
	"os"
	"path/filepath"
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

// Inherited custom properties win over var() fallbacks: once html[data-theme="dark"] defines --placeholder,
// `var(--placeholder,var(--muted-2))` never reaches a local --muted-2 override. Every scope that re-tints
// --muted-2 must therefore re-point --placeholder too, or its placeholders silently fall back to the
// global token (#scheduleModal dark 6.87 -> 5.38, dark sidebar task search 10.14 -> 5.38).
// The harness token block maps --muted-2 to --hui-tertiary, which in dark mode equals the global --muted-2
// (#6e6e78), so the lifted global --placeholder is exactly what those scopes want.
func TestPlaceholderFollowsLocalMutedOverrides(t *testing.T) {
	files, err := filepathGlobCSS()
	if err != nil {
		t.Fatal(err)
	}
	comment := regexp.MustCompile(`(?s)/\*.*?\*/`)
	rule := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	themeRoot := regexp.MustCompile(`^(:root|html|(html)?\[data-theme="(light|dark)"\])$`)
	themePrefix := regexp.MustCompile(`^(html)?\[data-theme="(light|dark)"\]\s+`)
	isThemeRoot := func(selector string) bool {
		for _, part := range strings.Split(selector, ",") {
			if !themeRoot.MatchString(strings.TrimSpace(part)) {
				return false
			}
		}
		return true
	}
	checked := map[string]bool{}
	for _, file := range files {
		css := comment.ReplaceAllString(placeholderReadCSS(t, file), "")
		rules := rule.FindAllStringSubmatch(css, -1)
		// A theme-prefixed rule (html[data-theme="dark"] .x) is covered when the unprefixed .x re-points
		// --placeholder at var(--muted-2): the var() resolves against the element's final --muted-2.
		repointed := map[string]bool{}
		for _, m := range rules {
			if placeholderDecl(m[2], "--placeholder") == "var(--muted-2)" {
				repointed[strings.TrimSpace(m[1])] = true
			}
		}
		for _, m := range rules {
			selector, body := strings.TrimSpace(m[1]), m[2]
			muted := placeholderDecl(body, "--muted-2")
			if muted == "" || isThemeRoot(selector) || muted == "var(--hui-tertiary)" {
				continue
			}
			checked[themePrefix.ReplaceAllString(selector, "")] = true
			if placeholderDecl(body, "--placeholder") == "" && !repointed[themePrefix.ReplaceAllString(selector, "")] {
				t.Errorf("%s: %q overrides --muted-2 (%s) but not --placeholder; its placeholders fall back to the global token", file, selector, muted)
			}
		}
	}
	for _, want := range []string{"#scheduleModal", ".platform-sidebar"} {
		if !checked[want] {
			t.Errorf("expected %s to be checked as a local --muted-2 override", want)
		}
	}
	sync := placeholderReadCSS(t, "sync.css")
	if got := placeholderDecl(placeholderRuleBody(t, sync, "#scheduleModal"), "--placeholder"); got != "var(--muted-2)" {
		t.Errorf("#scheduleModal --placeholder = %q, want var(--muted-2)", got)
	}
	nav := placeholderReadCSS(t, "app/navigation.css")
	if got := placeholderDecl(placeholderRuleBody(t, nav, ".platform-sidebar"), "--placeholder"); got != "var(--muted-2)" {
		t.Errorf(".platform-sidebar --placeholder = %q, want var(--muted-2)", got)
	}
}

// #issueDetailDrawer/#revisionModal/#runModal/#confirmModal were newly mapped onto harness tokens, which turned
// their --muted-2 into --hui-tertiary (light #runInput 3.17 -> 2.67). Their placeholders use --hui-muted instead,
// for bare input/textarea (via --placeholder) and for .input/.textarea alike.
func TestNewlyMappedModalPlaceholdersStayReadable(t *testing.T) {
	harness := placeholderReadCSS(t, "app/harness-ui.css")
	const scopes = ":is(#issueDetailDrawer, #revisionModal, #runModal, #confirmModal)"
	if got := placeholderDecl(placeholderRuleBody(t, harness, scopes), "--placeholder"); got != "var(--hui-muted)" {
		t.Errorf("%s --placeholder = %q, want var(--hui-muted)", scopes, got)
	}
	if got := placeholderDecl(placeholderRuleBody(t, harness, scopes+" :is(.input, .select, .textarea)::placeholder"), "color"); got != "var(--placeholder)" {
		t.Errorf("%s .input placeholder color = %q, want var(--placeholder)", scopes, got)
	}
	tertiary := regexp.MustCompile(`(?m)^(.*)::placeholder\s*\{\s*color:\s*var\(--hui-tertiary\);\s*\}`)
	for _, m := range tertiary.FindAllStringSubmatch(harness, -1) {
		for _, id := range []string{"#issueDetailDrawer", "#revisionModal", "#runModal", "#confirmModal"} {
			if strings.Contains(m[1], id) {
				t.Errorf("%s must not use the --hui-tertiary placeholder rule", id)
			}
		}
	}
	for _, theme := range []string{":root", `html[data-theme="dark"]`} {
		body := placeholderRuleBody(t, harness, theme)
		muted := placeholderDecl(body, "--hui-muted")
		for _, surface := range []string{"--hui-surface", "--hui-canvas"} {
			if got := placeholderContrast(t, muted, placeholderDecl(body, surface)); got < 4.5 {
				t.Errorf("%s modal placeholder %s on %s contrast %.2f, want >= 4.5", theme, muted, surface, got)
			}
		}
	}
}

func filepathGlobCSS() ([]string, error) {
	var files []string
	for _, pattern := range []string{"*.css", "app/*.css"} {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		files = append(files, matches...)
	}
	return files, nil
}
