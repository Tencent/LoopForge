import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const EXPECTED = {
  vi: { title: 'Đổi tên máy thực thi', label: 'Tên hiển thị', invalid: 'Tên máy thực thi phải có từ 1 đến 120 ký tự và không chứa ký tự điều khiển.', saved: 'Đã đổi tên máy thực thi.', rename: 'Đổi tên' },
  en: { title: 'Rename execution machine', label: 'Display name', invalid: 'Use 1 to 120 characters without control characters', saved: 'Execution machine renamed', rename: 'Rename' },
  zh: { title: '重命名执行机器', label: '显示名称', invalid: '执行机器名称须为 1 到 120 个字符，且不能包含控制字符', saved: '执行机器名称已更新', rename: '重命名' },
};

for (const [lang, expected] of Object.entries(EXPECTED)) {
  test(`owner-only runner rename preserves raw name, accessible labels and API in ${lang}`, async (t) => {
    const app = await loadApp({ lang });
    t.after(app.close);
    const rawName = '需求 <script> — Dữ liệu riêng';
    const machines = [
      { id: 'mine-opaque', name: rawName, ownerUserId: 1, status: 'offline' },
      { id: 'shared-opaque', name: '企业 <b> 原始', ownerUserId: 2, status: 'online' },
    ];
    const endpoint = '/api/runners/mine-opaque/name';
    app.router.get('/api/runners', () => machines);
    app.router.get('/api/runners/default', { platformRunner: { name: '机器 <img>', status: 'online' } });
    app.router.post('/api/runners/bind-codes', { code: 'BIND', expiresAt: '2099-01-01T00:00:00Z' });
    app.router.put(endpoint, ({ body }) => { machines[0].name = body.name; return { name: body.name }; });
    await app.evaluate('state.currentUser={id:1};refreshRunners(true)');
    await settle(3);
    const button = () => app.document.querySelector('[data-runner-rename="mine-opaque"]');
    assert.ok(button(), 'owner has a rename action');
    assert.equal(app.document.querySelector('[data-runner-rename="shared-opaque"]'), null);
    assert.equal(app.document.querySelector('#platformRunnerHost [data-runner-rename]'), null);
    assert.equal(button().getAttribute('aria-label'), `${expected.rename} ${rawName}`);
    assert.equal(button().closest('.runner-card-name').querySelector('b').textContent, rawName);
    assert.equal(button().closest('.runner-card-name').querySelector('script'), null);
    button().click();
    assert.equal(app.document.querySelector('#confirmTitle').textContent, expected.title);
    assert.equal(app.document.querySelector('#confirmPromptLabel').textContent, expected.label);
    const input = app.document.querySelector('#confirmPromptInput');
    const ok = app.document.querySelector('#confirmOkBtn');
    assert.equal(input.value, rawName, 'the raw user name becomes the default');
    input.value = ' ';
    ok.click();
    await settle(3);
    assert.equal(app.document.querySelector('#confirmMessage').textContent, expected.invalid);
    assert.equal(app.router.calls.some(c => c.method === 'PUT'), false);
    input.value = '  模型 <img> — Bản của tôi  ';
    ok.click();
    await settle(5);
    assert.deepEqual(app.router.calls.find(c => c.method === 'PUT' && c.path === endpoint)?.body, { name: '模型 <img> — Bản của tôi' });
    assert.equal(button().closest('.runner-card-name').querySelector('b').textContent, '模型 <img> — Bản của tôi');
    assert.equal(button().closest('.runner-card-name').querySelector('img'), null);
    const messages = [...app.document.querySelectorAll('.toast-item-msg')];
    assert.equal(messages.at(-1)?.textContent, expected.saved);
  });
}

for (const [lang, expected] of Object.entries(EXPECTED)) {
  test(`runner rename localizes only known API error and preserves opaque provider text in ${lang}`, async (t) => {
    const app = await loadApp({ lang });
    t.after(app.close);
    app.router.get('/api/runners', [{ id: 'mine', name: 'Máy nhà tôi', ownerUserId: 1, status: 'offline' }]);
    app.router.get('/api/runners/default', { platformRunner: { name: 'Cloud', status: 'online' } });
    app.router.post('/api/runners/bind-codes', { code: 'BIND', expiresAt: '2099-01-01T00:00:00Z' });
    const endpoint = '/api/runners/mine/name';
    let error = '执行机器名称须为 1 到 120 个字符，且不能包含控制字符';
    app.router.put(endpoint, () => ({ status: 400, body: { error } }));
    await app.evaluate('state.currentUser={id:1};refreshRunners(true)');
    const button = () => app.document.querySelector('[data-runner-rename="mine"]');
    const rename = async () => {
      button().click();
      app.document.querySelector('#confirmPromptInput').value = 'Máy mới';
      app.document.querySelector('#confirmOkBtn').click();
      await settle(5);
      return [...app.document.querySelectorAll('.toast-item-msg')].at(-1);
    };
    const known = await rename();
    assert.equal(known.textContent, expected.invalid);
    assert.equal(known.hasAttribute('data-i18n-skip'), true);
    error = 'provider 需求 <script> path /workspace/模型';
    const unknown = await rename();
    assert.equal(unknown.textContent, error);
    assert.equal(unknown.hasAttribute('data-i18n-skip'), true);
    assert.equal(unknown.querySelector('script'), null);
    assert.equal(app.router.calls.filter(c => c.method === 'PUT' && c.path === endpoint).length, 2);
  });
}

for (const [lang, expected] of Object.entries(EXPECTED)) {
  test(`runner names identical to platform labels remain user-owned in ${lang}`, async (t) => {
    const app = await loadApp({ lang });
    t.after(app.close);
    const userName = '未使用';
    app.router.get('/api/runners', [{ id: 'literal-platform-label', name: userName, ownerUserId: 1, status: 'offline' }]);
    app.router.get('/api/runners/default', { platformRunner: { name: 'Cloud', status: 'online' } });
    app.router.post('/api/runners/bind-codes', { code: 'BIND', expiresAt: '2099-01-01T00:00:00Z' });
    await app.evaluate('state.currentUser={id:1};refreshRunners(true)');
    await settle(5);
    const card = app.document.querySelector('[data-runner-rename="literal-platform-label"]').closest('.runner-card-name');
    const label = card.querySelector('b');
    assert.equal(label.textContent, userName, 'the user-entered name must not become translated UI copy');
    assert.equal(label.getAttribute('title'), userName, 'the accessibility tooltip retains the typed name');
    assert.equal(label.hasAttribute('data-i18n-skip'), true, 'the name must be excluded from future dynamic translations');
    assert.equal(card.querySelector('[data-runner-rename]').getAttribute('aria-label'), `${expected.rename} ${userName}`);
  });
}
