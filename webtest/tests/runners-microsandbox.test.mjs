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
    baseRunner('u', { runnerVersion: '0.13.0', microsandbox: msbReport({ support: 'unsupported_platform', countedReady: false }) }),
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
    assert.match(personalLine(byId.u).dataset.tip, /Linux x86_64/);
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
