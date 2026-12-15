import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// A nested LOOP gate shows on the requirement row through the drawer's
// requirement snapshot. Once that gate is approved, the row must follow the
// refreshed run list instead of the snapshot loaded before the approval.
test('an approved nested gate no longer keeps the requirement waiting', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const r = structuredClone(app.evaluate(`(() => {
    const parentWf={id:'wf-parent',name:'父 LOOP',nodes:[{id:'design',name:'方案 LOOP',type:'sop'},{id:'code',name:'开发实现'}],edges:[{source:'design',target:'code'}]};
    const childWf={id:'wf-child',name:'方案',nodes:[{id:'plan',name:'方案设计'},{id:'review',name:'方案确认',type:'approval'}],edges:[{source:'plan',target:'review'}]};
    state.data.workflows=[parentWf,childWf];
    state.data.projects=[{id:'p1',name:'项目'}];
    const issue={id:'i1',projectId:'p1',kind:'issue',status:'in_progress',title:'需求',workflowId:parentWf.id};
    state.data.issues=[issue];
    state.data.tasks=[{id:'t1',issueId:'i1',workflowId:parentWf.id,runId:'run-parent',status:'running',createdAt:'2026-12-15T08:00:00Z'}];
    const parent={id:'run-parent',workflowId:parentWf.id,workflowSnapshot:parentWf,status:'running',createdAt:'2026-12-15T08:00:00Z',
      executionContext:{issueId:'i1'},nodes:{design:{status:'running',childRunId:'run-child'}}};
    const child=status=>({id:'run-child',workflowId:childWf.id,workflowSnapshot:childWf,status:status==='waiting_approval'?'waiting':'running',createdAt:'2026-12-15T08:01:00Z',
      executionContext:{issueId:'i1',parentRunId:'run-parent',parentNodeId:'design'},nodes:{plan:{status:'succeeded'},review:{status}}});
    const requirement={issue:{id:'i1'},overall:{status:'waiting'},lanes:[{workflowId:parentWf.id,label:parentWf.name,started:true,status:'waiting',latestRunId:'run-parent',
      stages:[{nodeId:'design',name:'方案 LOOP',status:'running',childRunId:'run-child',children:[{nodeId:'plan',name:'方案设计',status:'succeeded'},{nodeId:'review',name:'方案确认',status:'waiting_approval'}]},
        {nodeId:'code',name:'开发实现',status:'pending'}]}]};
    const pick=()=>{const s=issueCurrentStage(issue);return{key:s.key,label:s.label,outcome:issueOutcome(issue).key}};
    state.data.runs=[parent,child('waiting_approval')];
    state.drawerOpen=true;
    state.issueDetailData={issue,run:parent,requirement};
    const waiting=pick();
    // Approved in 待我确认 or a bot card while the drawer is still open: the
    // run list is already fresh, the snapshot is one refresh behind.
    state.data.runs=[parent,child('succeeded')];
    const approvedOpen=pick();
    // The drawer was closed before the approval: nothing refreshes its snapshot.
    state.drawerOpen=false;
    const approvedClosed=pick();
    state.issueDetailData=null;
    return {waiting,approvedOpen,approvedClosed};
  })()`));
  assert.equal(r.waiting.key, 'waiting');
  assert.equal(r.waiting.label, '方案确认');
  assert.equal(r.waiting.outcome, 'waiting');
  for (const k of ['approvedOpen', 'approvedClosed']) {
    assert.notEqual(r[k].key, 'waiting', k);
    assert.notEqual(r[k].outcome, 'waiting', k);
    assert.equal(r[k].label, '方案 LOOP', k);
  }
});
