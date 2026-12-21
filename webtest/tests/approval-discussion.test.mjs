import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp, settle} from '../lib/load-app.mjs';

const discussion='/api/runs/discuss/approval-discussion';
const targets={editId:'work',reviewId:'review'};
const expected={status:'waiting_approval',attempt:3,reworkCount:1};

async function fixture(t) {
  const app=await loadApp();
  t.after(app.close);
  app.router.post(discussion,({body})=>({targets,answer:body.question?'Check <b>this</b> boundary':undefined}));
  app.evaluate(`
    state.activeRun={id:'discuss',status:'waiting',executionContext:{projectId:'project-1'},
      workflowSnapshot:{nodes:[{id:'work',name:'开发',type:'agent'},{id:'review',name:'评审',type:'agent'},
        {id:'gate',name:'验收',type:'approval',rejectTo:'work'}]},
      nodes:{work:{status:'succeeded'},review:{status:'succeeded'},gate:${JSON.stringify(expected)}}};
    const root=document.createElement('div');
    document.body.appendChild(root);
    root.innerHTML=approvalCalloutHTML(state.activeRun.workflowSnapshot.nodes[2],state.activeRun.nodes.gate,state.activeRun.workflowSnapshot.nodes,state.activeRun);
    bindReviewArtifactActions(root,state.activeRun);
  `);
  app.document.querySelector('[data-approval-discuss]').click();
  await settle();
  return app;
}

test('cosmetic ad filters do not collapse the approval dialog or hide its controls and replies',async t=>{
  const app=await fixture(t);
  t.after(app.close);
  const filter=app.document.createElement('style');
  filter.textContent='.ad-content,.ad-bar,[class^="ad-"],[class*=" ad-"]{display:none!important}';
  app.document.head.appendChild(filter);
  const panel=app.document.querySelector('.approval-discussion');
  function visible(selector){
    const item=panel.querySelector(selector);
    assert.ok(item,selector);
    for(let el=item;el&&el!==panel;el=el.parentElement){
      assert.notEqual(app.window.getComputedStyle(el).display,'none',selector+' hidden by '+el.className);
    }
  }
  for(const selector of ['h2','textarea','[data-close]','[type=submit]','[data-review]','[data-edit]'])visible(selector);
  const input=panel.querySelector('textarea');
  input.value='What changed?';
  input.dispatchEvent(new app.window.Event('input'));
  panel.querySelector('[type=submit]').click();
  await settle();
  visible('[role=log] > div:first-child');
  visible('[role=log] > div:last-child');
  assert.match(panel.querySelector('[role=log]').textContent,/boundary/);
});

test('questions use the gate attempt and bounded page-local history, never trigger a decision',async t=>{
  const app=await fixture(t);
  const panel=app.document.querySelector('.approval-discussion');
  const input=panel.querySelector('textarea');
  assert.ok(panel.open);
  assert.equal(panel.querySelector('[data-diff]').checked,false);
  assert.equal(panel.querySelector('[data-edit]').hidden,false);
  for(let i=0;i<6;i++){
    input.value='Question '+i;
    input.dispatchEvent(new app.window.Event('input'));
    panel.querySelector('[type=submit]').click();
    await settle();
  }
  const calls=app.router.calls.filter(c=>c.method==='POST'&&c.path.startsWith('/api/runs/'));
  assert.equal(calls.length,7);
  assert.ok(calls.every(c=>c.path===discussion&&!c.body.includeDiff));
  assert.equal(calls[0].body.question,'');
  assert.deepEqual(calls[1].body.expected,expected);
  assert.equal(calls.at(-1).body.history.length,4);
  assert.equal(calls.at(-1).body.history[0].question,'Question 1');
  assert.equal(panel.querySelector('.approval-discussion-log b'),null,'answers are not raw HTML');
  panel.querySelector('[data-close]').click();
  app.document.querySelector('[data-approval-discuss]').click();
  await settle();
  assert.equal(app.document.querySelectorAll('.approval-discussion-answer').length,6);
  app.document.querySelector('[data-close]').click();
  app.document.querySelector('[data-approval-discuss]').dataset.attempt='4';
  app.document.querySelector('[data-approval-discuss]').click();
  await settle();
  assert.equal(app.document.querySelectorAll('.approval-discussion-answer').length,0);
});

for(const [button,target] of [['edit','work'],['review','review']]){
  test(`${button} requires confirmation and sends only edited instructions, not the discussion`,async t=>{
    const app=await fixture(t);
    app.evaluate('syncRunControlState=async()=>({status:"running"})');
    const {document}=app;
    const click=()=>document.querySelector('[data-'+button+']').click();
    click();
    await settle();
    document.querySelector('#confirmCancelBtn').click();
    await settle();
    const writes=()=>app.router.calls.filter(c=>c.path.endsWith('/retry'));
    assert.equal(writes().length,0);
    assert.ok(document.querySelector('.approval-discussion').open);
    click();
    await settle();
    document.querySelector('#confirmPromptMultiline').value='Only this';
    document.querySelector('#confirmOkBtn').click();
    await settle();
    assert.equal(writes().length,1);
    assert.deepEqual(writes()[0].body,{nodeId:target,fromApprovalId:'gate',expected,context:'Only this'});
    assert.equal(document.querySelector('.approval-discussion'),null);
    assert.ok(!app.router.calls.some(c=>c.path.endsWith('/approve')||c.path.endsWith('/reject')));
  });
}

test('non-approval nodes, blocked members, and stale attempts cannot use shortcuts',async t=>{
  const app=await fixture(t);
  assert.equal(app.evaluate("approvalDiscussionButton(state.activeRun,{id:'gate',type:'agent'})"),'');
  assert.equal(app.evaluate("state.authRequired=true;state.currentUser={id:20,isGuest:true};approvalDiscussionButton(state.activeRun,{id:'gate',type:'approval'})"),'');
  app.document.querySelector('[data-close]').click();
  app.router.post(discussion,{error:'stale attempt'},409);
  app.document.querySelector('[data-approval-discuss]').click();
  await settle();
  const panel=app.document.querySelector('.approval-discussion');
  assert.match(panel.textContent,/stale attempt/);
  assert.equal(panel.querySelector('[data-edit]').hidden,true);
  assert.equal(panel.querySelector('[type=submit]').disabled,true);
});

test('each answer shows its own partial repository coverage and keeps file names out of history',async t=>{
  const app=await fixture(t);
  const panel=app.document.querySelector('.approval-discussion');
  const source=panel.querySelector('[data-diff]');
  app.router.post(discussion,({body})=>body.includeDiff?{
    answer:'Partial review',targets,diffIncluded:true,
    diffCoverage:[
      {repository:'api',included:2,truncated:['service.go (working tree)']},
      {repository:'ui',included:1,omitted:['<a>.js (committed)']},
      {repository:'lib',included:0,workingUnavailable:true,gitTruncated:true}
    ]
  }:{answer:'Summary',targets});
  async function ask(question){
    const field=panel.querySelector('textarea');
    field.value=question;
    field.dispatchEvent(new app.window.Event('input'));
    panel.querySelector('[type=submit]').click();
    await settle();
  }
  source.checked=true;
  await ask('Check changes');
  const coverage=panel.querySelector('details.approval-discussion-coverage');
  assert.match(coverage.querySelector('summary').textContent,/2 个仓库.*未完整覆盖/);
  assert.match(coverage.textContent,/已截断：service.go/);
  assert.match(coverage.textContent,/未附带：<a>.js/);
  assert.match(coverage.textContent,/工作区差异未读取到/);
  assert.equal(coverage.querySelector('a'),null);
  source.checked=false;
  await ask('Summarize');
  assert.equal(panel.querySelectorAll('.approval-discussion-coverage').length,1);
  const last=app.router.calls.filter(c=>c.path===discussion).at(-1);
  assert.deepEqual(last.body.history,[{question:'Check changes',answer:'Partial review'}]);
});
