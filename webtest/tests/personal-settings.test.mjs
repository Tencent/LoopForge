// Exercise the mounted TSX instead of parsing the old renderer's HTML strings.
import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, chooseOption, settle } from '../lib/load-app.mjs';

const catalog = {
  engines: [
    { id: 'codex', name: 'Codex', credential: 'codexApiKey', personal: true },
    {
      id: 'claude-code',
      name: 'Claude Code',
      credential: 'claudeCodeApiKey',
      personal: true,
      serverMissing: true,
    },
    { id: 'codebuddy', name: 'CodeBuddy', configured: true, personal: false },
  ],
  models: [
    { engine: 'codex', id: 'codex:one', name: 'Example 1', efforts: ['low', 'high'] },
    { engine: 'codex', id: 'codex:two', name: 'Example 2' },
    { engine: 'claude-code', id: 'claude-code:family:three', name: 'Example 3', efforts: ['high', 'max'] },
  ],
  preferences: { executor: 'codex', model: 'one', effort: 'high', approval: 'assisted' },
};
async function settings(t, flags = {}, configure = () => {}) {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/assistant/models', catalog);
  configure(app);
  await app.evaluate(
    `state.currentUser={id:1,codexApiKeyConfigured:true,...${JSON.stringify(flags)}};state.data.users=[state.currentUser];renderPersonalSettings()`,
  );
  await settle();
  const panel = app.document.querySelector('#credentialPanel');
  assert.ok(panel);
  const get = (selector) => panel.querySelector(selector);
  const edit = async (input, value) => {
    input.value = value;
    input.dispatchEvent(new app.window.Event('input', { bubbles: true }));
    await settle(1);
  };
  return { app, panel, get, edit };
}
test('settings owns the active row, keyboard activation, deletion confirmation and menu options', async (t) => {
  const { app, panel, get, edit } = await settings(t, {
    gitHubCredentialConfigured: true,
    codexModels: [{ id: 'one' }, { id: 'two' }],
  });
  assert.equal(panel.querySelectorAll('[data-credential-row]').length, 2);
  assert.equal(panel.querySelectorAll('[data-credential-add-menu]').length, 2);
  assert.equal(panel.querySelectorAll('.credential-editor-form').length, 2);
  assert.equal(panel.querySelectorAll('[data-credential-act="delete"]').length, 2);
  assert.ok(get('[data-credential-add-menu="platform"] option[value="gitToken"]'));
  assert.ok(get('[data-credential-add-menu="model"] option[value="claudeCodeApiKey"]'));
  assert.equal(get('[data-credential-add-menu="model"] option[value="codexApiKey"]'), null);
  assert.ok(get('[data-credential-defaults]'));
  const row = get('[data-credential-row="codexApiKey"]');
  assert.match(row.textContent, /2 个自定义模型/);
  assert.ok(row.querySelector('.has-catalog [data-credential-catalog]'));
  const trigger = row.querySelector('.credential-row-main');
  async function key(key) {
    const e = new app.window.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true });
    trigger.dispatchEvent(e);
    await settle(1);
    assert.ok(e.defaultPrevented);
  }
  await key('Enter');
  assert.ok(row.classList.contains('is-open'));
  const secret = row.querySelector('[name="secret"]');
  await edit(secret, 'fixture-for-closed-editor');
  assert.doesNotMatch(row.innerHTML, /fixture-for-closed-editor/);
  row.querySelector('[data-credential-act="delete"]').click();
  await settle(1);
  assert.ok(row.querySelector('[data-credential-pane="foot"]').hasAttribute('inert'));
  assert.equal(row.querySelector('[data-credential-pane="confirm"]').hasAttribute('inert'), false);
  row.querySelector('[data-credential-act="undelete"]').click();
  await settle(1);
  assert.ok(row.querySelector('[data-credential-pane="confirm"]').hasAttribute('inert'));
  assert.equal(app.router.calls.filter((c) => c.method === 'PUT').length, 0);
  await key(' ');
  assert.equal(secret.value, '');
  assert.equal(trigger.getAttribute('aria-expanded'), 'false');
  chooseOption(get('[data-credential-add-menu="model"]'), 'claudeCodeApiKey');
  await settle(1);
  assert.equal(app.document.querySelectorAll('#credentialWizard').length, 1);
  assert.equal(app.document.querySelector('#credentialWizard h3').textContent, '新增 Claude Code');
});

test('default executor, model, effort and approval reset together and only save explicit changes', async (t) => {
  const { app, get } = await settings(t, { claudeCodeApiKeyConfigured: true });
  const form = get('[data-ai-defaults-form]');
  const { executor, model, effort, approval } = form.elements;
  const pick = async (field, value) => {
    chooseOption(field, value);
    await settle(1);
  };
  assert.equal(executor.options.length, 2, 'shared access does not authorize setting a personal executor');
  assert.deepEqual(
    [executor.value, model.value, effort.value, approval.value],
    ['codex', 'codex:one', 'high', 'assisted'],
  );
  assert.match(get('.credential-runtime-status').textContent, /未安装 CLI/);
  await pick(model, 'codex:two');
  assert.equal(effort.disabled, true);
  assert.equal(effort.value, '');
  await pick(approval, 'auto');
  form.querySelector('[type="reset"]').click();
  await settle();
  assert.deepEqual(
    [executor.value, model.value, effort.value, approval.value],
    ['codex', 'codex:one', 'high', 'assisted'],
  );
  assert.ok(get('[data-default-actions]').hidden);
  await pick(executor, 'claude-code');
  assert.equal(model.value, 'claude-code:family:three');
  await pick(effort, 'max');
  await pick(approval, 'confirm');
  const path = '/api/users/1/credentials';
  app.router.put(path, { error: 'Fixture rejected' }, 400);
  get('[data-save-ai-defaults]').click();
  await settle();
  assert.match(get('[data-default-error]').textContent, /Fixture rejected/);
  assert.equal(effort.value, 'max');
  assert.equal(approval.value, 'confirm');
  assert.equal(app.evaluate('state.data.assistantDefaults.approval'), 'assisted');
  app.router.put(path, { id: 1 });
  get('[data-save-ai-defaults]').click();
  get('[data-save-ai-defaults]').click();
  await settle();
  const writes = app.router.calls.filter((c) => c.method === 'PUT');
  assert.equal(writes.length, 2, 'the failed save is retried once and duplicate submits are ignored');
  assert.deepEqual(writes[1].body, {
    assistantDefaults: { executor: 'claude-code', model: 'family:three', effort: 'max', approval: 'confirm' },
  });
  assert.ok(get('[data-default-actions]').hidden);
  assert.match(get('[data-default-feedback]').textContent, /已保存/);
  assert.equal(
    get('.credential-default-badge').closest('[data-credential-row]').dataset.credentialRow,
    'claudeCodeApiKey',
  );
});

test('a grant refresh preserves an open executor draft and verification shows only the newest result', async (t) => {
  const { app, get, edit } = await settings(t);
  get('.credential-row-main').click();
  const secret = get('[name="secret"]');
  await edit(secret, 'fixture-edit');
  app.router.get('/api/users', [
    { id: 1, codexApiKeyConfigured: true, gitTokenOAuth: true, gitHubCredentialConfigured: true },
  ]);
  app.router.get('/api/users/1/git-token/verify', {
    valid: false,
    missing: ['write_repository'],
    scopes: ['read_repository'],
  });
  await app.evaluate('refreshGongfengGrant()');
  await settle();
  assert.equal(get('[name="secret"]'), secret);
  assert.equal(secret.value, 'fixture-edit');
  const row = get('[data-credential-row="gitToken"]');
  assert.match(row.querySelector('[data-git-detail]').textContent, /工蜂授权/);
  assert.match(row.querySelector('.credential-status').textContent, /有错误/);
  assert.equal(row.querySelector('.credential-status').dataset.tone, 'error');
  assert.ok(row.querySelector('.git-token-verify'));
  assert.match(row.querySelector('.credential-scope.is-miss').textContent, /write_repository/);
  assert.match(
    row.querySelector('[data-git-detail]').textContent,
    /令牌有效但缺少权限 write_repository · 刚刚/,
  );
  assert.ok(row.querySelector('[data-credential-act="replace"]').classList.contains('primary'));
  assert.ok(row.querySelector('[data-credential-pane="form"]').hasAttribute('inert'));
  assert.equal(row.querySelector('.git-token-pat-warning').hidden, false);
  let finish;
  app.router.get(
    '/api/users/1/git-token/verify',
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  const old = app.evaluate('refreshGitTokenStatus()');
  assert.match(row.querySelector('[data-git-detail]').textContent, /read_repository.*校验中/);
  app.router.get('/api/users/1/git-token/verify', { valid: true, scopes: ['current'] });
  await app.evaluate('refreshGitTokenStatus()');
  finish({ valid: false, error: 'stale' });
  await old;
  assert.match(row.textContent, /令牌有效.*current/);
  assert.doesNotMatch(row.textContent, /stale/);
  assert.equal(secret.value, 'fixture-edit');
  app.evaluate('disposePersonalSettings()');
  assert.equal(secret.value, '');
  assert.equal(app.document.querySelector('#credentialPanel'), null);
  assert.equal(app.document.querySelector('.credential-default-panel'), null);
});

test('failed inline save keeps the draft private, allows retry and discards it after success', async (t) => {
  const { app, get, edit, panel } = await settings(t);
  const path = '/api/users/1/credentials';
  get('.credential-row-main').click();
  const secret = get('[name="secret"]');
  await edit(secret, 'fixture-sensitive');
  app.router.put(path, { error: 'Rejected fixture-sensitive' }, 422);
  get('[data-credential-act="save"]').click();
  await settle();
  assert.equal(secret.value, 'fixture-sensitive');
  assert.doesNotMatch(panel.innerHTML, /fixture-sensitive/);
  assert.match(get('.credential-editor [role="alert"]:not(.credential-confirm)').textContent, /Rejected/);
  app.router.put(path, { id: 1, codexApiKeyConfigured: true });
  get('[data-credential-act="save"]').click();
  await settle();
  assert.equal(secret.value, '');
  assert.equal(get('.credential-row-main').getAttribute('aria-expanded'), 'false');
  assert.equal(app.router.calls.filter((c) => c.method === 'PUT').length, 2);
});

test('a timed-out settings write is never replayed and cannot commit a late response', async (t) => {
  const { app, get } = await settings(t);
  const path = '/api/users/1/credentials';
  let finish;
  app.router.put(
    path,
    () =>
      new Promise((resolve) => {
        finish = resolve;
      }),
  );
  app.evaluate(
    'const schedule = window.setTimeout; window.setTimeout = (fn, ms, ...args) => schedule(fn, ms === 15000 ? 1 : ms, ...args)',
  );
  chooseOption(get('[name="approval"]'), 'auto');
  await settle();
  get('[data-save-ai-defaults]').click();
  await settle(8);
  assert.match(get('[data-default-error]').textContent, /请求超时.*刷新/);
  assert.equal(get('[name="approval"]').value, 'auto');
  finish({ id: 1 });
  await settle();
  assert.equal(app.evaluate('state.data.assistantDefaults.approval'), 'assisted');
  assert.equal(app.router.calls.filter((c) => c.method === 'PUT').length, 1);
});

test('switching accounts unmounts the wizard, aborts pending reads and clears unsubmitted fields', async (t) => {
  let old, signal;
  const { app, get, edit } = await settings(t, {}, (app) => {
    app.router.get(
      '/api/assistant/models',
      (call) =>
        new Promise((resolve) => {
          old = resolve;
          signal = call.options.signal;
        }),
    );
  });
  get('.credential-row-main').click();
  const secret = get('[name="secret"]');
  await edit(secret, 'fixture-unsubmitted');
  app.router.get('/api/assistant/models', { engines: [], models: [] });
  await app.evaluate(
    'state.currentUser={id:2};state.data.users=[state.currentUser];renderPersonalSettings()',
  );
  await settle();
  assert.equal(signal.aborted, true);
  assert.equal(secret.value, '');
  assert.equal(secret.isConnected, false);
  old(catalog);
  await settle();
  assert.equal(app.evaluate('state.data.assistantDefaults.executor'), undefined);
  assert.equal(app.document.querySelector('[data-credential-defaults]'), null);
  app.evaluate('openCredentialWizard("codexApiKey")');
  const wizardInput = app.document.querySelector('#credentialWizard [name="secret"]');
  await edit(wizardInput, 'fixture-wizard-draft');
  await app.evaluate('state.currentUser={isGuest:true};renderPersonalSettings()');
  assert.equal(wizardInput.value, '');
  assert.equal(app.document.querySelector('#credentialWizard'), null);
  assert.ok(app.document.querySelector('#settingsLogin'));
});

test('a failed catalog refresh keeps edited defaults visible but blocks stale writes until retry succeeds', async (t) => {
  const { app, get } = await settings(t);
  chooseOption(get('[name="approval"]'), 'confirm');
  await settle();
  app.router.get('/api/assistant/models', { error: 'Unavailable' }, 503);
  app.evaluate('renderCredentialPanel()');
  await settle();
  assert.equal(get('[name="approval"]').value, 'confirm');
  assert.equal(get('[data-save-ai-defaults]').disabled, true);
  get('[data-save-ai-defaults]').click();
  assert.equal(
    app.router.calls.some((call) => call.method === 'PUT'),
    false,
  );
  app.router.get('/api/assistant/models', catalog);
  get('[data-credential-retry]').click();
  await settle();
  assert.equal(get('[name="approval"]').value, 'confirm');
  assert.equal(get('[data-save-ai-defaults]').disabled, false);
});
