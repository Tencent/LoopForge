import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// With many repositories every one starts checked; "select all" and "invert"
// let a requirement narrow down to one repository in two clicks.
test('repository list offers select all and invert', async (t) => {
  const app = await loadApp({ lang: 'zh' });
  t.after(app.close);
  const repos = ['a', 'b', 'c'].map(n => ({ id: `repo-${n}`, projectId: 'project-1', name: `svc-${n}`, defaultBranch: 'main' }));
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.repositories=${JSON.stringify(repos)};
    openIssue(null);
  `);
  const doc = app.document;
  const selected = () => JSON.parse(app.evaluate('JSON.stringify(selectedIssueRepositoryIds())'));
  const click = mode => doc.querySelector(`#issueRepoBulk [data-repo-bulk="${mode}"]`).click();
  assert.equal(doc.querySelector('#issueRepoBulk').hidden, false);
  assert.deepEqual(selected(), ['repo-a', 'repo-b', 'repo-c']);
  click('invert');
  assert.deepEqual(selected(), []);
  doc.querySelector('#issueRepoChecks input[value="repo-b"]').checked = true;
  click('invert');
  assert.deepEqual(selected(), ['repo-a', 'repo-c']);
  click('all');
  assert.deepEqual(selected(), ['repo-a', 'repo-b', 'repo-c']);
  // A single selected repository enables the work-branch input.
  click('invert');
  doc.querySelector('#issueRepoChecks input[value="repo-a"]').click();
  assert.equal(doc.querySelector('#issueForm [name="baseBranch"]').disabled, false);
  // One repository needs no bulk actions.
  app.evaluate(`state.data.repositories=[${JSON.stringify(repos[0])}];fillIssueRepositories('project-1')`);
  assert.equal(doc.querySelector('#issueRepoBulk').hidden, true);
});
