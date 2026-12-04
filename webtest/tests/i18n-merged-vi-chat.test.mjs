import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { JSDOM } from 'jsdom';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const read = relative => fs.readFileSync(path.join(root, relative), 'utf8');
function page(lang) {
  const dom = new JSDOM(`<!doctype html><html data-lang="${lang}"><body><p id="copy">关联我的知识库</p><p data-i18n-skip id="owned">保存</p><p data-i18n-data id="record">团队 Obsidian 笔记</p><div id="attributes" title="关联我的知识库" aria-label="关联我的知识库" data-i18n-skip-attrs="title"></div></body></html>`, { runScripts: 'outside-only', url: 'http://localhost/' });
  const win = dom.window;
  win.matchMedia = () => ({ matches: false });
  for (const file of ['web/i18n-en.js', 'web/i18n-vi.js', 'web/i18n.js']) win.eval(read(file));
  return dom;
}

test('Vietnamese runtime loads all upstream + fork dictionaries without dropping existing copy', () => {
  const dom = page('vi');
  const { window: win } = dom;
  assert.equal(win.lfT('关联我的知识库', 'Link knowledge'), 'Liên kết kho tri thức của tôi');
  assert.equal(win.LF_I18N_EN['统一原生只读连接器，免 OAuth 回调并自动管理鉴权、子库范围隔离与出处引用；思源笔记、通用知识 MCP 等可从「添加连接器」继续接入。'], 'Unified native read-only connectors with zero OAuth callback, managed auth, sub-source isolation and citations; SiYuan and generic knowledge MCP remain available via Add Connector.');
  assert.equal(win.document.querySelector('#copy').textContent, 'Liên kết kho tri thức của tôi');
  assert.equal(win.document.querySelector('#owned').textContent, '保存');
  assert.equal(win.document.querySelector('#record').textContent, '团队 Obsidian 笔记');
  assert.equal(win.document.querySelector('#attributes').getAttribute('title'), '关联我的知识库');
  assert.equal(win.document.querySelector('#attributes').getAttribute('aria-label'), 'Liên kết kho tri thức của tôi');
  dom.window.close();
});

test('new upstream dynamic copy keeps the user project name and translates product wrapper in Vietnamese', () => {
  const dom = page('vi');
  const t = dom.window.lfTranslate;
  assert.equal(t('当前项目：代码审查，切换项目'), 'Dự án hiện tại: 代码审查. Chuyển dự án');
  assert.equal(t('查看改动，共 3 个文件'), 'Xem thay đổi, tổng 3 tệp');
  assert.equal(t('发现 2 条运行轨迹问题'), 'Phát hiện 2 vấn đề trong lịch sử chạy');
  assert.equal(t('每 5 分钟'), 'Mỗi 5 phút');
  assert.equal(t('2 人发过言：李四'), '2 người đã phát biểu: 李四');
  dom.window.close();
});

test('chat iframe boot loads Vietnamese dictionaries in correct order without touching raw chat contents', () => {
  const html = read('chatbot/index.html');
  assert.match(html, /<script src="\/boot\.js"><\/script>[\s\S]*<script src="\/i18n-en\.js"><\/script>[\s\S]*<script src="\/i18n-vi\.js"><\/script>[\s\S]*<script src="\/i18n\.js"><\/script>/);
  const dom = page('vi');
  assert.equal(dom.window.document.querySelector('#owned').textContent, '保存');
  dom.window.close();
});
