import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';
test('opening an MCP for an unrelated edit retains an explicit zero timeout',async t=>{
 const app=await loadApp();t.after(app.close);
 for(const transport of ['stdio','http']){
  app.evaluate(`openCustomMCPModal({id:'report',scope:'project',projectId:'project-1',name:'Report',transport:${JSON.stringify(transport)},timeoutSec:0,url:'https://example.com/mcp',command:'python3',args:[]})`);
  const form=app.document.querySelector('#customMcpForm');
  assert.equal(form.elements[transport==='http'?'timeoutSecHttp':'timeoutSecStdio'].value,'0');
 }
});
