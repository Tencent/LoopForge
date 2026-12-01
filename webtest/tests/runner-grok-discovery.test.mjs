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
