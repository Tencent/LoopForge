import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const loginCatalog={engines:[{id:'codex',name:'Codex',personal:false,configured:true,runnerLogin:true}],models:[{id:'codex:runner-model',engine:'codex',name:'Runner Model'}]};
const open = (app,project='project-1',model='codex:runner-model') => app.evaluate(`{
 state.projectFilter=${JSON.stringify(project)};botUI.projectId=state.projectFilter;botUI.loading=false;
 const bot={id:'channel',projectId:state.projectFilter,name:'Channel',botId:'wx-test',model:${JSON.stringify(model)},enabled:true};
 botUI.items=[bot];botOpenEditor(bot);
}`);

test('channel picker uses project-scoped login catalog and explains actor credentials',async t=>{
 const app=await loadApp();t.after(app.close);
 app.router.get('/api/assistant/models',loginCatalog);
 open(app);await settle();
 const request=app.router.calls.filter(c=>c.path==='/api/assistant/models').at(-1);
 assert.equal(request.url.searchParams.get('feature'),'bot');
 assert.equal(request.url.searchParams.get('projectId'),'project-1');
 const executor=app.document.querySelector('#botModelPicker [data-feature-executor]');
 const model=app.document.querySelector('#botModelPicker [data-feature-model]');
 assert.equal(executor.value,'codex');assert.equal(executor.disabled,false);
 assert.equal(model.value,'codex:runner-model');assert.equal(model.disabled,false);
 assert.match(app.document.querySelector('#botForm').textContent,/API Key 优先/);
 assert.match(app.document.querySelector('#botForm').textContent,/本人默认执行机器/);
});

test('project changes and catalog errors never reuse another project capability',async t=>{
 const app=await loadApp();t.after(app.close);
 app.router.get('/api/assistant/models',call=>call.url.searchParams.get('projectId')==='project-1'?loginCatalog:{status:403,body:{error:'无权访问项目'}});
 open(app);await settle();
 open(app,'project-2','codex:saved-model');await settle();
 const request=app.router.calls.filter(c=>c.path==='/api/assistant/models').at(-1);
 assert.equal(request.url.searchParams.get('projectId'),'project-2');
 const model=app.document.querySelector('#botModelPicker [data-feature-model]');
 assert.equal(model.value,'codex:saved-model');assert.equal(model.disabled,true);
 assert.match(app.document.querySelector('#botForm').textContent,/模型列表加载失败/);
});

test('offline Runner shows actionable reason without silently replacing saved model',async t=>{
 const app=await loadApp();t.after(app.close);
 app.router.get('/api/assistant/models',{engines:[{id:'codex',name:'Codex',personal:false,configured:false,runnerLoginError:'默认执行机器已离线，请启动 Runner 后重试'}],models:[]});
 open(app);await settle();
 const model=app.document.querySelector('#botModelPicker [data-feature-model]');
 assert.equal(model.value,'codex:runner-model');assert.equal(model.disabled,true);
 assert.match(app.document.querySelector('#botForm').textContent,/默认执行机器已离线/);
});
