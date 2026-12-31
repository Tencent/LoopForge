package web

import (
	"os/exec"
	"testing"
)

func TestWorkspaceMediaFollowsCurrentTab(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	script := `
const fs = require('node:fs'), assert = require('node:assert/strict');
const {document, html} = require('./hui_fake_dom.js').createDOM();
const editor = html('<div><div class="editor-group-container active"><div class="editor-container"></div></div></div>');
const page = fs.readFileSync('vscode.js','utf8');
const ext = fs.readFileSync('extensions/agentflow-workspace/extension.js','utf8');
const workspaceURL = '/api/runs/run/workspace';
const show = new Function('editor','document','workspaceURL','t',
  page.slice(page.indexOf('  const mediaFile ='),page.indexOf('  async function previewFile('))+';return showWorkspaceMedia;')(editor,document,workspaceURL,zh=>zh);
const create = document.createElement.bind(document);
let lastMedia, sync;
document.createElement = tag => {
  const node=create(tag);
  if (tag==='img'||tag==='video') { lastMedia=node; node.pause=()=>{}; }
  return node;
};
const group={viewColumn:1}, folder={uri:{authority:'run'}};
const vscode={window:{tabGroups:{activeTabGroup:group,onDidChangeTabs:fn=>{sync=fn},onDidChangeTabGroups:()=>{}}},
  commands:{executeCommand:async (id,path)=>{assert.equal(id,'agentflow.showWorkspaceMedia');show(path)}}};
eval(ext.slice(ext.indexOf('function uriQuery('),ext.indexOf('function File(')));
eval(ext.slice(ext.indexOf('function watchMediaTabs('),ext.indexOf('function activate(')));
watchMediaTabs({subscriptions:[]},folder);
function open(path,viewType,query='') {
  group.activeTab={input:{viewType,uri:{scheme:'agentflow',authority:'run',path,query}}};
  sync();
}
open('/dir/a?#.PNG','imagePreview.previewEditor');
assert.equal(lastMedia.src, workspaceURL+'/file?media=1&path=dir%2Fa%3F%23.PNG');
const media = new Map([[lastMedia.src, 'image/png']]);
lastMedia.onload();
assert.equal(editor.querySelector('.vscode-media img'),lastMedia);
open('/movie.webm','vscode.videoPreview');
media.set(lastMedia.src, 'video/webm');
assert.equal(lastMedia.controls,true);
lastMedia.onloadedmetadata();
assert.equal(editor.querySelector('.vscode-media video'),lastMedia);
open('/movie.MP4','vscode.videoPreview');
media.set(lastMedia.src, 'video/mp4');
open('/file.txt');
assert.equal(editor.querySelector('.vscode-media'),null);
open('/a.png','imagePreview.previewEditor','ref=HEAD');
assert.equal(editor.querySelector('.vscode-media'),null);

const bytes = Uint8Array.of(0x89, 0, 0xff);
const load = new Function('require', 'exports', 'fetch', ext + '\nreturn AgentFlowFS;');
const AgentFlowFS = load(() => ({EventEmitter: class {}}), {}, async url => {
  if (media.has(url)) return new Response(bytes, {headers: {'Content-Type':media.get(url)}});
  return Response.json({content:'text'});
});
const provider = new AgentFlowFS('run');
(async () => {
  for (const path of ['/dir/a?#.PNG','/movie.webm','/movie.MP4']) {
    assert.deepEqual(await provider.readFile({path}), bytes, path);
  }
  assert.equal(new TextDecoder().decode(await provider.readFile({path:'/note.txt'})), 'text');
})().catch(err => { console.error(err); process.exitCode = 1; });
`
	if output, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("media preview UI: %v\n%s", err, output)
	}
}
