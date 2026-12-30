import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const summary = {id:'race-run',status:'waiting',workflowId:'review-flow',nodes:{review:{status:'waiting_approval'}}};
const full = {...summary,executionContext:{issueId:'issue-90'},workflowSnapshot:{id:'review-flow',name:'Review',nodes:[{id:'review',name:'Review',type:'approval'}],edges:[]}};
const issue = {id:'issue-90',title:'Issue 90',source:'manual'};
const deferred = () => { let resolve; const promise=new Promise(r=>{resolve=r;}); return {promise,resolve}; };

for (const order of ['detail-first','list-first']) {
  test(`approval DOM survives concurrent lightweight list: ${order}`, async t => {
    const app=await loadApp(); t.after(app.close);
    const list=deferred(), detail=deferred();
    app.router.get('/api/runs',()=>list.promise);
    app.router.get('/api/runs/race-run',()=>detail.promise);
    app.evaluate(`state.currentView='approvals';state.projectFilter='';state.currentUser={id:7};state.data.runs=[${JSON.stringify(summary)}];state.data.tasks=[];state.data.issues=[${JSON.stringify(issue)}]`);
    const paint=app.evaluate('renderApprovals(true)');
    const badge=app.evaluate('preloadApprovalBadge()');
    if(order==='detail-first') {
      detail.resolve(full); await paint;
      assert.ok(app.document.querySelector('[data-open-issue="issue-90"]'));
      list.resolve([summary]);
    } else {
      list.resolve([summary]); await settle(2); detail.resolve(full);
    }
    await Promise.all([paint,badge]);
    assert.equal(app.evaluate("issueIdForRun('race-run')"),'issue-90');
    assert.equal(app.evaluate('state.data.runs[0].workflowSnapshot.id'),'review-flow');
    assert.ok(app.document.querySelector('#approvalList .ap-card [data-open-issue="issue-90"]'));
    assert.match(app.document.querySelector('.approval-issue-group').textContent,/Issue 90/);
    assert.doesNotMatch(app.document.querySelector('#approvalList').textContent,/未关联需求/);
    // Ordinary foreground snapshots must also preserve details, and update list fields.
    app.evaluate(`applyIssueSnapshot(issueSnapshotTicket(),{runs:[{...state.data.runs[0],status:'running'}]});applyIssueSnapshot(issueSnapshotTicket(),{runs:[${JSON.stringify(summary)}]})`);
    assert.equal(app.evaluate("issueIdForRun('race-run')"),'issue-90');
    assert.equal(app.evaluate('state.data.runs[0].status'),'waiting');
    assert.ok(app.router.calls.every(call=>call.method==='GET'));
  });
}

test('late badge data repaints an already empty approval DOM; unrelated runs stay unrelated', async t => {
  const app=await loadApp(); t.after(app.close);
  app.evaluate("state.currentView='approvals';state.projectFilter='';state.currentUser={id:7};state.data.runs=[];state.data.tasks=[];state.data.issues=[]");
  await app.evaluate('renderApprovals(true)');
  assert.equal(app.document.querySelector('#approvalList .ap-card'),null);
  const orphan={...full,executionContext:{}};
  app.router.get('/api/runs',[summary]);app.router.get('/api/runs/race-run',orphan);
  await app.evaluate('preloadApprovalBadge()');
  assert.match(app.document.querySelector('#approvalList .ap-key').textContent,/未关联需求/);
  assert.ok(app.document.querySelector('#approvalList [data-open-logs="race-run"]'));
  assert.equal(app.evaluate("issueIdForRun('race-run')"),null);
  // Keep #2322's parent/task resolution and cycle protection intact.
  app.evaluate(`state.data.runs=[{id:'parent',executionContext:{issueId:'issue-90'}},{id:'child',executionContext:{parentRunId:'parent'}}]`);
  assert.equal(app.evaluate("issueIdForRun('child')"),'issue-90');
  app.evaluate("state.data.runs=[{id:'orphan',executionContext:{parentRunId:'orphan'}}]");
  assert.equal(app.evaluate("issueIdForRun('orphan')"),null);
});

test('older detail responses cannot overwrite a newer approval render or its run cache', async t => {
  const app=await loadApp();t.after(app.close);
  const old=deferred();let calls=0;
  app.router.get('/api/runs/race-run',()=>++calls===1?old.promise:full);
  app.evaluate(`state.projectFilter='';state.currentUser={id:7};state.data.runs=[${JSON.stringify(summary)}];state.data.tasks=[];state.data.issues=[${JSON.stringify(issue)}]`);
  const first=app.evaluate('renderApprovals(true)');
  await settle(2);
  await app.evaluate('renderApprovals(true)');
  old.resolve({...full,executionContext:{}});await first;
  assert.equal(app.evaluate("issueIdForRun('race-run')"),'issue-90');
  assert.ok(app.document.querySelector('#approvalList [data-open-issue="issue-90"]'));
});

test('parallel waiting LOOPs for one issue remain actionable', async t => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(() => {
    state.data.tasks=[{runId:'parallel-a',issueId:'issue-90'},{runId:'parallel-b',issueId:'issue-90'}];
    const node={id:'review',status:'waiting_approval'};
    const run=(id, createdAt)=>({id,status:'waiting',createdAt,workflowSnapshot:{nodes:[{id:'review',type:'approval'}]},nodes:{review:node}});
    const classified=classifyApprovalRuns([run('parallel-a','2026-12-30T10:00:00Z'),run('parallel-b','2026-12-30T11:00:00Z')]);
    return classified.map(r=>[r.id,r._approvalHistorical]);
  })()`);
  assert.deepEqual(result, [['parallel-a', false], ['parallel-b', false]]);
});

test('run list merge respects explicit clearing, membership, and run-local card association', async t => {
  const app=await loadApp();t.after(app.close);
  app.evaluate(`state.data.runs=[${JSON.stringify(full)}];state.data.tasks=[];state.data.issues=[${JSON.stringify(issue)}]`);
  // Rendering a hydrated object is safe even while the global list is only a summary.
  app.evaluate(`state.data.runs=[${JSON.stringify(summary)}]`);
  assert.match(app.evaluate(`approvalCardHTML(${JSON.stringify(full)})`),/data-open-issue="issue-90"/);
  assert.equal(app.evaluate(`approvalIssueId(${JSON.stringify(full)})`),'issue-90');
  app.evaluate(`state.data.runs=[${JSON.stringify(full)}];applyIssueSnapshot(issueSnapshotTicket(),{runs:[{...state.data.runs[0],executionContext:null,workflowSnapshot:null}]})`);
  assert.equal(app.evaluate("issueIdForRun('race-run')"),null);
  app.evaluate('applyIssueSnapshot(issueSnapshotTicket(),{runs:[]})');
  assert.equal(app.evaluate('state.data.runs.length'),0);
});

test('a stale unassociated card is replaced when late badge hydration succeeds', async t => {
  const app=await loadApp();t.after(app.close);
  app.evaluate(`state.currentView='approvals';state.projectFilter='';state.currentUser={id:7};state.data.runs=[${JSON.stringify(summary)}];state.data.tasks=[];state.data.issues=[${JSON.stringify(issue)}]`);
  app.router.get('/api/runs/race-run',{error:'temporarily unavailable'},503);
  await app.evaluate('renderApprovals(true)');
  assert.match(app.document.querySelector('#approvalList .ap-key').textContent,/未关联需求/);
  app.router.get('/api/runs',[summary]);app.router.get('/api/runs/race-run',full);
  await app.evaluate('preloadApprovalBadge()');
  assert.ok(app.document.querySelector('#approvalList [data-open-issue="issue-90"]'));
  assert.doesNotMatch(app.document.querySelector('#approvalList').textContent,/未关联需求/);
});
