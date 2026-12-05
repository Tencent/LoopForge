import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
const REPO_ROOT = path.resolve(WEB_ROOT, '..');

async function englishPage() {
  const dom = new JSDOM('<html data-lang="en"><body></body></html>', { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  return dom.window;
}

// Every error the attachment handlers return reaches the user as a toast.
async function attachmentServerErrors() {
  const source = await readFile(path.join(REPO_ROOT, 'internal/httpapi/issue_attachments.go'), 'utf8');
  const errors = [...source.matchAll(/"error":\s*"([^"]+)"/g)].map(m => m[1]).filter(text => HAN.test(text));
  assert.ok(errors.length >= 8, `expected the attachment handler errors, got ${errors.length}`);
  return errors;
}

test('English mode translates the requirement attachment copy and its server errors', async () => {
  const window = await englishPage();
  const html = await readFile(path.join(WEB_ROOT, 'index.html'), 'utf8');
  const composer = await readFile(path.join(WEB_ROOT, 'app/composer.js'), 'utf8');
  const copy = ['添加附件', '需求附件', '请填写标题、描述或添加附件', '无法添加空文件', '每条需求最多添加 8 个附件', '单个附件最多 10 MB，合计最多 20 MB', '附件只能随新需求一起保存到平台'];
  for (const text of copy.slice(0, 3)) assert.ok(html.includes(text), `index.html no longer shows ${text}`);
  for (const text of copy.slice(3, 6)) assert.ok(composer.includes(`'${text}'`), `composer.js no longer shows ${text}`);
  for (const text of [...copy, ...await attachmentServerErrors()]) {
    assert.doesNotMatch(window.lfTranslate(text), HAN, text);
  }
  assert.equal(window.lfTranslate('添加附件'), 'Add attachment');
  assert.equal(window.lfTranslate('请填写标题、描述或添加附件'), 'Enter a title or description, or add an attachment');
  assert.equal(window.lfTranslate('每条需求最多添加 8 个附件'), 'Up to 8 attachments per requirement');
  // A file name the user picked stays as written.
  assert.equal(window.lfTranslate('移除附件 设计稿.pdf'), 'Remove attachment 设计稿.pdf');
});
