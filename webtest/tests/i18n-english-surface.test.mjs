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

test('built-in project names and new role presets render in English before editing', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    state.data.projects=[{id:'welcome',key:'LOOP',name:'LoopForge 体验项目'},{id:'custom',key:'QA',name:'交班项目'}];
    state.projectFilter='welcome';
    renderProjectSwitcher();
    openAgentWizard();
  `);
  const options = [...app.document.querySelectorAll('#projectSwitcher option')];
  assert.equal(options[0].textContent, 'LOOP · LoopForge demo project');
  assert.equal(options[1].textContent, 'QA · 交班项目');
  const grid = app.document.querySelector('#agentPresetHost');
  assert.doesNotMatch(grid.textContent, HAN);
  grid.querySelector('[data-agent-preset="coordinator"]').click();
  const form = app.document.querySelector('#agentForm');
  assert.equal(form.elements.name.value, 'Delivery coordinator');
  assert.match(form.elements.description.value, /Checks the pull request/);
  assert.match(app.evaluate('state.agentDraft.prompt'), /Verify the pull request/);
});

test('English role cards and editors preserve names and descriptions supplied by the project', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    state.data.agents=[{id:'generic-project-refund-review',projectId:state.projectFilter,name:'需求定型',description:'需求定型',prompt:'需求定型',version:1}];
    switchView('agents');
  `);
  const card = app.document.querySelector('[data-agent-id="generic-project-refund-review"]');
  assert.ok(card);
  card.click();
  await settle(3);
  assert.equal(card.querySelector('b').textContent, '需求定型');
  assert.equal(card.querySelector('small').textContent, '需求定型');
  assert.equal(app.document.querySelector('#agentWizardTitle').textContent, 'Edit 需求定型');
  assert.equal(app.document.querySelector('#agentForm').elements.name.value, '需求定型');
});

test('English shared sandbox detail translates the display name and built-in LOOP reference', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    state.data.sandboxes=[{id:'generic-docker',name:'Docker 隔离沙箱',projectId:'platform',shared:true,driver:'docker'}];
    state.data.workflows=[{id:'welcome-workflow',name:'平台验收 · 脚本与审批',sandboxProfileId:'generic-docker'}];
    state.sandboxScope='shared';
    switchView('sandboxes');
    state.assetQuery='Docker sandbox';
    renderAssets();
  `);
  const card = app.document.querySelector('[data-asset-id="generic-docker"]');
  assert.ok(card, 'the localized name is searchable');
  card.click();
  await settle(3);
  const field = app.document.querySelector('#assetFieldName');
  assert.equal(field.disabled, true);
  assert.equal(field.value, 'Docker sandbox');
  assert.match(app.document.querySelector('[data-asset-refs]').textContent, /Platform check · script & approval/);
  assert.equal(app.evaluate('state.data.sandboxes[0].name'), 'Docker 隔离沙箱');
});

test('English shared rule list translates the platform rule and keeps project copies', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    state.data.rules=[
      {id:'public-engineering',name:'工程与验证约束',shared:true,description:'',content:'先阅读仓库约束',priority:100},
      {id:'public-engineering-e2e-auto',name:'工程与验证约束',projectId:'e2e-auto',shared:true,description:'',content:'先阅读仓库约束',priority:100}
    ];
    state.ruleScope='shared';
    switchView('rules');
    renderAssets();
  `);
  const platformCard = app.document.querySelector('[data-asset-id="public-engineering"]');
  assert.ok(platformCard);
  assert.equal(platformCard.querySelector('h3').textContent, 'Engineering and verification rules');
  // An adopted copy is project data: the saved name stays as typed.
  const copyCard = app.document.querySelector('[data-asset-id="public-engineering-e2e-auto"]');
  assert.ok(copyCard);
  assert.equal(copyCard.querySelector('h3').textContent, '工程与验证约束');
  assert.equal(app.evaluate("catalogRuleDisplayName('工程与验证约束','public-engineering')"), 'Engineering and verification rules');
  assert.equal(app.evaluate("catalogRuleDisplayName('工程与验证约束','public-engineering-e2e-auto')"), '工程与验证约束');
});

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

// Generic captions the component sets in the page language when it renders or opens
// (setRepoDrawerCaptions, the SkillHub toolbar); a dictionary entry would rewrite names.
const COMPONENT_CAPTIONS = '#repoDrawerBranchHead,#repoDrawerRename,#skillhubCategory,#skillhubSort';

function leftover(document) {
  const left = [];
  // pre and .markdown-body are skipped by i18n.js on purpose: commands, diffs and rendered Markdown stay as written.
  const skip = '[data-i18n-skip],script,style,noscript,pre,.markdown-body,' + COMPONENT_CAPTIONS;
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
async function standalonePage(name, script, hash, reply, lang = 'en') {
  const html = await readFile(path.join(WEB_ROOT, name), 'utf8');
  const dom = new JSDOM(html, { runScripts: 'outside-only', url: `http://127.0.0.1/${name}${hash}` });
  const { window } = dom;
  window.localStorage.setItem('loopforge.lang', lang);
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

test('the injected build badge localizes its title while keeping the full commit', async (t) => {
  const window = await englishWindow();
  t.after(() => window.close());
  const commit = '7c7148e9524ea5571ebf1b970339e0a7ddfd5f9d';
  const originalTitle = '镜像版本 ' + commit;
  const badge = window.document.createElement('span');
  badge.className = 'loopforge-build';
  badge.title = originalTitle;
  badge.textContent = commit.slice(0, 7);
  const unrelated = window.document.createElement('span');
  unrelated.title = originalTitle;
  window.document.body.append(badge, unrelated);
  await settle(2);
  assert.equal(badge.title, 'Build commit ' + commit);
  assert.equal(badge.textContent, commit.slice(0, 7));
  assert.equal(unrelated.title, originalTitle);
});

test('the scheduled prompt editor translates shadow DOM even when controls are mounted later', async (t) => {
  const window = await englishWindow();
  t.after(() => window.close());
  const host = window.document.createElement('div');
  window.document.body.append(host);
  const editor = host.attachShadow({ mode: 'open' });
  editor.innerHTML = '<label>提示词</label>';
  window.lfTranslateRoot(editor);
  assert.equal(editor.querySelector('label').textContent, 'Prompt');
  const button = window.document.createElement('button');
  button.textContent = '＋ 引用项目资产';
  button.setAttribute('aria-label', '引用平台对象');
  editor.append(button);
  await settle(2);
  assert.equal(button.textContent, '+ Reference a project asset');
  assert.equal(button.getAttribute('aria-label'), 'Reference a platform asset');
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
});

// The server writes these lines as fixed wording around names (internal/httpapi/bot_drafts.go).
const approvalDraft = (overrides = {}) => ({
  status: 'pending', botName: '研发助手', projectName: '支付项目', expiresAt: '2026-12-05T00:00:00Z',
  operations: ['1. 保存需求：分支（仓库：分支）（LOOP：分支）'],
  workflows: [{ id: 'w-zh', name: '分支' }, { id: 'w-en', name: 'Branch' }],
  repositories: [{ id: 'r-zh', name: '分支' }, { id: 'r-en', name: 'Branch' }],
  newIssues: [{ index: 0, title: '分支', workflowId: '', defaultWorkflowName: '', repositoryId: '', defaultRepositoryName: '分支' }],
  ...overrides,
});
const approvalPage = (draft, lang) => standalonePage('bot-approve.html', 'bot-approve.js', `#draft=${'b'.repeat(32)}`,
  (p) => (p === '/api/auth/current' ? { user: { isGuest: false } } : draft), lang);
const optionTexts = (document, selector) => [...document.querySelectorAll(`${selector} option`)].map((o) => [o.value, o.textContent]);

test('the approval page keeps LOOP and repository names apart in English mode', async () => {
  const page = await approvalPage(approvalDraft(), 'en');
  const { document } = page;
  assert.deepEqual(optionTexts(document, 'select.wf'), [['', 'Project default LOOP (Source default)'], ['w-zh', '分支'], ['w-en', 'Branch']]);
  assert.deepEqual(optionTexts(document, 'select.repo'), [['', 'Project default repository (分支)'], ['r-zh', '分支'], ['r-en', 'Branch']]);
  assert.equal(document.querySelector('ol li').textContent, 'Save requirement: 分支（仓库：分支）（LOOP：分支）');
  assert.deepEqual(leftover(document), [], 'bot-approve: pending');
  page.close();
});

test('the approval page translates the fixed result wording and keeps names as typed', async () => {
  const results = ['已完成：保存需求：分支（LOOP：分支）', '已启动：分支（运行 run-1）', '未启动：分支（没有可用的执行机器）'];
  const english = await approvalPage(approvalDraft({ status: 'executed', results }), 'en');
  assert.deepEqual([...english.document.querySelectorAll('ol')[1].children].map((li) => li.textContent), [
    'Done: Save requirement: 分支（LOOP：分支）', 'Started: 分支（运行 run-1）', 'Not started: 分支（没有可用的执行机器）',
  ]);
  english.close();
  // Chinese mode prints every server line exactly as it arrived.
  const chinese = await approvalPage(approvalDraft({ status: 'executed', results }), 'zh');
  const lists = chinese.document.querySelectorAll('ol');
  assert.deepEqual([...lists[0].children].map((li) => li.textContent), ['保存需求：分支（仓库：分支）（LOOP：分支）']);
  assert.deepEqual([...lists[1].children].map((li) => li.textContent), results);
  chinese.close();
});

test('a requirement title that looks like a repository note is shown as supplied', async () => {
  const line = '1. 保存需求：修复登录（仓库：旧仓库）（仓库：新仓库）';
  const page = await approvalPage(approvalDraft({ operations: [line] }), 'en');
  assert.equal(page.document.querySelector('ol li').textContent, 'Save requirement: 修复登录（仓库：旧仓库）（仓库：新仓库）');
  page.close();
});

test('the manual run dialog keeps LOOP names apart in English mode', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`state.data.workflows=[
    {id:'w-zh',projectId:state.projectFilter,name:'分支',enabled:true,status:'published',nodes:[{id:'n',type:'agent'}]},
    {id:'w-en',projectId:state.projectFilter,name:'Branch',enabled:true,status:'published',nodes:[{id:'n',type:'agent'}]}];
    runnableWorkflowOptions=()=>state.data.workflows;openRunModal('w-zh')`);
  await settle(2);
  const markup = app.document.querySelector('#runWorkflowChoice').innerHTML;
  // Move the options into a page with the real translation observer.
  const window = await englishWindow();
  const select = window.document.createElement('select');
  select.innerHTML = markup;
  window.document.body.append(select);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.deepEqual([...select.options].map((o) => [o.value, o.textContent]), [['w-zh', '分支'], ['w-en', 'Branch']]);
  window.close();
});

test('the LOOP catalog translates scope counts and keeps the name in its accessible label', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const rendered = app.evaluate(`(() => {
    const workflow = { id: 'project-workflow', projectId: state.projectFilter, name: '新建项目', nodes: [] };
    state.data.workflows = [workflow, { id: 'builtin-workflow', name: 'Release review', generic: true, nodes: [] }];
    state.sopScope = 'project';
    renderSOPCatalog();
    const card = document.querySelector('[data-sop="project-workflow"]').outerHTML;
    const projectCount = document.querySelector('#sopOverview .overview-metric.primary small').textContent;
    state.sopScope = 'generic';
    renderSOPCatalog();
    const genericCount = document.querySelector('#sopOverview .overview-metric.primary small').textContent;
    return { card, projectCount, genericCount };
  })()`);
  assert.equal(rendered.projectCount, '1 project LOOP');
  assert.equal(rendered.genericCount, '1 built-in LOOP');
  const window = await englishWindow();
  t.after(() => window.close());
  window.document.body.insertAdjacentHTML('beforeend', rendered.card);
  await settle(2);
  assert.equal(window.document.querySelector('[data-sop="project-workflow"]').getAttribute('aria-label'), 'Open LOOP designer: 新建项目');
});

test('every option that lists a name someone typed keeps it as typed', async () => {
  // A name in a picker must never meet a dictionary entry: two different LOOPs would read alike.
  const files = ['app/runners.js', 'app/issue-drawer.js', 'app/issues.js', 'app/evolution-home.js', 'app/sync-schedule.js', 'app/composer.js',
    'app/assets.js', 'app/observability-dashboard.js', 'evolution.js', 'app/flows.js', 'app/bots.js', 'app/projects.js', 'app/runs.js', 'app/agents.js'];
  const unmarked = [];
  for (const file of files) {
    const code = await readFile(path.join(WEB_ROOT, file), 'utf8');
    for (const m of code.matchAll(/<option\b([^>]*)>\$\{escapeHTML\((?:w|r|p|x|b|s|n|stale|executor)\??\.name/g)) {
      if (!/data-i18n-skip/.test(m[1])) unmarked.push(`${file}: ${m[0].slice(0, 80)}`);
    }
  }
  assert.deepEqual(unmarked, []);
});

test('a rule keeps typed LOOP names after selection and translates step counts', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const markup = app.evaluate(`(() => {
    const host = document.createElement('div');
    host.id = 'ruleSOPPicker';
    host.dataset.ids = JSON.stringify(['selected']);
    document.body.append(host);
    runnableWorkflowOptions = () => [
      { id: 'selected', name: '新建项目', nodes: [{}] },
      { id: 'available', name: '查看详情', nodes: [{}, {}] },
    ];
    renderRuleSOPPicker();
    return host.innerHTML;
  })()`);
  const window = await englishWindow();
  t.after(() => window.close());
  const picker = window.document.createElement('div');
  picker.innerHTML = markup;
  window.document.body.append(picker);
  await settle(2);
  const tag = picker.querySelector('[data-remove-rule-sop="selected"]');
  assert.equal(tag.firstChild.nodeValue, '新建项目 · 1 step');
  assert.equal(tag.title, 'Click to remove');
  assert.equal(picker.querySelector('option[value="available"]').textContent, '查看详情 · 2 steps');
});

test('generic single words are not dictionary entries, so a name made of one stays as typed', async () => {
  // A LOOP, runner, model or rule named like a caption must keep its name in every picker and filter.
  const window = await englishWindow();
  for (const word of ['分支', '分类', '排序', '改名', '整理', '条件', '站点', '流水线', '渠道', '返回', '飞书', '钉钉', '企业微信', '单聊', '角色名']) {
    assert.equal(window.lfTranslate(word), word, word);
  }
  window.close();
});

test('bot instructions tell the member to send /bind', async () => {
  const window = await englishWindow();
  assert.equal(window.lfTranslate('请回到聊天中，向机器人发送“绑定账号”获取新链接。'), 'Go back to the chat and send /bind to the bot to get a new link.');
  assert.equal(window.lfTranslate('点击刷新获取成员；列表为空时，请成员先在单聊中向 Bot 发送“绑定账号”完成绑定。'), 'Click refresh to load members. If the list is empty, ask them to send /bind to the bot in a direct chat.');
  window.close();
});

test('the role prompt placeholder is translated after the browser decodes its line breaks', async () => {
  const window = await englishWindow();
  const host = window.document.createElement('div');
  host.innerHTML = '<textarea placeholder="写清它是谁、做什么、按什么顺序、哪些事不能做。&#10;&#10;例如：你是 Issue 根因分析师，只分析不修改。读 Issue 和相关源码，把根因定位到具体文件和函数，写进 fix-plan.md。先复现，再缩小范围，最后给出修复步骤。不要改业务代码，也不要跑测试。"></textarea>';
  window.document.body.append(host);
  await settle(3);
  const placeholder = host.querySelector('textarea').getAttribute('placeholder');
  assert.match(placeholder, /^Say who it is, what it does/);
  assert.match(placeholder, /\n\nExample: You are an issue root-cause analyst/);
  window.close();
});

test('a requirement title that matches a product label stays as typed', async (t) => {
  const window = await englishWindow();
  t.after(() => window.close());
  // These keys stay in the product dictionary. The DOM pass must still leave a title alone.
  for (const title of ['检查凭据', '同步到 TAPD', 'PR 评审 · 自动预审', 'TAPD 集成']) {
    assert.notEqual(window.lfTranslate(title), title, title);
    assert.equal(window.lfTranslateExact(title), title, title);
  }
  const host = window.document.createElement('div');
  host.innerHTML = `
    <div class="issue-title-cell"><b title="检查凭据">检查凭据</b></div>
    <h1 id="issueDetailTitle">同步到 TAPD</h1>
    <h4 data-i18n-data title="PR 评审 · 自动预审"><b>PR 评审 · 自动预审</b></h4>
    <h4 data-i18n-data title="TAPD 集成">TAPD 集成</h4>`;
  window.lfTranslateRoot(host);
  window.document.body.append(host);
  assert.equal(host.querySelector('.issue-title-cell b').textContent, '检查凭据');
  assert.equal(host.querySelector('.issue-title-cell b').getAttribute('title'), '检查凭据');
  assert.equal(host.querySelector('#issueDetailTitle').textContent, '同步到 TAPD');
  const cards = [...host.querySelectorAll('h4')];
  assert.equal(cards[0].textContent.trim(), 'PR 评审 · 自动预审');
  assert.equal(cards[0].getAttribute('title'), 'PR 评审 · 自动预审');
  assert.equal(cards[1].textContent.trim(), 'TAPD 集成');
  assert.equal(cards[1].getAttribute('title'), 'TAPD 集成');

  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  assert.equal(app.evaluate(`evoProductName('工程与验证约束','agent','custom-role')`), '工程与验证约束');
  assert.equal(app.evaluate(`evoProductName('工程与验证约束','rule','public-engineering')`), 'Engineering and verification rules');
  const titled = app.document.createElement('div');
  titled.className = 'issue-title-cell';
  titled.innerHTML = app.evaluate(`issueTitleMarkup('【检查凭据】排查容器报错')`);
  app.document.body.append(titled);
  const rollback = app.document.createElement('div');
  rollback.innerHTML = app.evaluate(`evoSOPVersionsTableHTML([
    { version: 'v2', current: false, rollbackVersion: 1, assetKind: 'agent', assetId: 'custom-role', assetName: '工程与验证约束', metrics: {} },
    { version: 'v2', current: false, rollbackVersion: 1, assetKind: 'rule', assetId: 'public-engineering', assetName: '工程与验证约束', metrics: {} },
    { version: 'v2', current: false, rollbackVersion: 1, assetKind: 'agent', assetId: 'body-role', assetName: '当前正文', metrics: {} }
  ], [
    { kind: 'agent', id: 'custom-role', name: '工程与验证约束' },
    { kind: 'rule', id: 'public-engineering', name: '工程与验证约束' },
    { kind: 'agent', id: 'body-role', name: '当前正文' }
  ])`);
  app.document.body.append(rollback);
  // loadApp stubs MutationObserver, so walk the rendered buttons explicitly.
  app.evaluate(`lfTranslateRoot(document.body)`);
  const labels = [...app.document.querySelectorAll('[data-evo-rollback]')].map((node) => ({
    text: node.textContent,
    title: node.getAttribute('title'),
    id: node.getAttribute('data-id'),
  }));
  assert.equal(labels.find((item) => item.id === 'custom-role').text, 'Roll back “工程与验证约束” to v1');
  assert.equal(labels.find((item) => item.id === 'custom-role').title, 'Roll “工程与验证约束” back to v1');
  assert.equal(labels.find((item) => item.id === 'public-engineering').text, 'Roll back “Engineering and verification rules” to v1');
  const bodyRole = labels.find((item) => item.id === 'body-role');
  assert.equal(bodyRole.text, 'Roll back “当前正文” to v1');
  assert.equal(bodyRole.title, 'Roll “当前正文” back to v1');
  const chip = titled.querySelector('.issue-title-tag');
  assert.equal(chip.textContent, '检查凭据');
  assert.equal(chip.getAttribute('title'), '检查凭据');
  assert.equal(titled.querySelector('b').textContent, '排查容器报错');
});

test('the generic captions are translated where they render', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate('setRepoDrawerCaptions()');
  assert.equal(app.document.getElementById('repoDrawerBranchHead').textContent, 'Branches');
  assert.equal(app.document.getElementById('repoDrawerRename').textContent, 'Rename');
  assert.equal(app.evaluate(`edgeConditionLabel({condition:{type:'route',values:[]}})`), 'Condition');
  assert.equal(app.evaluate(`botChannelLabel('feishu')`), 'Feishu');
  assert.match(await readFile(path.join(WEB_ROOT, 'app/skillhub.js'), 'utf8'), /setAttribute\('aria-label',lfT\('分类','Category'\)\)[^\n]*setAttribute\('aria-label',lfT\('排序','Sort'\)\)/);
  const zh = await loadApp({ lang: 'zh' });
  t.after(zh.close);
  zh.evaluate('setRepoDrawerCaptions()');
  assert.equal(zh.document.getElementById('repoDrawerBranchHead').textContent, '分支');
  assert.equal(zh.evaluate(`botChannelLabel('feishu')`), '飞书');
});

test('notification Bot options take the chat type and state from the data', async (t) => {
  const bots = `[
    {id:'a',name:'值班 Bot',enabled:true,target:{type:'group',name:'研发值班（停用）'}},
    {id:'b',name:'A · 群聊：B',enabled:true,target:{type:'single',name:'Alice'}},
    {id:'c',name:'旧 Bot',enabled:false,target:null}]`;
  const en = await loadApp({ lang: 'en' });
  t.after(en.close);
  assert.deepEqual(JSON.parse(en.evaluate(`JSON.stringify(${bots}.map(b=>notificationBotLabel(b,true)))`)), [
    '值班 Bot · Group: 研发值班（停用）', 'A · 群聊：B · Direct: Alice', '旧 Bot · No chat linked (disabled)',
  ]);
  const zh = await loadApp({ lang: 'zh' });
  t.after(zh.close);
  // Chinese keeps the exact label the editor always rendered.
  assert.deepEqual(JSON.parse(zh.evaluate(`JSON.stringify(${bots}.map(b=>notificationBotLabel(b,true)))`)), [
    '值班 Bot · 群聊：研发值班（停用）', 'A · 群聊：B · 单聊：Alice', '旧 Bot · 未绑定聊天（停用）',
  ]);
});

test('each image removal button announces its own file name', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`reqAttachments.push({kind:'image',name:'分支.png',url:'blob:a',size:1},{kind:'image',name:'Branch.png',url:'blob:b',size:1});renderReqAttachments()`);
  const markup = app.document.getElementById('reqImages').innerHTML;
  const window = await englishWindow();
  const list = window.document.createElement('ul');
  list.innerHTML = markup;
  window.document.body.append(list);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.deepEqual([...list.querySelectorAll('.req-att-remove')].map((b) => b.getAttribute('aria-label')), ['Remove 分支.png', 'Remove Branch.png']);
  assert.deepEqual([...list.querySelectorAll('.req-att-thumb-btn')].map((b) => b.getAttribute('aria-label')), ['Preview image 分支.png', 'Preview image Branch.png']);
  window.close();
});

test('a complete action label on the approval page is translated on its own', async () => {
  const page = await approvalPage(approvalDraft({ status: 'executed', operations: ['1. 保存仓库'], results: ['已完成：保存仓库'] }), 'en');
  const lists = page.document.querySelectorAll('ol');
  assert.equal(lists[0].textContent, 'Save repository');
  assert.equal(lists[1].textContent, 'Done: Save repository');
  page.close();
});

test('every Bot setup screen reads as English for WeCom, Feishu and DingTalk', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const panes = ['botCredentialPaneHTML', 'botTenantPaneHTML', 'botDingTalkTenantPaneHTML', 'botTargetPaneHTML', 'botPushTargetPaneHTML', 'botTestPaneHTML', 'botRowHTML', 'botCredentialPreparationHTML', 'botCorpFieldHTML', 'botChannelFieldHTML', 'botWriteFieldHTML'];
  const left = app.evaluate(`(() => {
    const HAN = /[\u3400-\u9fff]/, out = new Set();
    // Commands the bot has to receive as written.
    const commands = /“(绑定账号|开启新会话)”/g;
    for (const channel of ['wecom', 'feishu', 'dingtalk', 'wecom_webhook']) for (const tenantState of ['awaiting_confirmation', 'locked', 'conflict']) for (const fn of ${JSON.stringify(panes)}) {
      botUI.sessions = [];
      botUI.selected = {id:'b1',projectId:state.projectFilter,ownerId:'user-1',name:'Ops Bot',botId:'x',channel,enabled:true,tenantState,tenantExpected:'ding123',
        tenantCandidate:{tenantKey:'t1',conflict:'t2',receivedAt:'2026-12-01T00:00:00Z'},tenantName:'某企业',tenantKey:'t1',
        target:{id:'t',type:'single',name:'Alice',verifiedAt:'2026-12-01'},secretConfigured:true,health:'ready',connection:'connected'};
      const host = document.createElement('div');
      host.innerHTML = window[fn](botUI.selected, true) || '';
      for (const el of [host, ...host.querySelectorAll('*')]) {
        if (el.closest('[data-i18n-skip],[data-i18n-data],code,pre')) continue;
        for (const n of el.childNodes) if (n.nodeType === 3 && HAN.test(window.lfTranslate(n.nodeValue).replace(commands, ''))) out.add(fn + ': ' + n.nodeValue.trim());
        for (const a of ['placeholder', 'title', 'aria-label']) { const v = el.getAttribute(a); if (v && HAN.test(window.lfTranslate(v))) out.add(fn + ': ' + a + '=' + v); }
      }
    }
    return JSON.stringify([...out]);
  })()`);
  assert.deepEqual(JSON.parse(left), []);
  for (const channel of ['wecom', 'feishu', 'dingtalk']) {
    const form = app.document.createElement('div');
    form.innerHTML = app.evaluate(`botCredentialPaneHTML({channel:${JSON.stringify(channel)},name:'Ops Bot'},true)`);
    assert.equal(form.querySelector('option[value="readonly"]').textContent, 'Read-only queries');
    if (channel === 'wecom') assert.match(form.querySelector('#botForm .bot-hint').textContent, /Send \/new to start a new conversation\./);
  }
});

test('English project cards and default LOOP options localize the built-in demo names', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const panel = app.document.createElement('div');
  panel.innerHTML = app.evaluate(`(() => {
    const seed = {id:'welcome', name:'LoopForge 体验项目', workflowId:'welcome-workflow'};
    const user = {id:'user-project', name:'新建项目'};
    state.data.workflows = [{id:'welcome-workflow', name:'平台验收 · 脚本与审批'}];
    return projectCardHTML(seed) + projectCardHTML(user) + projectDefaultSOPField(seed);
  })()`);
  const [demo, user] = panel.querySelectorAll('.pa-card');
  assert.equal(demo.getAttribute('aria-label'), 'Open project LoopForge demo project');
  assert.equal(user.querySelector('h3 [data-i18n-skip]').textContent, '新建项目');
  assert.equal(panel.querySelector('option:checked').textContent, 'Platform check · script & approval');
});

test('the model picker keeps custom display names as entered, including the opened popup', async (t) => {
  // 需求名称 is a dictionary key: as a model name it must not read like the model named "Requirement name".
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const models = [{ id: 'm-zh', name: '需求名称' }, { id: 'm-en', name: 'Requirement name' }];
  app.router.get('/api/assistant/models', {
    engines: [{ id: 'codex', name: 'Codex', configured: true, personal: true }],
    models: models.map((m) => ({ ...m, engine: 'codex' })),
  });
  // The model <select> as the feature picker builds it, then the Harness popup opened from it.
  app.evaluate(`(() => {
    const host = document.createElement('div');
    host.innerHTML = window.AgentFlowAssistantModels.featurePickerHTML('model');
    document.body.append(host);
    window.lfModelHost = host;
    return window.AgentFlowAssistantModels.bindFeaturePicker(host, {});
  })()`);
  await settle(6);
  app.evaluate(`(() => {
    window.enhanceSelect(window.lfModelHost.querySelector('[data-feature-model]'));
    window.lfModelHost.querySelector('.hui-select-trigger').click();
  })()`);
  await settle(3);

  // The popup is appended to body; aria-controls ties it to this picker.
  const markup = app.evaluate(`(() => {
    const id = window.lfModelHost.querySelector('.hui-select-trigger').getAttribute('aria-controls');
    return window.lfModelHost.innerHTML + (document.getElementById(id)?.outerHTML || '');
  })()`);
  const window_ = await englishWindow();
  const host = window_.document.createElement('div');
  host.innerHTML = markup;
  window_.document.body.append(host);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.deepEqual([...host.querySelectorAll('[data-feature-model] option')].map((o) => o.textContent),
    ['需求名称', 'Requirement name']);
  const popup = [...host.querySelectorAll('.hui-select-option-label')].map((n) => n.textContent);
  assert.ok(popup.length >= 2, `popup did not render: ${popup.length}`);
  assert.deepEqual(popup, ['需求名称', 'Requirement name']);
  window_.close();
});

test('the model picker rows and trigger keep custom display names as entered', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const models = `[{id:'m-zh',name:'需求名称'},{id:'m-en',name:'Requirement name'}]`;
  const markup = app.evaluate(`(() => {
    const host = document.createElement('div');
    host.innerHTML = '<div class="ai-model-toggle"><span class="ai-model-icon"></span><span data-model-label></span></div><div class="ai-model-menu"></div>';
    document.body.append(host);
    window.AgentFlowAssistantModels.renderOptions(host.querySelector('.ai-model-menu'), ${models}, 'm-zh', () => {});
    window.AgentFlowAssistantModels.paintItem(host.querySelector('.ai-model-toggle'), ${models}[0]);
    return host.innerHTML;
  })()`);
  const window = await englishWindow();
  const host = window.document.createElement('div');
  host.innerHTML = markup;
  window.document.body.append(host);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.deepEqual([...host.querySelectorAll('.ai-model-name')].map((n) => n.textContent), ['需求名称', 'Requirement name']);
  assert.equal(host.querySelector('[data-model-label]').textContent, '需求名称');
  window.close();
});

test('English requirement actions and the fallback model use product copy', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate('renderReqFooter()');
  assert.equal(app.document.querySelector('#reqCreate').textContent, 'Create requirement');
  assert.equal(app.window.lfTranslate('帮我澄清这个需求'), 'Help me clarify this requirement.');
  const modelLabel = app.evaluate(`(() => {
    const button = document.createElement('button');
    button.innerHTML = '<span data-model-label></span>';
    window.AgentFlowAssistantModels.paint(button, window.AgentFlowAssistantModels.DEFAULT);
    return button.textContent;
  })()`);
  assert.equal(modelLabel, 'Default');
});

test('English approval cards translate every action name, effect, and state', async (t) => {
  // Chat drafts pre-build English copy through lfTranslate (displayCopy), so every
  // action name, effect sentence, and card state must resolve without Chinese left.
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const translate = app.window.lfTranslate;
  const actions = [
    ['启动 LOOP', 'Start LOOP'], ['批准节点', 'Approve step'], ['退回节点', 'Send back step'],
    ['重试节点', 'Retry step'], ['取消运行', 'Cancel run'], ['暂停运行', 'Pause run'],
    ['继续运行', 'Resume run'], ['派发 LOOP', 'Dispatch LOOP'], ['保存需求', 'Save requirement'],
    ['导入 TAPD 需求', 'Import TAPD Requirements'], ['发起 AI 需求澄清', 'Start AI requirement clarification'],
    ['保存并回写需求澄清', 'Save and write back the clarification'], ['删除需求', 'Delete requirement'],
    ['添加需求评论', 'Add requirement comment'], ['重新打开需求', 'Reopen requirement'],
    ['保存 LOOP', 'Save LOOP'], ['复制 LOOP', 'Copy LOOP'], ['发布 LOOP', 'Publish LOOP'],
    ['保存角色', 'Save role'], ['保存定时任务', 'Save job'],
  ];
  for (const [zh, en] of actions) assert.equal(translate(zh), en, zh);
  const effects = [
    '从 TAPD 导入需求并关联所选仓库，导入后继续当前对话。',
    '为这条需求派发 LOOP，创建新的运行。',
    '启动一次新的 LOOP 运行。',
    '批准此节点，流程将继续执行后续节点。',
    '退回此节点，流程将按 LOOP 的退回路径继续。',
    '保存澄清结果，并回写需求的外部来源。',
    '修改这个项目的设置。',
    '新建一个独立项目，不归属当前对话所在的项目。',
  ];
  for (const zh of effects) assert.ok(!/[一-鿿]/.test(translate(zh)), `${zh} => ${translate(zh)}`);
  const states = ['未采纳', '未采纳，本会话不再建议', '已超时', 'AI 已拒绝', '继承的历史记录', 'AI 助手的建议', '未指定操作', '建需求并走 LOOP', '走 LOOP', '澄清结论', '目标'];
  for (const zh of states) assert.ok(!/[一-鿿]/.test(translate(zh)), `${zh} => ${translate(zh)}`);
  assert.equal(translate('批准此节点，流程将继续执行后续节点。'), 'Approves this step; the flow continues with the following steps.');
});

test('the trial-send toast keeps the recipient name as saved', async (t) => {
  // The saved name reaches the toast through lfT, so the DOM pass must not translate it again.
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const bot = { id: 'bot-1', projectId: 'project-1', ownerId: 'user-1', name: 'Ops Bot', botId: 'cli_x', channel: 'feishu',
    enabled: true, secretConfigured: true, tenantState: 'locked',
    target: { id: 't1', type: 'single', name: '测试通知 · st***-1', verifiedAt: '2026-12-01T00:00:00Z' } };
  app.router.put(/\/api\/notification-bots\//, bot);
  app.evaluate(`botUI.projectId=state.projectFilter;botUI.loading=false;botUI.items=[${JSON.stringify(bot)}];
    botOpenEditor(botUI.items[0]);botUI.selected={...botUI.items[0],_targetChanged:true};botUI.step=3;renderBots()`);
  await settle(2);
  app.document.querySelector('#botSaveTarget').click();
  await settle(6);
  const markup = app.document.querySelector('#toastContainer').innerHTML;
  assert.match(markup, /Trial message sent\. Saved recipient/);
  const window = await englishWindow();
  const host = window.document.createElement('div');
  host.innerHTML = markup;
  window.document.body.append(host);
  await new Promise((resolve) => setTimeout(resolve, 20));
  assert.equal(host.querySelector('.toast-item-msg').textContent, 'Trial message sent. Saved recipient 测试通知 · st***-1');
  window.close();
});

test('a generated draft action heading is still translated', async () => {
  // collectArtifacts falls back to actionName(draft.tool) when the draft has no name,
  // so that heading is product copy and must not carry the skip mark.
  const window = await englishWindow();
  assert.equal(window.lfTranslate('派发 LOOP'), 'Dispatch LOOP');
  assert.equal(window.lfTranslate('保存需求'), 'Save requirement');
  window.close();
  const code = await readFile(path.join(WEB_ROOT, '../chatbot/src/SidePanel.jsx'), 'utf8');
  assert.match(code, /data-i18n-skip=\{artifact\.name === actionName\(draft\.tool\) \? undefined : ""\}/);
});

test('the chat side panel keeps names as typed', async () => {
  // Names reach these through props, so the markup has to carry the mark.
  const checks = [
    ['SidePanel.jsx', /<strong data-i18n-skip=\{artifact\.name === actionName\(draft\.tool\) \? undefined : ""\}>\{artifact\.name\}<\/strong>/g, 1],
    ['SidePanel.jsx', /<strong data-i18n-skip="">\{artifact\.name\}<\/strong>/g, 1],
    ['SidePanel.jsx', /<span data-i18n-skip="">\{repository\.name \|\| repository\.id\}<\/span>/g, 1],
    ['SidePanel.jsx', /<h3 data-i18n-skip="">\{openRun\.workflowSnapshot\?\.name \|\| openRun\.id\}<\/h3>/g, 1],
  ];
  for (const [file, pattern, count] of checks) {
    const code = await readFile(path.join(WEB_ROOT, '../chatbot/src', file), 'utf8');
    assert.equal((code.match(pattern) || []).length, count, `${file}: ${pattern}`);
  }
});

test('a clarification answer is sent as the model wrote it in both languages', async (t) => {
  const app = await loadApp({ dispatchReady: false });
  t.after(app.close);
  const questions = [{ question: '需求名称怎么定？', options: ['需求名称', '分支'] }];
  const html = app.evaluate(`clarifyQuestionCardsHTML(${JSON.stringify(questions)}, null)`);
  const collect = app.evaluate('collectIssueClarifyReply.toString()');
  for (const lang of ['en', 'zh']) {
    // A page with the real translation observer running, as in the browser.
    const dom = new JSDOM(`<!doctype html><html data-lang="${lang}"><body></body></html>`, { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
    for (const file of ['i18n-en.js', 'i18n.js']) {
      new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
    }
    const host = dom.window.document.createElement('div');
    host.innerHTML = html;
    dom.window.document.body.append(host);
    await new Promise((resolve) => setTimeout(resolve, 30));
    host.querySelectorAll('.issue-clarify-option').forEach((button) => button.classList.add('selected'));
    const reply = new vm.Script(`const $=s=>document.querySelector(s),$$=s=>[...document.querySelectorAll(s)];(${collect})()`)
      .runInContext(dom.getInternalVMContext());
    const separator = lang === 'en' ? ', ' : '、';
    assert.equal(reply, `1. 需求名称怎么定？ 需求名称${separator}分支`, lang);
    dom.window.close();
  }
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
    ['＋ 需求名称', '+ Requirement name'],
  ];
  for (const [zh, en] of samples) assert.equal(window.lfTranslate(zh), en, zh);
  assert.equal(window.lfTranslate('走查账号'), '走查账号');
  window.close();
});

test('the assistant personal settings panels render in English', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const skills = app.evaluate('assistantSkillsPanelHTML({skills:[]})');
  const memory = app.evaluate('assistantMemoryPanelHTML({memoryEnabled:true})');
  for (const html of [skills, memory]) assert.doesNotMatch(html, HAN);
  assert.match(skills, /Skills and MCP/);
  assert.match(skills, /No bindable skills yet/);
  assert.match(skills, /Manage MCP/);
  assert.match(memory, /Memory across sessions/);
  assert.match(memory, /Memory content/);
  assert.match(memory, /e\.g\. I mainly maintain the LoopForge backend/);
});

test('the assistant skill list keeps names and project data untranslated', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`
    assistantPrefsUI.skills=[
      {id:'s1',name:'代码审查',description:'检查改动',shared:true},
      {id:'s2',name:'部署助手',description:'发布流程',shared:false,projectName:'代码审查项目',projectId:'p1'}
    ];
    const host=document.createElement('div');
    host.id='tmpAssistantSkillsHost';
    host.innerHTML=assistantSkillsPanelHTML({skills:['s1']});
    document.body.appendChild(host);
    lfTranslateRoot(host);
  `);
  const text = app.document.querySelector('#tmpAssistantSkillsHost').textContent;
  assert.match(text, /Skills and MCP/);
  assert.match(text, /Shared skill/);
  assert.doesNotMatch(text, /共享技能/);
  // Names, descriptions and project names are typed by people and must survive.
  for (const typed of ['代码审查', '检查改动', '部署助手', '发布流程', '代码审查项目']) assert.match(text, new RegExp(typed));
  assert.doesNotMatch(text, /Code review/);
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
    const skip = '[data-i18n-skip],[data-i18n-data],script,style,noscript,.monaco-editor,.xterm,.log-line,.run-log,.markdown-body,[contenteditable="true"],${COMPONENT_CAPTIONS}';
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

test('English scheduled-task failure reasons translate the model and keep the name', async (t) => {
  // The AI schedule execution list shows the stored failure text verbatim. An
  // English reader must not get the Chinese-only reason for a model the owner
  // cannot use, and the model name itself stays as stored.
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const translate = app.window.lfTranslate;
  const unavailable = translate('定时任务指定的模型 gone-model 在负责人的账号下不可用，本次没有运行；请在定时任务里改选可用的模型');
  assert.equal(unavailable, "The scheduled task's model gone-model isn't available to the owner's account, so the run was skipped. Choose an available model for this task.");
  const shared = translate('定时任务使用平台共享 Key 执行，只能用平台管理员允许的模型（deepseek-v4.1-flash、glm-5.3-flash），任务指定的 gone-model 不在其中，本次没有运行；请在定时任务里改选允许的模型，或在个人配置中填写自己的 Key');
  assert.match(shared, /shared key/);
  assert.match(shared, /gone-model/);
  assert.ok(!HAN.test(shared), shared);
  // A caller prefix ("失败：") stays translatable and the stored model name stays as typed.
  const prefixed = translate('失败：定时任务指定的模型 gone-model 在负责人的账号下不可用，本次没有运行；请在定时任务里改选可用的模型');
  assert.equal(prefixed, "Failed: The scheduled task's model gone-model isn't available to the owner's account, so the run was skipped. Choose an available model for this task.");
  // The execution list marks stored errors with data-i18n-message so the
  // explicit rules above apply without enabling general fragment rewrites.
  app.evaluate(`
    const host = document.createElement('span');
    host.setAttribute('data-i18n-message', '');
    host.textContent = '定时任务指定的模型 gone-model 在负责人的账号下不可用，本次没有运行；请在定时任务里改选可用的模型';
    document.body.appendChild(host);
  `);
  await settle();
  app.evaluate('lfTranslateRoot(document.body)');
  const rendered = app.document.querySelector('[data-i18n-message]').textContent;
  assert.ok(!HAN.test(rendered), rendered);
  assert.match(rendered, /gone-model/);
  // The execution-detail <pre> is skipped by the DOM pass and is translated at render time.
  assert.equal(app.window.lfTranslateError('定时任务指定的模型 gone-model 在负责人的账号下不可用，本次没有运行；请在定时任务里改选可用的模型'), unavailable);
  const detail = app.evaluate(`scheduleExecDetailHTML({id:'exec-1',status:'failed',error:${JSON.stringify('定时任务指定的模型 gone-model 在负责人的账号下不可用，本次没有运行；请在定时任务里改选可用的模型')},startedAt:'2026-12-10T00:00:00Z',runs:[]},'detail-1')`);
  assert.ok(!detail.includes('定时任务指定的模型'), detail);
  assert.match(detail, /isn&#39;t available to the owner&#39;s account/);
});
