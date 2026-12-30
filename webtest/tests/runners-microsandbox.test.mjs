import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const NOW_ISO = new Date().toISOString();
const LATER_ISO = new Date(Date.now() + 1000).toISOString();

const baseRunner = (id, overrides = {}) => ({
  id, name: `host-${id}`, ownerUserId: 1, status: 'online', os: 'linux', arch: 'amd64',
  runnerVersion: '0.14.0', runLimit: 10, lastSeenAt: NOW_ISO, canUseInProject: true,
  canUseInConversation: true, runtimes: [],
  load: { runningRuns: 0, occupiedRuns: 0, queuedRuns: 0 },
  ...overrides,
});

const msbReport = (overrides = {}) => ({
  ready: true, doctorReady: true, dockerReady: true,
  msbVersion: '0.9.0', dockerVersion: '26.1.4', checkedAt: NOW_ISO,
  message: '', support: 'supported', countedReady: true,
  ...overrides,
});

async function bootRunners({ lang = 'zh', runners = [], def = {}, projectId = 'p1', projects } = {}) {
  const app = await loadApp({ lang });
  const project = (id) => ({ id, name: `Project ${id}`, ownerId: 1, members: [] });
  app.router.post('/api/runners/bind-codes', { code: 'BIND1', expiresAt: '2099-01-01T00:00:00Z' });
  app.router.get('/api/runners', (call) => {
    const q = new URLSearchParams(call.search).get('projectId');
    return q && q !== projectId ? [] : runners;
  });
  app.router.get('/api/runners/default', (call) => {
    const q = new URLSearchParams(call.search).get('projectId');
    if (q && q !== projectId) return { projectRunnerMode: 'auto', microsandboxReady: 0, platformRunner: def.platformRunner || null };
    return { projectRunnerMode: 'auto', microsandboxReady: 0, platformRunner: null, ...def };
  });
  app.evaluate(`
    state.currentUser={id:1,loginName:'owner'};
    state.data.users=[{id:1,loginName:'owner'}];
    state.data.projects=${JSON.stringify(projects || [project('p1'), project('p2')])};
    state.projectFilter=${JSON.stringify(projectId)};
    state.currentView='runners';
    state.runnerBindCode={code:'BIND1',expiresAt:'2099-01-01T00:00:00Z'};
    document.querySelectorAll('.view').forEach(v=>v.classList.remove('active'));
    document.querySelector('#runnersView').classList.add('active');
  `);
  await app.evaluate('refreshRunners(true)');
  await settle(6);
  return app;
}

const msbDetailsSelector = 'details.runner-msb-details';

function personalLine(card) {
  const el = card.querySelector(msbDetailsSelector);
  assert.ok(el, 'card should render microsandbox <details> block');
  return el.querySelector('summary.runner-msb-line');
}

test('personal/shared line sits after OS small and before load; platform line between name and load', async (t) => {
  const r = baseRunner('r1');
  const platformRunner = {
    name: '平台执行机器（云端）', status: 'online', runLimit: 10, canEditLimit: true,
    load: { runningRuns: 1, occupiedRuns: 1 },
    microsandbox: {
      ...msbReport({ msbVersion: null, dockerVersion: '26.1.4' }),
      readyCount: 1, poolOnline: true, nodePresent: true,
    },
  };
  const app = await bootRunners({ runners: [r], def: { platformRunner, microsandboxReady: 2 } });
  t.after(() => app.close());

  const card = app.document.querySelector('#runnersList .runner-card');
  const titleChildren = [...card.querySelector('.runner-card-title').children];
  const smallIdx = titleChildren.findIndex((el) => el.tagName === 'SMALL' && !el.classList.contains('runner-load'));
  const detailsIdx = titleChildren.findIndex((el) => el.matches(msbDetailsSelector));
  const loadIdx = titleChildren.findIndex((el) => el.classList.contains('runner-load'));
  assert.ok(smallIdx >= 0 && loadIdx > smallIdx, `small=${smallIdx} load=${loadIdx}`);
  assert.equal(detailsIdx, smallIdx + 1);
  assert.equal(loadIdx, detailsIdx + 1);

  const pCard = app.document.querySelector('#platformRunnerHost .runner-platform-card');
  const pChildren = [...pCard.querySelector('.runner-card-title').children];
  const nameIdx = pChildren.findIndex((el) => el.classList.contains('runner-card-name'));
  const pDetails = pChildren.findIndex((el) => el.matches(msbDetailsSelector));
  const pLoad = pChildren.findIndex((el) => el.classList.contains('runner-load'));
  assert.ok(nameIdx >= 0 && pDetails === nameIdx + 1 && pLoad === pDetails + 1, `platform order ${nameIdx}/${pDetails}/${pLoad}`);

  // Q19: platform msbVersion null shown as neutral unknown, never borrowed from elsewhere.
  const pLine = pCard.querySelector('summary.runner-msb-line');
  assert.ok(pLine.querySelector('.runner-msb-unknown'));
  assert.ok(pLine.textContent.includes('26.1.4'));
});

test('R4.4 online priority matches strictly from top to bottom', async () => {
  const runners = [
    // Overlapping unsupported + low version + valid ready report -> still 不支持.
    baseRunner('u', { os: 'windows', arch: 'amd64', runnerVersion: '0.13.0', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) }),
    baseRunner('mu', { os: 'darwin', arch: 'amd64', runnerVersion: '0.13.0', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) }),
    // Overlapping outdated + passing report -> 需 Runner ≥ 0.14.0.
    baseRunner('out', { runnerVersion: '0.13.9', microsandbox: msbReport({ support: 'runner_outdated', countedReady: false }) }),
    // runner_unknown + no report.
    baseRunner('unk', { runnerVersion: 'abc', microsandbox: msbReport({ support: 'runner_unknown', checkedAt: null, ready: false, doctorReady: false, dockerReady: false, countedReady: false }) }),
    // supported + no valid report.
    baseRunner('norep', { microsandbox: msbReport({ support: 'supported', checkedAt: null, ready: false, doctorReady: false, dockerReady: false, countedReady: false }) }),
    // missing microsandbox object entirely (old mock fallback).
    baseRunner('nomock'),
    // one failure.
    baseRunner('onefail', { microsandbox: msbReport({ ready: false, doctorReady: false, dockerReady: true, support: 'supported', countedReady: false }) }),
    // both pass.
    baseRunner('ok', { microsandbox: msbReport() }),
  ];
  const app = await bootRunners({ runners });
  try {
    const cards = [...app.document.querySelectorAll('#runnersList .runner-card')];
    const byId = Object.fromEntries(cards.map((c) => {
      const btn = c.querySelector('[data-runner-check-update]');
      return [btn.dataset.runnerCheckUpdate, c];
    }));
    assert.match(personalLine(byId.u).textContent, /不支持/);
    assert.ok(personalLine(byId.u).classList.contains('is-muted'));
    assert.match(personalLine(byId.u).dataset.tip, /支持 Linux（amd64 \/ x86_64 \/ arm64 \/ aarch64）与 macOS（arm64 \/ aarch64）/);
    assert.match(personalLine(byId.mu).textContent, /不支持/);
    assert.ok(personalLine(byId.mu).classList.contains('is-muted'));
    assert.match(personalLine(byId.mu).textContent, /Apple Silicon 原生 arm64 \/ aarch64 Runner/);
    assert.match(personalLine(byId.mu).textContent, /安装原生 arm64 Runner/);
    assert.match(personalLine(byId.out).textContent, /未就绪 · 需 Runner ≥ 0\.14\.0/);
    assert.doesNotMatch(personalLine(byId.out).textContent, /已就绪/);
    assert.match(personalLine(byId.unk).textContent, /未就绪/);
    assert.match(personalLine(byId.unk).textContent + personalLine(byId.unk).dataset.tip, /无法确认 Runner 支持能力/);
    assert.match(personalLine(byId.norep).textContent, /未就绪 · 尚未获得有效检测结果/);
    assert.match(personalLine(byId.nomock).textContent, /未就绪 · 尚未获得有效检测结果/);
    assert.match(personalLine(byId.onefail).textContent, /未就绪/);
    assert.ok(personalLine(byId.onefail).classList.contains('is-warn'));
    assert.match(personalLine(byId.ok).textContent, /已就绪/);
    assert.ok(personalLine(byId.ok).classList.contains('is-ready'));
    assert.match(personalLine(byId.ok).dataset.tip, /仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行/);
    for (const line of Object.values(byId).map((c) => personalLine(c))) {
      assert.doesNotMatch(line.textContent + line.dataset.tip, /仅限 Linux|仅支持 Linux/);
    }
  } finally {
    await app.close();
  }
});

test('R4.1 owner vs shared user see different upgrade guidance with existing check-update permission', async () => {
  const outdated = msbReport({ support: 'runner_outdated', ready: false, doctorReady: false, dockerReady: false, checkedAt: null, countedReady: false });
  const sharedCard = baseRunner('shared', { name: 'team-shared', ownerUserId: 2, runnerVersion: '0.12.0', sharedProjectIds: ['p1'], microsandbox: outdated });
  const app = await bootRunners({ runners: [sharedCard] });
  try {
    let card = app.document.querySelector('#runnersList .runner-card');
    assert.ok(!card.querySelector('[data-runner-check-update]'), 'non-owner has no check-update button');
    const line = personalLine(card);
    assert.match(line.textContent, /未就绪 · 需 Runner ≥ 0\.14\.0/);
    const text = line.dataset.tip + card.querySelector('.runner-msb-panel').textContent;
    assert.match(text, /请联系机器所有者或平台管理员升级 Runner/);

    // Switch current user to owner of the machine.
    app.evaluate(`
      state.currentUser={id:2,loginName:'owner2'};
      renderRunnersView();
    `);
    card = app.document.querySelector('#runnersList .runner-card');
    assert.ok(card.querySelector('[data-runner-check-update]'), 'owner keeps existing check-update button');
    const ownerText = personalLine(card).dataset.tip + card.querySelector('.runner-msb-panel').textContent;
    assert.match(ownerText, /检查更新/);
    assert.doesNotMatch(ownerText, /请联系机器所有者或平台管理员/);
  } finally {
    await app.close();
  }
});

test('R4.2 both checks fail show two red items, both versions, two guides and sanitized hover', async () => {
  const r = baseRunner('bothfail', {
    microsandbox: msbReport({
      ready: false, doctorReady: false, dockerReady: false, support: 'supported', countedReady: false,
      msbVersion: '0.9.0', dockerVersion: '26.1.4',
      message: 'raw token=SECRET 192.168.1.1',
    }),
  });
  const app = await bootRunners({ runners: [r] });
  try {
    const card = app.document.querySelector('#runnersList .runner-card');
    const line = personalLine(card);
    assert.ok(line.classList.contains('is-warn'));
    assert.match(line.textContent, /未就绪/);
    assert.ok(line.textContent.includes('0.9.0') && line.textContent.includes('26.1.4'));
    assert.match(line.dataset.tip, new RegExp(NOW_ISO.slice(0, 19).replace(/[-:]/g, '.')));
    const failedItems = card.querySelectorAll('.runner-msb-fail');
    assert.ok(failedItems.length >= 2, `expected at least 2 highlighted failed items, got ${failedItems.length}`);
    const panel = card.querySelector('.runner-msb-panel');
    assert.match(panel.textContent, /msb doctor/);
    assert.match(panel.textContent, /Docker/);
    assert.match(panel.textContent, /访问权限/);

    // Neither card HTML nor tip leaks server message/raw output/secrets.
    assert.ok(!card.outerHTML.includes('SECRET') && !card.outerHTML.includes('192.168'));
  } finally {
    await app.close();
  }
});

test('R4.5 ready with unknown version uses neutral unknown and no repair guidance', async () => {
  const r = baseRunner('ready-unknown', {
    microsandbox: msbReport({ msbVersion: null, dockerVersion: null }),
  });
  const app = await bootRunners({ runners: [r] });
  try {
    const line = personalLine(app.document.querySelector('#runnersList .runner-card'));
    assert.ok(line.classList.contains('is-ready'));
    assert.match(line.textContent, /已就绪/);
    assert.ok(line.querySelectorAll('.runner-msb-unknown').length >= 2);
    const card = line.closest('.runner-card');
    const diag = line.dataset.tip + card.querySelector('.runner-msb-panel').textContent;
    assert.doesNotMatch(diag, /msb doctor|访问权限/);
  } finally {
    await app.close();
  }
});

test('R4.3/R5.4 offline history label and all-offline platform pool', async () => {
  const off = baseRunner('off1', {
    status: 'offline',
    microsandbox: msbReport({ countedReady: false }),
  });
  const platformRunner = {
    name: '平台执行机器（云端）', status: 'online', runLimit: 10,
    load: { runningRuns: 0, occupiedRuns: 0 },
    microsandbox: {
      ...msbReport({ countedReady: undefined }),
      readyCount: 0, poolOnline: false, nodePresent: true,
    },
  };
  const app = await bootRunners({ runners: [off], def: { platformRunner, microsandboxReady: 0 } });
  try {
    const line = personalLine(app.document.querySelector('#runnersList .runner-card'));
    assert.match(line.textContent, /离线/);
    assert.match(line.textContent, /历史结果/);
    assert.match(line.dataset.tip, new RegExp(NOW_ISO.slice(0, 19)));

    const pLine = app.document.querySelector('#platformRunnerHost summary.runner-msb-line');
    assert.match(pLine.textContent, /离线/);
    assert.match(pLine.textContent, /历史结果/);
  } finally {
    await app.close();
  }
});

test('R5 summary hidden when auto-assign off and restored when re-enabled; no recheck button or KVM text', async () => {
  const r = baseRunner('ok1', { microsandbox: msbReport() });
  const app = await bootRunners({ runners: [r], def: { projectRunnerMode: '', microsandboxReady: 1 } });
  try {
    const pool = app.document.querySelector('#runnerPoolStatus');
    assert.ok(!pool.textContent.includes('Microsandbox'), `auto off must hide summary: ${pool.textContent}`);
    assert.ok(app.document.querySelector('#runnersList summary.runner-msb-line'), 'card diagnostic remains');

    app.evaluate(`
      state.projectRunnerMode='auto';
      renderRunnersView();
    `);
    assert.match(app.document.querySelector('#runnerPoolStatus').textContent, /Microsandbox 已就绪 1 台/);

    const buttons = [...app.document.querySelectorAll('#runnersView button')].map((b) => b.textContent);
    assert.ok(!buttons.some((t) => t.includes('重检')), 'manual recheck button must not exist');
    assert.ok(!app.document.querySelector('#runnersList').innerHTML.includes('KVM'));

    // Open details persist across refresh render.
    const det = app.document.querySelector(msbDetailsSelector);
    det.open = true;
    app.evaluate('renderRunnersView()');
    assert.equal(app.document.querySelector(msbDetailsSelector).open, true);
  } finally {
    await app.close();
  }
});

test('R2.4/R2.5/R5.5 15s polling does GET only and drops late project A responses after switching to B', async () => {
  let releaseA;
  const gateA = new Promise((resolve) => { releaseA = resolve; });
  const runnerA = baseRunner('from-a', { name: 'ONLY-PROJECT-A' });
  const runnerB = baseRunner('from-b', { name: 'ONLY-PROJECT-B' });

  const app = await loadApp({ lang: 'zh' });
  app.router.post('/api/runners/bind-codes', { code: 'BIND1', expiresAt: '2099-01-01T00:00:00Z' });
  app.router.get('/api/runners', async (call) => {
    const q = new URLSearchParams(call.search).get('projectId');
    if (q === 'pA') { await gateA; return [runnerA]; }
    return [runnerB];
  });
  app.router.get('/api/runners/default', async (call) => {
    const q = new URLSearchParams(call.search).get('projectId');
    if (q === 'pA') {
      await gateA;
      return { projectRunnerMode: 'auto', microsandboxReady: 77, platformRunner: { name: '平台执行机器（云端）', status: 'online', microsandbox: { readyCount: 1, poolOnline: true, nodePresent: true, support: 'supported', checkedAt: NOW_ISO, msbVersion: '0.1.0' } } };
    }
    return { projectRunnerMode: 'auto', microsandboxReady: 5, platformRunner: { name: '平台执行机器（云端）', status: 'online', microsandbox: { readyCount: 0, poolOnline: false, nodePresent: false, support: 'supported' } } };
  });
  app.evaluate(`
    state.currentUser={id:1,loginName:'owner'};
    state.data.projects=[{id:'pA',name:'A',ownerId:1,members:[]},{id:'pB',name:'B',ownerId:1,members:[]}];
    state.projectFilter='pA';
    state.currentView='runners';
    state.runnerBindCode={code:'BIND1',expiresAt:'2099-01-01T00:00:00Z'};
    window.__timers=[];
    window.__origSetInterval=window.setInterval;
    window.setInterval=(fn,ms)=>{window.__timers.push({fn,ms});return window.__timers.length;};
    runnerRefreshTimer=null;
    document.querySelector('#runnersView').classList.add('active');
  `);

  // Kick A (slow) then immediately switch to B and load B.
  const pA = app.evaluate('refreshRunners(true)');
  app.evaluate(`state.projectFilter='pB'; state.projectRunnerMode='';`);
  const pB = app.evaluate('refreshRunners(true)');
  await pB;
  await settle(4);
  releaseA();
  await pA;
  await settle(6);

  try {
    const html = app.document.querySelector('#runnersList').innerHTML;
    assert.ok(html.includes('ONLY-PROJECT-B'), 'B list rendered');
    assert.ok(!html.includes('ONLY-PROJECT-A'), 'late A response discarded');
    assert.match(app.document.querySelector('#runnerPoolStatus').textContent, /Microsandbox 已就绪 5 台/);
    assert.doesNotMatch(app.document.querySelector('#runnerPoolStatus').textContent, /77/);

    // Fire 15s timer: must read via GET only, no probe/report POST.
    const timers = app.evaluate('window.__timers.map(t=>({ms:t.ms}))');
    assert.ok(timers.some((t) => t.ms === 15000), `15s timer registered: ${JSON.stringify(timers)}`);
    const postBefore = app.router.calls.filter((c) => c.method === 'POST').length;
    app.evaluate('window.__timers.find(t=>t.ms===15000).fn()');
    await settle(8);
    const postsAfter = app.router.calls.filter((c) => c.method === 'POST').length;
    assert.equal(postsAfter, postBefore, 'polling triggered no POST requests');
  } finally {
    await app.close();
  }
});

test('English mode renders sanitized English guidance without Chinese leftovers', async () => {
  const r = baseRunner('en-bad', {
    microsandbox: msbReport({ doctorReady: false, dockerReady: false, ready: false, message: '中文原始输出 token=SECRET' }),
  });
  const app = await bootRunners({ lang: 'en', runners: [r], def: { microsandboxReady: 0 } });
  try {
    const card = app.document.querySelector('#runnersList .runner-card');
    const line = personalLine(card);
    const text = line.outerHTML + card.querySelector('.runner-msb-panel').outerHTML;
    assert.doesNotMatch(text, /[㐀-鿿]/, `Chinese text leaked into English microsandbox DOM: ${text}`);
    assert.doesNotMatch(text, /SECRET/);
  } finally {
    await app.close();
  }
});

test('R2.2 online runner with stale-epoch report (epochValid=false) does not show green 已就绪', async () => {
  const r = baseRunner('stale-online', {
    status: 'online',
    microsandbox: msbReport({ epochValid: false, countedReady: false }),
  });
  const platformRunner = {
    name: '平台执行机器（云端）', status: 'online', runLimit: 10,
    load: { runningRuns: 0, occupiedRuns: 0 },
    microsandbox: {
      ...msbReport({ epochValid: false }),
      readyCount: 0, poolOnline: true, nodePresent: true,
    },
  };
  const app = await bootRunners({ runners: [r], def: { platformRunner, microsandboxReady: 0 } });
  try {
    const line = personalLine(app.document.querySelector('#runnersList .runner-card'));
    assert.ok(!line.classList.contains('is-ready'), 'stale epoch must not render is-ready');
    assert.match(line.textContent, /未就绪 · 尚未获得有效检测结果/);

    const pLine = app.document.querySelector('#platformRunnerHost summary.runner-msb-line');
    assert.ok(!pLine.classList.contains('is-ready'), 'platform stale selected node must not render is-ready when readyCount=0');
  } finally {
    await app.close();
  }
});

test('R3.2 unsupported macOS arch on personal, shared and platform cards shows native arm64 guide and OS/arch info', async () => {
  const personal = baseRunner('mac-intel', { os: 'darwin', arch: 'amd64', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) });
  const shared = baseRunner('mac-x64-shared', { ownerUserId: 2, os: 'darwin', arch: 'x86_64', sharedProjectIds: ['p1'], microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) });
  // Real server PlatformRunnerStatus has no top-level os/arch; BuildPlatformMicrosandboxView exposes selected node's os/arch under microsandbox.
  const platformRunner = {
    name: '平台执行机器（云端）', status: 'online', runLimit: 10, canEditLimit: true,
    load: { runningRuns: 0, occupiedRuns: 0 },
    microsandbox: { ...msbReport({ support: 'unsupported_platform', os: 'darwin', arch: 'amd64' }), readyCount: 0, poolOnline: true, nodePresent: true },
  };
  const app = await bootRunners({ runners: [personal, shared], def: { platformRunner, microsandboxReady: 0 } });
  try {
    const cards = [...app.document.querySelectorAll('#runnersList .runner-card')];
    for (const card of cards) {
      const details = card.querySelector(msbDetailsSelector);
      const titleChildren = [...card.querySelector('.runner-card-title').children];
      const idx = titleChildren.indexOf(details);
      const smallIdx = titleChildren.findIndex((el) => el.tagName === 'SMALL' && !el.classList.contains('runner-load'));
      const loadIdx = titleChildren.findIndex((el) => el.classList.contains('runner-load'));
      assert.ok(smallIdx >= 0 && idx === smallIdx + 1 && loadIdx === idx + 1, `line position ${smallIdx}/${idx}/${loadIdx}`);
      const line = personalLine(card);
      assert.ok(line.classList.contains('is-muted'));
      assert.match(line.textContent, /不支持/);
      assert.doesNotMatch(line.textContent, /未就绪|已就绪/);
      assert.match(line.textContent, /macOS 仅支持 Apple Silicon 原生 arm64 \/ aarch64 Runner；Apple Silicon 用户请安装原生 arm64 Runner/);
      assert.match(line.dataset.tip, /Apple Silicon 用户请安装原生 arm64 Runner/);
      assert.match(card.querySelector('.runner-msb-panel').textContent, /当前系统与架构：darwin \/ (amd64|x86_64)/);
      assert.doesNotMatch(line.dataset.tip + card.querySelector('.runner-msb-panel').textContent, /msb doctor|访问权限|检查更新/);
      assert.equal(card.querySelectorAll('.runner-msb-guides li').length, 0);
      assert.doesNotMatch(line.textContent + line.dataset.tip, /仅限 Linux|仅支持 Linux/);
    }
    const pCard = app.document.querySelector('#platformRunnerHost .runner-platform-card');
    const pChildren = [...pCard.querySelector('.runner-card-title').children];
    const nameIdx = pChildren.findIndex((el) => el.classList.contains('runner-card-name'));
    const detIdx = pChildren.indexOf(pCard.querySelector(msbDetailsSelector));
    assert.ok(nameIdx >= 0 && detIdx === nameIdx + 1);
    const pLine = personalLine(pCard);
    assert.match(pLine.textContent, /Apple Silicon 用户请安装原生 arm64 Runner/);
    assert.doesNotMatch(pLine.dataset.tip, /检查更新|请联系机器所有者/);
    assert.match(pCard.querySelector('.runner-msb-panel').textContent, /当前系统与架构：darwin \/ amd64/);
  } finally {
    await app.close();
  }
});

test('R3 non-macOS unsupported platform shows cross-platform matrix and OS/arch without Mac native guide', async () => {
  const win = baseRunner('win-1', { os: 'Windows', arch: 'amd64', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) });
  const linux386 = baseRunner('l386', { os: 'linux', arch: '386', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) });
  const platformRunner = {
    name: '平台执行机器（云端）', status: 'online', runLimit: 10,
    load: { runningRuns: 0, occupiedRuns: 0 },
    microsandbox: { ...msbReport({ support: 'unsupported_platform', os: 'windows', arch: 'amd64' }), readyCount: 0, poolOnline: true, nodePresent: true },
  };
  const app = await bootRunners({ runners: [win, linux386], def: { platformRunner } });
  try {
    for (const card of app.document.querySelectorAll('#runnersList .runner-card')) {
      const line = personalLine(card);
      assert.ok(line.classList.contains('is-muted'));
      assert.match(line.textContent, /支持 Linux（amd64 \/ x86_64 \/ arm64 \/ aarch64）与 macOS（arm64 \/ aarch64）/);
      assert.doesNotMatch(line.textContent, /安装原生 arm64 Runner/);
      assert.match(card.querySelector('.runner-msb-panel').textContent, /当前系统与架构：/);
      assert.doesNotMatch(line.textContent + line.dataset.tip, /仅限 Linux|仅支持 Linux/);
    }
    const pLine = app.document.querySelector('#platformRunnerHost summary.runner-msb-line');
    assert.ok(pLine, 'platform card must render microsandbox line');
    assert.match(pLine.textContent, /支持 Linux（amd64 \/ x86_64 \/ arm64 \/ aarch64）与 macOS（arm64 \/ aarch64）/);
    assert.doesNotMatch(pLine.textContent, /安装原生 arm64 Runner/);
    assert.match(app.document.querySelector('#platformRunnerHost .runner-msb-panel').textContent, /当前系统与架构：windows \/ amd64/);
  } finally {
    await app.close();
  }
});

test('R3.6 ready green tip scope note and independent version unknown display', async () => {
  const scopeZh = '仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行';
  const macOk = baseRunner('mac-ready', {
    os: 'darwin', arch: 'arm64',
    microsandbox: msbReport({ msbVersion: null, dockerVersion: '27.2.0', epochValid: true, message: 'SECRET raw 10.0.0.1' }),
  });
  const linuxOk = baseRunner('lin-ready', {
    microsandbox: msbReport({ msbVersion: '0.9.0', dockerVersion: null, epochValid: true }),
  });
  const platformRunner = {
    name: '平台执行机器（云端）', status: 'online', os: 'darwin', arch: 'arm64', runLimit: 10,
    load: { runningRuns: 0, occupiedRuns: 0 },
    microsandbox: { ...msbReport({ epochValid: true }), readyCount: 1, poolOnline: true, nodePresent: true },
  };
  const app = await bootRunners({ runners: [macOk, linuxOk], def: { microsandboxReady: 2, platformRunner } });
  try {
    const cards = [...app.document.querySelectorAll('#runnersList .runner-card')];
    const [c0, c1] = cards;
    const l0 = personalLine(c0);
    assert.ok(l0.classList.contains('is-ready'));
    assert.equal(l0.querySelector('.runner-msb-status').textContent, '已就绪');
    assert.ok(l0.dataset.tip.includes(scopeZh));
    assert.equal(l0.querySelectorAll('.runner-msb-unknown').length, 1);
    assert.match(l0.textContent, /Docker 27\.2\.0/);
    assert.doesNotMatch(l0.textContent, /msb 0\.9/);
    assert.doesNotMatch(c0.outerHTML, /SECRET|10\.0\.0\.1/);

    const l1 = personalLine(c1);
    assert.ok(l1.classList.contains('is-ready'));
    assert.equal(l1.querySelectorAll('.runner-msb-unknown').length, 1);
    assert.match(l1.textContent, /msb 0\.9\.0/);
    assert.match(l1.dataset.tip, /Docker: 版本未知/);
    assert.match(app.document.querySelector('#runnerPoolStatus').textContent, /Microsandbox 已就绪 2 台/);
    const pl = app.document.querySelector('#platformRunnerHost summary.runner-msb-line');
    assert.ok(pl.classList.contains('is-ready'));
    assert.match(pl.dataset.tip, /仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行/);
  } finally {
    await app.close();
  }
});

test('R3.7 failure guides per component, compact failure marks and AC-02 three failure modes', async () => {
  const msbFail = baseRunner('msb-fail', { os: 'darwin', arch: 'arm64', microsandbox: msbReport({ ready: false, doctorReady: false, dockerReady: true, countedReady: false }) });
  const dockerDown = baseRunner('docker-down', { os: 'darwin', arch: 'arm64', microsandbox: msbReport({ ready: false, doctorReady: true, dockerReady: false, countedReady: false }) });
  const bothFail = baseRunner('both-down', { os: 'darwin', arch: 'arm64', microsandbox: msbReport({ ready: false, doctorReady: false, dockerReady: false, countedReady: false }) });
  const app = await bootRunners({ runners: [msbFail, dockerDown, bothFail] });
  try {
    const cards = [...app.document.querySelectorAll('#runnersList .runner-card')];
    const [l0, l1, l2] = cards.map(personalLine);
    for (const l of [l0, l1, l2]) assert.ok(l.classList.contains('is-warn'));
    assert.match(l0.dataset.tip, /请在执行机器上运行 msb doctor 检查环境/);
    assert.doesNotMatch(l0.dataset.tip, /请检查执行机器上的 Docker/);
    assert.match(l1.dataset.tip, /请检查执行机器上的 Docker 服务和当前用户访问权限/);
    assert.doesNotMatch(l1.dataset.tip, /请在执行机器上运行 msb doctor/);
    assert.match(l2.dataset.tip, /请在执行机器上运行 msb doctor 检查环境/);
    assert.match(l2.dataset.tip, /请检查执行机器上的 Docker 服务和当前用户访问权限/);

    const compact = (l) => [...l.querySelectorAll('summary .runner-msb-part, summary span')].filter((s) => s.classList.contains('runner-msb-part'));
    assert.deepEqual(compact(l0).map((s) => s.classList.contains('runner-msb-fail')), [true, false]);
    assert.deepEqual(compact(l1).map((s) => s.classList.contains('runner-msb-fail')), [false, true]);
    assert.deepEqual(compact(l2).map((s) => s.classList.contains('runner-msb-fail')), [true, true]);
  } finally {
    await app.close();
  }
});

test('R3.8 seven-level priority with overlapping conditions and stale epoch suppression', async () => {
  const runners = [
    // 1. offline beats unsupported + outdated + failure report
    baseRunner('p1', { status: 'offline', os: 'darwin', arch: 'amd64', runnerVersion: '0.13.9', microsandbox: msbReport({ support: 'unsupported_platform', ready: false, doctorReady: false, dockerReady: false, countedReady: false }) }),
    // 2. unsupported beats outdated + pass report (even on darwin/arm64 synthetic overlap)
    baseRunner('p2', { os: 'darwin', arch: 'amd64', runnerVersion: '0.13.9', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) }),
    // 3. outdated beats passing report and checkedAt present
    baseRunner('p3', { os: 'darwin', arch: 'arm64', runnerVersion: '0.13.9', microsandbox: msbReport({ support: 'runner_outdated', countedReady: false }) }),
    // 4. runner_unknown beats no-report and pass report
    baseRunner('p4', { os: 'darwin', arch: 'arm64', runnerVersion: 'abc', microsandbox: msbReport({ support: 'runner_unknown', countedReady: false }) }),
    // 5. no valid epoch report beats failure components: no failure guides, no red partsCompact
    baseRunner('p5', { os: 'darwin', arch: 'arm64', microsandbox: msbReport({ support: 'supported', epochValid: false, ready: false, doctorReady: false, dockerReady: false, countedReady: false }) }),
    baseRunner('p5b', { os: 'darwin', arch: 'arm64', microsandbox: msbReport({ support: 'supported', epochValid: false, checkedAt: null, countedReady: false }) }),
    // 6. failure with valid epoch -> is-warn
    baseRunner('p6', { os: 'darwin', arch: 'arm64', microsandbox: msbReport({ support: 'supported', epochValid: true, ready: false, doctorReady: false, dockerReady: true, countedReady: false }) }),
    // 7. both pass with valid epoch -> is-ready + scope note
    baseRunner('p7', { os: 'darwin', arch: 'arm64', microsandbox: msbReport({ support: 'supported', epochValid: true }) }),
  ];
  const app = await bootRunners({ runners });
  try {
    const byId = {};
    for (const c of app.document.querySelectorAll('#runnersList .runner-card')) {
      byId[c.querySelector('[data-runner-check-update]').dataset.runnerCheckUpdate] = personalLine(c);
    }
    assert.match(byId.p1.textContent, /离线/);
    assert.doesNotMatch(byId.p1.textContent, /不支持|未就绪/);
    assert.match(byId.p2.textContent, /不支持/);
    assert.doesNotMatch(byId.p2.textContent, /需 Runner/);
    assert.match(byId.p3.textContent, /未就绪 · 需 Runner ≥ 0\.14\.0/);
    assert.match(byId.p3.dataset.tip, /检查更新/);
    assert.match(byId.p4.textContent, /无法确认 Runner 支持能力/);
    assert.doesNotMatch(byId.p4.textContent, /需 Runner|尚未获得有效检测结果/);
    for (const l of [byId.p5, byId.p5b]) {
      assert.match(l.textContent, /未就绪 · 尚未获得有效检测结果/);
      assert.doesNotMatch(l.dataset.tip + l.closest('.runner-card').querySelector('.runner-msb-panel').textContent, /msb doctor 检查环境|访问权限/);
      assert.equal(l.querySelectorAll('.runner-msb-fail').length, 0);
      assert.doesNotMatch(l.textContent, /msb 失败/);
    }
    assert.ok(byId.p6.classList.contains('is-warn'));
    assert.ok(byId.p7.classList.contains('is-ready'));
    assert.match(byId.p7.dataset.tip, /仅表示环境自检通过，不代表当前已支持任务调度或虚拟机运行/);
  } finally {
    await app.close();
  }
});

test('R3 English mode renders scope note and macOS support copy without Chinese leftovers', async () => {
  const macBad = baseRunner('en-mac-bad', { os: 'darwin', arch: 'x86_64', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) });
  const macOk = baseRunner('en-mac-ok', { os: 'darwin', arch: 'arm64', microsandbox: msbReport({ epochValid: true }) });
  const winBad = baseRunner('en-win', { os: 'windows', arch: 'amd64', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) });
  const app = await bootRunners({ lang: 'en', runners: [macBad, macOk, winBad], def: { microsandboxReady: 1 } });
  try {
    const cards = [...app.document.querySelectorAll('#runnersList .runner-card')];
    const texts = cards.map((c) => c.querySelector(msbDetailsSelector).outerHTML);
    for (const t of texts) assert.doesNotMatch(t, /[㐀-鿿]/);
    assert.match(cards[0].querySelector('summary').dataset.tip, /macOS only supports native Apple Silicon arm64 \/ aarch64 Runners/);
    assert.match(cards[1].querySelector('summary').dataset.tip, /Only indicates environment self-check passed; does not mean task scheduling or VM execution is currently supported/);
    assert.match(cards[2].querySelector('summary').dataset.tip, /Supports Linux \(amd64 \/ x86_64 \/ arm64 \/ aarch64\) and macOS \(arm64 \/ aarch64\)/);
  } finally {
    await app.close();
  }
});
