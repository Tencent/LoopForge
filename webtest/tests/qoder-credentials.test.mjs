import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;

async function settings(t, lang='') {
  const app = await loadApp({lang});
  t.after(app.close);
  app.router.get('/api/executor-models?builtin=1', {
    qoder: {default:'Auto', customModel:true, models:[], efforts:['low','medium','high','xhigh','max'].map(value=>({value,label:value}))},
  });
  app.evaluate(`
    state.currentUser={...state.data.users[0],id:1,isGuest:false,agentCliCredentials:{qoder:{apiKeyConfigured:true}}};
    state.data.users[0]=state.currentUser;
  `);
  await app.evaluate('renderPersonalSettings()');
  await settle();
  return app;
}

test('Qoder credential selects a site without Base URL or protocol fields', async t => {
  const app = await settings(t);
  const kind = app.evaluate(`credentialKind('agentCli.qoder')`);
  assert.equal(kind.short, 'Qoder CLI PAT');
  assert.equal(kind.placeholder, '请输入 Qoder 个人访问令牌（PAT）');
  assert.equal(kind.protocol, undefined);
  assert.deepEqual(Array.from(kind.extra.options, option => option.site), ['qoder.com', 'qoder.cn']);
  const row = app.document.querySelector('[data-credential-row="agentCli.qoder"]');
  assert.match(row.textContent, /Qoder CLI PAT/);
  assert.equal(row.querySelector('select[name="protocol"]'), null);
  assert.equal(row.querySelector('[name="baseUrl"]'), null);
  assert.ok(row.querySelector('.credential-logo img[src="/images/credentials/qoder.svg"]'));
  assert.equal(row.querySelector('img[src*="undefined"]'), null);
  app.evaluate(`state.currentUser.agentCliCredentials.qoder.apiKeyConfigured=false; openCredentialWizard('agentCli.qoder')`);
  await settle();
  assert.equal(app.document.querySelector('#credentialWizardSecret').placeholder, '请输入 Qoder 个人访问令牌（PAT）');
  const select = app.document.querySelector('#credentialWizard select[name="extra"]');
  select.value = 'cn';
  select.dispatchEvent(new app.window.Event('input', {bubbles:true}));
  assert.equal(app.document.querySelector('#credentialWizard [data-credential-key-link]').href, 'https://qoder.cn/account/integrations');
  assert.equal(app.evaluate(`credentialSavePayload(credentialKind('agentCli.qoder'), {secret:'test',extra:'cn'}).agentCliCredentials.qoder.environment`), 'cn');
});

test('Qoder credential errors open the matching personal setting', async t => {
  const app = await settings(t);
  assert.equal(app.evaluate(`credentialHint('Qoder CLI 拒绝了你的个人访问令牌（PAT）').field`), 'agentCli.qoder');
  assert.equal(app.evaluate(`credentialHint('请先在个人配置中配置 Qoder CLI PAT 后再使用 Qoder CLI 模型').field`), 'agentCli.qoder');
  assert.equal(app.evaluate(`credentialHint('请先在个人配置中配置 Qoder CLI 凭据后再使用 Qoder CLI 模型').field`), 'agentCli.qoder');
});

test('English Qoder credential and runner copy is translated', async t => {
  const app = await settings(t, 'en');
  for (const text of [
    'AI 对话的 Qoder CLI 模型与以 Qoder CLI 运行的 LOOP 节点',
    '连接 Qoder 官方服务，使用个人访问令牌（PAT）认证；不会复用 Desktop 登录状态。',
    '请输入 Qoder 个人访问令牌（PAT）',
    '请在个人配置中填写 Qoder CLI PAT',
    app.evaluate('runnerKeyDescription("qoder")'),
  ]) {
    assert.doesNotMatch(app.window.lfTranslate(text), HAN, text);
  }
});
