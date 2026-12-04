import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';

const source = readFileSync(new URL('../../web/app/revisions.js', import.meta.url), 'utf8');
const payload = {
  mcpServers: [{ id: '用户的分支<脚本>', name: '分类', command: 'safe-wrapper', args: ['--help'] }],
};
const returned = { imported: 2, servers: [{ id: 'mcp-from-用户-分支', name: '用户分类' }] };

function harness(lang, response = returned) {
  const calls = [];
  const notifications = [];
  const state = { data: { mcpServers: [] }, selectedAsset: 'legacy-opaque-id' };
  const context = vm.createContext({
    window: { lfLang: () => lang },
    state,
    api: async (path, options) => {
      calls.push({ path, method: options?.method, body: options?.body });
      if (response instanceof Error) throw response;
      return response;
    },
    renderAssets: () => {},
    toast: (...args) => notifications.push(args),
  });
  vm.runInContext(source, context, { filename: 'web/app/revisions.js' });
  return { context, calls, notifications, state };
}

for (const { lang, expected } of [
  { lang: 'vi', expected: 'Đã nhập 2 MCP' },
  { lang: 'en', expected: 'Imported 2 MCP servers' },
  { lang: 'zh', expected: '已导入 2 个 MCP' },
]) test(`MCP import success uses ${lang} platform toast and preserves opaque payload`, async () => {
  const { context, calls, notifications, state } = harness(lang);
  const target = { value: 'old', files: [{ text: async () => JSON.stringify(payload) }] };
  await context.importMcpJsonFile({ target });
  assert.equal(target.value, '', 'file picker clears after submission');
  assert.deepEqual(calls, [{ path: '/api/mcp-servers/import', method: 'POST', body: JSON.stringify(payload) }]);
  assert.equal(state.selectedAsset, returned.servers[0].id);
  assert.equal(state.data.mcpServers[0].name, '用户分类', 'opaque provider-supplied names remain raw');
  assert.equal(notifications[0][0], expected);
  assert.equal(notifications[0][1], 'info');
});

for (const lang of ['vi', 'en', 'zh']) test(`unknown MCP provider diagnostics remain untouched in ${lang}`, async () => {
  const diagnostic = 'provider 分支 <script>alert(1)</script>';
  const { context, notifications, state } = harness(lang, new Error(diagnostic));
  await context.importMcpJsonFile({ target: { value: '', files: [{ text: async () => JSON.stringify(payload) }] } });
  assert.equal(notifications[0][0], diagnostic, 'user/provider errors must never be translated');
  assert.equal(state.selectedAsset, 'legacy-opaque-id', 'failed import cannot alter selection');
  assert.deepEqual(state.data.mcpServers, []);
});

test('English revision-title fallback keeps raw user names even when generic translator would rewrite them', async () => {
  const dom = new JSDOM('<section><h1 id="revisionTitle"></h1><div id="revisionList"></div><div id="revisionDiff"></div><button id="revisionRestore"></button><div id="revisionModal"></div></section>');
  const { window } = dom;
  window.lfLang = () => 'en';
  window.lfTranslate = source => source.replaceAll('分支', 'Branch').replaceAll('分类', 'Category');
  // Simulate the legitimate short window before the global lfT helper has loaded.
  window.lfT = undefined;
  const state = { data: { agents: [] } };
  const context = vm.createContext({
    window, state, $: selector => window.document.querySelector(selector),
    api: async () => [], toast: () => {},
  });
  vm.runInContext(source, context, { filename: 'web/app/revisions.js' });
  try {
    for (const name of ['分支', '分类 <script>user-title</script>']) {
      await context.openRevisionHistory('agent', 'opaque-id', name);
      const title = window.document.querySelector('#revisionTitle');
      assert.equal(title.textContent, `Version history for ${name}`, 'user-defined role name is never passed through the broad translator');
      assert.equal(title.hasAttribute('data-i18n-skip'), true);
      assert.equal(title.querySelector('script'), null, 'user title renders as text, never markup');
      assert.equal(state.revisionEntity, 'opaque-id');
    }
  } finally { dom.window.close(); }
});
