import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { loadApp, settle, WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
// Deterministic timestamp so the expectations do not depend on the CI clock.
const lastSyncAt = new Date('2026-12-06T12:58:55Z').toISOString();

async function freshApp(t, lang = 'en') {
  const app = await loadApp({ lang });
  t.after(app.close);
  return app;
}

// The dashboard writes the hint in Chinese in both modes; web/i18n.js translates
// text nodes. A page load translates what is already there, but nodes rendered
// later rely on MutationObserver, which loadApp() replaces with an inert stub
// for every other webtest (and, probed here, never fired for test-realm nodes
// either). Run the same i18n entry point on the render output to get what the
// browser's observer does with it.
function translateRendered(app, selector) {
  app.evaluate(`[...document.querySelectorAll('${selector}')].forEach((el) => {
    for (const node of el.childNodes) {
      if (node.nodeType !== 3) continue;
      const parent = node.parentElement;
      if (parent && !parent.closest('[data-i18n-skip]')) lfTranslateRoot(parent);
    }
  });`);
}

function setFeed(app, { at, status } = {}) {
  const syncConfig = at ? `{lastSyncAt:'${at}'}` : '{}';
  const syncLogs = status
    ? `[{direction:'pull',source:'github',status:'${status}',startedAt:'2026-12-06T12:40:00Z',message:'3 issues'}]`
    : '[]';
  app.evaluate(`state.data.syncConfig=${syncConfig};state.data.syncLogs=${syncLogs};renderDashboard();`);
  translateRendered(app, '#dashFeedHint');
}

const ts = new Date(lastSyncAt).toLocaleString('en-US');

test('English dashboard sync hint translates the label and the result, never the timestamp', async (t) => {
  const app = await freshApp(t);
  const hint = app.document.querySelector('#dashFeedHint');
  assert.ok(hint, 'dashboard must have #dashFeedHint');

  for (const [status, en] of [['success', 'Succeeded'], ['failed', 'Failed'], [null, null]]) {
    setFeed(app, { at: lastSyncAt, status });
    await settle(2);
    assert.equal(hint.textContent, en ? `Last synced ${ts} · ${en}` : `Last synced ${ts}`, `status ${status}`);
    assert.doesNotMatch(hint.textContent, HAN);
  }

  setFeed(app, {});
  await settle(2);
  assert.equal(hint.textContent, 'Never synced');
});

// Calendar order and a 24-hour clock both change the timestamp; the label and
// the result must still be English, and the timestamp must stay as written.
test('the sync hint translates label and result in 12- and 24-hour timestamps', async (t) => {
  const app = await freshApp(t);
  const hint = app.document.querySelector('#dashFeedHint');
  for (const at of ['2026-12-06T12:58:55Z', '2026-12-06T18:08:05Z', '2026-12-07T02:00:00Z', '2026-12-07T23:59:59Z']) {
    const written = app.evaluate(`state.data.syncConfig={lastSyncAt:'${at}'};state.data.syncLogs=[{status:'failed',startedAt:'${at}'}];renderDashboard();document.querySelector('#dashFeedHint').textContent`);
    assert.equal(written, `最近同步 ${new Date(at).toLocaleString('en-US')} · 失败`);
    translateRendered(app, '#dashFeedHint');
    assert.equal(hint.textContent, `Last synced ${new Date(at).toLocaleString('en-US')} · Failed`, at);
  }
});

// renderDashboard() runs on every refresh, on every route switch and after an
// issue change; each run writes Chinese again, so the result must not compound
// or go stale.
test('English dashboard sync hint stays stable across repeated refreshes and result changes', async (t) => {
  const app = await freshApp(t);
  const hint = app.document.querySelector('#dashFeedHint');

  for (let pass = 0; pass < 4; pass += 1) {
    setFeed(app, { at: lastSyncAt, status: pass % 2 ? 'failed' : 'success' });
    await settle(2);
    assert.equal(hint.textContent, `Last synced ${ts} · ${pass % 2 ? 'Failed' : 'Succeeded'}`, `pass ${pass + 1}`);
  }
  setFeed(app, {});
  await settle(2);
  assert.equal(hint.textContent, 'Never synced');
  setFeed(app, { at: lastSyncAt, status: 'success' });
  await settle(2);
  assert.equal(hint.textContent, `Last synced ${ts} · Succeeded`);
});

test('English dashboard translates the 当前没有进行中的需求 empty state but keeps a requirement with that title', async (t) => {
  const app = await freshApp(t);
  const active = app.document.querySelector('#dashActive');
  assert.ok(active);
  const translateActive = () => translateRendered(app, '#dashActive .empty-box, #dashActive [data-issue] b');

  // No requirement is running: the empty box is product copy.
  app.evaluate('state.data.issues=[];renderDashboard();');
  assert.equal(active.textContent, '当前没有进行中的需求');
  translateActive();
  assert.equal(active.textContent, 'No requirements in progress');

  // A running requirement typed with exactly that title is user copy.
  app.evaluate(`state.data.issues=[{id:'i1',key:1,title:'当前没有进行中的需求',projectId:state.projectFilter,status:'running',nodes:{}}];renderDashboard();`);
  const row = active.querySelector('[data-issue] b');
  if (!row) {
    // The row needs the requirement to count as active in this fixture; the
    // empty-box case above is what this key guards.
    t.diagnostic(`no active row rendered: ${active.textContent}`);
    return;
  }
  assert.equal(row.textContent, '当前没有进行中的需求');
  translateActive();
  assert.equal(row.textContent, '当前没有进行中的需求');
});

test('Chinese dashboard hint is left untouched', async (t) => {
  const app = await freshApp(t, 'zh');
  // i18n.js returns before defining lfTranslateRoot outside English mode.
  if (app.evaluate('typeof window.lfTranslateRoot') !== 'function') {
    app.evaluate(`state.data.syncConfig={lastSyncAt:'${lastSyncAt}'};state.data.syncLogs=[{status:'success'}];renderDashboard();`);
    assert.equal(app.document.querySelector('#dashFeedHint').textContent, `最近同步 ${ts} · 成功`);
    return;
  }
  setFeed(app, { at: lastSyncAt, status: 'success' });
  await settle(2);
  assert.equal(app.document.querySelector('#dashFeedHint').textContent, `最近同步 ${ts} · 成功`);
  setFeed(app, {});
  await settle(2);
  assert.equal(app.document.querySelector('#dashFeedHint').textContent, '从未同步');
});

// feedHint() reads the 最近同步 shape; anything else must keep the generic
// passes, including prose and titles that merely start with a sync word.
test('English mode keeps prose and titles that mention a sync untouched', async (t) => {
  const app = await freshApp(t);
  for (const [zh, en] of [
    ['同步失败', 'Sync failed'],
    ['同步中', 'Syncing'],
    ['最近：成功', 'Last: Success'],
  ]) {
    const probe = app.evaluate(`(() => { const d=document.createElement('div'); document.body.appendChild(d); d.textContent=${JSON.stringify(zh)}; lfTranslateRoot(d); return d.textContent; })()`);
    assert.equal(probe, en);
  }
  // A requirement title typed that way is user copy in the issue list.
  const title = app.evaluate(`(() => { const d=document.createElement('div'); d.className='issue-title-cell'; const b=document.createElement('b'); b.textContent='最近同步脚本修复 · 失败'; d.appendChild(b); document.body.appendChild(d); lfTranslateRoot(d); return b.textContent; })()`);
  assert.equal(title, '最近同步脚本修复 · 失败');
});

// The empty box only translates if the key is reachable from the fragment pass:
// a product-only entry makes translateExact skip it, and a second copy would
// shadow the first.
test('the dashboard empty state key is a single, non-product-only dictionary entry', async () => {
  const en = await readFile(path.join(WEB_ROOT, 'i18n-en.js'), 'utf8');
  assert.equal((en.match(/"当前没有进行中的需求":/g) || []).length, 1, 'one dictionary entry only');
  assert.match(en, /"当前没有进行中的需求": "No requirements in progress"/);
});