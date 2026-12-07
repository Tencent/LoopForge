import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, WEB_ROOT } from '../lib/load-app.mjs';

// A requirement only offers the LOOPs its own project can run: its own, shared
// ones and generic templates. Moving it to another project in the editor
// refreshes the list, so another project's private LOOP is not carried along
// (the server refuses that binding too).
test('issue LOOP choices follow the project the requirement is saved to', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const $ = (s) => app.document.querySelector(s);
  app.evaluate(`
    state.data.projects=[{id:'scope-a',name:'A',workflowId:'a-private'},{id:'scope-b',name:'B',workflowId:'b-own'}];
    state.data.workflows=[
      {id:'a-private',name:'A 私有',projectId:'scope-a',nodes:[]},
      {id:'a-shared',name:'A 共享',projectId:'scope-a',shared:true,nodes:[]},
      {id:'b-own',name:'B 自有',projectId:'scope-b',nodes:[]},
      {id:'tpl',name:'模板',generic:true,nodes:[]},
    ];
    state.data.issues=[];state.data.tasks=[];state.data.runs=[];
    state.projectFilter='scope-a';
  `);
  const ids = (projectId) => JSON.parse(app.evaluate(`JSON.stringify(runnableWorkflowOptions(${JSON.stringify(projectId)}).map(w=>w.id))`));
  assert.deepEqual(ids('scope-a'), ['a-private', 'a-shared', 'tpl']);
  assert.deepEqual(ids('scope-b'), ['a-shared', 'b-own', 'tpl']);
  assert.deepEqual(JSON.parse(app.evaluate(`JSON.stringify(runnableWorkflowOptions().map(w=>w.id))`)), ids('scope-a'), 'no argument keeps the current project');

  const options = () => [...$('#issueForm').elements.workflowId.options].map((o) => o.value).filter(Boolean);
  app.evaluate(`openIssue({id:'iss-a',projectId:'scope-a',kind:'requirement',source:'local',title:'A 的需求',status:'backlog',priority:'medium',workflowId:'a-private'})`);
  const f = $('#issueForm');
  assert.deepEqual(options(), ['a-private', 'a-shared', 'tpl']);
  assert.equal(f.elements.workflowId.value, 'a-private');

  f.elements.projectId.value = 'scope-b';
  f.elements.projectId.dispatchEvent(new app.window.Event('change'));
  assert.deepEqual(options(), ['a-shared', 'b-own', 'tpl'], 'the list follows the new project');
  assert.equal(f.elements.workflowId.value, 'b-own', 'a LOOP the new project cannot run falls back to its default');

  f.elements.workflowId.value = 'a-shared';
  f.elements.workflowId.dispatchEvent(new app.window.Event('change'));
  f.elements.projectId.value = 'scope-a';
  f.elements.projectId.dispatchEvent(new app.window.Event('change'));
  assert.equal(f.elements.workflowId.value, 'a-shared', 'a picked LOOP both projects can run is kept');

  // A no-LOOP requirement of another project offers that project's LOOPs.
  const pane = app.evaluate(`noSOPPaneHTML({id:'iss-b',projectId:'scope-b',kind:'requirement',sopMode:'none'})`);
  assert.match(pane, /value="b-own"/);
  assert.doesNotMatch(pane, /value="a-private"/);
});

// The server refuses another project's LOOP and translates the error itself
// for English requests (see TestIssueLoopScopeErrorsReadInEnglishFromAPI):
// the JSON error writer runs before any front-end rule. These rules stay as
// the front-end fallback for messages that reach it untranslated; LOOP and
// flow names are user data and stay as written.
test('issue LOOP scope errors read in English', async () => {
  const dom = new JSDOM('<html data-lang="en"><body></body></html>', { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  const t = (text) => dom.window.lfTranslate(text);
  assert.equal(t('LOOP「甲 私有部署」不属于当前项目且未共享'), 'LOOP "甲 私有部署" isn\'t in this project and isn\'t shared');
  assert.equal(t('流程「完整交付」里的 LOOP「甲 共享后取消」不属于当前项目且未共享，请在项目设置里调整该流程，或为需求直接选择 LOOP'),
    'LOOP "甲 共享后取消" in the flow "完整交付" isn\'t in this project and isn\'t shared. Adjust the flow in project settings, or choose a LOOP for the requirement');
  assert.equal(t('流程「默认流程」里的 LOOP「代码审查」不属于当前项目且未共享，请在项目设置里调整该流程，或为需求直接选择 LOOP'),
    'LOOP "代码审查" in the flow "Default LOOP" isn\'t in this project and isn\'t shared. Adjust the flow in project settings, or choose a LOOP for the requirement');
  assert.equal(t('保存失败：LOOP「代码审查」不属于当前项目且未共享'), 'Save failed: LOOP "代码审查" isn\'t in this project and isn\'t shared');
  assert.equal(t('密码需 6–72 个字节（一个汉字占 3 个字节）'), 'Passwords must be 6–72 bytes (a Chinese character takes 3 bytes)');
});
