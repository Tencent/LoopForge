import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp,settle} from '../lib/load-app.mjs';
test('importing and saving stdio MCP retains each argument exactly',async t=>{
 const app=await loadApp();t.after(app.close);
 const args=['-c','import sys\nprint("ready", flush=True)','  keep spaces  ',''];
 const config={mcpServers:{report:{command:'python3',args}}};
 app.router.post('/api/mcp-servers/custom',call=>({...call.body.server,scope:'project',projectId:'project-1'}));
 await app.evaluate(`openCustomMCPModal();importMCPJSONText(${JSON.stringify(JSON.stringify(config))})`);
 await app.evaluate("saveCustomMCP({preventDefault(){},currentTarget:document.querySelector('#customMcpForm')})");
 const saved=app.router.calls.find(c=>c.path==='/api/mcp-servers/custom'&&c.method==='POST');
 assert.ok(saved);assert.deepEqual(saved.body.server.args,args);
});
