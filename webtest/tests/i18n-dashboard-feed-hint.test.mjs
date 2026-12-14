import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
// The browser's own toLocaleString output (Chromium's zh-CN here), not a dictionary key:
// the prefix must translate through the 最近同步 entry and keep this tail.
const TS = '2026/12/6 12:58:55';
// Old code produced "Last sync  <ts>" (dict prefix 'Last sync ' + space + timestamp).

async function englishWindow(html) {
  const dom = new JSDOM(`<!doctype html><html data-lang="en"><body>${html}</body></html>`, {
    runScripts: 'outside-only',
    url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  await new Promise((resolve) => dom.window.setTimeout(resolve, 0));
  return dom;
}

async function settle(dom) {
  await new Promise((resolve) => dom.window.setTimeout(resolve, 0));
}

// workbench.js:2693-2694 renders the AI workbench dashboard empty state and
// the sync hint (固定前缀 + 运行时时间戳 + 可选同步结果) with textContent, so
// the hint never matches the exact dictionary whole.
test('English mode translates the dashboard empty state and the sync hint, with and without a result', async () => {
  const dom = await englishWindow(`
    <div id="dashActive"><div class="empty-box">当前没有进行中的需求</div></div>
    <div id="dashFeedHint"></div>`);
  const doc = dom.window.document;
  const hint = doc.querySelector('#dashFeedHint');

  // The empty state stays an exact-dictionary key (LF_I18N_EXACT_EN), like main:
  // it must not become a fragment rule, or a requirement title containing the
  // same words would be rewritten mid-sentence.
  assert.equal(doc.querySelector('#dashActive').textContent.trim(), 'No requirements in progress');

  const cases = [
    [`最近同步 ${TS}`, `Last synced ${TS}`],
    [`最近同步 ${TS} · 成功`, `Last synced ${TS} · Succeeded`],
    [`最近同步 ${TS} · 失败`, `Last synced ${TS} · Failed`],
  ];
  for (const [zh, en] of cases) {
    hint.textContent = zh;
    await settle(dom);
    assert.equal(hint.textContent, en);
  }

  // The dashboard re-renders on every refresh with the same string; a phrase
  // the wrapped rule already produced must survive being written back.
  hint.textContent = `最近同步 ${TS} · 失败`;
  await settle(dom);
  hint.textContent = `最近同步 ${TS} · 失败`;
  await settle(dom);
  assert.equal(hint.textContent, `Last synced ${TS} · Failed`);
  // Only the runtime timestamp (2026年… here) may keep its characters; no product copy is left.
  assert.ok(!/[㐀-鿿]/.test(hint.textContent.replace(TS, '')));
  dom.window.close();
});

// A requirement title is user copy: the same words the empty state uses must
// stay exactly as written when they appear inside a longer title, and the
// empty state itself keeps main's exact-dictionary wording.
test('English mode never rewrites a requirement title that contains the empty-state words', async () => {
  const title = '修复当前没有进行中的需求时的空态';
  const dom = await englishWindow(`
    <div id="dashActive"><div class="row-item running"><div class="strong ellipsis">${title}</div></div></div>
    <div id="dashActiveEmpty"><div class="empty-box">当前没有进行中的需求</div></div>`);
  const doc = dom.window.document;
  await settle(dom);
  assert.equal(doc.querySelector('#dashActive .strong.ellipsis').textContent, title);
  assert.equal(doc.querySelector('#dashActiveEmpty .empty-box').textContent, 'No requirements in progress');
  // The phrase on its own still resolves through the dictionary, not a fragment rule.
  assert.equal(dom.window.lfTranslate('当前没有进行中的需求'), 'No requirements in progress');
  dom.window.close();
});

// The 24-hour clock has no AM/PM to anchor the timestamp, so 成功/失败 must
// still be translated; a user named 成功 in the timestamp position is untouched.
test('English mode translates the sync result whatever the timestamp format', async () => {
  const dom = await englishWindow('<div id="dashFeedHint"></div>');
  const hint = dom.window.document.querySelector('#dashFeedHint');

  for (const [zh, en] of [
    ['最近同步 2026/12/6 18:58:55 · 成功', 'Last synced 2026/12/6 18:58:55 · Succeeded'],
    ['最近同步 12/6/2026, 6:58:55 PM · 失败', 'Last synced 12/6/2026, 6:58:55 PM · Failed'],
  ]) {
    hint.textContent = zh;
    await settle(dom);
    assert.equal(hint.textContent, en);
  }
  // The engine renders the same timestamp with milliseconds
  // ("2026-12-06T04:58:55.123Z"); the dot in the time pattern must match it.
  const ISO_MS = '2026-12-06T04:58:55.123Z';
  hint.textContent = `最近同步 ${ISO_MS} · 失败`;
  await settle(dom);
  assert.equal(hint.textContent, `Last synced ${ISO_MS} · Failed`);
  dom.window.close();
});
// Only a runtime timestamp may stand before " · 失败", and only the product word
// followed by a runtime time is the hint. Any other text keeps its own prefix:
// an ordinary sentence that merely ends in the result word, or a name that
// starts with 最近同步, must not come out as an English sync hint.
test('English mode leaves ordinary sentences ending in a result word to the usual translation', async () => {
  const dom = await englishWindow('<div id="line-through"></div>');
  const line = dom.window.document.querySelector('#line-through');
  // 保存失败，请重试 is a phrase of its own and must translate whole.
  line.textContent = '保存失败，请重试';
  await settle(dom);
  assert.equal(line.textContent, 'Couldn\'t save. Try again.');
  dom.window.close();
});

test('English mode never claims text that only resembles a dashboard hint', async () => {
  for (const [text, want] of [
    ['恢复如初，保存失败，请重试即可。', /^恢复如初/],
    ['共创 2026年12月6日 12:58:55 · 成功', /^共创/],
    ['最近同步助手 2026年12月6日 12:58:55 · 失败', /^最近同步助手/],
  ]) {
    const dom = await englishWindow('<div id="x"></div>');
    const el = dom.window.document.querySelector('#x');
    el.textContent = text;
    await settle(dom);
    assert.match(el.textContent, want);
    assert.ok(!/^Last synced?/.test(el.textContent), el.textContent);
    dom.window.close();
  }
});

// The sync log rows under the hint end in a runtime status, optionally followed
// by the server's message; the status and its lead-in are copy, the message is
// translated through the usual passes.
test('English mode translates the sync log row status and keeps runtime messages', async () => {
  const dom = await englishWindow('<div id="dashFeedHint"></div>');
  const hint = dom.window.document.querySelector('#dashFeedHint');
  for (const [zh, en] of [
    [`${TS} · 成功`, `${TS} · Success`],
    [`${TS} · 失败 404 Not Found`, `${TS} · Failed 404 Not Found`],
  ]) {
    hint.textContent = zh;
    await settle(dom);
    assert.equal(hint.textContent, en);
  }
  dom.window.close();
});

// Chromium's zh-CN long time carries a time-of-day marker; the hint must still
// be claimed, and a log message must follow the result without the separator.
test('English mode translates the hint when the Chinese time has a time-of-day marker', async () => {
  const dom = await englishWindow('<div id="dashFeedHint"></div>');
  const hint = dom.window.document.querySelector('#dashFeedHint');
  for (const [zh, en] of [
    ['最近同步 2026/12/7 下午 12:17:17 · 失败', 'Last synced 2026/12/7 下午 12:17:17 · Failed'],
    ['最近同步 2026/12/7 下午12:17:17 · 成功', 'Last synced 2026/12/7 下午12:17:17 · Succeeded'],
  ]) {
    hint.textContent = zh;
    await settle(dom);
    assert.equal(hint.textContent, en);
  }
  hint.textContent = '2026/12/7 下午 12:17:17 · 失败 GitHub returned HTTP 403';
  await settle(dom);
  assert.equal(hint.textContent, '2026/12/7 下午 12:17:17 · Failed GitHub returned HTTP 403');
  dom.window.close();
});

// The hint is rewritten on every dashboard refresh. Output of the rule must
// therefore match the rule again, or the copy compounds on each pass.
test('English mode keeps the sync hint stable across repeated refreshes and the never-synced state', async () => {
  const dom = await englishWindow('<div id="dashFeedHint"></div>');
  const hint = dom.window.document.querySelector('#dashFeedHint');

  for (const [zh, en] of [
    [`最近同步 ${TS}`, `Last synced ${TS}`],
    [`最近同步 ${TS} · 成功`, `Last synced ${TS} · Succeeded`],
    [`最近同步 ${TS} · 失败`, `Last synced ${TS} · Failed`],
    ['从未同步', 'Never synced'],
  ]) {
    for (let pass = 0; pass < 3; pass += 1) {
      hint.textContent = zh;
      await settle(dom);
      assert.equal(hint.textContent, en, `pass ${pass + 1} for ${zh}`);
    }
  }
  dom.window.close();
});
