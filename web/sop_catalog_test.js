const assert = require('assert');
const fs = require('fs');
const path = require('node:path');
const vm = require('vm');

// argv[2]: app/sops.js, argv[3]: app/dashboards.js
const sopsSrc = fs.readFileSync(process.argv[2], 'utf8');
const issueModelSrc = fs.readFileSync(path.join(path.dirname(process.argv[2]), 'issue-model.js'), 'utf8');
const dashboardsSrc = fs.readFileSync(process.argv[3], 'utf8');
const metricHealthStart = dashboardsSrc.indexOf('function metricHealth(');
assert.ok(metricHealthStart >= 0, 'metricHealth not found');
const metricHealthSrc = dashboardsSrc.slice(metricHealthStart);

const frames = [];
const ctx = {
  state: {},
  admin: false,
  window: { lfT: zh => zh },
  escapeHTML: v => String(v ?? '').replace(/[&<>'"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;' }[c])),
  huiIcon: (name, cls = '') => `<svg class="agent-icon harness-icon${cls ? ` ${cls}` : ''}" data-icon="${name}"></svg>`,
  percent: n => `${Math.round(n || 0)}%`,
  formatTimestamp: v => (v ? 'T' : ''),
  catalogGeneric: item => !!item?.generic,
  isPreviewBuildNode: id => id === "af-preview-build",
  workflowPreviewExecutor: wf => wf?.preview?.executorId || 'codebuddy',
  catalogOwned: projectId => !!ctx.state.projectFilter && projectId === ctx.state.projectFilter,
  isPlatformAdmin: () => ctx.admin,
  projectMemberRole: role => role,
  lfT: zh => zh,
  userById: () => ({}),
  runMatchesFilter: (run, filter) => filter === 'active' ? run.status === 'running' : run.status === filter,
  runLiveState: run => run.status === 'waiting' ? 'waiting' : run.failing ? 'failing' : run.status === 'running' ? 'active' : '',
  requestAnimationFrame: fn => frames.push(fn),
  setTimeout: () => 0,
  clock: 1000,
  performance: { now: () => ctx.clock },
};
vm.createContext(ctx);
vm.runInContext(issueModelSrc, ctx);
vm.runInContext(sopsSrc, ctx);
vm.runInContext(metricHealthSrc, ctx);

ctx.state = {
  projectFilter: 'p1',
  data: {
    projects: [{ id: 'p1', name: '本项目', ownerId: 1, members: [{ userId: 2, role: 'viewer' }] }, { id: 'p2', name: '平台基础设施' }],
    workflows: [
      { id: 'own', name: '研发交付', projectId: 'p1', shared: false, status: 'published', owner: 'example-owner', version: 7 },
      { id: 'own-shared', name: '已共享', projectId: 'p1', shared: true, status: 'draft' },
      { id: 'foreign', name: '接口评审', projectId: 'p2', shared: true, status: 'published', owner: 'platform', version: 5 },
      { id: 'gen', name: '通用研发交付', generic: true, version: 3, nodes: [{ type: 'agent' }, { type: 'approval' }], tags: ['研发'] },
      { id: 'gen2', name: '通用缺陷诊断', generic: true, version: 2, nodes: [] },
      { id: 'copy', name: '缺陷诊断', projectId: 'p1', tags: ['generic-source:gen2'] },
    ],
  },
};
const wf = id => ctx.state.data.workflows.find(w => w.id === id);
const count = (html, needle) => html.split(needle).length - 1;

// ---------- One primary action per card ----------
const own = ctx.projectSOPCard(wf('own'), { totalRuns: 4, succeededRuns: 3, failedRuns: 1, successRate: 75, lastRunAt: 'x' });
assert.ok(own.includes('<article class="sop-card" data-sop="own" tabindex="0" role="button"'), own);
assert.strictEqual(count(own, 'class="sop-card-primary"'), 1, own);
assert.ok(own.includes('data-open-sop="own"') && own.includes('>打开</button>'), own);
assert.strictEqual(count(own, 'data-sop-menu="own"'), 1, own);
assert.ok(own.includes('aria-haspopup="menu" aria-expanded="false"'), own);
assert.ok(!/data-(share|delete)-workflow/.test(own), 'share and delete live in the ⋯ menu');
assert.ok(own.includes('<span class="is-bad"><b>1</b>失败</span>'), 'non-zero failures are red');
assert.ok(own.includes('example-owner · v7 · 最近 T'), own);

// ---------- A run with a failed step adds its own counter ----------
const failing = ctx.sopRunKpis(wf('own'), { totalRuns: 4, succeededRuns: 3, failedRuns: 1 }, { active: 1, waiting: 1, failing: 2 });
assert.ok(failing.includes('sop-run-kpis has-failing'), failing);
assert.ok(failing.includes('data-sop-failing="own"') && failing.includes('<b>2</b>有节点失败'), failing);
assert.ok(failing.endsWith('</button></div>'), 'the step-failed counter closes the strip');
assert.ok(!ctx.sopRunKpis(wf('own'), { totalRuns: 4, succeededRuns: 3, failedRuns: 1 }, { active: 1, waiting: 1 }).includes('has-failing'));
assert.strictEqual(count(own, 'data-hover-ink-control'), 2, 'primary and ⋯ carry hover ink');

const foreign = ctx.sopCatalogCard(wf('foreign'), new Map(), []);
assert.strictEqual(count(foreign, 'class="sop-card-primary"'), 1, foreign);
assert.ok(foreign.includes('data-clone-workflow="foreign"') && foreign.includes('复制到本项目'), foreign);
assert.ok(!foreign.includes('data-sop-menu'), 'shared cards have no ⋯');
assert.match(foreign, /class="sop-share-provenance"[^>]*>来自 平台基础设施 · 分享者未记录/);
const attributed = ctx.sharedSOPCard({...wf('foreign'),sharing:{by:'Example sharer',at:'2026-12-01'}});
assert.match(attributed, /来自 平台基础设施 · 由 Example sharer 分享 · T/);
assert.strictEqual(ctx.sopCardMenuItems(wf('foreign')).length, 0);

const generic = ctx.genericSOPCard(wf('gen'));
assert.ok(generic.includes('class="sop-card generic" data-generic-id="gen" tabindex="0" role="button"'), generic);
assert.strictEqual(count(generic, 'class="sop-card-primary"'), 1, generic);
assert.ok(generic.includes('data-adopt-generic="gen"'), generic);
assert.ok(generic.includes('data-sop-menu="gen"'), generic);
assert.ok(generic.includes('sop-badge tone-accent') && generic.includes('>通用<'), 'generic status is accent');
assert.ok(!/data-(run|edit)-generic/.test(generic), 'run / edit live in the ⋯ menu');
const adopted = ctx.genericSOPCard(wf('gen2'));
assert.ok(adopted.includes('data-open-sop="copy"') && adopted.includes('查看项目副本'), adopted);
assert.ok(!adopted.includes('data-adopt-generic'), adopted);
const initialState = ctx.state;
ctx.state = { ...initialState, authRequired: true, currentUser: { id: 2 } };
const viewerGeneric = ctx.genericSOPCard(wf('gen'));
assert.ok(viewerGeneric.includes('data-view-generic="gen"') && viewerGeneric.includes('查看模板'), viewerGeneric);
assert.ok(viewerGeneric.includes('aria-label="查看通用模板：通用研发交付"'), viewerGeneric);
const viOnly = ctx.lfT;
ctx.lfT = (zh, en, vi) => vi ?? en ?? zh;
const viViewerGeneric = ctx.genericSOPCard(wf('gen'));
assert.ok(viViewerGeneric.includes('>Xem mẫu</button>'), viViewerGeneric);
ctx.lfT = viOnly;
assert.ok(!viewerGeneric.includes('data-adopt-generic') && !viewerGeneric.includes('data-sop-menu'), viewerGeneric);
const viewerShared = ctx.sharedSOPCard(wf('foreign'));
assert.ok(!viewerShared.includes('data-clone-workflow'), 'viewer must not see shared LOOP clone control');
const viewerCopy = ctx.genericSOPCard(wf('gen2'));
assert.ok(viewerCopy.includes('data-open-sop="copy"'), viewerCopy);
assert.match(ctx.sopCatalogEmptyMessage('project', false, true), /可以查看上方默认 LOOP/);
assert.doesNotMatch(ctx.sopCatalogEmptyMessage('project', false, true), /可以.*复制/);
assert.doesNotMatch(ctx.sopCatalogEmptyMessage('project', false, false), /新建|复制/);
assert.match(ctx.sopCatalogEmptyMessage('project', true, true), /可以复制一个模板/);
assert.match(ctx.sopCatalogEmptyMessage('project', true, false), /可以新建/);
assert.match(ctx.sopCatalogEmptyMessage('shared', false, true), /其他项目共享的模板会显示在这里/);
assert.doesNotMatch(ctx.sopCatalogEmptyMessage('shared', false, true), /把本项目模板设为共享/);
const originalLfT = ctx.lfT;
ctx.lfT = (zh, en, vi) => vi ?? en ?? zh;
assert.strictEqual(ctx.sopCatalogEmptyMessage('generic', false, false), 'Mẫu quy trình chung tạm thời không khả dụng.');
assert.strictEqual(ctx.sopCatalogEmptyMessage('project', false, false), 'Dự án này chưa có LOOP nào để xem.');
assert.strictEqual(ctx.sopCatalogEmptyMessage('project', true, true), 'Dự án này chưa có LOOP riêng. Hãy dùng LOOP mặc định phía trên hoặc sao chép một mẫu để bắt đầu.');
ctx.lfT = originalLfT;
ctx.state = initialState;

// ---------- ⋯ menu items ----------
const ownMenu = ctx.sopCardMenuHTML(wf('own'));
assert.ok(ownMenu.includes('data-share-workflow="own"') && ownMenu.includes('共享给其他项目'), ownMenu);
assert.ok(ownMenu.includes('class="issue-popover-item danger" data-sop-action="delete" data-delete-workflow="own"'), ownMenu);
assert.strictEqual(count(ownMenu, 'role="menuitem"'), 4, ownMenu);
assert.ok(ownMenu.includes('data-archive-workflow="own"') && ownMenu.includes('data-workflow-dependencies="own"'));
assert.ok(ctx.sopCardMenuHTML(wf('own-shared')).includes('取消共享'));
ctx.admin = false;
let genMenu = ctx.sopCardMenuHTML(wf('gen'));
assert.ok(genMenu.includes('data-run-generic="gen"') && genMenu.includes('直接运行'), genMenu);
assert.ok(!genMenu.includes('data-edit-generic'), 'only platform admins edit generic templates');
ctx.admin = true;
genMenu = ctx.sopCardMenuHTML(wf('gen'));
assert.ok(genMenu.includes('data-edit-generic="gen"') && genMenu.includes('编辑模板'), genMenu);

// ---------- Badge tones ----------
const tone = (m, live = 0) => ctx.sopHealthTone(ctx.metricHealth(m, live)).tone;
assert.strictEqual(tone({ totalRuns: 3 }, 1), 'info');
assert.ok(ctx.sopHealthBadge(ctx.metricHealth({}, 1)).includes('sop-lamp'), 'running breathes');
assert.strictEqual(tone({ totalRuns: 3, waitingRuns: 1 }), 'warn');
const withLive = ctx.sopCatalogCard(wf('own'), new Map(), [
  {workflowId:'own',status:'waiting'},
  {workflowId:'own',status:'running'},
  {workflowId:'foreign',status:'waiting'}
]);
assert.match(withLive, /<span><b>1<\/b>执行中<\/span>/);
assert.match(withLive, /data-sop-waiting="own"[^>]*><b>1<\/b>待确认/);
assert.ok(!withLive.includes('data-sop-failing'), 'no failed-step entry without such runs');
const withFailing = ctx.sopCatalogCard(wf('own'), new Map(), [
  {workflowId:'own',status:'running',failing:true},
  {workflowId:'own',status:'running'}
]);
assert.match(withFailing, /<span><b>1<\/b>执行中<\/span>/);
assert.match(withFailing, /data-sop-failing="own"[^>]*><b>1<\/b>有节点失败/);
assert.match(withFailing, /sop-badge tone-error[^"]*"[^>]*>.*有节点失败/);
assert.strictEqual(ctx.metricHealth({ totalRuns: 2 }, 1, 0, 1).key, 'failing');
assert.strictEqual(ctx.metricHealth({ totalRuns: 2 }, 1, 1, 1).key, 'failing', 'a failure is not hidden by a sibling wait');
assert.strictEqual(ctx.metricHealth({ totalRuns: 2 }, 0, 1, 0).key, 'waiting');
assert.ok(adopted.includes('平台版 v2') && adopted.includes('项目副本草稿'));
assert.strictEqual(tone({ totalRuns: 3, succeededRuns: 3 }), 'success');
assert.strictEqual(tone({ totalRuns: 3, failedRuns: 1, succeededRuns: 2, lastRunStatus: 'failed' }), 'error');
assert.strictEqual(tone({ totalRuns: 2, cancelledRuns: 2 }), 'error');
assert.strictEqual(tone({}), 'neutral');
assert.ok(ctx.sopStatusBadge({ status: 'published' }).includes('tone-success'));
assert.ok(ctx.sopStatusBadge({ status: 'draft' }).includes('tone-neutral') && ctx.sopStatusBadge({ status: 'draft' }).includes('data-icon="edit"'));
assert.ok(ctx.sopStatusBadge({ status: 'archived' }).includes('tone-neutral'));

// ---------- Motion: enter once, FLIP on move, no replay on refresh ----------
class FakeCard {
  constructor(key, x, y) {
    this.dataset = { sop: key };
    this.rect = { left: x, top: y, width: 300, height: 280 };
    this.classes = new Set(['sop-card']);
    this.styles = {};
    this.listeners = {};
    this.attributes = {};
    this.isConnected = true;
    const card = this;
    this.classList = {
      add: c => card.classes.add(c), remove: c => card.classes.delete(c), contains: c => card.classes.has(c),
    };
    this.style = new Proxy({}, {
      get: (_, k) => (k === 'setProperty' ? (n, v) => { card.styles[n] = v; } : k === 'getPropertyValue' ? n => card.styles[n] || '' : card.styles[k] || ''),
      set: (_, k, v) => { card.styles[k] = v; return true; },
    });
  }
  getBoundingClientRect() { return this.rect; }
  addEventListener(type, fn) { this.listeners[type] = fn; }
  removeEventListener(type) { delete this.listeners[type]; }
  setAttribute(k, v) { this.attributes[k] = v; }
  removeAttribute(k) { delete this.attributes[k]; }
  remove() { this.isConnected = false; }
  end() { this.listeners.animationend?.({ target: this }); }
}
const root = {
  cards: [],
  getClientRects: () => [1],
  getBoundingClientRect: () => ({ left: 0, top: 0 }),
  querySelectorAll() { return this.cards.filter(c => !c.classes.has('is-leaving')); },
  appendChild(c) { this.cards.push(c); },
};
const motion = vm.runInContext('sopCatalogMotion', ctx);
const render = (keys, ctxKey, positions = keys.map((_, i) => [i * 320, 0])) => {
  const before = motion.snapshot(root);
  root.cards = keys.map((k, i) => new FakeCard(k, ...positions[i]));
  motion.play(root, before, ctxKey);
  return root.cards;
};

let cards = render(['a', 'b', 'c'], 'project|all|recent');
assert.deepStrictEqual(cards.map(c => c.classes.has('is-entering')), [true, true, true], 'first reveal enters');
assert.deepStrictEqual(cards.map(c => c.styles['--card-index']), ['0', '1', '2'], 'entrance is staggered');
cards.forEach(c => c.end());

cards = render(['a', 'b', 'c'], 'project|all|recent');
assert.ok(cards.every(c => !c.classes.has('is-entering') && !c.styles.transform), 'a refresh in the same context does not replay');

cards = render(['a', 'b', 'c'], 'project|all|runs', [[320, 0], [0, 0], [640, 0]]);
assert.ok(cards.every(c => !c.classes.has('is-entering')), 'kept cards do not re-enter on sort');
assert.strictEqual(cards[0].styles.transform, 'translate(-320px, 0px)', 'moved cards FLIP from their old slot');
assert.strictEqual(cards[1].styles.transform, 'translate(320px, 0px)');
assert.ok(!cards[2].styles.transform, 'unmoved cards stay put');
frames.splice(0).forEach(f => f());
frames.splice(0).forEach(f => f());
assert.ok(!cards[0].styles.transform && cards[0].styles.transition.includes('transform .58s'), 'FLIP plays back to place');

cards = render(['a', 'd'], 'project|blocked|runs', [[320, 0], [0, 0]]);
assert.ok(!cards[0].classes.has('is-entering') && cards[1].classes.has('is-entering'), 'only new keys enter');
const ghosts = root.cards.filter(c => c.classes.has('is-leaving'));
assert.deepStrictEqual(ghosts.map(c => c.dataset.sop), ['b', 'c'], 'removed cards fade out as ghosts');
assert.strictEqual(ghosts[0].attributes.inert, '', 'ghosts are inert');
assert.strictEqual(ghosts[0].styles.left, '0px');

ctx.clock += 100;
const midway = render(['a', 'd'], 'project|blocked|runs', [[320, 0], [0, 0]]);
assert.ok(midway[1].classes.has('is-entering'), 'a refresh mid-entrance keeps the entrance running');
assert.strictEqual(midway[1].styles.animationDelay, '-100ms', 'and resumes it instead of restarting');
midway.forEach(c => c.end());

motion.reset();
cards = render(['a', 'd'], 'project|blocked|runs', [[320, 0], [0, 0]]);
assert.ok(cards.every(c => c.classes.has('is-entering')), 're-entering the view replays the entrance');

// ---------- ⋯ menu closes when another card button is used ----------
class FakeEl {
  constructor(tag, attrs = {}, parent = null) {
    this.tag = tag; this.dataset = {}; this.attrs = {}; this.listeners = {}; this.parent = parent;
    this.classes = new Set(); this.isConnected = true; this.hidden = false; this.innerHTML = ''; this.style = {};
    Object.entries(attrs).forEach(([k, v]) => this.setAttribute(k, v));
    const el = this;
    this.classList = { add: c => el.classes.add(c), remove: c => el.classes.delete(c), contains: c => el.classes.has(c) };
  }
  setAttribute(k, v) {
    this.attrs[k] = String(v);
    if (k.startsWith('data-')) this.dataset[k.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())] = String(v);
    if (k === 'class') String(v).split(' ').forEach(c => this.classes.add(c));
  }
  getAttribute(k) { return this.attrs[k] ?? null; }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  closest(sel) {
    for (let el = this; el; el = el.parent) {
      if (sel === 'button' ? el.tag === 'button' : sel === '.sop-card' ? el.classes.has('sop-card') : sel === '[data-sop-menu]' ? 'sopMenu' in el.dataset : sel === '[data-sop-action]' ? 'sopAction' in el.dataset : false) return el;
    }
    return null;
  }
  contains(el) { for (; el; el = el.parent) if (el === this) return true; return false; }
  querySelector() { return null; }
  querySelectorAll() { return []; }
  getBoundingClientRect() { return { left: 0, top: 0, right: 40, bottom: 40 }; }
  focus() { ctx.document.activeElement = this; }
}
const docListeners = {};
const switched = [];
Object.assign(ctx, {
  document: {
    body: { appendChild() {} },
    createElement: tag => new FakeEl(tag),
    addEventListener: (type, fn) => (docListeners[type] ||= []).push(fn),
  },
  clone: v => JSON.parse(JSON.stringify(v)),
  renderWorkflowMeta() {}, renderCanvas() {}, renderProperties() {},
  switchView: name => switched.push(name),
  toast() {},
});
Object.assign(ctx.window, { innerWidth: 1280, innerHeight: 800, addEventListener() {} });
// Mirrors the browser: a click bubbles from the target through the catalog root, then to document.
const catalog = new FakeEl('div');
const click = target => {
  let stopped = false;
  const e = { target, stopPropagation: () => { stopped = true; } };
  (catalog.listeners.click || []).forEach(fn => fn(e));
  if (!stopped) (docListeners.click || []).forEach(fn => fn(e));
};
ctx.bindSOPCatalogEvents(catalog);
const cardA = new FakeEl('article', { class: 'sop-card', 'data-sop': 'own' }, catalog);
const moreA = new FakeEl('button', { 'data-sop-menu': 'own' }, cardA);
const cardB = new FakeEl('article', { class: 'sop-card', 'data-sop': 'own-shared' }, catalog);
const openB = new FakeEl('button', { 'data-open-sop': 'own-shared' }, cardB);
const menuOpen = () => !vm.runInContext('sopMenuPopover', ctx).hidden;

click(moreA);
assert.ok(menuOpen() && moreA.attrs['aria-expanded'] === 'true', '⋯ opens the menu');
click(openB);
assert.ok(!menuOpen(), 'opening another card closes the menu');
assert.strictEqual(moreA.attrs['aria-expanded'], 'false');
assert.deepStrictEqual(switched, ['flow']);

click(moreA);
click(cardB);
assert.ok(!menuOpen(), 'clicking another card body closes the menu');

click(moreA);
ctx.hideSOPCardMenu();
assert.ok(!menuOpen());

// Static product buttons must be translated by the page's locale pass; only
// surrounding user-authored hints/asset data should carry data-i18n-data.
const indexHTML = fs.readFileSync(require('path').join(require('path').dirname(process.argv[2]), '..', 'index.html'), 'utf8');
for (const buttonId of ['flowCopyToProject', 'sopImportFromChat']) {
  const button = indexHTML.match(new RegExp(`<button\\b[^>]*\\bid=\"${buttonId}\"[^>]*>`));
  assert.ok(button, `${buttonId} button is present`);
  assert.ok(!button[0].includes('data-i18n-data'), `${buttonId} static copy must be localized`);
}
assert.match(indexHTML, /id="sopImportFromChatHint" data-i18n-data/, 'dynamic import hint stays untranslated');

// ---------- Docker readiness follows the actual project execution route ----------
async function testDockerRouteReadiness() {
  const saved = ctx.state;
  const savedLang = ctx.window.lfLang;
  const savedLfT = ctx.lfT;
  const savedWindowLfT = ctx.window.lfT;
  ctx.state = {projectFilter:'p1', currentUser:{id:7}, data:{projects:[{id:'p1'},{id:'p2'}],
    sandboxes:[{id:'dockerbox',driver:'docker'}], capabilities:{docker:false}}};
  ctx.window.lfLang = () => 'vi';
  ctx.lfT = ctx.window.lfT = (zh,en,vi) => vi || en || zh;
  const workflow = {projectId:'p1', sandboxProfileId:'dockerbox'};
  const local = {runnerId:'', projectRunnerMode:'', cloudPool:{configured:false,online:0}};
  const remote = (dockerReady,status='online') => ({
    ...local, runnerId:'r1', online:status==='online', runner:{id:'r1',status,dockerReady},
  });
  const setRoute = (defaults,projectId='p1',userId=7,loading=false) =>
    ctx.state.sopRunnerRoute = {projectId,userId,loading,defaults};
  const row = () => ctx.sopResourceRequirements(workflow)[0];
  const chips = () => ctx.sopRunRequirementChips(workflow);
  const checkUnverified = () => {
    assert.equal(row().ok,false);
    assert.ok(row().status,'unknown readiness must be explicit');
    assert.ok(chips().includes('tone-neutral') && !chips().includes('Cần: Docker'),chips());
  };

  // The API server cannot reach Docker, while the selected Runner can.
  setRoute(remote(true));
  assert.equal(row().ok,true,'selected online Runner readiness must override platform readiness');
  assert.ok(chips().includes('tone-success') && !chips().includes('Cần: Docker'),chips());
  // Conversely, a healthy API host does not help a selected Runner without Docker.
  ctx.state.data.capabilities.docker = true;
  setRoute(remote(false));
  assert.equal(row().ok,false);
  assert.ok(chips().includes('Cần: Docker') && chips().includes('tone-warn'),chips());
  assert.ok(!row().hint.includes('scripts/install.sh'),'do not suggest installing Docker on the unrelated API host');
  setRoute(remote(undefined)); checkUnverified();
  setRoute(remote(true,'offline')); checkUnverified();
  setRoute(remote(true),'p2'); checkUnverified();
  setRoute(remote(true),'p1',8); checkUnverified();
  setRoute(null,'p1',7,true);
  checkUnverified();
  assert.match(chips(),/Đang kiểm tra Docker/);
  setRoute(null); checkUnverified();
  setRoute({...local,projectRunnerMode:'auto'}); checkUnverified();
  setRoute({...local,projectRunnerMode:'platform',cloudPool:{configured:true,online:1}}); checkUnverified();

  setRoute(local);
  assert.equal(row().ok,true,'platform-local route uses API Docker capability');
  ctx.state.data.capabilities.docker = false;
  assert.equal(row().ok,false);
  assert.match(row().hint,/scripts\/install\.sh/);
  delete ctx.state.data.capabilities.docker;
  checkUnverified();
  assert.equal(ctx.sopResourceRequirements({...workflow,autoSelectSandbox:true})[0].key,'run-sandbox');
  assert.equal(ctx.sopResourceRequirements({...workflow,sandboxProfileId:'native'}).length,0);

  // Existing refresh hook does only a scoped GET, ignores stale user/project
  // replies, and does not silently reuse a previous route after a failed probe.
  const pending = [];
  ctx.projectQuery = () => '?projectId='+ctx.state.projectFilter;
  ctx.renderSOPCatalog = () => {};
  ctx.updateApprovalBadge = () => {};
  ctx.api = (path,opts) => {
    assert.equal(opts?.method,undefined,'read-only requests');
    if(path.startsWith('/api/runners/default'))return new Promise((resolve,reject)=>pending.push({path,resolve,reject}));
    return Promise.resolve([]);
  };
  const first = ctx.refreshWorkflowMetrics();
  assert.equal(pending[0]?.path,'/api/runners/default?projectId=p1');
  ctx.state.projectFilter = 'p2';
  const second = ctx.refreshWorkflowMetrics();
  assert.equal(pending[1]?.path,'/api/runners/default?projectId=p2');
  pending[1].resolve(remote(false)); await second;
  pending[0].resolve(remote(true)); await first;
  assert.equal(ctx.state.sopRunnerRoute.projectId,'p2');
  assert.equal(row().ok,false,'a slow preceding project request cannot overwrite route');
  const third=ctx.refreshWorkflowMetrics();
  const fourth=ctx.refreshWorkflowMetrics();
  pending[3].resolve(remote(true)); await fourth;
  pending[2].resolve(remote(false)); await third;
  assert.equal(row().ok,true,'same-project out-of-order reply cannot overwrite latest readiness');
  const failed=ctx.refreshWorkflowMetrics();
  pending[4].reject(new Error('offline')); await failed;
  checkUnverified();

  // A generic template modal started while the project probe is pending
  // must update even if it has zero executor requirements.
  ctx.state.data.workflows=[{id:'gen-docker',name:'Generic Docker',generic:true,sandboxProfileId:'dockerbox',nodes:[]}];
  const elements = new Map();
  ctx.$ = selector => {
    if(!elements.has(selector))elements.set(selector,new FakeEl('div'));
    return elements.get(selector);
  };
  // Upstream modal now displays server-side preflight rather than the old
  // client-only requirement rows. Model its result container and delayed POST.
  const requirements=ctx.$('#genericTemplateRequirements');
  const resultHost=new FakeEl('div');
  let preflightStatus,resolvePreflight,checkedPreflight=false;
  resultHost.append=el=>{preflightStatus=el};
  requirements.querySelector=selector=>selector==='[data-preflight-result]'?resultHost:null;
  const previousAPI=ctx.api;
  ctx.api=(path,opts)=>{
    if(path==='/api/runs/preflight'){
      assert.equal(opts?.method,'POST','modal calls the server preflight');
      checkedPreflight=true;
      return new Promise(resolve=>{resolvePreflight=resolve});
    }
    return previousAPI(path,opts);
  };
  const latest=ctx.refreshWorkflowMetrics();
  const opened=ctx.openGenericTemplateModal('gen-docker');
  assert.ok(checkedPreflight,'opening a generic template must request run preflight');
  assert.match(preflightStatus?.textContent||'',/Đang kiểm tra|Checking/,'initial modal shows checking state');
  pending[5].resolve(remote(true)); await latest;
  resolvePreflight({workflowId:'gen-docker',target:'runner',machine:'Docker Runner',
    sandbox:'dockerbox',responsibleUser:'admin',repositories:[],warnings:[],steps:[]});
  await opened;
  assert.match(preflightStatus.innerHTML,/Đã qua|Đã cấu hình|kiểm tra|Đã kiểm tra|passed|Docker Runner/i,
    'modal displays the server-confirmed preflight even with zero executor requirements');

  ctx.state=saved;
  ctx.window.lfLang=savedLang;
  ctx.lfT=savedLfT;
  ctx.window.lfT=savedWindowLfT;
}
testDockerRouteReadiness().then(()=>console.log('sop catalog ok')).catch(err=>{console.error(err);process.exitCode=1});
