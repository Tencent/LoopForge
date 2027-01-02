import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// A requirement whose default LOOP failed to start and was then switched to
// another LOOP keeps the failed run as an orphan lane (「还跑过」). That history
// must not decide the current stage of the LOOP that runs now.
test('a finished LOOP the requirement no longer binds does not override the current stage', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const r = structuredClone(app.evaluate(`(() => {
    const oldWf={id:'generic-backend-delivery',name:'通用后端交付 LOOP',nodes:[{id:'clarify',name:'需求定型'}],edges:[]};
    const mix={id:'sw-mix',name:'混排 LOOP',nodes:[{id:'code',name:'开发实现'},{id:'accept',name:'人工验收',type:'approval'}],edges:[]};
    state.data.workflows=[oldWf,mix];
    state.data.projects=[{id:'p1',name:'项目'}];
    const issue={id:'i1',projectId:'p1',kind:'issue',source:'github',status:'in_progress',title:'GitHub 需求',workflowId:'sw-mix'};
    state.data.issues=[issue];
    const failedOld={id:'run-old',workflowId:oldWf.id,workflowSnapshot:oldWf,status:'failed',createdAt:'2026-11-29T18:12:09Z',
      executionContext:{issueId:'i1'},nodes:{clarify:{status:'failed',error:'docker unavailable'}}};
    const bound=(status,nodes)=>({id:'run-new',workflowId:mix.id,workflowSnapshot:mix,status,createdAt:'2026-11-29T18:12:28Z',
      executionContext:{issueId:'i1'},nodes});
    state.data.tasks=[{id:'t-old',issueId:'i1',workflowId:oldWf.id,runId:'run-old',status:'failed',createdAt:'2026-11-29T18:12:09Z'},
      {id:'t-new',issueId:'i1',workflowId:mix.id,runId:'run-new',status:'running',createdAt:'2026-11-29T18:12:28Z'}];
    const pick=()=>({stage:issueCurrentStage(issue),outcome:issueOutcome(issue).key,health:issueRunHealth(issue),bucket:issueStatusBucket(issue),
      orphans:clientIssueLanes(issue).filter(l=>l.orphan).map(l=>[l.workflowId,l.status])});
    state.data.runs=[failedOld,bound('waiting',{code:{status:'succeeded'},accept:{status:'waiting_approval'}})];
    const waiting=pick();
    state.data.runs=[failedOld,bound('running',{code:{status:'running'}})];
    const running=pick();
    state.data.runs=[failedOld,bound('succeeded',{code:{status:'succeeded'},accept:{status:'succeeded'}})];
    state.data.tasks[1].status='completed';
    const done=pick();
    state.data.runs=[failedOld,bound('failed',{code:{status:'failed',error:'tests failed'}})];
    state.data.tasks[1].status='failed';
    const failed=pick();
    // Live orphan work still counts: the old LOOP is still running.
    state.data.runs=[{...failedOld,status:'running',nodes:{clarify:{status:'running'}}},bound('succeeded',{code:{status:'succeeded'},accept:{status:'succeeded'}})];
    const liveOrphan=pick();
    // Nothing bound has run yet: the only run is still the failed one.
    state.data.runs=[failedOld];state.data.tasks=[state.data.tasks[0]];
    const notRunYet=pick();
    // A dispatch that never produced a run leaves a failed task on the bound
    // LOOP; that task must not hide the orphan failure either.
    state.data.tasks=[state.data.tasks[0],{id:'t-fail',issueId:'i1',workflowId:mix.id,status:'failed',createdAt:'2026-11-29T18:13:00Z'}];
    const failedTask=pick();
    state.data.tasks=[state.data.tasks[0]];
    // The detail drawer reads the server snapshot lanes; the same rule applies.
    state.data.runs=[failedOld,bound('waiting',{code:{status:'succeeded'},accept:{status:'waiting_approval'}})];
    state.data.tasks=[{id:'t-new',issueId:'i1',workflowId:mix.id,runId:'run-new',status:'running',createdAt:'2026-11-29T18:12:28Z'}];
    state.drawerOpen=true;
    state.issueDetailData={issue,run:state.data.runs[1],requirement:{issue:{id:'i1'},overall:{status:'waiting'},lanes:[
      {workflowId:mix.id,label:mix.name,started:true,status:'waiting',latestRunId:'run-new',stages:[]},
      {workflowId:oldWf.id,label:oldWf.name,started:true,status:'attention',orphan:true,latestRunId:'run-old',stages:[]}]}};
    const drawer=pick();
    state.drawerOpen=false;
    state.issueDetailData=null;
    return {waiting,running,done,failed,liveOrphan,notRunYet,drawer};
  })()`));
  assert.deepEqual(r.waiting.orphans, [['generic-backend-delivery', 'attention']], 'the failed default LOOP stays listed as history');
  assert.equal(r.waiting.stage.key, 'waiting');
  assert.equal(r.waiting.stage.label, '人工验收');
  assert.equal(r.waiting.outcome, 'waiting', 'the drawer offers the approval panel');
  assert.equal(r.running.stage.key, 'active');
  assert.equal(r.running.stage.label, '开发实现');
  assert.equal(r.done.stage.label, '交付闭环');
  assert.equal(r.done.bucket, 'done');
  assert.equal(r.failed.stage.key, 'attention');
  assert.equal(r.failed.stage.label, '失败 · 开发实现');
  assert.equal(r.liveOrphan.stage.key, 'active');
  assert.match(r.liveOrphan.stage.label, /通用后端交付 LOOP进行中/);
  assert.equal(r.notRunYet.stage.key, 'attention');
  assert.equal(r.drawer.stage.key, 'waiting');
  assert.equal(r.drawer.outcome, 'waiting');
  for (const k of ['waiting', 'running', 'done', 'drawer']) assert.doesNotMatch(r[k].stage.label, /通用后端交付/, k);
});
