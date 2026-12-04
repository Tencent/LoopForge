// Unit checks for the flow designer graph operations, run against the real
// web/app sources in a vm context (no browser, no deployment):
//   node --test e2e/unit/*.test.mjs
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const web = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', '..', 'web', 'app');
const files = ['issue-model.js', 'sops.js', 'flow-history.js', 'flow-viewport.js', 'flow-palette.js', 'flows.js'];
// The browser loads app.js before the designer. Its seed-display helpers are
// pure functions, so load their production source without booting unrelated
// views, polling or network requests in this graph-only harness.
const appSource = fs.readFileSync(path.join(web, '..', 'app.js'), 'utf8');
const seedStart = appSource.indexOf('const SOP_SEED_TEMPLATE_IDS=');
const seedEnd = appSource.indexOf('function agentWizardSubject()', seedStart);
assert.ok(seedStart >= 0 && seedEnd > seedStart, 'seed display helper source is missing');
const seedHelpers = appSource.slice(seedStart, seedEnd);
const ownersStart = appSource.indexOf('function agentReferenceWorkflows()');
const ownersEnd = appSource.indexOf('async function refreshWorkflowAgents(', ownersStart);
assert.ok(ownersStart >= 0 && ownersEnd > ownersStart, 'role ownership helper source is missing');
const ownershipHelpers = appSource.slice(ownersStart, ownersEnd);
const localeSource = fs.readFileSync(path.join(web, '..', 'i18n.js'), 'utf8');

const fakeEl = (extra = {}) => ({
  value: '', innerHTML: '', textContent: '', hidden: false, dataset: {},
  classList: { toggle() {}, add() {}, remove() {}, contains: () => false },
  attributes: {},
  setAttribute(name, value) { this.attributes[name] = String(value); },
  removeAttribute(name) { delete this.attributes[name]; },
  querySelectorAll: () => [],
  ...extra,
});

function load({ workflows = [], projectId = 'p1', elements = {}, groups = [], agents = [] } = {}) {
  const toasts = [];
  const store = new Map();
  const canvas = { getBoundingClientRect: () => ({ left: 100, top: 50, width: 800, height: 600 }), clientWidth: 800, clientHeight: 600 };
  const document = {
    // Chinese is the existing assertion locale; i18n.js intentionally exits
    // after initializing lfT/lfLang in this mode, just as in the browser.
    documentElement: fakeEl({ dataset: { lang: 'zh' } }), readyState: 'complete',
    getElementById: id => (id === 'canvas' ? canvas : elements[id] ?? null),
    querySelector: () => null,
    querySelectorAll: sel => (sel === '#flowPaletteBody .fd-pal-group' ? groups : []),
  };
  const ctx = {
    console, JSON, Math, Date, Set, Map, setTimeout: () => 0, clearTimeout: () => {}, requestAnimationFrame: () => 0,
    document,
    localStorage: { getItem: k => store.get(k) ?? null, setItem: (k, v) => store.set(k, String(v)) },
    CSS: { escape: s => s },
    state: { workflow: null, data: { workflows, agents: [], executors: [], projects: [], sandboxes: [] }, projectFilter: projectId },
    $: () => null, $$: () => [],
    toast: m => toasts.push(m),
    // flow-palette.js renders its empty state through the page's lfT i18n
    // helper (window.lfT in the browser); stub it with the default Chinese
    // text the assertions below expect.
    window: { lfT: zh => zh },
    uid: p => `${p}-${Math.random().toString(36).slice(2, 8)}`,
    clone: v => JSON.parse(JSON.stringify(v)),
    escapeHTML: v => String(v ?? ''),
    afConfirm: async () => true,
    catalogForeign: pid => !!pid && pid !== projectId,
    catalogGeneric: wf => !!wf?.generic,
    catalogVisible: () => true,
    isPlatformAdmin: () => false,
    projectMemberRole: role => String(role || 'member').trim().toLowerCase(),
    catalogWorkflows: () => workflows.filter(w => !w.generic),
    workflowAgents: () => agents,
    normalizeRoleName: name => String(name || "").trim().toLowerCase(),
    agentsNeedingOwnerLabel: () => new Set(),
    agentReferenceWorkflows: () => new Map(),
    workflowAgent: id => agents.find(a => a.id === id) || null,
    workflowStages: wf => [wf.nodes],
    rememberOpenWorkflow: () => {},
    renderAll: () => {},
  };
  ctx.window = ctx;
  ctx.lfT = zh => zh;
  vm.createContext(ctx);
  vm.runInContext(localeSource, ctx, { filename: 'i18n.js' });
  vm.runInContext(seedHelpers, ctx, { filename: 'app.js (seed display helpers)' });
  vm.runInContext(ownershipHelpers, ctx, { filename: 'app.js (role ownership helpers)' });
  for (const f of files) vm.runInContext(fs.readFileSync(path.join(web, f), 'utf8'), ctx, { filename: f });
  const run = code => vm.runInContext(code, ctx);
  // vm objects live in another realm; compare plain JSON copies.
  const json = code => JSON.parse(run(`JSON.stringify(${code})`) ?? 'null');
  return { ctx, run, json, toasts };
}

const node = (id, extra = {}) => ({ id, name: id, type: 'script', position: { x: 0, y: 0 }, rejectTo: '', onFailure: 'fail', ...extra });
const graph = () => ({
  id: 'wf1', projectId: 'p1', name: 'demo', version: 1,
  nodes: [node('a'), node('b'), node('c', { rejectTo: 'a', onFailure: 'reject' })],
  edges: [{ id: 'e1', source: 'a', target: 'b', when: 'success' }, { id: 'e2', source: 'b', target: 'c', when: 'success' }],
});

function withWorkflow(wf = graph(), opts) {
  const env = load(opts);
  env.ctx.state.workflow = wf;
  return env;
}

test('setRejectTo sets one reject route with onFailure=reject and clears back to fail', () => {
  const { ctx, run, toasts } = withWorkflow();
  const b = ctx.state.workflow.nodes[1];
  const c = ctx.state.workflow.nodes[2];
  assert.equal(run("setRejectTo('b','a')"), true);
  assert.deepEqual([b.rejectTo, b.onFailure], ['a', 'reject']);
  // The failure route only accepts strict ancestors (#1613): a downstream
  // target is refused with a toast instead of being wired up.
  assert.equal(run("setRejectTo('b','c')"), false, 'a downstream target is refused');
  assert.deepEqual([b.rejectTo, b.onFailure], ['a', 'reject']);
  assert.equal(toasts.includes('失败只能打回到上游节点'), true);
  assert.equal(run("setRejectTo('c','b')"), true);
  assert.deepEqual([c.rejectTo, c.onFailure], ['b', 'reject']);
  assert.equal(run("setRejectTo('c','a')"), true, 'a second drag replaces the single reject target');
  assert.deepEqual([c.rejectTo, c.onFailure], ['a', 'reject']);
  assert.equal(run("setRejectTo('b','b')"), false, 'cannot reject to itself');
  assert.equal(run("setRejectTo('b','missing')"), false);
  assert.equal(run("setRejectTo('b','')"), true);
  assert.deepEqual([b.rejectTo, b.onFailure], ['', 'fail']);
  assert.equal(ctx.state.workflowDirty, true);
});

test('the preview build node has no failure outlet', () => {
  const wf = graph();
  wf.nodes.push(node('af-preview-build', { type: 'agent' }));
  const { run } = withWorkflow(wf);
  assert.equal(run("setRejectTo('af-preview-build','a')"), false);
  assert.equal(run("flowConnectCheck(state.workflow.nodes[3], state.workflow.nodes[0], 'reject').ok"), false);
});

test('connect refuses duplicates and cycles; reject routes stay out of edges', () => {
  const { ctx, run } = withWorkflow();
  assert.equal(run("connect('b','a')"), false, 'b→a would close a cycle');
  assert.equal(run("connect('a','b')"), false, 'already connected');
  assert.equal(run("connect('a','c')"), true);
  assert.equal(ctx.state.workflow.edges.length, 3);
  assert.deepEqual(Object.keys(ctx.state.workflow.edges[2]).sort(), ['id', 'source', 'target', 'when']);
});

test('removeNode drops its edges and reject routes pointing at it, and undo restores them', () => {
  const { ctx, run } = withWorkflow();
  ctx.state.selectedNode = 'a';
  assert.equal(run("removeNode('a')"), true);
  const wf = ctx.state.workflow;
  assert.deepEqual([...wf.nodes.map(n => n.id)], ['b', 'c']);
  assert.deepEqual([...wf.edges.map(e => e.id)], ['e2']);
  assert.deepEqual([wf.nodes[1].rejectTo, wf.nodes[1].onFailure], ['', 'fail']);
  assert.equal(ctx.state.selectedNode, null);
  assert.equal(run('flowHistory.undo()'), true);
  assert.deepEqual(ctx.state.workflow.nodes.map(n => n.id), ['a', 'b', 'c']);
  assert.equal(ctx.state.workflow.edges.length, 2);
  assert.equal(ctx.state.workflow.nodes[2].rejectTo, 'a');
  assert.equal(run('flowHistory.redo()'), true);
  assert.equal(ctx.state.workflow.nodes.length, 2);
});

test('duplicateNode copies config without edges or reject route', () => {
  const { ctx, run, json } = withWorkflow();
  const copy = json("duplicateNode('c')");
  assert.notEqual(copy.id, 'c');
  assert.equal(copy.name, 'c 副本');
  assert.deepEqual(copy.position, { x: 40, y: 40 });
  assert.deepEqual([copy.rejectTo, copy.onFailure], ['', 'fail']);
  assert.equal(ctx.state.workflow.edges.some(e => e.source === copy.id || e.target === copy.id), false);
  assert.equal(ctx.state.selectedNode, copy.id);
  assert.equal(run("duplicateNode('af-preview-build')"), null);
});

test('read-only workflows reject graph edits', () => {
  const wf = { ...graph(), projectId: 'other' };
  const { run, toasts } = withWorkflow(wf);
  assert.equal(run("removeNode('a')"), false);
  assert.equal(run("duplicateNode('a')"), null);
  assert.equal(wf.nodes.length, 3);
  assert.ok(toasts.some(t => t.includes('共享')));
});

test('a viewer of the current project can read a LOOP but cannot edit or save it', async () => {
  const wf = { ...graph(), projectId: 'p1', revision: 1, version: 1, status: 'draft' };
  const { ctx, run, toasts } = withWorkflow(wf);
  ctx.state.authRequired = true;
  ctx.state.currentUser = { id: 11 };
  const member = { userId: 11, role: 'viewer' };
  ctx.state.data.projects = [{ id: 'p1', ownerId: 10, members: [member] }];

  assert.equal(run('flowReadOnly()'), true);
  assert.equal(run('flowStatusPill(state.workflow).label'), '只读');
  assert.equal(run("removeNode('a')"), false);
  await assert.rejects(run('saveWorkflow()'), /此项目仅可查看/);
  await run('publishWorkflow()');
  assert.ok(toasts.includes('此项目仅可查看'));

  member.role = 'member';
  assert.equal(run('flowReadOnly()'), false);
});

test('repository-scope routing confirmation renders dynamic branch counts in ZH EN VI without changing routes', async () => {
  const wf = graph();
  wf.nodes[0].defaultTarget = 'b';
  wf.edges[0].condition = { type: 'route', values: ['分支'] };
  const { ctx, run } = withWorkflow(wf);
  for (const [lang, expected] of [
    ['zh', '仓库级脚本不能按路由标签或 JSON 产物选路，切换后会清除该节点的1 条分支条件和默认分支。'],
    ['en', "Repository scripts can't route on labels or JSON artifacts. Switching clears 1 branch condition and the default route."],
    ['vi', 'Tập lệnh theo từng repo không thể định tuyến bằng nhãn hoặc sản phẩm JSON. Khi chuyển sẽ xóa 1 điều kiện nhánh và nhánh mặc định của bước này.'],
  ]) {
    ctx.lfT = (zh, en, vi) => lang === 'vi' ? vi ?? en ?? zh : lang === 'en' ? en : zh;
    let dialog;
    ctx.afConfirm = (options) => { dialog = options; return Promise.resolve(false); };
    assert.equal(await run('confirmRepositoryScopeSwitch(state.workflow.nodes[0], state.workflow.edges.filter(e => e.condition))'), false);
    assert.equal(dialog.message, expected);
    assert.equal(ctx.state.workflow.nodes[0].defaultTarget, 'b');
    assert.equal(ctx.state.workflow.edges[0].condition.values[0], '分支');
  }
});

test('viewer read-only explanation retains ZH EN VI and denies workflow edits', () => {
  const { ctx, run } = withWorkflow({ ...graph(), projectId: 'p1', status: 'draft' });
  ctx.state.authRequired = true;
  ctx.state.currentUser = { id: 11 };
  ctx.state.data.projects = [{ id: 'p1', ownerId: 10, members: [{ userId: 11, role: 'viewer' }] }];
  for (const [lang, expected] of [
    ['zh', '此项目仅可查看'],
    ['en', 'Read-only access to this project'],
    ['vi', 'Bạn chỉ có quyền xem dự án này'],
  ]) {
    ctx.lfT = (zh, en, vi) => lang === 'vi' ? vi ?? en ?? zh : lang === 'en' ? en : zh;
    assert.equal(run('flowReadOnlyReason()'), expected);
    assert.equal(run('flowReadOnly()'), true);
  }
});

test('flowHistory caps at 50, merges bursts by key and resets per workflow', () => {
  const { ctx, run } = withWorkflow();
  assert.equal(run('flowHistory.limit'), 50);
  for (let i = 0; i < 60; i++) {
    run('flowHistory.record()');
    ctx.state.workflow.nodes[0].position.x = i + 1;
  }
  let undos = 0;
  while (run('flowHistory.undo()')) undos++;
  assert.equal(undos, 50);
  assert.equal(ctx.state.workflow.nodes[0].position.x, 10, 'the oldest 10 snapshots were dropped');

  run('flowHistory.clear()');
  run("flowHistory.record({merge:'p:a:name'})");
  run("flowHistory.record({merge:'p:a:name'})");
  run("flowHistory.record({merge:'p:a:name'})");
  assert.equal(run('flowHistory.undo()'), true);
  assert.equal(run('flowHistory.canUndo()'), false, 'typing bursts collapse into one entry');

  run('flowHistory.record()');
  ctx.state.workflow = { ...graph(), id: 'wf2' };
  assert.equal(run('flowHistory.canUndo()'), false, 'switching workflow drops history');
});

test('toWorld converts client points through pan and zoom', () => {
  const { run, json } = load();
  run('flowViewport._set({zoom:2,x:30,y:10})');
  assert.deepEqual(json('flowViewport.toWorld(330,260)'), { x: 100, y: 100 });
  run('flowViewport._set({zoom:.5,x:0,y:0})');
  assert.deepEqual(json('flowViewport.toWorld(150,100)'), { x: 100, y: 100 });
});

test('the LOOP switcher groups own, shared and generic workflows and keeps an unsaved draft', () => {
  const workflows = [
    { id: 'own', name: '本项目流程', projectId: 'p1', nodes: [] },
    { id: 'shared', name: '共享流程', projectId: 'p2', nodes: [] },
    { id: 'tpl', name: '模板', generic: true, nodes: [] },
  ];
  const { ctx, json } = load({ workflows });
  ctx.state.workflow = { id: 'draft', name: 'AI 草稿', projectId: 'p1', nodes: [] };
  const groups = json('flowPalette.switcherGroups()').map(g => [g.title, g.items.map(w => w.id)]);
  assert.deepEqual(groups, [['本项目', ['draft', 'own']], ['共享给本项目', ['shared']], ['通用模板 · 只读', ['tpl']]]);
});

test('the node library search filters roles and built-in items and shows an empty state', () => {
  const item = text => fakeEl({ textContent: text });
  const control = [item('脚本 Shell / Python 命令'), item('子 LOOP 跑完另一条流程再继续'), item('预览构建 构建静态站点并归档')];
  const collab = [item('人工门禁 停下等待人工确认')];
  const groups = [
    fakeEl({ dataset: { palGroup: 'role' } }),
    fakeEl({ dataset: { palGroup: 'control' }, querySelectorAll: () => control }),
    fakeEl({ dataset: { palGroup: 'collab' }, querySelectorAll: () => collab }),
  ];
  const q = fakeEl(), roles = fakeEl(), empty = fakeEl({ hidden: true }), count = fakeEl();
  const elements = { flowPaletteQ: q, flowPaletteRoles: roles, flowPaletteEmpty: empty, flowPaletteRoleCount: count, flowPalette: fakeEl() };
  const agents = [{ id: 'dev', name: '开发工程师', projectId: 'p1' }, { id: 'qa', name: '测试工程师', projectId: 'p1' }];
  const { ctx, run } = load({ elements, groups, agents });
  ctx.state.workflow = graph();

  q.value = '测试';
  run('flowPalette.render()');
  assert.match(roles.innerHTML, /data-agent-id="qa"/);
  assert.doesNotMatch(roles.innerHTML, /data-agent-id="dev"/);
  assert.equal(count.textContent, '1');
  assert.deepEqual(control.map(i => i.hidden), [true, true, true]);
  assert.equal(groups[1].hidden, true, 'a group without matches is hidden');
  assert.equal(empty.hidden, true);

  q.value = '脚本';
  run('flowPalette.render()');
  assert.equal(roles.innerHTML, '');
  assert.equal(groups[0].hidden, true);
  assert.deepEqual(control.map(i => i.hidden), [false, true, true]);
  assert.equal(groups[2].hidden, true);

  q.value = '不存在的节点';
  run('flowPalette.render()');
  assert.equal(empty.hidden, false);
  assert.match(empty.textContent, /没有匹配「不存在的节点」/);

  q.value = '';
  run('flowPalette.render()');
  assert.match(roles.innerHTML, /data-agent-id="dev"[\s\S]*data-agent-id="qa"/);
  assert.match(roles.innerHTML, /role="button" tabindex="0"/, 'library items are keyboard focusable');
  assert.equal(empty.hidden, true);
  assert.deepEqual([...control, ...collab].map(i => i.hidden), [false, false, false, false]);
});

test('same-named roles in the node library show their owning LOOP without changing role identities', () => {
  const q = fakeEl(), roles = fakeEl(), empty = fakeEl(), count = fakeEl();
  const elements = { flowPaletteQ: q, flowPaletteRoles: roles, flowPaletteEmpty: empty, flowPaletteRoleCount: count, flowPalette: fakeEl() };
  const agents = [
    {id: 'role-alpha', name: 'Developer', projectId: 'p1', model: 'Model A'},
    {id: 'role-beta', name: 'Developer', projectId: 'p1', model: 'Model B'},
    {id: 'role-new', name: 'Developer', projectId: 'p1', model: 'Model C'},
  ];
  const workflows = [
    {id: 'wf-alpha', projectId: 'p1', name: 'LOOP Alpha', nodes: [{type: 'agent', agentId: 'role-alpha'}]},
    {id: 'wf-beta', projectId: 'p1', name: 'LOOP Beta', nodes: [{type: 'agent', agentId: 'role-beta'}]},
  ];
  const {ctx, run} = load({workflows, agents, elements});
  ctx.state.workflow = workflows[0];
  ctx.state.data.agents = agents;
  run('flowPalette.render()');
  assert.match(roles.innerHTML, /data-agent-id="role-alpha"[\s\S]*LOOP Alpha/);
  assert.match(roles.innerHTML, /data-agent-id="role-beta"[\s\S]*LOOP Beta/);
  assert.match(roles.innerHTML, /data-agent-id="role-new"[\s\S]*未被 LOOP 引用/);
  assert.equal(count.textContent, '3');
  q.value = 'LOOP Beta';
  run('flowPalette.render()');
  assert.match(roles.innerHTML, /data-agent-id="role-beta"/);
  assert.doesNotMatch(roles.innerHTML, /data-agent-id="role-alpha"/);
  assert.doesNotMatch(roles.innerHTML, /data-agent-id="role-new"/);
});

test('the LOOP switcher query filters by name or id and reports no match', () => {
  const workflows = [
    { id: 'wf-build', name: '构建发布', projectId: 'p1', nodes: [] },
    { id: 'wf-review', name: '代码评审', projectId: 'p2', nodes: [] },
    { id: 'tpl', name: '通用发布模板', generic: true, nodes: [] },
  ];
  const q = fakeEl(), list = fakeEl();
  const { ctx, run } = load({ workflows, elements: { flowSwitchQ: q, flowSwitchList: list } });
  ctx.state.workflow = workflows[0];
  const ids = () => [...list.innerHTML.matchAll(/data-switch-workflow="([^"]+)"/g)].map(m => m[1]);

  run('flowPalette.renderSwitcher()');
  assert.deepEqual(ids(), ['wf-build', 'wf-review', 'tpl']);
  q.value = '发布';
  run('flowPalette.renderSwitcher()');
  assert.deepEqual(ids(), ['wf-build', 'tpl']);
  assert.doesNotMatch(list.innerHTML, /共享给本项目/, 'empty groups drop their heading');
  q.value = 'WF-REVIEW';
  run('flowPalette.renderSwitcher()');
  assert.deepEqual(ids(), ['wf-review']);
  q.value = 'zzz';
  run('flowPalette.renderSwitcher()');
  assert.deepEqual(ids(), []);
  assert.match(list.innerHTML, /没有匹配的 LOOP/);
});

test('flowHistory.current changes on every later edit so a stale toast undo is refused', () => {
  const { ctx, run } = withWorkflow();
  run("removeNode('a')");
  const at = run('flowHistory.current()');
  assert.equal(run('flowHistory.current()'), at, 'reading does not bump');
  ctx.state.workflow.nodes[0].position.x = 99;
  run('flowHistory.record()');
  assert.notEqual(run('flowHistory.current()'), at);
  for (let i = 0; i < 60; i++) run('flowHistory.record()');
  const capped = run('flowHistory.current()');
  run('flowHistory.record()');
  assert.notEqual(run('flowHistory.current()'), capped, 'still changes once the stack is at its cap');
});
test('crowded legacy rows are widened so nodes stop overlapping; normal layouts stay put', () => {
  const row = (pitch, y = 200) => ['a', 'b', 'c'].map((id, i) => node(id, { position: { x: 80 + i * pitch, y } }));
  const { ctx, run } = withWorkflow({ ...graph(), nodes: row(240) });
  assert.equal(run('spreadCrowdedNodes(state.workflow)'), true);
  assert.deepEqual(ctx.state.workflow.nodes.map(n => n.position.x), [80, 360, 640]);
  assert.equal(ctx.state.workflow.nodes[1].position.y, 200);
  assert.equal(run('spreadCrowdedNodes(state.workflow)'), false, 'idempotent');
  assert.equal(ctx.state.workflowDirty, undefined, 'a display fix does not mark the LOOP unsaved');

  ctx.state.workflow = { ...graph(), nodes: row(180) };
  assert.equal(run('spreadCrowdedNodes(state.workflow)'), true);
  assert.ok(ctx.state.workflow.nodes[1].position.x - ctx.state.workflow.nodes[0].position.x >= 280);

  ctx.state.workflow = { ...graph(), nodes: row(320) };
  assert.equal(run('spreadCrowdedNodes(state.workflow)'), false);
  assert.deepEqual(ctx.state.workflow.nodes.map(n => n.position.x), [80, 400, 720]);

  ctx.state.workflow = { ...graph(), nodes: row(20) };
  assert.equal(run('spreadCrowdedNodes(state.workflow)'), false, 'deliberate pile-ups are not blown apart');

  ctx.state.workflow = { ...graph(), nodes: ['a', 'b'].map((id, i) => node(id, { position: { x: 80, y: 80 + i * 110 } })) };
  assert.equal(run('spreadCrowdedNodes(state.workflow)'), true);
  assert.equal(ctx.state.workflow.nodes[1].position.y - ctx.state.workflow.nodes[0].position.y, 160);
});

test('arrangeWorkflowNodes is idempotent and arrangeBeforeCommit organizes messy layouts without recording no-ops', () => {
  const { ctx, run, json } = withWorkflow({
    ...graph(),
    nodes: [
      node('a', { position: { x: 500, y: 300 } }),
      node('b', { position: { x: 40, y: 20 } }),
      node('c', { position: { x: 120, y: 400 } }),
    ],
  });
  ctx.workflowStages = wf => [[wf.nodes[0]], [wf.nodes[1], wf.nodes[2]]];
  run('flowHistory.clear()');

  assert.equal(run('arrangeBeforeCommit()'), true);
  assert.deepEqual(json('state.workflow.nodes.map(n => n.position)'), [
    { x: 80, y: 80 },
    { x: 400, y: 80 },
    { x: 400, y: 270 },
  ]);
  assert.equal(run('flowHistory.canUndo()'), true, 'moving nodes records an undo entry');

  assert.equal(run('arrangeBeforeCommit()'), false, 'already-arranged layout is a no-op');
  assert.equal(run('flowHistory.undo()'), true);
  assert.deepEqual(json('state.workflow.nodes.map(n => n.position)'), [
    { x: 500, y: 300 },
    { x: 40, y: 20 },
    { x: 120, y: 400 },
  ]);
  assert.equal(run('flowHistory.canUndo()'), false, 'the second no-op call did not push an extra undo entry');
});