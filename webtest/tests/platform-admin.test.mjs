import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('platform admin panel loads metrics, searches, filters, grants, revokes, and navigates', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
  const initial = [
    { userId: 1, loginName: 'example-maintainer', chineseName: '', source: 'builtin', revocable: false },
    { userId: 2, loginName: 'reviewer', chineseName: '审阅者', source: 'granted', revocable: true },
  ];
  app.router.get('/api/platform/admins', initial);
  app.router.put('/api/platform/admins', (call) => call.body.role === 'admin'
    ? [...initial, { loginName: call.body.loginName, source: 'granted', revocable: true }]
    : initial.filter((row) => row.loginName !== call.body.loginName));
  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(8);
  const host = app.document.querySelector('#platformView');
  assert.match(host.textContent, /示例用户|审阅者|2 位管理员/);
  const search = host.querySelector('#platformAdminSearch');
  search.value = '不存在';
  search.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.match(host.textContent, /未找到/);
  search.value = '';
  search.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  host.querySelector('[data-source-filter="builtin"]')?.click();
  host.querySelector('[data-source-filter="granted"]')?.click();
  host.querySelector('[data-source-filter="all"]')?.click();

  const form = host.querySelector('#platformAdminForm');
  form.elements.loginName.value = 'newadmin';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(6);
  assert.match(host.textContent, /newadmin/);

  host.querySelector('[data-revoke-admin="reviewer"]')?.click();
  await settle();
  app.document.querySelector('#confirmOkBtn').click();
  await settle(6);
  assert.ok(app.router.calls.filter((call) => call.path === '/api/platform/admins' && call.method === 'PUT').length >= 2);
  host.querySelector('[data-platform-nav="agents"]')?.click();
  assert.equal(app.evaluate(`state.currentView`), 'agents');
});

test('platform admin tabs separate all five settings sections and support keyboard navigation', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
  app.router.get('/api/platform/admins', [{ userId: 1, loginName: 'owner', chineseName: '', source: 'granted', revocable: true }]);
  app.router.get('/api/platform/accounts', { signupEnabled: true, accounts: [1, 2, 3].map((id) => ({ userId: id, loginName: `user${id}`, admin: id === 1, password: true, codeBuddyApiKeyConfigured: false })) });
  app.router.get('/api/platform/model-keys', { keys: [
    { provider: 'codebuddy', configured: true, internetEnvironment: '', models: ['glm-5.1'] },
    { provider: 'codex', configured: false, baseUrl: '', models: [] },
    { provider: 'claude-code', configured: false, baseUrl: '', models: [] },
  ] });
  app.router.get(/^\/api\/platform\/model-keys\/codebuddy(\?|$)/, { provider: 'codebuddy', configured: true, internetEnvironment: '', models: ['glm-5.1'], updatedBy: 'owner', catalog: [{ id: 'glm-5.1', name: 'GLM-5.1' }, { id: 'kimi-k2.6', name: 'Kimi-K2.6' }] });
  app.router.get('/api/platform/model-keys/codex', { provider: 'codex', configured: false, baseUrl: '', models: [], catalog: [{ id: 'gpt-6.1-terra', name: 'GPT-6.1-Terra' }] });
  app.router.get('/api/platform/model-keys/claude-code', { provider: 'claude-code', configured: false, baseUrl: '', models: [], catalog: [{ id: 'claude-opus-5', name: 'Claude Opus 5' }] });
  app.router.get('/api/platform/public-url', { source: 'env', value: 'https://loopforge.example.com', envValue: 'https://loopforge.example.com' });
  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(8);
  const host = app.document.querySelector('#platformAdminPanel');
  const panel = (id) => host.querySelector(`[data-platform-panel="${id}"]`);
  const tab = (id) => host.querySelector(`[data-platform-tab="${id}"]`);
  const shown = () => [...host.querySelectorAll('[data-platform-panel]:not([hidden])')].map(el => el.dataset.platformPanel);
  const arrow = (key) => host.querySelector('#platformTabs').dispatchEvent(new app.window.KeyboardEvent('keydown', { key, bubbles: true }));

  assert.deepEqual(shown(), ['accounts'], 'accounts open first');
  assert.equal(tab('accounts').getAttribute('aria-selected'), 'true');
  assert.equal(tab('accounts').querySelector('[data-platform-tab-count]').textContent, '3');
  assert.equal(tab('admins').querySelector('[data-platform-tab-count]').textContent, '1');
  assert.match(tab('sharedKey').querySelector('[data-platform-tab-state]').className, /is-on/);
  assert.ok(host.querySelector('[data-shared-key-badge]').classList.contains('is-on'));
  assert.match(host.querySelector('[data-shared-models-count]').textContent, /已选 1 个/);

  tab('sharedKey').click();
  assert.deepEqual(shown(), ['sharedKey']);
  assert.equal(tab('accounts').getAttribute('aria-selected'), 'false');
  arrow('ArrowRight');
  assert.deepEqual(shown(), ['gitHostTrust']);
  assert.ok(panel('gitHostTrust').querySelector('#platformSSHHostTrustCard'));
  arrow('ArrowRight');
  assert.deepEqual(shown(), ['publicUrl']);
  assert.match(panel('publicUrl').textContent, /https:\/\/loopforge\.example\.com/);
  assert.equal(tab('publicUrl').getAttribute('aria-selected'), 'true');
  assert.equal(app.document.activeElement, tab('publicUrl'));
  arrow('ArrowRight');
  assert.deepEqual(shown(), ['accounts'], 'arrow keys wrap around');
  arrow('ArrowLeft');
  assert.deepEqual(shown(), ['publicUrl'], 'arrow keys wrap back to the final tab');
  arrow('ArrowRight');
  arrow('ArrowRight');
  assert.deepEqual(shown(), ['admins']);
  assert.ok(panel('admins').querySelector('.platform-metric-grid'), 'admin metrics live in the admins tab');

  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(6);
  assert.deepEqual(shown(), ['admins'], 'the open tab survives a re-render');
});

test('clearing the public address requires confirmation and reports the resulting source', async (t) => {
  for (const env of ['', 'https://deployment.example.com']) {
    await t.test(env ? 'with an environment address' : 'without an environment address', async (t) => {
      const app = await loadApp();
      t.after(app.close);
      app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
      const endpoint = '/api/platform/public-url';
      const stored = 'https://loopforge.example.com';
      app.router.get(endpoint, { source: 'settings', value: stored, stored, envValue: env });
      app.router.delete(endpoint, { source: env ? 'env' : 'none', value: env, stored: '', envValue: env, updatedBy: 'owner' });
      app.evaluate(`renderPlatformAdminPanel()`);
      app.document.querySelector('[data-platform-tab="publicUrl"]').click();
      await settle(6);
      const card = app.document.querySelector('#platformPublicURLCard');
      const clear = card.querySelector('[data-public-url-clear]');
      const deletes = () => app.router.calls.filter(call => call.path === endpoint && call.method === 'DELETE');
      assert.equal(clear.hidden, false);

      clear.focus();
      clear.click();
      await settle();
      app.document.querySelector('#confirmCancelBtn').click();
      await settle();
      assert.equal(deletes().length, 0);
      assert.equal(card.querySelector('input').value, stored);
      assert.equal(app.document.activeElement, clear);

      clear.click();
      await settle();
      app.document.querySelector('#confirmOkBtn').click();
      await settle();
      assert.equal(deletes().length, 1);
      assert.equal(clear.hidden, true);
      assert.equal(card.querySelector('input').value, '');
      assert.match(card.querySelector('[data-public-url-current]').textContent, env ? /deployment\.example\.com/ : /未配置/);
      assert.match(app.document.querySelector('#toastContainer').textContent, env ? /改回使用环境变量/ : /外部访问地址未配置/);
    });
  }
});

test('platform admins can read a host key and save it only after confirming its fingerprint', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
  const endpoint = '/api/platform/git-ssh-hosts';
  const candidate = {
    host: 'git.example.org:2222',
    publicKeys: 'ssh-ed25519 example-key',
    fingerprints: ['SHA256:example-fingerprint'],
  };
  const broken = { host: 'broken.example.org:22', invalid: true, fingerprints: [], publicKeys: '', revision: '' };
  const invalidHost = {
    ...broken,
    host: 'bad/endpoint\r',
    invalidHost: true,
    revision: '~' + Buffer.from('旧登记修订号').toString('base64url'),
  };
  const brokenEndpoint = `${endpoint}?host=${encodeURIComponent(broken.host)}`;
  const invalidEndpoint = `${endpoint}?host=${encodeURIComponent(invalidHost.host)}`;
  app.router.get(endpoint, [broken, invalidHost]);
  app.router.get('/api/runners?mine=1', [
    { id: 'office', name: 'Office Runner', status: 'online' },
    { id: 'offline', name: 'Offline Runner', status: 'offline' },
  ]);
  app.router.post(`${endpoint}/preview`, candidate);
  app.router.post(endpoint, { ...candidate, revision: 'saved' }, 201);
  app.router.delete(brokenEndpoint, null, 204);
  app.router.delete(invalidEndpoint, null, 204);
  app.evaluate(`renderPlatformAdminPanel()`);
  const card = app.document.querySelector('#platformSSHHostTrustCard');
  app.document.querySelector('[data-platform-tab="gitHostTrust"]').click();
  await settle(8);

  const row = host => [...card.querySelectorAll('.platform-admin-row')].find(item => item.textContent.includes(host));
  assert.match(row(broken.host).querySelector('[data-ssh-host-edit]').textContent, /修复公钥/);
  assert.match(card.textContent, /公钥格式无效/);
  assert.match(card.textContent, /主机格式无效/);
  assert.ok(!row('bad/endpoint').querySelector('[data-ssh-host-edit]'));
  const form = card.querySelector('form');
  card.querySelector('[data-ssh-host-add]').click();
  await settle();
  assert.deepEqual([...form.elements.runnerId.options].map((option) => option.value), ['', 'office']);
  form.elements.host.value = 'GIT.EXAMPLE.ORG:2222';
  form.elements.runnerId.value = 'office';
  assert.equal(form.elements.publicKeys.value, '');

  const read = form.querySelector('[data-ssh-host-probe]');
  read.click();
  await settle();
  const preview = app.router.calls.find((call) => call.path === `${endpoint}/preview`);
  assert.deepEqual(preview.body, { host: 'GIT.EXAMPLE.ORG:2222', probe: { runnerId: 'office' } });
  assert.match(app.document.querySelector('#confirmMessage').textContent, /SHA256:example-fingerprint/);
  app.document.querySelector('#confirmCancelBtn').click();
  await settle();
  assert.equal(app.router.calls.filter((call) => call.path === endpoint && call.method === 'POST').length, 0);

  read.click();
  await settle();
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  assert.deepEqual(app.router.calls.find((call) => call.path === endpoint && call.method === 'POST').body, {
    host: candidate.host,
    publicKeys: candidate.publicKeys,
  });
  assert.match(card.textContent, /SHA256:example-fingerprint/);

  row(broken.host).querySelector('[data-ssh-host-remove]').click();
  await settle();
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  assert.equal(app.router.calls.find((call) => call.path + call.search === brokenEndpoint && call.method === 'DELETE').options.headers['If-Match'], '""');
  assert.ok(!row(broken.host));

  row('bad/endpoint').querySelector('[data-ssh-host-remove]').click();
  await settle();
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  const invalidDelete = app.router.calls.find((call) => call.method === 'DELETE' && call.url.searchParams.get('host') === invalidHost.host);
  assert.equal(invalidDelete.options.headers['If-Match'], JSON.stringify(invalidHost.revision));
  assert.ok(!row('bad/endpoint'));
});

test('platform admins create accounts and reset passwords from the page', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
  const accounts = [
    { userId: 1, loginName: 'owner', admin: true, password: true, codeBuddyApiKeyConfigured: true },
    { userId: 2, loginName: 'octocat', admin: false, password: false, codeBuddyApiKeyConfigured: false },
  ];
  app.router.get('/api/platform/admins', []);
  app.router.get('/api/platform/accounts', { accounts, signupEnabled: false });
  app.router.post('/api/platform/accounts', (call) => ({ status: 201, body: { userId: 3, loginName: call.body.loginName, admin: call.body.admin, password: true, codeBuddyApiKeyConfigured: false } }));
  app.router.put('/api/platform/accounts/3/password', { userId: 3, loginName: 'alice', password: true });
  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(8);
  const card = app.document.querySelector('#platformAccountsCard');
  assert.match(card.textContent, /自助注册已关闭/);
  assert.match(card.textContent, /共 2 个账号/);
  assert.ok(card.querySelector('[data-reset-account="1"]'), 'password accounts can be reset');
  assert.ok(!card.querySelector('[data-reset-account="2"]'), 'GitHub accounts have no platform password');
  assert.match(card.querySelector('[data-account-row="2"]').textContent, /无平台密码/);

  const form = card.querySelector('#platformAccountForm');
  form.elements.loginName.value = 'x';
  form.elements.password.value = 'secret-123';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  assert.equal(app.router.calls.filter((call) => call.method === 'POST').length, 0, 'an invalid login is rejected before sending');

  form.elements.loginName.value = 'alice';
  card.querySelector('[data-account-generate]').click();
  const generated = form.elements.password.value;
  assert.match(generated, /^[A-Za-z0-9]{14}$/);
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(6);
  const created = app.router.calls.find((call) => call.method === 'POST' && call.path === '/api/platform/accounts');
  assert.deepEqual(created.body, { loginName: 'alice', password: generated, admin: false });
  assert.match(card.textContent, /共 3 个账号/);
  const note = card.querySelector('[data-account-created]');
  assert.equal(note.hidden, false);
  assert.match(note.textContent, /已创建账号 alice/);
  assert.equal(note.querySelector('code').textContent, generated);
  assert.equal(form.elements.loginName.value, '', 'the form clears after creating');

  card.querySelector('[data-reset-account="3"]').click();
  const reset = card.querySelector('[data-reset-form="3"]');
  reset.elements.password.value = 'second-pass';
  reset.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(6);
  const resetCall = app.router.calls.find((call) => call.path === '/api/platform/accounts/3/password');
  assert.deepEqual(resetCall.body, { password: 'second-pass' });
  assert.match(note.textContent, /已重置账号 alice/);
  assert.ok(!card.querySelector('[data-reset-form]'), 'the inline reset closes');

  const search = card.querySelector('[data-account-search]');
  search.value = 'octo';
  search.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(card.querySelectorAll('[data-account-row]').length, 1);
});

// Issue #11: 停用 a departed member after a danger confirm, show the status,
// and 启用 again; an administrator has no 停用 on their own row.
test('platform admins disable and enable accounts from the member list', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],id:1,loginName:'owner',isGuest:false,isPlatformAdmin:true}`);
  let accounts = [
    { userId: 1, loginName: 'owner', admin: true, password: true },
    { userId: 2, loginName: 'leaver', admin: false, password: true },
  ];
  app.router.get('/api/platform/admins', []);
  app.router.get('/api/platform/accounts', () => ({ accounts, signupEnabled: false }));
  app.router.put('/api/platform/accounts/2/disabled', (call) => {
    accounts = accounts.map((a) => (a.userId === 2 ? { ...a, disabled: call.body.disabled, disabledBy: call.body.disabled ? 'owner' : '', disabledAt: call.body.disabled ? '2026-11-30T08:00:00Z' : undefined } : a));
    return accounts[1];
  });
  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(8);
  const card = app.document.querySelector('#platformAccountsCard');
  const row = (id) => card.querySelector(`[data-account-row="${id}"]`);
  assert.match(card.textContent, /离职后可以停用账号/);
  assert.ok(!row(1).querySelector('[data-disable-account]'), 'no 停用 on your own account');
  const disable = row(2).querySelector('[data-disable-account="2"]');
  assert.equal(disable.textContent, '停用');

  // Cancelling the confirm changes nothing.
  disable.click();
  await settle(2);
  const modal = app.document.querySelector('#confirmModal');
  assert.match(modal.textContent, /停用账号 leaver/);
  assert.match(modal.textContent, /API Token 同时失效/);
  assert.match(modal.textContent, /都会保留/);
  app.document.querySelector('#confirmCancelBtn').click();
  await settle(2);
  assert.equal(app.router.calls.filter((c) => c.path === '/api/platform/accounts/2/disabled').length, 0);

  row(2).querySelector('[data-disable-account="2"]').click();
  await settle(2);
  app.document.querySelector('#confirmOkBtn').click();
  await settle(6);
  const call = app.router.calls.find((c) => c.path === '/api/platform/accounts/2/disabled');
  assert.deepEqual(call.body, { disabled: true });
  assert.ok(row(2).classList.contains('is-disabled'));
  assert.match(row(2).textContent, /已停用/);
  assert.match(row(2).querySelector('.source-disabled').title, /owner/);
  assert.ok(!row(2).querySelector('[data-reset-account]'), 'a disabled account has no 重置密码');

  row(2).querySelector('[data-enable-account="2"]').click();
  await settle(6);
  assert.deepEqual(app.router.calls.filter((c) => c.path === '/api/platform/accounts/2/disabled').at(-1).body, { disabled: false });
  assert.ok(!row(2).classList.contains('is-disabled'));
  assert.ok(row(2).querySelector('[data-disable-account="2"]'));
  assert.ok(row(2).querySelector('[data-reset-account="2"]'));
});

test('platform admins share model keys per CLI, limited to the models they pick', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
  const catalogs = {
    '': [{ id: 'default', name: 'CLI 默认模型' }, { id: 'glm-5.1', name: 'GLM-5.1', credits: '0.2x' }, { id: 'kimi-k2.6', name: 'Kimi-K2.6' }],
    internal: [{ id: 'default', name: 'CLI 默认模型' }, { id: 'deepseek-v4.1-flash', name: 'Deepseek-V4.1-Flash' }, { id: 'glm-5.1', name: 'GLM-5.1' }],
  };
  const saved = {
    codebuddy: { provider: 'codebuddy', configured: false, internetEnvironment: '', models: [], legacySponsor: 'sponsor', legacySponsorModel: 'deepseek-v4.1-flash' },
    codex: { provider: 'codex', configured: false, baseUrl: '', models: [] },
    'claude-code': { provider: 'claude-code', configured: false, baseUrl: '', models: [] },
  };
  app.router.get('/api/platform/admins', []);
  app.router.get('/api/platform/accounts', { accounts: [], signupEnabled: true });
  app.router.get('/api/platform/model-keys', () => ({ keys: Object.values(saved) }));
  app.router.get(/^\/api\/platform\/model-keys\/codebuddy(\?|$)/, (call) => {
    const env = call.url.searchParams.has('environment') ? call.url.searchParams.get('environment') : saved.codebuddy.internetEnvironment;
    return { ...saved.codebuddy, catalog: catalogs[env] || [] };
  });
  app.router.get('/api/platform/model-keys/codex', () => ({ ...saved.codex, catalog: [{ id: 'gpt-6.1-terra', name: 'GPT-6.1-Terra' }] }));
  app.router.get('/api/platform/model-keys/claude-code', () => ({ ...saved['claude-code'], catalog: [{ id: 'claude-opus-5', name: 'Claude Opus 5' }] }));
  app.router.put('/api/platform/model-keys/codebuddy', (call) => {
    saved.codebuddy = { ...saved.codebuddy, configured: true, internetEnvironment: call.body.internetEnvironment, models: call.body.models, updatedBy: 'owner' };
    return saved.codebuddy;
  });
  app.router.put('/api/platform/model-keys/codex', (call) => {
    saved.codex = { ...saved.codex, configured: true, baseUrl: call.body.baseUrl, models: call.body.models, updatedBy: 'owner' };
    return saved.codex;
  });
  app.router.delete('/api/platform/model-keys/codebuddy', () => {
    saved.codebuddy = { ...saved.codebuddy, configured: false, models: [] };
    return saved.codebuddy;
  });
  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(8);
  const card = app.document.querySelector('#platformSharedKeyCard');
  const form = card.querySelector('#platformSharedKeyForm');
  assert.match(card.querySelector('[data-shared-key-badge]').textContent, /使用旧配置/);
  assert.match(card.querySelector('[data-shared-key-meta]').textContent, /AGENTFLOW_ASSISTANT_SPONSOR_LOGIN.*sponsor/);
  assert.ok(!card.querySelector('[data-shared-models] input[value="default"]'), 'the CLI default is not offered');
  assert.ok(card.querySelector('[data-shared-models] input[value="deepseek-v4.1-flash"]').checked, 'the legacy sponsor model starts selected');
  assert.ok(card.querySelector('[data-shared-key-clear]').hidden);
  assert.equal(card.querySelector('[data-shared-baseurl-field]').hidden, true, 'CodeBuddy uses a network environment');

  form.elements.internetEnvironment.value = 'internal';
  form.elements.internetEnvironment.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(6);
  assert.equal(card.querySelector('[data-shared-key-link]').getAttribute('href'), 'https://copilot.tencent.com/profile/');
  const codeBuddyBox = (id) => card.querySelector(`[data-shared-models] input[value="${id}"]`);
  codeBuddyBox('glm-5.1').checked = true;
  codeBuddyBox('glm-5.1').dispatchEvent(new app.window.Event('change', { bubbles: true }));
  form.elements.extraModels.value = 'custom-model';
  form.elements.extraModels.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.deepEqual([...form.elements.defaultModel.options].map((o) => o.value), ['deepseek-v4.1-flash', 'glm-5.1', 'custom-model']);
  form.elements.defaultModel.value = 'glm-5.1';

  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  assert.equal(app.router.calls.filter((call) => call.method === 'PUT').length, 0, 'a first save needs the key');

  form.elements.apiKey.value = 'sk-third-party';
  form.elements.apiKey.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(card.querySelector('[data-shared-key-warning]').hidden, false);
  form.elements.apiKey.value = 'ck_shared';
  form.elements.apiKey.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(card.querySelector('[data-shared-key-warning]').hidden, true);
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(6);
  const put = app.router.calls.find((call) => call.method === 'PUT' && call.path === '/api/platform/model-keys/codebuddy');
  assert.deepEqual(put.body, { apiKey: 'ck_shared', models: ['glm-5.1', 'deepseek-v4.1-flash', 'custom-model'], internetEnvironment: 'internal' });
  assert.equal(form.elements.apiKey.value, '', 'the key is not kept in the page');
  assert.equal(form.elements.apiKey.placeholder, '已配置，留空保持不变');
  assert.match(card.querySelector('[data-shared-key-badge]').textContent, /已启用/);
  assert.match(card.querySelector('[data-shared-key-meta]').textContent, /国内站，3 个模型，默认 glm-5.1/);
  assert.deepEqual(app.evaluate(`state.data.sponsoredModels`), ['glm-5.1', 'deepseek-v4.1-flash', 'custom-model']);
  assert.equal(app.evaluate(`sharedModelSummary()`), 'glm-5.1、Deepseek-V4.1-Flash、custom-model');
  assert.ok(card.querySelector('[data-shared-provider="codebuddy"] [data-shared-provider-state]').classList.contains('is-on'));

  // Codex and Claude Code take a Base URL instead of a network environment.
  card.querySelector('[data-shared-provider="codex"]').click();
  await settle(6);
  assert.ok(card.querySelector('[data-shared-provider="codex"]').classList.contains('active'));
  assert.equal(card.querySelector('[data-shared-env-field]').hidden, true);
  assert.equal(card.querySelector('[data-shared-baseurl-field]').hidden, false);
  assert.equal(card.querySelector('[data-shared-probe]').hidden, false, 'a gateway can be probed for models');
  assert.ok(card.querySelector('[data-shared-models] input[value="gpt-6.1-terra"]'), 'the built-in Codex catalog is offered');
  form.elements.baseUrl.value = 'https://gateway.example.com/v1';
  const codexBox = card.querySelector('[data-shared-models] input[value="gpt-6.1-terra"]');
  codexBox.checked = true;
  codexBox.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  form.elements.apiKey.value = 'sk-gateway';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(6);
  const codexPut = app.router.calls.find((call) => call.method === 'PUT' && call.path === '/api/platform/model-keys/codex');
  assert.deepEqual(codexPut.body, { apiKey: 'sk-gateway', models: ['gpt-6.1-terra'], baseUrl: 'https://gateway.example.com/v1' });
  assert.match(card.querySelector('[data-shared-key-meta]').textContent, /https:\/\/gateway\.example\.com\/v1，1 个模型，默认 gpt-6\.1-terra/);

  card.querySelector('[data-shared-provider="codebuddy"]').click();
  await settle(6);
  const clear = card.querySelector('[data-shared-key-clear]');
  assert.equal(clear.hidden, false);
  clear.click();
  await settle();
  app.document.querySelector('#confirmOkBtn').click();
  await settle(6);
  assert.ok(app.router.calls.some((call) => call.method === 'DELETE' && call.path === '/api/platform/model-keys/codebuddy'));
  assert.match(card.querySelector('[data-shared-key-badge]').textContent, /使用旧配置/);
  assert.equal(app.evaluate(`state.data.sponsoredModel`), 'deepseek-v4.1-flash');
});

// A slow reply for the tab the admin already left must not fill the form of
// the tab now shown; saving would otherwise write another CLI's models and an
// empty Base URL under it.
test('shared model key tabs keep the API Key and Base URL hints in the page language', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
  const keys = {
    codebuddy: { provider: 'codebuddy', configured: false, internetEnvironment: '', models: [] },
    codex: { provider: 'codex', configured: false, baseUrl: '', models: [] },
    'claude-code': { provider: 'claude-code', configured: false, baseUrl: '', models: [] },
  };
  app.router.get('/api/platform/admins', []);
  app.router.get('/api/platform/accounts', { accounts: [], signupEnabled: true });
  app.router.get('/api/platform/model-keys', () => ({ keys: Object.values(keys) }));
  for (const provider of Object.keys(keys)) {
    app.router.get(`/api/platform/model-keys/${provider}`, () => ({ ...keys[provider], catalog: [] }));
  }
  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(8);
  const card = app.document.querySelector('#platformSharedKeyCard');
  const form = card.querySelector('#platformSharedKeyForm');
  assert.doesNotMatch(form.elements.apiKey.placeholder, /[\u3400-\u9fff]/, `api key placeholder stays English: ${form.elements.apiKey.placeholder}`);
  card.querySelector('[data-shared-provider="codex"]').click();
  await settle(6);
  assert.equal(form.elements.apiKey.placeholder, 'Codex API Key, e.g. sk-…');
  assert.doesNotMatch(form.elements.baseUrl.placeholder, /[\u3400-\u9fff]/, `base url placeholder stays English: ${form.elements.baseUrl.placeholder}`);
  card.querySelector('[data-shared-provider="claude-code"]').click();
  await settle(6);
  assert.doesNotMatch(form.elements.apiKey.placeholder, /[\u3400-\u9fff]/, `claude api key placeholder stays English: ${form.elements.apiKey.placeholder}`);
  assert.doesNotMatch(form.elements.baseUrl.placeholder, /[\u3400-\u9fff]/, `claude base url placeholder stays English: ${form.elements.baseUrl.placeholder}`);
});

test('shared model key tabs ignore a late reply from the tab that was left', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
  const saved = {
    codebuddy: { provider: 'codebuddy', configured: true, internetEnvironment: '', models: ['cb-model-1'] },
    codex: { provider: 'codex', configured: false, baseUrl: '', models: [] },
    'claude-code': { provider: 'claude-code', configured: true, baseUrl: 'http://127.0.0.1:18511', models: ['claude-opus-5'] },
  };
  const held = [];
  let holdCodeBuddy = false;
  app.router.get('/api/platform/admins', []);
  app.router.get('/api/platform/accounts', { accounts: [], signupEnabled: true });
  app.router.get('/api/platform/model-keys', () => ({ keys: Object.values(saved) }));
  app.router.get(/^\/api\/platform\/model-keys\/codebuddy(\?|$)/, () => {
    const reply = { ...saved.codebuddy, catalog: [{ id: 'cb-model-1', name: 'CB Model 1' }] };
    if (!holdCodeBuddy) return reply;
    return new Promise((resolve) => held.push(() => resolve(reply)));
  });
  app.router.get('/api/platform/model-keys/codex', () => ({ ...saved.codex, catalog: [{ id: 'gpt-6.1-terra', name: 'GPT-6.1-Terra' }] }));
  app.router.get('/api/platform/model-keys/claude-code', () => ({ ...saved['claude-code'], catalog: [{ id: 'claude-opus-5', name: 'Claude Opus 5' }] }));
  app.router.put('/api/platform/model-keys/claude-code', (call) => ({ ...saved['claude-code'], ...call.body, configured: true }));
  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(8);
  const card = app.document.querySelector('#platformSharedKeyCard');
  const form = card.querySelector('#platformSharedKeyForm');
  const boxes = () => [...card.querySelectorAll('[data-shared-models] input[type="checkbox"]')].filter((box) => box.checked).map((box) => box.value);
  card.querySelector('[data-shared-provider="codex"]').click();
  await settle(6);

  // Start loading CodeBuddy, then switch to Claude Code before it replies.
  holdCodeBuddy = true;
  card.querySelector('[data-shared-provider="codebuddy"]').click();
  await settle(2);
  assert.equal(held.length, 1, 'the CodeBuddy request is pending');
  card.querySelector('[data-shared-provider="claude-code"]').click();
  await settle(6);
  assert.equal(form.elements.baseUrl.value, 'http://127.0.0.1:18511');
  assert.deepEqual(boxes(), ['claude-opus-5']);

  held.shift()();
  await settle(6);
  assert.ok(card.querySelector('[data-shared-provider="claude-code"]').classList.contains('active'));
  assert.equal(card.querySelector('[data-shared-baseurl-field]').hidden, false, 'the late CodeBuddy reply did not switch the fields');
  assert.equal(form.elements.baseUrl.value, 'http://127.0.0.1:18511', 'the Claude Code Base URL is kept');
  assert.deepEqual(boxes(), ['claude-opus-5'], 'CodeBuddy models were not checked under Claude Code');
  assert.ok(!card.querySelector('[data-shared-models] input[value="cb-model-1"]'), 'the CodeBuddy catalog is not shown');

  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(6);
  const put = app.router.calls.find((call) => call.method === 'PUT' && call.path === '/api/platform/model-keys/claude-code');
  assert.deepEqual(put.body, { apiKey: '', models: ['claude-opus-5'], baseUrl: 'http://127.0.0.1:18511' });
  assert.ok(!app.router.calls.some((call) => call.method === 'PUT' && call.path !== '/api/platform/model-keys/claude-code'));

  // Saving while the shown tab is still loading is refused instead of saving
  // what the form showed for the previous tab.
  holdCodeBuddy = true;
  card.querySelector('[data-shared-provider="codebuddy"]').click();
  await settle(2);
  const puts = app.router.calls.filter((call) => call.method === 'PUT').length;
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  assert.equal(app.router.calls.filter((call) => call.method === 'PUT').length, puts, 'no save while loading');
  held.shift()();
  await settle(6);
  assert.deepEqual(boxes(), ['cb-model-1']);
});

test('platform admins authorize HTTPS and HTTP separately in the Git host trust tab', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const endpoint = '/api/platform/git-https-hosts';
  const proposed = { host: 'gitlab.corp.example:8443', platform: 'gitlab', addresses: ['10.20.30.40', 'fd00::2'] };
  const updated = { ...proposed, addresses: ['10.20.30.41', 'fd00::2'] };
  app.router.get(endpoint, []);
  app.router.post(`${endpoint}/preview`, ({ body }) => body.addresses ? updated : proposed);
  app.router.post(endpoint, { ...proposed, revision: 'first' }, 201);
  const path = `${endpoint}/${encodeURIComponent(proposed.host)}`;
  app.router.put(path, { ...updated, revision: 'second' });
  app.router.delete(path, null, 204);
  const plainEndpoint = '/api/platform/git-http-hosts';
  const plain = { host: 'git.internal.example:8080', revision: 'plain' };
  app.router.get(plainEndpoint, []);
  app.router.post(plainEndpoint, plain, 201);
  const plainPath = `${plainEndpoint}/${encodeURIComponent(plain.host)}`;
  app.router.delete(plainPath, null, 204);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}; renderPlatformAdminPanel()`);
  const trustTab = app.document.querySelector('[data-platform-tab="gitHostTrust"]');
  trustTab.click();
  await settle(6);

  const panel = app.document.querySelector('#platformPanel-gitHostTrust');
  assert.ok(panel.querySelector('#platformSSHHostTrustCard'));
  const card = panel.querySelector('#platformHTTPSHostTrustCard');
  card.querySelector('[data-https-host-add]').click();
  const form = card.querySelector('form');
  assert.match(form.elements.host.closest('label').textContent, /IPv4 服务器请填域名，在「手动编辑地址」里填 IPv4/);
  form.elements.host.value = proposed.host;
  const resolve = form.querySelector('button[type="submit"]');
  resolve.click();
  await settle();
  assert.match(app.document.querySelector('#confirmMessage').textContent, /10\.20\.30\.40/);
  app.document.querySelector('#confirmCancelBtn').click();
  await settle();
  assert.equal(app.router.calls.some(call => call.method === 'POST' && call.path === endpoint), false);

  resolve.click();
  await settle();
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  assert.deepEqual(app.router.calls.find(call => call.method === 'POST' && call.path === endpoint).body, proposed);
  const list = card.querySelector('[data-https-host-list]');
  assert.match(list.textContent, /gitlab\.corp\.example:8443/);
  assert.equal(trustTab.querySelector('[data-platform-tab-count]').textContent, '1');

  card.querySelector('[data-https-host-edit]').click();
  assert.equal(form.querySelector('details').open, true);
  assert.equal(form.elements.addresses.value, '10.20.30.40\nfd00::2');
  form.elements.addresses.value = '10.20.30.41\nfd00::2\n';
  form.querySelector('[data-https-host-manual]').click();
  await settle();
  const preview = app.router.calls.filter(call => call.path === `${endpoint}/preview`).at(-1);
  assert.deepEqual(preview.body, updated);
  const difference = app.document.querySelector('#confirmMessage').textContent;
  assert.match(difference, /新增地址\n10\.20\.30\.41/);
  assert.match(difference, /移除地址\n10\.20\.30\.40/);
  assert.ok(!app.router.calls.some(call => call.method === 'PUT' && call.path === path));
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  const update = app.router.calls.find(call => call.method === 'PUT' && call.path === path);
  assert.deepEqual(update.body, updated);
  assert.equal(new Headers(update.options.headers).get('If-Match'), '"first"');
  assert.match(list.textContent, /10\.20\.30\.41/);
  assert.doesNotMatch(list.textContent, /10\.20\.30\.40/);

  card.querySelector('[data-https-host-remove]').click();
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  const revoke = app.router.calls.find(call => call.method === 'DELETE' && call.path === path);
  assert.equal(new Headers(revoke.options.headers).get('If-Match'), '"second"');
  assert.equal(card.querySelector('[data-https-host-remove]'), null);

  const plainCard = panel.querySelector('#platformHTTPHostTrustCard');
  plainCard.querySelector('[data-http-host-add]').click();
  const plainForm = plainCard.querySelector('form');
  assert.deepEqual([...plainForm.querySelectorAll('[name]')].map(field => field.name), ['host']);
  plainForm.elements.host.value = `http://${plain.host}`;
  plainForm.querySelector('button[type="submit"]').click();
  await settle();
  assert.deepEqual(app.router.calls.find(call => call.method === 'POST' && call.path === plainEndpoint).body, {host:`http://${plain.host}`});
  assert.match(plainCard.querySelector('[data-http-host-list]').textContent, /http:\/\/git\.internal\.example:8080/);
  assert.equal(card.querySelector('[data-https-host-remove]'), null);

  plainCard.querySelector('[data-http-host-revoke]').click();
  app.document.querySelector('#confirmOkBtn').click();
  await settle();
  const plainRevoke = app.router.calls.find(call => call.method === 'DELETE' && call.path === plainPath);
  assert.equal(new Headers(plainRevoke.options.headers).get('If-Match'), '"plain"');
  assert.equal(plainCard.querySelector('[data-http-host-revoke]'), null);
});

// Save, stop and a failed load reply after the request; the admin may have
// switched tabs meanwhile. Each reply belongs to the CLI it was sent for: a
// Codex save that returns under Claude Code must not check Codex's models
// there (saving would write them into Claude Code's shared key), and a stale
// failure must not clear a tab a later request already filled.
test('shared model key saves, stops and failed loads write back only to their own CLI', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.currentUser={...state.data.users[0],isGuest:false,isPlatformAdmin:true}`);
  const saved = {
    codebuddy: { provider: 'codebuddy', configured: true, internetEnvironment: '', models: ['cb-model-1'] },
    codex: { provider: 'codex', configured: true, baseUrl: '', models: ['gpt-shared-only'] },
    'claude-code': { provider: 'claude-code', configured: true, baseUrl: '', models: ['claude-shared-only'] },
  };
  const held = [];
  let holdCodex = false, failCodex = false;
  const hold = (reply) => new Promise((resolve) => held.push(() => resolve(reply)));
  app.router.get('/api/platform/admins', []);
  app.router.get('/api/platform/accounts', { accounts: [], signupEnabled: true });
  app.router.get('/api/platform/model-keys', () => ({ keys: Object.values(saved) }));
  app.router.get(/^\/api\/platform\/model-keys\/codebuddy(\?|$)/, () => ({ ...saved.codebuddy, catalog: [{ id: 'cb-model-1', name: 'CB Model 1' }] }));
  app.router.get('/api/platform/model-keys/codex', () => {
    const reply = failCodex ? { status: 502, body: { error: 'codex upstream down' } } : { ...saved.codex, catalog: [{ id: 'gpt-shared-only', name: 'GPT Shared' }] };
    return holdCodex ? hold(reply) : reply;
  });
  app.router.get('/api/platform/model-keys/claude-code', () => ({ ...saved['claude-code'], catalog: [{ id: 'claude-shared-only', name: 'Claude Shared' }] }));
  app.router.put('/api/platform/model-keys/codex', (call) => hold({ ...saved.codex, ...call.body, configured: true }));
  app.router.put('/api/platform/model-keys/claude-code', (call) => ({ ...saved['claude-code'], ...call.body, configured: true }));
  app.router.delete('/api/platform/model-keys/codex', () => hold({ provider: 'codex', configured: false, baseUrl: '', models: [] }));
  app.evaluate(`renderPlatformAdminPanel()`);
  await settle(8);
  const card = app.document.querySelector('#platformSharedKeyCard');
  const form = card.querySelector('#platformSharedKeyForm');
  const boxes = () => [...card.querySelectorAll('[data-shared-models] input[type="checkbox"]')].filter((box) => box.checked).map((box) => box.value);
  const submit = () => form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  const tab = (id) => card.querySelector(`[data-shared-provider="${id}"]`).click();

  // Save Codex, switch to Claude Code before the save replies.
  tab('codex');
  await settle(6);
  assert.deepEqual(boxes(), ['gpt-shared-only']);
  submit();
  await settle(2);
  assert.equal(held.length, 1, 'the Codex save is pending');
  tab('claude-code');
  await settle(6);
  held.shift()();
  await settle(6);
  assert.ok(card.querySelector('[data-shared-provider="claude-code"]').classList.contains('active'));
  assert.deepEqual(boxes(), ['claude-shared-only'], 'the Codex save did not check its models under Claude Code');
  assert.equal(form.elements.baseUrl.value, '');
  submit();
  await settle(6);
  const claudePut = app.router.calls.filter((call) => call.method === 'PUT' && call.path === '/api/platform/model-keys/claude-code');
  assert.equal(claudePut.length, 1);
  assert.deepEqual(claudePut[0].body, { apiKey: '', models: ['claude-shared-only'], baseUrl: '' });

  // Stop Codex, switch to Claude Code before the stop replies.
  tab('codex');
  await settle(6);
  card.querySelector('[data-shared-key-clear]').click();
  await settle(2);
  app.document.querySelector('#confirmOkBtn').click();
  await settle(2);
  assert.equal(held.length, 1, 'the Codex stop is pending');
  tab('claude-code');
  await settle(6);
  held.shift()();
  await settle(6);
  assert.deepEqual(boxes(), ['claude-shared-only'], 'stopping Codex did not clear the Claude Code selection');
  assert.match(card.querySelector('[data-shared-key-badge]').textContent, /已启用/, 'Claude Code still shows as enabled');
  assert.equal(card.querySelector('[data-shared-provider="codex"] [data-shared-provider-state]').hidden, true, 'the Codex tab shows it was stopped');

  // A failed Codex load that replies after a later Codex load succeeded must
  // not clear that tab.
  holdCodex = true; failCodex = true;
  tab('codex');
  await settle(2);
  tab('claude-code');
  await settle(6);
  holdCodex = false; failCodex = false;
  saved.codex = { provider: 'codex', configured: true, baseUrl: 'http://127.0.0.1:19650/v1', models: ['gpt-shared-only'] };
  tab('codex');
  await settle(6);
  assert.equal(form.elements.baseUrl.value, 'http://127.0.0.1:19650/v1');
  assert.deepEqual(boxes(), ['gpt-shared-only']);
  held.shift()();
  await settle(6);
  assert.equal(form.elements.baseUrl.value, 'http://127.0.0.1:19650/v1', 'the stale failure kept the loaded Base URL');
  assert.deepEqual(boxes(), ['gpt-shared-only'], 'the stale failure kept the loaded models');
  assert.ok(!app.document.body.textContent.includes('codex upstream down'), 'no error toast for the stale load');
});
