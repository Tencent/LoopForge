import test from 'node:test';
import assert from 'node:assert/strict';
import {loadApp} from '../lib/load-app.mjs';

const expectedNames = {
  en: {zh: 'Chinese', en: 'English', vi: 'Vietnamese'},
  vi: {zh: '中', en: 'EN', vi: 'Tiếng Việt (bản xem trước)'},
  zh: {zh: '中', en: 'EN', vi: 'Tiếng Việt (bản xem trước)'},
};

for (const locale of ['en', 'vi', 'zh']) {
  test(`language switch ${locale} renders three unique accessible radio names, preserving active state`, async t => {
    const app = await loadApp({locale});
    t.after(app.close);
    const group = app.document.querySelector('#langToggle[role="radiogroup"]');
    assert.ok(group, 'actual app language selector is mounted');
    const radios = [...group.querySelectorAll('[role="radio"][data-lang-value]')];
    assert.equal(radios.length, 3);
    const names = radios.map(btn => btn.getAttribute('aria-label') || btn.textContent.trim());
    assert.deepEqual(names, Object.values(expectedNames[locale]));
    assert.equal(new Set(names).size, 3, 'each language must have its own accessible name');
    for (const btn of radios) {
      const active = btn.dataset.langValue === locale;
      assert.equal(btn.getAttribute('aria-checked'), String(active), btn.dataset.langValue);
    }
    if (locale === 'en') {
      assert.equal(group.getAttribute('aria-label'), 'Language');
      assert.equal(radios.filter(btn => (btn.getAttribute('aria-label') || btn.textContent.trim()) === 'English').length, 1);
    }
  });
}

test('English language switch supports arrow, Home and End keyboard navigation without changing stored choice directly', async t => {
  const app = await loadApp({locale: 'en'});
  t.after(app.close);
  const group = app.document.querySelector('#langToggle');
  const requested = [];
  app.window.lfSetLang = next => requested.push(next);
  const press = key => {
    const event = new app.window.KeyboardEvent('keydown', {key, bubbles: true, cancelable: true});
    assert.equal(group.dispatchEvent(event), false, key + ' should be handled');
  };
  press('ArrowRight');
  assert.equal(requested.at(-1), 'vi', 'right from English selects Vietnamese');
  assert.equal(app.document.activeElement.dataset.langValue, 'vi');
  press('Home');
  assert.equal(requested.at(-1), 'zh', 'Home selects first language');
  press('End');
  assert.equal(requested.at(-1), 'vi', 'End selects last language');
});
