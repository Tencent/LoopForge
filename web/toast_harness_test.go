package web

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestToastHarnessTheme(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	section := func(src, start, end string) string {
		i := strings.Index(src, start)
		if i < 0 {
			t.Fatalf("missing %q", start)
		}
		rest := src[i:]
		j := strings.Index(rest, end)
		if j < 0 {
			t.Fatalf("missing %q after %q", end, start)
		}
		return rest[:j]
	}

	css := section(read("platform.css"), "/* ================= 堆叠式 Toast 通知系统", "/* ================= 列表分页")
	for _, want := range []string{
		"background:var(--hui-surface)",
		"border:1px solid var(--hui-border)",
		"box-shadow:var(--hui-popover-shadow)",
		"color:var(--hui-text)",
		"var(--hui-sans)",
		".toast-item.toast-ok .toast-item-icon{color:var(--hui-success)}",
		".toast-item.toast-err .toast-item-icon{color:var(--hui-error)}",
		".toast-item.toast-warn .toast-item-icon{color:var(--hui-warn)}",
		".toast-item.toast-info .toast-item-icon{color:var(--hui-info)}",
		".toast-item-close{border:none;background:transparent;color:var(--hui-tertiary)",
		".toast-item-close:hover{background:var(--hui-soft);color:var(--hui-text)}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("platform.css toast section must contain %q", want)
		}
	}
	for _, banned := range []string{"border-left", "var(--panel)", "var(--line-strong)", "var(--green)", "var(--red)", "var(--amber)", "var(--blue)", "var(--muted-2)", "var(--hover)"} {
		if strings.Contains(css, banned) {
			t.Errorf("platform.css toast section must not use legacy %q", banned)
		}
	}

	js := section(read("app.js"), "function toast(", "\n}\n")
	for _, want := range []string{
		"{ok:'check',err:'alert',warn:'warning',info:'info'}",
		`<svg class="agent-icon harness-icon" data-icon="${icons[kind]}" width="16" height="16"`,
		`<svg class="agent-icon harness-icon" data-icon="close" width="14" height="14"`,
		`title="关闭"`,
		"window.AgentFlowHarnessIcons?.hydrate?.(item)",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("app.js toast() must contain %q", want)
		}
	}
	if strings.Index(js, "window.AgentFlowHarnessIcons?.hydrate?.(item)") < strings.Index(js, "container.appendChild(item)") {
		t.Error("app.js toast() must hydrate icons after inserting the item")
	}
	for _, banned := range []string{"✓", "⚠️", "ℹ️", ">×<"} {
		if strings.Contains(js, banned) {
			t.Errorf("app.js toast() must not use glyph icon %q", banned)
		}
	}
}

// Page headers keep their primary actions in the top-right corner (发布版本,
// 新建需求, 添加连接器…). A toast stacked there sat on the button the user was
// about to press, and the hover pause kept it alive, so the stack lives at the
// bottom-right and only lifts above sticky footers.
func TestToastStackStaysOffPageHeaderActions(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	platform := read("platform.css")
	rule := func(src, selector string) string {
		i := strings.Index(src, selector+"{")
		if i < 0 {
			t.Fatalf("missing rule %q", selector)
		}
		rest := src[i:]
		return rest[:strings.Index(rest, "}")+1]
	}
	container := rule(platform, ".toast-container")
	for _, want := range []string{"position:fixed", "right:24px", "bottom:24px"} {
		if !strings.Contains(container, want) {
			t.Errorf(".toast-container must contain %q, got %s", want, container)
		}
	}
	if strings.Contains(container, "top:") {
		t.Errorf(".toast-container must not be anchored to the top, got %s", container)
	}
	if strings.Contains(read("preferences.css"), ".toast-container") {
		t.Error("preferences.css must not move .toast-container back over the page header")
	}
	lift := "body:has(#settingsView.active, #kbConnDrawer.open, #kbDrawer.open, #repoDrawer.open) #toastContainer{bottom:84px}"
	if !strings.Contains(platform, lift) {
		t.Errorf("platform.css must lift the toast stack above sticky footers: %s", lift)
	}
	// The workbench composer (with its 发送 button) is about 125px tall at the
	// bottom of the chat iframe; a toast at bottom:24px sat on the send button.
	// Only an open conversation keeps the composer at the bottom; the home
	// page centres it, and a lifted toast landed on 发送 there on short
	// viewports. :where() keeps the specificity equal, so order still decides.
	chat := `body:has(#collaborationView.active:not(:where([data-chat-layout="home"]))) #toastContainer{bottom:`
	i := strings.Index(platform, chat)
	if i < 0 {
		t.Fatalf("platform.css must lift the toast stack above the workbench composer: %s…", chat)
	}
	var px int
	if _, err := fmt.Sscanf(platform[i+len(chat):], "%dpx}", &px); err != nil || px < 130 {
		t.Errorf("workbench toast lift must clear the ~125px composer, got %q (err %v)", platform[i:i+len(chat)+8], err)
	}
	// A drawer can stay open over the workbench. Both selectors have the same
	// specificity, so the later rule wins; the workbench lift is higher than the
	// 84px footer lift and clears the drawer footer too, so it must come last.
	if j := strings.Index(platform, lift); j >= 0 && j > i {
		t.Error("the workbench composer lift must come after the footer lift so a drawer open over the workbench does not drop the toast back to 84px")
	}
	// The chat frame reports its layout and the shell records it where the
	// lift's selector reads it.
	if src := read("app.js"); !strings.Contains(src, "message.type==='agentflow-chat-layout'") || !strings.Contains(src, "dataset.chatLayout=message.layout==='home'?'home':'conversation'") {
		t.Error("app.js must record the chat frame's layout on #collaborationView for the toast lift")
	}
	// Each drawer in the lift must be opened with the class the selector names.
	for drawer, script := range map[string]string{"kbDrawer": "app/evolution-ui.js", "kbConnDrawer": "app/knowledge.js", "repoDrawer": "app/repo_drawer.js"} {
		if src := read(script); !strings.Contains(src, "classList.add('open')") && !strings.Contains(src, "classList.contains('open')") {
			t.Errorf("%s no longer opens %s with the .open class the toast lift matches", script, drawer)
		}
	}
}
