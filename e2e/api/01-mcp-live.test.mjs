// Read-only live MCP checks against the same authenticated E2E deployment.
import test from 'node:test';
import assert from 'node:assert/strict';
import { api, get, list } from '../lib/api.mjs';

const rpc = (method, params = {}, opts = {}) => api('POST', '/mcp', {
  jsonrpc: '2.0', id: 1, method, params,
}, opts);
async function result(method, params = {}) {
  const data = await rpc(method, params, { expect: 200 });
  assert.equal(data.jsonrpc, '2.0');
  assert.equal(data.id, 1);
  assert.equal(data.error, undefined);
  return data.result;
}

test('live MCP enforces authentication', async () => {
  await rpc('tools/list', {}, { auth: false, expect: 401 });
  await rpc('tools/list', {}, { auth: false, headers: { Authorization: 'Bearer afp_invalid' }, expect: 401 });
});

test('live MCP initialize, tools list and authenticated project read', async () => {
  const init = await result('initialize', { protocolVersion: '2025-06-18', clientInfo: { name: 'loopforge-live-test', version: '1' } });
  assert.equal(init.protocolVersion, '2025-06-18');
  const listed = await result('tools/list');
  const names = listed.tools.map(t => t.name);
  assert.ok(names.includes('projects_list'));
  assert.ok(!names.includes('runs_signals'));
  const call = await result('tools/call', { name: 'projects_list', arguments: {} });
  assert.equal(call.isError, false);
  assert.equal(call.structuredContent.status, 200);
  const ids = data => list(data).map(p => p.id).sort();
  const rest = ids(await get('/api/projects'));
  assert.ok(rest.length > 0);
  assert.deepEqual(ids(call.structuredContent.data), rest);
  console.log('Live MCP public tool count:', names.length);
});

test('live MCP resource discovery and unknown tool handling', async () => {
  const templates = await result('resources/templates/list');
  assert.ok(Array.isArray(templates.resourceTemplates));
  const data = await rpc('tools/call', { name: 'no_such_tool_for_e2e', arguments: {} }, { expect: 200 });
  assert.ok(data.error || data.result?.isError === true);
});
