import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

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
