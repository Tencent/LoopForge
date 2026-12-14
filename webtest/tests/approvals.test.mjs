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
  // The server composes reason + context, so the payload keeps them apart.
  assert.equal(result.context.reason, '人工确认');
  assert.equal(result.context.context, '请保留日志');
  assert.match(result.paused, /运行已暂停/);
  assert.doesNotMatch(result.recovery, /data-pass-node|data-approve/);
  assert.match(result.recovery, /重试当前节点/);
  assert.match(result.agentRecovery, /重试当前节点/);
  assert.match(result.agentRecovery, /去配置 CodeBuddy API Key/);
  assert.match(result.callout, /等待人工确认/);
  assert.match(result.retryPanel, /重试失败节点/);
  assert.equal(JSON.stringify(result.pausedNodes), JSON.stringify(['review']));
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

test('a run paused while a human gate waits keeps the gate decision, not a dead resume button', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`
    (() => {
      const gate={id:'accept',name:'人工验收',type:'approval',rejectTo:'implement',taskPrompt:'检查结果'};
      const wf={id:'flow-gate',name:'交付 LOOP',version:1,revision:1,nodes:[
        {id:'implement',name:'开发实现',type:'agent'},{...gate},{id:'deliver',name:'交付',type:'agent'}],
        edges:[{source:'implement',target:'accept'},{source:'accept',target:'deliver'}]};
      const base={id:'paused-gate-run',status:'waiting',workflowId:'flow-gate',workflowSnapshot:wf,
        executionContext:{responsibleUserId:7,projectId:'project-1'},
        nodes:{implement:{status:'succeeded'},accept:{status:'waiting_approval',gateResult:{decision:'human',summary:'需要确认'}}}};
      state.currentUser={id:7,loginName:'reviewer'};
      state.data.projects=[{id:'project-1',key:'PRJ',name:'项目'}];
      state.data.tasks=[{id:'task-1',runId:'paused-gate-run',issueId:'issue-1'}];
      state.data.issues=[{id:'issue-1',projectId:'project-1',number:3,title:'暂停在门禁的需求'}];
      const pausedAtGate={...base,pauseRequested:true};
      const userPaused={...base,pauseRequested:true,nodes:{...base.nodes,accept:{status:'waiting_approval',activity:'已由用户暂停，等待补充信息'}}};
      const idlePause={...base,pauseRequested:true,nodes:{implement:{status:'succeeded'},accept:{status:'succeeded'},deliver:{status:'succeeded'}}};
      state.data.runs=[pausedAtGate];state.data.workflows=[wf];
      return {
        gateApplies:pausedPanelApplies(pausedAtGate),
        gateNodes:pausedWorkflowNodes(pausedAtGate).map(n=>n.id),
        gateCard:approvalCardHTML(pausedAtGate),
        userApplies:pausedPanelApplies(userPaused),
        userCard:approvalCardHTML(userPaused),
        idleApplies:pausedPanelApplies(idlePause),
        idlePanel:pausedRunPanelHTML(idlePause),
      };
    })()
  `);
  // Paused while an ordinary human gate waits: not a pause checkpoint. The card
  // keeps the gate's approve / rework buttons, and the paused panel's 直接继续
  // (which the server rejects with "paused node not found") must not render.
  assert.equal(result.gateApplies, false);
  assert.equal(result.gateNodes.length, 0);
  assert.equal(result.gateCard.includes('data-resume-paused'), false);
  assert.match(result.gateCard, /data-approve="paused-gate-run" data-node="accept"/);
  assert.match(result.gateCard, /退回上游「开发实现」/);
  assert.match(result.gateCard, /已暂停/);
  // A node the user paused mid-execution and a settled graph stay resumable.
  assert.equal(result.userApplies, true);
  assert.match(result.userCard, /data-resume-paused/);
  assert.equal(result.idleApplies, true);
  assert.match(result.idlePanel, /data-resume-paused/);

  app.evaluate(`state.selectedRunNode='accept';state.activeRun=state.data.runs[0];renderRunDetail(state.activeRun)`);
  const host=app.document.querySelector('#runDetail');
  const input=host.querySelector('.approval-callout [data-human-context]');
  assert.ok(input);
  input.value='请复核金额';
  input.focus();
  app.evaluate(`patchRunLive(state.activeRun)`);
  assert.equal(host.querySelector('.approval-callout [data-human-context]'),input,'an ordinary update keeps the gate input mounted');
  assert.equal(input.value,'请复核金额');
  assert.equal(app.document.activeElement,input);
});

for (const action of ['approve', 'reject']) {
  test('paused run detail sends the displayed gate attempt on ' + action, async (t) => {
    const app = await loadApp();
    t.after(app.close);
    const run = {
      id: 'refund-detail', status: 'waiting', pauseRequested: true, workflowId: 'refund',
      workflowSnapshot: {
        id: 'refund', name: '退款',
        nodes: [{id:'draft', name:'核对', type:'approval'}, {id:'check', name:'验收', type:'approval', rejectTo:'draft'}],
        edges: [{source:'draft', target:'check'}],
      },
      nodes: {
        draft: {nodeId:'draft', status:'succeeded'},
        check: {nodeId:'check', status:'waiting_approval', attempt:3, reworkCount:2},
      },
    };
    const path = '/api/runs/refund-detail/' + action;
    app.router.post(path, {error:'节点已经变化'}, 409);
    app.evaluate('state.currentUser={id:7};state.data.runs=[' + JSON.stringify(run) + '];state.selectedRunNode="check";state.activeRun=state.data.runs[0];renderRunDetail(state.activeRun)');
    const card = app.document.querySelector('#runDetail .approval-callout');
    card.querySelector('[data-human-context]').value = '复核金额';
    const button = card.querySelector('[data-' + action + ']');
    if (action === 'approve') app.evaluate('state.activeRun.nodes.check.attempt=4');
    const decision = button.onclick();
    if (action === 'reject') {
      await settle(2);
      app.evaluate('state.activeRun.nodes.check.attempt=4');
      app.document.querySelector('#confirmOkBtn').click();
    }
    await decision;
    const sent = app.router.calls.find(call => call.method === 'POST' && call.path === path);
    assert.ok(sent);
    assert.equal(sent.body.context, '复核金额');
    assert.deepEqual(sent.body.expected, {status:'waiting_approval', attempt:3, reworkCount:2});
  });
}

test('paused approval cards load the frozen gate definition before offering a return target', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const summary = {id:'paused-refund',status:'waiting',pauseRequested:true,workflowId:'refund',
    nodes:{check:{nodeId:'check',status:'waiting_approval'}},workflowSnapshot:{id:'refund'}};
  const full = {...summary,workflowSnapshot:{id:'refund',nodes:[
    {id:'draft',name:'核对金额',type:'approval'}, {id:'check',name:'验收',type:'approval',rejectTo:'draft'}
  ]}};
  app.router.get('/api/runs',[summary]);
  app.router.get('/api/tasks',[]);
  app.router.get('/api/issues',[]);
  app.router.get('/api/runs/paused-refund',full);
  app.evaluate(`state.currentUser={id:7};state.projectFilter='';state.data.runs=[${JSON.stringify(summary)}];state.data.issues=[];state.data.tasks=[]`);
  await app.evaluate('renderApprovals(true)');
  const card = app.document.querySelector('#approvalList .ap-card');
  assert.ok(card.querySelector('[data-approve="paused-refund"]'));
  assert.equal(card.querySelector('[data-reject="paused-refund"]').dataset.target,'draft');
  assert.ok(app.router.calls.some(c=>c.path==='/api/runs/paused-refund'));
  const edit=card.querySelector('[data-human-context]');
  edit.focus();edit.value='请复核金额';edit.setSelectionRange(1,3);
  await app.evaluate('renderApprovals(true)');
  const current=app.document.querySelector('#approvalList [data-human-context]');
  assert.equal(current.value,'请复核金额');assert.equal(app.document.activeElement,current);
  assert.deepEqual([current.selectionStart,current.selectionEnd],[1,3]);
  app.evaluate("state.data.runs[0].nodes.check.attempt=2");
  await app.evaluate('renderApprovals(true)');
  assert.equal(app.document.querySelector('#approvalList [data-human-context]').value,'');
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
  const draft = card.querySelector('[data-human-context]');
  draft.value = '验收通过，保留截图';
  draft.focus();
  draft.setSelectionRange(2, 4, 'forward');

  await app.evaluate('renderApprovals(true)');
  const refreshed = app.document.querySelector('#approvalList .ap-card');
  const refreshedDraft = refreshed.querySelector('[data-human-context]');
  assert.equal(refreshedDraft.value, '验收通过，保留截图');
  assert.equal(app.document.activeElement, refreshedDraft);
  assert.equal(refreshedDraft.selectionStart, 2);
  assert.equal(refreshedDraft.selectionEnd, 4);
  refreshed.querySelector('[data-approve]').click();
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

test('a refreshed paused approval card uses the current target and attempt even with no artifacts', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const makeRun = (attempt, target) => ({
    id: 'refund-gate', projectId: 'project-1', executionContext: { projectId: 'project-1', responsibleUserId: 7 }, workflowId: 'refund', status: 'waiting', pauseRequested: true,
    revision: attempt, updatedAt: `2026-12-02T00:00:0${attempt}Z`, artifactCount: 0, artifacts: [],
    workflowSnapshot: { id: 'refund', name: '退款复核', nodes: [
      { id: target, name: target, type: 'script' }, { id: 'gate', name: '复核', type: 'approval', rejectTo: target },
    ], edges: [{ source: target, target: 'gate' }] },
    nodes: { [target]: { status: 'succeeded' }, gate: { status: 'waiting_approval', attempt, reworkCount: attempt - 1 } },
  });
  const old = makeRun(1, 'original-check');
  const current = makeRun(2, 'amount-check');
  const summary = { ...current, workflowSnapshot: { id: 'refund' } };
  app.evaluate(`state.currentUser={id:7,loginName:"reviewer"};state.activeRun=${JSON.stringify(old)};state.data.runs=[${JSON.stringify(summary)}];state.data.issues=[];state.data.tasks=[];`);
  app.router.get('/api/runs/refund-gate', current);
  app.router.post('/api/runs/refund-gate/approve', { ok: true });
  app.router.get('/api/runs', []);
  app.router.get('/api/tasks', []);
  app.router.get('/api/issues', []);
  await app.evaluate('renderApprovals(true)');
  const target = app.document.querySelector('#approvalList [data-reject]')?.dataset.target;
  const approve = app.document.querySelector('#approvalList [data-approve]');
  assert.ok(approve,app.document.querySelector('#approvalList')?.textContent);
  await approve.onclick();
  const request = app.router.calls.find((c) => c.method === 'POST' && c.path === '/api/runs/refund-gate/approve');
  assert.deepEqual({ target, expected: request?.body?.expected }, {
    target: 'amount-check', expected: { status: 'waiting_approval', attempt: 2, reworkCount: 1 },
  });
});

test('a pause parked on a retry-decision gate resumes instead of dead-ending', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`
    (() => {
      const wf={id:'flow-retry',name:'交付 LOOP',version:1,revision:1,nodes:[
        {id:'implement',name:'开发实现',type:'agent'},{id:'accept',name:'人工验收',type:'approval',rejectTo:'implement'},{id:'deliver',name:'交付',type:'agent'}],
        edges:[{source:'implement',target:'accept'},{source:'accept',target:'deliver'}]};
      const base={id:'paused-retry-gate',status:'waiting',workflowId:'flow-retry',workflowSnapshot:wf,
        executionContext:{responsibleUserId:7,projectId:'project-1'},
        nodes:{implement:{status:'succeeded'},accept:{status:'waiting_approval',attempt:2,reworkCount:1,recoveryState:'retry_decision_required',error:'已达最大对话轮次，等待人工确认是否重试'}}};
      state.currentUser={id:7,loginName:'reviewer'};
      state.data.projects=[{id:'project-1',key:'PRJ',name:'项目'}];
      state.data.tasks=[{id:'task-1',runId:'paused-retry-gate',issueId:'issue-1'}];
      state.data.issues=[{id:'issue-1',projectId:'project-1',number:4,title:'暂停在重试决策的需求'}];
      const paused={...base,pauseRequested:true};
      state.data.runs=[paused];state.data.workflows=[wf];
      return {
        applies:pausedPanelApplies(paused),
        card:approvalCardHTML(paused),
        buttons:humanDecisionPanelHTML('paused-retry-gate','accept',paused.nodes.accept,wf.nodes.find(n=>n.id==='accept'),wf.nodes,paused),
      };
    })()
  `);
  // The run is paused with its waiting node parked on a retry-decision gate:
  // that gate cannot be decided while paused (runAcceptsApproval stays false),
  // so the paused panel must take over and offer 直接继续. The server parks
  // the run back at the gate and the retry / no-retry buttons return.
  assert.equal(result.applies, true);
  assert.match(result.card, /data-resume-paused="paused-retry-gate"/);
  assert.equal(result.card.includes('data-retry-node'), false, 'the gate panel must not offer retry buttons while paused');
  const bareActions=result.buttons.match(/data-(retry-node|decline-retry|approve|reject|resume-paused|resume-run)/g)||[];
  assert.deepEqual(bareActions, [], 'the gate panel alone would render without any action button');
});
