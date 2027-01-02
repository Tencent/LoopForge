package web

import (
	"io/fs"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"testing"
)

// Browsers fall back to the host iframe's title as a tooltip for any element
// inside the frame without its own title, so the chat frame must not set one.
func TestNativeChatFrameHasNoTitleTooltip(t *testing.T) {
	html, err := os.ReadFile("index.html")
	if err != nil {
		t.Fatal(err)
	}
	tag := regexp.MustCompile(`<iframe[^>]*id="chatNextFrame"[^>]*>`).Find(html)
	if tag == nil {
		t.Fatal("index.html is missing the chatNextFrame iframe")
	}
	if regexp.MustCompile(`\stitle=`).Match(tag) {
		t.Errorf("chatNextFrame must not have a title attribute: %s", tag)
	}
	if !strings.Contains(string(tag), `aria-label="LoopForge 工作台"`) {
		t.Errorf("chatNextFrame should keep an aria-label for accessibility: %s", tag)
	}
	bundle, err := readAppBundle()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(bundle), "frame.title=") {
		t.Error("app bundle must not assign frame.title on the chat frame")
	}
}

func TestNativeChatDocumentClickClosesProfilePopover(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	script := `
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const bundle = fs.readFileSync(process.argv[1], 'utf8');
function source(name) {
  const match = new RegExp('^(?:async )?function ' + name + '\\(', 'm').exec(bundle);
  assert(match, name);
  const tail = bundle.slice(match.index);
  const next = /\n(?:async )?function |\n(?:let|const) [A-Za-z]/.exec(tail);
  return next ? tail.slice(0, next.index) : tail;
}
const classes = new Set(['is-open']);
let expanded = 'true';
let closes = 0;
const profileWrap = {classList: {remove(name) { classes.delete(name); closes++; }}};
const userBadge = {setAttribute(name, value) { assert.equal(name, 'aria-expanded'); expanded = value; closes++; }};
const frameWindow = {};
const frame = {dataset: {src: 'native'}, contentWindow: frameWindow, addEventListener() {}};
const listeners = new Map();
const elements = {'#userProfileWrap': profileWrap, '#userBadge': userBadge, '#chatNextFrame': frame};
const context = {
  assert, URL,
  $: selector => elements[selector] || null,
  window: {addEventListener(type, listener) { listeners.set(type, listener); }},
  location: {origin: 'https://loopforge.test'},
  history: {replaceState() {}},
  document: {body: {classList: {contains: () => false}}},
  state: {data: {projects: []}},
  nativeChatProjectId: () => 'p1',
  postNativeChatProject() {},
  postPendingChatIssueMention() {},
  finishBootLoader() {},
};
vm.createContext(context);
vm.runInContext(source('closeUserProfilePopover'), context);
vm.runInContext(source('mountNativeChat'), context);
context.mountNativeChat();
const receive = listeners.get('message');
function send(origin, window, type = 'agentflow-document-click') {
  classes.add('is-open');
  expanded = 'true';
  const before = closes;
  receive({origin, source: window, data: {type}});
  return closes - before;
}
assert.equal(send(context.location.origin, frameWindow), 2);
assert.equal(classes.has('is-open'), false);
assert.equal(expanded, 'false');
assert.equal(send('https://attacker.invalid', frameWindow), 0);
assert.equal(send(context.location.origin, {}), 0);
assert.equal(send(context.location.origin, frameWindow, 'agentflow-chat-layout'), 0);
assert.equal(classes.has('is-open'), true);
`
	out, err := exec.Command(node, "-e", script, appBundlePath(t)).CombinedOutput()
	if err != nil {
		t.Fatalf("native chat outside-click bridge failed: %v\n%s", err, out)
	}
}

// Mermaid loads additional chunks on demand. Go's default directory embed
// excludes underscore-prefixed chunks, so verify every emitted module import.
func TestNativeChatLazyImportsAreEmbedded(t *testing.T) {
	imports := regexp.MustCompile(`(?:from\s*|import\s*\(?\s*)["'](\./[^"']+\.js)["']`)
	err := fs.WalkDir(Files, "native-chat/assets", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".js") {
			return nil
		}
		source, err := fs.ReadFile(Files, name)
		if err != nil {
			return err
		}
		for _, match := range imports.FindAllSubmatch(source, -1) {
			dependency := path.Join(path.Dir(name), string(match[1]))
			if _, err := fs.Stat(Files, dependency); err != nil {
				t.Errorf("%s imports missing module %s: %v", name, dependency, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
