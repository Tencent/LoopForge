import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, settle, WEB_ROOT } from '../lib/load-app.mjs';

const escape = (app) => app.document.dispatchEvent(
  new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));

// The attachment preview opens on top of the issue drawer. One Escape must close
// only the preview; the drawer used to close with it, stranding the user on the
// list and making every later drawer action land on nothing.
test('one Escape closes the attachment preview and keeps the issue drawer open', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`{
    state.drawerOpen=true;
    document.getElementById('issueDetailDrawer').classList.add('open');
    const modal=ensureReqAssetPreviewModal();
    modal.classList.add('open');
  }`);
  const drawer = () => app.document.getElementById('issueDetailDrawer').classList.contains('open');
  const preview = () => app.document.getElementById('reqAssetPreviewModal').classList.contains('open');
  assert.equal(preview(), true);
  escape(app);
  assert.equal(preview(), false, 'the preview stays open after Escape');
  assert.equal(drawer(), true, 'Escape closed the issue drawer together with the preview');
  // The next Escape closes the drawer itself.
  escape(app);
  assert.equal(drawer(), false);
});

test('a toast or panel above the drawer still closes before the drawer', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`{
    state.drawerOpen=true;
    document.getElementById('issueDetailDrawer').classList.add('open');
    document.getElementById('requirementModal').classList.add('open');
  }`);
  escape(app);
  assert.equal(app.document.getElementById('requirementModal').classList.contains('open'), false);
  assert.equal(app.document.getElementById('issueDetailDrawer').classList.contains('open'), true);
});

test('artifact sizes use the unit that fits instead of rounding every file up to 1 KB', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  assert.equal(app.evaluate('artifactSizeText(13)'), '13 B');
  assert.equal(app.evaluate('artifactSizeText(0)'), '0 B');
  assert.equal(app.evaluate('artifactSizeText(2048)'), '2.0 KB');
  assert.equal(app.evaluate('artifactSizeText(1536)'), '1.5 KB');
  assert.equal(app.evaluate('artifactSizeText(5 * 1024 * 1024)'), '5.0 MB');
});

test('artifact rows and the prototype header use the same size unit', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const row = app.evaluate('nodeArtifactCardHTML({id:"a1",name:"result.md",size:13})');
  assert.match(row, /13 B/);
  assert.doesNotMatch(row, /1 KB/);
  const proto = app.evaluate(`runHtmlPrototypePreviewHTML({id:"r1",workflowSnapshot:{}}, [{id:"h1",name:"page.html",kind:"html",size:13}], 0)`);
  assert.match(proto, /13 B/);
  assert.doesNotMatch(proto, /1 KB/);
});

// The approvals list is built from /api/runs, whose workflow snapshot carries no
// nodes; a paused run therefore fell back to the generic "确认" label instead of
// the step it actually stopped at.
test('a paused run names the step it stopped at, not the generic approval label', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const run = {
    id: 'run-paused', projectId: 'p1', status: 'waiting', pauseRequested: true, workflowId: 'sweep-slow',
    createdAt: '2026-12-14T03:00:00Z',
    executionContext: { responsibleUserId: 7, projectId: 'p1' },
    workflowSnapshot: { id: 'sweep-slow', name: '慢任务', version: 1, revision: 1 },
    nodes: { slow: { status: 'waiting_approval', attempt: 1 } },
  };
  app.router.get('/api/runs/run-paused', run);
  app.router.get('/api/runs', [{ ...run, workflowSnapshot: { id: 'sweep-slow', name: '慢任务', version: 1, revision: 1 } }]);
  app.router.get('/api/tasks', []);
  app.router.get('/api/issues', []);
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];state.projectFilter='p1';
    state.data.issues=[];state.data.tasks=[];
    state.data.runs=${JSON.stringify([{ ...run, workflowSnapshot: { id: 'sweep-slow', name: '慢任务', version: 1, revision: 1 } }])};
  `);
  await app.evaluate('renderApprovals(true)');
  const card = app.document.querySelector('#approvalList .ap-card');
  assert.ok(card, 'no paused card rendered');
  const meta = card.querySelector('.ap-meta').textContent.replace(/\s+/g, ' ');
  assert.match(meta, /暂停于「slow」/);
  assert.doesNotMatch(meta, /暂停于「确认」/);
});

test('English mode still translates built-in and generic LOOP names', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const welcome = { id: 'welcome-workflow', name: '平台验收 · 脚本与审批', projectId: 'platform', nodes: [], edges: [] };
  const cardHTML = app.evaluate(`sopCardTitle(${JSON.stringify(welcome)})`);
  const { dom: cardDom, host: card } = await translatedInEnglish(cardHTML);
  t.after(() => cardDom.window.close());
  assert.equal(card.querySelector('h3').textContent, 'Platform check · script & approval');
  app.evaluate(`state.workflow=${JSON.stringify(welcome)}; renderFlowHeader();`);
  const header = app.document.getElementById('flowCommandTitle');
  assert.equal(header.hasAttribute('data-i18n-skip'), false);
  assert.equal(header.textContent, 'Platform check · script & approval');

  // Generic templates are platform copy too, not a name a user typed.
  const generic = { id: 'generic-frontend-delivery', name: '通用前端交付 LOOP', generic: true, nodes: [], edges: [] };
  const genericHTML = app.evaluate(`sopCardTitle(${JSON.stringify(generic)})`);
  const { dom: genericDom, host: genericCard } = await translatedInEnglish(genericHTML);
  t.after(() => genericDom.window.close());
  assert.equal(genericCard.querySelector('h3').textContent, 'Generic frontend delivery LOOP');
});

// Names people typed are data: English mode must show them as typed. The LOOP
// list card and the designer header used to rewrite "UIWalk 失败" into
// "UIWalk Failed" while the option list and the name input kept the original.
async function translatedInEnglish(html) {
  const dom = new JSDOM('<!doctype html><html data-lang="en"><body></body></html>', {
    runScripts: 'outside-only', url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  const host = dom.window.document.createElement('div');
  host.innerHTML = html;
  dom.window.document.body.appendChild(host);
  await new Promise((resolve) => setTimeout(resolve, 30));
  return { dom, host };
}

test('English mode keeps LOOP names as typed in the list card and the designer header', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const workflow = { id: 'uiwalk-fail', name: 'UIWalk 失败', projectId: 'p1', status: 'published', version: 2, nodes: [], edges: [] };
  const cardHTML = app.evaluate(`sopCardTitle(${JSON.stringify(workflow)})`);
  const { dom: cardDom, host: card } = await translatedInEnglish(cardHTML);
  t.after(() => cardDom.window.close());
  assert.equal(card.querySelector('h3').textContent, 'UIWalk 失败');

  app.evaluate(`
    state.workflow=${JSON.stringify(workflow)};
    renderFlowHeader();
  `);
  const header = app.document.getElementById('flowCommandTitle');
  const { dom: headerDom, host: translatedHeader } = await translatedInEnglish(header.outerHTML);
  t.after(() => headerDom.window.close());
  const translatedTitle = translatedHeader.querySelector('#flowCommandTitle');
  assert.equal(translatedTitle.textContent, 'UIWalk 失败');
  assert.equal(translatedTitle.getAttribute('title'), 'UIWalk 失败');

  // With no LOOP open, the placeholder still switches to English.
  app.evaluate(`state.workflow=null; renderFlowHeader();`);
  const placeholder = app.document.getElementById('flowCommandTitle');
  assert.equal(placeholder.hasAttribute('data-i18n-skip'), false);
  const { dom: placeholderDom, host: translatedPlaceholder } = await translatedInEnglish(placeholder.outerHTML);
  t.after(() => placeholderDom.window.close());
  assert.equal(translatedPlaceholder.querySelector('#flowCommandTitle').textContent, 'Select or create a LOOP');
});
