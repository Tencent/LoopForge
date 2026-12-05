// A requirement's status follows its newest LOOP task. Re-dispatching a
// settled requirement (已完成/评审中/已阻塞) as a fresh lane must show 进行中 while
// the new run works, both right after dispatch and after the periodic task
// sync, whose tie-break used to hand the issue back to the older task.
import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { get, post, list, track, cleanup, ensureProject, waitFor, waitRun } from '../lib/api.mjs';
import { cfg } from '../lib/env.mjs';
import { createWorkflow, script, approval, trackRun } from '../lib/fixtures.mjs';

const P = cfg.projectId;
let workflowId;

before(async () => {
  await ensureProject();
  // The gate keeps the first lane settled-but-waiting so a second lane can start.
  workflowId = await createWorkflow('issue-lane-status', [
    script('work', 'echo "lane $AGENTFLOW_RUN_ID"'),
    approval('gate', 'work'),
  ]);
});
after(cleanup);

const detailOf = async id => (await get(`/api/issues/${id}`)).issue;

async function newIssue(title) {
  const issue = await post('/api/issues', {
    projectId: P, title: `E2E ${title} ${cfg.runTag}`, description: 'e2e 自动化（会被删除）',
    priority: 'medium', kind: 'requirement', status: 'todo', workflowId,
  });
  track(`issue ${issue.id}`, async () => {
    await post(`/api/issues/${issue.id}/close`, {}, { expect: [200, 400, 404, 409] });
    await post(`/api/issues/${issue.id}/delete?force=true`, {}, { expect: [200, 204, 400, 404, 409] }).catch(() => {});
  });
  return issue;
}

test('a re-dispatched requirement shows 进行中 while the new lane runs', async () => {
  const issue = await newIssue('重派需求');
  const first = await post(`/api/issues/${issue.id}/dispatch`, { workflowId });
  trackRun(first.runId);
  await waitRun(first.runId, r => r.nodes?.gate?.status === 'waiting_approval', { timeoutMs: 120_000, label: 'first lane at gate' });
  // Settle the first lane so the requirement is no longer in progress.
  await post(`/api/issues/${issue.id}/close`, {}, { expect: [200, 409] });
  const reopened = await post(`/api/issues/${issue.id}/reopen`, {}, { expect: [200, 409] });
  assert.notEqual(reopened.status, 'in_progress', `reopened requirement should settle: ${reopened.status}`);

  const second = await post(`/api/issues/${issue.id}/dispatch`, { workflowId, rerun: true });
  trackRun(second.runId);
  const dispatched = await detailOf(issue.id);
  assert.equal(dispatched.status, 'in_progress', 'dispatch must mark the requirement 进行中 immediately');
  assert.equal(dispatched.latestTaskId, second.id, 'the requirement must point at the new lane');

  // The periodic sync must keep the active lane through the whole run. Both
  // lanes of a re-dispatch settle in the same millisecond, and the old
  // ID-text tie-break handed the requirement back to the first lane.
  const stable = await waitFor('issue stays in_progress through sync', async () => {
    await new Promise(r => setTimeout(r, 2500));
    const now = await detailOf(issue.id);
    return now.status === 'in_progress' && now.latestTaskId === second.id ? now : null;
  }, { timeoutMs: 30_000 });
  assert.equal(stable.status, 'in_progress');

  const tasks = list(await get('/api/tasks')).filter(t => t.issueId === issue.id);
  assert.ok(tasks.some(t => t.id === second.id && t.status === 'running'), `second lane task not running: ${JSON.stringify(tasks.map(t => [t.id, t.status]))}`);
});
