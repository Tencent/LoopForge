import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Issue #1: 需要介入 means the same set everywhere — the dashboard card, the
// list under it, the project metric and the issue filter — and it includes
// gates waiting for approval; a cancelled run is not a to-do.
const FIXTURE = `
  state.projectFilter='project-1';
  state.data.workflows=[{id:'wf',name:'交付',nodes:[{id:'n1',name:'实现'},{id:'g1',name:'人工门禁'}],edges:[]}];
  state.data.projects=[{...state.data.projects[0],workflowId:'wf'}];
  const mk=(id,extra={})=>({id,projectId:'project-1',kind:'requirement',source:'local',status:'in_progress',title:'需求 '+id,workflowId:'wf',...extra});
  state.data.issues=[mk('gate'),mk('failed'),mk('running'),mk('cancelled'),
    mk('confirm',{source:'tapd',status:'backlog',externalRef:{externalId:'T-1'},clarification:{status:'ready',writeBackStatus:'pending'}})];
  state.data.tasks=[];
  const run=(id,issueId,status,nodes)=>({id,workflowId:'wf',status,createdAt:'2026-11-01',executionContext:{issueId},nodes});
  state.data.runs=[
    run('r-gate','gate','waiting',{n1:{status:'succeeded'},g1:{status:'waiting_approval'}}),
    run('r-failed','failed','failed',{n1:{status:'failed',error:'boom'}}),
    run('r-running','running','running',{n1:{status:'running'}}),
    run('r-cancelled','cancelled','cancelled',{n1:{status:'cancelled'}})
  ];
`;

test('需要介入 counts gates waiting for approval and agrees with its filter and list', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const parallel = app.evaluate(`(() => {${FIXTURE}
    state.data.workflows[0].nodes.push({id:'n2',name:'并行实现'});
    state.data.issues.push(mk('parallel'));
    state.data.runs.push(run('r-parallel','parallel','waiting',{n1:{status:'failed',error:'boom'},n2:{status:'succeeded'},g1:{status:'waiting_approval'}}));
    const issue=state.data.issues.at(-1);
    return {stage:issueCurrentStage(issue).key,needMe:issueNeedsMe(issue),active:issueMatchesRunFilter(issue,'active'),approvals:approvalItems().some(r=>r.id==='r-parallel')};
  })()`);
  assert.equal(parallel.stage, 'attention', 'the stage shows the failed parallel node');
  assert.ok(parallel.approvals, 'the run is in 待我确认');
  assert.ok(parallel.needMe, 'a failed parallel node does not hide the gate from 需要介入');
  assert.ok(!parallel.active, 'nor is it 正在推进');

  const sets = app.evaluate(`(() => {${FIXTURE}
    const ids=f=>state.data.issues.filter(i=>issueMatchesRunFilter(i,f)).map(i=>i.id).sort();
    return {needMe:state.data.issues.filter(issueNeedsMe).map(i=>i.id).sort(),attention:ids('attention'),active:ids('active'),
      cancelledHealth:issueRunHealth(state.data.issues[3]),cancelledOutcome:issueOutcome(state.data.issues[3]).key};
  })()`);
  assert.deepEqual([...sets.needMe], ['confirm', 'failed', 'gate']);
  assert.deepEqual([...sets.attention], [...sets.needMe], 'the filter uses the same rule');
  assert.deepEqual([...sets.active], ['running'], 'a gate waiting for approval is not 正在推进');
  assert.equal(sets.cancelledHealth, 'not_started', 'a cancelled run is not a to-do');
  assert.equal(sets.cancelledOutcome, 'idle');

  app.evaluate(`renderDashboard()`);
  const card = [...app.document.querySelectorAll('#dashStats .stat-card')].find(c => c.textContent.includes('需要介入'));
  assert.equal(card.querySelector('.value').textContent, '3');
  assert.match(card.textContent, /待审批/);
  assert.equal(app.document.querySelectorAll('#dashAttention [data-issue]').length, 3, 'the list under the card has the same items');
  assert.equal(app.document.querySelector('#dashAttention [data-issue]').dataset.issue, 'gate', 'approvals come first');

  app.evaluate(`state.issueView='table';setIssueRunFilter('attention',false)`);
  await settle(2);
  // Switching to the issues view reloads the fake API data; put the fixture back.
  app.evaluate(`(() => {${FIXTURE}})();renderIssues()`);
  assert.equal(app.evaluate(`state.issueRunFilter`), 'attention');
  const shown = app.evaluate(`filteredIssues().map(i=>i.id).sort()`);
  assert.deepEqual([...shown], ['confirm', 'failed', 'gate'], 'clicking 需要介入 keeps the gate waiting for approval');
  const metric = app.document.querySelector('#projectContextMetrics [data-issue-filter="attention"] b');
  assert.equal(metric?.textContent, '3', 'the project metric agrees');
});
