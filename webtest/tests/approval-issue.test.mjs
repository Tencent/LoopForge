import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('a child gate uses the nearest linked issue, even before its parent details arrive', async t => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(() => {
    state.data.projects[0].key='QA';
    state.data.issues=[{id:'i',projectId:'project-1',number:64,title:'联动 <验收>'}];
    state.data.tasks=[{runId:'root',issueId:'i'}];
    const child={id:'child',status:'waiting',executionContext:{parentRunId:'middle'},nodes:{gate:{status:'waiting_approval'}}};
    const middle={id:'middle',executionContext:{parentRunId:'root'}};
    state.data.runs=[child,middle];
    state.projectFilter='project-1';
    const visible=approvalItems().some(run=>run.id==='child');
    const html=approvalCardHTML(child), linked=issueIdForRun('child');
    middle.executionContext.parentRunId='child';
    const cycle=issueIdForRun('child');
    child.executionContext.issueId='direct';
    return {html,visible,linked,cycle,direct:issueIdForRun('child'),taskOnly:issueIdForRun('root')};
  })()`);
  assert.equal(result.linked, 'i');
  assert.equal(result.visible, true, 'project scope must include a child whose project is known only through the issue');
  assert.match(result.html, /data-open-issue="i"/);
  assert.match(result.html, /QA-64/);
  assert.match(result.html, /联动 &lt;验收&gt;/);
  assert.equal(result.cycle, null);
  assert.equal(result.direct, 'direct');
  assert.equal(result.taskOnly, 'i');
});

test('only a later dispatch of the same LOOP retires earlier gates, including child gates', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.issues=[{id:'i',projectId:'project-1',number:64,title:'同一需求'}];
    const task=(runId,workflowId,day,dispatchMode='primary')=>({runId,issueId:'i',workflowId,dispatchMode,createdAt:'2026-12-0'+day+'T00:00:00Z'});
    state.data.tasks=[task('old','dev',1),task('new','dev',2,'rerun'),task('ui','ui',3)];
    const gate=(id,parentRunId='')=>({id,status:'waiting',executionContext:{projectId:'project-1',parentRunId},
      workflowSnapshot:{id:'wf',nodes:[{id:'gate',type:'approval',name:'人工验收'}]},
      nodes:{gate:{status:'waiting_approval',attempt:1}}});
    state.data.runs=[{...gate('old'),status:'running'}, {...gate('child','old'),updatedAt:'2026-12-04T00:00:00Z'},
      gate('ui'),gate('new'),gate('sibling','new'),{...gate('paused'),pauseRequested:true,nodes:{}}];
    state.data.runs.push({...gate('ui'), nodes:{gate:{status:'waiting_approval',attempt:0}}});
    approvalSelection().add(approvalKey('child','gate'));
  `);
  await app.evaluate('renderApprovals(true)');
  const list = app.document.getElementById('approvalList');
  const count = app.document.getElementById('approvalNavBadge');
  assert.equal(count.textContent, '4', 'history and superseded attempts are not pending decisions');
  const history = list.querySelector('details.ap-history');
  assert.ok(history && !history.open);
  assert.ok(history.querySelector('[data-open-logs="child"]'));
  assert.equal(history.querySelector('[data-ap-select],[data-approve],[data-reject],[data-retry-node]'), null);
  assert.deepEqual([...list.querySelectorAll('[data-approve]')].map(b => b.dataset.approve).sort(), ['new','sibling','ui']);
  assert.match(list.textContent, /已暂停/);
  assert.equal(app.evaluate('approvalSelection().size'), 0);
  list.querySelector('[data-ap-select="ui"]').click();
  app.evaluate(`state.data.runs.find(r=>r.id==='ui').nodes.gate={status:'waiting_approval',attempt:2};
    state.data.runs.find(r=>r.id==='new').status='succeeded'`);
  await app.evaluate('renderApprovals(true)');
  assert.equal(count.textContent, '3');
  assert.ok(list.querySelector('details.ap-history [data-open-logs="child"]'), 'a completed rerun still supersedes the old gate');
  assert.equal(list.querySelector('[data-ap-select="ui"]').checked, false, 'selection does not transfer to a new attempt');
});

test('the gate trace shows who acted even when the operator differs from the owner', async t => {
  const app = await loadApp();
  t.after(app.close);
  const render = (name, id) => app.evaluate(`(() => {
    state.data.users=[{id:7,loginName:'owner'},{id:8,loginName:'reviewer',chineseName:'验收 <A>'}];
    return telemetryItemHTML({category:'verification',name:${JSON.stringify(name)},actorUserId:${id},
      nodeId:'gate',timestamp:'2026-10-01T00:00:00Z',message:'decision'});
  })()`);
  for (const name of ['gate.approved','gate.rejected']) {
    assert.match(render(name, 8), /reviewer\(验收 &lt;A&gt;\)/);
    assert.match(render(name, 9), /#9/);
    assert.doesNotMatch(render(name, undefined), /reviewer|owner|操作人/);
  }
});
