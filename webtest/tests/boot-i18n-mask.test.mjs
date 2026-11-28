import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

const read = (file) => readFile(path.join(WEB_ROOT, file), 'utf8');

async function bootPage(lang) {
  const dom = new JSDOM('<!doctype html><html><head></head><body></body></html>', {
    runScripts: 'outside-only',
    url: 'http://127.0.0.1/',
  });
  if (lang) dom.window.localStorage.setItem('loopforge.lang', lang);
  const context = dom.getInternalVMContext();
  new vm.Script(await read('boot.js'), { filename: 'boot.js' }).runInContext(context);
  return { window: dom.window, context };
}

// English mode imports i18n-en.js from i18n.js after the page already parses, so a
// cold cache used to paint Chinese until the dictionary arrived. boot.js now starts
// that fetch in <head> and flags the wait; app.js keeps the boot mask until done.
test('boot.js preloads the English dictionary and flags the wait', async () => {
  const { window } = await bootPage('en');
  const preload = window.document.querySelector('link[data-i18n-dictionary]');
  assert.ok(preload, 'preload link');
  assert.equal(preload.rel, 'preload');
  assert.equal(preload.as, 'script');
  assert.equal(preload.href, 'http://127.0.0.1/i18n-en.js');
  assert.equal(window.lfI18nWait, true);
  assert.equal(window.document.documentElement.dataset.lang, 'en');
});

test('Chinese mode neither preloads nor waits', async () => {
  const { window } = await bootPage('');
  assert.equal(window.document.querySelector('link[data-i18n-dictionary]'), null);
  assert.equal(window.lfI18nWait, false);
  assert.equal(window.document.documentElement.dataset.lang, 'zh');
});

test('boot.js preloads the dictionary only once', async () => {
  const { window, context } = await bootPage('en');
  new vm.Script(await read('boot.js'), { filename: 'boot.js' }).runInContext(context);
  assert.equal(window.document.querySelectorAll('link[data-i18n-dictionary]').length, 1);
});

async function i18nPage(lang) {
  const dom = new JSDOM('<!doctype html><html><head></head><body><p>查看</p></body></html>', {
    runScripts: 'outside-only',
    url: 'http://127.0.0.1/',
  });
  if (lang) dom.window.document.documentElement.dataset.lang = lang;
  const events = [];
  dom.window.addEventListener('lf-i18n-ready', () => events.push('ready'));
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await read(file), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  await new Promise((resolve) => setTimeout(resolve, 20));
  return { window: dom.window, events };
}

test('i18n.js marks the page ready after the English rewrite', async () => {
  const { window, events } = await i18nPage('en');
  assert.equal(window.lfI18nReady, true);
  assert.deepEqual(events, ['ready']);
  assert.doesNotMatch(window.document.body.textContent, /[㐀-鿿]/);
});

test('i18n.js marks Chinese mode ready immediately', async () => {
  const { window, events } = await i18nPage('');
  assert.equal(window.lfI18nReady, true);
  assert.deepEqual(events, ['ready']);
  assert.match(window.document.body.textContent, /查看/);
});

// app.js must not lift the boot mask before the English rewrite lands.
test('finishBootLoader waits for the English dictionary, then lifts the mask', async () => {
  const { loadApp } = await import('../lib/load-app.mjs');
  const app = await loadApp({ lang: 'en' });
  try {
    app.evaluate(`
      document.body.classList.add('booting');
      window.lfI18nWait=true;window.lfI18nReady=false;
      let loader=document.getElementById('bootLoader');
      if(!loader){loader=document.createElement('div');loader.id='bootLoader';document.body.append(loader)}
      loader.removeAttribute('aria-busy');
      finishBootLoader();
    `);
    assert.equal(app.evaluate(`document.body.classList.contains('booting')`), true, 'mask stays');
    assert.equal(app.evaluate(`document.getElementById('bootLoader').getAttribute('aria-busy')`), null);
    app.evaluate(`window.lfI18nReady=true;window.dispatchEvent(new Event('lf-i18n-ready'))`);
    assert.equal(app.evaluate(`document.body.classList.contains('booting')`), false, 'mask lifts');
  } finally {
    app.close();
  }
});

test('finishBootLoader lifts the mask when the dictionary never arrives', async () => {
  const { loadApp } = await import('../lib/load-app.mjs');
  const app = await loadApp({ lang: 'en' });
  try {
    app.evaluate(`
      document.body.classList.add('booting');
      window.lfI18nWait=true;window.lfI18nReady=false;
      finishBootLoader();
    `);
    assert.equal(app.evaluate(`document.body.classList.contains('booting')`), true);
    const deadline = Date.now() + 4000;
    while (Date.now() < deadline && app.evaluate(`document.body.classList.contains('booting')`)) {
      await new Promise((resolve) => setTimeout(resolve, 100));
    }
    assert.equal(app.evaluate(`document.body.classList.contains('booting')`), false, 'the 3s cap still lifts the mask');
  } finally {
    app.close();
  }
});
