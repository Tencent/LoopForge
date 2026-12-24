import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp, settle} from '../lib/load-app.mjs';

const discussion='/api/runs/discuss/approval-discussion';
const targets={editId:'work',reviewId:'review'};
const expected={status:'waiting_approval',attempt:3,reworkCount:1};

async function fixture(t,diffRepositories=[{key:'1:api',name:'api'}],discussionModel) {
  const app=await loadApp();
  t.after(app.close);
  app.router.post(discussion,({body})=>body.question
    ? {targets,answer:'Check <b>this</b> boundary',diffIncluded:!!body.diffRepositoryKeys?.length}
    : {targets,diffRepositories,diffRepositoryLimit:12,discussionModel});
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

function editPrompt(app,text){
  const field=app.document.querySelector('#confirmPromptMultiline');
  field.value=text;
  field.dispatchEvent(new app.window.Event('input'));
}

test('discussion shows caller model as text and refreshes it without a model override',async t=>{
  const app=await fixture(t,[],{executor:'Codex',model:'test-model',effort:'high'});
  const meta=app.document.querySelector('.approval-discussion header [data-discussion-model]');
  assert.equal(meta.hidden,false);
  assert.equal(meta.textContent,'Codex · test-model · 高');
  app.router.post(discussion,{targets,answer:'Done',discussionModel:{executor:'Claude Code',model:'<b>other</b>'}});
  submit(app,'Why?');
  await settle();
  assert.equal(meta.textContent,'Claude Code · <b>other</b>');
  assert.equal(meta.childElementCount,0);
  const calls=app.router.calls.filter(c=>c.path===discussion);
  assert.equal(calls.length,2);
  assert.ok(calls.every(c=>!('model' in c.body||'executor' in c.body||'effort' in c.body)));
});

test('the picker defaults to all checkouts, sends only checked keys and remembers the choice per approval',async t=>{
  const repos=[{key:'1:a',name:'api'},{key:'2:b',name:'ui'},{key:'3:c',name:'<img src=x>'}];
  const app=await fixture(t,repos);
  const {document}=app;
  const checks=()=>[...document.querySelectorAll('.approval-discussion [data-diff-list] input')];
  const all=()=>document.querySelector('.approval-discussion [data-diff]');
  const body=()=>app.router.calls.filter(c=>c.path===discussion).at(-1).body;
  assert.deepEqual(body().diffRepositoryKeys,[],'opening never reads patches');
  assert.equal(document.querySelector('[data-diff-list] img'),null);
  assert.deepEqual(checks().map(c=>c.checked),[true,true,true]);
  assert.ok(all().checked);
  submit(app,'All');
  assert.ok(checks().every(c=>c.disabled));
  await settle();
  assert.deepEqual(body().diffRepositoryKeys,['1:a','2:b','3:c']);
  checks()[0].click();
  checks()[2].click();
  assert.ok(all().indeterminate);
  assert.equal(document.querySelector('[data-diff-count]').textContent,'1/3');
  submit(app,'UI only');
  await settle();
  assert.deepEqual(body().diffRepositoryKeys,['2:b']);
  assert.ok(!body().includeDiff,'old servers must not send all diffs for a subset');
  async function reopen(attempt){
    document.querySelector('.approval-discussion [data-close]').click();
    const opener=document.querySelector('[data-approval-discuss]');
    opener.dataset.attempt=attempt;
    opener.click();
    await settle();
  }
  await reopen('3');
  assert.deepEqual(checks().map(c=>c.checked),[false,true,false]);
  all().click();
  assert.ok(checks().every(c=>c.checked));
  all().click();
  assert.ok(checks().every(c=>!c.checked));
  submit(app,'No patches');
  await settle();
  assert.deepEqual(body().diffRepositoryKeys,[]);
  await reopen('3');
  assert.ok(!all().checked&&!all().indeterminate);
  await reopen('4');
  assert.ok(all().checked);
});

test('no checkouts hides the picker without disabling questions',async t=>{
  const app=await fixture(t,[]);
  assert.ok(app.document.querySelector('[data-discussion-model]').hidden);
  assert.ok(app.document.querySelector('.approval-discussion-sources').hidden);
  submit(app,'Summary');
  await settle();
  assert.deepEqual(app.router.calls.filter(c=>c.path===discussion).at(-1).body.diffRepositoryKeys,[]);
  assert.ok(app.document.querySelector('.approval-discussion-answer'));
});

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
  for(const selector of ['[type=submit]','[data-edit]','[data-use-answer]','[data-review]','[data-diff]']){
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
  assert.equal(panel.querySelector('[data-diff]').checked,true);
  assert.ok(panel.querySelector('[data-diff-list]').hidden);
  assert.equal(panel.querySelector('[data-edit]').hidden,false);
  for(let i=0;i<13;i++){
    submit(app,'Question '+i);
    await settle();
  }
  const calls=app.router.calls.filter(c=>c.method==='POST'&&c.path.startsWith('/api/runs/'));
  assert.equal(calls.length,14);
  assert.ok(calls.every(c=>c.path===discussion&&!c.body.includeDiff));
  assert.equal(calls[0].body.question,'');
  assert.deepEqual(calls[0].body.diffRepositoryKeys,[]);
  assert.deepEqual(calls[1].body.diffRepositoryKeys,['1:api']);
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

test('a login page is not an accepted retry and does not erase the discussion',async t=>{
  const app=await fixture(t);
  const {document}=app;
  app.router.post('/api/runs/discuss/retry','<html>Login</html>',200);
  app.evaluate('syncRunControlState=async()=>{throw Error("unexpected refresh")}');
  submit(app,'Keep this discussion');
  await settle();
  document.querySelector('[data-edit]').click();
  await settle();
  editPrompt(app,'Fix this');
  document.querySelector('#confirmOkBtn').click();
  await settle();
  const panel=document.querySelector('.approval-discussion');
  assert.ok(panel?.open);
  assert.match(panel.querySelector('[role=status]').textContent,/无法确认重跑结果/);
  assert.equal(app.router.calls.filter(c=>c.path.endsWith('/retry')).length,1);
  panel.querySelector('[data-close]').click();
  document.querySelector('[data-approval-discuss]').click();
  await settle();
  assert.match(document.querySelector('.approval-discussion-log').textContent,/Keep this discussion/);
});

for(const [button,target] of [['edit','work'],['review','review']]){
  test(`${button} requires confirmation and sends only edited instructions, not the discussion`,async t=>{
    const app=await fixture(t);
    app.evaluate('syncRunControlState=async()=>({status:"running"})');
    const {document}=app;
    const click=()=>document.querySelector('[data-'+button+']').click();
    submit(app,'A question, not instructions');
    await settle();
    click();
    await settle();
    const modify=button==='edit';
    assert.equal(document.querySelector('#confirmTitle').textContent,modify?'修改代码并复审':'重新评审现有代码');
    assert.equal(document.querySelector('#confirmOkBtn').textContent,modify?'开始修改':'开始评审');
    assert.equal(document.querySelector('.approval-step-path').textContent,modify?'开发 → 评审 → 验收':'评审 → 验收');
    assert.equal(document.querySelector('#confirmPromptMultiline').value,'');
    assert.equal(document.querySelector('#confirmOkBtn').disabled,modify);
    assert.match(document.querySelector('#confirmMessage').textContent,modify?/不限制修改范围/:/不自动返工/);
    document.querySelector('#confirmCancelBtn').click();
    await settle();
    const writes=()=>app.router.calls.filter(c=>c.path.endsWith('/retry'));
    assert.equal(writes().length,0);
    assert.ok(document.querySelector('.approval-discussion').open);
    click();
    await settle();
    editPrompt(app,'Only this');
    document.querySelector('#confirmOkBtn').click();
    await settle();
    assert.equal(writes().length,1);
    assert.deepEqual(writes()[0].body,{nodeId:target,fromApprovalId:'gate',expected,context:'Only this'});
    assert.equal(document.querySelector('.approval-discussion'),null);
    assert.ok(!app.router.calls.some(c=>c.path.endsWith('/approve')||c.path.endsWith('/reject')));
  });
}

test('copy and edit use the chosen reply, never the last answer, coverage or an unsent draft',async t=>{
  const app=await fixture(t);
  const {document}=app;
  const answer='**First**: simplify `parse()`.';
  app.router.post(discussion,({body})=>({targets,answer:body.question==='one'?answer:'Second',diffIncluded:true,
    diffCoverage:[{repository:'project',included:1}]}));
  for(const q of ['one','two']){submit(app,q);await settle()}
  const field=document.querySelector('.approval-discussion textarea');
  field.value='Keep my question';
  field.dispatchEvent(new app.window.Event('input'));
  const first=document.querySelector('.approval-discussion-answer');
  let copied;
  Object.defineProperty(app.window,'isSecureContext',{value:true});
  app.window.navigator.clipboard.writeText=async text=>{copied=text};
  await first.querySelector('[data-copy-answer]').onclick();
  assert.equal(copied,answer);
  app.window.navigator.clipboard.writeText=async()=>{throw new Error('blocked')};
  document.execCommand=command=>{
    copied=document.querySelector('dialog[open] textarea[readonly]').value;
    return command==='copy';
  };
  await first.querySelector('[data-copy-answer]').onclick();
  assert.equal(copied,answer);
  assert.equal(document.querySelector('.approval-discussion textarea[readonly]'),null);
  const use=first.querySelector('[data-use-answer]');
  use.click();await settle();
  assert.equal(document.querySelector('#confirmPromptMultiline').value,answer);
  editPrompt(app,'界'.repeat(2600));
  assert.ok(document.querySelector('#confirmOkBtn').disabled);
  assert.match(document.querySelector('.approval-step-warning').textContent,/7600/);
  editPrompt(app,'   ');
  assert.ok(document.querySelector('#confirmOkBtn').disabled);
  document.querySelector('#confirmCancelBtn').click();await settle();
  assert.equal(field.value,'Keep my question');
  assert.equal(document.activeElement,use);
  assert.equal(document.querySelector('.approval-step-path'),null);
  assert.equal(document.querySelector('#confirmOkBtn').disabled,false);
  const writes=()=>app.router.calls.filter(c=>c.path.endsWith('/retry'));
  assert.equal(writes().length,0);
  app.evaluate('syncRunControlState=async()=>({status:"running"})');
  use.click();await settle();
  editPrompt(app,'  Confirmed instructions  ');
  document.querySelector('#confirmOkBtn').click();await settle();
  assert.deepEqual(writes().map(c=>c.body),[{nodeId:'work',fromApprovalId:'gate',expected,context:'Confirmed instructions'}]);
});

test('reopened answers honor current targets and approval-list step names',async t=>{
  const app=await fixture(t);
  const {document}=app;
  submit(app,'Check this');await settle();
  document.querySelector('.approval-discussion [data-close]').click();
  app.evaluate(`state.approvalItems=[state.activeRun];state.activeRun=null;`);
  app.router.post(discussion,{targets:{reviewId:'review'}});
  document.querySelector('[data-approval-discuss]').click();await settle();
  assert.ok(document.querySelector('[data-use-answer]').hidden);
  assert.ok(document.querySelector('.approval-discussion [data-edit]').hidden);
  assert.ok(!document.querySelector('[data-copy-answer]').hidden);
  document.querySelector('.approval-discussion [data-review]').click();await settle();
  assert.equal(document.querySelector('.approval-step-path').textContent,'评审 → 验收');
  document.querySelector('#confirmCancelBtn').click();await settle();
  app.router.post(discussion,{error:'changed',code:'APPROVAL_CHANGED'},409);
  submit(app,'More');await settle();
  assert.ok(document.querySelector('.approval-discussion [data-review]').disabled);
  assert.ok(!app.router.calls.some(c=>c.path.endsWith('/retry')));
});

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
  const app=await fixture(t,['api','ui','lib'].map(name=>({key:name,name})));
  const panel=app.document.querySelector('.approval-discussion');
  const source=panel.querySelector('[data-diff]');
  app.router.post(discussion,({body})=>body.diffRepositoryKeys.length?{
    answer:'Partial review',targets,diffIncluded:true,
    diffCoverage:[
      {repository:'api',included:2,truncated:['service.go (working tree)'],untracked:2,untrackedIncluded:1,targetBranch:'main',targetSha:'123456781234',headSha:'abcdef123456',remoteMismatch:true},
      {repository:'ui',included:1,omitted:['<a>.js (committed)']},
      {repository:'lib',included:0,workingUnavailable:true,untrackedUnavailable:true,gitTruncated:true,committedUnavailable:true}
    ]
  }:{answer:'Summary',targets});
  submit(app,'Check changes');
  await settle();
  const coverage=panel.querySelector('details.approval-discussion-coverage');
  assert.match(coverage.querySelector('summary').textContent,/2 个仓库.*未完整覆盖/);
  assert.match(coverage.textContent,/已截断：service.go/);
  assert.match(coverage.textContent,/未附带：<a>.js/);
  assert.match(coverage.textContent,/工作区差异未读取到/);
  assert.match(coverage.textContent,/main@12345678.*abcdef12/);
  assert.match(coverage.textContent,/远端不同/);
  assert.match(coverage.textContent,/未附带 2 个未跟踪文件/);
  assert.match(coverage.textContent,/含 1 个未跟踪的源码文件/);
  assert.match(coverage.textContent,/无法核对未跟踪文件/);
  assert.match(coverage.textContent,/无法核对交付目标/);
  assert.equal(coverage.querySelector('a'),null);
  source.click();
  submit(app,'Summarize');
  await settle();
  assert.equal(panel.querySelectorAll('.approval-discussion-coverage').length,1);
  const last=app.router.calls.filter(c=>c.path===discussion).at(-1);
  assert.deepEqual(last.body.diffRepositoryKeys,[]);
  assert.deepEqual(last.body.history,[{question:'Check changes',answer:'Partial review'}]);
});
