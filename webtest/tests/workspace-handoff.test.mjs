import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';

const endpoint='/api/runs/hand';
async function fixture(t,{taken=false,actions=['claim'],paused=false}={}){
  const app=await loadApp();
  t.after(app.close);
  const nodeId=paused?'work':'gate';
  const takeover=taken?{ownerId:7,ownerName:'<b>Editor</b>',nodeId,until:new Date(Date.now()+3600000).toISOString()}:null;
  app.router.get(endpoint+'/control',{revision:5,workspaceTakeover:takeover,workspaceHandoff:{
    actions,nodeId,targets:paused?{}:{editId:'work',reviewId:'check'}}});
  app.router.post(endpoint+'/workspace/handoff',{ok:true});
  app.evaluate(`
    state.currentUser={id:7,isPlatformAdmin:true};
    state.activeRun={id:'hand',status:'waiting',revision:5,workspaceTakeover:${JSON.stringify(takeover)},pauseRequested:${paused},
      executionContext:{projectId:'project-1'},workflowSnapshot:{nodes:[{id:'gate',name:'Sign off',type:'approval'},
        {id:'check',name:'Check <b>this</b>',type:'agent'},{id:'work',name:'Build',type:'agent'}]},
      nodes:{${nodeId}:{status:'waiting_approval',attempt:1}}};
    const r=state.activeRun,gate=r.workflowSnapshot.nodes[0];
    const root=document.createElement('section');
    document.body.appendChild(root);
    root.innerHTML=r.pauseRequested?pausedRunPanelHTML(r):approvalCalloutHTML(gate,r.nodes.gate,[gate],r);
    bindReviewArtifactActions(root,r);
    syncRunControlState=async()=>({});
  `);
  await settle();
  return {app,root:app.evaluate('root'),calls:()=>app.router.calls.filter(c=>c.method==='POST'&&c.path===endpoint+'/workspace/handoff')};
}

test('claim requires confirmation and binds to the displayed revision',async t=>{
  const {app,root,calls}=await fixture(t);
  const claim=root.querySelector('[data-handoff=claim]');
  assert.ok(claim);
  claim.click();await settle();
  app.document.querySelector('#confirmCancelBtn').click();await settle();
  assert.equal(calls().length,0);
  claim.click();claim.click();await settle();
  app.document.querySelector('#confirmOkBtn').click();await settle();
  assert.deepEqual(calls().map(c=>c.body),[{action:'claim',revision:5,confirm:true,context:''}]);
});

test('taken workspace removes stale approvals, including bulk decisions; review is explicit',async t=>{
  const {app,root,calls}=await fixture(t,{taken:true,actions:['review','develop','renew','return']});
  assert.match(root.textContent,/Editor/);
  assert.equal(root.querySelector('.callout-title-row span b'),null);
  assert.equal(root.querySelector('[data-approve],[data-reject],[data-approval-discuss]'),null);
  assert.equal(app.evaluate('approvalSelectable(r)'),false);
  assert.equal(app.evaluate('canRerunFromNode(r)'),false);
  for(const action of ['copy','renew','review','develop','return'])assert.ok(root.querySelector('[data-handoff='+action+']'));
  assert.deepEqual([...root.querySelectorAll('.workspace-handoff-choices button')].map(b=>b.dataset.handoff),['review','develop','return']);
  assert.match(root.querySelector('[data-handoff=review] .approval-step-hint').textContent,/不自动返工/);
  assert.match(root.querySelector('[data-handoff=return] .approval-step-hint').textContent,/仍停在当前步骤/);
  root.querySelector('[data-handoff=review]').click();await settle();
  assert.equal(app.document.querySelector('.approval-step-path').textContent,'Check <b>this</b> → Sign off');
  assert.equal(app.document.querySelector('.approval-step-path b'),null);
  assert.equal(app.document.querySelector('#confirmOkBtn').disabled,false);
  app.document.querySelector('#confirmPromptMultiline').value='check saved changes';
  app.document.querySelector('#confirmOkBtn').click();await settle();
  assert.deepEqual(calls().map(c=>c.body),[{action:'review',revision:5,confirm:true,context:'check saved changes'}]);
  assert.ok(!app.router.calls.some(c=>c.path.endsWith('/approve')||c.path.endsWith('/retry')));
});

test('handback for development previews the actual path and requires confirmed instructions',async t=>{
  const {app,root,calls}=await fixture(t,{taken:true,actions:['review','develop','renew','return','cancel']});
  const {document}=app;
  const button=root.querySelector('[data-handoff=develop]');
  assert.match(button.textContent,/保留你的修改/);
  assert.equal(root.querySelector('.workspace-handoff-choices .danger-outline'),null);
  button.click();await settle();
  assert.equal(document.querySelector('.approval-step-path').textContent,'Build → Check <b>this</b> → Sign off');
  const ok=document.querySelector('#confirmOkBtn'),field=document.querySelector('#confirmPromptMultiline');
  assert.ok(ok.disabled&&field.required);
  document.querySelector('#confirmCancelBtn').click();await settle();
  assert.equal(calls().length,0);
  assert.equal(document.querySelector('.approval-step-path'),null);
  button.click();await settle();
  field.value='  Preserve existing behavior  ';
  field.dispatchEvent(new app.window.Event('input'));
  ok.click();await settle();
  assert.deepEqual(calls().map(c=>c.body),[{action:'develop',revision:5,confirm:true,context:'Preserve existing behavior'}]);
});

test('return without changes and renewal explain their effects without starting a step',async t=>{
  const {app,root,calls}=await fixture(t,{taken:true,actions:['review','renew','return']});
  assert.equal(root.querySelector('[data-handoff=develop]'),null);
  for(const [action,hint] of [['return',/不启动任何步骤/],['renew',/从现在起 8 小时/]]){
    root.querySelector('[data-handoff='+action+']').click();await settle();
    assert.match(app.document.querySelector('#confirmMessage').textContent,hint);
    app.document.querySelector('#confirmCancelBtn').click();await settle();
  }
  assert.equal(calls().length,0);
});

test('paused agent can resume, not skip development; read-only viewers cannot hand back',async t=>{
  const {app,root,calls}=await fixture(t,{taken:true,paused:true,actions:['resume','renew','return']});
  assert.ok(root.querySelector('[data-handoff=resume]'));
  assert.equal(root.querySelector('[data-resume-paused],[data-handoff=review]'),null);
  root.querySelector('[data-handoff=resume]').click();await settle();
  assert.equal(app.document.querySelector('.approval-step-path').textContent,'Build');
  assert.match(app.document.querySelector('#confirmPromptLabel').textContent,/补充说明/);
  app.document.querySelector('#confirmCancelBtn').click();await settle();
  app.router.get(endpoint+'/control',{revision:5,allowedActions:[]});
  await app.evaluate("loadWorkspaceHandoff(root.querySelector('[data-workspace-plan]'))");
  assert.equal(root.querySelector('button'),null);
  assert.equal(calls().length,0);
});

test('stale control responses cannot enable a newly rendered decision',async t=>{
  const {app,root,calls}=await fixture(t,{actions:[]});
  app.router.get(endpoint+'/control',{revision:6,workspaceHandoff:{actions:['claim']}});
  await app.evaluate("loadWorkspaceHandoff(root.querySelector('[data-workspace-plan]'))");
  assert.equal(root.querySelector('[data-handoff]'),null);
  assert.equal(calls().length,0);
});

test('pause and claim never targets a different attempt after confirmation',async t=>{
  const {app,root,calls}=await fixture(t,{actions:[]});
  const plan={nodeId:'dev',attempt:2,reworkCount:1,actions:['pause_claim']};
  app.router.get(endpoint+'/control',{revision:6,workspaceHandoff:plan});
  app.evaluate(`
    Object.assign(r,{status:'running',nodes:{dev:{status:'running',attempt:2,reworkCount:1}}});
    root.innerHTML=workspaceHandoffSlot(r);
    bindWorkspaceHandoffs(root);
  `);
  await settle();
  root.querySelector('[data-handoff=pause_claim]').click();
  await settle();
  app.router.get(endpoint+'/control',{revision:7,workspaceHandoff:{...plan,attempt:3}});
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  assert.equal(calls().length,0);
});

test('recovery cancellation works without native access but requires two explicit confirmations',async t=>{
  const {app,root,calls}=await fixture(t,{taken:true,actions:['cancel']});
  assert.equal(root.querySelector('[data-handoff=copy]'),null);
  const click=async selector=>{app.document.querySelector(selector).click();await settle()};
  await click('[data-handoff=cancel]');
  await click('#confirmOkBtn');
  await click('#confirmCancelBtn');
  assert.equal(calls().length,0);
  await click('[data-handoff=cancel]');
  await click('#confirmOkBtn');
  assert.equal(calls().length,0);
  await click('#confirmOkBtn');
  assert.deepEqual(calls().map(c=>c.body),[{action:'cancel',revision:5,confirm:true,context:'',confirmCancel:true}]);
});
