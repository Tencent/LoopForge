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
lastMedia.onload();
assert.equal(editor.querySelector('.vscode-media img'),lastMedia);
open('/movie.webm','vscode.videoPreview');
assert.equal(lastMedia.controls,true);
lastMedia.onloadedmetadata();
assert.equal(editor.querySelector('.vscode-media video'),lastMedia);
open('/file.txt');
assert.equal(editor.querySelector('.vscode-media'),null);
open('/a.png','imagePreview.previewEditor','ref=HEAD');
assert.equal(editor.querySelector('.vscode-media'),null);
`
	if output, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("media preview UI: %v\n%s", err, output)
	}
}
