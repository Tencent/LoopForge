import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿「」，。：（）、；！？]/;

// A routed run as the run page receives it: step names are what the user
// typed, the skip reasons are the server's Chinese wording.
const wf = {
  id: 'route-flow', name: '选路 LOOP',
  nodes: [
    { id: 'router', name: '脚本选路', type: 'script' },
    { id: 'fast', name: '快速分支', type: 'script' },
    { id: 'slow', name: '慢速分支', type: 'script' },
    { id: 'meta', name: '元数据', type: 'script', defaultTarget: 'fallback', joinRule: 'none_failed_min_one_success' },
    { id: 'big', name: '大改动', type: 'script' },
    { id: 'fallback', name: '兜底分支', type: 'script' },
  ],
  edges: [
    { id: 'c-fast', source: 'router', target: 'fast', condition: { type: 'route', values: ['fast'] } },
    { id: 'c-slow', source: 'router', target: 'slow', condition: { type: 'route', values: ['slow'] } },
    { id: 'f-m', source: 'fast', target: 'meta' },
    { id: 's-m', source: 'slow', target: 'meta' },
    { id: 'm-big', source: 'meta', target: 'big', condition: { type: 'artifact', artifact: 'meta', pointer: '/size/kind', equals: 'big' } },
    { id: 'm-fb', source: 'meta', target: 'fallback' },
  ],
};
const run = {
  id: 'route-run', status: 'waiting', workflowSnapshot: wf,
  nodes: {
    router: { status: 'succeeded', routeDecision: { values: ['fast'], selectedEdges: { 'id:c-fast': true, 'id:c-slow': false }, edgeKeyVersion: 1 } },
    fast: { status: 'succeeded' },
    slow: { status: 'skipped', skipReason: 'router 路由 [fast] 未选择此分支' },
    meta: { status: 'succeeded', routeDecision: { selectedEdges: { 'id:m-big': false, 'id:m-fb': true }, edgeKeyVersion: 1 } },
    big: { status: 'skipped', skipReason: 'meta 的产物 meta 字段 /size/kind 未匹配条件 "big"' },
    fallback: { status: 'succeeded' },
  },
};

async function labels(lang) {
  const app = await loadApp({ lang });
  try {
    return app.evaluate(`
      (() => {
        const run=${JSON.stringify(run)},wf=run.workflowSnapshot,node=id=>wf.nodes.find(n=>n.id===id);
        const edge=id=>{const index=wf.edges.findIndex(e=>e.id===id);return [wf.edges[index],index]};
        return {
          selected:edgeRunLabel(...edge('c-fast'),run,wf),
          skipped:edgeRunLabel(...edge('c-slow'),run,wf),
          waiting:edgeRunLabel(...edge('c-fast'),{...run,nodes:{...run.nodes,router:{status:'succeeded'}}},wf),
          condition:edgeConditionLabel({condition:{type:'route',values:[]}}),
          artifact:edgeConditionLabel({condition:{type:'artifact',pointer:'/size',equals:'big'}}),
          route:skipReasonText(run.nodes.slow,wf,node('slow')),
          artifactReason:skipReasonText(run.nodes.big,wf,node('big')),
          nested:skipReasonText({skipReason:'slow 已跳过（router 路由 [fast] 未选择此分支）；meta 已命中其他条件，未选择默认分支'},
            {...wf,edges:[...wf.edges,{id:'s-x',source:'slow',target:'x'},{id:'m-x',source:'meta',target:'x'}]},{id:'x',name:'汇总'}),
          fallback:skipReasonText({},wf,node('big')),
          card:gateResultCardHTML(run.nodes.big,'script',wf,node('big')),
        };
      })()
    `);
  } finally {
    app.close();
  }
}

test('English mode labels routed edges and skip reasons without Chinese wording', async () => {
  const en = await labels('en');
  assert.equal(en.selected, 'Selected');
  assert.equal(en.skipped, 'Skipped');
  assert.equal(en.waiting, 'Awaiting route');
  assert.equal(en.condition, 'Condition');
  assert.equal(en.artifact, 'Artifact/size = big');
  // Step names stay as typed; only the server's wording around them is rebuilt.
  assert.equal(en.route, 'Upstream 脚本选路 route [fast] did not select this branch, so 慢速分支 was skipped');
  assert.equal(en.artifactReason, 'Upstream 元数据: artifact meta field /size/kind did not match "big", so 大改动 was skipped');
  assert.equal(en.nested, 'Upstream 慢速分支 was skipped (脚本选路 route [fast] did not select this branch); 元数据 matched another condition, so the default branch was not taken, so 汇总 was skipped');
  assert.equal(en.fallback, 'The upstream branch was not selected');
  // The reason quotes step names, so the i18n pass must leave it alone.
  assert.match(en.card, /<p data-i18n-data>/);
  for (const key of ['selected', 'skipped', 'waiting', 'condition', 'artifact', 'fallback']) {
    assert.doesNotMatch(en[key], HAN, `${key}: ${en[key]}`);
  }
});

test('Chinese mode keeps the existing routing wording', async () => {
  const zh = await labels('zh');
  assert.equal(zh.selected, '已选中');
  assert.equal(zh.skipped, '已跳过');
  assert.equal(zh.waiting, '待选路');
  assert.equal(zh.condition, '条件');
  assert.equal(zh.artifact, '产物/size = big');
  assert.equal(zh.route, '上游脚本选路 路由 [fast] 未选择此分支，因此跳过 慢速分支');
  assert.equal(zh.artifactReason, '上游元数据 的产物 meta 字段 /size/kind 未匹配条件 "big"，因此跳过 大改动');
  assert.equal(zh.nested, '上游慢速分支 已跳过（脚本选路 路由 [fast] 未选择此分支）；元数据 已命中其他条件，未选择默认分支，因此跳过 汇总');
  assert.equal(zh.fallback, '上游分支未被选中');
});

// The run topology (main #1749's renderRunTopology) builds its dependency
// captions and skipped-edge markers at render time, so the i18n dictionary
// never sees them; English mode has to generate them through lfT as well.
async function graphText(lang) {
  const app = await loadApp({ lang });
  try {
    app.router.get('/api/runs/route-run', { ...run, status: 'succeeded' });
    const out = app.evaluate(`
      (() => {
        const run=${JSON.stringify(run)};
        state.data.runs=[run];state.selectedRun=run.id;state.activeRun=run;
        switchView('runs');showRunDetail('run.id'.replace('run.id',run.id));
        const host=document.querySelector('#runsView');
        return {
          nodes:[...host.querySelectorAll('[data-run-node] small')].map(el=>el.textContent),
          titles:[...host.querySelectorAll('[data-run-node]')].map(el=>el.title),
          skippedEdges:[...host.querySelectorAll('.run-graph-edge.is-skipped')].map(el=>el.dataset.runEdgeSource+'>'+el.dataset.runEdgeTarget),
        };
      })()
    `);
    await settle(4);
    out.nodes = [...app.document.querySelectorAll('#runsView [data-run-node] small')].map((el) => el.textContent);
    out.titles = [...app.document.querySelectorAll('#runsView [data-run-node]')].map((el) => el.title);
    out.skippedEdges = [...app.document.querySelectorAll('#runsView .run-graph-edge.is-skipped')].map((el) => el.dataset.runEdgeSource+'>'+el.dataset.runEdgeTarget);
    return out;
  } finally {
    app.close();
  }
}

test('English mode writes topology dependency captions and route labels in English', async () => {
  const en = await graphText('en');
  assert.ok(en.nodes.length >= 6, JSON.stringify(en.nodes));
  const upstream = en.nodes.filter((text) => text.includes('Upstream'));
  assert.ok(upstream.length, JSON.stringify(en.nodes));
  // Conditional captions on the new positioned layout: the taken fast branch,
  // the untaken slow/big branches and the default fallback route.
  assert.ok(en.nodes.some((text) => text.includes('fast · Selected')), JSON.stringify(en.nodes));
  assert.ok(en.nodes.some((text) => text.includes('slow · Skipped')), JSON.stringify(en.nodes));
  assert.ok(en.nodes.some((text) => text.includes('meta/size/kind = big · Skipped')), JSON.stringify(en.nodes));
  assert.ok(en.nodes.some((text) => text.includes('Default route · Selected')), JSON.stringify(en.nodes));
  // The two upstream names join with an English comma in English mode.
  assert.ok(en.nodes.some((text) => text.includes('Upstream 快速分支, 慢速分支')), JSON.stringify(en.nodes));
  // Skipped steps (the untaken branches) carry an English status caption too.
  assert.ok(en.nodes.some((text) => text.startsWith('Skipped · attempt 0')), JSON.stringify(en.nodes));
  assert.ok(en.nodes.every((text) => !text.startsWith('已跳过')), JSON.stringify(en.nodes));
  // Dashed edges mark the route branches that were not taken (plus edges out
  // of a skipped step).
  assert.deepEqual([...en.skippedEdges].sort(), ['meta>big', 'router>slow', 'slow>meta'], JSON.stringify(en.skippedEdges));
  for (const text of [...en.nodes, ...en.titles]) assert.doesNotMatch(text, /阶段|并行|上游/, text);
});

test('Chinese mode keeps the topology dependency captions and route labels', async () => {
  const zh = await graphText('zh');
  assert.ok(zh.nodes.some((text) => text.includes('上游')), JSON.stringify(zh.nodes));
  assert.ok(zh.nodes.some((text) => text.includes('fast · 已选中')), JSON.stringify(zh.nodes));
  assert.ok(zh.nodes.some((text) => text.includes('meta/size/kind = big · 已跳过')), JSON.stringify(zh.nodes));
  assert.ok(zh.nodes.some((text) => text.includes('默认分支 · 已选中')), JSON.stringify(zh.nodes));
  assert.ok(zh.nodes.some((text) => text.includes('上游 快速分支、慢速分支')), JSON.stringify(zh.nodes));
  assert.ok(zh.nodes.some((text) => text.startsWith('已跳过 · attempt 0')), JSON.stringify(zh.nodes));
  assert.deepEqual([...zh.skippedEdges].sort(), ['meta>big', 'router>slow', 'slow>meta'], JSON.stringify(zh.skippedEdges));
});
