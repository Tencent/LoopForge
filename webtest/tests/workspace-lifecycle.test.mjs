import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';

test('a stalled JSON body cannot leave global progress active; cancellations never retry a write', async t=>{
 const app=await loadApp();
 t.after(app.close);
 const {window:w,evaluate:run}=app;
 let requests=0;
 w.fetch=async(_,options)=>{
   requests++;
   return {ok:true,json:()=>options.method?Promise.resolve({ok:true}):new Promise(()=>{})};
 };
 await assert.rejects(run("api('/api/foo',{timeoutMs:12})"),{name:'TimeoutError'});
 assert.equal(run('apiInflight'),0);
 assert.equal(w.document.querySelector('#globalProgress').classList.contains('active'),false);
 await assert.rejects(run("api('/api/foo',{signal:AbortSignal.abort()})"),{name:'AbortError'});
 await run("api('/api/foo',{method:'PUT',body:'{}'})");
 assert.equal(requests,2);
});

test('a forced model refresh wins even when the older discovery ends last',async t=>{
 const app=await loadApp();
 t.after(app.close);
 const {window:w,evaluate:run}=app;
 let release;
 const result=id=>({ok:true,json:async()=>({default:id,models:[{id}]})});
 w.fetch=path=>path.includes('refresh')?Promise.resolve(result('new')):new Promise(done=>{release=()=>done(result('stale'))});
 const first=run('AgentFlowAssistantModels.load()');
 await run('AgentFlowAssistantModels.load({refresh:true})');
 release();await first;
 assert.equal(run('AgentFlowAssistantModels.catalog().default'),'new');
});

test('late schedule polls cannot reverse a pause or a newer manual reload',async t=>{
 const app=await loadApp();
 t.after(app.close);
 const {window:w,evaluate:run}=app;
 w.AbortSignal.timeout??=()=>new w.AbortController().signal;
 run("state.data={};renderSync=()=>{};api=async path=>path.endsWith('jobs')?new Promise(resolve=>window.finish=resolve):{logs:[]}");
 for(const mutation of ['state.scheduleRevision=1','scheduleReadVersion++']){
   const poll=run('refreshSyncStatus()');
   run(mutation+";state.data.scheduleJobs=[{enabled:false}]");
   w.finish([{enabled:true}]);await poll;
   assert.equal(run('state.data.scheduleJobs[0].enabled'),false);
 }
});
test('preference controls appear before optional catalogs, preserving edits',async t=>{
 const app=await loadApp();
 t.after(app.close);
 const {window:w,evaluate:run}=app;
 // jsdom omits the named-property getter provided by HTMLFormElement in browsers.
 for(const key of ['memory','instructions','workspaceDriver','memoryEnabled','proactiveRoles','proactiveSops','messageDuringGeneration','approvalReviewMode']){
   Object.defineProperty(w.HTMLFormElement.prototype,key,{get(){return this.elements.namedItem(key)}});
 }
 run(`state.currentUser={id:1};state.data={};
 AgentFlowAssistantModels.load=()=>new Promise(resolve=>window.finish=resolve);
 api=async path=>path.endsWith('/skills')?[]:{memory:'initial',memoryEnabled:true}`);
 await run('loadAssistantSettings()');
 const input=w.document.querySelector('#assistantPrefsMemory');
 assert.ok(input);
 input.value='my draft';
 w.finish(null);await settle();
 assert.equal(w.document.querySelector('#assistantPrefsMemory').value,'my draft');
});
test('late catalogs keep a live memory editor but changing accounts discards it',async t=>{
 const app=await loadApp();
 t.after(app.close);
 const {window:w,evaluate:run}=app;
 // jsdom omits the named-property getter provided by HTMLFormElement in browsers.
 for(const key of ['memory','instructions','workspaceDriver','memoryEnabled','proactiveRoles','proactiveSops','messageDuringGeneration','approvalReviewMode']){
   Object.defineProperty(w.HTMLFormElement.prototype,key,{get(){return this.elements.namedItem(key)}});
 }
 run(`state.currentView='assistant';state.currentUser={id:1};state.data={};
 window.mounts=0; mountAssistantMemoryLibrary=()=>{
   window.mounts++;
   assistantPrefsUI.memoryCleanup=()=>{assistantPrefsUI.memoryCleanup=null};
 };
 AgentFlowAssistantModels.load=()=>new Promise(resolve=>window.finish=resolve);
 api=async path=>path.endsWith('/skills')?[]:{memory:'initial',memoryEnabled:true}`);
 await run('loadAssistantSettings()');
 const original=w.document.querySelector('#assistantMemoryLibrary');
 assert.ok(original);
 w.finish(null);await settle();
 assert.equal(w.document.querySelector('#assistantMemoryLibrary'),original);
 assert.equal(w.mounts,1);
 const pending=run(`state.currentUser={id:2};
  api=async path=>path.endsWith('/skills')?[]:{memory:'second'};
  renderAssistantSettings()`);
 assert.equal(w.document.querySelector('#assistantPrefsMemory'),null);
 assert.equal(original.isConnected,false);
 await pending;
 assert.equal(w.document.querySelector('#assistantPrefsMemory').value,'second');
 assert.notEqual(w.document.querySelector('#assistantMemoryLibrary'),original);
 assert.equal(w.mounts,2);
});
test('settings search keeps platform administration out of member results',async t=>{
 const app=await loadApp();
 t.after(app.close);
 const {window:w,evaluate:run}=app;
 run("document.getElementById('platformNavGroup').hidden=true");
 const field=w.document.querySelector('#settingsSearch');
 field.value='插件';field.oninput();
 assert.equal(w.document.querySelector('#settingsNoMatches').hidden,false);
 field.value='定时';field.oninput();
 assert.equal(w.document.querySelector('#settingsNoMatches').hidden,true);
 field.dispatchEvent(new w.KeyboardEvent('keydown',{key:'Escape'}));
 assert.equal(field.value,'');
});
test('restoration refuses foreign and untouched requirement forms',async t=>{
 const app=await loadApp();
 t.after(app.close);
 for(const draft of [{userId:8888,input:'other account'},{projectId:'other-project',input:'wrong project'},{}]){
  app.window.sessionStorage.setItem('agentflow.requirementComposer',JSON.stringify({open:true,...draft}));
  assert.equal(app.evaluate('restoreRequirementComposer()'),false);
 }
});
test('first paint defers hidden panels and a fast route switch consumes the work only once',async t=>{
 const app=await loadApp();
 t.after(app.close);
 const {window:w,evaluate:run}=app;
 let deferred;
 w.requestIdleCallback=callback=>{deferred=callback;return 19};
 run("window.panelCount=0;renderManagementPanels=()=>window.panelCount++;renderAll({initialView:'workspace'})");
 assert.equal(w.panelCount,0);
 run("switchView('settings')");
 assert.equal(w.panelCount,1);
 deferred();
 assert.equal(w.panelCount,1);
});
