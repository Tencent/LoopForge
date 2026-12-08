package web

import (
	"os/exec"
	"testing"
)

func TestWorkspacePreparationKeepsFinalStateAfterSlowPoll(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	script := `
const assert=require('node:assert/strict'),fs=require('node:fs');
const source=fs.readFileSync('vscode.js','utf8');
let editing=true,environmentState=null,preparingEnvironment=false,environmentPoll=0,environmentEpoch=0,environmentRetry=0;
const painted=[];function paintEnvironment(info){environmentState=info;painted.push(info)}
let completeAction,completePoll;
let action=()=>new Promise(resolve=>completeAction=resolve);
const workspaceRequest=()=>new Promise(resolve=>completePoll=resolve);
const runId='test';
let retryAction;const setTimeout=fn=>{retryAction=fn;return 2},clearTimeout=()=>{};
const setInterval=()=>1,clearInterval=()=>{};
eval(source.slice(source.indexOf('  async function refreshEnvironment('),source.indexOf('  let currentInfo=')));
(async()=>{
 const preparation=prepareEnvironment();
 assert.equal(preparingEnvironment,true);
 const slowPoll=refreshEnvironment();
 completeAction({status:'ready',steps:[{name:'索引',status:'ready'}]});await preparation;
 completePoll({status:'preparing'});await slowPoll;
 assert.equal(environmentState.status,'ready','slow poll must not replace the completed result');
 assert.equal(preparingEnvironment,false);
 action=async()=>{throw new Error('dependency missing')};await prepareEnvironment();
 assert.equal(environmentState.status,'failed');assert.equal(environmentState.error,'dependency missing');
 assert.equal(preparingEnvironment,false,'preparation failure must permit retry');
 action=async()=>{const e=new Error('temporarily reserved');e.code='workspace_busy';e.retryAfterMs=2000;throw e};await prepareEnvironment();
 assert.equal(environmentState.status,'busy','normal handoff reservation is not preparation failure');
 assert.equal(preparingEnvironment,false);assert.equal(typeof retryAction,'function','busy state must retry without a user click');
 action=async()=>({status:'ready'});await retryAction();assert.equal(environmentState.status,'ready','retry must recover after reservation ends');
 const previous=painted.length;editing=false;await prepareEnvironment();assert.equal(painted.length,previous,'read-only browsing must not execute preparation');
})().catch(err=>{console.error(err);process.exitCode=1});
`
	if output, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("workspace preparation UI: %v\n%s", err, output)
	}
}

func TestIDEStartupReusesPreparedEnvironment(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	script := `
const assert = require('node:assert/strict');
const { createDOM } = require('./hui_fake_dom.js');

async function openIDE({ status, readOnly = false, preparation, language, editorReady, restore = false, tree }) {
  const dom = createDOM();
  const { document, window } = dom;
  const host = dom.html('<div id="workbench"></div>');
  host.before = node => document.body.insertBefore(node, host);
  const appendChild = document.head.appendChild.bind(document.head);
  document.head.appendChild = node => {
    appendChild(node);
    if (node.tagName === 'SCRIPT' || node.tagName === 'LINK') queueMicrotask(() => node.onload());
    return node;
  };

  const preparationMethods = [];
  const restoreMethods = [];
  let restored = !restore;
  const commands = [];
  let startWorkbench;
  window.URLSearchParams = URLSearchParams;
  window.navigator = { language: 'zh-CN' };
  window.localStorage = { getItem: () => language };
  window.location = new URL('https://ide.test/vscode.html?run=test&embed=1');
  window.require = (_modules, start) => {
    startWorkbench = () => start({
      create() {},
      commands: { executeCommand: command => {
        if (command === 'agentflow.workspaceReady') return editorReady?.();
        commands.push(command);
      } }
    }, { URI: { from: value => value, parse: value => value } });
  };
  window.require.config = () => {};
  window.setInterval = () => 1;
  window.clearInterval = () => {};
  window.fetch = async (url, { method = 'GET', headers = {} } = {}) => {
    const response = body => ({ ok: true, json: async () => body });
    switch (url) {
      case '/api/runs/test/workspace':
        return response(restored ? { available: true, readOnly } : { available: false, restorable: true, unavailableStatus: 410 });
      case '/api/runs/test/workspace/restore':
        restoreMethods.push(method);
        if (method === 'POST') {
          assert.equal(headers.Prefer, 'respond-async');
          return response({ workspaceRestore: { status: 'restoring' } });
        }
        restored = true;
        return response({ status: 'restored' });
      case '/api/runs/test/workspace/use':
        return response({});
      case '/api/runs/test/workspace/tree?path=':
        return tree ? await tree : response({ entries: [{ path: 'readme.md', type: 'file' }] });
      case '/api/runs/test/workspace/file?path=readme.md':
        return response({ content: '# Safe text' });
      case '/api/runs/test/workspace/preparation':
        preparationMethods.push(method);
        return response(method === 'GET' ? { status } : await preparation);
      default:
        throw new Error('Unexpected request ' + method + ' ' + url);
    }
  };
  dom.load('boot.js');
  dom.load('vscode.js');
  await dom.settle();
  if (restore) {
    dom.advance(1000);
    await dom.settle();
  }
  assert.equal(typeof startWorkbench, 'function', 'the workbench should load in parallel with preparation');
  return {
    terminal: document.querySelector(language === 'en' ? 'button[aria-label="New terminal"]' : 'button[aria-label="新建终端"]'),
    status: document.querySelector('.vscode-toolbar-status'),
    preparationMethods, restoreMethods, commands, startWorkbench, settle: dom.settle, advance: dom.advance, document
  };
}

(async () => {
  const warm = await openIDE({ status: 'ready' });
  assert.deepEqual(warm.preparationMethods, ['GET'], 'a ready environment needs no preparation POST');
  assert.equal(warm.terminal.disabled, true, 'the terminal command needs the workbench');
  assert.match(warm.status.textContent, /正在加载内容/);
  assert.doesNotMatch(warm.status.textContent, /可编辑/, 'the toolbar must not claim Editable before the files are shown');
  warm.startWorkbench();
  await warm.settle();
  assert.equal(warm.terminal.disabled, false);
  assert.match(warm.status.textContent, /任务 IDE · 可编辑/);
  warm.terminal.onclick();
  assert.deepEqual(warm.commands, ['agentflow.newTerminal']);

  const slow = await openIDE({ status: 'ready' });
  slow.advance(12000);
  await slow.settle();
  assert.match(slow.document.querySelector('.vscode-boot').textContent, /工作区内容尚未显示.*新窗口打开/, 'a slow start explains the blank area and points to the new window');
  assert.match(slow.status.textContent, /内容未显示/);
  const [retryLoad, browse] = slow.document.querySelectorAll('.vscode-boot button');
  assert.equal(retryLoad.textContent, '重试加载');
  browse.onclick();
  await slow.settle();
  assert.equal(slow.document.querySelector('.vscode-files li button').textContent, 'readme.md');
  assert.match(slow.status.textContent, /只读/);
  slow.startWorkbench();
  await slow.settle();
  assert.match(slow.status.textContent, /可编辑/, 'a late editor still takes over from the fallback');

  let finishTree;
  const late = await openIDE({ status: 'ready', tree: new Promise(resolve => { finishTree = resolve; }) });
  late.advance(12000);
  await late.settle();
  late.document.querySelectorAll('.vscode-boot button')[1].onclick();
  await late.settle();
  late.startWorkbench();
  await late.settle();
  finishTree({ ok: false, status: 503, json: async () => ({ error: 'runner offline' }) });
  await late.settle();
  assert.equal(late.document.querySelector('.vscode-error')?.textContent ?? '', '', 'a late read-only failure must not cover the ready editor');
  assert.equal(late.document.querySelector('.vscode-boot').hidden, true);
  assert.match(late.status.textContent, /任务 IDE · 可编辑/);

  const failing = await openIDE({ status: 'ready', editorReady: () => { throw new Error('editor failed'); } });
  failing.advance(12000);
  await failing.settle();
  failing.document.querySelectorAll('.vscode-boot button')[1].onclick();
  await failing.settle();
  failing.document.querySelector('.vscode-files li button').onclick();
  await failing.settle();
  failing.startWorkbench();
  await failing.settle();
  const kept = failing.document.querySelector('.vscode-files');
  assert.ok(kept, 'a failed IDE start must keep the read-only view the user opened');
  assert.equal(failing.document.querySelector('.vscode-error')?.textContent ?? '', '');
  assert.match(kept.querySelector('.vscode-file-notice').textContent, /VS Code 启动失败.*editor failed/);
  assert.equal(kept.querySelector('pre').textContent, '# Safe text', 'the opened file stays readable');
  assert.match(failing.status.textContent, /只读/);

  let finishPreparation;
  const preparation = new Promise(resolve => { finishPreparation = resolve; });
  const cold = await openIDE({ status: 'unprepared', preparation });
  assert.deepEqual(cold.preparationMethods, ['GET', 'POST']);
  cold.startWorkbench();
  await cold.settle();
  assert.equal(cold.terminal.disabled, true);
  assert.match(cold.status.textContent, /正在准备终端环境/);
  finishPreparation({ status: 'ready' });
  await cold.settle();
  assert.equal(cold.terminal.disabled, false);
  assert.doesNotMatch(cold.status.textContent, /正在准备终端环境/);

  const viewer = await openIDE({ status: 'unprepared', readOnly: true });
  viewer.startWorkbench();
  await viewer.settle();
  assert.deepEqual(viewer.preparationMethods, [], 'read-only workspaces do not check or prepare a terminal environment');
  assert.equal(viewer.terminal.disabled, true);

  const restored = await openIDE({ readOnly: true, restore: true });
  assert.deepEqual(restored.restoreMethods, ['POST', 'GET'], 'wait for a recoverable workspace before opening the editor');
  restored.startWorkbench();
  await restored.settle();

  let rejectEditor;
  const english = await openIDE({readOnly:true,language:'en',editorReady:()=>new Promise((_,reject)=>rejectEditor=reject)});
  assert.equal(english.document.documentElement.lang,'en');
  assert.match(english.document.querySelector('.vscode-toolbar').textContent,/Task IDE.*Terminal.*Open in new window/);
  english.startWorkbench();
  assert.match(english.document.querySelector('.vscode-boot').textContent,/Starting VS Code/);
  rejectEditor(new Error('file provider unavailable'));
  await english.settle();
  assert.match(english.document.querySelector('.vscode-error').textContent,/Could not start VS Code.*file provider unavailable/);
  assert.match(english.status.textContent,/Content not shown/);
  const buttons = english.document.querySelectorAll('.vscode-error button');
  buttons[1].onclick();
  await english.settle();
  english.document.querySelector('.vscode-files li button').onclick();
  await english.settle();
  assert.equal(english.document.querySelector('.vscode-files pre').textContent,'# Safe text');
})().catch(error => { console.error(error); process.exitCode = 1; });
`
	if output, err := exec.Command(node, "-e", script).CombinedOutput(); err != nil {
		t.Fatalf("IDE startup: %v\n%s", err, output)
	}
}
