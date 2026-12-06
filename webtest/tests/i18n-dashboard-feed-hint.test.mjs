import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
// The browser's own toLocaleString output (zh-CN here), not a dictionary key:
// the prefix must translate through the 最近同步 entry and keep this tail.
const TS = '2026年12月6日 12:58:55';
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

  assert.equal(doc.querySelector('#dashActive').textContent.trim(), 'Nothing is in progress right now');

  const cases = [
    [`最近同步 ${TS}`, `Last sync ${TS}`],
    [`最近同步 ${TS} · 成功`, `Last sync ${TS} · Success`],
    [`最近同步 ${TS} · 失败`, `Last sync ${TS} · Failed`],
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
  assert.equal(hint.textContent, `Last sync ${TS} · Failed`);
  // Only the runtime timestamp (2026年… here) may keep its characters; no product copy is left.
  assert.ok(!/[㐀-鿿]/.test(hint.textContent.replace(TS, '')));
  dom.window.close();
});

// The 24-hour clock has no AM/PM to anchor the timestamp, so 成功/失败 must
// still be translated; a user named 成功 in the timestamp position is untouched.
test('English mode translates the sync result whatever the timestamp format', async () => {
  const dom = await englishWindow('<div id="dashFeedHint"></div>');
  const hint = dom.window.document.querySelector('#dashFeedHint');

  for (const [zh, en] of [
    ['最近同步 2026/12/6 18:58:55 · 成功', 'Last sync 2026/12/6 18:58:55 · Success'],
    ['最近同步 12/6/2026, 6:58:55 PM · 失败', 'Last sync 12/6/2026, 6:58:55 PM · Failed'],
  ]) {
    hint.textContent = zh;
    await settle(dom);
    assert.equal(hint.textContent, en);
  }
  dom.window.close();
});
// The hint is rewritten on every dashboard refresh. Output of the rule must
// therefore match the rule again, or the copy compounds on each pass.
test('English mode keeps the sync hint stable across repeated refreshes and the never-synced state', async () => {
  const dom = await englishWindow('<div id="dashFeedHint"></div>');
  const hint = dom.window.document.querySelector('#dashFeedHint');

  for (const [zh, en] of [
    [`最近同步 ${TS}`, `Last sync ${TS}`],
    [`最近同步 ${TS} · 成功`, `Last sync ${TS} · Success`],
    [`最近同步 ${TS} · 失败`, `Last sync ${TS} · Failed`],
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
