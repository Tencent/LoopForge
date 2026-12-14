import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('scope controls only include project repositories and keep the saved primary and branches', async t => {
  const app = await loadApp();
  t.after(app.close);
  const $ = selector => app.document.querySelector(selector);
  app.evaluate(`
    state.data.repositories.push(
      {id:'repo-2',name:'API',projectId:'project-1',defaultBranch:'main'},
      {id:'repo-3',name:'Tools',projectId:'project-1',defaultBranch:'main'},
      {id:'foreign',name:'Foreign',projectId:'other',defaultBranch:'main'}
    );
    openRequirementWizard()
  `);
  assert.deepEqual([...app.evaluate('selectedReqRepositoryIds()')], ['repo-1']);
  $('#reqRepoChipToggle').click();
  $('#reqRepository [data-scope-all]').click();
  assert.deepEqual([...app.evaluate('selectedReqRepositoryIds()')], ['repo-1', 'repo-2', 'repo-3']);
  assert.equal($('#reqRepoPopover').hidden, false);
  $('#reqRepository [data-scope-clear]').click();
  assert.deepEqual([...app.evaluate('selectedReqRepositoryIds()')], []);
  assert.equal($('#reqBaseBranch').disabled, true);
  await app.evaluate('closeRequirementComposer()');

  app.evaluate(`
    const scopedIssue = {...state.data.issues[0], repositoryId:'repo-2', repositoryIds:['repo-2','repo-1'],
      repositoryBranches:{'repo-2':'feature/api'}};
    openIssue(scopedIssue)
  `);
  const form = () => JSON.parse(app.evaluate('JSON.stringify(issueFromForm())'));
  assert.deepEqual(form().repositoryIds, ['repo-2', 'repo-1']);
  $('#issueRepoScope [data-scope-all]').click();
  assert.deepEqual(form().repositoryIds, ['repo-2', 'repo-1', 'repo-3']);
  assert.equal(form().repositoryId, 'repo-2');
  assert.equal(form().repositoryBranches['repo-2'], 'feature/api');
  $('#issueRepoScope [data-scope-clear]').click();
  assert.deepEqual(form().repositoryIds, []);
  assert.equal(form().skipDefaultRepository, true);
  assert.deepEqual(form().repositoryBranches, {});
  assert.equal(form().baseBranch, '');
  assert.equal(app.evaluate('deliveryRepositories(issueFromForm(),null).length'), 0);
  $('#issueRepoChecks [value="repo-3"]').click();
  assert.deepEqual(form().repositoryIds, ['repo-3']);
  assert.equal(form().skipDefaultRepository, false);
  assert.equal(form().baseBranch, '');
});

test('reference mode survives drafts and edits, keeps branches off references and clears cleanly', async t => {
  const app = await loadApp();
  t.after(app.close);
  const $ = selector => app.document.querySelector(selector);
  const mode = (root, id, value) => $(root+' [data-repo-access="'+id+'"] [data-repo-mode="'+value+'"]').click();
  app.evaluate(`
    state.data.repositories.push({id:'docs',name:'Public contracts',projectId:'project-1',defaultBranch:'main'});
    openRequirementWizard()
  `);
  $('#reqRepoChipToggle').click();
  $('#reqRepository [data-scope-all]').click();
  mode('#reqRepository','docs','reference');
  assert.deepEqual([...app.evaluate("selectedReqRepositoryIds('develop')")], ['repo-1']);
  assert.deepEqual([...app.evaluate("selectedReqRepositoryIds('reference')")], ['docs']);
  assert.equal($('#reqBaseBranch').disabled, false);
  $('#reqBaseBranch').value='feature/web';
  app.evaluate('persistRequirementComposer(); applyRequirementComposerDraft(readRequirementComposerDraft())');
  assert.deepEqual([...app.evaluate("selectedReqRepositoryIds('reference')")], ['docs']);
  assert.equal($('#reqBaseBranch').value,'feature/web');
  mode('#reqRepository','repo-1','reference');
  assert.equal($('#reqBaseBranch').disabled, true);
  assert.equal($('#reqBaseBranch').value, '');
  $('#reqRepository [data-scope-clear]').click();
  assert.deepEqual([...app.evaluate("selectedReqRepositoryIds('reference')")], []);
  await app.evaluate('closeRequirementComposer()');
  app.evaluate(`
    openIssue({...state.data.issues[0], repositoryIds:['repo-1'],repositoryId:'repo-1',
      referenceRepositoryIds:['docs'],repositoryBranches:{'repo-1':'feature/api'}})
  `);
  const form = () => JSON.parse(app.evaluate('JSON.stringify(issueFromForm())'));
  assert.deepEqual(form().referenceRepositoryIds,['docs']);
  assert.deepEqual(form().repositoryBranches,{'repo-1':'feature/api'});
  assert.equal(app.evaluate("deliveryRepositories(issueFromForm(),null).find(r=>r.id==='docs').referenceOnly"),true);
  mode('#issueRepoChecks','repo-1','reference');
  assert.deepEqual(form().repositoryIds,[]);
  assert.equal(form().skipDefaultRepository,true);
  assert.deepEqual(form().repositoryBranches,{});
  assert.equal(form().baseBranch,'');
  mode('#issueRepoChecks','docs','develop');
  assert.deepEqual(form().repositoryIds,['docs']);
  assert.deepEqual(form().referenceRepositoryIds,['repo-1']);
  assert.equal(form().baseBranch,'');
  $('#issueRepoScope [data-scope-clear]').click();
  assert.deepEqual(form().referenceRepositoryIds,[]);
});
