import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const EXPECTED = {
  vi: { mode: 'Phương thức xác thực', secret: 'Khóa hoặc token', placeholder: 'Nhập API Key hoặc token', invalid: 'Vui lòng nhập Bearer Token hợp lệ.', intro: 'OmniRoute' },
  en: { mode: 'Authentication method', secret: 'Key or token', placeholder: 'Enter an API key or token', invalid: 'Enter a valid Bearer token.', intro: 'Bearer Token' },
  zh: { mode: '认证方式', secret: '密钥或令牌', placeholder: '请输入 API Key 或 Token', invalid: '请输入有效的 Bearer Token', intro: 'Bearer Token' },
};

for (const [lang, expected] of Object.entries(EXPECTED)) {
  test(`Claude gateway credential wizard keeps authentication modes, guidance and validation localized in ${lang}`, async (t) => {
    const app = await loadApp({ lang });
    t.after(app.close);
    app.evaluate("state.data.users[0].id=1;state.currentUser={...state.data.users[0],id:1,isGuest:false};state.data.users[0]=state.currentUser;renderPersonalSettings()");
    app.evaluate("openCredentialWizard('claudeCodeApiKey')");
    await settle(3);
    const root = app.document.querySelector('#credentialWizard');
    const mode = root.querySelector('select[name="authMode"]');
    assert.ok(mode, 'real wizard exposes the Claude authentication selector');
    assert.equal(mode.closest('label').querySelector('span').textContent, expected.mode);
    assert.equal(mode.value, 'api-key');
    assert.deepEqual([...mode.options].map(option => option.value), ['api-key', 'bearer']);
    assert.match([...mode.options].map(option => option.textContent).join(' '), /Bearer Token \(Authorization: Bearer\)/);
    const secret = root.querySelector('#credentialWizardSecret');
    assert.ok(secret);
    assert.equal(secret.placeholder, expected.placeholder);
    assert.match(secret.closest('label').querySelector('span').textContent, new RegExp(expected.secret));
    const guide = root.querySelector('.credential-guide')?.textContent || '';
    assert.match(guide, new RegExp(expected.intro), 'platform steps retain gateway/auth explanations');
    if (lang === 'vi') assert.match(guide, /localhost.*container|container.*localhost/);
    mode.value = 'bearer';
    mode.dispatchEvent(new app.window.Event('input', { bubbles: true }));
    assert.equal(app.evaluate('credentialWizard.authMode'), 'bearer');
    assert.equal(app.evaluate("credentialSecretError(credentialKind('claudeCodeApiKey'), 'Bearer ', 'bearer')"), expected.invalid);
    assert.equal(app.evaluate("credentialSecretError(credentialKind('claudeCodeApiKey'), 'fixture-token', 'bearer')"), '');
  });
}

for (const lang of Object.keys(EXPECTED)) {
  test(`Claude inline editor rehydrates persisted bearer versus API-key mode without exposing a secret in ${lang}`, async (t) => {
    const app = await loadApp({ lang });
    t.after(app.close);
    app.evaluate(`
      state.data.users[0]={...state.data.users[0],id:1,isGuest:false,claudeCodeApiKeyConfigured:true,claudeCodeAuthMode:'bearer',claudeCodeBaseUrl:'https://gateway.example/anthropic'};
      state.currentUser=state.data.users[0];
      renderPersonalSettings();
    `);
    const row = () => app.document.querySelector('[data-credential-row="claudeCodeApiKey"]');
    assert.match(row().querySelector('.credential-row-who small').textContent, /^Bearer Token/);
    row().querySelector('.credential-row-main').click();
    assert.equal(row().querySelector('select[name="authMode"]').value, 'bearer');
    assert.equal(row().querySelector('input[name="secret"]').value, '', 'GET does not reveal stored credentials');
    app.evaluate(`
      state.data.users[0]={...state.data.users[0],claudeCodeAuthMode:'api-key'};
      state.currentUser=state.data.users[0];
      renderPersonalSettings();
    `);
    assert.match(row().querySelector('.credential-row-who small').textContent, /^API Key/);
    row().querySelector('.credential-row-main').click();
    assert.equal(row().querySelector('select[name="authMode"]').value, 'api-key');
    assert.equal(row().querySelector('input[name="secret"]').value, '');
  });
}
