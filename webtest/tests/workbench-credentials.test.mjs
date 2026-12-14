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

test('personal settings summarizes saved credentials instead of a completion ratio', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const render = async (flags) => {
    app.evaluate(`
      state.currentUser={...state.data.users[0],id:1,isGuest:false,gitHubCredentialConfigured:false,gitHttpCredentialsConfigured:false,gitSshKeyConfigured:false,codeBuddyApiKeyConfigured:false,...${JSON.stringify(flags)}};
      state.data.users[0]=state.currentUser;
      renderPersonalSettings();
    `);
    await settle(4);
    return app.document.querySelector('.credential-task-preparation');
  };
  let summary = await render({});
  assert.equal(summary.querySelector('[data-credential-configured-count]').textContent, '尚未保存个人凭据');
  assert.match(summary.textContent, /无需配齐全部凭据/);
  assert.match(summary.textContent, /私有仓库或需要推送代码时/);
  assert.doesNotMatch(summary.textContent, /\d+\s*\/\s*\d+/);

  summary = await render({ gitHubCredentialConfigured: true, gitHttpCredentialsConfigured: true });
  assert.equal(summary.querySelector('[data-credential-configured-count]').textContent, '已保存 1 类个人凭据');

  summary = await render({ gitHubCredentialConfigured: true, gitHttpCredentialsConfigured: true, gitSshKeyConfigured: true, codeBuddyApiKeyConfigured: true });
  assert.equal(summary.querySelector('[data-credential-configured-count]').textContent, '已保存 3 类个人凭据');
});

test('personal settings counts Git HTTPS tokens for other hosts separately from the GitHub token', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const github = {id:'gh',name:'GitHub',host:'github.com',platform:'github'};
  let credentials = [github, {id:'gl',name:'GitLab',host:'gitlab.example.test',platform:'gitlab'}];
  app.router.get('/api/users/1/git-http-credentials', () => credentials);
  const render = async () => {
    app.evaluate(`
      state.currentUser={...state.data.users[0],id:1,isGuest:false,gitHubCredentialConfigured:true,gitHttpCredentialsConfigured:true};
      state.data.users[0]=state.currentUser;
      renderPersonalSettings();
    `);
    await settle(4);
    return app.document.querySelector('[data-credential-configured-count]').textContent;
  };
  assert.equal(await render(), '已保存 2 类个人凭据');

  credentials = [github];
  assert.equal(await render(), '已保存 1 类个人凭据');

  credentials = [github, {id:'managed',name:'内部托管凭据',host:'git.example.test',platform:'gitlab',managed:true}];
  assert.equal(await render(), '已保存 1 类个人凭据');
});

test('managed Git credentials alone do not count as personal credentials', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const managed = {id:'managed',name:'内部托管凭据',host:'git.example.test',platform:'gitlab',managed:true};
  const github = {id:'gh',name:'GitHub',host:'github.com',platform:'github'};
  let credentials = [managed];
  app.router.get('/api/users/1/git-http-credentials', () => credentials);
  app.router.delete('/api/users/1/git-http-credentials/gh', () => (credentials = [managed]));
  const count = () => app.document.querySelector('[data-credential-configured-count]').textContent;
  const render = async (flags) => {
    app.evaluate(`
      state.currentUser={...state.data.users[0],id:1,isGuest:false,gitHttpCredentialsConfigured:true,...${JSON.stringify(flags)}};
      state.data.users[0]=state.currentUser;
      renderPersonalSettings();
    `);
    await settle(4);
  };
  await render({ gitHubCredentialConfigured: false });
  assert.equal(count(), '尚未保存个人凭据');

  credentials = [github, managed];
  await render({ gitHubCredentialConfigured: true });
  assert.equal(count(), '已保存 1 类个人凭据');
  await app.evaluate(`deleteCredential('gitToken')`);
  assert.ok(app.router.calls.some((call) => call.method === 'DELETE' && call.path === '/api/users/1/git-http-credentials/gh'));
  assert.equal(count(), '尚未保存个人凭据');
});

test('English personal settings summary says not every credential is required', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    state.currentUser={...state.data.users[0],id:1,isGuest:false,gitHubCredentialConfigured:true,gitHttpCredentialsConfigured:true};
    state.data.users[0]=state.currentUser;
    renderPersonalSettings();
  `);
  await settle(4);
  const summary = app.document.querySelector('.credential-task-preparation');
  assert.equal(summary.querySelector('[data-credential-configured-count]').textContent, '1 personal credential type saved');
  assert.match(summary.textContent, /do not have to set up every credential/);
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
    assert.equal(dialog.querySelector('.credential-direct-help summary').textContent, 'How to get an API Key');
    const copy = [dialog.textContent, ...Array.from(dialog.querySelectorAll('[placeholder]'), el => el.placeholder)];
    assert.doesNotMatch(copy.join('\n'), /\p{Script=Han}/u, name);
    if (key === 'codeBuddyApiKey') {
      assert.match(dialog.querySelector('.credential-guide').textContent, /enter the service URL provided by your organization/);
    }
  }
});

test('Antigravity shows the Base URL guidance for the selected protocol in setup and edit', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate("state.currentUser={id:1,isGuest:false};state.data.users[0]=state.currentUser;renderPersonalSettings();openCredentialWizard('agentCli.agy')");
  const gemini = 'https://generativelanguage.googleapis.com';
  const gateway = 'https://gateway.example.com/v1';
  const enter = (field, value) => {
    field.value = value;
    field.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  };
  const baseURL = (form, placeholder, note) => {
    const input = form.querySelector('input[name="extra"]');
    assert.equal(input.placeholder, placeholder);
    assert.match(input.closest('label').querySelector('em').textContent, note);
    return input;
  };
  const wizard = app.document.querySelector('#credentialWizard');
  const wizardProtocol = wizard.querySelector('select[name="protocol"]');
  assert.equal(wizardProtocol.value, 'gemini');
  baseURL(wizard, gemini, /留空直连官方服务.*\/v1beta/);
  enter(wizardProtocol, 'chat');
  const wizardURL = baseURL(wizard, gateway, /OpenAI 兼容网关必填/);
  enter(wizardURL, 'https://proxy.example.test/gemini');
  enter(wizardProtocol, 'gemini');
  assert.equal(baseURL(wizard, gemini, /留空直连官方服务/).value, 'https://proxy.example.test/gemini');

  app.evaluate("closeCredentialWizard(true);state.currentUser.agentCliCredentials={agy:{apiKeyConfigured:true,protocol:'chat',baseUrl:'https://proxy.example.test/v1'}};renderPersonalSettings()");
  const row = app.document.querySelector('[data-credential-row="agentCli.agy"]');
  row.querySelector('.credential-row-main').click();
  const editProtocol = row.querySelector('select[name="protocol"]');
  baseURL(row, gateway, /OpenAI 兼容网关必填/);
  enter(editProtocol, 'gemini');
  await settle(1);
  assert.equal(baseURL(row, gemini, /留空直连官方服务/).value, 'https://proxy.example.test/v1');
  row.querySelector('[data-credential-act="cancel"]').click();
  await settle(1);
  assert.equal(editProtocol.value, 'chat');
  baseURL(row, gateway, /OpenAI 兼容网关必填/);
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
  await settle(1);
  assert.equal(editSave.disabled, false);
  row().querySelector('[data-catalog-act="connection"]').click();
  await settle(4);
  assert.equal(app.router.calls.find((call) => call.path === probe)?.body.claudeCodeAuthMode, 'api-key');
  row().querySelector('[data-credential-act="cancel"]').click();
  await settle(1);
  assert.equal(editorMode.value, 'bearer');
  assert.equal(editSave.disabled, true);
  row().querySelector('.credential-row-main').click();
  enter(editorMode, 'api-key');
  await settle(1);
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
  assert.deepEqual([...select.options].slice(1).map((option) => option.value), ['', 'internal', 'ioa', 'cloudhosted', 'selfhosted']);
  assert.equal(select.selectedIndex, 0);
  const guideLink = () => pane().querySelector('[data-environment-link]');
  const hintLink = () => pane().querySelector('[data-credential-key-link]');
  const endpoint = pane().querySelector('input[name="baseUrl"]');
  assert.equal(guideLink().getAttribute('href'), null);
  assert.equal(guideLink().hidden, true);
  for (const environment of ['cloudhosted', 'selfhosted']) {
    select.value = environment;
    select.dispatchEvent(new app.window.Event('input', { bubbles: true }));
    assert.equal(endpoint.required, true);
    assert.equal(guideLink().hidden, true);
    assert.equal(hintLink(), null);
  }
  endpoint.value = 'https://enterprise.example.test';
  endpoint.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  select.value = 'internal';
  select.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(endpoint.required, false);
  assert.equal(endpoint.value, '');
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
  await settle(1);
  assert.equal(save.disabled, false);
  assert.equal(row.querySelector('[data-credential-key-link]').getAttribute('href'), 'https://www.codebuddy.ai/profile/keys');
  save.click();
  await settle(6);
  const saved = app.router.calls.find((call) => call.path === '/api/users/1/credentials');
  assert.deepEqual(saved.body, { codeBuddyApiKey: '', codeBuddyInternetEnvironment: '' });
});

test('CodeBuddy catalog identifies the enterprise source and switching to an official site drops the enterprise URL', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const baseUrl = 'https://enterprise.example.test';
  const credentials = '/api/users/1/credentials';
  const probe = '/api/users/1/cli-models/probe';
  app.router.post(probe, ({ body }) => body.connectOnly ? { connected: true } : {
    models: [{ id: 'tenant-model', name: 'Tenant model' }], source: 'enterprise',
  });
  app.router.put(credentials, { id: 1, codeBuddyApiKeyConfigured: true, codeBuddyInternetEnvironment: 'ioa' });
  app.evaluate(`
    state.currentUser={...state.data.users[0],id:1,isGuest:false,codeBuddyApiKeyConfigured:true,codeBuddyInternetEnvironment:'selfhosted',codeBuddyBaseUrl:${JSON.stringify(baseUrl)}};
    state.data.users[0]=state.currentUser;
    renderPersonalSettings();
  `);
  const row = app.document.querySelector('[data-credential-row="codeBuddyApiKey"]');
  row.querySelector('.credential-row-main').click();
  const select = row.querySelector('select[name="extra"]');
  const endpoint = row.querySelector('[name="baseUrl"]');
  assert.equal(endpoint.value, baseUrl);
  assert.match(row.querySelector('[data-catalog-empty-detail]').textContent, /企业服务发布的模型/);
  row.querySelector('[data-catalog-act="probe"]').click();
  await settle(6);
  assert.match(row.querySelector('[data-catalog-probe]').textContent, /来自企业服务/);
  select.value = 'ioa';
  select.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  await settle(1);
  assert.equal(endpoint.value, '');
  row.querySelector('[data-catalog-act="connection"]').click();
  await settle(6);
  assert.deepEqual(app.router.calls.findLast((call) => call.path === probe)?.body, {
    engine: 'codebuddy', apiKey: '', environment: 'ioa', baseUrl: '', connectOnly: true,
  });
  row.querySelector('[data-credential-act="save"]').click();
  await settle(6);
  assert.deepEqual(app.router.calls.find((call) => call.path === credentials)?.body, {
    codeBuddyApiKey: '', codeBuddyInternetEnvironment: 'ioa', codeBuddyBaseUrl: '',
  });
});

test('CodeBuddy enterprise catalog outage points to manual model entry', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.post('/api/users/1/cli-models/probe', {
    code: 'enterprise_catalog_unavailable',
    error: 'The enterprise configuration endpoint returned HTTP 503',
  });
  app.evaluate(`
    state.currentUser={...state.data.users[0],id:1,isGuest:false,codeBuddyApiKeyConfigured:true,codeBuddyInternetEnvironment:'selfhosted',codeBuddyBaseUrl:'https://enterprise.example.test'};
    state.data.users[0]=state.currentUser;
    renderPersonalSettings();
  `);
  const row = app.document.querySelector('[data-credential-row="codeBuddyApiKey"]');
  row.querySelector('.credential-row-main').click();
  assert.match(row.querySelector('[data-credential-env-hint]').textContent, /platform server runs the connection test/);
  row.querySelector('[data-catalog-act="probe"]').click();
  await settle(6);
  assert.match(row.querySelector('[data-catalog-probe]').textContent, /Use Add model to enter a model ID/);
  row.querySelector('[data-catalog-act="add"]').click();
  assert.equal(app.document.activeElement.dataset.catalogField, 'id');
});

test('English CodeBuddy setup translates server-side credential errors', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const translate = await readFile(path.join(WEB_ROOT, 'i18n.js'), 'utf8');
  let response;
  app.router.post('/api/users/1/cli-models/probe', () => response);
  app.evaluate(`
    state.currentUser={...state.data.users[0],id:1,isGuest:false,codeBuddyApiKeyConfigured:true,codeBuddyInternetEnvironment:'selfhosted',codeBuddyBaseUrl:'https://enterprise.example.test'};
    state.data.users[0]=state.currentUser;
    renderPersonalSettings();
  `);
  const row = app.document.querySelector('[data-credential-row="codeBuddyApiKey"]');
  row.querySelector('.credential-row-main').click();

  const expectProbeError = async (action, code, error, expected) => {
    response = { code, error };
    row.querySelector(`[data-catalog-act="${action}"]`).click();
    await settle(6);
    app.evaluate(translate);
    const panel = row.querySelector('[data-catalog-probe]');
    const message = panel.querySelector('[role="status"], [role="alert"]').textContent;
    assert.ok(message.includes(expected), message);
    assert.doesNotMatch(panel.textContent, /\p{Script=Han}/u);
  };
  const cases = [
    ['connection', 'credential_rejected', 'CodeBuddy 企业服务拒绝了 API Key（HTTP 401）。请核对企业版本、服务地址、密钥和模型权限，再测试连接。', 'rejected the API key (HTTP 401). Check the edition, service URL, API key, and model permissions'],
    ['probe', 'credential_rejected', 'CodeBuddy 企业服务拒绝了 API Key（HTTP 403）。请核对企业版本、服务地址、密钥和模型权限，再测试连接。', 'rejected the API key (HTTP 403). Check the edition, service URL, API key, and model permissions'],
    ['connection', '', 'CodeBuddy 连接测试超时，请检查网络后重试', 'connection test timed out'],
    ['probe', 'enterprise_catalog_unavailable', '无法读取 CodeBuddy 企业模型目录', 'Unable to read the CodeBuddy enterprise model catalog'],
    ['connection', '', '请先填写 CodeBuddy API Key', 'Enter a CodeBuddy API key first'],
  ];
  for (const testCase of cases) await expectProbeError(...testCase);

  const setInput = (name, value) => {
    const field = row.querySelector(`[name="${name}"]`);
    field.value = value;
    field.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  };
  setInput('extra', 'ioa');
  await settle(1);
  setInput('baseUrl', 'https://gateway.example.test/v1');
  await settle(1);
  for (const status of [401, 403]) {
    await expectProbeError('probe', 'credential_rejected',
      `自定义网关拒绝了 CodeBuddy API Key（HTTP ${status}）。请核对网关的 Base URL、密钥和模型权限，再测试连接。`,
      `The custom gateway rejected the CodeBuddy API key (HTTP ${status})`);
  }
  await expectProbeError('probe', '', '服务没有返回可用模型，可以手动添加模型',
    'The service returned no models. You can add models manually.');

  setInput('baseUrl', '');
  await settle(1);
  await expectProbeError('probe', '', 'CodeBuddy CLI 没有返回模型，请检查 CLI 和个人凭据',
    'The CodeBuddy CLI returned no models. Check the CLI and your personal credentials.');
  await expectProbeError('probe', '', 'CodeBuddy（codebuddy）没有安装在当前服务器上。安装后即可在对话里使用。',
    'CodeBuddy (codebuddy) is not installed on this server');
  for (const [value, site, label] of [['', '国际站', 'International'], ['internal', '国内站', 'Mainland China'], ['ioa', 'iOA', 'iOA']]) {
    setInput('extra', value);
    await settle(1);
    for (const status of [401, 403]) {
      const detail = status === 403 ? '拒绝访问，请同时确认 Key 的模型权限' : '鉴权失败';
      const reason = status === 403 ? 'denied access' : 'could not authenticate the API key';
      await expectProbeError('connection', 'credential_rejected',
        `CodeBuddy API Key 在${site}${detail}（HTTP ${status}）。Key 只在签发站点有效。请在个人配置核对站点和密钥，再测试连接。`,
        `The CodeBuddy ${label} site ${reason} (HTTP ${status})`);

      // Shared-key failures occur in chat and runs, outside personal settings.
      const source = `${site}拒绝平台共享 CodeBuddy API Key（HTTP ${status}）。请联系管理员检查签发站点与模型权限。`;
      const shared = app.evaluate(`lfTranslate(${JSON.stringify(source)})`);
      assert.ok(shared.includes(`The ${label} site rejected the shared CodeBuddy API key (HTTP ${status})`), shared);
      assert.doesNotMatch(shared, /\p{Script=Han}/u);
    }
  }

  assert.equal(app.evaluate('lfTranslate("请选择有效的 CodeBuddy 网络环境")'), 'Select a valid CodeBuddy network environment');
  assert.equal(app.evaluate('lfTranslate("Base URL 必须为 HTTP(S) 服务地址，不能包含账号密码、查询参数或片段")'),
    'The Base URL must be an HTTP(S) service URL without a username, password, query, or fragment');
  assert.equal(app.evaluate('lfTranslate("请填写 CodeBuddy 企业服务地址")'), 'Enter the CodeBuddy enterprise service URL');
  assert.equal(app.evaluate('lfTranslate("执行机器需升级至 0.13.6 才能使用 CodeBuddy 企业域")'),
    'Update Runner to 0.13.6 or later to use CodeBuddy enterprise domains');
});

test('switching CodeBuddy from iOA to enterprise requires re-entering the service URL', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const baseUrl = 'https://gateway.example.test/v1';
  const credentials = '/api/users/1/credentials';
  const probe = '/api/users/1/cli-models/probe';
  app.router.post(probe, { connected: true });
  app.router.put(credentials, { id: 1, codeBuddyApiKeyConfigured: true, codeBuddyInternetEnvironment: 'selfhosted', codeBuddyBaseUrl: baseUrl });
  app.evaluate(`
    state.currentUser={...state.data.users[0],id:1,isGuest:false,codeBuddyApiKeyConfigured:true,codeBuddyInternetEnvironment:'ioa',codeBuddyBaseUrl:${JSON.stringify(baseUrl)}};
    state.data.users[0]=state.currentUser;
    renderPersonalSettings();
  `);
  const row = app.document.querySelector('[data-credential-row="codeBuddyApiKey"]');
  row.querySelector('.credential-row-main').click();
  const select = row.querySelector('select[name="extra"]');
  const endpoint = row.querySelector('[name="baseUrl"]');
  const connection = row.querySelector('[data-catalog-act="connection"]');
  const save = row.querySelector('[data-credential-act="save"]');
  assert.equal(endpoint.value, baseUrl);
  select.value = 'selfhosted';
  select.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  await settle(1);
  assert.equal(endpoint.value, '');
  assert.equal(endpoint.required, true);
  assert.match(row.querySelector('[data-credential-hint="baseUrl"]').textContent, /请填写 CodeBuddy 企业服务地址/);
  connection.click();
  save.click();
  await settle(6);
  assert.equal(app.router.calls.some((call) => call.path === probe || call.path === credentials), false);

  endpoint.value = baseUrl;
  endpoint.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  await settle(1);
  connection.click();
  await settle(6);
  assert.deepEqual(app.router.calls.find((call) => call.path === probe)?.body, {
    engine: 'codebuddy', apiKey: '', environment: 'selfhosted', baseUrl, connectOnly: true,
  });
  save.click();
  await settle(6);
  assert.deepEqual(app.router.calls.find((call) => call.path === credentials)?.body, {
    codeBuddyApiKey: '', codeBuddyInternetEnvironment: 'selfhosted', codeBuddyBaseUrl: baseUrl,
  });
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

test('first-use model choices keep all executors and recognize shared access without claiming a saved key', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/assistant/models', {
    engines: [{ id: 'codebuddy', configured: true, personal: false }],
    sponsoredModels: ['shared-example'], models: [{ id: 'shared-example' }],
  });
  await app.evaluate('state.currentUser={id:1};state.data.users=[state.currentUser];renderPersonalSettings()');
  await settle();
  const panel = app.document.querySelector('#credentialPanel');
  assert.equal(panel.querySelector('[data-credential-group]').dataset.credentialGroup, 'model');
  assert.equal(panel.querySelector('[data-credential-add-menu="model"]').options.length - 1,
    app.evaluate("CREDENTIAL_KINDS.filter(k=>k.group==='model').length"));
  assert.match(panel.querySelector('[data-credential-availability]').textContent, /共享 CodeBuddy/);
  assert.equal(panel.querySelector('[data-credential-chat]').hidden, false);
  assert.equal(panel.querySelector('[data-credential-configured-count]').textContent, '尚未保存个人凭据');
  assert.equal(panel.querySelector('[data-credential-defaults]'), null);
  panel.querySelector('[data-credential-start="codexApiKey"]').click();
  const wizard = app.document.querySelector('#credentialWizard');
  assert.equal(wizard.querySelector('h3').textContent, '新增 Codex');
  assert.equal(wizard.querySelector('.credential-gateway').open, false);
  assert.equal(wizard.querySelector('[data-wizard-test]').disabled, true);
  assert.equal(wizard.querySelector('[data-wizard-next]').disabled, true);
});

test('unsaved credentials test the selected endpoint and auth method, invalidate late replies and retry without saving', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const probes = [];
  let resolveFirst;
  app.router.post('/api/users/1/cli-models/probe', ({ body }) => {
    probes.push(body);
    if (probes.length === 1) return new Promise(resolve => { resolveFirst = resolve });
    if (probes.length === 2) return { error: 'HTTP 403' };
    if (body.engine === 'cursor') return { source: 'builtin', models: [{ id: 'example' }] };
    return { connected: true, models: [{ id: 'example' }] };
  });
  await app.evaluate('state.currentUser={id:1};state.data.users=[state.currentUser];renderPersonalSettings();openCredentialWizard("claudeCodeApiKey")');
  const field = selector => app.document.querySelector('#credentialWizard ' + selector);
  const edit = (name, value) => {
    const input = field('[name="' + name + '"]');
    input.value = value;
    input.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  };
  const testConnection = () => field('[data-wizard-test]').click();
  const status = () => field('[data-wizard-test-result]');
  field('.credential-gateway summary').click();
  edit('extra', 'https://gateway.example.test');
  edit('authMode', 'bearer');
  edit('secret', 'token-one');
  testConnection();
  assert.equal(field('[data-wizard-test]').disabled, true);
  assert.deepEqual(probes[0], { engine: 'claude-code', apiKey: 'token-one', baseUrl: 'https://gateway.example.test',
    claudeCodeAuthMode: 'bearer', connectOnly: true });
  edit('secret', 'token-two');
  resolveFirst({ connected: true });
  await settle();
  assert.equal(status().hidden, true);
  testConnection();
  await settle();
  assert.match(status().textContent, /403/);
  assert.match(field('[data-wizard-test]').textContent, /重试/);
  testConnection();
  await settle();
  assert.match(status().textContent, /连接成功.*1 个模型/);
  assert.equal(probes[2].apiKey, 'token-two');
  app.evaluate('openCredentialWizard("agentCli.opencode")');
  edit('secret', 'token-three');
  assert.equal(field('[data-wizard-test]').disabled, true);
  edit('protocol', 'messages');
  edit('extra', 'https://gateway.example.test/messages');
  testConnection();
  await settle();
  assert.deepEqual(probes[3], { engine: 'opencode', apiKey: 'token-three', baseUrl: 'https://gateway.example.test/messages',
    protocol: 'messages', connectOnly: true });
  app.evaluate('openCredentialWizard("agentCli.cursor")');
  edit('secret', 'token-four');
  testConnection();
  await settle();
  assert.match(status().textContent, /内置模型/);
  assert.doesNotMatch(status().textContent, /连接成功/);
  assert.equal(app.router.calls.filter(call => call.method === 'PUT').length, 0);
});

test('a timed-out catalog can be retried without losing an open edit, and a stale response cannot replace defaults', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const endpoint = '/api/assistant/models';
  const catalog = {
    engines: [{ id: 'codex', name: 'Codex', credential: 'codexApiKey', personal: true }],
    models: [{ id: 'codex:example', name: 'Example', engine: 'codex' }],
    preferences: { executor: 'codex', model: 'example' },
  };
  let releaseOld;
  app.router.get(endpoint, () => new Promise(resolve => { releaseOld = resolve }));
  await app.evaluate('state.currentUser={id:1,codexApiKeyConfigured:true};state.data.users=[state.currentUser];renderPersonalSettings()');
  app.router.get(endpoint, ({ options }) => new Promise((resolve, reject) => {
    options.signal.addEventListener('abort', () => reject(new Error('aborted')), { once: true });
  }));
  app.evaluate('const realTimer=window.setTimeout;window.setTimeout=(fn,ms,...args)=>realTimer(fn,ms===15000?1:ms,...args);renderCredentialPanel()');
  await settle(6);
  const find = selector => app.document.querySelector('#credentialPanel ' + selector);
  assert.match(find('.credential-default-status').textContent, /超时/);
  find('[data-credential-row="codexApiKey"] .credential-row-main').click();
  find('input[name="secret"]').value = 'draft';
  app.router.get(endpoint, catalog);
  find('[data-credential-retry]').click();
  await settle();
  assert.equal(find('input[name="secret"]').value, 'draft');
  assert.equal(find('[name="model"]').value, 'codex:example');
  releaseOld({ ...catalog, preferences: { executor: 'codex', model: 'stale' } });
  await settle();
  assert.equal(app.evaluate('state.data.assistantDefaults.model'), 'example');
  assert.equal(find('[data-credential-retry]'), null);
  assert.ok(app.router.calls.some(call => call.path === endpoint && call.search === '?refresh=1'));
});
