import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('reopening a requirement uses fresh detail fields and updates the list cache', async t => {
  const app = await loadApp();
  t.after(app.close);
  const fresh = {
    ...structuredClone(app.evaluate('state.data.issues[0]')),
    title: 'Updated in another tab', description: 'New acceptance criteria',
    priority: 'high', status: 'backlog', updatedAt: '2026-12-11T08:00:00Z',
  };
  app.router.get('/api/issues/issue-1', { issue: fresh, comments: [] });
  await app.evaluate("openIssueDetail('issue-1', 'overview')");
  const detail = structuredClone(app.evaluate('state.issueDetailData.issue'));
  const cached = structuredClone(app.evaluate("state.data.issues.find(i=>i.id==='issue-1')"));
  for (const key of ['title', 'description', 'priority', 'status', 'updatedAt']) {
    assert.equal(detail[key], fresh[key], `drawer ${key}`);
    assert.equal(cached[key], fresh[key], `cached ${key}`);
  }
  assert.match(app.document.querySelector('#issueDetailDrawer').textContent, /Updated in another tab/);
});
