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
  '描述需求，得到拆解步骤、配置草稿或 LOOP 与角色建议；绑定仓库后可改代码并发起 PR。',
  '聊聊你的想法，或交给我一件事',
  '告诉我接下来想做点什么',
  '可以这样开始',
  '项目快速接入',
  '检查运行环境',
  '选用交付流程（LOOP）',
  '填入环境检查问题',
  '填入流程选择问题',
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
  assert.match(html, /<script src="\/boot\.js" data-dictionary-src="\/i18n-en\.js"><\/script>/);
  assert.doesNotMatch(html, /<script src="\/i18n-en\.js"/);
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

test('English mode translates folded subagent statuses and counts', async (t) => {
  const window = await englishPage();
  t.after(() => window.close());
  assert.equal(window.lfTranslate('子 Agent 已完成'), 'Subagent completed');
  assert.equal(
    window.lfTranslate('子 Agent 运行中 ×2、子 Agent 已中断、子 Agent 失败、子 Agent 已停止、子 Agent 已取消'),
    'Subagent running ×2, Subagent interrupted, Subagent failed, Subagent stopped, Subagent cancelled',
  );
});

// Each value below is a dictionary key, so only the chat's own markup keeps it as typed.
test('English mode leaves names and messages people typed as written, even when they match the dictionary', async (t) => {
  const window = await englishPage();
  t.after(() => window.close());
  for (const text of ['保存', '取消', '个人']) assert.notEqual(window.lfTranslate(text), text);
  window.document.body.innerHTML = `
    <button class="session-link" data-i18n-skip-attrs="title" title="保存 · 个人 · Reply finished">
      <span data-i18n-skip="">保存</span>
      <span class="session-project-tag" data-i18n-skip="">取消</span>
      <span class="session-project-tag session-source-tag">定时</span>
    </button>
    <button class="session-link"><span>新对话</span></button>
    <div class="conversation-title"><button data-i18n-skip="" title="保存" aria-label="保存">保存</button></div>
    <div class="message-column"><div class="user-bubble" data-i18n-skip="">取消</div><div class="markdown" data-i18n-skip=""><p>保存</p></div><span class="live-elapsed">待审批</span></div>
    <section aria-label="个人的会话"><button class="sidebar-section-heading"><span data-i18n-skip="" title="个人">个人</span></button></section>
    <section aria-label="个人对话的会话"><button class="sidebar-section-heading"><span title="个人对话">个人对话</span></button></section>`;
  await new Promise((resolve) => window.setTimeout(resolve, 0));
  const $ = (selector) => window.document.querySelector(selector);
  const rows = window.document.querySelectorAll('.session-link');
  assert.equal(rows[0].querySelector('span').textContent, '保存');
  assert.equal(rows[0].getAttribute('title'), '保存 · 个人 · Reply finished');
  assert.equal(rows[0].querySelectorAll('.session-project-tag')[0].textContent, '取消');
  assert.equal(rows[0].querySelectorAll('.session-project-tag')[1].textContent, 'Scheduled');
  assert.equal(rows[1].textContent, 'New chat');
  assert.equal($('.conversation-title button').textContent, '保存');
  assert.equal($('.conversation-title button').getAttribute('aria-label'), '保存');
  assert.equal($('.user-bubble').textContent, '取消');
  assert.equal($('.markdown').textContent, '保存');
  assert.doesNotMatch($('.live-elapsed').textContent, HAN);
  const sections = window.document.querySelectorAll('section');
  assert.equal(sections[0].querySelector('span').textContent, '个人');
  assert.equal(sections[0].getAttribute('aria-label'), '个人 conversations');
  assert.doesNotMatch(sections[1].textContent, HAN);
  assert.doesNotMatch(sections[1].getAttribute('aria-label'), HAN);
});

test('English mode translates the placeholder in a chat sentence but not a name in the same slot', async (t) => {
  const window = await englishPage();
  t.after(() => window.close());
  assert.equal(window.lfTranslate('执行机器：LoopForge 云端'), 'Runner: LoopForge cloud');
  assert.equal(window.lfTranslate('执行机器：在线'), 'Runner: 在线');
  assert.equal(window.lfTranslate('运行环境：由 Agent 选择'), 'Environment: Let the agent choose');
  assert.equal(window.lfTranslate('运行环境：取消'), 'Environment: 取消');
  assert.equal(window.lfTranslate('移除引用 保存'), 'Remove reference 保存');
  assert.equal(window.lfTranslate('2 人发过言：张三、保存'), '2 people spoke: 张三、保存');
});
