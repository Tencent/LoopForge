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
 const html=app.evaluate(`runnerRuntimeHTML({id:'r',status:'online'},{provider:'grok',status:'disabled',version:'grok 2.0.6',capabilities:['detected_only','grok_account_probe']},false)`);
 assert.match(html,/OAuth/);
 assert.match(html,/data-grok-login=/);
 assert.match(html,/data-grok-probe=/);
 assert.doesNotMatch(html,/data-runner-cli=|data-runner-auth=/);
 const shared=app.evaluate(`runnerRuntimeHTML({id:'r',status:'online'},{provider:'grok',status:'disabled',capabilities:['detected_only','grok_account_probe']},true)`);
 assert.doesNotMatch(shared,/data-grok-login=|data-grok-probe=/);
});
