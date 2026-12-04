import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { JSDOM } from 'jsdom';

const root = new URL('../../web/', import.meta.url);
const index = readFileSync(new URL('index.html', root), 'utf8');
const scripts = ['i18n-en.js', 'i18n-vi.js', 'i18n.js'].map(name => readFileSync(new URL(name, root), 'utf8'));
const labels = [
  { parent: '[data-scope="archived"]', zh: '已归档', en: 'Archived', vi: 'Đã lưu trữ' },
  { parent: '#issueDetailTitle', zh: '选择一条需求', en: 'Select a requirement', vi: 'Chọn yêu cầu' },
  { parent: '#runModalTitle', zh: '发起流程运行', en: 'Start a run', vi: 'Bắt đầu lượt chạy' },
];
const tick = () => new Promise(resolve => setTimeout(resolve, 20));

for (const lang of ['vi', 'en', 'zh']) test(`initial platform sentinels localize in ${lang}, dynamic user titles remain raw`, async () => {
  const dom = new JSDOM(index.replace('<html', `<html data-lang="${lang}"`), {
    runScripts: 'outside-only', url: 'http://127.0.0.1/',
  });
  const { window } = dom;
  try {
    for (const script of scripts) window.eval(script);
    window.document.dispatchEvent(new window.Event('DOMContentLoaded'));
    await tick();
    for (const { parent, ...expectText } of labels) {
      const container = window.document.querySelector(parent);
      assert.ok(container, parent);
      const sentinel = container.querySelector(':scope > [data-i18n-platform]');
      assert.ok(sentinel, parent + ' platform copy must have a child marker');
      assert.equal(sentinel.textContent, expectText[lang], parent + ' localized platform copy');
    }

    const userIssue = '分支（仓库：用户的名称）<script>raw</script>';
    const userRun = 'SOP 运行 · 分类';
    const issueTitle = window.document.querySelector('#issueDetailTitle');
    const runTitle = window.document.querySelector('#runModalTitle');
    issueTitle.textContent = userIssue;
    runTitle.textContent = userRun;
    const rawDescription = window.document.createElement('div');
    rawDescription.className = 'detail-desc';
    rawDescription.textContent = '分类';
    window.document.body.append(rawDescription);
    await tick();
    assert.equal(issueTitle.textContent, userIssue, 'issue title must not be translated or normalized');
    assert.equal(runTitle.textContent, userRun, 'dynamic run title must not be translated');
    assert.equal(rawDescription.textContent, '分类', 'user-authored issue description remains opaque');
    assert.equal(window.document.querySelector('#issueDetailTitle script'), null, 'title must not execute user HTML');
    assert.equal(issueTitle.querySelector('[data-i18n-platform]'), null, 'marker disappears with user text replacement');
  } finally { window.close(); }
});
