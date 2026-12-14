import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

for (const entry of ['dispatchIssue', 'triggerIssue', 'retriggerIssue']) {
  test(`legacy task history is explained before ${entry} dispatches the selected LOOP`, async (t) => {
    const app = await loadApp();
    t.after(app.close);
    app.router.put('/api/issues', ({ body }) => ({ ...body, id: 'issue-1' }));
    app.router.post('/api/issues/issue-1/dispatch', ({ body }) => ({
      status: 201, body: { id: 'new-task', issueId: 'issue-1', workflowId: body.workflowId, status: 'running' },
    }));
    app.evaluate(`(() => {
      const issue = { ...state.data.issues[0], id:'issue-1', status:'blocked', workflowId:'flow-1' };
      state.data.issues = [issue];
      state.data.tasks = [{ id:'old', issueId:issue.id, status:'failed' }];
      state.data.workflows = [{ id:'flow-1', name:'Selected', projectId:issue.projectId, nodes:[] }];
      openIssue(issue);
    })()`);
    await settle();
    const invoke = () => app.evaluate(entry === 'dispatchIssue' ? 'dispatchIssue()' : entry + "('issue-1','flow-1')");
    const posts = () => app.router.calls.filter(c => c.method === 'POST' && c.path === '/api/issues/issue-1/dispatch');
    for (const accept of [false, true]) {
      const pending = invoke();
      await settle();
      const modal = app.document.querySelector('#confirmModal');
      assert.equal(modal.classList.contains('open'), true);
      assert.match(modal.textContent, /旧任务未记录 LOOP/);
      assert.equal(posts().length, 0);
      modal.querySelector(accept ? '#confirmOkBtn' : '#confirmCancelBtn').click();
      await pending;
    }
    assert.deepEqual(posts().map(c => c.body), [{ rerun: true, workflowId: 'flow-1' }]);
  });
}
