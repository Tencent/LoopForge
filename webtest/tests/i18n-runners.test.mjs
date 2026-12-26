import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
const ATTRS = ['placeholder', 'title', 'aria-label', 'data-tip', 'data-tooltip'];

const runner = {
  id: 'runner-mac', name: 'mac-mini', ownerUserId: 1, status: 'online', os: 'darwin', arch: 'arm64',
  runnerVersion: '0.9.0', runLimit: 10, lastSeenAt: new Date().toISOString(), canUseInProject: true,
  allowPrivilegedSandbox: false, sharedProjectIds: ['p1'],
  load: { runningRuns: 1, occupiedRuns: 2, queuedRuns: 1 },
  runtimes: [
    { provider: 'codex', status: 'online', authMode: 'local', version: '1.0' },
    { provider: 'opencode', status: 'online', authMode: 'personal', version: '0.5' },
  ],
};
const offline = { ...runner, id: 'runner-old', name: 'old-box', status: 'offline', runnerVersion: '0.1.0', runtimes: [], sharedProjectIds: [] };
const shared = { ...runner, id: 'runner-team', name: 'team-box', ownerUserId: 2, runtimes: [runner.runtimes[0]] };
const platformRunner = { name: '平台执行机器（云端）', status: 'online', runLimit: 10, canEditLimit: true, allowPrivilegedSandbox: true, load: { runningRuns: 0, occupiedRuns: 1 } };

async function runnersPage(lang, defaults) {
  const app = await loadApp({ lang });
  app.router.post('/api/runners/bind-codes', { code: 'BIND123', expiresAt: '2099-01-01T00:00:00Z' });
  app.router.get('/api/runners?projectId=p1', [runner, offline, shared]);
  app.router.get('/api/runners/default?projectId=p1', { minRunnerVersion: '0.8.0', platformRunner, ...defaults });
  app.evaluate(`
    state.currentUser={id:1,loginName:'owner'};
    state.data.users=[{id:1,loginName:'owner',codexApiKeyConfigured:true}];
    state.data.projects=[{id:'p1',name:'Shop',ownerId:1,members:[]}];
    state.projectFilter='p1';
    document.querySelector('#runnersView').classList.add('active');
  `);
  await app.evaluate('refreshRunners(true)');
  await settle(6);
  return app;
}

// What the English page still shows in Chinese once i18n.js has rewritten the
// text the app rendered (its MutationObserver is stubbed out in these tests).
function leftoverChinese(window, root) {
  const left = [];
  for (const el of [root, ...root.querySelectorAll('*')]) {
    if (el.closest('[data-i18n-skip]')) continue;
    for (const node of el.childNodes) {
      if (node.nodeType === 3 && HAN.test(window.lfTranslate(node.nodeValue))) left.push(node.nodeValue.trim());
    }
    for (const name of ATTRS) {
      const value = el.getAttribute(name);
      if (value && HAN.test(window.lfTranslate(value))) left.push(`${name}="${value}"`);
    }
  }
  return left;
}

for (const [mode, defaults] of [
  ['personal default', { runnerId: 'runner-mac', personalRunnerId: 'runner-mac' }],
  ['project default', { runnerId: 'runner-mac', projectRunnerId: 'runner-mac' }],
  ['auto-assign', { projectRunnerMode: 'auto' }],
  ['offline project default', { runnerId: 'runner-old', projectRunnerId: 'runner-old' }],
]) {
  test(`English 执行机器 page leaves no Chinese (${mode})`, async (t) => {
    const app = await runnersPage('en', defaults);
    t.after(app.close);
    const view = app.document.querySelector('#runnersView');
    assert.match(view.querySelector('#runnersList').textContent, /mac-mini/);
    assert.deepEqual(leftoverChinese(app.window, view), []);
  });
}

test('English 执行机器 page renders whole English phrases, not mixed fragments', async (t) => {
  const app = await runnersPage('en', { runnerId: 'runner-mac', personalRunnerId: 'runner-mac' });
  t.after(app.close);
  const { document } = app;
  const limit = document.querySelector('.runner-platform-card .runner-run-limit label');
  // The label wraps the input; CSS gap spaces the words around it.
  assert.deepEqual([...limit.childNodes].filter(n => n.nodeType === 3).map(n => n.nodeValue), ['Max concurrent', 'runs']);
  assert.equal(limit.querySelector('input').placeholder, 'Unlimited');
  assert.match(document.querySelector('#runnersList .runner-run-limit .runner-tip').dataset.tip, /same limit for concurrent local tasks/);
  assert.match(document.querySelector('.runner-platform-card .runner-tip').dataset.tip, /^Defaults to 10, shared by every project on the platform\. .*Enter 0 or leave blank for no limit\.$/);
  assert.equal(document.querySelector('.runner-platform-card .runner-load').textContent, 'Running 0 · Occupied 1 / 10');
  assert.equal(document.querySelector('.runner-platform-card .runner-card-name b').textContent, 'Platform runner (cloud)');
  assert.equal(document.querySelector('#runnerPoolStatus').textContent, 'Personal default · mac-mini');
  assert.equal(app.evaluate(`runnerConcurrencyLabel({runLimit:1})`), 'Up to 1 concurrent run');
  assert.equal(app.evaluate(`runnerDefaultBlocker({status:'online',runnerVersion:'0.1.0'})`), 'Runner version 0.1.0 is too old; upgrade to 0.8.0 or later');
  assert.equal(app.evaluate(`runnerLastSeen(new Date(Date.now()-120000).toISOString())`), '2 min ago');
  for (const text of [app.evaluate('runnerKeyDescription("zcode")'), app.evaluate('runnerKeyDescription("pi")'),
    app.evaluate('runnerAuthDescription.local'), app.evaluate('runnerAuthDescription.personal')]) {
    assert.doesNotMatch(text, HAN, text);
  }
});

test('English 执行机器 dialogs: share, remove and the auth help are English', async (t) => {
  const app = await runnersPage('en', { runnerId: 'runner-mac', personalRunnerId: 'runner-mac' });
  t.after(app.close);
  const { document } = app;
  document.querySelector('[data-runner-auth-help]').click();
  await settle(2);
  assert.equal(document.querySelector('#confirmTitle').textContent, 'Model authentication');
  assert.doesNotMatch(document.querySelector('#confirmMessage').textContent, HAN);
  document.querySelector('#confirmOkBtn').click();
  await settle(4);
  app.evaluate(`window.__share=editRunnerSharing(state.runners[0])`);
  await settle(2);
  assert.equal(document.querySelector('#confirmTitle').textContent, 'Share mac-mini');
  assert.doesNotMatch(document.querySelector('#confirmMessage').textContent, HAN);
  document.querySelector('#confirmCancelBtn').click();
  await app.evaluate('window.__share');
  await settle(4);
  app.evaluate(`window.__remove=removeRunner('runner-old')`);
  await settle(2);
  assert.equal(document.querySelector('#confirmTitle').textContent, 'Remove runner');
  assert.match(document.querySelector('#confirmMessage').textContent, /^Remove old-box\?/);
  document.querySelector('#confirmCancelBtn').click();
  await app.evaluate('window.__remove');
});

test('English 执行机器 page keeps runner and project names as typed', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.post('/api/runners/bind-codes', { code: 'BIND123', expiresAt: '2099-01-01T00:00:00Z' });
  app.router.get('/api/runners?projectId=p1', [{ ...runner, name: '测试 机器' }]);
  app.router.get('/api/runners/default?projectId=p1', { runnerId: 'runner-mac', personalRunnerId: 'runner-mac', platformRunner });
  app.evaluate(`
    state.currentUser={id:1,loginName:'owner'};
    state.data.users=[{id:1,loginName:'owner',codexApiKeyConfigured:true}];
    state.data.projects=[{id:'p1',name:'Shop 项目',ownerId:1,members:[]}];
    state.projectFilter='p1';
  `);
  await app.evaluate('refreshRunners(true)');
  await settle(6);
  const { document, window } = app;
  // Run i18n.js over the rendered page the way its MutationObserver would.
  const english = el => el.closest('[data-i18n-data]') ? el.textContent : window.lfTranslate(el.textContent);
  const name = document.querySelector('#runnersList .runner-card-name b');
  assert.equal(english(name), '测试 机器');
  assert.equal(english(document.querySelector('#runnerPoolStatus')), 'Personal default · 测试 机器');
  assert.ok(document.querySelector('[data-runner-run-limit]').closest('[data-i18n-data]'), 'the aria-label carries the runner name');
  app.evaluate(`window.__share=editRunnerSharing(state.runners[0])`);
  await settle(2);
  assert.equal(document.querySelector('#confirmTitle').textContent, 'Share 测试 机器');
  assert.equal(english(document.querySelector('#confirmTitle span')), '测试 机器');
  assert.equal(english(document.querySelector('.runner-share-projects label span')), 'Shop 项目');
  document.querySelector('#confirmCancelBtn').click();
  await app.evaluate('window.__share');
});

test('English mode translates the runner default toasts the server sends', async (t) => {
  const app = await loadApp({ lang: 'en', dispatchReady: false });
  t.after(app.close);
  for (const message of ['已设为默认执行机器，你的任务和沙箱将在这台机器上执行', '已切回云端执行', '已设为你在此项目的默认执行机器',
    '已开启此项目 LOOP 自动分配', '已设为此项目使用平台执行机器', '已清除此项目的默认执行机器',
    '自动分配 · 等待可用机器', '自动分配 · 平台云端', '自动分配失败']) {
    assert.doesNotMatch(app.window.lfTranslate(message), HAN, message);
  }
});

test('Chinese 执行机器 page keeps its Chinese copy', async (t) => {
  const app = await runnersPage('zh', { runnerId: 'runner-mac', personalRunnerId: 'runner-mac' });
  t.after(app.close);
  const { document } = app;
  assert.equal(document.documentElement.dataset.lang, 'zh');
  const limit = document.querySelector('.runner-platform-card .runner-run-limit label');
  assert.deepEqual([...limit.childNodes].filter(n => n.nodeType === 3).map(n => n.nodeValue), ['最多同时运行', '条']);
  assert.equal(document.querySelector('.runner-platform-card .runner-load').textContent, '运行中 0 · 已占 1 / 10');
  assert.equal(document.querySelector('#runnerPoolStatus').textContent, '个人默认 · mac-mini');
  assert.match(document.querySelector('#runnersList').textContent, /还没有机器|mac-mini/);
  assert.equal(app.evaluate(`runnerConcurrencyLabel({runLimit:3})`), '最多同时运行 3 条');
});

// Several connections for one CLI turn the auth cell into two groups; a CLI that
// can only take a key gets one group, and a single connection keeps the flat list.
test('执行机器 auth cell groups connections when a CLI has more than one', async (t) => {
  const app = await runnersPage('zh', { runnerId: 'runner-mac', personalRunnerId: 'runner-mac' });
  t.after(app.close);
  const { document } = app;
  app.evaluate(`
    state.data.users[0].agentCliConnections={
      codex:[
        {id:'codex-1',name:'OpenAI 官方',default:true},
        {id:'codex-2',name:'项目专线'},
      ],
      opencode:[{id:'opencode-1',name:'仅一条',default:true}],
    };
  `);
  await app.evaluate('refreshRunners(true)');
  await settle(6);

  const codex = document.querySelector('[data-runner-auth$="|codex"]');
  assert.deepEqual([...codex.querySelectorAll('optgroup')].map(group => group.label), ['账号登录', '个人配置']);
  assert.deepEqual([...codex.querySelectorAll('optgroup:last-of-type option')].map(option => option.textContent),
    ['OpenAI 官方 · 默认', '项目专线']);
  // Editing the list stays in Personal settings, so the cell carries one entry
  // that opens it instead of a second form.
  assert.equal(codex.querySelector('[data-runner-auth-manage]')?.textContent, '管理连接…');
  assert.equal(codex.options[codex.options.length - 1].value, 'manage');
  assert.equal(codex.value, 'local', '账号登录 is still the current choice');
  // The cell is 120px wide, so the full "unattended default" reading rides on
  // the title instead of the option text.
  assert.match(app.evaluate(`runnerAuthHTML({provider:'codex',authMode:'personal',connectionId:'codex-1'},'r|codex',false,false)`),
    /title="OpenAI 官方 · 无人值守默认"/);

  // A CLI that cannot log in and has one connection keeps the fixed "API Key"
  // cell it has today; no list is drawn at all.
  const opencodeRow = [...document.querySelectorAll('#runnersList .runner-runtime-row')]
    .find(row => row.querySelector('.runner-runtime-name b')?.textContent === 'OpenCode');
  assert.ok(opencodeRow, 'the opencode row is rendered');
  assert.equal(opencodeRow.querySelector('[data-runner-auth]'), null);
  assert.match(opencodeRow.querySelector('.runner-auth-fixed').textContent, /API Key/);
});

test('English 执行机器 auth cell groups connections in English', async (t) => {
  const app = await runnersPage('en', { runnerId: 'runner-mac', personalRunnerId: 'runner-mac' });
  t.after(app.close);
  const { document } = app;
  app.evaluate(`
    state.data.users[0].agentCliConnections={codex:[{id:'codex-1',name:'Official',default:true},{id:'codex-2',name:'Gateway'}]};
  `);
  await app.evaluate('refreshRunners(true)');
  await settle(6);
  const codex = document.querySelector('[data-runner-auth$="|codex"]');
  assert.deepEqual([...codex.querySelectorAll('optgroup')].map(group => group.label), ['Account login', 'Personal settings']);
  assert.deepEqual([...codex.querySelectorAll('optgroup:last-of-type option')].map(option => option.textContent),
    ['Official · default', 'Gateway']);
  assert.equal(codex.querySelector('[data-runner-auth-manage]')?.textContent, 'Manage connections…');
});
