import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// A lane task that never started (e.g. a rejected dispatch) has no runId. The
// 未开始 lane must not borrow another LOOP's latest run to show a restart
// confirmation, while a lane with its own finished run still asks.
test('触发 only confirms a restart for the lane own run', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.post('/api/issues/iss-lane/dispatch', () => ({ status: 201, body: { id: 'task-new', issueId: 'iss-lane', workflowId: 'wf-a' } }));
  const confirms = app.evaluate(`
    window.__confirms=[];
    window.afConfirm=async (o)=>{window.__confirms.push(String(o&&(o.title||o.message||o)));return true};
    var pid=state.projectFilter||state.data.projects[0].id;
    state.data.workflows=[{id:'wf-a',name:'LOOP A',nodes:[],edges:[]},{id:'wf-b',name:'LOOP B',nodes:[],edges:[]}];
    state.data.issues=[{id:'iss-lane',projectId:pid,number:9,kind:'requirement',source:'local',status:'todo',title:'两条泳道',workflowId:'wf-a',automationState:'eligible'}];
    state.data.tasks=[{id:'task-stale',issueId:'iss-lane',workflowId:'wf-a',status:'failed',runId:'',title:'派发被拒'}];
    state.data.runs=[{id:'run-b',status:'succeeded',workflowId:'wf-b',createdAt:new Date().toISOString(),executionContext:{issueId:'iss-lane',projectId:pid}}];
    window.__confirms.length
  `);
  assert.equal(confirms, 0);
  async function triggerAndAccept() {
    const pending = app.evaluate("triggerIssue('iss-lane')");
    await settle(4);
    const modal = app.document.querySelector('#confirmModal');
    assert.equal(modal.classList.contains('open'), true);
    const message = modal.querySelector('#confirmMessage').textContent;
    modal.querySelector('#confirmOkBtn').click();
    await pending;
    return message;
  }
  const warning = await triggerAndAccept();
  await settle(4);
  const afterStale = JSON.parse(app.evaluate(`JSON.stringify(window.__confirms)`));
  assert.deepEqual(afterStale, []);
  assert.doesNotMatch(warning, /从头开始|从失败节点/);
  assert.ok(app.router.calls.some((c) => c.path === '/api/issues/iss-lane/dispatch' && c.method === 'POST'), 'the lane still starts');

  // The same lane once it owns a finished run keeps asking before a restart.
  await settle(6);
  app.evaluate(`
    state.data.issues=[{id:'iss-lane',projectId:state.data.projects[0].id,number:9,kind:'requirement',source:'local',status:'todo',title:'两条泳道',workflowId:'wf-a',automationState:'eligible'}];
    state.data.tasks=[{id:'task-own',issueId:'iss-lane',workflowId:'wf-a',status:'failed',runId:'run-a'}];
    state.data.runs=[{id:'run-a',status:'failed',workflowId:'wf-a',createdAt:new Date().toISOString(),executionContext:{issueId:'iss-lane',projectId:state.data.projects[0].id}}];
    window.__confirms=[];
  `);
  const ownWarning = await triggerAndAccept();
  await settle(4);
  assert.match(ownWarning, /从头开始|从失败节点/);
});
