import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;

async function englishPage() {
  const dom = new JSDOM('<html data-lang="en"><body></body></html>', { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  return dom.window;
}

const HOME = [
  '从需求到分步交付。',
  '聊聊你的想法，或交给我一件事',
  '告诉我接下来想做点什么',
  '可以这样开始',
  '项目快速接入',
  '检查运行环境',
  '选用交付流程（LOOP）',
  '填入环境检查问题',
  '填入流程选择问题',
  '查看交付示例',
  '新对话',
  '个人',
  '定时任务',
  '展开其余 142 条',
  '3 条未读',
  '2 个运行中',
  'LoopForge 云端',
  '默认',
  '思考强度',
  '请求批准',
  '添加一个执行器即可开始对话',
  '隐藏会话侧边栏',
  '显示会话侧边栏',
  '正在回复',
  '回复失败',
  '有新回复未读',
  '排队中的消息',
  '打断当前回复，立即发送这条',
  '图片与文件',
];

test('the chat frame loads the same English rewrite as the shell', async () => {
  const html = await readFile(path.join(WEB_ROOT, '../chatbot/index.html'), 'utf8');
  assert.match(html, /<script src="\/boot\.js"><\/script>/);
  assert.match(html, /<script src="\/i18n-en\.js"><\/script>/);
  assert.match(html, /<script src="\/i18n\.js"><\/script>/);
});

test('English mode translates the chat home, including counts and named controls', async (t) => {
  const window = await englishPage();
  t.after(() => window.close());
  for (const text of HOME) assert.doesNotMatch(window.lfTranslate(text), HAN, text);
  assert.equal(window.lfTranslate('从需求到分步交付。'), 'From a requirement to step-by-step delivery.');
  assert.equal(window.lfTranslate('展开其余 142 条'), 'Show 142 more');
  assert.equal(window.lfTranslate('执行机器：LoopForge 云端'), 'Runner: LoopForge cloud');
  const project = window.lfTranslate('当前项目：规划边，切换项目');
  assert.match(project, /规划边/);
  assert.doesNotMatch(project, /切换项目|当前项目/);
  const member = window.lfTranslate('你不是「规划边」的成员，只能查看这个会话。加入项目后可以继续聊。');
  assert.match(member, /规划边/);
  assert.doesNotMatch(member, /成员|只能查看/);
});

test('English mode leaves a conversation title as typed', async (t) => {
  const window = await englishPage();
  t.after(() => window.close());
  const title = '修复 Inventory.remove 的两个缺陷';
  assert.notEqual(window.lfTranslate(title), title);
  window.document.body.innerHTML = `<button class="session-link"><span>${title}</span><span class="session-project-tag session-source-tag">定时</span></button>`;
  await new Promise((resolve) => window.setTimeout(resolve, 0));
  const spans = window.document.querySelectorAll('.session-link > span');
  assert.equal(spans[0].textContent, title);
  assert.equal(spans[1].textContent, 'Scheduled');
});
