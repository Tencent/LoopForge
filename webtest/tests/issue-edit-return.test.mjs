import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Issue #7: editing from the detail drawer comes back to the same drawer and
// tab after save (and cancel); editing from the list stays on the list.
const issue = {
  id: 'edit-detail', projectId: 'project-1', number: 7, title: '编辑后回到详情', description: '旧描述',
  status: 'todo', priority: 'medium', source: 'local', repositoryIds: ['repo-1'],
};

test('editing from a detail link preserves unresolved relations until explicitly removed', async t => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const detail = { ...issue, parentId: 'parent', dependsOn: ['dep1', 'dep2'], autoDispatch: true };
  const saved = [];
  app.router.put('/api/issues', call => { saved.push(call.body); return call.body; });
  app.evaluate(`
    state.data.issues=[];
    state.issueDetailData={issue:${JSON.stringify(detail)}};
    openIssue(state.issueDetailData.issue);
  `);
  app.document.querySelector('#issueForm [name="description"]').value = 'updated';
  await app.evaluate('persistIssue(issueFromForm())');
  assert.equal(saved[0].parentId, detail.parentId);
  assert.deepEqual(saved[0].dependsOn, detail.dependsOn);
  assert.equal(saved[0].autoDispatch, true);
  app.evaluate(`
    state.data.issues=[{id:'dep1',projectId:'project-1',number:1,title:'First'}];
    openIssue(${JSON.stringify(detail)});
  `);
  assert.equal(app.document.querySelectorAll('#issueDependsOnChecks input:checked').length, 2);
  app.document.querySelector('#issueForm [name="parentId"]').value = '';
  app.document.querySelector('#issueDependsOnChecks input[value="dep2"]').checked = false;
  await app.evaluate('persistIssue(issueFromForm())');
  assert.equal(saved[1].parentId, '');
  assert.deepEqual(saved[1].dependsOn, ['dep1']);
});

test('choosing a LOOP for a direct requirement saves LOOP delivery before start preflight', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const direct = { ...issue, workflowId: '', sopMode: 'none', automationState: 'ignored' };
  const flow = { id: 'project-delivery', name: 'Project delivery', projectId: issue.projectId, status: 'published', publishedRevision: 1 };
  app.router.put('/api/issues', call => {
    assert.equal(call.body.sopMode, 'sop');
    assert.equal(call.body.workflowId, flow.id);
    assert.equal(call.body.automationState, 'ignored');
    return { ...direct, ...call.body };
  });
  let preflight = null;
  app.router.post('/api/issues/edit-detail/dispatch-preflight', call => {
    preflight = call.body;
    return { workflowId: flow.id, steps: [], repositories: [] };
  });
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.issues=[${JSON.stringify(direct)}];
    state.data.workflows=[${JSON.stringify(flow)}];
    openIssue(state.data.issues[0]);
  `);
  const select = app.document.querySelector('#issueForm [name="workflowId"]');
  assert.equal(select.selectedOptions[0].textContent, 'No LOOP');
  assert.equal(app.evaluate('issueFromForm().sopMode'), 'none');
  select.value = flow.id;
  select.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  app.document.querySelector('#dispatchIssue').click();
  await settle(4);
  assert.deepEqual(preflight, { workflowId: flow.id, rerun: false, reopen: false });
  assert.equal(app.evaluate('state.data.issues[0].sopMode'), 'sop');
  app.document.querySelector('#confirmCancelBtn').click();
});

test('starting a LOOP from the editor waits for an attachment upload still in flight', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const flow = { id: 'project-delivery', name: 'Project delivery', projectId: issue.projectId, status: 'published', publishedRevision: 1 };
  const withFlow = { ...issue, workflowId: flow.id, sopMode: 'sop' };
  const order = [];
  let finishUpload;
  app.router.post('/api/issues/edit-detail/attachments', () => {
    order.push('upload');
    return new Promise(resolve => { finishUpload = resolve; });
  });
  app.router.put('/api/issues', call => { order.push('save'); return { ...withFlow, ...call.body }; });
  app.router.post('/api/issues/edit-detail/dispatch-preflight', () => {
    order.push('preflight');
    return { workflowId: flow.id, steps: [], repositories: [] };
  });
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.issues=[${JSON.stringify(withFlow)}];
    state.data.workflows=[${JSON.stringify(flow)}];
    openIssue(state.data.issues[0]);
    void addIssueEditFiles([new File(['<p>prototype</p>'],'prototype.html',{type:'text/html'})]);
  `);
  await settle(2);
  const dispatch = app.document.querySelector('#dispatchIssue');
  dispatch.click();
  await settle(4);
  assert.deepEqual(order, ['upload'], 'nothing is saved or started while the upload runs');
  assert.equal(dispatch.textContent, 'Uploading attachments…');

  finishUpload([{ id: 'att-1', name: 'prototype.html', kind: 'html', size: 16 }]);
  await settle(6);
  assert.deepEqual(order, ['upload', 'save', 'preflight']);
  app.document.querySelector('#confirmCancelBtn').click();
  await settle(2);

  order.length = 0;
  app.router.post('/api/issues/edit-detail/attachments', () => {
    order.push('upload');
    return new Promise(resolve => { finishUpload = resolve; });
  });
  app.evaluate(`void addIssueEditFiles([new File(['<p>second</p>'],'second.html',{type:'text/html'})])`);
  await settle(2);
  dispatch.click();
  await settle(2);
  finishUpload({ status: 500, body: { error: 'attachment upload failed' } });
  await settle(6);
  assert.deepEqual(order, ['upload'], 'a failed upload does not start the run');
  assert.match(app.document.querySelector('#toastContainer').textContent, /attachment upload failed/);
  assert.equal(dispatch.disabled, false);
});

test('starting a LOOP also waits for uploads added while it waits', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const flow = { id: 'project-delivery', name: 'Project delivery', projectId: issue.projectId, status: 'published', publishedRevision: 1 };
  const withFlow = { ...issue, workflowId: flow.id, sopMode: 'sop' };
  const order = [];
  const pending = [];
  app.router.post('/api/issues/edit-detail/attachments', () => {
    order.push('upload');
    return new Promise(resolve => pending.push(resolve));
  });
  app.router.put('/api/issues', call => { order.push('save'); return { ...withFlow, ...call.body }; });
  app.router.post('/api/issues/edit-detail/dispatch-preflight', () => {
    order.push('preflight');
    return { workflowId: flow.id, steps: [], repositories: [] };
  });
  app.router.post('/api/issues/edit-detail/dispatch', () => { order.push('dispatch'); return { id: 'task-1', issueId: withFlow.id, workflowId: flow.id, status: 'queued' }; });
  const add = name => app.evaluate(`void addIssueEditFiles([new File(['<p>${name}</p>'],'${name}.html',{type:'text/html'})])`);
  const added = name => [{ id: `att-${name}`, name: `${name}.html`, kind: 'html', size: 16 }];
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.issues=[${JSON.stringify(withFlow)}];
    state.data.workflows=[${JSON.stringify(flow)}];
    openIssue(state.data.issues[0]);
  `);
  add('first');
  await settle(2);
  const dispatch = app.document.querySelector('#dispatchIssue');
  dispatch.click();
  await settle(2);
  add('second');
  await settle(2);
  pending.shift()(added('first'));
  await settle(6);
  assert.deepEqual(order, ['upload', 'upload'], 'the upload added while waiting is still awaited');
  assert.equal(dispatch.textContent, 'Uploading attachments…');
  pending.shift()(added('second'));
  await settle(6);
  assert.deepEqual(order, ['upload', 'upload', 'save', 'preflight']);

  add('third');
  await settle(2);
  const start = app.document.querySelector('#confirmOkBtn');
  assert.equal(start.disabled, false);
  start.click();
  await settle(6);
  assert.deepEqual(order, ['upload', 'upload', 'save', 'preflight', 'upload'], 'confirming waits for an upload added during the dialog');
  pending.shift()(added('third'));
  await settle(8);
  assert.deepEqual(order, ['upload', 'upload', 'save', 'preflight', 'upload', 'dispatch']);
});

test('a failed upload added while starting a LOOP stops the start', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const flow = { id: 'project-delivery', name: 'Project delivery', projectId: issue.projectId, status: 'published', publishedRevision: 1 };
  const withFlow = { ...issue, workflowId: flow.id, sopMode: 'sop' };
  const order = [];
  const pending = [];
  app.router.post('/api/issues/edit-detail/attachments', () => {
    order.push('upload');
    return new Promise(resolve => pending.push(resolve));
  });
  app.router.put('/api/issues', call => { order.push('save'); return { ...withFlow, ...call.body }; });
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.issues=[${JSON.stringify(withFlow)}];
    state.data.workflows=[${JSON.stringify(flow)}];
    openIssue(state.data.issues[0]);
    void addIssueEditFiles([new File(['<p>first</p>'],'first.html',{type:'text/html'})]);
  `);
  await settle(2);
  const dispatch = app.document.querySelector('#dispatchIssue');
  dispatch.click();
  await settle(2);
  app.evaluate(`void addIssueEditFiles([new File(['<p>second</p>'],'second.html',{type:'text/html'})])`);
  await settle(2);
  pending.shift()([{ id: 'att-first', name: 'first.html', kind: 'html', size: 16 }]);
  pending.shift()({ status: 500, body: { error: 'second upload failed' } });
  await settle(8);
  assert.deepEqual(order, ['upload', 'upload'], 'a later upload that fails does not start the run');
  assert.match(app.document.querySelector('#toastContainer').textContent, /second upload failed/);
  assert.equal(dispatch.disabled, false);
});

test('saving an edit started from the detail drawer reopens that drawer on its tab', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  let stored = { ...issue };
  app.router.get('/api/issues/edit-detail', () => ({ issue: stored, comments: [] }));
  app.router.get('/api/issues/edit-detail/requirement', {});
  app.router.put('/api/issues', call => (stored = { ...stored, ...call.body }));
  app.evaluate(`state.projectFilter='project-1';state.data.issues=[${JSON.stringify(issue)}];state.data.tasks=[];state.data.runs=[]`);
  await app.evaluate(`openIssueDetail('edit-detail','overview')`);
  await settle(2);
  const drawer = app.document.querySelector('#issueDetailDrawer');
  const drawerBody = drawer.querySelector('#issueDetailBody');
  const tab = app.evaluate('state.issueDetailTab');
  drawerBody.scrollTop = 160;
  drawer.querySelector('[data-edit-issue]').click();
  assert.ok(app.document.querySelector('#issueModal').classList.contains('open'));
  assert.ok(!drawer.classList.contains('open'), 'the drawer steps aside while the editor is open');
  const form = app.document.querySelector('#issueForm');
  form.elements.description.value = '新描述';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  assert.ok(!app.document.querySelector('#issueModal').classList.contains('open'));
  assert.ok(drawer.classList.contains('open'), 'saving returns to the detail drawer');
  assert.equal(app.evaluate('state.issueDetailData?.issue?.id'), 'edit-detail');
  assert.equal(app.evaluate('state.issueDetailTab'), tab, 'on the tab it came from');
  assert.equal(drawerBody.scrollTop, 160, 'the previous reading position is restored');
  assert.equal(drawer.querySelector('#issueDetailStatus').textContent, '需求已保存');
  assert.equal(stored.description, '新描述');

  // Cancelling the editor also goes back to the drawer.
  drawer.querySelector('[data-edit-issue]').click();
  app.document.querySelector('#issueModal .issue-close').click();
  await settle(2);
  assert.ok(drawer.classList.contains('open'), 'cancel returns to the detail drawer');

  // Escape and the backdrop cancel the same way as the close button.
  drawer.querySelector('[data-edit-issue]').click();
  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  await settle(2);
  assert.ok(!app.document.querySelector('#issueModal').classList.contains('open'));
  assert.ok(drawer.classList.contains('open'), 'Escape returns to the detail drawer');
  drawer.querySelector('[data-edit-issue]').click();
  const modal = app.document.querySelector('#issueModal');
  modal.dispatchEvent(new app.window.Event('pointerdown', { bubbles: true }));
  await settle(2);
  assert.ok(!modal.classList.contains('open'));
  assert.ok(drawer.classList.contains('open'), 'the backdrop returns to the detail drawer');
  assert.equal(app.evaluate('state.issueDetailTab'), tab, 'on the tab it came from');

  // Editing from the list stays on the list.
  app.evaluate(`closeIssueDrawer();openIssue(state.data.issues[0])`);
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  assert.ok(!drawer.classList.contains('open'), 'a list edit does not open the drawer');
});

test('audited changes disclose before and after, with an accessible summary for older edits', async t => {
  const app = await loadApp();
  t.after(app.close);
  const recorded = {
    ...issue,
    operations: [
      { at: '2026-10-21T09:09:00Z', action: 'update', actor: 'Alex', detail: '描述 "旧" → "新"' },
      { at: '2026-10-22T09:09:00Z', action: 'update', actor: 'Alex', detail: '描述 changed', changes: [
        { field: '描述', before: '旧的 Markdown\n<unsafe>', after: '新的 Markdown', truncated: true },
      ] },
    ],
  };
  app.router.get('/api/issues/edit-detail', { issue: recorded, comments: [] });
  await app.evaluate("openIssueDetail('edit-detail','operations')");
  const [newEdit, oldEdit] = app.document.querySelectorAll('#issueDetailBody details');
  assert.equal(newEdit.open, false);
  assert.equal(oldEdit.open, false);
  assert.match(newEdit.querySelector('summary').textContent, /查看变更.*描述/);
  newEdit.open = true;
  assert.deepEqual([...newEdit.querySelectorAll('pre')].map(el => el.textContent), ['旧的 Markdown\n<unsafe>', '新的 Markdown']);
  assert.equal(newEdit.querySelector('unsafe'), null);
  assert.match(newEdit.textContent, /仅保留变更处的部分内容/);
  assert.match(oldEdit.textContent, /历史记录保存的是变更摘要/);
  assert.match(oldEdit.querySelector('.issue-operation-detail').textContent, /旧.*新/);
});
