// Run in a fresh, isolated browser container via docker exec -i <name> node --input-type=module
import assert from 'node:assert/strict';
import { once } from 'node:events';
import { existsSync } from 'node:fs';
import { setTimeout as delay } from 'node:timers/promises';

const headers = { Accept: 'application/json, text/event-stream', 'Content-Type': 'application/json' };
let id = 0;
async function call(method, params = {}) {
  const res = await fetch('http://127.0.0.1:8931/mcp', {
    method: 'POST', headers, signal: AbortSignal.timeout(30000),
    body: JSON.stringify({ jsonrpc: '2.0', id: method.startsWith('notifications/') ? undefined : ++id, method, params }),
  });
  if (res.headers.has('mcp-session-id')) headers['mcp-session-id'] = res.headers.get('mcp-session-id');
  const text = await res.text();
  assert.ok(res.ok, text);
  if (!text) return;
  const data = text.split('\n').find(line => line.startsWith('data: '));
  const reply = JSON.parse(data ? data.slice(6) : text);
  assert.ok(!reply.error && !reply.result?.isError, text);
  return reply.result;
}

await call('initialize', { protocolVersion: '2025-03-26', capabilities: {}, clientInfo: { name: 'smoke', version: '1' } });
await call('notifications/initialized');
const tools = await call('tools/list');
assert.ok(tools.tools.some(tool => tool.name === 'browser_navigate'));
assert.equal(existsSync('/tmp/agentflow-browser/DevToolsActivePort'), false);
await call('tools/call', { name: 'browser_navigate', arguments: { url: 'about:blank' } });

async function discover() {
  const res = await fetch('http://127.0.0.1:9222/json/version', { signal: AbortSignal.timeout(20000) });
  assert.equal(res.status, 200);
  return (await res.json()).webSocketDebuggerUrl;
}
const first = await discover();
const ws = new WebSocket(first);
await once(ws, 'open', { signal: AbortSignal.timeout(5000) });
ws.send(JSON.stringify({ id: 1, method: 'Browser.close' }));
await once(ws, 'close', { signal: AbortSignal.timeout(5000) });
await delay(1000);
const endpoints = await Promise.all(Array.from({ length: 8 }, discover));
assert.equal(new Set(endpoints).size, 1);
assert.notEqual(first, endpoints[0]);
console.log('Browser discovery, navigation and concurrent restart passed');
