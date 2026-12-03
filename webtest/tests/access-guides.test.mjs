import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { loadApp, settle } from '../lib/load-app.mjs';

test('token management renders CLI-agnostic MCP prompt, standing setup card, and credential hints', async (t) => {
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
    state.revealedToken='tok-secret';
    state.accessTokensStatus='ready';state.accessTokens=[];
    switchView('guide');
  `);
  const body = app.document.querySelector('#accessBody');
  assert.match(body.textContent, /访问密钥已创建/);
  assert.match(body.textContent, /我的访问密钥/);
  assert.doesNotMatch(body.textContent, /Token/);
  assert.match(body.textContent, /连接 LoopForge 平台 MCP/);
  assert.match(body.querySelector('[data-copy-mcp-prompt]').textContent, /复制 MCP 接入提示词/);
  assert.equal(body.querySelector('[data-revealed-client]'), null, 'CLI picker must not be rendered');
  assert.equal(body.querySelector('.token-client-picker'), null, 'client selector must not be rendered');
  assert.match(body.querySelector('#token-paste-hint').textContent, /粘贴到你的 AI CLI 对话中并发送/);
  assert.equal(body.querySelector('[data-access-tab]'), null, '访问密钥 has no MCP/能力/API tabs');
  const promptWithSecret = app.evaluate(`accessMcpAgentPrompt('http://x','abc')`);
  assert.match(promptWithSecret, /ENDPOINT: http:\/\/x\/mcp/);
  assert.match(promptWithSecret, /API_TOKEN: abc/);
  assert.match(promptWithSecret, /Bearer abc/);
  assert.doesNotMatch(promptWithSecret, /mcp-setup\.txt/);
  assert.doesNotMatch(promptWithSecret, /Cursor|Claude Code|CodeBuddy|Codex/);
  const promptPlaceholder = app.evaluate(`accessMcpAgentPrompt('http://x','')`);
  assert.match(promptPlaceholder, /ENDPOINT: http:\/\/x\/mcp/);
  assert.match(promptPlaceholder, /API_TOKEN: <API_TOKEN>/);
  assert.match(promptPlaceholder, /占位符/);
  assert.equal(app.evaluate(`credentialHint('工蜂 Authentication failed，需由责任人处理').field`), 'gitToken');
  assert.match(app.evaluate(`credentialActionHTML('CodeBuddy API Key 被拒绝')`), /codeBuddyApiKey/);

  for (const [id, label] of Object.entries({cursor:'Cursor CLI', opencode:'OpenCode', agy:'Antigravity', kimi:'Kimi Code', pi:'Pi', dsh:'DeepSeek Harness', zcode:'ZCode'})) {
    assert.equal(app.evaluate(`credentialHint('${label} 拒绝了你的 API Key（401/403）').field`), 'agentCli.' + id);
  }
  assert.equal(app.evaluate("credentialHint('平台共享 CodeBuddy 支持以下模型（flash）。使用其他模型时，请选择已配置个人凭据的执行器').field"), 'executors');
  assert.equal(app.evaluate("credentialHint('拒绝了你的 API Key')"), null);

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

const HAN = /[㐀-鿿]/;
const ATTRS = ['placeholder', 'title', 'aria-label', 'data-tip', 'data-tooltip'];
const SKIP_TAGS = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'CODE', 'PRE', 'NOSCRIPT']);

function leftoverChinese(window, root) {
  const left = [];
  for (const el of [root, ...root.querySelectorAll('*')]) {
    if (SKIP_TAGS.has(el.tagName) || el.closest('[data-i18n-skip]')) continue;
    for (const node of el.childNodes) {
      if (node.nodeType === 3 && HAN.test(window.lfTranslate(node.nodeValue))) left.push(node.nodeValue.trim());
    }
    for (const name of ATTRS) {
      const value = el.getAttribute(name);
      if (value && HAN.test(window.lfTranslate(value))) left.push(`${name}="${value}"`);
    }
  }
  return left;
}

test('personal token UI shows standing MCP prompt, key selector, and translates in English', async (t) => {
  const app = await loadApp({ lang: 'en', origin: 'https://studio.example' });
  t.after(app.close);
  Object.defineProperty(app.window, 'isSecureContext', { value: true });
  let copied;
  app.window.navigator.clipboard.writeText = async value => { copied = value; };
  const legacyToken = {
    id: 'token-legacy',
    name: 'Legacy Cursor',
    prefix: 'af_old',
    retrievable: false,
    createdAt: '2026-10-19T10:00:00Z',
    expiresAt: '2099-01-01T00:00:00Z',
    revokedAt: null,
  };
  const token = {
    id: 'token-1',
    name: 'Cursor',
    prefix: 'af_',
    retrievable: true,
    createdAt: '2026-10-20T10:00:00Z',
    expiresAt: '2099-01-01T00:00:00Z',
    revokedAt: null,
  };
  const token2 = {
    id: 'token-2',
    name: 'Codex',
    prefix: 'af_2',
    retrievable: true,
    createdAt: '2026-10-21T10:00:00Z',
    expiresAt: '2099-01-01T00:00:00Z',
    revokedAt: null,
  };
  app.router.post('/api/auth/tokens', { token: 'af_secret', metadata: { id: 'token-3', retrievable: true } });
  app.router.post('/api/auth/tokens/token-1/reveal', { token: 'af_revealed_1' });
  app.router.post('/api/auth/tokens/token-2/reveal', { token: 'af_revealed_2' });
  app.router.get('/api/auth/tokens', [token]);
  app.router.delete('/api/auth/tokens/token-1', { ok: true });
  app.evaluate(`
    state.currentUser={id:1,loginName:'alice',isGuest:false};
    state.accessTokensStatus='ready';state.accessTokens=[];
    switchView('guide');
  `);
  await settle(2);
  const body = app.document.querySelector('#accessBody');
  assert.ok(body.querySelector('.token-reveal'), 'MCP setup card is visible even with zero keys');
  assert.ok(body.querySelector('img[src="/favicon.svg?v=2"]'), 'uses the updated LoopForge logo');
  assert.equal(body.querySelector('img[src*="loopforge-logo.png"]'), null, 'legacy PNG logo is removed');
  assert.equal(body.querySelector('[data-mcp-token-select]'), null, 'key selector is omitted when zero keys exist');
  assert.deepEqual(leftoverChinese(app.window, body), [], 'English mode leaves no untranslated Chinese copy with zero keys');

  // Legacy keys without sealed plaintext stay visible as disabled entries in the selector.
  app.evaluate(`state.accessTokens=${JSON.stringify([legacyToken])};renderAccessTokens();`);
  await settle(2);
  const legacySelect = body.querySelector('[data-mcp-token-select]');
  assert.ok(legacySelect, 'selector renders when an active legacy key exists');
  assert.equal(legacySelect.options.length, 2);
  assert.equal(legacySelect.value, '');
  assert.equal(legacySelect.options[0].disabled, true);
  assert.equal(legacySelect.options[1].value, 'token-legacy');
  assert.equal(legacySelect.options[1].disabled, true);
  assert.equal(body.querySelector('[data-copy-token-prompt="token-legacy"]'), null, 'legacy key row hides prompt copy action');
  assert.deepEqual(leftoverChinese(app.window, body), [], 'English mode leaves no untranslated Chinese copy for legacy keys');
  body.querySelector('[data-copy-mcp-prompt]').click();
  await settle(2);
  assert.match(copied, /ENDPOINT: https:\/\/studio\.example\/mcp/);
  assert.match(copied, /API_TOKEN: <API_TOKEN>/);
  assert.match(copied, /placeholder/);
  assert.doesNotMatch(copied, /[㐀-鿿]/, 'English mode prompt has no Chinese text');

  // Selecting an existing retrievable key reveals and copies the ready-to-paste prompt.
  app.evaluate(`state.accessTokens=${JSON.stringify([token2, token, legacyToken])};renderAccessTokens();`);
  await settle(2);
  assert.ok(body.querySelector('.token-reveal'), 'MCP setup card is visible with existing keys');
  assert.ok(body.querySelector('[data-copy-mcp-prompt]'), 'standing setup card exposes copy MCP prompt button');
  assert.ok(body.querySelector('[data-copy-token-prompt="token-1"]'), 'selectable key row exposes copy prompt button');
  assert.deepEqual(leftoverChinese(app.window, body), [], 'English mode leaves no untranslated Chinese copy with selectable keys');
  const tokenSelect = body.querySelector('[data-mcp-token-select]');
  assert.equal(tokenSelect.value, 'token-2', 'newest selectable key is chosen by default');
  tokenSelect.value = 'token-1';
  tokenSelect.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  body.querySelector('[data-copy-mcp-prompt]').click();
  await settle(6);
  assert.match(copied, /API_TOKEN: af_revealed_1/);
  assert.match(copied, /Authorization: Bearer af_revealed_1/);
  assert.doesNotMatch(copied, /[㐀-鿿]/, 'English mode selected-key prompt has no Chinese text');

  // Row-level prompt copy reveals and copies that specific key.
  body.querySelector('[data-copy-token-prompt="token-2"]').click();
  await settle(6);
  assert.match(copied, /API_TOKEN: af_revealed_2/);
  assert.match(copied, /Authorization: Bearer af_revealed_2/);

  const form = app.document.querySelector('#accessTokenForm');
  assert.deepEqual(Array.from(form.elements.expiresInDays.options, option => option.textContent),
    ['30 days', '90 days', '180 days', '365 days']);
  form.elements.name.value = 'Automation';
  form.elements.expiresInDays.value = '180';
  app.evaluate(`renderAll()`);
  const repaintedForm = app.document.querySelector('#accessTokenForm');
  assert.equal(repaintedForm.elements.name.value, 'Automation');
  assert.equal(repaintedForm.elements.expiresInDays.value, '180');
  assert.equal(app.document.querySelector('[data-mcp-token-select]').value, 'token-2');
  repaintedForm.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(8);
  const create = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/auth/tokens');
  assert.deepEqual(create.body, { name: 'Automation', expiresInDays: 180 });
  assert.equal(app.evaluate(`state.revealedToken`), 'af_secret');
  app.evaluate(`renderAccessTokens()`);
  await settle(2);
  assert.deepEqual(leftoverChinese(app.window, body), [], 'English mode leaves no untranslated Chinese copy in revealed state');
  const details = app.document.querySelector('.token-key-info');
  assert.equal(details.open, false);
  details.querySelector('summary').click();
  assert.equal(details.open, true);
  assert.equal(details.querySelector('code').textContent, 'af_secret');
  assert.ok(app.document.querySelector('#accessBody [data-copy-mcp-prompt]'), 'the one-time reveal offers the MCP prompt');
  const createMore = app.document.querySelector('.token-create-more');
  assert.equal(createMore.open, false);
  createMore.querySelector('summary').click();
  assert.equal(createMore.open, true);
  assert.ok(createMore.contains(app.document.querySelector('#accessTokenForm')));

  app.document.querySelector('[data-close-revealed]').click();
  assert.equal(app.evaluate('state.revealedToken'), '');
  assert.ok(app.document.querySelector('.token-reveal'), 'standing MCP setup card remains visible after hiding the one-time key');
  assert.equal(app.document.querySelector('.token-reveal [data-close-revealed]'), null);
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

test('MCP setup button copies HTTPS endpoint and new key without distinguishing CLIs', async (t) => {
  const app = await loadApp({ origin: 'https://studio.example' });
  t.after(app.close);
  Object.defineProperty(app.window, 'isSecureContext', { value: true });
  let copied;
  app.window.navigator.clipboard.writeText = async value => { copied = value; };
  app.router.post('/api/auth/tokens', { token: 'af_live_secret', metadata: { id: 'tok-live' } });
  app.router.get('/api/auth/tokens', []);
  app.evaluate(`
    window.__AGENTFLOW_APP_DOMAIN__='studio.example';
    state.currentUser={id:1,loginName:'alice',isGuest:false};
    state.accessTokensStatus='ready';state.accessTokens=[];state.revealedToken='';
    switchView('guide');
  `);
  assert.equal(app.evaluate('getPublicBaseURL()'), 'https://studio.example');

  // Visible even when there are zero keys yet, using <API_TOKEN> placeholder.
  assert.ok(app.document.querySelector('[data-copy-mcp-prompt]'));
  assert.equal(app.document.querySelector('[data-mcp-token-select]'), null, 'key selector hidden when activeCount is 0');
  app.document.querySelector('[data-copy-endpoint]').click();
  assert.equal(copied, 'https://studio.example/mcp');
  app.document.querySelector('[data-copy-mcp-prompt]').click();
  await settle(2);
  assert.match(copied, /ENDPOINT: https:\/\/studio\.example\/mcp/);
  assert.match(copied, /API_TOKEN: <API_TOKEN>/);
  assert.doesNotMatch(copied, /http:\/\/studio\.example/);

  const form = app.document.querySelector('#accessTokenForm');
  form.elements.name.value = 'Automation';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(8);
  assert.equal(app.evaluate(`state.revealedToken`), 'af_live_secret');
  app.document.querySelector('[data-copy-mcp-prompt]').click();
  await settle(2);
  assert.match(copied, /API_TOKEN: af_live_secret/);
  assert.match(copied, /Authorization: Bearer af_live_secret/);
  assert.match(copied, /ENDPOINT: https:\/\/studio\.example\/mcp/);
  assert.match(copied, /tools\/list/);
  assert.doesNotMatch(copied, /mcp-setup\.txt/);
  assert.doesNotMatch(copied, /Cursor|Claude Code|CodeBuddy|Codex/);
  assert.doesNotMatch(copied, /http:\/\/studio\.example/);

  app.document.querySelector('.token-key-info summary').click();
  app.document.querySelector('[data-copy-revealed]').click();
  assert.equal(copied, 'af_live_secret');

  // Revoking the newly created token clears its one-time reveal.
  app.router.get('/api/auth/tokens', [{ id: 'tok-live', name: 'Automation', prefix: 'af_', retrievable: true, createdAt: '2026-10-20T10:00:00Z' }]);
  app.router.delete('/api/auth/tokens/tok-live', { ok: true });
  await app.evaluate(`loadAccessTokens()`);
  await settle(2);
  app.document.querySelector('[data-revoke-token="tok-live"]').click();
  await settle(2);
  app.document.querySelector('#confirmOkBtn').click();
  await settle(8);
  assert.equal(app.evaluate('state.revealedToken'), '');
});

test('leaving 访问密钥 clears cached revealed token secrets', async (t) => {
  const app = await loadApp({ origin: 'https://studio.example' });
  t.after(app.close);
  Object.defineProperty(app.window, 'isSecureContext', { value: true });
  let copied;
  app.window.navigator.clipboard.writeText = async value => { copied = value; };
  app.router.post('/api/auth/tokens/t1/reveal', { token: 'af_temp_only' });
  app.evaluate(`
    state.currentUser={id:1,loginName:'alice',isGuest:false};
    state.accessTokensStatus='ready';
    state.accessTokens=[{id:'t1',name:'Key 1',prefix:'af_',retrievable:true,createdAt:'2026-10-20T10:00:00Z'}];
    switchView('guide');
  `);
  const revealCalls = () => app.router.calls.filter(c => c.method === 'POST' && c.path === '/api/auth/tokens/t1/reveal').length;
  app.document.querySelector('[data-copy-mcp-prompt]').click();
  await settle(6);
  assert.equal(revealCalls(), 1);
  assert.match(copied, /API_TOKEN: af_temp_only/);

  // Re-copying on the same page reuses the in-memory session cache.
  app.document.querySelector('[data-copy-mcp-prompt]').click();
  await settle(4);
  assert.equal(revealCalls(), 1);

  // Leaving 访问密钥 clears the in-memory secret cache so returning reveals fresh.
  app.evaluate(`switchView('bots');switchView('guide');`);
  await settle(4);
  app.document.querySelector('[data-copy-mcp-prompt]').click();
  await settle(6);
  assert.equal(revealCalls(), 2);
});

test('embedded mcp-setup.txt keeps static documentation intact', async () => {
  const guide = await readFile(new URL('../../web/mcp-setup.txt', import.meta.url), 'utf8');
  assert.match(guide, /Streamable HTTP/);
  assert.match(guide, /tools\/list/);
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

test('a run credentialIssue picks the page that fixes it', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.authRequired=true;
    state.currentUser={id:8,loginName:'alice',isGuest:false};
    state.data.users=[{id:8,loginName:'alice'},{id:2,loginName:'owner'}];
    state.data.repositories=[{id:'repo-gh',projectId:'project-1',name:'acme',provider:'github',
      gongfengProjectId:'github:acme/api',webUrl:'https://github.com/acme/api'}];
  `);
  const target = (issue, text = '') =>
    app.evaluate(`credentialIssueTarget(${JSON.stringify(issue)}, ${JSON.stringify(text)})`);

  const noAccess = { code: 'no_access', host: 'github.com', repoPath: 'acme/api', repositoryId: 'repo-gh', projectId: 'project-1' };
  assert.equal(target(noAccess).field, 'githubRepoAccount');
  assert.equal(target(noAccess).projectId, 'project-1');
  assert.equal(target(noAccess).repositoryId, 'repo-gh');
  // Without the ids the repository page cannot be opened, so 个人配置 takes
  // over instead of letting the button disappear.
  assert.equal(target({ ...noAccess, projectId: '' }).field, 'gitHttpCredentials');
  assert.equal(target({ ...noAccess, repositoryId: '' }).field, 'gitHttpCredentials');
  assert.equal(target({ code: 'no_access' }).field, 'gitHttpCredentials');
  assert.equal(target({ code: 'expired', account: 'GitHub · alice' }, '').field, 'gitHttpCredentials');
  assert.equal(target({ code: 'no_account', repoPath: 'acme/api' }, '').field, 'gitHttpCredentials');
  // An unknown code never guesses: the message rules still apply.
  assert.equal(target({ code: 'mystery' }, '运行责任人未连接可用的 GitHub 账号，无法访问 acme/api').field, 'gitHttpCredentials');
  assert.equal(target(null, 'GitHub 账号 GitHub · alice-corp 无权访问 acme/api').field, 'gitHttpCredentials');
  assert.equal(target(null, 'git clone: exit status 128: Authentication failed').field, 'gitToken');

  const action = app.evaluate(`credentialActionHTML('GitHub 账号 GitHub · alice 无权访问 acme/api', ${JSON.stringify(noAccess)})`);
  assert.match(action, /data-goto-credential="githubRepoAccount"/);
  assert.match(action, /data-goto-project="project-1"/);
  assert.match(action, /data-goto-repository="repo-gh"/);
  assert.match(action, /去配置 我的账号/);

  // A no_access issue without the ids still gets a button: 个人配置.
  const degraded = app.evaluate(`credentialActionHTML('', ${JSON.stringify({ code: 'no_access' })})`);
  assert.match(degraded, /data-goto-credential="gitHttpCredentials"/);
  assert.match(degraded, /去配置 Git 访问令牌/);

  // Only the responsible user can fix the account; others see the note alone.
  const others = app.evaluate(`credentialActionHTML('运行责任人未连接可用的 GitHub 账号', null, {executionContext:{responsibleUserId:2}})`);
  assert.doesNotMatch(others, /<button/);
  assert.match(others, /需由责任人本人在个人配置中配置/);
  const mine = app.evaluate(`credentialActionHTML('运行责任人未连接可用的 GitHub 账号', null, {executionContext:{responsibleUserId:8}})`);
  assert.match(mine, /data-goto-credential="gitHttpCredentials"/);
  assert.doesNotMatch(mine, /需由责任人本人在个人配置中配置/);
  // Runs without a responsible user keep the historical text-based note.
  assert.match(app.evaluate(`credentialActionHTML('项目责任人未配置工蜂 Git Token')`), /需由责任人本人在个人配置中配置/);
  assert.equal(app.evaluate(`credentialActionHTML('没有任何凭据线索的失败')`), '');

  // Clicking the button lands on the repository's 我的账号.
  app.evaluate(`document.body.insertAdjacentHTML('beforeend', credentialActionHTML('x', ${JSON.stringify(noAccess)}))`);
  app.router.get('/api/users/8/git-http-credentials', []);
  app.router.get('/api/users/8/git-repository-accounts', []);
  app.document.querySelector('[data-goto-credential="githubRepoAccount"]').click();
  await settle(10);
  assert.equal(app.evaluate('location.hash'), '#/projects/project-1/repos');
  const dialog = app.document.querySelector('#repoAccountDialog');
  assert.ok(dialog, 'the repository account dialog opens for the addressed repository');
  assert.match(dialog.querySelector('[data-repo-account-repo]').textContent, /acme\/api/);
});
