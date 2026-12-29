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

// A branch typed for a repository survives unticking and ticking it again;
// saving with nothing ticked is refused instead of silently keeping the
// stored repositories without their branches.
test('repository branches survive bulk changes and an empty choice is refused', async (t) => {
  const app = await loadApp({ lang: 'zh' });
  t.after(app.close);
  const repos = ['a', 'b', 'c'].map(n => ({ id: `repo-${n}`, projectId: 'project-1', name: `svc-${n}`, defaultBranch: 'main' }));
  const issue = { id: 'i1', projectId: 'project-1', number: 1, title: 'T', status: 'todo', source: 'local', repositoryIds: ['repo-a', 'repo-b', 'repo-c'], repositoryBranches: { 'repo-b': 'feature/b' } };
  let puts = 0;
  app.router.put('/api/issues', (call) => { puts++; return { ...issue, ...call.body }; });
  app.evaluate(`state.projectFilter='project-1';state.data.repositories=${JSON.stringify(repos)};state.data.issues=[${JSON.stringify(issue)}];openIssue(state.data.issues[0])`);
  const doc = app.document;
  const branchOf = id => doc.querySelector(`#issueRepositoryBranches [data-repository-branch="${id}"]`)?.value;
  const baseline = id => doc.querySelector(`[data-repository-baseline="${id}"]`);
  baseline('repo-a').value = 'release/1.0';
  baseline('repo-c').value = 'release/2.0';
  assert.equal(branchOf('repo-b'), 'feature/b');
  doc.querySelector('#issueRepoBulk [data-repo-bulk="invert"]').click();
  doc.querySelector('#issueRepoChecks input[value="repo-b"]').click();
  assert.equal(doc.querySelector('#issueForm [name="baseBranch"]').value, 'feature/b', 'a lone repository shows its branch');
  doc.querySelector('#issueRepoChecks input[value="repo-a"]').click();
  assert.equal(branchOf('repo-b'), 'feature/b');
  const branches = JSON.parse(app.evaluate('JSON.stringify(issueFromForm().repositoryBranches)'));
  assert.deepEqual(Object.keys(branches).sort(), ['repo-a', 'repo-b'], 'only ticked repositories are sent');
  assert.equal(baseline('repo-a').value, 'release/1.0');
  assert.deepEqual(JSON.parse(app.evaluate('JSON.stringify(issueFromForm().repositoryBaseBranches)')),
    { 'repo-a': 'release/1.0', 'repo-b': '' }, 'hidden baselines are not submitted');
  doc.querySelector('#issueRepoBulk [data-repo-bulk="all"]').click();
  doc.querySelector('#issueRepoBulk [data-repo-bulk="invert"]').click();
  doc.querySelector('#issueForm').dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await new Promise(r => setTimeout(r, 50));
  assert.equal(puts, 0);
  assert.match(doc.querySelector('#toastContainer').textContent, /至少选择一个代码仓库/);
  await app.evaluate('dispatchIssue()');
  assert.equal(puts, 0, 'save and start also keeps the stored branch map');
});
