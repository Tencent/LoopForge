import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// The provider/user can return an exact locale dictionary key, or HTML-looking
// content. Neither is trusted platform copy, even inside a localized batch toast.
const rawError = 'SOP 运行';
const markupError = 'provider 需求<script>literal</script>';
const workflowName = 'SOP 运行';
const baseRun = {
  id: 'run-a', projectId: 'p1', status: 'waiting', workflowId: 'wf-1',
  workflowSnapshot: {
    id: 'wf-1', name: workflowName,
    nodes: [
      { id: 'build', type: 'agent', name: 'Build' },
      { id: 'accept', type: 'approval', name: 'Review', rejectTo: 'build' },
    ],
    edges: [{ source: 'build', target: 'accept' }],
  },
  nodes: { build: { status: 'succeeded' }, accept: { status: 'waiting_approval' } },
};
const prefixes = {
  en: { approve: 'Approved 0, 2 failed: ', reject: 'Sent back 0 runs, 2 failed: ', separator: ': ', join: '; ' },
  vi: { approve: 'Đã phê duyệt 0 lượt; 2 lượt thất bại: ', reject: 'Đã trả lại 0 lượt chạy; 2 lượt thất bại: ', separator: ': ', join: '; ' },
  zh: { approve: '已通过 0 条，2 条失败：', reject: '已退回 0 条，2 条失败：', separator: '：', join: '；' },
};

for (const lang of ['en', 'vi', 'zh']) {
  for (const action of ['approve', 'reject']) {
    test(`${lang}: batch ${action} localizes only trusted summary and keeps raw errors escaped`, async (t) => {
      const app = await loadApp({ lang });
      t.after(app.close);
      const runs = ['run-a', 'run-b'].map((id) => ({ ...baseRun, id }));
      app.router.post('/api/runs/run-a/' + action, { status: 409, body: { error: rawError } });
      app.router.post('/api/runs/run-b/' + action, { status: 409, body: { error: markupError } });
      app.evaluate(`
        state.currentUser={id:7,loginName:'reviewer'};
        state.data.projects=[{id:'p1',key:'SWP',name:'Sample',ownerId:7,members:[]}];
        state.data.runs=${JSON.stringify(runs)};
        state.approvalItems=${JSON.stringify(runs)};
        approvalSelection().add(approvalKey('run-a','accept'));
        approvalSelection().add(approvalKey('run-b','accept'));
      `);
      const pending = app.evaluate(action === 'approve'
        ? 'batchApproveApprovals()'
        : 'batchRejectApprovals()');
      await new Promise((resolve) => setTimeout(resolve, 50));
      const confirm = app.document.querySelector('#confirmOkBtn');
      assert.ok(confirm, 'bulk approval/rejection dialog must be visible');
      confirm.click();
      await pending;
      await new Promise((resolve) => setTimeout(resolve, 30));

      const { separator, join } = prefixes[lang];
      const expected = prefixes[lang][action]
        + [rawError, markupError].map((message) => workflowName + separator + message).join(join);
      const last = [...app.document.querySelectorAll('.toast-item-msg')].at(-1);
      assert.ok(last, 'real batch flow must render a toast');
      assert.equal(last.textContent, expected);
      assert.ok(last.hasAttribute('data-i18n-data'), 'raw message must bypass dictionary translation');
      assert.ok(last.hasAttribute('data-i18n-skip'));
      assert.equal(last.querySelector('script'), null, 'untrusted markup must never become DOM');
      assert.equal(app.router.calls.filter((call) => call.method === 'POST' && call.path.endsWith('/' + action)).length, 2);
    });
  }
}
