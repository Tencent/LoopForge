import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

function question(options) {
  return {
    id: 'run-question', status:'waiting', workflowId:'flow-1', revision:3,
    executionContext:{projectId:'project-1', responsibleUserId:7},
    workflowSnapshot:{id:'flow-1', name:'Delivery', nodes:[{id:'ask',type:'agent',name:'Choose',rejectTo:'plan'}]},
    nodes:{ask:{nodeId:'ask',status:'waiting_approval',activity:'等待人工确认',attempt:2,reworkCount:1,
      gateResult:{decision:'human',reason:'Need a choice',actionRequired:'Which option?',answerOptions:options}}},
  };
}

async function setup(t,run,lang='zh') {
  const app=await loadApp({lang});
  t.after(app.close);
  app.router.get('/api/runs/run-question',run);
  app.evaluate(`state.currentUser={id:7,loginName:'reviewer'};state.data.runs=[${JSON.stringify(run)}];state.data.tasks=[];state.data.issues=[];`);
  await app.evaluate('renderApprovals(true)');
  return app;
}

test('a question requires a real answer and is not a single or batch approval',async t=>{
  const app=await setup(t,question());
  const card=app.document.querySelector('#approvalList .ap-card');
  assert.equal(app.evaluate('approvalSelectable(state.approvalItems[0])'),false);
  assert.equal(card.querySelector('[data-approve],[data-reject],[data-ap-select]'),null);
  assert.match(card.textContent,/你的答复（必填）/);
  const field=card.querySelector('textarea'),submit=card.querySelector('[data-submit-answer]');
  assert.equal(field.required,true);
  assert.equal(submit.disabled,true);
  field.value='   \n';
  field.dispatchEvent(new app.window.Event('input'));
  submit.click();
  assert.equal(app.router.calls.some(c=>c.method==='POST'&&c.path.startsWith('/api/runs/')),false);
  field.value='  处理这一项  ';
  field.dispatchEvent(new app.window.Event('input'));
  assert.equal(submit.disabled,false);
  app.router.post('/api/runs/run-question/retry',{error:'not accepted'},400);
  submit.click();
  await settle(5);
  assert.equal(field.value.trim(),'处理这一项');
  assert.equal(submit.disabled,false);
  assert.equal(app.router.calls.find(c=>c.method==='POST'&&c.path==='/api/runs/run-question/retry').body.context,'处理这一项');
});

test('single choice has no default, keeps the note across refresh and submits only once for the rendered attempt',async t=>{
  const run=question(['Preview <unsafe>','Both','Review only']);
  const app=await setup(t,run);
  const first=app.document.querySelector('#approvalList .ap-card');
  assert.equal(first.querySelector('unsafe'),null);
  assert.equal(first.querySelector('[data-answer-option]:checked'),null);
  const field=first.querySelector('textarea');
  field.value='0.2.18';
  field.dispatchEvent(new app.window.Event('input'));
  assert.equal(first.querySelector('[data-submit-answer]').disabled,true);
  first.querySelectorAll('[data-answer-option]')[1].click();
  await app.evaluate('renderApprovals(true)');
  const card=app.document.querySelector('#approvalList .ap-card');
  assert.equal(card.querySelector('[data-answer-option]:checked').value,'Both');
  assert.equal(card.querySelector('textarea').value,'0.2.18');
  const submit=card.querySelector('[data-submit-answer]');
  assert.equal(submit.textContent,'提交答案并继续');
  assert.equal(submit.disabled,false);
  let finish;
  app.router.post('/api/runs/run-question/retry',()=>new Promise(resolve=>{finish=resolve}));
  app.router.get('/api/runs/run-question',{...run,status:'running',nodes:{ask:{status:'running',answerCount:1,attempt:3}}});
  app.evaluate('state.data.runs[0].nodes.ask.attempt=8');
  submit.click();
  submit.click();
  assert.match(card.textContent,/正在提交答案/);
  const calls=app.router.calls.filter(c=>c.method==='POST'&&c.path.startsWith('/api/runs/'));
  assert.equal(calls.length,1);
  assert.equal(calls[0].path,'/api/runs/run-question/retry');
  assert.deepEqual(calls[0].body.expected,{status:'waiting_approval',attempt:2,reworkCount:1});
  assert.equal(calls[0].body.context,'Both\n0.2.18');
  assert.equal(calls[0].body.reason,'回答节点问题');
  finish({ok:true});
  await settle(6);
  assert.equal(app.document.querySelector('#approvalList [data-submit-answer]'),null);
  assert.match(app.evaluate('nodeExecutionCount({attempt:3,answerCount:1})'),/已答复 1 次/);
  assert.equal(app.evaluate('nodeExecutionCount({attempt:3})'),'3');
});

test('run view keeps the choice on the same attempt only, and route approvals keep their controls',async t=>{
  const run=question(['A','B']);
  const app=await setup(t,run,'en');
  app.evaluate(`state.activeRun=${JSON.stringify(run)};state.selectedRun='run-question';state.selectedRunNode='ask';renderRunDetail(state.activeRun)`);
  const panel=()=>app.document.querySelector('#runDetail [data-run-approval]');
  assert.match(panel().textContent,/Submit answer and continue/);
  assert.equal(panel().querySelector('[data-approve]'),null);
  panel().querySelector('[data-answer-option]').click();
  assert.equal(app.document.querySelector('#approvalList [data-answer-option]:checked'),null);
  app.evaluate('renderRunDetail(state.activeRun)');
  assert.equal(panel().querySelector('[data-answer-option]:checked').value,'A');
  app.evaluate('state.activeRun.nodes.ask.attempt++;renderRunDetail(state.activeRun)');
  assert.equal(panel().querySelector('[data-answer-option]:checked'),null);
  assert.equal(panel().querySelector('[data-submit-answer]').disabled,true);
  app.evaluate('state.activeRun.nodes.ask.gateResult.route=["ready"];renderRunDetail(state.activeRun)');
  assert.ok(panel().querySelector('[data-approve]'));
  assert.equal(panel().querySelector('[data-submit-answer]'),null);
});
