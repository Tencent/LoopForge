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

function submit(app,question){
  const panel=app.document.querySelector('.approval-discussion');
  const input=panel.querySelector('textarea');
  input.value=question;
  input.dispatchEvent(new app.window.Event('input'));
  panel.querySelector('[type=submit]').click();
}

test('only replies render Markdown; questions and history keep their original text',async t=>{
  const app=await fixture(t);
  const question='**Question** <b>literal</b>';
  const answer=[
    '## Review','- **Check** `a_b_c`','- <img src=x> [unsafe](javascript:alert)',
    '| File | Status |','| --- | --- |','| foo | ok |','```go','if a < b {}','```'
  ].join('\n');
  app.router.post(discussion,{targets,answer});
  submit(app,question);
  await settle();
  const log=app.document.querySelector('.approval-discussion-log');
  assert.ok(log.querySelector('.approval-discussion-question').textContent.includes(question));
  const md=log.querySelector('.approval-discussion-answer .markdown-body');
  assert.equal(md.querySelector('h2').textContent,'Review');
  assert.equal(md.querySelector('li strong').textContent,'Check');
  assert.equal(md.querySelector('li code').textContent,'a_b_c');
  assert.equal(md.querySelector('tbody td').textContent,'foo');
  assert.equal(md.querySelector('pre code').textContent,'if a < b {}');
  assert.equal(log.querySelector('b,img,script,a[href^="javascript:"],.md-code-copy'),null);
  submit(app,'Next');
  await settle();
  assert.deepEqual(app.router.calls.filter(c=>c.path===discussion).at(-1).body.history,[{question,answer}]);
});

test('a pending question appears immediately and is answered in place without replaying earlier turns',async t=>{
  const app=await fixture(t);
  app.router.post(discussion,{targets,answer:'First',diffIncluded:true,diffCoverage:[{repository:'app',included:1}]});
  const panel=app.document.querySelector('.approval-discussion');
  panel.querySelector('[data-diff]').checked=true;
  submit(app,'One');
  await settle();
  const coverage=panel.querySelector('details');
  coverage.open=true;
  let resolve;
  app.router.post(discussion,()=>new Promise(r=>{resolve=r}));
  submit(app,'Two');
  const pending=panel.querySelector('.approval-discussion-wait');
  assert.ok(pending);
  assert.match(pending.querySelector('[data-elapsed]').textContent,/\d+ 秒/);
  assert.match(panel.querySelector('[role=log]').textContent,/Two/);
  assert.equal(panel.querySelector('textarea').value,'');
  assert.equal(panel.querySelector('form').getAttribute('aria-busy'),'true');
  for(const selector of ['[type=submit]','[data-edit]','[data-review]','[data-diff]']){
    assert.ok(panel.querySelector(selector).disabled);
  }
  const reply=pending.closest('.approval-discussion-answer');
  assert.ok(reply);
  resolve({targets,answer:'**Second**',diffIncluded:true});
  await settle();
  assert.equal(panel.querySelector('.approval-discussion-wait'),null);
  assert.equal(reply.querySelector('.markdown-body strong').textContent,'Second');
  assert.equal(panel.querySelectorAll('.approval-discussion-question').length,2);
  assert.equal(panel.querySelector('form').getAttribute('aria-busy'),'false');
  assert.ok(coverage.isConnected&&coverage.open);
});

test('stopping, errors and dismissal restore the draft and never put partial or late replies in history',async t=>{
  const app=await fixture(t);
  const panel=app.document.querySelector('.approval-discussion');
  const calls=()=>app.router.calls.filter(c=>c.path===discussion);
  let resolve;
  app.router.post(discussion,()=>new Promise(r=>{resolve=r}));
  submit(app,'Try again');
  const stopped=calls().at(-1);
  panel.querySelector('[data-stop]').click();
  assert.ok(stopped.options.signal.aborted);
  assert.equal(panel.querySelector('textarea').value,'Try again');
  assert.equal(panel.querySelector('.approval-discussion-wait'),null);
  app.router.post(discussion,{error:'Timed out'},502);
  panel.querySelector('[type=submit]').click();
  resolve({targets,answer:'Too late'});
  await settle();
  assert.match(panel.querySelector('[role=status]').textContent,/Timed out/);
  assert.equal(panel.querySelector('textarea').value,'Try again');
  assert.equal(panel.querySelector('.approval-discussion-question'),null);
  assert.deepEqual(calls().at(-1).body.history,[]);
  app.router.post(discussion,()=>new Promise(r=>{resolve=r}));
  submit(app,'Draft');
  panel.querySelector('[data-close]').click();
  assert.ok(calls().at(-1).options.signal.aborted);
  resolve({targets,answer:'Also late'});
  app.router.post(discussion,{targets});
  app.document.querySelector('[data-approval-discuss]').click();
  await settle();
  assert.equal(app.document.querySelector('.approval-discussion textarea').value,'Draft');
  assert.equal(app.document.querySelector('.approval-discussion-answer'),null);
});

test('cosmetic ad filters do not collapse the approval dialog or hide its controls and replies',async t=>{
  const app=await fixture(t);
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
  submit(app,'What changed?');
  await settle();
  visible('.approval-discussion-question');
  visible('.approval-discussion-answer .markdown-body');
  assert.match(panel.querySelector('[role=log]').textContent,/boundary/);
});

test('questions use the gate attempt and bounded page-local history, never trigger a decision',async t=>{
  const app=await fixture(t);
  const panel=app.document.querySelector('.approval-discussion');
  assert.ok(panel.open);
  assert.equal(panel.querySelector('[data-diff]').checked,false);
  assert.equal(panel.querySelector('[data-edit]').hidden,false);
  for(let i=0;i<13;i++){
    submit(app,'Question '+i);
    await settle();
  }
  const calls=app.router.calls.filter(c=>c.method==='POST'&&c.path.startsWith('/api/runs/'));
  assert.equal(calls.length,14);
  assert.ok(calls.every(c=>c.path===discussion&&!c.body.includeDiff));
  assert.equal(calls[0].body.question,'');
  assert.deepEqual(calls[1].body.expected,expected);
  assert.equal(calls.at(-1).body.history.length,4);
  assert.equal(calls.at(-1).body.history[0].question,'Question 8');
  assert.equal(panel.querySelectorAll('.approval-discussion-answer').length,12);
  assert.match(panel.querySelector('.approval-discussion-question').textContent,/Question 1$/);
  assert.equal(panel.querySelector('.approval-discussion-log b'),null,'answers are not raw HTML');
  panel.querySelector('[data-close]').click();
  app.document.querySelector('[data-approval-discuss]').click();
  await settle();
  assert.equal(app.document.querySelectorAll('.approval-discussion-answer').length,12);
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
  source.checked=true;
  submit(app,'Check changes');
  await settle();
  const coverage=panel.querySelector('details.approval-discussion-coverage');
  assert.match(coverage.querySelector('summary').textContent,/2 个仓库.*未完整覆盖/);
  assert.match(coverage.textContent,/已截断：service.go/);
  assert.match(coverage.textContent,/未附带：<a>.js/);
  assert.match(coverage.textContent,/工作区差异未读取到/);
  assert.equal(coverage.querySelector('a'),null);
  source.checked=false;
  submit(app,'Summarize');
  await settle();
  assert.equal(panel.querySelectorAll('.approval-discussion-coverage').length,1);
  const last=app.router.calls.filter(c=>c.path===discussion).at(-1);
  assert.deepEqual(last.body.history,[{question:'Check changes',answer:'Partial review'}]);
});
