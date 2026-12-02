import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// The run graph mixes generated captions ("Stage 1 · In parallel 2",
// " · Upstream A, B") with the per-node status label. Each of them has to read
// in English too: stitching Chinese fragments around translated data leaves an
// English page half in Chinese.
const RUN = {
  id: 'run-graph', status: 'waiting', workflowId: 'flow-graph',
  workflowSnapshot: {
    id: 'flow-graph', name: 'Graph', version: 1, revision: 1,
    nodes: [
      { id: 'scan', name: 'Scan', type: 'script' },
      { id: 'alpha', name: 'Alpha', type: 'script' },
      { id: 'beta', name: 'Beta', type: 'script' },
      { id: 'gate', name: 'Gate', type: 'approval' },
      { id: 'tail', name: 'Tail', type: 'script' },
    ],
    edges: [
      { id: 'e1', source: 'scan', target: 'alpha', condition: { type: 'route', values: ['alpha'] } },
      { id: 'e2', source: 'scan', target: 'beta', condition: { type: 'route', values: ['beta'] } },
      { id: 'e3', source: 'alpha', target: 'gate' },
      { id: 'e4', source: 'beta', target: 'gate' },
      { id: 'e5', source: 'gate', target: 'tail' },
    ],
  },
  nodes: {
    scan: { nodeId: 'scan', status: 'succeeded', activity: '执行完成', attempt: 1,
      routeDecision: { selectedEdges: { 0: true }, edgeKeyVersion: 1 } },
    alpha: { nodeId: 'alpha', status: 'succeeded', activity: '执行完成', attempt: 1 },
    beta: { nodeId: 'beta', status: 'skipped', attempt: 1 },
    gate: { nodeId: 'gate', status: 'waiting_approval', attempt: 1 },
    tail: { nodeId: 'tail', status: 'pending', attempt: 0 },
  },
};

async function renderGraph(lang) {
  const app = await loadApp({ lang });
  app.evaluate(`state.data.workflows=${JSON.stringify([RUN.workflowSnapshot])};
    state.data.runs=[${JSON.stringify(RUN)}];state.activeRun=${JSON.stringify(RUN)};
    state.selectedRunNode='scan';`);
  app.evaluate('renderRunDetail(state.activeRun)');
  await settle();
  const host = app.document.getElementById('runDetail');
  return {
    app,
    captions: [...host.querySelectorAll('.graph-stage-name')].map(el => el.textContent),
    nodes: [...host.querySelectorAll('[data-run-node]')].map(el => ({
      id: el.dataset.runNode,
      text: el.querySelector('small')?.textContent || '',
    })),
  };
}

const STATUS_WORDS = ['待执行', '运行中', '已完成', '已跳过', '失败', '待确认', '已取消'];
const GRAPH_WORDS = ['阶段', '并行', '条件分支', '上游', '子 LOOP', '默认分支', '· 条件'];

test('an English run graph translates stage captions, statuses, and upstream suffixes', async (t) => {
  const { app, captions, nodes } = await renderGraph('en');
  t.after(app.close);
  // scan | alpha, beta | gate | tail
  assert.deepEqual(captions, ['Stage 1', 'Stage 2 · Conditional branches', 'Stage 3', 'Stage 4']);
  const by = Object.fromEntries(nodes.map(item => [item.id, item.text]));
  assert.equal(by.scan, 'Execution finished · attempt 1');
  assert.equal(by.alpha, 'Execution finished · attempt 1 · Upstream Scan · alpha · Not selected');
  assert.equal(by.beta, 'Skipped · attempt 1 · Upstream Scan · beta · Skipped');
  assert.equal(by.gate, 'Awaiting confirmation · attempt 1 · Upstream Alpha, Beta');
  assert.equal(by.tail, 'Pending · attempt 0 · Upstream Gate');
  for (const text of [by.scan, ...Object.values(by), ...captions]) {
    for (const word of [...STATUS_WORDS, ...GRAPH_WORDS]) assert.ok(!text.includes(word), `"${text}" still contains ${word}`);
  }
});

test('the Chinese run graph keeps its wording', async (t) => {
  const { app, captions, nodes } = await renderGraph('zh');
  t.after(app.close);
  assert.deepEqual(captions, ['阶段 1', '阶段 2 · 条件分支', '阶段 3', '阶段 4']);
  const by = Object.fromEntries(nodes.map(item => [item.id, item.text]));
  assert.equal(by.scan, '执行完成 · attempt 1');
  assert.equal(by.alpha, '执行完成 · attempt 1 · 上游   Scan · alpha · 未选中');
  assert.equal(by.beta, '已跳过 · attempt 1 · 上游   Scan · beta · 已跳过');
  assert.equal(by.gate, '待确认 · attempt 1 · 上游   Alpha、Beta');
});

test('parallel stages read "In parallel" in English and "并行" in Chinese', async (t) => {
  const run = structuredClone(RUN);
  run.workflowSnapshot.edges = [
    { id: 'p1', source: 'scan', target: 'alpha' },
    { id: 'p2', source: 'scan', target: 'beta' },
    { id: 'p3', source: 'alpha', target: 'tail' },
    { id: 'p4', source: 'beta', target: 'tail' },
  ];
  run.nodes = {
    scan: { nodeId: 'scan', status: 'running', attempt: 1 },
    alpha: { nodeId: 'alpha', status: 'running', attempt: 1 },
    beta: { nodeId: 'beta', status: 'running', attempt: 1 },
  };
  for (const [lang, expected] of [['en', 'Stage 2 · In parallel 2'], ['zh', '阶段 2 · 并行 2']]) {
    const app = await loadApp({ lang });
    app.evaluate(`state.data.workflows=${JSON.stringify([run.workflowSnapshot])};
      state.data.runs=[${JSON.stringify(run)}];state.activeRun=${JSON.stringify(run)};state.selectedRunNode='scan';`);
    app.evaluate('renderRunDetail(state.activeRun)');
    await settle();
    const captions = [...app.document.getElementById('runDetail').querySelectorAll('.graph-stage-name')].map(el => el.textContent);
    assert.deepEqual(captions, lang === 'en' ? ['Stage 1 · In parallel 2', expected, 'Stage 3'] : ['阶段 1 · 并行 2', expected, '阶段 3']);
    await app.close();
  }
});

test('live patches keep the English upstream suffix after a node update', async (t) => {
  const { app } = await renderGraph('en');
  t.after(app.close);
  app.evaluate("state.activeRun.nodes.alpha.status='waiting_approval';state.activeRun.nodes.alpha.attempt=2;patchRunLive(state.activeRun)");
  await settle();
  const text = app.document.querySelector('[data-run-node="alpha"] small').textContent;
  assert.equal(text, 'Awaiting confirmation · attempt 2 · Upstream Scan · alpha · Not selected');
});

test('a paused script keeps its status word translated', async (t) => {
  const run = structuredClone(RUN);
  run.pauseRequested = true;
  run.nodes = {
    scan: { nodeId: 'scan', status: 'succeeded', activity: '执行完成', attempt: 1 },
    alpha: { nodeId: 'alpha', status: 'waiting_approval', activity: '已由用户暂停，继续后脚本将从头执行', attempt: 2 },
  };
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`state.data.workflows=${JSON.stringify([run.workflowSnapshot])};
    state.data.runs=[${JSON.stringify(run)}];state.activeRun=${JSON.stringify(run)};state.selectedRunNode='scan';`);
  app.evaluate('renderRunDetail(state.activeRun)');
  await settle();
  const text = app.document.querySelector('[data-run-node="alpha"] small').textContent;
  assert.match(text, /^Paused · attempt 2 · Upstream Scan/);
  assert.ok(!STATUS_WORDS.some(word => text.includes(word)), text);
});
export { RUN };

test('the designer status badge and the issue progress list use the same status words', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const texts = app.evaluate(`JSON.stringify({
    designer: ['pending','running','succeeded','skipped','failed','waiting_approval','cancelled'].map(statusText),
    empty: statusText(''),
  })`);
  assert.deepEqual(JSON.parse(texts), {
    designer: ['Pending', 'Running', 'Completed', 'Skipped', 'Failed', 'Awaiting confirmation', 'Cancelled'],
    empty: '',
  });
  const zh = await loadApp({ lang: 'zh' });
  t.after(zh.close);
  assert.equal(zh.evaluate("statusText('waiting_approval')"), '待确认');
  assert.equal(zh.evaluate("statusText('succeeded')"), '已完成');
});

test('the paused-run panel offers Resume now in English', async (t) => {
  const run = structuredClone(RUN);
  run.pauseRequested = true;
  // Pausing turns the in-flight routing node into a paused manual gate.
  run.nodes.alpha = { nodeId: 'alpha', status: 'waiting_approval', activity: '用户暂停', attempt: 1 };
  for (const [lang, label] of [['en', '>Resume now<'], ['zh', '>直接继续<']]) {
    const app = await loadApp({ lang });
    app.evaluate(`state.data.workflows=${JSON.stringify([run.workflowSnapshot])};state.data.runs=[${JSON.stringify(run)}];state.activeRun=${JSON.stringify(run)};`);
    const html = app.evaluate(`pausedRunPanelHTML(state.activeRun)`);
    assert.ok(html.includes(label), `${lang}: ${html.slice(0, 200)}`);
    await app.close();
  }
});
