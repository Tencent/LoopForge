import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('approval helpers explain gates, failures, pauses, and contextual payloads', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`
    (() => {
      const run={id:'approval-run',status:'waiting',workflowId:'flow-1',pauseRequested:false,
        workflowSnapshot:{id:'flow-1',name:'交付 LOOP',version:1,revision:1,nodes:[
          {id:'build',name:'构建',type:'script'},
          {id:'review',name:'人工验收',type:'approval',rejectTo:'build',taskPrompt:'检查测试结果'},
          {id:'ship',name:'发布',type:'agent'}],
          edges:[{source:'build',target:'review'},{source:'review',target:'ship'}]},
        nodes:{build:{status:'succeeded'},review:{status:'waiting_approval',gateResult:{decision:'human',actionRequired:'检查截图',
          reason:'视觉差异',summary:'需要确认',findings:[{title:'按钮颜色',evidence:'截图 1'}]}}}};
      state.data.runs=[run];state.activeRun=run;
      return {
        waiting:waitingNodeId(run),
        reason:approvalWaitReason(run,'review'),
        sections:humanGateSectionsHTML(run.nodes.review,run,run.workflowSnapshot.nodes[1]),
        buttons:waitingActionButtons(run.id,'review',run.nodes.review,run.workflowSnapshot.nodes[1],run.workflowSnapshot.nodes),
        context:withHumanContext({nodeId:'review',reason:'人工确认',context:'请保留日志'}),
        paused:pausedRunPanelHTML({...run,pauseRequested:true,nodes:{review:{status:'waiting_approval',activity:'用户暂停'}}}),
        recovery:failedNodeRecoveryCalloutHTML(run.id,{id:'build',name:'构建',type:'script'},{error:'exit 1'}),
        agentRecovery:failedNodeRecoveryCalloutHTML(run.id,{id:'ship',name:'发布',type:'agent'},
          {error:'CodeBuddy API Key invalid',gateResult:{decision:'pass',summary:'已实现',findings:[{title:'校验',evidence:'失败'}]}}),
        callout:approvalCalloutHTML(run.workflowSnapshot.nodes[1],run.nodes.review,run.workflowSnapshot.nodes),
        retryPanel:failedResumePanelHTML({...run,status:'failed',nodes:{build:{status:'failed'}},
          workflowSnapshot:{...run.workflowSnapshot,nodes:[{id:'build',name:'构建',type:'script'}]}}),
        pausedNodes:pausedWorkflowNodes({...run,pauseRequested:true,nodes:{review:{status:'waiting_approval',activity:'用户暂停'}}}).map(n=>n.id),
        refresh:refreshRunSOPButtonHTML({...run,status:'waiting'})
      };
    })()
  `);
  assert.equal(result.waiting, 'review');
  assert.match(result.reason, /「构建」已完成/);
  assert.match(result.reason, /确认后继续「发布」/);
  assert.match(result.sections, /检查截图|视觉差异|按钮颜色|截图 1/);
  assert.match(result.buttons, /退回上游「构建」/);
  assert.match(result.context.reason, /人工补充上下文/);
  assert.match(result.paused, /运行已暂停/);
  assert.doesNotMatch(result.recovery, /data-pass-node|data-approve/);
  assert.match(result.recovery, /重试当前节点/);
  assert.match(result.agentRecovery, /重试当前节点/);
  assert.match(result.agentRecovery, /去配置 CodeBuddy API Key/);
  assert.match(result.callout, /等待人工确认/);
  assert.match(result.retryPanel, /重试失败节点/);
  assert.equal(JSON.stringify(result.pausedNodes), JSON.stringify(['review']));
});

test('the LOOP update button is not offered once a node has made a route decision', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`
    (() => {
      state.data.workflows=[{id:'route-flow',name:'选路 LOOP',version:2,revision:6}];
      const run={id:'route-run',status:'waiting',workflowId:'route-flow',
        workflowSnapshot:{id:'route-flow',name:'选路 LOOP',version:2,revision:4,
          nodes:[{id:'router',type:'script'},{id:'fast',type:'script'},{id:'slow',type:'script'},{id:'gate',type:'approval'}],
          edges:[{id:'c-fast',source:'router',target:'fast',condition:{type:'route',values:['fast']}},
            {id:'c-slow',source:'router',target:'slow',condition:{type:'route',values:['slow']}},
            {id:'f-g',source:'fast',target:'gate'}]},
        nodes:{router:{status:'failed'},fast:{status:'pending'},slow:{status:'pending'},gate:{status:'pending'}}};
      const routed={...run,nodes:{router:{status:'succeeded',routeDecision:{values:['fast'],selectedEdges:{'id:c-fast':true,'id:c-slow':false},edgeKeyVersion:1}},
        fast:{status:'succeeded'},slow:{status:'skipped'},gate:{status:'waiting_approval'}}};
      return {beforeRouting:refreshRunSOPButtonHTML(run),afterRouting:refreshRunSOPButtonHTML(routed)};
    })()
  `);
  // A routing source that failed before deciding can still pick up the fixed LOOP.
  assert.match(result.beforeRouting, /data-refresh-run-sop="route-run"/);
  assert.match(result.beforeRouting, /v2 #6/);
  // After the decision the server refuses the swap, so the button would only fail.
  assert.equal(result.afterRouting, '');
});

test('the LOOP update button follows the server guard for gates waiting on a route', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`
    (() => {
      const edges=[{id:'c-small',source:'triage',target:'quick',condition:{type:'route',values:['small']}},
        {id:'c-large',source:'triage',target:'design',condition:{type:'route',values:['large']}}];
      const plain=[{id:'t-q',source:'triage',target:'quick'}];
      const run=(snapEdges,triage)=>({id:'gate-run',status:'waiting',workflowId:'gate-flow',
        workflowSnapshot:{id:'gate-flow',version:1,revision:2,nodes:[{id:'triage',type:'agent'},{id:'quick',type:'agent'},{id:'design',type:'agent'}],edges:snapEdges},
        nodes:{triage,quick:{status:'pending'},design:{status:'pending'}}});
      const human=route=>({status:'waiting_approval',activity:'等待人工确认',gateResult:{decision:'human',route}});
      const check=(snapEdges,latestEdges,triage)=>{state.data.workflows=[{id:'gate-flow',version:2,revision:4,edges:latestEdges}];return refreshRunSOPButtonHTML(run(snapEdges,triage))};
      return {
        pendingRoute:check(edges,edges,human(['large'])),
        pendingRouteNewBranches:check(plain,edges,human(['large'])),
        noRouteNewBranches:check(plain,edges,human()),
        noRouteSameGraph:check(edges,plain,human()),
        paused:check(edges,edges,{status:'waiting_approval',activity:'用户暂停',gateResult:{decision:'human',route:['large']}}),
        finishedGainsBranches:check(plain,edges,{status:'succeeded'}),
        finishedStaysPlain:check(plain,plain,{status:'succeeded'}),
      };
    })()
  `);
  // RefreshRunSOP refuses these, so the button would only end in an error toast.
  assert.equal(result.pendingRoute, '');
  assert.equal(result.pendingRouteNewBranches, '');
  assert.equal(result.noRouteNewBranches, '');
  assert.equal(result.finishedGainsBranches, '');
  assert.match(result.finishedStaysPlain, /data-refresh-run-sop="gate-run"/);
  // The escape hatch for a wrong conditional edge and operator pauses stay available.
  assert.match(result.noRouteSameGraph, /data-refresh-run-sop="gate-run"/);
  assert.match(result.paused, /data-refresh-run-sop="gate-run"/);
});

test('list summaries keep the LOOP update for paused routing nodes but not for route gates', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`
    (() => {
      const edges=[{id:'c-a',source:'classify',target:'a',condition:{type:'route',values:['a']}},
        {id:'c-b',source:'classify',target:'b',condition:{type:'route',values:['b']}}];
      state.data.workflows=[{id:'sum-flow',version:2,revision:1,edges,
        nodes:[{id:'classify',type:'script'},{id:'a',type:'agent'},{id:'b',type:'agent'},{id:'ok',type:'approval'}]}];
      // Shape of publicRun(run, summary=true): node activity cleared, slim snapshot.
      const summary=(pauseRequested,node,extra={})=>refreshRunSOPButtonHTML({id:'sum-run',status:'waiting',workflowId:'sum-flow',pauseRequested,
        workflowSnapshot:{id:'sum-flow',version:1,revision:3,edges,nodes:[{id:'classify',type:'script'},{id:'a',type:'agent'},{id:'b',type:'agent'},{id:'ok',type:'approval'}]},
        nodes:{classify:node,a:{status:'pending'},b:{status:'pending'},...extra}});
      return {
        pausedSummary:summary(true,{status:'waiting_approval',activity:''}),
        routeGateInPausedRun:summary(true,{status:'waiting_approval',activity:'',gateResult:{decision:'human',route:['a']}}),
        gateWithoutPause:summary(false,{status:'waiting_approval',activity:''}),
        approvalStepInPausedRun:summary(true,{status:'succeeded',routeDecision:null},{ok:{status:'waiting_approval',activity:''}}),
      };
    })()
  `);
  assert.equal(result.pausedSummary, '');
  assert.equal(result.routeGateInPausedRun, '');
  assert.equal(result.gateWithoutPause, '');
  // classify finished without routing, so the conditional edges still block the update.
  assert.equal(result.approvalStepInPausedRun, '');
});

test('the approvals page distinguishes a paused routing step from a human gate', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const edges = [{ id: 'c-a', source: 'classify', target: 'a', condition: { type: 'route', values: ['a'] } }];
  const nodes = [{ id: 'classify', name: '分类', type: 'script' }, { id: 'a', name: 'A', type: 'agent' }];
  const detail = {
    id: 'paused-run', projectId: 'project-1', status: 'waiting', pauseRequested: true, workflowId: 'route-flow',
    createdAt: '2026-12-01T10:00:00Z', updatedAt: '2026-12-01T10:05:00Z', artifactCount: 0,
    executionContext: { responsibleUserId: 7, projectId: 'project-1' },
    workflowSnapshot: { id: 'route-flow', name: '选路 LOOP', version: 1, revision: 1, nodes, edges },
    nodes: { classify: { status: 'waiting_approval', activity: '已由用户暂停，继续后脚本将从头执行' }, a: { status: 'pending' } },
  };
  const summary = { ...detail, workflowSnapshot: { id: 'route-flow', name: '选路 LOOP' },
    nodes: { classify: { status: 'waiting_approval', activity: '' }, a: { status: 'pending' } } };
  app.router.get('/api/runs', [summary]);
  app.router.get('/api/tasks', []);
  app.router.get('/api/issues', []);
  for (const [activity, canRefresh] of [
    ['已由用户暂停，继续后脚本将从头执行', true],
    ['对话轮次用尽，等待确认是否重试', false],
  ]) {
    const current = { ...detail, nodes: { ...detail.nodes, classify: { status: 'waiting_approval', activity } } };
    app.router.get('/api/runs/paused-run', current);
    for (const cached of [false, true]) {
      app.evaluate(`
        state.currentUser={id:7,loginName:'reviewer'};
        state.data.workflows=[{id:'route-flow',name:'选路 LOOP',version:1,revision:2,nodes:${JSON.stringify(nodes)},edges:${JSON.stringify(edges)}}];
        state.activeRun=${cached ? JSON.stringify(current) : 'null'};
        state.data.runs=${JSON.stringify([summary])};
      `);
      await app.evaluate(`renderApprovals(false)`);
      const card = app.document.querySelector('#approvalList .ap-card');
      assert.ok(card);
      assert.equal(!!card.querySelector('[data-refresh-run-sop="paused-run"]'), canRefresh, `${activity}, cached=${cached}`);
    }
  }
});

test('paused scripts can only be skipped from advanced recovery and still require a usable route', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const run = {
    id: 'paused-script', status: 'waiting', pauseRequested: true,
    workflowSnapshot: {
      nodes: [{id:'route', name:'Route', type:'script'}, {id:'next', name:'Next', type:'script'}],
      edges: [{source:'route', target:'next', condition:{type:'route', values:['next']}}],
    },
    nodes: {route:{status:'waiting_approval', activity:'用户暂停'}},
  };
  for (const [edges, canPass] of [[run.workflowSnapshot.edges, false], [[], true]]) {
    const paused = {...run, workflowSnapshot:{...run.workflowSnapshot, edges}};
    const panel = app.document.createElement('div');
    panel.innerHTML = app.evaluate(`pausedRunPanelHTML(${JSON.stringify(paused)})`);
    assert.ok(panel.querySelector('[data-resume-paused]'));
    assert.equal(panel.querySelector('[data-pass-node]'), null);
    panel.innerHTML = app.evaluate(`pausedRunPanelHTML(${JSON.stringify(paused)},{advanced:true})`);
    const advanced = panel.querySelector('.run-advanced-recovery');
    assert.equal(Boolean(advanced?.querySelector('[data-pass-node]')), canPass);
    if (advanced) assert.equal(advanced.open, false);
  }
});

test('technical waits are not approvable and show diagnostics with the correct recovery path', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const run = {
    id: 'run-technical', status:'waiting', workflowId:'flow-1',
    workflowSnapshot:{ id:'flow-1', nodes:[{id:'review',type:'agent',name:'评审节点'}] },
    nodes:{review:{nodeId:'review',status:'waiting_approval',error:'未收到 submit_gate_result，恢复 CLI session 后仍未提交'}},
  };
  app.evaluate(`state.data.runs=[${JSON.stringify(run)}];state.activeRun=state.data.runs[0]`);
  const output = app.document.createElement('div');
  output.innerHTML = app.evaluate(`humanDecisionPanelHTML('run-technical','review',state.activeRun.nodes.review,
    state.activeRun.workflowSnapshot.nodes[0],state.activeRun.workflowSnapshot.nodes,state.activeRun)`);
  assert.match(output.querySelector('.callout-content').textContent, /退出前没有提交可验证的节点结果/);
  assert.doesNotMatch(output.querySelector('.callout-content').textContent, /submit_gate_result/);
  assert.match(output.querySelector('details pre').textContent, /submit_gate_result/);
  assert.equal(output.querySelector('[data-approve]'), null);
  assert.ok(output.querySelector('[data-retry-node="run-technical"]'));
  assert.equal(app.evaluate('approvalSelectable(state.activeRun)'), false);
  await app.evaluate(`approveRun('run-technical','review')`);
  assert.equal(app.router.calls.some(c=>c.path==='/api/runs/run-technical/approve'), false);

  app.evaluate(`Object.assign(state.activeRun.nodes.review,{recoveryState:'retry_decision_required',error:'Worker stopped'});`);
  output.innerHTML = app.evaluate(`humanDecisionPanelHTML('run-technical','review',state.activeRun.nodes.review,
    state.activeRun.workflowSnapshot.nodes[0],state.activeRun.workflowSnapshot.nodes,state.activeRun)`);
  assert.ok(output.querySelector('[data-decline-retry]'));
  assert.equal(output.querySelector('[data-approve]'), null);
  await app.evaluate(`approveRun('run-technical','review')`);
  assert.equal(app.router.calls.some(c=>c.path==='/api/runs/run-technical/approve'), false);

  app.evaluate(`Object.assign(state.activeRun.nodes.review,{recoveryState:'none',error:'Please confirm even if the notes mention max turns'});`);
  assert.equal(app.evaluate('approvalSelectable(state.activeRun)'), true);

  app.evaluate(`state.activeRun.status='failed';state.activeRun.nodes.review={
    nodeId:'review',status:'failed',error:'repository example: origin differs from the frozen clone URL'}`);
  output.innerHTML = app.evaluate('failedResumePanelHTML(state.activeRun)');
  assert.match(output.querySelector('.callout-content').textContent,/原运行重试.*沿用发起时保存的仓库/);
  assert.ok(output.querySelector('[data-run-recovery-new].primary'));
  assert.ok(output.querySelector('[data-retry-node].ghost'));
  assert.match(output.querySelector('details pre').textContent,/origin differs from the frozen clone URL/);
});

test('approval list sends context and removes the approved run after refreshing', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const run = {
    id: 'approval-run', projectId: 'project-1', status: 'waiting', workflowId: 'flow-approval', createdAt: '2026-10-20T10:00:00Z',
    executionContext: { responsibleUserId: 7, projectId: 'project-1' },
    workflowSnapshot: {
      id: 'flow-approval', name: '交付 LOOP', version: 1, revision: 1,
      nodes: [{ id: 'review', name: '验收', type: 'approval', taskPrompt: '确认结果' }], edges: [],
    },
    nodes: { review: { status: 'waiting_approval' } },
  };
  app.router.get('/api/runs/approval-run', run);
  app.router.post('/api/runs/approval-run/approve', { ok: true });
  app.router.get('/api/runs', [{ ...run, status: 'running' }]);
  app.router.get('/api/tasks', []);
  app.router.get('/api/issues', []);
  app.router.post('/api/runs/approval-run/retry', { ...run, status: 'running' });
  app.router.post('/api/runs/approval-run/resume', { ...run, status: 'running' });
  app.router.post('/api/runs/approval-run/pause', { ok: true });
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.runs=${JSON.stringify([run])};
    state.data.tasks=[];state.data.issues=[];
  `);
  await app.evaluate(`renderApprovals(true)`);
  const card = app.document.querySelector('#approvalList .ap-card');
  assert.match(card.textContent, /交付 LOOP/);
  assert.match(card.textContent, /为什么需要人工确认/);
  card.querySelector('[data-human-context]').value = '验收通过，保留截图';
  card.querySelector('[data-approve]').click();
  await settle(6);
  const call = app.router.calls.find(c => c.path === '/api/runs/approval-run/approve');
  assert.equal(call.method, 'POST');
  assert.equal(call.body.context, '验收通过，保留截图');
  assert.equal(app.document.querySelector('#approvalList .ap-card'), null);
  assert.match(app.document.querySelector('#approvalList').textContent, /没有需要你拍板的需求/);

  app.evaluate(`
    state.data.runs=[${JSON.stringify(run)}];
    state.activeRun=state.data.runs[0];
    const root=document.createElement('div');root.className='human-decision';
    root.innerHTML='<textarea data-human-context>补充测试日志</textarea><button id="retry-source"></button>';
    document.body.append(root);
  `);
  await app.evaluate(`retryWaitingNode('approval-run','review',document.querySelector('#retry-source'))`);
  assert.equal(app.router.calls.find(c => c.path === '/api/runs/approval-run/retry').body.context, '补充测试日志');
  await app.evaluate(`resumePausedRun('approval-run',document.querySelector('#retry-source'))`);
  assert.equal(app.router.calls.find(c => c.path === '/api/runs/approval-run/resume').body.context, '补充测试日志');
  const patched = app.evaluate(`patchCachedRun('approval-run',{pauseRequested:true});state.activeRun.pauseRequested`);
  assert.equal(patched, true);
  app.evaluate(`window.__pauseRun=pauseRun('approval-run')`);
  await settle(2);
  app.document.querySelector('#confirmOkBtn').click();
  await app.evaluate(`window.__pauseRun`);
  assert.ok(app.router.calls.some(c => c.method === 'POST' && c.path === '/api/runs/approval-run/pause'));
});

test('skip reasons keep route labels verbatim while naming upstream nodes', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const texts = app.evaluate(`
    (() => {
      const wf={nodes:[{id:'classify',name:'Classify'},{id:'small',name:'Small branch'},{id:'large',name:'Large branch'},
        {id:'classification',name:'Another node'},{id:'size',name:'Size node'}]};
      const numeric={nodes:[{id:'0',name:'零点节点'},{id:'small',name:'Small branch'}]};
      const punctuation={nodes:[...numeric.nodes,{id:'build；check',name:'Build Check'}]};
      const nestedGraph={nodes:[{id:'a',name:'First'},{id:'b',name:'Second'},{id:'a 已跳过（b',name:'Unrelated'}],
        edges:[{source:'a',target:'join'},{source:'b',target:'a'}]};
      const joinedReason='a 已跳过；b 已跳过';
      const ambiguousRoute='a 路由 [small] 未选择此分支；b 路由 [large] 未选择此分支';
      const joinedGraph={nodes:[...nestedGraph.nodes,{id:'a 已跳过；b',name:'Combined'}],
        edges:[{source:'a',target:'join'},{source:'b',target:'join'},{source:'a 已跳过；b',target:'join'}]};
      const quotedArtifact='a 的产物 p 字段 /x 未匹配条件 "x 未匹配条件 true；b 路由 [y"；c 路由 [z] 未选择此分支';
      const quotedGraph={nodes:[...joinedGraph.nodes,{id:'c',name:'Third'}],
        edges:['a','b','c'].map(source=>({source,target:'join'}))};
      const join={id:'join',name:'Join'};
      return {
        route: skipReasonText({skipReason:'classify 路由 [small] 未选择此分支'},wf,{name:'Large branch'}),
        artifact: skipReasonText({skipReason:'classify 的产物 classification 字段 /size 未匹配条件 "small"'},wf,{name:'Large branch'}),
        plain: skipReasonText({skipReason:'classify 已跳过'},wf,{name:'Large branch'}),
        nested: skipReasonText({skipReason:'small 已跳过（classify 的产物 classification 字段 /size 未匹配条件 "small；large"）；large 已命中其他条件，未选择默认分支'},wf,{name:'Join'}),
        numeric: skipReasonText({skipReason:'0 路由 [small] 未选择此分支'},numeric,{name:'Small branch'}),
        graphNested: skipReasonText({skipReason:'a 已跳过（b 路由 [small] 未选择此分支）'},nestedGraph,join),
        ambiguousJoin: skipReasonText({skipReason:joinedReason},joinedGraph,join),
        ambiguousRoute: skipReasonText({skipReason:ambiguousRoute},joinedGraph,join),
        ambiguousQuotedArtifact: skipReasonText({skipReason:quotedArtifact},quotedGraph,join),
        overlappingMarkers: skipReasonText({skipReason:quotedArtifact.replace('x 未匹配条件 true','x 未匹配条件 未匹配条件 true')},quotedGraph,join),
        uniqueJoin: skipReasonText({skipReason:joinedReason},{...joinedGraph,edges:joinedGraph.edges.slice(0,2)},join),
        uniqueNested: skipReasonText({skipReason:'a 已跳过（b 路由 [small] 未选择此分支）'},
          {...nestedGraph,edges:[...nestedGraph.edges,{source:'a 已跳过（b',target:'join'}]},join),
        punctuationId: skipReasonText({skipReason:'build；check 已跳过'},punctuation,{name:'Join'}),
        punctuationPointer: skipReasonText({skipReason:'build；check 的产物 classification 字段 /field；0 已跳过 未匹配条件 true；0 已跳过'},punctuation,{name:'Join'}),
      };
    })()
  `);
  // The upstream node keeps its display name; the reported route label does not.
  assert.equal(texts.route, '上游Classify 路由 [small] 未选择此分支，因此跳过 Large branch');
  assert.equal(texts.artifact, '上游Classify 的产物 classification 字段 /size 未匹配条件 "small"，因此跳过 Large branch');
  assert.equal(texts.plain, '上游Classify 已跳过，因此跳过 Large branch');
  assert.equal(texts.nested, '上游Small branch 已跳过（Classify 的产物 classification 字段 /size 未匹配条件 "small；large"）；Large branch 已命中其他条件，未选择默认分支，因此跳过 Join');
  // A numeric node id must not corrupt the protected route label.
  assert.equal(texts.numeric, '上游零点节点 路由 [small] 未选择此分支，因此跳过 Small branch');
  assert.equal(texts.graphNested, '上游First 已跳过（Second 路由 [small] 未选择此分支），因此跳过 Join');
  assert.equal(texts.ambiguousJoin, 'a 已跳过；b 已跳过');
  assert.equal(texts.ambiguousRoute, 'a 路由 [small] 未选择此分支；b 路由 [large] 未选择此分支');
  assert.equal(texts.ambiguousQuotedArtifact, 'a 的产物 p 字段 /x 未匹配条件 "x 未匹配条件 true；b 路由 [y"；c 路由 [z] 未选择此分支');
  assert.equal(texts.overlappingMarkers, 'a 的产物 p 字段 /x 未匹配条件 "x 未匹配条件 未匹配条件 true；b 路由 [y"；c 路由 [z] 未选择此分支');
  assert.equal(texts.uniqueJoin, '上游First 已跳过；Second 已跳过，因此跳过 Join');
  assert.equal(texts.uniqueNested, texts.graphNested);
  assert.equal(texts.punctuationId, '上游Build Check 已跳过，因此跳过 Join');
  assert.equal(texts.punctuationPointer, '上游Build Check 的产物 classification 字段 /field；0 已跳过 未匹配条件 true；零点节点 已跳过，因此跳过 Join');
});

test('English refresh errors keep node identifiers and explain the blocked update', async (t) => {
  const app = await loadApp({ lang:'en' });
  t.after(app.close);
  const node = '代码审查';
  const run = { id:'localized-refresh', workflowId:'flow-1', workflowSnapshot:{ version:1, revision:1 } };
  app.router.get('/api/runs/localized-refresh', run);
  app.evaluate("state.data.workflows = [{id:'flow-1',version:2,revision:1}]");
  const reasons = [
    ['节点 ' + node + ' 已做出路由决策，不能刷新 SOP；请重新开始运行', 'Step ' + node + ' already made a routing decision. Start a new run to update the LOOP.'],
    ['节点 ' + node + ' 存在待处理的路由决策，不能刷新 SOP；请先审批原 SOP 或重新开始运行', 'Step ' + node + ' has a pending routing decision. Approve the original LOOP or start a new run.'],
    ['节点 ' + node + ' 正在等待人工确认，但新版 SOP 为它新增了条件分支；请先按原版 SOP 审批，或重新开始运行', 'Step ' + node + ' is waiting for approval and the new LOOP adds a conditional branch. Approve the original LOOP or start a new run.'],
    ['无法刷新 SOP：已完成的节点「' + node + '」在新版 SOP 中需要路由决策，请创建新 Run 或调整 SOP', 'Completed step ' + node + ' needs a routing decision in the new LOOP. Start a new run or edit the LOOP.'],
  ];
  let error;
  app.router.post('/api/runs/localized-refresh/refresh-sop', () => ({status:409,body:{error}}));
  for (const [serverMessage, expected] of reasons) {
    error = serverMessage;
    const pending = app.evaluate("refreshRunSOP('localized-refresh')");
    await settle();
    app.document.querySelector('#confirmOkBtn').click();
    await pending;
    await settle();
    const messages = [...app.document.querySelectorAll('.toast-item-msg')].map(el => el.textContent);
    assert.ok(messages.includes(expected), JSON.stringify(messages));
  }
});

test('designated approvers see terminal rejection and other members see a read-only gate', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.authRequired=true;
    state.data.projects=[{id:'team',ownerId:1,members:[{userId:2,role:'member',duties:['testing']}]}];
    state.projectFilter='team';
    state.currentUser={id:1};
    state.data.runs=[{id:'assigned',status:'waiting',executionContext:{projectId:'team',responsibleUserId:1},
      workflowSnapshot:{nodes:[{id:'gate',type:'approval',approval:{duties:['testing']}}]},
      nodes:{gate:{status:'waiting_approval',approval:{duties:['testing']}}}}];
  `);
  assert.equal(app.evaluate('approvalItems().length'), 0);
  assert.match(app.evaluate(`runReadOnlyHTML(state.data.runs[0],'gate')`), /指定审批人/);
  app.evaluate('state.currentUser={id:2}');
  assert.equal(app.evaluate('approvalItems().map(item=>item.id).join()'), 'assigned');
  const actions = app.evaluate(`
    (()=>{const run=state.data.runs[0], nodes=run.workflowSnapshot.nodes;
      return waitingActionButtons(run.id,'gate',run.nodes.gate,nodes[0],nodes,run);
    })()
  `);
  assert.match(actions, /确认通过，完成流程/);
  assert.match(actions, /data-end-run/);
});
