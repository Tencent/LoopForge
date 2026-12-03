import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';

function attachRun(app){
  const host=app.document.createElement('div');
  host.innerHTML='<div class="run-header-actions"></div><div class="run-header-meta"></div>';
  app.document.body.appendChild(host);app.window.__feedbackHost=host;
  app.evaluate(`state.projectFilter='project-1';state.selectedRunNode='code';evoDecorateRunDetail(window.__feedbackHost,{id:'feedback-run',status:'succeeded',executionContext:{projectId:'project-1'}})`);
  return host;
}
function submit(app,text){
  app.document.querySelector('#confirmPromptMultiline').value=text;
  app.document.querySelector('#confirmOkBtn').click();
}

test('feedback keeps its selected node and links to its actual problem without a separate check',async t=>{
  const detail='预期有 reason 字段，实际产物缺少 reason。';
  const finding={id:'feedback-finding',projectId:'project-1',assetKind:'agent',assetId:'role',assetName:'日志分析',status:'open',sampleRunIds:['feedback-run'],triage:{verdict:'watch'},clusters:[{id:'feedback-cluster',kind:'user_feedback',label:detail,runs:1}]};
  const app=await loadApp({routes:[
    {method:'POST',path:'/api/runs/feedback-run/feedback',body:{projectId:'project-1',findingId:finding.id,clusterId:'feedback-cluster',message:'反馈已加入RSI工作台。'}},
    {method:'GET',path:'/api/evolution/overview?projectId=project-1',body:{health:[],queue:[]}},
    {method:'GET',path:'/api/evolution/findings?projectId=project-1',body:[finding]},
    {method:'GET',path:'/api/evolution/findings/feedback-finding/runs?cluster=feedback-cluster',body:{items:[],complete:true,total:0}},
  ]});t.after(app.close);
  const host=attachRun(app);
  host.querySelector('[data-evo-feedback]').click();await settle(2);
  app.evaluate(`state.selectedRunNode='different-node'`);
  submit(app,detail);await settle(5);
  const request=app.router.calls.find(c=>c.path==='/api/runs/feedback-run/feedback');
  assert.deepEqual(request.body,{nodeId:'code',detail});
  assert.match(host.querySelector('.evo-feedback-result').textContent,/已加入RSI工作台/);
  host.querySelector('.evo-feedback-result button').click();await settle(8);
  assert.equal(app.window.location.hash,'#/evolution/findings/feedback-finding/feedback-cluster');
  assert.match(app.document.querySelector('#evoFindingTitle').textContent,/缺少 reason/);
  app.document.querySelector('[data-evo-source-example="user_feedback"]').click();
  assert.match(app.document.querySelector('#evoStorySourceExample').textContent,/缺少 reason/);
  assert.equal(app.router.calls.filter(c=>c.path==='/api/evolution/diagnose').length,0,'opening the saved feedback is a read-only action');
});

test('recorded-only feedback explains why instead of promising a generated problem',async t=>{
  const app=await loadApp({routes:[{method:'POST',path:'/api/runs/feedback-run/feedback',body:{projectId:'project-1',message:'反馈已保存。该节点未绑定已保存角色。<img src=x>'}}]});t.after(app.close);
  const host=attachRun(app);
  host.querySelector('[data-evo-feedback]').click();await settle(2);submit(app,'实际输出不符合预期');await settle(5);
  const result=host.querySelector('.evo-feedback-result');
  assert.match(result.textContent,/未绑定已保存角色/);
  assert.equal(result.querySelector('img'),null);
  assert.equal(result.querySelector('button'),null);
});

test('queued findings explain why dismiss is disabled until the queue entry is removed', async (t) => {
  const app = await loadApp(); t.after(app.close);
  const result = app.evaluate(`(() => {
    const f={id:'queued-finding',status:'open',assetKind:'agent',assetId:'writer',sampleRunIds:[]};
    const row={f,title:'Finding',key:'queued-finding',c:{count:1,runs:1},runs:[]};
    evo.overview={queue:[{findingId:f.id,status:'queued'}],findings:[f],proposals:[]};
    const button=()=>{const host=document.createElement('div');host.innerHTML=evoProblemHTML(row);return host.querySelector('[data-evo-dismiss]')};
    const queued=button();
    evo.overview.queue=[];
    return [queued.disabled,queued.title,button().disabled];
  })()`);
  assert.equal(result[0],true);
  assert.match(result[1],/取消排队/);
  assert.equal(result[2],false);
});

test('English mode renders the run detail feedback and pin controls in English', async (t) => {
  const app = await loadApp({ lang: 'en' }); t.after(app.close);
  const isEn = app.evaluate(`document.documentElement.dataset.lang==='en' && window.lfT('中文','English')==='English'`);
  assert.equal(isEn, true, 'the app must boot in English mode for this test');
  const labels = app.evaluate(`(() => {
    const host=document.createElement('div');
    host.innerHTML='<div class="run-header-actions"></div><div class="run-header-meta"></div>';
    evoDecorateRunDetail(host,{id:'i18n-run',status:'succeeded',executionContext:{projectId:'project-1'}});
    const buttons=[...host.querySelectorAll('[data-evo-feedback],[data-evo-pin]')].map(b=>({label:b.textContent.trim(),title:b.title}));
    evoDecorateRunDetail(host,{id:'i18n-replay',status:'succeeded',executionContext:{purpose:'evolution_replay',projectId:'project-1'}});
    const chip=host.querySelector('.evo-replay-chip');
    return {buttons,chip:{label:chip?.textContent.trim(),title:chip?.title}};
  })()`);
  const HAN = /[㐀-鿿]/;
  for (const b of labels.buttons) {
    assert.doesNotMatch(b.label, HAN);
    assert.doesNotMatch(b.title, HAN);
  }
  assert.match(labels.buttons[0].label, /Report an issue/);
  assert.match(labels.buttons[1].label, /Pin as regression sample/);
  assert.doesNotMatch(labels.chip.label, HAN);
  assert.doesNotMatch(labels.chip.title, HAN);
});

test('English mode unpins a regression sample with an English toast', async (t) => {
  const app = await loadApp({ lang: 'en' }); t.after(app.close);
  app.evaluate(`
    window.__unpinToasts=[];
    window.__origToast=window.toast;
    window.toast=(msg,kind)=>{window.__unpinToasts.push(String(msg));return window.__origToast(msg,kind);};
    window.evoAfterChange=async()=>{};
    const view=document.createElement('div');
    view.id='evolutionView';
    const btn=document.createElement('button');
    btn.dataset.evoUnpin='en-unpin-run';
    view.appendChild(btn);
    document.body.appendChild(view);
    btn.click();
  `);
  await settle(6);
  const toasts = app.evaluate(`(()=>{window.toast=window.__origToast;return window.__unpinToasts})()`);
  assert.equal(toasts.length, 1);
  assert.equal(toasts[0], 'Sample removed');
});

test('English mode localizes the server reasons when pinning a regression sample fails', async (t) => {
  const app = await loadApp({ lang: 'en', routes: [
    { method: 'POST', path: '/api/runs/pin-fail-run/pin-sample', status: 409, body: { error: '只能把成功的业务运行设为回归样本' } },
  ] }); t.after(app.close);
  app.evaluate(`
    window.__pinToasts=[];
    window.__origToast=window.toast;
    window.toast=(msg,kind)=>{window.__pinToasts.push(String(msg));return window.__origToast(msg,kind);};
    window.afPrompt=async()=>'';
    const view=document.createElement('div');
    view.id='evolutionView';
    document.body.appendChild(view);
    const host=document.createElement('div');
    host.innerHTML='<div class="run-header-actions"></div><div class="run-header-meta"></div>';
    document.body.appendChild(host);
    evoDecorateRunDetail(host,{id:'pin-fail-run',status:'succeeded',executionContext:{projectId:'project-1'}});
    host.querySelector('[data-evo-pin]').click();
  `);
  await settle(8);
  const toasts = app.evaluate('window.__pinToasts');
  assert.equal(toasts.length, 1);
  assert.match(toasts[0], /Only successful business runs .* can be pinned as regression samples/);
  assert.doesNotMatch(toasts[0], /[\u3400-\u9fff]/);
});
