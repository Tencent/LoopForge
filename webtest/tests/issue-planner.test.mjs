import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp, sampleBootstrap, settle} from '../lib/load-app.mjs';

test('delivery planner previews without running and assembles a team only after explicit review',async t=>{
  const issue=sampleBootstrap().issues[0];
  const app=await loadApp({hash:'/issues'});
  t.after(app.close);
  const el=s=>app.document.querySelector(s);
  const squadPath='/api/issues/'+issue.id+'/squad';
  const planPath='/api/issues/'+issue.id+'/loop-plan';
  app.router.post(planPath,({body})=>({
    squadRevision:7,source:body.ai?'fallback':'rules',workflowId:'flow',name:'交付',
    request:{...body,digest:'server-plan',generate:body.squad,workflowId:'flow',ai:false,buildRole:'dev',testRole:'qa'},
    roles:[{id:'dev',name:'Developer'},{id:'qa',name:'QA'}],
    check:{sandbox:'Docker',autoSandbox:!!body.squad,steps:[{id:'a',name:'实施',role:'Developer'}]},assets:{},
    choices:[{id:'flow',name:'复用',revision:1,version:2}],
  }));
  app.router.post(squadPath,{tasks:[{status:'running'}]});
  const open=app.window.openIssuePlanner(issue);
  await settle();
  assert.equal(el('#confirmOkBtn').disabled,true);
  assert.ok(el('[data-mode]'));
  assert.doesNotMatch(el('.ip-result').textContent,/启动时自动选择沙箱/);
  assert.match(el('.ip-result').textContent,/Docker/);
  assert.equal(app.evaluate("userDisplay({loginName:'studio',chineseName:'studio'})"),'studio');
  assert.equal(app.evaluate("userDisplay({loginName:'dev',chineseName:'林辰'})"),'dev(林辰)');
  el('[data-team]').click();
  await settle();
  assert.equal(el('[data-mode]'),null);
  assert.match(el('.ip-result').textContent,/启动时自动选择沙箱（当前可用 Docker）/);
  assert.equal(el('[data-choice=buildRole]').value,'dev');
  assert.equal(el('[data-choice=testRole]').value,'qa');
  el('[data-ai]').click();
  await settle();
  assert.match(el('.issue-planner [role=status]').textContent,/模型不可用/);
  el('[data-agree]').click();
  el('[data-goal]').dispatchEvent(new app.window.Event('input'));
  assert.equal(el('#confirmOkBtn').disabled,true);
  el('[data-preview]').click();
  await settle();
  assert.equal(app.router.calls.filter(c=>c.path===squadPath).length,0);
  el('[data-agree]').click();
  el('#confirmOkBtn').click();
  await open;
  const writes=app.router.calls.filter(c=>c.path===squadPath&&c.method==='POST');
  assert.equal(writes.length,1);
  assert.equal(writes[0].body.revision,7);
  assert.equal(writes[0].body.action,'assemble');
  assert.equal(writes[0].body.plan.digest,'server-plan');
  assert.equal(writes[0].body.plan.confirmed,true);
  assert.equal(writes[0].body.plan.ai,false);
  assert.equal(app.router.calls.some(c=>c.path.endsWith('/dispatch')),false);
});

test('an empty project can prepare starter roles without triggering a run or a model',async t=>{
  const issue=sampleBootstrap().issues[0];
  const app=await loadApp({hash:'/issues'});
  t.after(app.close);
  app.evaluate(`state.projectFilter=${JSON.stringify(issue.projectId)}`);
  const el=s=>app.document.querySelector(s);
  const path='/api/issues/'+issue.id;
  let added=0;
  app.router.post(path+'/starter-roles',()=>{added++;return {created:2}});
  app.router.post(path+'/loop-plan',({body})=>added?{
    squadRevision:0,executorSetup:true,source:'rules',name:'分工',request:{...body,digest:'server-plan',buildRole:'dev',testRole:'qa'},
    roles:[{id:'dev',name:'Developer'},{id:'qa',name:'QA'}],check:{steps:[],blocker:'Missing CLI'},assets:{},choices:[]
  }:{status:409,body:{code:'starter_roles_required',error:'Missing roles'}});
  const open=app.window.openIssuePlanner(issue);
  await settle();
  el('[data-team]').click();
  await settle();
  assert.equal(added,0);
  assert(el('#confirmOkBtn').disabled);
  const button=el('[data-setup-roles]');
  button.click();button.click();
  await settle();
  assert.equal(added,1);
  assert(el('#confirmOkBtn').disabled);
  assert.equal(el('[data-choice=testRole]').value,'qa');
  assert.match(el('.ip-block').textContent,/Missing CLI/);
  assert.equal(el('.ip-block a').getAttribute('href'),'#/settings');
  assert(!app.router.calls.some(c=>c.path.endsWith('/dispatch')||c.path.endsWith('/squad')||c.body?.ai));
  el('#confirmCancelBtn').click();
  await open;
});
