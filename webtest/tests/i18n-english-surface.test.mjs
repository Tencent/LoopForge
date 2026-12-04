import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, settle, WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
// Pages also count full-width punctuation: a stray 。 after a name is still Chinese copy.
const CJK = /[㐀-鿿\u3000-\u303f\uff01\uff08\uff09\uff0c\uff1a\uff1b\uff1f]/;
const ATTRS = ['placeholder', 'title', 'aria-label', 'data-tip', 'data-tooltip', 'alt'];

async function englishWindow() {
  const dom = new JSDOM('<!doctype html><html data-lang="en"><body></body></html>', {
    runScripts: 'outside-only', url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  return dom.window;
}

function leftover(document) {
  const left = [];
  // pre and .markdown-body are skipped by i18n.js on purpose: commands, diffs and rendered Markdown stay as written.
  const skip = '[data-i18n-skip],script,style,noscript,pre,.markdown-body';
  const walk = (node) => {
    if (node.nodeType === 8) return;
    if (node.nodeType === 3) {
      const parent = node.parentElement;
      if (!parent || parent.closest(skip)) return;
      if (CJK.test(node.nodeValue || '')) left.push(node.nodeValue.trim());
      return;
    }
    if (node.nodeType !== 1 || node.closest?.(skip)) return;
    for (const name of ATTRS) {
      const value = node.getAttribute(name);
      if (value && CJK.test(value)) left.push(`${name}=${value.trim()}`);
    }
    for (const child of node.childNodes) walk(child);
  };
  walk(document.body);
  if (CJK.test(document.title || '')) left.push(`title=${document.title}`);
  return left;
}

// A standalone page as an English user opens it: boot.js reads the saved language.
async function standalonePage(name, script, hash, reply) {
  const html = await readFile(path.join(WEB_ROOT, name), 'utf8');
  const dom = new JSDOM(html, { runScripts: 'outside-only', url: `http://127.0.0.1/${name}${hash}` });
  const { window } = dom;
  window.localStorage.setItem('loopforge.lang', 'en');
  window.fetch = async (url) => {
    const body = reply(new URL(url, 'http://127.0.0.1/').pathname);
    return { ok: true, status: 200, json: async () => body };
  };
  for (const file of ['boot.js', 'i18n-en.js', 'i18n.js', script]) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  await new Promise((resolve) => setTimeout(resolve, 60));
  return window;
}

test('English mode leaves no Chinese in the static shell or the standalone pages', async () => {
  const pages = ['index.html', 'login.html', 'bot-approve.html', 'bot-bind.html', 'knowledge-oauth-done.html', 'gongfeng-oauth-done.html'];
  for (const name of pages) {
    const html = await readFile(path.join(WEB_ROOT, name), 'utf8');
    assert.match(html, /i18n\.js/, `${name} does not load the English dictionary`);
    const dom = new JSDOM(html.replace('<html', '<html data-lang="en"'), { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
    for (const file of ['i18n-en.js', 'i18n.js']) {
      new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
        .runInContext(dom.getInternalVMContext());
    }
    await new Promise((resolve) => setTimeout(resolve, 20));
    assert.deepEqual(leftover(dom.window.document), [], name);
    dom.window.close();
  }
});

test('the chat binding and approval pages read as English and keep names as typed', async () => {
  const signedIn = { user: { chineseName: '李四', isGuest: false } };
  const pending = { status: 'pending', channelName: '企业微信', botName: '研发助手', projectName: '支付项目', sender: '李*', loginName: 'lisi' };
  const bind = await standalonePage('bot-bind.html', 'bot-bind.js', `#request=${'a'.repeat(64)}`,
    (p) => (p === '/api/auth/current' ? signedIn : pending));
  assert.deepEqual(leftover(bind.document), [], 'bot-bind: account confirmation');
  assert.equal(bind.document.getElementById('account').textContent, '李四 · lisi');
  bind.document.getElementById('claim').click();
  await new Promise((resolve) => setTimeout(resolve, 60));
  assert.deepEqual(leftover(bind.document), [], 'bot-bind: confirmation command');
  bind.close();

  const linked = await standalonePage('bot-bind.html', 'bot-bind.js', `#request=${'a'.repeat(64)}`,
    (p) => (p === '/api/auth/current' ? signedIn : { status: 'confirmed', loginName: 'lisi' }));
  assert.match(linked.document.getElementById('content').textContent, /now linked to lisi\./);
  assert.deepEqual(leftover(linked.document), [], 'bot-bind: linked');
  linked.close();

  const draft = { status: 'pending', botName: '研发助手', projectName: '支付项目', expiresAt: '2026-12-05T00:00:00Z',
    operations: ['1. 新建需求「登录页优化」'], workflows: [], repositories: [{ id: 'r1', name: 'pay-api' }],
    newIssues: [{ index: 0, title: '登录页优化', workflowId: '', defaultWorkflowName: '', repositoryId: '', defaultRepositoryName: 'pay-api' }] };
  const approve = await standalonePage('bot-approve.html', 'bot-approve.js', `#draft=${'b'.repeat(32)}`,
    (p) => (p === '/api/auth/current' ? signedIn : draft));
  assert.deepEqual(leftover(approve.document), [], 'bot-approve: pending');
  assert.ok([...approve.document.querySelectorAll('option')].some((o) => o.textContent === 'Project default LOOP (Source default)'));
  approve.close();
});

test('English mode translates the copy that used to survive as mixed Chinese', async () => {
  const window = await englishWindow();
  const samples = [
    ['选择或新建 LOOP', 'Select or create a LOOP'],
    ['搜索 SkillHub 技能，如 pdf、代码评审、周报…', 'Search SkillHub skills, such as pdf, code review, weekly report…'],
    ['确认 Bot 将要执行的操作', 'Confirm what the bot is about to do'],
    ['创建后立即启动这个 LOOP', 'Start this LOOP right after creating it'],
    ['松开即可上传图片或文件', 'Drop to upload an image or file'],
    ['图片无法加载', 'Image failed to load'],
    ['项目 Key 不能为空', 'Project key is required'],
    ['已进入项目排队，获得名额后自动启动', 'Queued for this project. It starts when a slot is free.'],
    ['Helper · 未绑定聊天', 'Helper · No chat linked'],
    ['Helper · 群聊：研发群', 'Helper · Group: 研发群'],
    ['通知 2', 'Notification 2'],
    ['＋ 需求名称', '+ Requirement name'],
    ['代码审查 · 未绑定聊天', '代码审查 · No chat linked'],
  ];
  for (const [zh, en] of samples) assert.equal(window.lfTranslate(zh), en, zh);
  assert.equal(window.lfTranslate('走查账号'), '走查账号');
  window.close();
});

test('CSS pseudo-elements switch with the language', async () => {
  const chat = await readFile(path.join(WEB_ROOT, 'chat-codex.css'), 'utf8');
  const mcp = await readFile(path.join(WEB_ROOT, 'app/mcp.css'), 'utf8');
  assert.match(chat, /html\[data-lang="en"\] \.collab-image-thumb\.is-broken::after\{content:'Image failed to load'\}/);
  assert.match(chat, /html\[data-lang="en"\] #collaborationView \.ai-compose-box\.is-dragging::after\{content:'Drop to upload an image or file'\}/);
  assert.match(mcp, /html\[data-lang="en"\] :is\(#mcpView, #aiSchedulesView\) \.hui-select-trigger::before \{ content: "Scope"; \}/);
});

test('rendered English views leave no Chinese product copy', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const views = [
    'collaboration', 'issues', 'runs', 'approvals', 'sops', 'flow', 'agents', 'mcp',
    'observability', 'projects', 'settings', 'bots', 'aiSchedules', 'assets', 'knowledge',
  ];
  for (const view of views) {
    try { app.evaluate(`switchView(${JSON.stringify(view)})`); } catch { /* A view with empty fixture data can throw; the shell is still checked. */ }
    await settle(2);
  }
  const left = app.evaluate(`(() => {
    const HAN = /[㐀-鿿]/;
    const translate = window.lfTranslate;
    const skip = '[data-i18n-skip],[data-i18n-data],script,style,noscript,.monaco-editor,.xterm,.log-line,.run-log,.markdown-body,[contenteditable="true"]';
    const left = [];
    for (const el of document.querySelectorAll('body *')) {
      if (!(el instanceof Element) || el.closest(skip)) continue;
      for (const node of el.childNodes) {
        if (node.nodeType === 3 && HAN.test(node.nodeValue || '') && HAN.test(translate(node.nodeValue))) left.push(node.nodeValue.trim());
      }
      for (const name of ['placeholder','title','aria-label','data-tip','data-tooltip']) {
        const value = el.getAttribute(name);
        if (value && HAN.test(value) && HAN.test(translate(value))) left.push(name + '=' + value.trim());
      }
    }
    return [...new Set(left)];
  })()`);
  assert.deepEqual([...left], []);
});
