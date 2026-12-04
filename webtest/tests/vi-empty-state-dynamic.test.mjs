import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp, settle} from '../lib/load-app.mjs';

test('asset and MCP search empty states localize the retry hint in zh/en/vi without changing a user query', async (t) => {
  for (const tc of [
    {lang: 'zh', hint: '换个关键词试试。'},
    {lang: 'en', hint: 'Try another keyword.'},
    {lang: 'vi', hint: 'Hãy thử từ khóa khác.'},
  ]) {
    const app = await loadApp({lang: tc.lang});
    t.after(app.close);
    const query = '规则';
    app.evaluate("state.assetType='rules';state.ruleScope='project';state.assetQuery='规则';renderAssets();");
    await settle(3);
    const assetEmpty = app.document.querySelector('#assetList .asset-empty');
    assert.ok(assetEmpty, tc.lang + ': asset empty state rendered');
    assert.equal(assetEmpty.querySelector('p')?.textContent, tc.hint, tc.lang + ': asset retry hint');
    assert.ok(assetEmpty.querySelector('b')?.textContent.includes(query), tc.lang + ': original asset query is preserved');

    app.evaluate("state.mcpScope='personal';state.mcpQuery='unmatched-r113';state.data.mcpServers=[];state.currentUser={id:1,name:'Alice',isGuest:false};renderMCPManagement();");
    await settle(3);
    const mcpEmpty = app.document.querySelector('#mcpMarketGrid .mcp-market-empty');
    assert.ok(mcpEmpty, tc.lang + ': MCP empty state rendered');
    assert.equal(mcpEmpty.querySelector('p')?.textContent, tc.hint, tc.lang + ': MCP retry hint');
  }
});
