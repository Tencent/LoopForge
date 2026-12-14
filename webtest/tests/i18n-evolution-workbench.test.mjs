import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, settle, WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
const ATTRS = ['placeholder', 'title', 'aria-label', 'data-tip', 'data-tooltip'];

// Chinese left in product copy. User data (data-i18n-data / data-i18n-skip) may stay Chinese.
function leftoverChinese(root) {
  const left = [];
  const skip = '[data-i18n-data],[data-i18n-skip],code,script,style';
  for (const el of [root, ...root.querySelectorAll('*')]) {
    if (el.closest(skip)) continue;
    for (const node of el.childNodes) if (node.nodeType === 3 && HAN.test(node.nodeValue)) left.push(node.nodeValue.trim());
    const dataAttrs = (el.getAttribute('data-i18n-data-attrs') || '').split(/\s+/);
    for (const name of ATTRS) {
      const value = el.getAttribute(name);
      if (value && HAN.test(value) && !dataAttrs.includes(name)) left.push(`${name}="${value}"`);
    }
  }
  return left;
}

async function englishPage() {
  const dom = new JSDOM('<html data-lang="en"><body></body></html>', { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  return dom.window;
}

function metrics(runs) {
  return { runs, totalTokens: 480000, avgTokens: 48000, totalTools: 110, avgTools: 11, avgDuration: 72, cleanCount: 9, cleanRate: 0.9, score: 88, scoredRuns: runs, scoreSource: 'eval' };
}

function sopSummary(overrides = {}) {
  return {
    workflowId: 'wf-bug', workflowName: 'Bug fixer', description: 'Fixes bugs', currentVersion: 'v3', enabled: true,
    preferences: ['tokens', 'tools'], batchSize: 10, model: 'codex:gpt-5', stage: 'gray', pendingRuns: 4, lastRunNote: '',
    latestMetrics: metrics(10), activeProposalId: 'evp-gray',
    ...overrides,
  };
}

function sopDetail(overrides = {}) {
  return {
    ...sopSummary(),
    versions: [
      { version: 'v2', current: false, source: 'manual', changeNote: 'manual', assetKind: 'agent', assetId: 'coder', assetName: 'Coder', rollbackVersion: 1, metrics: metrics(10) },
      { version: 'v3', current: true, source: 'evolution', changeNote: 'evo', assetKind: 'agent', assetId: 'coder', assetName: 'Coder', metrics: metrics(10) },
    ],
    assets: [{ kind: 'agent', id: 'coder', name: 'Coder', currentVersion: 3, versionCount: 3 }],
    grayRounds: [{
      proposalId: 'evp-gray', baseVersion: 'v3', target: 'v4', status: 'passed', percent: 50, minRuns: 5,
      control: { runs: 5, avgTokens: 48000, avgTools: 11, avgDuration: 72, cleanRate: 0.8, score: 86 },
      candidate: { runs: 5, avgTokens: 35000, avgTools: 8, avgDuration: 55, cleanRate: 1, score: 93 },
      recentRuns: [
        { runId: 'run-a', group: 'control', tokens: 49000, tools: 12, duration: 75, clean: false, score: 80 },
        { runId: 'run-b', group: 'candidate', tokens: 34000, tools: 7, duration: 52, clean: true, score: 94 },
      ],
    }],
    activeProposal: { id: 'evp-gray', status: 'canary', title: 'Trim context', canary: { percent: 50, minRuns: 5, status: 'passed', verdict: 'ok', control: { runs: 5 }, canary: { runs: 5 } } },
    batchMetrics: metrics(10),
    problems: [{ key: 'tokens', title: 'repeat read', detail: 'x', fix: 'read the index first', hits: 5, runs: 4 }],
    changeFiles: [{ path: 'roles/coder.md', assetName: 'Coder', lines: [['ctx', 'a'], ['del', 'b'], ['add', 'c']] }],
    recentEdits: [{ id: 'agent:coder:v2', assetKind: 'agent', assetId: 'coder', assetName: 'Coder', version: 2, source: 'chatbot', createdAt: '2026-11-26T00:30:00Z', diff: { path: 'roles/coder.md', lines: [['del', 'o'], ['add', 'n']] } }],
    ...overrides,
  };
}

// The app page runs in Chinese; lfT answers in English like a page loaded with data-lang="en",
// and the rendered markup is moved into the English document so the runtime translator applies.
async function workbench(t, detail = sopDetail()) {
  const overview = {
    projectId: 'project-1', findings: [], health: [], policies: [],
    sopDetection: { enabled: true, model: 'codex:gpt-5' },
    sops: [
      sopSummary(),
      sopSummary({ workflowId: 'wf-2', workflowName: 'Feature builder', stage: 'optimize', enabled: false, latestMetrics: { runs: 0 } }),
      sopSummary({ workflowId: 'wf-3', workflowName: 'Docs refresh', stage: 'sleeping' }),
      sopSummary({ workflowId: 'wf-4', workflowName: 'Monitor loop', stage: 'monitor' }),
    ],
  };
  const app = await loadApp({
    routes: [
      { method: 'GET', path: '/api/evolution/overview?projectId=project-1', body: overview },
      { method: 'GET', path: '/api/evolution/findings?projectId=project-1', body: [] },
      { method: 'GET', path: '/api/evolution/samples?projectId=project-1', body: [] },
      { method: 'GET', path: '/api/assistant/models', body: { engines: [{ id: 'codex', name: 'Codex', personal: true }], models: [{ id: 'codex:gpt-5', name: 'GPT-5' }] } },
      { method: 'GET', path: '/api/evolution/sops/wf-bug?projectId=project-1', body: detail },
    ],
  });
  t.after(app.close);
  app.evaluate('window.lfT=(zh,en)=>en;toast=()=>{}');
  // The trend chart draws on a canvas that jsdom has no context for.
  app.evaluate('window.HTMLCanvasElement.prototype.getContext=()=>new Proxy({}, {get:(o,k)=>k==="measureText"?()=>({width:5}):()=>{}})');
  const en = await englishPage();
  t.after(() => en.close());
  const $ = (s) => app.document.querySelector(s);
  const leftovers = [];
  const copy = async () => {
    const root = en.document.createElement('div');
    root.innerHTML = $('#evolutionView').outerHTML;
    en.document.body.append(root);
    await new Promise((resolve) => en.setTimeout(resolve, 0));
    leftovers.push(...leftoverChinese(root));
    root.remove();
    return root;
  };
  await app.evaluate(`state.projectFilter='project-1';switchView('evolution');renderEvolutionView()`);
  await settle(5);
  return { app, en, $, copy, leftovers };
}

test('English evolution home and its dialogs leave no Chinese product copy', async (t) => {
  const { $, copy, leftovers, app } = await workbench(t);

  const home = await copy();
  assert.deepEqual(leftovers, []);
  assert.equal(home.querySelector('[aria-label="LOOP evolution list"]')?.tagName, 'SECTION');
  assert.equal(home.querySelector('[aria-label="Filter LOOPs by status"]')?.tagName, 'DIV');
  assert.match(home.querySelector('[data-evo-budget-open]').textContent, /^Token budget$/);
  assert.equal(home.querySelector('[data-evo-budget-open]').getAttribute('title'), 'Set the project\'s daily and monthly RSI token budget (checked before each automatic trigger)');
  assert.equal(home.querySelector('[data-evo-sop-search]').getAttribute('placeholder'), 'Search LOOP names or descriptions');
  // Stage labels come from the badge map, not the dictionary fragment rules.
  const stages = [...home.querySelectorAll('.evo-sop-row-stage')].map((el) => el.textContent.trim());
  assert.deepEqual(stages, ['Canary', 'Optimizing', 'Sleeping', 'Monitoring']);
  // Accessible names keep the LOOP name as written and translate the product words around it.
  assert.equal(home.querySelector('[data-evo-sop-toggle="wf-bug"]').getAttribute('aria-label'), 'Turn auto-evolve on or off for Bug fixer');
  assert.equal(home.querySelector('.evo-sop-row-go[data-evo-sop-open="wf-bug"]').getAttribute('aria-label'), 'View Bug fixer details');
  const prefTrigger = home.querySelector('[data-evo-sop-pref-open="wf-bug"]');
  assert.equal(prefTrigger.getAttribute('title'), 'Adjust optimization priorities, batch size and analysis model (current: P1 Reduce tokens > P2 Reduce tool calls)');
  assert.equal(prefTrigger.querySelector('.evo-sop-pref-pills').textContent, 'Fewer tokens › Fewer tool calls');
  assert.equal(home.querySelector('.evo-sop-row-pref small').textContent, 'Every 10 runs');

  $('#evoSopPrefDialog') && $('[data-evo-sop-pref-open="wf-bug"]').click();
  await settle(3);
  const pref = await copy();
  assert.deepEqual(leftovers, []);
  assert.match(pref.querySelector('#evoSopPrefTitle').textContent, /^Bug fixer · Optimization priorities$/);
  assert.equal(pref.querySelector('[data-evo-sop-pref-preset="cost"]').textContent.replace(/\s+/g, ' ').trim(), 'Save cost Fewer tokens › Fewer tool calls');
  assert.equal(pref.querySelector('[data-evo-sop-pref-preset="speed"]').textContent.replace(/\s+/g, ' ').trim(), 'Speed up Faster › Fewer tool calls');
  const optsHost = pref.querySelector('#evoSopPrefOptions');
  const firstOption = pref.querySelector('.evo-sop-pref-option[data-pref-key="tokens"]');
  assert.equal(firstOption.querySelector('.evo-sop-pref-copy b').textContent, 'Reduce tokens');
  assert.equal(firstOption.querySelector('.evo-sop-pref-copy small').textContent, 'Trim redundant context, repeated research and unproductive output');
  assert.equal(firstOption.querySelector('.evo-sop-rank').textContent, 'P1 main goal');
  assert.equal(firstOption.querySelector('[data-evo-sop-pref-move="down"]').getAttribute('aria-label'), 'Lower the priority of Reduce tokens');
  assert.equal(pref.querySelector('.evo-sop-pref-divider').textContent, 'Not used (check to add as the next priority)');
  assert.equal(pref.querySelector('[data-evo-sop-pref-preset="speed"]').getAttribute('title'), 'Faster › Fewer tool calls');
  $('[data-evo-sop-pref-close]').click();

  $('[data-evo-budget-open]').click();
  await settle(2);
  const budget = await copy();
  assert.deepEqual(leftovers, []);
  assert.equal(budget.querySelector('#evoBudgetTitle').textContent, 'Project RSI token budget');
  assert.equal(budget.querySelector('#evoBudgetDailyUsed').textContent, 'Used today: 0');
  assert.equal(budget.querySelector('#evoBudgetMonthlyUsed').textContent, 'Used this month: 0');
  assert.equal(budget.querySelector('#evoBudgetSave').textContent, 'Save budget');

  // Budget buttons with a limit render the numbers as a whole sentence.
  await app.evaluate(`evo.overview.budget={dailyTokenLimit:25000,dailyUsedTokens:0,monthlyTokenLimit:0,monthlyUsedTokens:0};evoRender()`);
  await settle(3);
  const limited = await copy();
  assert.deepEqual(leftovers, []);
  const btn = limited.querySelector('[data-evo-budget-open]');
  assert.equal(btn.textContent, 'Daily budget 0/25.0k');
  assert.equal(btn.getAttribute('title'), 'Today 0 / 25.0k; this month 0 / unlimited');
});

test('English LOOP detail, canary table and change tab leave no Chinese product copy', async (t) => {
  const { $, copy, leftovers, app } = await workbench(t);

  $('[data-evo-sop-open="wf-bug"]').click();
  await settle(6);
  const detail = await copy();
  assert.deepEqual(leftovers, []);
  assert.equal(detail.querySelector('#evoSopDetailTitle').textContent, 'Bug fixer');
  assert.match(detail.querySelector('.evo-sop-ver').textContent, /^v3 live$/);
  assert.equal(detail.querySelector('[data-evo-sop-back]').textContent, '‹ Back to LOOPs');
  assert.equal(detail.querySelector('[data-evo-sop-assert-open]').textContent, 'Result checks · Not set');
  assert.equal(detail.querySelector('[data-evo-sop-assert-open]').getAttribute('title'), 'No result checks by default (manual publish only). Click to add one in a sentence.');
  assert.equal(detail.querySelector('[data-evo-asset]').textContent, 'Versions & rollback · v3');
  const tabs = [...detail.querySelectorAll('[role=tab]')].map((el) => el.firstChild.textContent.trim());
  assert.deepEqual(tabs, ['Version history trend', 'Changes & problems']);
  assert.equal(detail.querySelector('.evo-sop-kpi-label').textContent, 'LOOP Score');
  assert.equal(detail.querySelector('.evo-sop-kpi-p1').textContent, 'P1 main goal');
  assert.match(detail.querySelector('.evo-sop-callout').textContent, /Canary in progress \(50% traffic · candidate v4\)/);
  assert.match(detail.querySelector('.evo-sop-callout').textContent, /Control 5 runs · candidate 5 runs \(target ≥5 per group\) · ok\. Publish to apply it and start the next round of statistics\./);
  assert.equal(detail.querySelector('[data-evo-sop-publish]').textContent.trim(), 'Publish v4');
  assert.match(detail.querySelector('.evo-sop-method summary').textContent, /How are the metrics and the three scoring layers calculated\?/);

  $('[data-evo-sop-scope="gray"]').click();
  const gray = await copy();
  assert.deepEqual(leftovers, []);
  const head = [...gray.querySelectorAll('thead th')].map((el) => el.textContent.trim());
  assert.equal(head[0], 'Canary round (old → candidate)');
  assert.match(gray.querySelector('.evo-sop-cell-sub').textContent, /^Control 5 \/ candidate 5 runs$/);
  assert.equal(gray.querySelector('[data-evo-sop-gray-expand]').textContent, 'Details (2)');
  $('[data-evo-sop-gray-expand="evp-gray"]').click();
  const expanded = await copy();
  assert.deepEqual(leftovers, []);
  assert.deepEqual([...expanded.querySelectorAll('.evo-sop-sub-table tbody tr')].map((tr) => tr.children[1].textContent.trim()), ['Old version (control)', 'Candidate']);
  assert.deepEqual([...expanded.querySelectorAll('.evo-sop-sub-table tbody tr')].map((tr) => tr.children[5].textContent.trim()), ['No', 'Yes']);

  $('[data-evo-sop-tab="change"]').click();
  const change = await copy();
  assert.deepEqual(leftovers, []);
  assert.match(change.querySelector('.evo-sop-batch-summary').textContent, /Batch samples10 runs/);
  assert.match(change.querySelector('.evo-sop-batch-summary').textContent, /Total tool calls110 calls/);
  assert.match(change.querySelector('.evo-sop-problem-hits').textContent, /^Seen 5 times · 4 runs$/);
  assert.match(change.querySelector('.evo-sop-problem-fix').textContent, /^Fix: read the index first$/);
  const splitHead = [...change.querySelectorAll('.evo-sop-split-head span')].map((el) => el.textContent.trim()).slice(0, 2);
  assert.deepEqual(splitHead, ['Before (original)', 'After (candidate)']);
  $('[data-evo-sop-diff-mode="inline"]').click();
  assert.ok($('.evo-sop-compact-diff'));

  // Every callout state reads as English product copy.
  const variants = [
    { enabled: false, stage: 'monitor', activeProposal: null },
    { stage: 'sleeping', activeProposal: null, consecutiveNoGain: 3, sleepStage: 1, sleepingUntil: '2026-11-28T00:00:00Z', sleepReason: 'x' },
    { stage: 'optimize', activeProposal: { id: 'p-d', status: 'drafting', title: 't' } },
    { stage: 'optimize', activeProposal: { id: 'p-dr', status: 'drafting', title: 't', refineRound: 1, refineHistory: [{ round: 1, verdict: 'v' }] } },
    { stage: 'optimize', activeProposal: { id: 'p-v', status: 'validating', title: 't', summary: { finished: 1, total: 3 } } },
    { stage: 'optimize', activeProposal: { id: 'p-pr', status: 'pending', title: 't', refineRound: 1, candidateContent: 'b', summary: { passed: true, verdict: 'v' } } },
    { stage: 'optimize', activeProposal: { id: 'p-u', status: 'pending', summary: { passed: false } } },
    { stage: 'monitor', activeProposal: null, lastProposal: { id: 'p-f', status: 'failed', error: 'e', refineRound: 1 } },
    { stage: 'monitor', activeProposal: null, lastProposal: null, pendingRuns: 10, batchSize: 10, autoBlockReason: 'r' },
    { stage: 'monitor', activeProposal: null, lastProposal: null, pendingRuns: 2, batchSize: 10, latestMetrics: { runs: 12 }, versions: [], grayRounds: [], changeFiles: [], recentEdits: [], problems: [] },
  ];
  for (const [i, v] of variants.entries()) {
    app.router.get('/api/evolution/sops/wf-bug?projectId=project-1', sopDetail(v));
    await app.evaluate('evoSOPLoadDetail(evoSOPState.view)');
    await settle(3);
    await copy();
    assert.deepEqual(leftovers, [], `callout variant ${i} left Chinese copy`);
    $('[data-evo-sop-scope="gray"]')?.click();
    const grayCopy = await copy();
    assert.deepEqual(leftovers, [], `callout variant ${i} gray tab left Chinese copy`);
    $('[data-evo-sop-tab="change"]')?.click();
    await copy();
    assert.deepEqual(leftovers, [], `callout variant ${i} change tab left Chinese copy`);
    $('[data-evo-sop-tab="trend"]')?.click();
  }
  // The empty-chart note is written at render time, so read it from the English copy.
  $('[data-evo-sop-scope="gray"]').click();
  const emptyCopy = await copy();
  assert.equal(emptyCopy.querySelector('#evoSopChartEmpty').textContent, 'No canary comparison data to chart yet');
  $('[data-evo-sop-scope="versions"]').click();
  const trendCopy = await copy();
  assert.equal(trendCopy.querySelector('#evoSopChartEmpty').textContent, 'Not enough past runs to draw a trend yet');
});

test('server-generated LOOP run notes translate whole instead of leaving Chinese behind', async () => {
  const window = await englishPage();
  // The manual/chatbot edit note and the sleeping note are formatted in Go with
  // a name, count or date in the middle; the failure note ends with a reason.
  assert.equal(window.lfTranslate('手动修改「代码审查」 · 等待新运行验证'), 'Manual edit “代码审查” · waiting for a new run to verify');
  assert.equal(window.lfTranslate('Chatbot 已调整「部署角色」 · 等待新运行验证'), 'Adjusted in chat “部署角色” · waiting for a new run to verify');
  assert.equal(window.lfTranslate('休眠中（连续 3 次无收益，预计 01-02 15:04 UTC 恢复）'), 'Sleeping (no gain in 3 runs in a row; expected to resume 01-02 15:04 UTC)');
  assert.equal(window.lfTranslate('休眠中（连续 1 次无收益，预计 01-02 15:04 UTC 恢复）'), 'Sleeping (no gain in 1 run in a row; expected to resume 01-02 15:04 UTC)');
  assert.equal(window.lfTranslate('上次优化失败 · 优化生成或回放未通过'), "Last optimization failed · Generating or replaying the optimization didn't pass");
  // User-typed asset names stay exactly as written.
  assert.equal(window.lfTranslate('手动修改「E2E 角色」 · 等待新运行验证'), 'Manual edit “E2E 角色” · waiting for a new run to verify');
  window.close();
});

test('the repository default label translates whole instead of leaving 仓库 behind', async () => {
  const window = await englishPage();
  assert.equal(window.lfTranslate('设为项目默认仓库'), 'Set as project default repository');
  assert.equal(window.lfTranslate('已绑定仓库，未设默认'), 'Repositories bound, no default set');
  // The shorter key that used to rewrite only its own prefix still works on its own.
  assert.equal(window.lfTranslate('设为项目默认'), 'Set as project default');
  window.close();
});
