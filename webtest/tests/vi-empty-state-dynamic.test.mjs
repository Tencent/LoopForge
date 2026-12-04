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

    const sharedTitles = {
      zh: ['其他项目还没有共享规则', '其他项目还没有共享技能'],
      en: ['No rules shared by other projects yet', 'No skills shared by other projects yet'],
      vi: ['Chưa có quy tắc nào được dự án khác chia sẻ', 'Chưa có kỹ năng nào được dự án khác chia sẻ'],
    };
    const sharedHint = {
      zh: '请在资产所属项目中共享，或共享一个引用它的角色。',
      en: 'Share this asset from its owning project, or share a role that references it.',
      vi: 'Hãy chia sẻ tài sản từ dự án sở hữu hoặc chia sẻ một vai trò đang tham chiếu tài sản đó.',
    };
    for (const [index, kind] of ['rules', 'skills'].entries()) {
      app.evaluate("state.assetType='" + kind + "';state.assetQuery='';state.data.rules=[];state.data.skills=[];state." + (kind === 'rules' ? 'ruleScope' : 'skillScope') + "='shared';renderAssets();");
      await settle(3);
      const shared = app.document.querySelector('#assetList .asset-empty');
      assert.ok(shared, tc.lang + ': shared ' + kind + ' empty state rendered');
      assert.equal(shared.querySelector('b')?.textContent, sharedTitles[tc.lang][index], tc.lang + ': shared ' + kind + ' heading');
      assert.equal(shared.querySelector('p')?.textContent, sharedHint[tc.lang], tc.lang + ': shared ' + kind + ' guidance');
    }
  }
});
