import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';
test('detected Grok is visible without authentication or execution controls',async t=>{
 const app=await loadApp({lang:'vi'});
 t.after(app.close);
 const html=app.evaluate(`runnerRuntimeHTML({id:'r'},{provider:'grok',status:'disabled',version:'grok 2.0.6',capabilities:['detected_only']},false)`);
 assert.match(html,/Grok Build/);
 assert.match(html,/Chưa hỗ trợ thực thi/);
 assert.doesNotMatch(html,/data-runner-cli=|data-runner-runtime-menu=|data-runner-auth=/);
});

test('Grok account probe offers OAuth setup and tests only to machine owner',async t=>{
 const app=await loadApp({lang:'vi'});
 t.after(app.close);
 const html=app.evaluate(`runnerRuntimeHTML({id:'r',status:'online'},{provider:'grok',status:'disabled',version:'grok 2.0.6',capabilities:['detected_only','grok_account_probe','grok_model_catalog','grok_text']},false)`);
 assert.match(html,/OAuth/);
 assert.match(html,/runner-runtime-row/);
 assert.match(html,/runner-runtime-icon grok/);
 assert.match(html,/xai\.svg/);
 assert.match(html,/data-runner-runtime-menu="r\|grok"/);
 assert.match(html,/runner-grok-auth/);
 assert.match(html,/Chưa kiểm tra/);
 assert.match(html,/chat văn bản/i);
 assert.doesNotMatch(html,/runner-grok-actions/);
 assert.doesNotMatch(html,/data-runner-cli=|data-runner-auth=/);
 const legacy=app.evaluate(`runnerRuntimeHTML({id:'r',status:'online'},{provider:'grok',status:'disabled',capabilities:['detected_only','grok_account_probe']},false)`);
 assert.match(legacy,/data-runner-runtime-menu/);
 const shared=app.evaluate(`runnerRuntimeHTML({id:'r',status:'online'},{provider:'grok',status:'disabled',capabilities:['detected_only','grok_account_probe','grok_model_catalog']},true)`);
 assert.doesNotMatch(shared,/data-runner-runtime-menu=|data-grok-login=|data-grok-probe=/);
});

test('model discovery shows the Runner catalog without exposing account metadata or enabling execution',async t=>{
 const app=await loadApp({lang:'vi'});
 t.after(app.close);
 app.evaluate("state.runners=[{id:'r',runtimes:[{provider:'grok',capabilities:['grok_text']}]}]");
 app.router.post('/api/runners/runtimes/test',call=>{
  assert.deepEqual(call.body,{runnerId:'r',provider:'grok',action:'models'});
  return {authenticated:true,modelVerified:false,models:['grok-4.7','custom-model'],defaultModel:'grok-4.7',privateFixture:'not-returned'};
 });
 await app.evaluate("probeGrokAccount('r','models')");
 const message=app.document.querySelector('#confirmMessage').textContent;
 assert.match(message,/grok-4\.7 \(Mặc định\)/);
 assert.match(message,/custom-model/);
 assert.match(message,/Model dùng được trong Chat; chỉ chat văn bản trên Runner cá nhân/);
 assert.doesNotMatch(message,/privateFixture|not-returned/);
 app.document.querySelector('#confirmOkBtn').click();
});

test('Grok menu reuses standard actions and respects capabilities, ownership and busy state', async t=>{
 const app=await loadApp({lang:'vi'});
 t.after(app.close);
 app.evaluate(`state.runners=[{id:'r',status:'online',runtimes:[{provider:'grok',status:'disabled',capabilities:['detected_only','grok_account_probe','grok_model_catalog','grok_acp_workspace']}]}]`);
 const menu=()=> {
  app.evaluate(`closeRunnerRuntimeMenu(); document.querySelector('#runnersList').innerHTML=runnerRuntimeHTML(state.runners[0],state.runners[0].runtimes[0],false); showRunnerRuntimeMenu(document.querySelector('[data-runner-runtime-menu]'))`);
  return [...app.document.querySelectorAll('.runner-runtime-menu button')];
 };
 const buttons=menu();
 assert.deepEqual(buttons.map(b=>b.textContent.trim()),['Đăng nhập OAuth','Kiểm tra tài khoản','Tải danh sách mô hình','Kiểm thử LLM']);
 assert.ok(buttons.every(b=>!b.disabled));
 app.evaluate("runnerRuntimeTests.add('r|grok')");
 assert.ok(menu().every(b=>b.disabled));
 app.evaluate("runnerRuntimeTests.clear(); state.runners[0].status='offline'");
 assert.deepEqual(menu().map(b=>b.disabled),[false,true,true,true]);
 app.evaluate("state.runners[0].status='online'; state.runners[0].runtimes[0].capabilities=['detected_only','grok_account_probe']");
 assert.equal(menu().length,3);
});

test('Grok OAuth status reflects real probe results; errors do not claim authentication', async t=>{
 const app=await loadApp({lang:'vi'});
 t.after(app.close);
 app.evaluate(`state.runners=[{id:'r',status:'online',runtimes:[{provider:'grok',status:'disabled',capabilities:['detected_only','grok_account_probe']}]}]`);
 const html=()=>app.evaluate('runnerRuntimeHTML(state.runners[0],state.runners[0].runtimes[0],false)');
 assert.match(html(),/Chưa kiểm tra/);
 app.router.post('/api/runners/runtimes/test',{authenticated:true});
 await app.evaluate("probeGrokAccount('r','status')");
 assert.match(html(),/Đã xác minh/);
 app.router.post('/api/runners/runtimes/test',{authenticated:false});
 await app.evaluate("probeGrokAccount('r','status')");
 assert.match(html(),/Chưa đăng nhập/);
 app.router.post('/api/runners/runtimes/test',{status:500,body:{error:'network error'}});
 await app.evaluate("probeGrokAccount('r','status')");
 assert.match(html(),/Chưa kiểm tra/);
});
