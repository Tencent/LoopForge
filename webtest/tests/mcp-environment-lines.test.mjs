import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('importing and saving stdio environment values preserves multiline certificates', async t => {
  const app = await loadApp();
  t.after(app.close);
  const environment = { SSL_CERT_PEM: '-----BEGIN CERTIFICATE-----\nVEVTVA==\n-----END CERTIFICATE-----\n', SIMPLE: 'keep spaces ', NOTE: '\nKeep this first blank line\n' };
  app.router.post('/api/mcp-servers/custom', call => ({ ...call.body.server, scope: call.body.scope }));
  app.evaluate(`openCustomMCPModal();mcpApplyImportedServer(mcpNormalizeImportedServer(${JSON.stringify({ id: 'certificate-tool', command: 'python3', env: environment })}))`);
  const form = app.document.querySelector('#customMcpForm');
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(8);
  const call = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/mcp-servers/custom');
  assert.deepEqual(call.body.server.environment, environment);
});
