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
 assert.match(html,/data-grok-login=/);
 assert.match(html,/data-grok-probe=/);
 assert.match(html,/data-grok-action="models"/);
 assert.match(html,/class="runner-grok-actions"/);
 assert.match(html,/chat văn bản/i);
 assert.doesNotMatch(html,/data-runner-cli=|data-runner-auth=/);
 const legacy=app.evaluate(`runnerRuntimeHTML({id:'r',status:'online'},{provider:'grok',status:'disabled',capabilities:['detected_only','grok_account_probe']},false)`);
 assert.doesNotMatch(legacy,/data-grok-action="models"/);
 assert.match(legacy,/data-grok-action="status"/);
 const shared=app.evaluate(`runnerRuntimeHTML({id:'r',status:'online'},{provider:'grok',status:'disabled',capabilities:['detected_only','grok_account_probe','grok_model_catalog']},true)`);
 assert.doesNotMatch(shared,/data-grok-login=|data-grok-probe=/);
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
