import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('a workflow card opens only its waiting runs and keeps delivered artifacts separate from retrospectives', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    const flow = state.data.workflows[0], other={...flow,id:'other-scope',name:'Other LOOP'};
    state.data.workflows.push(other);
    const now=new Date().toISOString();
    const base={workflowId:flow.id,createdAt:now,updatedAt:now,executionContext:{projectId:state.projectFilter}};
    state.data.runs=[
      {...base,id:'scope-waiting',status:'waiting'},
      {...base,id:'scope-running',status:'running'},
      {...base,id:'other-waiting',workflowId:other.id,status:'waiting'}
    ];
    switchView('sops');
  `);
  const waiting = app.document.querySelector('#sopCatalog [data-sop="flow-1"] [data-sop-waiting]');
  assert.match(waiting.textContent, /1待确认/);
  assert.match(waiting.closest('article').textContent, /1执行中/);
  waiting.click();
  assert.equal(app.document.querySelector('#runWorkflowFilter').value, 'flow-1');
  assert.equal(app.document.querySelector('[data-run-filter="waiting"]').getAttribute('aria-selected'), 'true');
  assert.deepEqual([...app.document.querySelectorAll('#runList .run-card')].map(node=>node.dataset.id), ['scope-waiting']);
  const html = app.evaluate(`nodeArtifactsHTML([
    {id:'final',name:'Report',path:'report.md',attempt:2},
    {id:'old',name:'Report',path:'report.md',attempt:1,stale:true},
    {id:'retro',name:'loop-retro',path:'.agentflow/loop-retro-build.md',attempt:2},
  ],{attempt:2,status:'succeeded'})`);
  const artifacts=app.document.createElement('div');
  artifacts.innerHTML=html;
  assert.match(artifacts.querySelector('[data-artifact="final"]').textContent,/最终版/);
  assert.equal(artifacts.querySelector('[data-artifact="old"]').closest('details').dataset.artifactGroup,'history');
  assert.equal(artifacts.querySelector('[data-artifact="retro"]').closest('details').dataset.artifactGroup,'retrospectives');
  assert.match(app.evaluate(`traceArtifactPreviewHTML({runId:'scope-waiting',category:'artifact',
      name:'artifact.published',attributes:{artifactId:'final'}})`),/data-review-artifact="final"/);
});

test('a LOOP card files a run that is only finishing after a failed step under the failure', async t => {
  const app = await loadApp();
  t.after(app.close);
  await app.evaluate(`
    const flow = state.data.workflows[0];
    const now=new Date().toISOString();
    const base={workflowId:flow.id,createdAt:now,updatedAt:now,executionContext:{projectId:state.projectFilter},kind:'loop',projectId:state.projectFilter};
    state.data.runs=[
      {...base,id:'settling',status:'running',nodes:{a:{status:'failed'}}},
      {...base,id:'active',status:'running',nodes:{a:{status:'running'}}}
    ];
    switchView('sops');
  `);
  // Only the healthy run is executing; the settling run is the failure the card reports.
  const counts = JSON.parse(JSON.stringify(app.evaluate('sopRunCounts(state.data.runs)')));
  assert.deepEqual(counts, { active: 1, waiting: 0, failing: 1 });
  const hint = app.document.querySelector('#sopCatalog [data-sop="flow-1"] .sop-card-hint').textContent;
  assert.equal(hint, '1 个实例有节点失败');
});

test('English LOOP cards keep the step-failed state readable and colored', async t => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  await app.evaluate(`
    const flow = state.data.workflows[0];
    flow.status='published';
    const now=new Date().toISOString();
    const base={workflowId:flow.id,createdAt:now,updatedAt:now,executionContext:{projectId:state.projectFilter},kind:'loop',projectId:state.projectFilter};
    state.data.runs=[{...base,id:'settling',status:'running',nodes:{a:{status:'failed'}}}];
    switchView('sops');
  `);
  const card = app.document.querySelector('#sopCatalog [data-sop="flow-1"]');
  // The badge of a LOOP with a failed step is translated and keeps the error tone.
  assert.equal(card.querySelector('.sop-card-hint').textContent, '1 with a failed step');
  const tones = [...card.querySelectorAll('[class*="tone-"]')].map(n => n.className);
  assert.ok(tones.includes('sop-badge tone-error'), tones.join(' | '));
  assert.match(card.textContent, /Step failed|step failed/);
  // Run status labels in the list were translated as well.
  assert.equal(app.evaluate(`runStatus('running')`), 'Running');
  assert.equal(app.evaluate(`runStatus('succeeded')`), 'Completed');
  assert.equal(app.evaluate(`runDisplayStatus({id:'w',kind:'workspace',status:'running'})`), 'Conversation workspace');
});

test('a failed step beside a gate stays visible after a sibling step finishes', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    const now=new Date().toISOString();
    const base={workflowId:'flow-1',createdAt:now,updatedAt:now,executionContext:{projectId:state.projectFilter}};
    state.data.workflowMetrics=[];
    const run={...base,id:'settled-beside-gate',status:'running',
      nodes:{build:{status:'failed'},gate:{status:'waiting_approval'},long:{status:'running'}}};
    state.data.runs=[run];
    switchView('runs');
  `);
  const card = () => app.document.querySelector('#runList .run-card[data-id="settled-beside-gate"] .hui-badge');
  assert.equal(card().dataset.status, 'failed');
  assert.match(card().textContent, /有节点失败/);
  // The gate now stops the run (status waiting) and the long branch finishes.
  app.evaluate(`
    const cached=state.data.runs[0];
    patchCachedRun(cached.id,{...cached,status:'waiting',nodes:{build:{status:'failed'},gate:{status:'waiting_approval'},long:{status:'succeeded'}}});
    renderRuns();
  `);
  const badge = app.document.querySelector('#runList .run-card[data-id="settled-beside-gate"] .hui-badge');
  assert.equal(badge.dataset.status, 'failed', 'a failed step is not demoted to plain waiting after the parallel branch settles');
  assert.equal(badge.textContent, '待确认 · 有节点失败');
  app.document.querySelector('[data-run-filter="failedstep"]').click();
  assert.deepEqual([...app.document.querySelectorAll('#runList .run-card')].map(n=>n.dataset.id), ['settled-beside-gate']);
  app.document.querySelector('[data-run-filter="waiting"]').click();
  assert.deepEqual([...app.document.querySelectorAll('#runList .run-card')].map(n=>n.dataset.id), []);
});

test('the LOOP card and run list distinguish open and ended runs with failed steps', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    const flow = state.data.workflows[0];
    const now=new Date().toISOString();
    const base={workflowId:flow.id,createdAt:now,updatedAt:now,executionContext:{projectId:state.projectFilter},status:'running'};
    state.data.runs=[
      {...base,id:'gate-running',nodes:{'node-1':{status:'running'},'node-2':{status:'waiting_approval'}}},
      {...base,id:'step-failed',nodes:{'node-1':{status:'failed'},'node-2':{status:'running'}}},
      {...base,id:'still-running',nodes:{'node-1':{status:'succeeded'},'node-2':{status:'running'}}},
      {...base,id:'user-paused',pauseRequested:true,nodes:{'node-1':{status:'running'},'node-2':{status:'waiting_approval',activity:'已由用户暂停，等待补充信息'}}},
      {...base,id:'failed-beside-gate',nodes:{'node-1':{status:'failed',activity:'exit status 1'},'node-2':{status:'waiting_approval'},'node-3':{status:'running'}}},
      {...base,id:'failed-at-gate',status:'waiting',nodes:{'node-1':{status:'failed'},'node-2':{status:'waiting_approval'},'node-3':{status:'succeeded'}}},
      {...base,id:'failed-in-other-loop',workflowId:'unrelated-loop',nodes:{'node-1':{status:'failed'},'node-2':{status:'running'}}},
      {...base,id:'settled-failure',status:'failed',finishedAt:now,nodes:{'node-1':{status:'failed'},'node-2':{status:'pending'}}},
      {...base,id:'preflight-failure',status:'failed',finishedAt:now,error:'template unavailable',nodes:{'node-1':{status:'pending'}}}
    ];
    switchView('sops');
  `);
  const card = app.document.querySelector('#sopCatalog [data-sop="flow-1"]');
  // A run with a failed step is reported as such, not hidden behind a sibling gate.
  assert.match(card.querySelector('.sop-badge-label').textContent, /有节点失败/);
  assert.doesNotMatch(card.querySelector('.sop-badge-label').textContent, /待确认/);
  assert.match(card.querySelector('.sop-run-kpis').textContent, /1执行中/);
  assert.match(card.querySelector('[data-sop-waiting]').textContent, /1待确认/);
  // The settled run's failure is counted too, not only the open ones.
  assert.match(card.querySelector('[data-sop-failing]').textContent, /4有节点失败/);
  assert.match(card.querySelector('[data-sop-failing]').getAttribute('title')||'', /已结束/);
  assert.doesNotMatch(card.querySelector('.sop-run-kpis').textContent, /4执行中/);
  const overview = app.document.querySelector('#sopOverview').textContent;
  assert.match(overview, /执行中1/);
  assert.match(overview, /待确认1/);
  assert.match(overview, /另有 4 个未结束的运行有节点失败，1 个已结束的运行有节点失败/);

  card.querySelector('[data-sop-failing]').click();
  assert.equal(app.document.querySelector('#runWorkflowFilter').value, 'flow-1');
  assert.equal(app.document.querySelector('[data-run-filter="failedstep"]').getAttribute('aria-selected'), 'true');
  const failedIds = ['failed-at-gate','failed-beside-gate','settled-failure','step-failed'];
  const visibleRunIds = () => [...app.document.querySelectorAll('#runList .run-card')].map(node=>node.dataset.id).sort();
  assert.deepEqual(visibleRunIds(), failedIds);
  assert.match(app.document.querySelector('#runList [data-id="failed-at-gate"] .hui-badge').textContent, /待确认 · 有节点失败/);
  app.document.querySelector('[data-run-filter="waiting"]').click();
  assert.deepEqual([...app.document.querySelectorAll('#runList .run-card')].map(node=>node.dataset.id), ['gate-running']);
  assert.match(app.document.querySelector('#runList [data-id="gate-running"] .hui-badge').textContent, /待确认/);
  app.document.querySelector('[data-run-filter="active"]').click();
  assert.deepEqual([...app.document.querySelectorAll('#runList .run-card')].map(node=>node.dataset.id), ['still-running']);
  app.document.querySelector('[data-run-filter="paused"]').click();
  assert.deepEqual([...app.document.querySelectorAll('#runList .run-card')].map(node=>node.dataset.id), ['user-paused']);
  assert.equal(app.document.querySelector('[data-run-filter="failedstep"] .sliding-tab-count').textContent, '4');
  app.document.querySelector('[data-run-filter="failedstep"]').click();
  assert.deepEqual([...app.document.querySelectorAll('#runList .run-card')].map(node=>node.dataset.id).sort(), failedIds);
  assert.match(app.document.querySelector('#runList [data-id="failed-beside-gate"] .hui-badge').textContent, /待确认 · 有节点失败/);
  assert.equal(app.document.querySelector('#runList [data-id="failed-beside-gate"] .hui-badge').dataset.status, 'failed');
  app.document.querySelector('[data-run-filter="waiting"]').click();
  assert.deepEqual([...app.document.querySelectorAll('#runList .run-card')].map(node=>node.dataset.id), ['gate-running'], 'a run with a failed step is not filed as merely awaiting confirmation');
});

test('a finished LOOP follows reruns from another tab and exits when deleted', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const ticks = new Map();
  let timer = 10000;
  const nativeSetInterval = app.window.setInterval.bind(app.window);
  const nativeClearInterval = app.window.clearInterval.bind(app.window);
  app.window.setInterval = (fn, delay, ...args) => {
    if (delay !== 4000) return nativeSetInterval(fn, delay, ...args);
    ticks.set(++timer, fn);
    return timer;
  };
  app.window.clearInterval = (id) => {
    if (!ticks.delete(id)) nativeClearInterval(id);
  };

  const id = 'run-statement-parent';
  const now = new Date().toISOString();
  const parent = {
    id, status: 'succeeded', revision: 5, workflowId: 'statement-parent', createdAt: now,
    workflowSnapshot: {
      id: 'statement-parent', name: 'Statement handoff',
      nodes: [{ id: 'audit', name: 'Audit statement', type: 'sop', sopWorkflowId: 'statement-child' }],
      edges: [],
    },
    nodes: { audit: { status: 'succeeded', attempt: 1, childRunId: 'run-child-original' } },
  };
  const child = (id, name, status) => ({
    id, workflowId: 'statement-child', status,
    workflowSnapshot: {
      id: 'statement-child', name,
      nodes: [{ id: 'signoff', name: 'Confirm the totals', type: 'approval' }], edges: [],
    },
    nodes: { signoff: { status: status === 'waiting' ? 'waiting_approval' : 'succeeded', attempt: 1 } },
  });
  let serverParent = parent;
  app.router.get('/api/runs/' + id, () => serverParent);
  app.router.get('/api/runs/run-child-original', () => child('run-child-original', 'Original audit', 'succeeded'));
  app.router.get('/api/runs/run-child-completed', () => child('run-child-completed', 'Completed rerun', 'succeeded'));
  app.router.get('/api/runs/run-child-current', () => child('run-child-current', 'Current audit', 'waiting'));
  app.evaluate(`switchView('runs');showRunDetail('${id}')`);
  await settle(8);
  const panel = () => app.document.querySelector('#runDetail .child-sop-panel')?.textContent || '';
  assert.match(panel(), /Original audit/);
  const poll = async () => {
    const tick = ticks.get(app.evaluate('state.poll'));
    assert.equal(typeof tick, 'function', 'open finished detail has a snapshot poll');
    tick();
    await settle(8);
  };

  // This rerun completed between polls. The parent status stayed the same,
  // but its child link and the associated panel have to move to the new attempt.
  serverParent = { ...parent, revision: 6, nodes: {
    audit: { status: 'succeeded', attempt: 2, childRunId: 'run-child-completed' },
  } };
  await poll();
  assert.match(panel(), /Completed rerun/);
  assert.doesNotMatch(panel(), /Original audit/);

  serverParent = { ...parent, status: 'running', revision: 7, nodes: {
    audit: { status: 'running', attempt: 3, childRunId: 'run-child-current' },
  } };
  await poll();
  assert.match(panel(), /Current audit/);
  assert.match(app.evaluate('state.runStream?.url'), /run-statement-parent\/stream/);
  assert.equal(app.evaluate('state.poll'), null);

  // A live connection that sees the run finish hands it back to the same watch.
  const stream = app.evaluate('state.runStream');
  stream.emit(JSON.stringify({ run: { ...serverParent, status: 'succeeded', revision: 8 } }), 'run');
  app.router.get('/api/runs/' + id, { error: 'run not found' }, 404);
  await poll();
  assert.equal(app.evaluate('state.selectedRun'), null);
  assert.equal(app.evaluate('state.poll'), null);
  assert.equal(app.evaluate(`state.data.runs.some(run=>run.id==='${id}')`), false);
  assert.equal(app.document.querySelector('#runsListSection').hidden, false);
});

test('run detail loads logs, telemetry, preview, workspace, evaluation, and child runs', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'), status: 'succeeded',
    finishedAt: '2026-10-21T10:05:00Z', artifactCount: 1,
    usage: { totalTokens: 2400, inputTokens: 1600, outputTokens: 800, costUsd: 0.24 },
    executionContext: {projectId:'project-1',clarificationInput:{status:'included',revision:'clarification-0123'}},
    workflowSnapshot: app.evaluate('structuredClone(state.data.workflows[0])'),
    nodes: {
      'node-1': { status: 'succeeded', attempt: 2, output: 'Implemented', startedAt: '2026-10-21T10:00:00Z',
        finishedAt: '2026-10-21T10:03:00Z', usage: { totalTokens: 1800 } },
      'node-2': { status: 'succeeded', attempt: 1, output: 'Approved', startedAt: '2026-10-21T10:03:00Z',
        finishedAt: '2026-10-21T10:05:00Z', usage: { totalTokens: 600 } },
    },
    artifacts: [{ id: 'artifact-1', name: 'Report', path: 'report.md', mediaType: 'text/markdown' }],
    childRuns: [{ id: 'run-child', status: 'succeeded', workflowName: 'Child flow' }],
  };
  app.router.get('/api/runs/run-1', run);
  app.router.get(/^\/api\/runs\/run-1\/logs\?/, {
    logs: [
      { sequence: 1, nodeId: 'node-1', level: 'info', message: 'Started', timestamp: '2026-10-21T10:00:00Z' },
      { sequence: 2, nodeId: 'node-1', level: 'error', message: 'Recovered', timestamp: '2026-10-21T10:01:00Z' },
    ], hasMore: false,
  });
  app.router.get(/^\/api\/runs\/run-1\/telemetry\?/, {
    events: [
      { sequence: 1, nodeId: 'node-1', category: 'reasoning', message: 'Thinking' },
      { sequence: 2, nodeId: 'node-1', category: 'tool', phase: 'finish', message: 'Tests' },
    ], hasMore: false,
  });
  app.router.get('/api/runs/run-1/preview', {
    available: true, url: 'http://127.0.0.1/preview/run-1/', backendUrl: 'http://127.0.0.1:8080',
    files: [{ path: 'index.html', size: 1200 }],
  });
  app.router.post('/api/runs/run-1/preview/session', { id: 'preview-1', url: 'http://127.0.0.1/preview/run-1/' });
  app.router.get('/api/runs/run-1/workspace', {
    available: true, path: '/workspace/atlas', repository: 'atlas-web',
    changes: [{ path: 'web/app.js', index: 'M', worktree: 'M' }],
  });
  app.router.get('/api/runs/run-1/eval', {
    id: 'eval-1', status: 'succeeded', score: 88, passed: true,
    result: { summary: 'Strong result', recommendations: [{ id: 'rec-1', title: 'Add regression test' }] },
  });

  app.evaluate(`state.data.runs=[${JSON.stringify(run)}];state.selectedRun='run-1';state.activeRun=state.data.runs[0]`);
  app.evaluate(`switchView('runs');showRunDetail('run-1')`);
  await settle(8);
  await app.evaluate(`loadRunLogs('run-1','node-1')`);
  await app.evaluate(`loadRunTelemetry('run-1','node-1')`);
  await app.evaluate(`loadRunPreview('run-1',{})`);
  await app.evaluate(`loadRunWorkspace('run-1',{refresh:true})`);
  await app.evaluate(`loadRunEval('run-1',false)`);
  app.evaluate(`renderRunDetail(state.activeRun);renderRunOverview();refreshChildRuns(state.activeRun)`);
  for (const tab of app.document.querySelectorAll('#runsView [role="tab"], #runsView .run-tab')) {
    tab.click();
    await settle(2);
  }
  assert.match(app.document.querySelector('#runsView').textContent, /Implemented|Strong result|Report|2400|2\.4k/i);
  assert.match(app.document.querySelector('.run-clarification-evidence').textContent,/本次运行已携带澄清结论.*clarification-0123/s);
  assert.match(app.evaluate(`clarificationEvidenceHTML({executionContext:{clarificationInput:{status:'included',source:'conversation',revision:'r1'}}},'run')`),/本次运行已携带对话中确认的澄清结论与答复.*r1/s);
});

for (const entry of ['showRunDetail', 'applyRunPayload']) {
  test(`${entry} shows the failure reason for an unbound auto-assigned run`, async (t) => {
    const app = await loadApp();
    t.after(app.close);
    const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
    const reason = '兼容的项目执行机器已离线超过 2 分钟，请启动执行机器后重试';
    const run = {
      id: 'run-1', workflowId: workflow.id, workflowSnapshot: workflow,
      status: 'failed', admissionState: 'unstarted', revision: 2,
      createdAt: '2026-11-25T10:00:00Z', queueEnteredAt: '2026-11-25T10:00:00Z', updatedAt: '2026-11-25T10:03:01Z',
      // The API omits executionMode when the run is unbound.
      executionContext: { projectId: workflow.projectId, executionPool: 'project-auto' },
      nodes: Object.fromEntries(workflow.nodes.map(({ id }) => [id, { nodeId: id, status: 'pending', attempt: 0 }])),
      events: [{ id: 'adm-2', runId: 'run-1', type: 'run.failed', message: reason, timestamp: '2026-11-25T10:03:01Z' }],
    };
    const live = entry === 'applyRunPayload';
    const initial = live ? { ...run, status: 'queued', admissionState: 'queued', revision: 1, events: null } : run;
    const summary = { ...initial, workflowSnapshot: { id: workflow.id, name: workflow.name, nodes: null }, events: null };
    app.router.get('/api/runs/run-1', initial);
    app.evaluate(`state.data.runs=[${JSON.stringify(summary)}];switchView('runs');showRunDetail('run-1')`);
    await settle(8);

    if (live) {
      const stream = app.evaluate('state.runStream');
      const update = { ...run, executionContext: { ...run.executionContext, executionMode: '' } };
      stream.emit({ run: update, telemetryDelta: [], logDelta: [] }, 'run');
    }
    const callout = app.document.querySelector('#runDetail .run-detail-header + .approval-callout');
    assert.equal(callout?.querySelector('b')?.textContent, '自动分配失败');
    assert.equal(callout.querySelector('p').textContent, reason);
    assert.equal(callout.closest('[hidden]'), null);
  });
}

test('live run redraws keep the current IDE document until the workspace is recycled', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'),
    status: 'running',
    workflowSnapshot: {
      ...app.evaluate('structuredClone(state.data.workflows[0])'),
      autoSelectSandbox: true, sandboxProfileId: 'project-toolchain',
    },
    nodes: {
      'node-1': { status: 'succeeded', gateResult: { decision: 'pass' } },
      'node-2': { status: 'running' },
    },
  };
  const workspacePath = '/api/runs/run-1/workspace';
  app.router.get('/api/runs/run-1', run);
  app.router.get(workspacePath, { available: true, readOnly: false });
  app.evaluate('state.data.runs=[' + JSON.stringify(run) + "];switchView('runs');showRunDetail('run-1')");
  await settle(8);
  const detail = app.document.querySelector('#runDetail');
  detail.querySelector('[data-run-node="node-1"]').click();
  detail.querySelector('[data-run-tab="workspace"]').click();
  await settle(8);

  const header = detail.querySelector('.run-detail-header');
  const frame = detail.querySelector('[data-vscode-frame]');
  const frameWindow = frame.contentWindow;
  assert.ok(frameWindow);
  const stream = app.evaluate('state.runStream');
  const sandbox = header.querySelector('[data-run-sandbox]');
  assert.equal(sandbox.title, 'project-toolchain');
  const events = [{ type: 'sandbox.selected', message: 'Agent 选择沙箱 project-toolchain' }];
  stream.emit({ run: { ...run, revision: 2, events } }, 'run');
  assert.equal(detail.querySelector('.run-detail-header'), header, 'a passed gate needs no prompt');
  assert.equal(sandbox.title, events[0].message);

  const withOutput = {
    ...run,
    revision: 3,
    nodes: {
      ...run.nodes,
      'node-1': { ...run.nodes['node-1'], output: 'New result' },
    },
  };
  stream.emit({ run: withOutput }, 'run');
  assert.notEqual(detail.querySelector('.run-detail-header'), header, 'new output redraws details');
  assert.equal(detail.querySelector('.node-output pre').textContent, 'New result');
  assert.equal(detail.querySelector('[data-vscode-frame]'), frame);
  assert.ok(frame.contentWindow === frameWindow, 'detail redraw keeps the IDE browsing context');

  app.evaluate('renderWorkspacePane(state.activeRun)');
  assert.ok(frame.contentWindow === frameWindow, 'workspace render keeps the IDE browsing context');

  app.router.get(workspacePath, { available: false, reason: '工作区已回收' });
  stream.emit({ run: { ...withOutput, revision: 4, workspaceCleanedAt: '2026-11-23T08:00:00Z' } }, 'run');
  await settle(8);
  assert.equal(detail.querySelector('[data-vscode-frame]'), null);
  assert.match(detail.querySelector('[data-run-pane="workspace"]').textContent, /工作区已回收/);
});

test('reopening a completed child workspace checks the owner and keeps a healthy IDE', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'),
    status: 'succeeded',
    executionContext: { projectId: 'p-1', parentRunId: 'parent', workspaceRunId: 'parent' },
  };
  const workspacePath = '/api/runs/run-1/workspace';
  const restorePath = workspacePath + '/restore';
  const active = { available: true, readOnly: true };
  let info = active;
  app.router.get('/api/runs/run-1', run);
  app.router.get(workspacePath, () => info);
  app.evaluate('state.data.runs=[' + JSON.stringify(run) + "];switchView('runs');showRunDetail('run-1')");
  await settle(8);
  const detail = app.document.querySelector('#runDetail');
  const overview = detail.querySelector('[data-run-tab="overview"]');
  const workspace = detail.querySelector('[data-run-tab="workspace"]');
  const frame = () => detail.querySelector('[data-vscode-frame]');
  workspace.click();
  await settle();
  const initialFrame = frame();
  assert.ok(initialFrame);
  const initialWindow = initialFrame.contentWindow;

  overview.click();
  let finishRefresh;
  info = new Promise((resolve) => { finishRefresh = resolve; });
  workspace.click();
  assert.equal(app.router.calls.filter((call) => call.path === workspacePath).length, 2);
  assert.equal(frame().contentWindow, initialWindow);
  finishRefresh(active);
  await settle();
  assert.equal(frame(), initialFrame);
  assert.equal(frame().contentWindow, initialWindow);

  overview.click();
  info = { available: false, restorable: true, reason: '工作区已回收' };
  let finishRestore;
  app.router.post(restorePath, () => new Promise((resolve) => { finishRestore = resolve; }));
  workspace.click();
  await settle();
  assert.equal(frame(), null);
  assert.match(detail.querySelector('[data-run-pane="workspace"]').textContent, /正在恢复工作区/);
  assert.equal(app.router.calls.filter((call) => call.path === restorePath).length, 1);
  info = active;
  finishRestore({ restored: true });
  await settle(8);
  assert.ok(frame());

  overview.click();
  info = { available: false, restorable: false, reason: '远程执行机器当前离线或工作区通道不可用' };
  workspace.click();
  await settle();
  assert.equal(frame(), null);
  assert.match(detail.querySelector('[data-run-pane="workspace"]').textContent, /远程执行机器当前离线/);
  assert.equal(detail.querySelector('[data-workspace-restore]').hidden, true);
  assert.equal(app.router.calls.filter((call) => call.path === restorePath).length, 1);
});

test('run detail node topology renders an icon glyph instead of undefined', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
  const nodes = Object.fromEntries((workflow.nodes || []).map((node) => [node.id, { status: 'succeeded', attempt: 1 }]));
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'), status: 'succeeded', finishedAt: '2026-10-21T10:05:00Z',
    workflowSnapshot: workflow, nodes,
  };
  app.router.get('/api/runs/run-1', run);
  app.evaluate(`state.data.runs=[${JSON.stringify(run)}];state.selectedRun='run-1';state.activeRun=state.data.runs[0]`);
  app.evaluate(`switchView('runs');showRunDetail('run-1')`);
  await settle(6);
  const graph = app.document.querySelector('#runsView .run-graph');
  assert.ok(graph, 'run detail should render the node topology');
  const icons = [...graph.querySelectorAll('.graph-node .node-icon')];
  assert.equal(icons.length, (workflow.nodes || []).length, 'each topology node should have one icon slot');
  for (const icon of icons) {
    assert.equal(icon.textContent.trim(), '', 'node icon must not render stray text');
    assert.ok(icon.querySelector('svg'), 'node icon should render an svg glyph');
  }
  assert.doesNotMatch(graph.textContent, /undefined/);
});

test('run filtering, paging, status actions, and list/detail transitions remain interactive', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.runs=Array.from({length:28},(_,i)=>({...state.data.runs[0],id:'run-'+(i+1),
      status:['running','failed','succeeded','queued'][i%4],createdAt:new Date(Date.now()-i*60000).toISOString()}));
    state.runFilter='all';state.runQuery='';renderRuns();
  `);
  app.document.querySelector('[data-page-key="runs"][data-page="2"]')?.click();
  for (const button of app.document.querySelectorAll('#runsView [data-run-filter], #runsView .run-filter')) button.click();
  app.evaluate(`showRunList();showRunDetail('run-2');showRunList();renderRunFilterCounts(state.data.runs)`);
  assert.match(app.document.querySelector('#runsView').textContent, /共 28 条|运行记录/);
});

test('run search counts respect the keyword while project totals stay cumulative', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    const project=state.data.projects[0].id, flow=state.data.workflows[0].id;
    const template={workflowId:flow,executionContext:{projectId:project},input:'验收',createdAt:new Date().toISOString()};
    state.projectFilter=project;
    state.data.runs=[
      {...template,id:'pending-review',status:'waiting',usage:{totalTokens:12}},
      {...template,id:'ready',input:'安排发布',status:'succeeded',usage:{totalTokens:30}},
    ];
    state.runFilter='waiting';
    state.runWorkflowFilter=flow;
    state.runQuery='发布';
    document.querySelector('#runSearch').value='发布';
    renderRuns();
  `);
  const total = app.document.querySelector('#runOverview').textContent;
  assert.match(total, /本项目累计.*Token42/);
  assert.match(app.document.querySelector('#runFilterScope').textContent, /当前搜索结果/);
  assert.equal(app.document.querySelector('[data-run-filter="waiting"] .sliding-tab-count').textContent, '0');
  app.document.querySelector('#clearRunSearch').click();
  assert.equal(app.document.querySelector('#runSearch').value, '');
  assert.equal(app.evaluate('state.runFilter'), 'waiting');
  assert.equal(app.evaluate('state.runWorkflowFilter === state.data.workflows[0].id'), true);
  assert.equal(app.document.querySelector('[data-run-filter="waiting"] .sliding-tab-count').textContent, '1');
  assert.equal(app.document.querySelector('#runOverview').textContent, total);
});

test('conversation workspaces stay out of LOOP run lists and counts but keep their requirement', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const out = JSON.parse(app.evaluate(`
    const pid=state.projectFilter||state.data.projects[0].id;
    state.data.issues=[...(state.data.issues||[]),{id:'iss-conv',projectId:pid,number:42,title:'修复登录页文案',workflowId:state.data.workflows[0].id}];
    state.data.runs=[
      {id:'sop-1',workflowId:'wf-a',status:'succeeded',input:'LOOP run',createdAt:new Date(Date.now()-60000).toISOString(),executionContext:{projectId:pid},nodes:{a:{status:'succeeded'}},workflowSnapshot:{name:'LOOP A'}},
      {id:'ws-linked',kind:'workspace',workflowId:'conversation-workspace',status:'waiting',input:'对话改代码：改登录文案',createdAt:new Date().toISOString(),executionContext:{projectId:pid,issueId:'iss-conv'},usage:{totalTokens:999},workflowSnapshot:{id:'conversation-workspace',name:'对话工作区'}},
      {id:'ws-review',kind:'workspace',workflowId:'conversation-workspace',status:'waiting',input:'对话改代码：只读评审 MR 546',createdAt:new Date().toISOString(),workspaceCleanedAt:new Date().toISOString(),executionContext:{projectId:pid},workflowSnapshot:{name:'对话工作区'}}
    ];
    state.runFilter='all';state.runQuery='';state.runWorkflowFilter='';renderRuns();
    const ids=[...document.querySelectorAll('#runList .run-card')].map(el=>el.dataset.id);
    const total=document.querySelector('#runPager .run-total').textContent;
    const overview=document.querySelector('#runOverview').textContent;
    state.runQuery='对话改代码';renderRuns();
    const searched=document.querySelectorAll('#runList .run-card').length;
    state.runQuery='';
    const issue=state.data.issues.find(i=>i.id==='iss-conv');
    const box=document.createElement('div');box.innerHTML=issueRow(issue);
    const row=[...box.querySelectorAll('.issue-table-row > *')].map(c=>c.textContent.trim());
    JSON.stringify({ids,total,overview,searched,live:liveRuns().map(r=>r.id),latest:latestIssueRun(issue,null)?.id||null,sop:issueSOPLabel(issue),row,palette:commandCatalog().filter(x=>x.kind==='运行').length})
  `));
  assert.deepEqual(out.ids, ['sop-1']);
  assert.match(out.total, /共 1 条/);
  assert.doesNotMatch(out.overview, /999/);
  assert.equal(out.searched, 0);
  assert.deepEqual(out.live, []);
  // The requirement list is unchanged: the linked workspace still shows as its LOOP.
  assert.equal(out.latest, 'ws-linked');
  assert.equal(out.sop, '对话工作区');
  assert.ok(out.row.includes('对话工作区'), JSON.stringify(out.row));
  assert.equal(out.palette, 1);
  // A direct link from the conversation still opens the workspace detail.
  app.router.get('/api/runs/ws-review', app.evaluate("structuredClone(state.data.runs.find(r=>r.id==='ws-review'))"));
  app.evaluate(`showRunDetail('ws-review')`);
  await settle(8);
  assert.match(app.document.querySelector('#runDetail').textContent, /对话工作区/);
});

test('run detail waits for an authoritative response and reacts to a failure while sibling work changes', async t => {
  const app = await loadApp();
  t.after(app.close);
  const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
  const run = {id:'run-loading',workflowId:workflow.id,workflowSnapshot:workflow,
    revision:3,status:'running',createdAt:new Date().toISOString(),executionContext:{projectId:'project-1'},
    nodes:{'node-1':{status:'failed',error:'exit 1'},'node-2':{status:'succeeded',attempt:1}}};
  let release;
  app.router.get('/api/runs/run-loading',()=>new Promise(resolve=>{release=resolve}));
  app.evaluate(`state.data.runs=[${JSON.stringify({...run,revision:2,nodes:{},workflowSnapshot:{id:workflow.id,name:workflow.name}})}];
    switchView('runs');showRunDetail('run-loading');`);
  const host = app.document.querySelector('#runDetail');
  assert.match(host.querySelector('[role="status"]').textContent,/正在读取运行详情/);
  assert.equal(host.querySelector('.run-detail-header'),null);
  release(run);
  await settle(8);
  assert.match(host.querySelector('.run-header-main .status').textContent,/节点失败，正在收尾/);
  assert.equal(host.querySelector('[data-pause-run],[data-cancel-run]'),null);
  assert.match(host.querySelector('[data-run-node="node-2"]').textContent,/执行完成/);
  assert.ok(host.querySelector('[data-run-node="node-2"] .run-step-done'));
  app.evaluate(`applyRunPayload(${JSON.stringify({...run,revision:4,nodes:{...run.nodes,'node-2':{status:'running',attempt:2}}})})`);
  assert.match(host.querySelector('.run-header-main .status').textContent,/运行中 · 有节点失败/);
  assert.ok(host.querySelector('[data-pause-run]'));
  assert.ok(host.querySelector('[data-cancel-run]'));
});

test('a failed script override requires opening advanced recovery and confirming the exact attempt', async t => {
  const app = await loadApp();
  t.after(app.close);
  const workflow=app.evaluate('structuredClone(state.data.workflows[0])');
  workflow.nodes[0].type='script';
  const run={id:'run-script-recovery',workflowId:workflow.id,workflowSnapshot:workflow,status:'failed',createdAt:new Date().toISOString(),
    nodes:{'node-1':{status:'failed',error:'exit status 1',attempt:3,reworkCount:1}}};
  app.router.get('/api/runs/run-script-recovery',run);
  app.router.post('/api/runs/run-script-recovery/pass',{ok:true});
  app.evaluate(`switchView('runs');showRunDetail('run-script-recovery');
    var overrideConfirmed=false,overrideDialog=null;
    afConfirm=async options=>{overrideDialog=options;return overrideConfirmed}`);
  await settle(8);
  const host=app.document.querySelector('#runDetail');
  assert.equal(host.querySelector('.run-detail-header [data-pass-node], [data-approve]'),null);
  const advance=host.querySelector('.run-advanced-recovery');
  assert.equal(advance.open,false);
  advance.open=true;
  const pass=advance.querySelector('[data-pass-node]');
  await pass.onclick();
  assert.equal(app.router.calls.some(c=>c.path==='/api/runs/run-script-recovery/pass'),false);
  assert.equal(app.evaluate('overrideDialog.isDanger'),true);
  app.evaluate('overrideConfirmed=true');
  await pass.onclick();
  const call=app.router.calls.find(c=>c.path==='/api/runs/run-script-recovery/pass');
  assert.equal(call.body.nodeId,'node-1');
  assert.deepEqual(call.body.expected,{status:'failed',attempt:3,reworkCount:1});
});

test('run topology keeps independent branches on their own dependency paths', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
  workflow.nodes = ['design', 'api-dev', 'api-review', 'api-test', 'web-dev', 'web-review', 'web-test', 'integrate']
    .map(id => ({ id, name: id, type: 'agent' }));
  const edges = [
    ['design', 'api-dev'], ['api-dev', 'api-review'], ['api-review', 'api-test'],
    ['design', 'web-dev'], ['web-dev', 'web-review'], ['web-review', 'web-test'],
    ['api-test', 'integrate'], ['web-test', 'integrate'], ['design', 'integrate'],
  ];
  workflow.edges = edges.map(([source, target]) => ({ source, target, when: 'success' }));
  const nodes = Object.fromEntries(workflow.nodes.map((node, i) => [node.id, {
    status: 'succeeded', attempt: 1,
    startedAt: new Date(Date.UTC(2026, 9, 21, 10, i)).toISOString(),
    finishedAt: new Date(Date.UTC(2026, 9, 21, 10, i + 5)).toISOString(),
  }]));
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'), status: 'succeeded',
    workflowSnapshot: workflow, nodes,
  };
  app.router.get('/api/runs/run-1', run);
  app.evaluate(`switchView('runs');showRunDetail('run-1')`);
  await settle(6);

  const graph = app.document.querySelector('#runDetail .run-graph');
  assert.deepEqual([...graph.querySelectorAll('[data-run-edge-source]')].map(path =>
    [path.dataset.runEdgeSource, path.dataset.runEdgeTarget]), edges);
  const card = id => graph.querySelector('[data-run-node="' + id + '"]');
  const lane = id => Number.parseFloat(card(id).style.top);
  assert.equal(lane('api-dev'), lane('api-review'));
  assert.equal(lane('api-review'), lane('api-test'));
  assert.equal(lane('web-dev'), lane('web-review'));
  assert.equal(lane('web-review'), lane('web-test'));
  assert.ok(lane('api-dev') < lane('design') && lane('design') < lane('web-dev'));
  assert.equal(lane('design'), lane('integrate'));
  const shortcut=graph.querySelector('[data-run-edge-source="design"][data-run-edge-target="integrate"]').getAttribute('d');
  assert.doesNotMatch(shortcut,/ C | Q /,'the unobstructed straight shortcut uses a straight horizontal rail');
  const [,startX,startY,,endX,endY]=shortcut.split(' ').map(Number);
  assert.equal(startY,endY,'the shortcut stays horizontal through the corridor');
  assert.ok(startX<endX,'the shortcut progresses left to right');
  assert.ok(startY>lane('api-review')+Number.parseFloat(card('api-review').style.height)&&startY<lane('web-review'),
    'the shortcut uses the gap between the branches');
  assert.ok(endX<Number.parseFloat(card('integrate').style.left),'the arrow stops just shy of the target border');
  const webLong=graph.querySelector('[data-run-edge-source="web-test"][data-run-edge-target="integrate"]').getAttribute('d');
  assert.match(webLong,/ Q /,'branch merges use rounded orthogonal turns');
  const mergeArrows=[...graph.querySelectorAll('[data-run-edge-target="integrate"]')].filter(p=>p.getAttribute('marker-end'));
  assert.equal(mergeArrows.length,1,'merged target edges share one idle terminal arrow');
  assert.equal(graph.querySelectorAll('.run-graph-junction').length,2,'fan-out and fan-in rails render branch and merge junctions');
  const webNode=card('web-test');
  webNode.dispatchEvent(new app.window.MouseEvent('mouseover',{bubbles:true}));
  assert.ok(graph.querySelector('[data-run-edge-source="web-test"]').classList.contains('is-highlighted'));
  assert.ok(graph.querySelector('[data-run-edge-source="design"][data-run-edge-target="integrate"]').classList.contains('is-dimmed'));
  webNode.dispatchEvent(new app.window.MouseEvent('mouseout',{bubbles:true}));
  assert.deepEqual([...graph.querySelectorAll('[data-run-edge-source]')].map(path =>
    [path.dataset.runEdgeSource, path.dataset.runEdgeTarget]), edges,'hover cleanup preserves edge order');
  assert.doesNotMatch(graph.textContent, /阶段|并行 2/);
  const clock=new Intl.DateTimeFormat(undefined,{hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'});
  const start=clock.format(new Date(nodes['api-review'].startedAt));
  const end=clock.format(new Date(nodes['api-review'].finishedAt));
  assert.equal(card('api-review').querySelector('.graph-node-time').textContent, start + ' → ' + end);
  card('web-review').click();
  assert.equal(app.document.querySelector('#runDetail .node-inspector h3').textContent, 'web-review');
  const patchHTML=app.evaluate(`nodeArtifactCardHTML({id:'art-patch',name:'repository-patch.patch',path:'repository-patch.patch',attempt:1,size:512},true)`);
  assert.match(patchHTML,/<span class="artifact-file-icon"[^>]*>PATCH<\/span>/);
});

test('cross-column connectors use clear horizontal tracks and detour without crossing', async (t) => {
  const app=await loadApp();
  t.after(app.close);
  const result=JSON.parse(app.evaluate(`JSON.stringify((() => {
    const positions=new Map([
      ['design',{column:0,left:0,top:46}],
      ['backend',{column:1,left:238,top:0}],
      ['frontend',{column:1,left:238,top:92}],
      ['review',{column:2,left:476,top:0}],
      ['test',{column:3,left:714,top:0}],
      ['integrate',{column:4,left:952,top:46}],
    ]);
    const edges=[
      {index:0,source:'frontend',target:'integrate'},
      {index:1,source:'design',target:'integrate'},
      {index:2,source:'backend',target:'integrate'},
    ];
    return Object.fromEntries(runGraphLongEdges(edges,positions,192,76));
  })())`));
  assert.deepEqual(result[0],{lane:130,direct:true},'the unobstructed lower branch stays level until the merge');
  assert.deepEqual(result[1],{lane:84,direct:true},'the shortcut keeps the clear center corridor');
  assert.equal(result[2].direct,false);
  assert.ok(result[2].lane<0,'the obstructed upper link detours above intermediate cards without crossing the center spine');
});

test('column-gap vertical rails keep >=10px clearance across diamonds, dense fan-outs, and cycles', async (t) => {
  const app=await loadApp();
  t.after(app.close);
  const report=JSON.parse(app.evaluate(`JSON.stringify((() => {
    function renderProbe(nodeIds, edgePairs) {
      const wf={id:'w',name:'w',nodes:nodeIds.map(id=>({id,name:id,type:'agent'})),
        edges:edgePairs.map(([source,target])=>({source,target,when:'success'}))};
      const run={id:'r',status:'succeeded',workflowSnapshot:wf,
        nodes:Object.fromEntries(nodeIds.map(id=>[id,{status:'succeeded',attempt:1}]))};
      const host=document.createElement('div');
      host.innerHTML=nodeIds.map(id=>'<button class="graph-node" data-run-node="'+id+'"><span class="node-icon"></span><div><b>'+id+'</b><small></small></div></button>').join('');
      renderRunTopology(host,run,wf,wf.nodes);
      const segs=[];
      for(const p of host.querySelectorAll('.run-graph-edge')){
        const tokens=p.getAttribute('d').split(' ');
        let cx=0,cy=0;
        for(let i=0;i<tokens.length;){
          const cmd=tokens[i];
          if(cmd==='M'||cmd==='L'){
            const nx=Number(tokens[i+1]),ny=Number(tokens[i+2]);
            if(cmd==='L'&&Math.abs(nx-cx)<0.2&&Math.abs(ny-cy)>0.5){
              segs.push({src:p.dataset.runEdgeSource,tgt:p.dataset.runEdgeTarget,x:nx,y1:Math.min(cy,ny),y2:Math.max(cy,ny)});
            }
            cx=nx;cy=ny;i+=3;
          }else if(cmd==='Q'){
            cx=Number(tokens[i+3]);cy=Number(tokens[i+4]);i+=5;
          }else{i++;}
        }
      }
      const hits=[];
      for(let i=0;i<segs.length;i++)for(let j=i+1;j<segs.length;j++){
        const a=segs[i],b=segs[j];
        if(a.src===b.src&&Math.abs(a.x-b.x)<0.5)continue;
        if(a.tgt===b.tgt&&Math.abs(a.x-b.x)<0.5)continue;
        if(Math.abs(a.x-b.x)<10&&Math.min(a.y2,b.y2)-Math.max(a.y1,b.y1)>0.5){
          hits.push([a.src+'->'+a.tgt+'@'+a.x,b.src+'->'+b.tgt+'@'+b.x]);
        }
      }
      return {host,segs,hits};
    }
    const diamond=renderProbe(['A','B','C','D'],[['A','C'],['A','D'],['B','C'],['B','D']]);
    const fanout3=renderProbe(['A','B','C','D','E','F'],[['A','D'],['A','E'],['B','D'],['B','F'],['C','E'],['C','F']]);
    let seed=42,randomHits=0;
    const rnd=()=>(seed=(seed*1664525+1013904223)>>>0)/4294967296;
    for(let g=0;g<45;g++){
      const cols=3+Math.floor(rnd()*3),layers=[],nodes=[];
      for(let c=0;c<cols;c++){
        const k=1+Math.floor(rnd()*3),arr=[];
        for(let i=0;i<k;i++){const id='n'+c+'_'+i;arr.push(id);nodes.push(id);}
        layers.push(arr);
      }
      const edges=[];
      for(let c=0;c<cols-1;c++)for(const s of layers[c])for(let tc=c+1;tc<cols;tc++)for(const t of layers[tc]){
        if(rnd()<(tc===c+1?0.5:0.25))edges.push([s,t]);
      }
      if(edges.length)randomHits+=renderProbe(nodes,edges).hits.length;
    }
    const cyclic=renderProbe(['A','B','C'],[['A','B'],['B','C'],['B','A'],['C','A']]);
    const vb=cyclic.host.querySelector('svg').getAttribute('viewBox').split(' ').map(Number);
    let outOfBounds=0;
    for(const p of cyclic.host.querySelectorAll('.run-graph-edge')){
      const nums=p.getAttribute('d').split(' ').filter(t=>!['M','L','Q'].includes(t)).map(Number);
      for(let i=0;i<nums.length;i+=2){
        if(nums[i]<vb[0]||nums[i]>vb[0]+vb[2]||nums[i+1]<vb[1]||nums[i+1]>vb[1]+vb[3])outOfBounds++;
      }
    }
    return {
      diamondHits:diamond.hits.length,
      diamondGap:Math.abs(diamond.segs[0].x-diamond.segs[1].x),
      fanout3Hits:fanout3.hits.length,
      randomHits,
      cyclicHits:cyclic.hits.length,
      outOfBounds,
    };
  })())`));
  assert.equal(report.diamondHits,0);
  assert.ok(report.diamondGap>=12,'2x2 diamond crossing vertical rails keep generous clearance');
  assert.equal(report.fanout3Hits,0,'3 branching sources in one column separate cleanly');
  assert.equal(report.randomHits,0,'random multi-column DAGs have zero vertical rail collisions');
  assert.equal(report.cyclicHits,0,'multiple back-edges stagger without colliding');
  assert.equal(report.outOfBounds,0,'column-0 back-edges expand the SVG viewBox left bound cleanly');
});

test('a graph node that has not started or finished hides the zero default time', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
  const [first, second] = workflow.nodes;
  const nodes = {
    [first.id]: { status: 'pending', startedAt: '0001-01-01T00:00:00Z', finishedAt: '0001-01-01T00:00:00Z' },
    [second.id]: { status: 'running', startedAt: '2026-10-21T10:04:00Z', finishedAt: '0001-01-01T00:00:00Z' },
  };
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'), status: 'running',
    workflowSnapshot: workflow, nodes,
  };
  app.router.get('/api/runs/run-1', run);
  app.evaluate(`state.data.runs=[${JSON.stringify(run)}];state.selectedRun='run-1';state.activeRun=state.data.runs[0]`);
  app.evaluate(`switchView('runs');showRunDetail('run-1')`);
  await settle(6);
  const cards = [...app.document.querySelectorAll('#runDetail .graph-node')];
  const times = cards.map(card => card.querySelector('.graph-node-time').textContent);
  assert.ok(times.some(text => text === ''), 'an unstarted node has no time window');
  assert.ok(times.some(text => text.includes('现在') && !text.includes('0001')));
  assert.ok(times.every(text => !text.includes('0001')), times.join(' | '));
});

test('a skipped node explains the skip with the upstream step name and its own name', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
  const [first, second] = workflow.nodes;
  first.name = '收集证据';
  second.name = '放大分支';
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'), status: 'succeeded', artifacts: [],
    workflowSnapshot: workflow,
    nodes: {
      [first.id]: { status: 'succeeded', attempt: 1 },
      [second.id]: { status: 'skipped', attempt: 0, skipReason: `${first.id} 路由 [large] 未选择此分支` },
    },
  };
  app.evaluate(`state.activeRun=${JSON.stringify(run)};state.selectedRun=state.activeRun.id;
    state.selectedRunNode=${JSON.stringify(second.id)};renderRunDetail(state.activeRun)`);
  const reason = app.document.querySelector('#runDetail .node-skip-reason p');
  assert.ok(reason, 'skipped node shows its reason');
  assert.equal(reason.textContent, '上游收集证据 路由 [large] 未选择此分支，因此跳过 放大分支');
});

/** 渲染正在执行的节点，保留真实详情页与实时更新入口。 */
function renderActivityFixture(app) {
  app.evaluate(`
    state.activeRun={...state.data.runs[0],status:'running',pauseRequested:false,cancelRequested:false,
      workflowSnapshot:structuredClone(state.data.workflows[0]),artifacts:[],
      nodes:{'node-1':{status:'running',attempt:1,activity:'正在分析需求'},'node-2':{status:'pending'}}};
    state.selectedRun=state.activeRun.id;state.selectedRunNode='node-1';
    renderRunDetail(state.activeRun);
  `);
}

/** 同时检查活动文字、节点状态与拓扑卡片的动态呼吸反馈。 */
function assertInspectorMotion(app, active, message) {
  for (const selector of ['.node-activity-inline', '.node-inspector-status', '[data-run-node="node-1"]']) {
    const element = app.document.querySelector(`#runDetail ${selector}`);
    assert.ok(element, selector);
    assert.equal(element.classList.contains('is-running'), active, `${message}: ${selector}`);
  }
}

test('running node activity keeps its DOM and motion across streamed text updates', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  renderActivityFixture(app);
  assertInspectorMotion(app, true, 'initial running node');
  const activity = app.document.querySelector('#runDetail .node-activity-inline');
  const text = activity.querySelector('b');
  const status = app.document.querySelector('#runDetail .node-inspector-status');
  assert.equal(activity.hidden, false);
  app.evaluate(`startLiveRun(state.activeRun.id)`);
  const stream = app.evaluate('state.runStream');
  const next = '正在读取 <component> & 接口规范';
  stream.emit({ run: { id: 'run-1', status: 'running', nodes: { 'node-1': { activity: next } } } }, 'run');
  assert.equal(app.document.querySelector('#runDetail .node-activity-inline'), activity);
  assert.equal(activity.querySelector('b'), text, 'streamed text should not replace the animated element');
  assert.equal(app.document.querySelector('#runDetail .node-inspector-status'), status);
  assert.equal(text.textContent, next);
  assert.equal(text.children.length, 0, 'activity stays escaped text');
  assertInspectorMotion(app, true, 'streamed activity');
  stream.emit({ run: { id: 'run-1', status: 'running', nodes: {
    'node-1': { status: 'succeeded' }, 'node-2': { status: 'running' },
  } } }, 'run');
  assertInspectorMotion(app, false, 'selected completed node while another node runs');
  assert.equal(app.document.querySelector('#runDetail [data-run-node="node-2"]').classList.contains('is-running'), true, 'non-selected running node keeps breathing across patchRunLive');
  assert.equal(activity.querySelector('b').textContent, next, 'completed activity remains readable');
});

test('terminal, human-waiting, paused and cancelling runs stop inspector motion', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  for (const [label, runPatch, nodeStatus] of [
    ['completed', { status: 'succeeded' }, 'succeeded'],
    ['failed', { status: 'failed' }, 'failed'],
    ['cancelled', { status: 'cancelled' }, 'cancelled'],
    ['human approval', { status: 'waiting' }, 'waiting_approval'],
    ['paused', { status: 'paused' }, 'running'],
    ['pause requested', { pauseRequested: true }, 'running'],
    ['cancel requested', { cancelRequested: true }, 'running'],
  ]) {
    renderActivityFixture(app);
    app.evaluate(`Object.assign(state.activeRun,${JSON.stringify(runPatch)});
      state.activeRun.nodes['node-1'].status=${JSON.stringify(nodeStatus)};patchRunLive(state.activeRun)`);
    assertInspectorMotion(app, false, label);
    assert.equal(app.document.querySelector('#runDetail .node-activity-inline b').textContent, '正在分析需求', label);
  }
});

test('cancelled runs show a previously waiting approval as cancelled without changing its retry state', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  renderActivityFixture(app);
  app.evaluate(`
    state.activeRun.workflowSnapshot.nodes[0].type='approval';
    state.activeRun.workflowSnapshot.edges=[];
    state.activeRun.nodes['node-1']={status:'waiting_approval',attempt:1,activity:'等待人工确认'};
    state.activeRun.nodes['node-2']={status:'running',attempt:1};
    renderRunDetail(state.activeRun);
  `);
  const host = app.document.querySelector('#runDetail');
  const gateCard = () => host.querySelector('[data-run-node="node-1"]');
  const nodeStatus = () => host.querySelector('.node-inspector-status');
  assert.match(gateCard().textContent, /待确认/);
  assert.equal(nodeStatus().textContent, '待确认');

  for (const status of ['cancelled', 'canceled']) {
    await t.test(status, () => {
      app.evaluate(`
        applyRunPayload({...state.activeRun,status:${JSON.stringify(status)},nodes:{...state.activeRun.nodes,
          'node-2':{status:'cancelled',attempt:1}}},{list:false});
      `);
      assert.ok(gateCard().classList.contains('cancelled'));
      assert.match(gateCard().textContent, /已取消/);
      assert.equal(nodeStatus().textContent, '已取消');
      assert.ok(nodeStatus().classList.contains('cancelled'));
      assert.equal(host.querySelector('.node-activity-inline').hidden, true);
      assert.equal(host.querySelector('[data-approve],[data-reject]'), null);
      assert.match(host.querySelector('.run-progress-cell').textContent, /2 \/ 2 节点已结束/);
      assert.equal(app.evaluate("runMatchesFilter(state.activeRun,'cancelled')"), true);
      assert.equal(app.evaluate('runDisplayStatus(state.activeRun)'), '已取消');
      assert.equal(app.evaluate("state.activeRun.nodes['node-1'].status"), 'waiting_approval');

      app.evaluate(`applyRunPayload({...state.activeRun,status:'waiting'},{list:false})`);
      assert.equal(nodeStatus().textContent, '待确认');
      assert.match(gateCard().textContent, /待确认/);
    });
  }
});

test('a parent node only animates while its child LOOP is executing', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  renderActivityFixture(app);
  app.evaluate(`
    state.activeRun.nodes['node-1'].childRunId='child-activity';
    state.childRuns={'child-activity':{at:Date.now(),run:{id:'child-activity',status:'waiting',
      workflowSnapshot:{nodes:[{id:'review',name:'Review'}]},nodes:{review:{status:'waiting_approval'}}}}};
    renderRunDetail(state.activeRun);
  `);
  assertInspectorMotion(app, false, 'child waits for human approval on first render');
  app.evaluate(`state.childRuns['child-activity'].run.status='running';
    state.childRuns['child-activity'].run.nodes.review.status='running';patchRunLive(state.activeRun)`);
  assertInspectorMotion(app, true, 'child resumes execution');
  app.evaluate(`state.childRuns['child-activity'].run.nodes.review.status='waiting_approval';patchRunLive(state.activeRun)`);
  assertInspectorMotion(app, false, 'child approval node overrides its stale running status');

  app.evaluate(`state.childRuns['child-activity'].run.status='cancelled';renderRunDetail(state.activeRun)`);
  assert.equal(app.document.querySelector('.child-sop-row .status').textContent, '已取消');
  assert.equal(app.document.querySelector('.child-sop-callout.waiting_approval'), null);
});

test('child pause and cancellation polling refreshes motion without parent stream events', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  renderActivityFixture(app);
  const child = { id: 'child-activity', status: 'running', pauseRequested: false, cancelRequested: false,
    workflowSnapshot: { nodes: [{ id: 'work', name: 'Work' }] }, nodes: { work: { status: 'running' } } };
  app.evaluate(`state.activeRun.nodes['node-1'].childRunId='child-activity';
    state.childRuns={'child-activity':{at:Date.now(),run:${JSON.stringify(child)}}};renderRunDetail(state.activeRun)`);
  assertInspectorMotion(app, true, 'initial child execution');
  for (const flag of ['pauseRequested', 'cancelRequested']) {
    for (const requested of [true, false]) {
      app.router.get('/api/runs/child-activity', { ...child, [flag]: requested });
      app.evaluate(`state.childRuns['child-activity'].at=0;refreshChildRuns(state.activeRun)`);
      await settle(3);
      assert.equal(app.evaluate(`state.childRuns['child-activity'].run.${flag}`), requested);
      assertInspectorMotion(app, !requested, `${flag}=${requested} from child polling`);
    }
  }
});

test('run detail and artifact preview display strict two-layer knowledge citations', async (t) => {
  const app = await loadApp();
  t.after(app.close);

  const workflow = {
    ...app.evaluate('structuredClone(state.data.workflows[0])'),
    nodes: [{ id: 'node-1', name: '方案设计', type: 'agent' }],
  };
  const knowledgeReads = [
    {
      id: 'kr-cat',
      serverId: 'agentflow-knowledge',
      tool: 'list_documents',
      status: '命中',
      attempt: 1,
      evidences: [{ id: 'ev_cat_1', documentId: 'doc-cat', title: '目录文档不应混入.md' }],
    },
    {
      id: 'kr-search',
      serverId: 'agentflow-knowledge',
      tool: 'search_knowledge',
      query: '网关端口',
      status: '命中',
      attempt: 1,
      cited: true,
      evidences: [
        {
          id: 'ev_aaa_1',
          sourceId: 'wk::kb1',
          sourceName: '研发规范库',
          documentId: 'wk::doc1',
          title: '部署规范.md',
          locator: '#chunk-2',
          cited: true,
        },
        {
          id: 'ev_aaa_2',
          sourceId: 'wk::kb1',
          sourceName: '研发规范库',
          documentId: 'wk::doc2',
          title: '排障手册.md',
          locator: '#chunk-0',
          cited: false,
        },
      ],
    },
    {
      id: 'kr-read',
      serverId: 'agentflow-knowledge',
      tool: 'read_document',
      query: 'wk::doc3',
      status: '命中',
      attempt: 1,
      cited: false,
      evidences: [
        {
          id: 'ev_bbb_1',
          sourceId: 'wk::kb1',
          sourceName: '研发规范库',
          documentId: 'wk::doc3',
          title: '发布流程.md',
          locator: '#chunk-0..#chunk-2',
          cited: false,
        },
      ],
    },
  ];
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'),
    id: 'run-kb-1',
    status: 'succeeded',
    finishedAt: '2026-10-21T10:05:00Z',
    workflowSnapshot: workflow,
    nodes: {
      'node-1': {
        status: 'succeeded',
        attempt: 1,
        output: '采用默认端口 8080 [[knowledge:ev_aaa_1]]。',
        knowledgeReads,
      },
    },
    artifacts: [
      {
        id: 'art-kb-1',
        nodeId: 'node-1',
        attempt: 1,
        name: 'report.md',
        path: 'report.md',
        mediaType: 'text/markdown',
        size: 512,
        sha256: '1234567890abcdef',
        content: '# 总结\n\n端口见规范 [[knowledge:ev_aaa_1]]，示例代码 `[[knowledge:ev_aaa_1]]`。\n',
      },
    ],
  };

  app.router.get('/api/runs/run-kb-1', run);
  app.router.get('/api/runs/run-kb-1/artifacts/art-kb-1', run.artifacts[0].content);
  app.evaluate(`state.data.runs=[${JSON.stringify(run)}];state.selectedRun='run-kb-1';state.activeRun=state.data.runs[0]`);
  app.evaluate(`switchView('runs');showRunDetail('run-kb-1')`);
  await settle(6);

  const kbCard = app.document.querySelector('#runDetail .run-kb-card');
  assert.ok(kbCard, 'node inspector should render .run-kb-card');
  assert.match(kbCard.textContent, /实际使用 1 篇 · 检索读取 3 篇/);
  assert.match(kbCard.textContent, /部署规范\.md/);
  assert.match(kbCard.textContent, /发布流程\.md/);
  assert.match(kbCard.textContent, /排障手册\.md/);
  assert.match(kbCard.textContent, /\[1\] 已用于回答/);
  assert.match(kbCard.textContent, /已读正文 · 未引用/);
  assert.match(kbCard.textContent, /仅检索未采用/);
  assert.doesNotMatch(kbCard.textContent, /目录文档不应混入\.md/);
  assert.match(kbCard.querySelector('.run-kb-trace').textContent, /list_documents/);

  const outputPre = app.document.querySelector('#runDetail .node-output pre');
  assert.ok(outputPre, 'node output should render');
  assert.doesNotMatch(outputPre.textContent, /\[\[knowledge:/);
  const outCite = outputPre.querySelector('[data-kb-cite="1"]');
  assert.ok(outCite, 'node output should render numbered superscript [1]');
  assert.equal(outCite.textContent, '1');
  assert.equal(app.evaluate(`inspectorNeedsRefresh(document.querySelector('#runDetail'), state.activeRun)`), false);

  outCite.click();
  assert.ok(kbCard.querySelector('[data-kb-doc-index="1"]').classList.contains('is-highlighted'));

  await app.evaluate(`previewArtifact(state.activeRun, 'art-kb-1')`);
  await settle(3);
  const modal = app.document.querySelector('#artifactPreview');
  const mdBody = modal.querySelector('.markdown-body');
  assert.equal(mdBody.querySelector('code').textContent, '[[knowledge:ev_aaa_1]]');
  assert.doesNotMatch(mdBody.querySelector('p').textContent.replace(mdBody.querySelector('code').textContent, ''), /\[\[knowledge:/);
  assert.ok(mdBody.querySelector('[data-kb-cite="1"]'), 'artifact preview should render numbered superscript [1]');
  const artFooter = modal.querySelector('.run-kb-artifact-cites');
  assert.ok(artFooter, 'artifact preview should render citation footer');
  assert.match(artFooter.textContent, /实际使用 1 篇 · 检索读取 3 篇/);
  assert.match(artFooter.textContent, /部署规范\.md/);
});

test('run detail knowledge citations handle stripped artifacts, attempt isolation, copy cleanup, links, and English i18n', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const { readFile } = await import('node:fs/promises');
  const path = await import('node:path');
  const vm = await import('node:vm');
  const { WEB_ROOT } = await import('../lib/load-app.mjs');

  const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
  const firstNodeId = workflow.nodes[0].id;
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'),
    id: 'run-kb-edges',
    status: 'succeeded',
    workflowSnapshot: workflow,
    nodes: {
      [firstNodeId]: {
        status: 'succeeded',
        attempt: 1,
        output: '结论 [链接](https://example.com/spec?x=1) 见规范 [[knowledge:ev_aaa_1]]，示例代码 `[[knowledge:ev_aaa_1]]`。',
        knowledgeReads: [
          {
            id: 'kr-1',
            attempt: 1,
            serverId: 'agentflow-knowledge',
            tool: 'search_knowledge',
            status: '命中',
            cited: true,
            evidences: [
              {
                id: 'ev_aaa_1',
                sourceId: 'wk::kb1',
                sourceName: '研发规范库',
                documentId: 'wk::doc1',
                title: '部署规范.md',
                locator: '#chunk-2',
                cited: true,
                citedIn: ['节点输出', 'artifacts/report.md'],
              },
            ],
          },
        ],
      },
      [workflow.nodes[1]?.id || 'node-2']: {
        status: 'succeeded',
        attempt: 2,
        output: '重试无检索',
        knowledgeReads: [
          { id: 'kr-stale', attempt: 1, serverId: 'agentflow-knowledge', tool: 'search_knowledge', status: '命中', evidences: [{ id: 'ev_stale', title: '旧重试.md' }] },
        ],
      },
    },
    artifacts: [
      {
        id: 'art-stripped',
        nodeId: firstNodeId,
        attempt: 1,
        name: 'report.md',
        path: 'artifacts/report.md',
        mediaType: 'text/markdown',
        size: 512,
        sha256: '1234567890abcdef',
      },
    ],
  };

  let copied = [];
  Object.defineProperty(app.window.navigator, 'clipboard', {
    configurable: true,
    value: {
      writeText: async (txt) => {
        copied.push(txt);
      },
    },
  });
  Object.defineProperty(app.window, 'isSecureContext', { configurable: true, value: true });

  app.router.get('/api/runs/run-kb-edges', run);
  app.router.get(
    '/api/runs/run-kb-edges/artifacts/art-stripped',
    '# 交付\n\n[链接 [[knowledge:ev_aaa_1]]](https://example.com) 与正文 [[knowledge:ev_aaa_1]]。\n\n```md\n[[knowledge:ev_aaa_1]]\n```',
  );
  app.evaluate(`state.data.runs=[${JSON.stringify(run)}];state.selectedRun='run-kb-edges';state.activeRun=state.data.runs[0]`);
  app.evaluate(`switchView('runs');showRunDetail('run-kb-edges')`);
  await settle(6);

  const kbCard = app.document.querySelector('#runDetail .run-kb-card');
  assert.ok(kbCard, 'node 1 should render .run-kb-card');
  assert.match(kbCard.textContent, /引用位置：/);
  assert.match(kbCard.textContent, /artifacts\/report\.md/);

  // Clicking [data-copy-output] copies formatted citation [1] + References block cleanly.
  app.document.querySelector('#runDetail [data-copy-output]')?.click();
  await settle(2);
  assert.ok(copied.at(-1)?.includes('见规范 [1]'), 'copied node output should convert citation marker to [1]');
  assert.ok(copied.at(-1)?.includes('参考来源:'), 'copied node output should include References');
  assert.ok(copied.at(-1)?.includes('`[[knowledge:ev_aaa_1]]`'), 'copied node output should preserve code marker');

  // Previewing artifact: no button inside <a>, preview copy converts [1], source copy keeps raw marker.
  await app.evaluate(`previewArtifact(state.activeRun, 'art-stripped')`);
  await settle(3);
  const modal = app.document.querySelector('#artifactPreview');
  assert.equal(modal.querySelectorAll('.markdown-body a button').length, 0, 'must not nest <button> inside <a>');
  modal.querySelector('[data-copy-artifact]')?.click();
  await settle(2);
  assert.ok(copied.at(-1)?.includes('与正文 [1]。'));
  modal.querySelector('[data-mode="source"]')?.click();
  await settle(2);
  modal.querySelector('[data-copy-artifact]')?.click();
  await settle(2);
  assert.ok(copied.at(-1)?.includes('与正文 [[knowledge:ev_aaa_1]]。'));

  // Attempt 2 node with zero attempt-2 reads must not leak attempt 1 reads.
  if (workflow.nodes[1]?.id) {
    app.evaluate(`selectRunNode(${JSON.stringify(workflow.nodes[1].id)})`);
    await settle(3);
    assert.equal(app.document.querySelector('#runDetail .run-kb-card'), null);
  }

  // Verify English i18n renders KB chrome cleanly while preserving data-i18n-data doc titles.
  app.evaluate(`selectRunNode(${JSON.stringify(firstNodeId)});renderRunDetail(state.activeRun)`);
  await settle(4);
  app.document.documentElement.dataset.lang = 'en';
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(
      app.dom.getInternalVMContext(),
    );
  }
  const enCard = app.document.querySelector('#runDetail .run-kb-card');
  assert.match(enCard.textContent, /Knowledge base sources/);
  assert.match(enCard.textContent, /1 doc/);
  assert.match(enCard.textContent, /部署规范\.md/, 'document title in data-i18n-data must stay intact');
  assert.match(enCard.textContent, /Used in answer/);
});

test('run detail keeps the observation scope in both the trace and the logs pane', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
  const run = {
    id: 'run-1', workflowId: workflow.id, workflowSnapshot: workflow, status: 'waiting',
    createdAt: '2026-12-02T06:00:00Z',
    // The waiting approval node is auto-selected, and its scope still opens on
    // the whole run, so both panes offer the observation scope with value
    // "all" (the browser e2e asserted the logs pane and caught it missing).
    nodes: Object.fromEntries(workflow.nodes.map(({ id, type }) => [id,
      { nodeId: id, status: type === 'approval' ? 'waiting_approval' : 'succeeded', attempt: 1 }])),
  };
  app.router.get('/api/runs/run-1', run);
  app.router.get(/^\/api\/runs\/run-1\/logs\?/, { logs: [], hasMore: false });
  app.router.get(/^\/api\/runs\/run-1\/telemetry\?/, { events: [], hasMore: false });
  app.evaluate(`state.data.runs=[${JSON.stringify({ ...run, workflowSnapshot: { id: workflow.id, name: workflow.name, nodes: null } })}];switchView('runs');showRunDetail('run-1')`);
  await settle(8);
  await app.evaluate(`loadRunLogs('run-1')`);
  await app.evaluate(`loadRunTelemetry('run-1')`);
  app.evaluate(`renderRunDetail(state.activeRun)`);
  await settle(2);
  for (const pane of ['trace', 'logs']) {
    const scope = app.document.querySelector(`#runDetail [data-run-pane="${pane}"] [data-run-observation-scope]`);
    assert.ok(scope, `${pane} pane renders the observation scope`);
    assert.equal(scope.value, 'all');
  }
});
