import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runInContext, createContext } from 'node:vm';
import { loadApp } from '../lib/load-app.mjs';

const source = name => readFileSync(new URL('../../web/' + name, import.meta.url), 'utf8');

function bootAndTranslate(saved, { denyStorage = false, cookie = '' } = {}) {
  const root = { dataset: {}, classList: { contains: () => false } };
  const values = new Map();
  if (saved !== undefined) values.set('loopforge.lang', saved);
  let writtenCookie = '';
  const window = { confirm: () => true, alert() {}, prompt: () => null, location: { protocol: 'https:' } };
  const document = { documentElement: root, readyState: 'loading', addEventListener() {}, querySelectorAll: () => [],
    get cookie() { return writtenCookie || cookie; },
    set cookie(value) { writtenCookie = value; },
  };
  const context = createContext({
    window,
    document,
    localStorage: {
      getItem(key) {
        if (denyStorage) throw new Error('storage denied');
        return values.has(key) ? values.get(key) : null;
      },
      setItem(key, value) { values.set(key, value); },
    },
    sessionStorage: { getItem: () => null },
    matchMedia: () => ({ matches: true }),
    MutationObserver: class {},
    location: { reload() {} },
  });
  for (const file of ['boot.js', 'i18n-en.js', 'i18n-vi.js', 'i18n.js']) {
    runInContext(source(file), context, { filename: file });
  }
  return { root, window, values, getCookie: () => writtenCookie };
}

test('language boot preserves default Vietnamese and tri-locale explicit copy with cookie preferences', () => {
  const fresh = bootAndTranslate();
  assert.equal(fresh.window.lfT('保存', 'Save', 'Lưu'), 'Lưu');
  assert.match(fresh.getCookie(), /loopforge_lang=vi/);
  const cookieEn = bootAndTranslate(undefined, {cookie: 'session=foo; loopforge_lang=en'});
  assert.equal(cookieEn.window.lfLang(), 'en');
  assert.equal(cookieEn.window.lfT('保存', 'Save', 'Lưu'), 'Save');
  const savedZh = bootAndTranslate('zh', {cookie: 'loopforge_lang=en'});
  assert.equal(savedZh.window.lfLang(), 'zh', 'explicit storage overrides stale cookie');
  assert.equal(savedZh.window.lfT('保存', 'Save', 'Lưu'), '保存');
  assert.match(savedZh.getCookie(), /loopforge_lang=zh/);
});

test('a first-time visitor sees Vietnamese before first paint without an existing language preference', () => {
  const { root, window, values } = bootAndTranslate();
  assert.equal(root.dataset.lang, 'vi');
  assert.equal(root.lang, 'vi-VN');
  assert.equal(window.lfLang(), 'vi');
  assert.equal(window.lfTranslate('首页'), 'Trang chủ');
  assert.equal(values.has('loopforge.lang'), false, 'read-only boot must not overwrite a user preference');
});

test('invalid or blocked language storage uses Vietnamese safely', () => {
  for (const input of ['unknown', '', undefined]) {
    const { root, window } = bootAndTranslate(input);
    assert.equal(root.lang, 'vi-VN', String(input));
    assert.equal(window.lfLang(), 'vi', String(input));
  }
  const blocked = bootAndTranslate(undefined, { denyStorage: true });
  assert.equal(blocked.root.lang, 'vi-VN');
  assert.equal(blocked.window.lfLang(), 'vi');
});

test('full web-app harness distinguishes an explicit Chinese legacy user from a fresh Vietnamese visitor', async (t) => {
  const legacy = await loadApp();
  t.after(legacy.close);
  assert.equal(legacy.window.localStorage.getItem('loopforge.lang'), 'zh');
  assert.equal(legacy.window.lfLang(), 'zh');
  assert.equal(legacy.document.documentElement.lang, 'zh-CN');

  const fresh = await loadApp({ lang: '' });
  t.after(fresh.close);
  assert.equal(fresh.window.localStorage.getItem('loopforge.lang'), null);
  assert.equal(fresh.window.lfLang(), 'vi');
  assert.equal(fresh.document.documentElement.lang, 'vi-VN');
  const statsButton = fresh.document.querySelector('.rail-btn[data-view="observability"]');
  assert.ok(statsButton, 'real application navigation is mounted');
  assert.equal(statsButton.getAttribute('aria-label'), 'Mức sử dụng');
});

test('persisted Chinese and English choices retain their original text without being translated to Vietnamese', () => {
  const zh = bootAndTranslate('zh');
  assert.equal(zh.root.lang, 'zh-CN');
  assert.equal(zh.window.lfLang(), 'zh');
  assert.equal(zh.window.lfT('首页', 'Home'), '首页');
  const en = bootAndTranslate('en');
  assert.equal(en.root.lang, 'en');
  assert.equal(en.window.lfLang(), 'en');
  assert.equal(en.window.lfTranslate('首页'), 'Home');
});
