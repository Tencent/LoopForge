import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Issue #7: editing from the detail drawer comes back to the same drawer and
// tab after save (and cancel); editing from the list stays on the list.
const issue = {
  id: 'edit-detail', projectId: 'project-1', number: 7, title: '编辑后回到详情', description: '旧描述',
  status: 'todo', priority: 'medium', source: 'local', repositoryIds: ['repo-1'],
};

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
  const tab = app.evaluate('state.issueDetailTab');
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
