import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { loadApp, settle } from '../lib/load-app.mjs';

test('global search finds a requirement by its displayed key after a cold start', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/issues', [{id:'refund', projectId:'support', number:17, title:'Refund handoff'}]);
  app.evaluate(`state.data.projects=[{id:'support',key:'CARE'}];state.data.issues=[];state.issueSnapshotReady=false;openCommandPalette()`);
  app.document.querySelector('#commandSearch').value = 'care-17';
  app.evaluate('renderCommandResults()');
  await settle(5);
  const result = app.document.querySelector('#commandResults button');
  assert.match(result.textContent, /Refund handoff/);
  assert.match(result.textContent, /CARE-17/);
});

test('opening a search result keeps its project and requirement in the URL until the drawer closes', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const issue = { id: 'handoff', projectId: 'night', number: 3, title: 'Shift report' };
  app.router.get('/api/issues/handoff', { issue, comments: [] });
  app.evaluate(`state.data.projects=[{id:'night',name:'Night',key:'NT'}];state.projectFilter='previous'`);
  await app.evaluate(`openCommandIssue(${JSON.stringify(issue)})`);
  assert.equal(app.evaluate('state.projectFilter'), 'night');
  assert.equal(app.evaluate('location.hash'), '#/issues');
  assert.equal(app.evaluate("new URL(location.href).searchParams.get('issueId')"), 'handoff');
  app.evaluate('closeIssueDrawer()');
  assert.equal(app.evaluate("new URL(location.href).searchParams.has('issueId')"), false);
});

test('token management renders client specs, revealed prompts, and credential hints', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/users/1/git-http-credentials', [{id:'github',host:'github.com'}]);
  app.router.delete('/api/users/1/git-http-credentials/github', []);
  app.router.put('/api/users/1/credentials', {
    id: 1, loginName: 'alice', chineseName: 'Alice', isGuest: false,
    gitHubCredentialConfigured: true, codeBuddyApiKeyConfigured: true,
  });
  app.router.get('/api/users', [{
    id: 1, loginName: 'alice', chineseName: 'Alice', isGuest: false,
    gitHubCredentialConfigured: true, gitTokenOAuth: true, codeBuddyApiKeyConfigured: true,
  }]);
  app.router.post('/api/users/1/git-token/verify', {
    valid: false, missing: ['write_repository'],
  });
  app.evaluate(`
    state.currentUser={id:1,loginName:'alice',chineseName:'Alice',isGuest:false};
    state.authRequired=true;
    state.accessClient='claude';
    state.revealedToken='tok-secret';
    state.accessTokensStatus='ready';state.accessTokens=[];
    switchView('guide');
  `);
  const body = app.document.querySelector('#accessBody');
  assert.match(body.textContent, /访问密钥已创建/);
  assert.match(body.textContent, /我的访问密钥/);
  assert.doesNotMatch(body.textContent, /Token/);
  assert.match(body.textContent, /Claude Code/);
  assert.match(body.textContent, /连接 LoopForge 平台 MCP/);
  assert.match(body.querySelector('[data-copy-revealed-prompt]').textContent, /复制 MCP 接入提示词/);
  assert.equal(body.querySelector('[data-revealed-client="claude"]').checked, true);
  assert.match(body.querySelector('#token-paste-hint').textContent, /粘贴到你自己的 Claude Code 对话中并发送/);
  assert.equal(body.querySelector('[data-access-tab]'), null, '访问密钥 has no MCP/能力/API tabs');
  const spec = app.evaluate(`accessMcpClientSpec('codex','http://example.test','abc')`);
  assert.match(spec.code, /mcp_servers\.agentflow/);
  assert.match(spec.code, /Bearer abc/);
  assert.match(app.evaluate(`accessMcpAgentPrompt(accessMcpClientSpec('cursor','http://x','abc'),'http://x','abc')`), /禁止使用 fetch/);
  assert.equal(app.evaluate(`credentialHint('工蜂 Authentication failed，需由责任人处理').field`), 'gitToken');
  assert.match(app.evaluate(`credentialActionHTML('CodeBuddy API Key 被拒绝')`), /codeBuddyApiKey/);

  for (const [id, label] of Object.entries({cursor:'Cursor CLI', opencode:'OpenCode', agy:'Antigravity', kimi:'Kimi Code', pi:'Pi', dsh:'DeepSeek Harness', zcode:'ZCode'})) {
    assert.equal(app.evaluate(`credentialHint('${label} 拒绝了你的 API Key（401/403）').field`), 'agentCli.' + id);
  }
  assert.equal(app.evaluate("credentialHint('平台共享 CodeBuddy 支持以下模型（flash）。使用其他模型时，请选择已配置个人凭据的执行器').field"), 'executors');
  assert.equal(app.evaluate("credentialHint('拒绝了你的 API Key')"), null);

  body.querySelector('[data-revealed-client="codex"]').click();
  assert.equal(app.evaluate(`state.accessClient`), 'codex');
  assert.match(body.querySelector('#token-paste-hint').textContent, /粘贴到你自己的 Codex 对话中并发送/);

  const credential = app.evaluate(`({
    pat:credentialSecretError(credentialKind('codexApiKey'),'any-key'),
    url:credentialExtraError(credentialKind('codexApiKey'),'ftp://bad'),
    save:credentialSavePayload(credentialKind('codeBuddyApiKey'),{secret:' ck_x ',extra:'ioa'}),
    clear:credentialClearPayload(credentialKind('codexApiKey')),
    badge:credentialBadgeHTML('err')
  })`);
  assert.equal(credential.pat, '');
  assert.match(credential.url, /http/);
  assert.equal(credential.save.codeBuddyApiKey, 'ck_x');
  assert.equal(credential.clear.codexApiKeyClear, true);
  assert.match(credential.badge, /有错误/);

  app.evaluate(`
    state.data.users=[{...state.currentUser,id:1,gitHubCredentialConfigured:true,codeBuddyApiKeyConfigured:true}];
    state.currentUser=state.data.users[0];
    renderPersonalSettings();
  `);
  await settle(4);
  const panel = app.document.querySelector('#credentialPanel');
  panel.querySelector('[data-credential-row="codeBuddyApiKey"] .credential-row-main').click();
  const secret = panel.querySelector('[data-credential-row="codeBuddyApiKey"] input[name="secret"]');
  secret.value = 'ck_replacement';
  secret.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  panel.querySelector('[data-credential-row="codeBuddyApiKey"] [data-credential-eye]').click();
  assert.equal(secret.type, 'text');
  const save = panel.querySelector('[data-credential-row="codeBuddyApiKey"] [data-credential-act="save"]');
  assert.equal(save.disabled, false);
  save.click();
  await settle(6);
  assert.equal(app.router.calls.find(c => c.path === '/api/users/1/credentials').body.codeBuddyApiKey, 'ck_replacement');
  const configuredRow = app.document.querySelector('[data-credential-row="codeBuddyApiKey"]');
  configuredRow.querySelector('.credential-row-main').click();
  configuredRow.querySelector('[data-credential-act="delete"]').click();
  assert.equal(configuredRow.querySelector('[data-credential-pane="confirm"]').classList.contains('is-off'), false);
  configuredRow.querySelector('[data-credential-act="undelete"]').click();
  const gitRow = app.document.querySelector('[data-credential-row="gitToken"]');
  gitRow.querySelector('.credential-row-main').click();
  const gitSecret = gitRow.querySelector('input[name="secret"]');
  gitSecret.value = 'pat-without-scope';
  gitSecret.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  gitRow.querySelector('[data-credential-act="save"]').click();
  await settle(6);
  assert.match(gitRow.querySelector('[data-git-verify-line]').textContent, /未保存/);
  gitRow.querySelector('[data-credential-act="delete"]').click();
  gitRow.querySelector('[data-credential-act="confirm-delete"]').click();
  await settle(6);
  assert.ok(app.router.calls.some(c => c.method === 'DELETE' && c.path === '/api/users/1/git-http-credentials/github'));
  await app.evaluate(`refreshGongfengGrant()`);
  assert.equal(app.evaluate(`state.data.users[0].gitTokenOAuth`), true);

  app.evaluate(`state.currentUser={isGuest:true,loginName:'guest'};renderUserProfilePopover()`);
  assert.match(app.document.querySelector('#userProfilePopover').textContent, /访客身份/);
  await app.evaluate(`renderPersonalSettings()`);
  assert.match(app.document.querySelector('#personalSettingsContent').textContent, /登录后即可管理自己的 Git Token 和 API Key/);
  app.evaluate(`switchView('guide')`);
  assert.match(body.textContent, /请先登录/);
  app.evaluate(`openCommandPalette()`);
  const commandSearch = app.document.querySelector('#commandSearch');
  commandSearch.value = '项目配置';
  app.evaluate(`renderCommandResults()`);
  assert.match(app.document.querySelector('#commandResults').textContent, /项目配置/);
  app.evaluate(`moveCommandSelection(1);closeCommandPalette()`);
  assert.equal(app.document.querySelector('#commandPalette').hidden, true);

  app.evaluate(`
    state.currentUser={id:1,loginName:'alice',chineseName:'Alice',isGuest:false};
    state.data.users=[{...state.currentUser,gitHubCredentialConfigured:true,codeBuddyApiKeyConfigured:false}];
    renderPersonalSettings();openCredentialWizard('codexApiKey');
  `);
  await settle(3);
  app.router.put('/api/users/1/credentials', { id: 1, codexApiKeyConfigured: true });
  const wizardSecret = app.document.querySelector('#credentialWizard input[name="secret"]');
  wizardSecret.value = 'sk-valid';
  wizardSecret.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  const credentialPuts = () => app.router.calls.filter(call => call.method === 'PUT' && call.path === '/api/users/1/credentials').length;
  const putsBefore = credentialPuts();
  wizardSecret.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true, cancelable: true }));
  wizardSecret.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Enter', keyCode: 229, bubbles: true, cancelable: true }));
  await settle(3);
  assert.equal(credentialPuts(), putsBefore, 'IME Enter does not advance the wizard');
  assert.equal(app.evaluate(`credentialWizard===null`), false);
  wizardSecret.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
  await settle(6);
  assert.equal(credentialPuts(), putsBefore + 1);
  assert.equal(app.evaluate(`credentialWizard===null`), true);

  app.router.post('/api/auth/logout', { ok: true });
  app.evaluate(`renderUserProfilePopover()`);
  app.document.querySelector('#uppLogoutBtn').click();
  await settle(4);
  assert.ok(app.router.calls.some(c => c.method === 'POST' && c.path === '/api/auth/logout'));
});

test('personal token UI creates and revokes tokens through the API', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const token = { id: 'token-1', name: 'Cursor', prefix: 'af_', createdAt: '2026-10-20T10:00:00Z',
    expiresAt: '2099-01-01T00:00:00Z', revokedAt: null };
  app.router.post('/api/auth/tokens', { token: 'af_secret' });
  app.router.get('/api/auth/tokens', [token]);
  app.router.delete('/api/auth/tokens/token-1', { ok: true });
  app.evaluate(`
    state.currentUser={id:1,loginName:'alice',isGuest:false};
    state.accessTokensStatus='ready';state.accessTokens=${JSON.stringify([token])};
    switchView('guide');
  `);
  const form = app.document.querySelector('#accessTokenForm');
  assert.deepEqual(Array.from(form.elements.expiresInDays.options, option => option.textContent),
    ['30 days', '90 days', '180 days', '365 days']);
  form.elements.name.value = 'Automation';
  form.elements.expiresInDays.value = '180';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(8);
  const create = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/auth/tokens');
  assert.deepEqual(create.body, { name: 'Automation', expiresInDays: 180 });
  assert.equal(app.evaluate(`state.revealedToken`), 'af_secret');
  app.evaluate(`renderAccessTokens()`);
  const details = app.document.querySelector('.token-key-info');
  assert.equal(details.open, false);
  details.querySelector('summary').click();
  assert.equal(details.open, true);
  assert.equal(details.querySelector('code').textContent, 'af_secret');
  assert.ok(app.document.querySelector('#accessBody [data-copy-revealed-prompt]'), 'the one-time reveal offers the client prompt');
  const createMore = app.document.querySelector('.token-create-more');
  assert.equal(createMore.open, false);
  createMore.querySelector('summary').click();
  assert.equal(createMore.open, true);
  assert.ok(createMore.contains(app.document.querySelector('#accessTokenForm')));

  app.document.querySelector('[data-close-revealed]').click();
  assert.equal(app.evaluate('state.revealedToken'), '');
  assert.equal(app.document.querySelector('.token-reveal'), null);
  app.document.querySelector('[data-revoke-token="token-1"]').click();
  await settle(2);
  app.document.querySelector('#confirmOkBtn').click();
  await settle(8);
  assert.ok(app.router.calls.some(c => c.method === 'DELETE' && c.path === '/api/auth/tokens/token-1'));
});

test('token-bearing access base never downgrades a secure deployment', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const base = (configured, protocol, host = 'page.example') => app.evaluate(
    `accessPublicBaseURL(${JSON.stringify(configured)}, ${JSON.stringify({ protocol, host })})`);
  // Bare APP_DOMAIN follows the studio page scheme.
  assert.equal(base('studio.example', 'https:'), 'https://studio.example');
  assert.equal(base('studio.example:8443', 'https:'), 'https://studio.example:8443');
  assert.equal(base('studio.example', 'http:'), 'http://studio.example');
  // An explicit https base wins, and an https page upgrades an explicit http base.
  assert.equal(base('https://studio.example/', 'http:'), 'https://studio.example');
  assert.equal(base('https://studio.example/lf/', 'http:'), 'https://studio.example/lf');
  assert.equal(base('http://studio.example', 'https:'), 'https://studio.example');
  assert.equal(base('http://studio.example', 'http:'), 'http://studio.example');
  assert.equal(base('http://studio.example:80', 'https:'), 'https://studio.example');
  assert.equal(base('http://studio.example:443', 'https:'), 'https://studio.example');
  // An explicit http base with its own port is an HTTP-only listener; https on
  // that port would point the token at a port without TLS.
  assert.equal(base('http://studio.example:8080', 'https:'), 'http://studio.example:8080');
  assert.equal(base('http://studio.example:8080/lf/', 'https:'), 'http://studio.example:8080/lf');
  assert.equal(base('https://studio.example:8443', 'https:'), 'https://studio.example:8443');
  // Without a usable configured base, the page origin is used as is.
  assert.equal(base('', 'https:'), 'https://page.example');
  assert.equal(base('', 'http:', '127.0.0.1:8080'), 'http://127.0.0.1:8080');
  assert.equal(base('javascript:alert(1)', 'https:'), 'https://page.example');
  assert.equal(base('ftp://studio.example', 'http:'), 'http://page.example');
});

test('each MCP setup button copies the selected client, HTTPS endpoint and new key', async (t) => {
  const app = await loadApp({ origin: 'https://studio.example' });
  t.after(app.close);
  Object.defineProperty(app.window, 'isSecureContext', { value: true });
  let copied;
  app.window.navigator.clipboard.writeText = async value => { copied = value; };
  app.router.post('/api/auth/tokens', { token: 'af_live_secret' });
  app.router.get('/api/auth/tokens', []);
  app.evaluate(`
    window.__AGENTFLOW_APP_DOMAIN__='studio.example';
    state.currentUser={id:1,loginName:'alice',isGuest:false};
    state.accessTokensStatus='ready';state.accessTokens=[];state.revealedToken='';
    switchView('guide');
  `);
  assert.equal(app.evaluate('getPublicBaseURL()'), 'https://studio.example');
  const form = app.document.querySelector('#accessTokenForm');
  form.elements.name.value = 'Automation';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(8);
  assert.equal(app.evaluate(`state.revealedToken`), 'af_live_secret');
  for (const choice of app.document.querySelectorAll('[data-revealed-client]')) {
    choice.click();
    assert.equal(choice.checked, true);
    app.document.querySelector('[data-copy-revealed-prompt]').click();
    assert.ok(copied.includes(choice.closest('label').textContent.trim()), 'the prompt identifies the selected client');
    assert.match(copied, /API_TOKEN = af_live_secret/);
    assert.match(copied, /ENDPOINT = https:\/\/studio\.example\/mcp/);
    assert.match(copied, /https:\/\/studio\.example\/mcp-setup\.txt/);
    assert.match(copied, /tools\/list/);
    assert.doesNotMatch(copied + app.evaluate(`accessMcpClientSpec('${choice.value}',getPublicBaseURL(),'t').code`), /http:\/\/studio\.example/);
  }
  app.document.querySelector('.token-key-info summary').click();
  app.document.querySelector('[data-copy-revealed]').click();
  assert.equal(copied, 'af_live_secret');
});

test('Cursor and CodeBuddy setup snippets use URL-based remote server configs', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const guide = await readFile(new URL('../../web/mcp-setup.txt', import.meta.url), 'utf8');
  const expected = { mcpServers: { agentflow: {
    url: 'https://studio.example/mcp', headers: { Authorization: 'Bearer <API_TOKEN>' },
  } } };
  for (const client of ['cursor', 'codebuddy']) {
    const spec = app.evaluate(`accessMcpClientSpec('${client}','https://studio.example','<API_TOKEN>')`);
    assert.deepEqual(JSON.parse(spec.code), expected);
    const section = guide.split(`### ${spec.label}\n`)[1].split('\n### ')[0];
    const json = section.match(/```json\n([\s\S]*?)\n```/)[1];
    assert.deepEqual(JSON.parse(json.replace('<ENDPOINT>', expected.mcpServers.agentflow.url)), expected);
  }
});

// renderAll() repaints every page; only the 访问密钥 page may ask for the token
// list, since Bearer sessions get 401 there and would leave it stuck on error.
test('the token list is only fetched once 访问密钥 is opened', async (t) => {
  const app = await loadApp({ hash: '#/bots' });
  t.after(app.close);
  await settle(8);
  const tokenCalls = () => app.router.calls.filter(c => c.method === 'GET' && c.path === '/api/auth/tokens').length;
  app.evaluate(`state.currentUser={id:1,loginName:'alice',isGuest:false};renderAll()`);
  await settle(4);
  assert.equal(tokenCalls(), 0, 'other pages do not fetch the token list');
  assert.equal(app.evaluate(`state.accessTokensStatus`), 'idle');
  app.router.get('/api/auth/tokens', []);
  app.evaluate(`switchView('guide')`);
  await settle(6);
  assert.equal(tokenCalls(), 1, 'opening 访问密钥 loads it');
  assert.equal(app.evaluate(`state.accessTokensStatus`), 'ready');
  app.evaluate(`renderAll()`);
  await settle(4);
  assert.equal(tokenCalls(), 1, 'repaints reuse the loaded list');
});
