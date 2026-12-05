import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { loadApp, settle, WEB_ROOT } from '../lib/load-app.mjs';

test('the version notice waits for the background check only for administrators', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const meta = app.document.createElement('meta');
  meta.name = 'loopforge-release-version';
  meta.content = 'v0.4.3';
  app.document.head.append(meta);
  let checks = 0;
  app.router.get('/api/platform/release', () => ++checks === 1
    ? { checking: true }
    : { version: 'v0.4.5', url: 'https://github.com/Tencent/LoopForge/releases/tag/v0.4.5' });
  app.evaluate(`state.currentUser={id:1,loginName:'member'};renderUserProfilePopover()`);
  assert.equal(checks, 0);
  const notice = () => app.document.querySelector('[data-platform-release]');
  assert.equal(notice().hidden, true);
  app.evaluate(`state.currentUser.isPlatformAdmin=true;renderUserProfilePopover();renderUserProfilePopover()`);
  assert.equal(notice().hidden, true);
  await app.evaluate('platformReleaseRequest');
  assert.equal(checks, 2);
  assert.equal(notice().hidden, false);
  assert.match(notice().textContent, /v0\.4\.5/);
});

test('personal settings lists a managed Git credential even without personal Git records', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/users/1/git-http-credentials', [
    {id:'managed',name:'内部托管凭据',host:'git.example.test',platform:'gitlab',managed:true},
  ]);
  app.evaluate(`
    state.currentUser={...state.data.users[0],id:1,isGuest:false,gitHttpCredentialsConfigured:false,gitHubCredentialConfigured:false};
    state.data.users[0]=state.currentUser;
    renderPersonalSettings();
  `);
  await settle(4);
  const group = app.document.querySelector('[data-credential-group="platform"]');
  assert.match(group.querySelector('[data-credential-git-rows]').textContent, /内部托管凭据/);
  assert.equal(group.querySelector('[data-credential-git-id="managed"]').textContent.trim(), '查看');
  assert.equal(group.querySelector('.credential-group-note').hidden, false);
});

test('credential wizard selects a provider, validates input, saves, and finishes', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.data.users[0].id=1;state.currentUser={...state.data.users[0],id:1,isGuest:false};state.data.users[0]=state.currentUser`);
  app.router.get('/api/auth/gongfeng', { enabled: true });
  app.router.put('/api/users/1/credentials', {
    id: 1, name: 'Test User', username: 'tester', codeBuddyApiKeyConfigured: true,
  });
  await app.evaluate(`renderPersonalSettings()`);
  app.evaluate(`openCredentialWizard()`);
  const wizard = () => app.document.querySelector('#credentialWizard');
  wizard().querySelector('[data-wizard-kind="codeBuddyApiKey"]').click();
  wizard().querySelector('[data-wizard-next]').click();
  await settle(3);
  const secret = wizard().querySelector('input[name="secret"]');
  secret.value = 'placeholder-codebuddy-key';
  secret.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(wizard().querySelector('[data-wizard-next]').disabled, true);
  const site = wizard().querySelector('select[name="extra"]');
  site.value = ''; // An explicit selection of International still saves the legacy empty value.
  site.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  wizard().querySelector('[data-wizard-next]').click();
  await settle(3);
  wizard().querySelector('[data-wizard-next]').click();
  await settle(6);
  assert.match(wizard().textContent, /已保存/);
  wizard().querySelector('[data-wizard-done]').click();
  assert.ok(app.router.calls.some((call) => call.path === '/api/users/1/credentials'));
});

test('English executor setup localizes each provider form and key guide', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const translate = await readFile(path.join(WEB_ROOT, 'i18n.js'), 'utf8');
  app.evaluate(`state.currentUser={id:1,isGuest:false};state.data.users[0]=state.currentUser;renderPersonalSettings()`);
  const providers = app.evaluate("CREDENTIAL_KINDS.filter(kind => kind.group === 'model').map(({key,name}) => ({key,name}))");
  for (const { key, name } of providers) {
    app.evaluate(`openCredentialWizard(${JSON.stringify(key)})`);
    app.evaluate(translate);
    const dialog = app.document.querySelector('#credentialWizard [role="dialog"]');
    assert.equal(dialog.getAttribute('aria-label'), `Add ${name}`);
    assert.equal(dialog.querySelector('h3').textContent, `Add ${name}`);
    assert.equal(dialog.querySelector('[data-wizard-next]').textContent, 'Save executor');
    assert.equal(dialog.querySelector('summary').textContent, 'How to get an API Key');
    const copy = [dialog.textContent, ...Array.from(dialog.querySelectorAll('[placeholder]'), el => el.placeholder)];
    assert.doesNotMatch(copy.join('\n'), /\p{Script=Han}/u, name);
  }
});

test('Claude Code credentials show and save the chosen auth method on setup and edit', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate("state.currentUser={...state.data.users[0],id:1,isGuest:false};state.data.users[0]=state.currentUser;renderPersonalSettings();openCredentialWizard('claudeCodeApiKey')");
  const url = 'https://gateway.example/anthropic';
  const credentials = '/api/users/1/credentials';
  app.router.put(credentials, ({ body }) => ({
    id: 1, claudeCodeApiKeyConfigured: true, claudeCodeBaseUrl: url, claudeCodeAuthMode: body.claudeCodeAuthMode,
  }));
  const probe = '/api/users/1/cli-models/probe';
  app.router.post(probe, { connected: true });
  const wizard = app.document.querySelector('#credentialWizard');
  const hint = wizard.querySelector('[data-credential-hint="secret"]');
  const mode = wizard.querySelector('select[name="authMode"]');
  assert.equal(mode.value, 'api-key');
  assert.deepEqual(Array.from(mode.options, (option) => option.textContent), [
    'API Key (x-api-key)', 'Bearer Token (Authorization: Bearer)',
  ]);
  const secret = wizard.querySelector('input[name="secret"]');
  const endpoint = wizard.querySelector('input[name="extra"]');
  const save = wizard.querySelector('[data-wizard-next]');
  const enter = (field, value) => {
    field.value = value;
    field.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  };
  enter(endpoint, url);
  enter(mode, 'bearer');
  enter(secret, 'Bearer ');
  assert.equal(save.disabled, true);
  assert.equal(hint.className, 'is-err');
  enter(secret, 'fixture-gateway-token');
  assert.equal(save.disabled, false);
  save.click();
  await settle(6);
  const saves = () => app.router.calls.filter((call) => call.method === 'PUT' && call.path === credentials);
  assert.deepEqual(saves()[0]?.body, { claudeCodeApiKey: 'fixture-gateway-token', claudeCodeAuthMode: 'bearer', claudeCodeBaseUrl: url });
  const row = () => app.document.querySelector('[data-credential-row="claudeCodeApiKey"]');
  const summary = () => row().querySelector('.credential-row-who small').textContent;
  assert.match(summary(), /^Bearer Token/);
  row().querySelector('.credential-row-main').click();
  const editorMode = row().querySelector('select[name="authMode"]');
  const editSave = row().querySelector('[data-credential-act="save"]');
  assert.equal(editorMode.value, 'bearer');
  assert.equal(editSave.disabled, true);
  enter(editorMode, 'api-key');
  assert.equal(editSave.disabled, false);
  row().querySelector('[data-catalog-act="connection"]').click();
  await settle(4);
  assert.equal(app.router.calls.find((call) => call.path === probe)?.body.claudeCodeAuthMode, 'api-key');
  row().querySelector('[data-credential-act="cancel"]').click();
  assert.equal(editorMode.value, 'bearer');
  assert.equal(editSave.disabled, true);
  row().querySelector('.credential-row-main').click();
  enter(editorMode, 'api-key');
  editSave.click();
  await settle(6);
  assert.deepEqual(saves()[1]?.body, { claudeCodeApiKey: '', claudeCodeAuthMode: 'api-key', claudeCodeBaseUrl: url });
  assert.match(summary(), /^API Key/);
});

test('credential wizard focuses the first field on its own but never pulls focus from a field the user picked', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.data.users[0].id=1;state.currentUser={...state.data.users[0],id:1,isGuest:false};state.data.users[0]=state.currentUser`);
  await app.evaluate(`renderPersonalSettings()`);
  app.evaluate(`openCredentialWizard()`);
  const wizard = app.document.querySelector('#credentialWizard');
  const pane = () => wizard.querySelector('.credential-pane:not(.is-leaving)');
  const afterFocusTimers = () => new Promise((resolve) => setTimeout(resolve, 300));
  wizard.querySelector('[data-wizard-kind="codexApiKey"]').click();
  wizard.querySelector('[data-wizard-next]').click();
  await afterFocusTimers();
  assert.equal(app.document.activeElement, pane().querySelector('input[name="secret"]'));

  wizard.querySelector('[data-wizard-back]').click();
  wizard.querySelector('[data-wizard-next]').click();
  const baseURL = pane().querySelector('input[name="extra"]');
  baseURL.focus();
  await afterFocusTimers();
  assert.equal(app.document.activeElement, baseURL);
  baseURL.value = 'not-a-url';
  baseURL.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.match(pane().querySelector('[data-credential-hint="extra"]').textContent, /http:\/\//);
  assert.equal(pane().querySelector('input[name="secret"]').value, '');
});

test('CodeBuddy wizard supports a custom Base URL alongside its network environment', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.data.users[0].id=1;state.currentUser={...state.data.users[0],id:1,isGuest:false};state.data.users[0]=state.currentUser`);
  const baseUrl = 'https://gateway.example/v1';
  app.router.put('/api/users/1/credentials', { id: 1, username: 'tester', codeBuddyApiKeyConfigured: true, codeBuddyInternetEnvironment: 'internal', codeBuddyBaseUrl: baseUrl });
  await app.evaluate(`renderPersonalSettings()`);
  app.evaluate(`openCredentialWizard('codeBuddyApiKey')`);
  const pane = () => app.document.querySelector('#credentialWizard .credential-pane:not(.is-leaving)');
  const select = pane().querySelector('select[name="extra"]');
  assert.ok(select, 'network environment is a list, not free text');
  assert.equal(pane().querySelector('input[name="extra"]'), null);
  assert.deepEqual([...select.options].slice(1).map((option) => option.value), ['', 'internal', 'ioa']);
  assert.equal(select.selectedIndex, 0);
  const guideLink = () => pane().querySelector('[data-environment-link]');
  const hintLink = () => pane().querySelector('[data-credential-key-link]');
  assert.equal(guideLink().getAttribute('href'), null);
  assert.equal(guideLink().hidden, true);
  select.value = 'internal';
  select.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(guideLink().getAttribute('href'), 'https://copilot.tencent.com/profile/');
  assert.match(guideLink().textContent, /国内站/);
  assert.equal(hintLink().getAttribute('href'), 'https://copilot.tencent.com/profile/');

  const secret = pane().querySelector('input[name="secret"]');
  secret.value = 'sk-third-party';
  secret.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  const hint = pane().querySelector('[data-credential-hint="secret"]');
  assert.equal(hint.className, 'is-warn');
  assert.match(hint.textContent, /第三方/);
  const next = app.document.querySelector('#credentialWizard [data-wizard-next]');
  assert.equal(next.disabled, false, 'the warning never blocks saving');
  const endpoint = pane().querySelector('input[name="baseUrl"]');
  assert.equal(endpoint.value, '');
  endpoint.value = 'ftp://gateway.example';
  endpoint.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(next.disabled, true);
  endpoint.value = baseUrl;
  endpoint.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(next.disabled, false);
  assert.equal(pane().querySelector('[data-credential-hint="secret"]').className, 'is-ok');
  next.click();
  await settle(6);
  assert.equal(app.document.querySelector('#credentialWizard'), null);
  const saved = app.router.calls.find((call) => call.path === '/api/users/1/credentials');
  assert.deepEqual(saved.body, { codeBuddyApiKey: 'sk-third-party', codeBuddyInternetEnvironment: 'internal', codeBuddyBaseUrl: baseUrl });
});

test('new CodeBuddy credential can test the selected site and retry in place', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.data.users[0].id=1;state.currentUser={...state.data.users[0],id:1,isGuest:false};state.data.users[0]=state.currentUser`);
  const endpoint = '/api/users/1/cli-models/probe';
  app.router.post(endpoint, ({ body }) => body.environment === 'internal'
    ? { code: 'credential_rejected', error: '国内站拒绝 Key（HTTP 401）' } : { connected: true });
  app.router.put('/api/users/1/credentials', { id: 1, codeBuddyApiKeyConfigured: true, codeBuddyInternetEnvironment: 'ioa' });
  await app.evaluate('renderPersonalSettings();openCredentialWizard("codeBuddyApiKey")');
  const pane = () => app.document.querySelector('#credentialWizard .credential-pane:not(.is-leaving)');
  const edit = (selector, value) => {
    const field = pane().querySelector(selector);
    field.value = value;
    field.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  };
  const testConnection = () => pane().querySelector('[data-wizard-test]');
  edit('input[name="secret"]', 'ck_fixture');
  assert.equal(testConnection().disabled, true);
  edit('select[name="extra"]', 'internal');
  testConnection().click();
  await settle(6);
  assert.match(pane().querySelector('[data-wizard-test-result]').textContent, /国内站.*401/);
  assert.match(testConnection().textContent, /重试/);
  pane().querySelector('[data-wizard-source]').click();
  assert.equal(app.document.activeElement.name, 'extra');
  edit('select[name="extra"]', 'ioa');
  testConnection().click();
  await settle(6);
  assert.match(pane().querySelector('[data-wizard-test-result]').textContent, /连接成功/);
  app.document.querySelector('#credentialWizard [data-wizard-next]').click();
  await settle(6);
  assert.deepEqual(app.router.calls.filter((entry) => entry.path === endpoint).map((entry) => [entry.body.environment, entry.body.connectOnly]), [['internal', true], ['ioa', true]]);
});

test('CodeBuddy inline editor changes only the network environment and keeps the key link in step', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.users[0].id=1;
    state.currentUser={...state.data.users[0],id:1,isGuest:false,codeBuddyApiKeyConfigured:true,codeBuddyInternetEnvironment:'ioa'};
    state.data.users[0]=state.currentUser;
  `);
  app.router.put('/api/users/1/credentials', { id: 1, username: 'tester', codeBuddyApiKeyConfigured: true });
  await app.evaluate(`renderPersonalSettings()`);
  const row = app.document.querySelector('[data-credential-row="codeBuddyApiKey"]');
  assert.match(row.querySelector('.credential-row-who small').textContent, /网络环境iOA/);
  row.querySelector('.credential-row-main').click();
  const select = row.querySelector('select[name="extra"]');
  const save = row.querySelector('[data-credential-act="save"]');
  assert.equal(select.value, 'ioa');
  assert.equal(save.disabled, true);
  select.value = '';
  select.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(save.disabled, false);
  assert.equal(row.querySelector('[data-credential-key-link]').getAttribute('href'), 'https://www.codebuddy.ai/profile/keys');
  save.click();
  await settle(6);
  const saved = app.router.calls.find((call) => call.path === '/api/users/1/credentials');
  assert.deepEqual(saved.body, { codeBuddyApiKey: '', codeBuddyInternetEnvironment: '' });
});

test('CodeBuddy inline editor rewrites an old china value to internal without retyping the key', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.users[0].id=1;
    state.currentUser={...state.data.users[0],id:1,isGuest:false,codeBuddyApiKeyConfigured:true,codeBuddyInternetEnvironment:'china'};
    state.data.users[0]=state.currentUser;
  `);
  app.router.put('/api/users/1/credentials', { id: 1, username: 'tester', codeBuddyApiKeyConfigured: true, codeBuddyInternetEnvironment: 'internal' });
  await app.evaluate(`renderPersonalSettings()`);
  const row = () => app.document.querySelector('[data-credential-row="codeBuddyApiKey"]');
  assert.match(row().querySelector('.credential-row-who small').textContent, /「china」无法识别/);
  row().querySelector('.credential-row-main').click();
  const select = row().querySelector('select[name="extra"]');
  const save = row().querySelector('[data-credential-act="save"]');
  assert.equal(select.value, 'internal', 'the old value preselects what it meant');
  assert.equal(save.disabled, false, 'the stored text still needs rewriting, so saving is allowed as shown');
  assert.match(row().querySelector('[data-credential-env-hint]').textContent, /「china」无法识别/);
  save.click();
  await settle(6);
  const saved = app.router.calls.find((call) => call.path === '/api/users/1/credentials');
  assert.deepEqual(saved.body, { codeBuddyApiKey: '', codeBuddyInternetEnvironment: 'internal' });
  assert.match(row().querySelector('.credential-row-who small').textContent, /网络环境国内站/);
});

test('credential panel filters, expands, validates, reveals secrets, and confirms deletion', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.users[0].id=1;
    state.currentUser={...state.data.users[0],id:1,isGuest:false,gitHubCredentialConfigured:true,codeBuddyApiKeyConfigured:true};
    state.data.users[0]=state.currentUser;
  `);
  app.router.get('/api/auth/gongfeng', { enabled: true });
  app.router.get('/api/users/1/git-token/verify', { valid: true, username: 'tester', scopes: ['repo'] });
  app.router.put('/api/users/1/credentials', {
    id: 1, name: 'Test User', username: 'tester', gitHubCredentialConfigured: false, codeBuddyApiKeyConfigured: true,
  });
  await app.evaluate(`renderPersonalSettings()`);
  const panel = app.document.querySelector('#credentialPanel');
  panel.querySelector('[data-credential-filter="configured"]')?.click();
  panel.querySelector('[data-credential-filter="missing"]')?.click();
  panel.querySelector('[data-credential-filter="all"]')?.click();
  panel.querySelector('.credential-group-head')?.click();
  panel.querySelector('.credential-group-head')?.click();
  const row = panel.querySelector('[data-credential-row="gitToken"]');
  row.querySelector('.credential-row-main')?.click();
  row.querySelector('[data-credential-eye]')?.click();
  row.querySelector('[data-credential-act="delete"]')?.click();
  row.querySelector('[data-credential-act="undelete"]')?.click();
  await app.evaluate(`refreshGitTokenStatus({announce:true})`);
  app.evaluate(`revealCredentialRow('gitToken');repaintCredentialRow('gitToken');flashCredentialRow('gitToken')`);
  assert.match(panel.textContent, /工蜂|校验/);
});

test('Git token verification rejects invalid tokens before save and accepts valid ones', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.data.users[0].id=1;state.currentUser={...state.data.users[0],id:1,isGuest:false};state.data.users[0]=state.currentUser`);
  app.router.post('/api/users/1/git-token/verify', (call) =>
    call.body.token === 'valid-token'
      ? { valid: true, username: 'tester', scopes: ['repo'] }
      : { valid: false, error: 'invalid token' });
  app.router.get('/api/users/1/git-http-credentials', []);
  app.router.put('/api/users/1/git-http-credentials', [{id:'github',host:'github.com'}]);
  const invalid = await app.evaluate(`verifyAndSaveGitToken('bad')`);
  const valid = await app.evaluate(`verifyAndSaveGitToken('valid-token')`);
  assert.equal(invalid.saved, false);
  assert.equal(valid.saved, true);
});

test('renaming one connection is an edit on its own and keeps the other connection', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.users[0].id=1;
    state.currentUser={...state.data.users[0],id:1,isGuest:false,
      agentCliConnections:{dsh:[
        {id:'dsh-1',name:'api.deepseek.com',default:true,apiKeyConfigured:true,protocol:'chat',models:[{id:'deepseek-v4-pro'}]},
        {id:'dsh-2',name:'备份 Key',apiKeyConfigured:true,protocol:'chat',models:[]}
      ]},
      agentCliCredentials:{dsh:{apiKeyConfigured:true,protocol:'chat',models:[]}}};
    state.data.users[0]=state.currentUser;
  `);
  app.router.put('/api/users/1/credentials', ({ body }) => ({ id: 1, ...body }));
  app.evaluate(`renderPersonalSettings();toggleCredentialRow('agentCli.dsh',true)`);
  await settle();
  const row = app.document.querySelector('[data-credential-row="agentCli.dsh"]');
  const save = row.querySelector('[data-credential-act="save"]');
  assert.equal(save.disabled, true, 'opening a stored connection is not a change');
  row.querySelector('[data-credential-connection="dsh-2"]').click();
  await settle(4);
  const second = app.document.querySelector('[data-credential-row="agentCli.dsh"]');
  const name = second.querySelector('[name="connectionName"]');
  assert.equal(name.value, '备份 Key');
  name.value = '备份 Key 改名';
  name.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  const saveSecond = second.querySelector('[data-credential-act="save"]');
  assert.equal(saveSecond.disabled, false, 'a renamed connection can be saved without retyping the key');
  saveSecond.click();
  await settle();
  const body = app.router.calls.find((call) => call.method === 'PUT').body;
  assert.deepEqual(body.agentCliConnections.dsh.map((entry) => [entry.id, entry.name]), [
    ['dsh-1', 'api.deepseek.com'],
    ['dsh-2', '备份 Key 改名'],
  ]);
  assert.equal('apiKey' in body.agentCliConnections.dsh[1], false, 'the stored key is not resent or cleared');
});

test('deleting a connection says what moved back to the default', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.users[0].id=1;
    state.currentUser={...state.data.users[0],id:1,isGuest:false,
      agentCliConnections:{dsh:[
        {id:'api.deepseek.com',name:'api.deepseek.com',default:true,apiKeyConfigured:true,protocol:'chat',models:[]},
        {id:'备份 Key',name:'备份 Key',apiKeyConfigured:true,protocol:'chat',models:[]}
      ]},
      agentCliCredentials:{dsh:{apiKeyConfigured:true,protocol:'chat',models:[]}}};
    state.data.users[0]=state.currentUser;
  `);
  // The server answers the delete with what it moved: two conversations named the
  // connection and now follow the default.
  app.router.put('/api/users/1/credentials', ({ body }) => ({
    id: 1, ...body,
    connectionWarnings: ['连接「备份 Key」已删除，2 个对话改回默认连接'],
  }));
  app.evaluate(`renderPersonalSettings();toggleCredentialRow('agentCli.dsh',true)`);
  await settle();
  app.document.querySelector('[data-credential-row="agentCli.dsh"] [data-credential-connection="备份 Key"]').click();
  await settle(4);
  const row = app.document.querySelector('[data-credential-row="agentCli.dsh"]');
  row.querySelector('[data-credential-act="delete"]').click();
  await settle(2);
  app.document.querySelector('[data-credential-row="agentCli.dsh"] [data-credential-act="confirm-delete"]').click();
  await settle(6);
  const body = app.router.calls.find((call) => call.method === 'PUT').body;
  assert.deepEqual(body.agentCliConnections.dsh.map((entry) => entry.name), ['api.deepseek.com']);
  const messages = [...app.document.querySelectorAll('#toastContainer .toast-item-msg')].map((item) => item.textContent);
  assert.ok(messages.some((text) => /2 个对话/.test(text) && /备份 Key/.test(text) && /默认连接/.test(text)),
    `the delete should report what moved to the default: ${messages.join(' | ')}`);
});

// A draft connection is not saved yet, so 删除 there drops the edit instead of
// clearing the credential the CLI already has.
test('deleting a draft connection only drops the draft', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.users[0].id=1;
    state.currentUser={...state.data.users[0],id:1,isGuest:false,
      agentCliConnections:{dsh:[
        {id:'api.deepseek.com',name:'api.deepseek.com',default:true,apiKeyConfigured:true,protocol:'chat',models:[]},
        {id:'备份 Key',name:'备份 Key',apiKeyConfigured:true,protocol:'chat',models:[]}
      ]},
      agentCliCredentials:{dsh:{apiKeyConfigured:true,protocol:'chat',models:[]}}};
    state.data.users[0]=state.currentUser;
  `);
  app.evaluate(`renderPersonalSettings();toggleCredentialRow('agentCli.dsh',true)`);
  await settle();
  app.document.querySelector('[data-credential-row="agentCli.dsh"] [data-credential-connection="new"]').click();
  await settle(4);
  app.document.querySelector('[data-credential-row="agentCli.dsh"] [data-credential-act="delete"]').click();
  await settle(6);
  assert.equal(app.router.calls.filter((call) => call.method === 'PUT').length, 0, 'a draft delete writes nothing');
  const row = app.document.querySelector('[data-credential-row="agentCli.dsh"]');
  assert.equal(row.querySelector('.credential-conn-chip[data-credential-connection="new"]'), null, 'the draft chip is gone');
  assert.deepEqual([...row.querySelectorAll('.credential-conn-chip')].map((chip) => chip.dataset.credentialConnection),
    ['api.deepseek.com', '备份 Key'], 'both saved connections are still there');
});
