import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;

async function englishWindow(html = '', extra = []) {
  const dom = new JSDOM(`<!doctype html><html data-lang="en"><body>${html}</body></html>`, {
    runScripts: 'outside-only',
    url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js', ...extra]) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  await new Promise((resolve) => dom.window.setTimeout(resolve, 0));
  return dom;
}

// The new-issue composer hint is static markup, and runs.js rewrites the live
// state text on every refresh; both used to stay Chinese in English mode.
test('English mode translates the new-issue markdown hint and the runs live state', async () => {
  const dom = await englishWindow(`
    <span id="reqMarkdownHint" class="req-markdown-hint">支持 Markdown 和粘贴图片</span>
    <span id="runsLiveState" class="run-live"><span data-live-text>暂无进行中的运行</span></span>`);
  const doc = dom.window.document;

  assert.equal(doc.querySelector('#reqMarkdownHint').textContent.trim(), 'Supports Markdown and pasting images');

  // "No LOOPs in progress" mislabelled runs as LOOPs.
  const live = doc.querySelector('[data-live-text]');
  assert.equal(live.textContent.trim(), 'No runs in progress');

  for (const el of doc.querySelectorAll('#reqMarkdownHint, #runsLiveState')) {
    assert.ok(!HAN.test(el.textContent), `left Chinese in ${el.outerHTML}`);
  }

  // runs.js flips the same node to 实时更新中 while a run is active; worded like
  // 详情实时更新 (Live updates) so the runs list and run detail read the same.
  live.textContent = '实时更新中';
  await new Promise((resolve) => dom.window.setTimeout(resolve, 0));
  assert.equal(live.textContent.trim(), 'Live updates');
  dom.window.close();
});

async function approvalsWindow() {
  const dom = await englishWindow();
  const w = dom.window;
  w.escapeHTML = (value) => String(value ?? '').replace(/[&<>"]/g, (c) => (
    { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
  w.isScriptWorkflowNode = () => false;
  w.failedNodeDef = (run) => (typeof run === 'object' ? { id: 'review', name: 'review' } : null);
  w.humanContextFieldHTML = () => '<textarea data-human-context rows="3"></textarea>';
  new vm.Script(await readFile(path.join(WEB_ROOT, 'app/approvals.js'), 'utf8'), { filename: 'app/approvals.js' })
    .runInContext(dom.getInternalVMContext());
  return dom;
}

// 补充信息并重试 + 失败节点 used to be concatenated, so the English pass
// produced "Add context and retryFailed step".
test('Failed-step retry button is translated as one whole sentence', async () => {
  const dom = await approvalsWindow();
  const w = dom.window;
  const markup = w.failedResumePanelHTML({ id: 'run-1' });
  assert.match(markup, /补充信息并重试失败节点/);

  const host = w.document.createElement('div');
  host.innerHTML = markup;
  w.document.body.append(host);
  await new Promise((resolve) => w.setTimeout(resolve, 0));

  const label = host.querySelector('button').textContent.trim();
  assert.equal(label, 'Add context and retry failed step');
  assert.ok(!HAN.test(label), `left Chinese in ${label}`);

  // A script node has no context field, so the label is the shorter form.
  w.isScriptWorkflowNode = () => true;
  const scriptMarkup = w.failedResumePanelHTML({ id: 'run-2' });
  assert.match(scriptMarkup, />重试失败节点</);
  const scriptHost = w.document.createElement('div');
  scriptHost.innerHTML = scriptMarkup;
  w.document.body.append(scriptHost);
  await new Promise((resolve) => w.setTimeout(resolve, 0));
  assert.equal(scriptHost.querySelector('button').textContent.trim(), 'Retry failed step');
  dom.window.close();
});
