import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[\u3400-\u9fff]/;
const ATTRS = ['placeholder', 'title', 'aria-label', 'data-tip', 'data-tooltip'];

// A page in English mode: i18n.js rewrites the Chinese copy with i18n-en.js.
async function englishPage(html) {
  const dom = new JSDOM(html.replace('<html', '<html data-lang="en"'), { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  return dom.window;
}

function leftoverChinese(roots) {
  const left = [];
  for (const root of roots) {
    for (const el of [root, ...root.querySelectorAll('*')]) {
      if (el.closest('[data-i18n-skip]')) continue;
      for (const node of el.childNodes) if (node.nodeType === 3 && HAN.test(node.nodeValue)) left.push(node.nodeValue.trim());
      for (const name of ATTRS) {
        const value = el.getAttribute(name);
        if (value && HAN.test(value)) left.push(`${name}="${value}"`);
      }
    }
  }
  return left;
}

test('English mode leaves no Chinese in the navigation, the top bar or the 个人配置 heading', async () => {
  const window = await englishPage(await readFile(path.join(WEB_ROOT, 'index.html'), 'utf8'));
  const { document } = window;
  const roots = [...document.querySelectorAll('#platformRail, #settingsSidebar, .topbar, #settingsView .page-heading')];
  assert.equal(roots.length, 4);
  assert.deepEqual(leftoverChinese(roots), []);
  assert.equal(document.querySelector('#settingsSidebar [data-view="settings"] .nav-label').textContent, 'Personal settings');
  assert.equal(document.querySelector('#platformRail [data-view="observability"]').dataset.tooltip, 'Usage');
  window.close();
});

test('English mode translates every page title and the copy the app renders into the navigation', async (t) => {
  const app = await loadApp({ dispatchReady: false });
  t.after(app.close);
  const window = await englishPage('<html><body></body></html>');
  const titles = app.evaluate('viewTitles()');
  const untranslated = Object.entries(titles).filter(([, zh]) => HAN.test(window.lfTranslate(zh)));
  assert.deepEqual(untranslated, []);
  for (const text of ['收起设置导航', '展开设置导航', '收起导航', '展开导航', '返回首页', '拖动调整侧栏宽度，双击恢复默认', '调整侧栏宽度',
    'alice (alice) · 点击查看个人信息', '当前为访客身份 · 点击查看个人信息', '认证换票未通过 · 点击查看个人信息',
    '重试策略', '合并请求', '这次运行已有评测在进行']) {
    assert.doesNotMatch(window.lfTranslate(text), HAN, text);
  }
  window.close();
});

test('the profile appearance group and each theme are translated in English', async (t) => {
  const app = await loadApp({ dispatchReady: false });
  t.after(app.close);
  const segment = app.evaluate('themeSegmentHTML()');
  const window = await englishPage('<html><body>' + segment + '</body></html>');
  t.after(() => window.close());
  const document = window.document;
  assert.equal(document.querySelector('#uppThemeLabel').textContent, 'Appearance');
  assert.deepEqual(Array.from(document.querySelectorAll('[data-theme-pref]'), el => el.textContent.trim()), ['Light', 'Dark', 'System default']);
});

test('English mode translates the LOOP evaluation and writeback action', async (t) => {
  const app = await loadApp({ dispatchReady: false });
  t.after(app.close);
  const window = await englishPage('<html><body></body></html>');
  t.after(() => window.close());
  const panel = window.document.createElement('div');
  panel.innerHTML = app.evaluate("runEvalPaneHTML({id:'run-english',status:'succeeded'})");
  window.document.body.append(panel);
  await new Promise(resolve => window.setTimeout(resolve, 0));

  assert.equal(panel.querySelector('h3').textContent, 'LOOP run evaluation');
  assert.equal(window.lfTranslate('打开 LOOP'), 'Open LOOP');
  assert.equal(window.lfTranslate('暂时无法打开回写后的 LOOP，请刷新后再试。'),
    'Could not open the updated LOOP. Refresh and try again.');
});

test('English mode translates the 个人配置 credential panel and the hints that point to it', async (t) => {
  const app = await loadApp({ dispatchReady: false });
  t.after(app.close);
  const window = await englishPage('<html><body></body></html>');
  const panel = window.document.createElement('div');
  panel.innerHTML = app.evaluate('credentialPanelHTML({})');
  window.document.body.append(panel);
  await new Promise((resolve) => window.setTimeout(resolve, 0));
  assert.deepEqual(leftoverChinese([panel]), []);
  for (const text of ['需由责任人本人在个人配置中配置', '个人配置 · 一次配齐', '打开个人配置 →', 'CodeBuddy 使用个人配置中保存的 API Key',
    '到个人配置补充 Codex API Key', '将使用个人配置中的 API 凭证', '已切换；请先到个人配置补充该 CLI 的 API Key', '去个人配置配置',
    '请先在个人配置中配置自己的 CodeBuddy API Key', '请先配置个人 CodeBuddy API Key',
    '使用仓库进行需求分析、访问私有代码或提交 PR 前，请先配置 Git 访问令牌。LOOP 使用需求责任人的 Token，未指定时使用项目 Owner 的 Token。',
    // The shared-key refusal lists the allowed models, so only its two sentences are in the dictionary.
    '平台共享 CodeBuddy 支持以下模型（glm-5.1、kimi-k2.6）。使用其他模型时，请选择已配置个人凭据的执行器']) {
    assert.doesNotMatch(window.lfTranslate(text), HAN, text);
  }
  assert.equal(window.lfTranslate('平台共享 CodeBuddy 支持以下模型（glm-5.1、kimi-k2.6）。使用其他模型时，请选择已配置个人凭据的执行器'),
    'Platform-shared CodeBuddy supports these models (glm-5.1, kimi-k2.6). For other models, select an executor with your own credentials');
  window.close();
});

test('English mode translates the missing-credential copy of every CLI', async () => {
  const window = await englishPage('<html><body></body></html>');
  const labels = ['Codex', 'Claude Code', 'OpenCode', 'Cursor', 'Cursor CLI', 'Antigravity', 'Kimi Code', 'Pi', 'DeepSeek Harness', 'ZCode'];
  for (const text of [
    'Kiro CLI 不可用：请在平台或默认执行机器上安装 kiro-cli 并运行 kiro-cli login（订阅登录）',
    'Kiro CLI 未就绪：请在平台或执行机器上安装 kiro-cli 并运行 kiro-cli login',
    ...labels.map((name) => `请先在个人配置中配置 ${name} API Key 后再使用 ${name} 模型`),
  ]) {
    assert.doesNotMatch(window.lfTranslate(text), HAN, text);
  }
  assert.equal(window.lfTranslate('请先在个人配置中配置 Codex API Key 后再使用 Codex 模型'), 'Set your Codex API key in Personal settings before using Codex models');
  // The CodeBuddy wording keeps its existing translation.
  assert.equal(window.lfTranslate('请先在个人配置中配置自己的 CodeBuddy API Key'), 'Set your own CodeBuddy API key in Personal settings first');
  window.close();
});

test('English mode translates how a requirement that never ran will be handled', async (t) => {
  const app = await loadApp({ dispatchReady: false });
  t.after(app.close);
  const window = await englishPage('<html><body></body></html>');
  const copy = JSON.parse(app.evaluate(`
    const pid=state.projectFilter||state.data.projects[0].id;
    const none={id:'iss-none',projectId:pid,number:61,kind:'requirement',source:'local',status:'backlog',title:'x',sopMode:'none'};
    const bound={...none,id:'iss-sop',sopMode:'',workflowId:state.data.workflows[0].id};
    state.data.tasks=[];state.data.runs=[];
    const outcome=issueOutcome(none),actor=issueActor(none);
    JSON.stringify([outcome.title,outcome.short,outcome.body,actor.title,actor.sub,
      issueTriggerLabel(none,{issue:none},false),issueTriggerLabel(bound,{issue:bound},false)]);
  `));
  for (const text of copy) assert.doesNotMatch(window.lfTranslate(text), HAN, text);
  window.close();
});
