import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp, settle} from '../lib/load-app.mjs';

test('SkillHub missing-file toast localizes the UI prefix without translating a user-owned package path', async t => {
  const app = await loadApp({lang: 'vi'});
  t.after(app.close);
  const path = '规则/任务.md';
  app.evaluate(`openSkillhubPackageLink({files:[]},${JSON.stringify(path)})`);
  await settle(3);

  const message = app.document.querySelector('#toastContainer .toast-item:last-child .toast-item-msg');
  assert.ok(message, 'a missing package file displays a toast');
  assert.equal(message.textContent, `Gói kỹ năng không có tệp ${path}`);
  assert.equal(message.hasAttribute('data-i18n-data'), true, 'i18n must not fragment-rewrite the user-authored package path');
  assert.equal(message.hasAttribute('data-i18n-skip'), true, 'source-localized message remains exact after dynamic DOM translation');
});
