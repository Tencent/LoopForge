import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('issue model derives lanes, health, stages, outcomes, and action markup', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = structuredClone(app.evaluate(`(() => {
    state.data.workflows=[
      {id:'wf-product',name:'产品交付',sopLane:'product',nodes:[{id:'p1',name:'定义'}],edges:[]},
      {id:'wf-back',name:'后端交付',tags:['backend'],nodes:[{id:'b1',name:'实现'}],edges:[]},
      {id:'wf-fix',name:'缺陷修复',nodes:[{id:'f1',name:'修复'}],edges:[]}
    ];
    state.data.projects=[{id:'p1',name:'项目',workflowId:'wf-back',
      sopBindings:[{workflowId:'wf-product',order:2},{workflowId:'wf-back',order:1}]}];
    const base={id:'i1',projectId:'p1',kind:'requirement',source:'local',status:'backlog',
      title:'需求',workflowId:'wf-product',assigneeUserId:1,
      sopBindings:[{id:'s1',workflowId:'wf-product',order:1,assigneeUserId:1},
                   {id:'s2',workflowId:'wf-back',order:2,assigneeUserId:2}]};
    state.data.issues=[base];
    state.data.tasks=[];
    state.data.runs=[];
    const laneNames=clientIssueLanes(base).map(x=>[x.lane,x.status,x.label]);
    const inferred=['产品','generic-frontend delivery','设计交付','requirement-development','issue-fix','misc']
      .map((name,i)=>inferSOPLane({id:'x'+i,name}));
    const playbooks=normalizePlaybookList([
      {id:'one',name:'套餐一',default:true,bindings:[{workflowId:'wf-product'}]},
      {id:'one',name:'重复',default:true,bindings:[]},
      {id:'two',name:'套餐二',default:true,bindings:[{workflowId:'wf-back',assigneeUserId:'2'}]}
    ]);
    const running={id:'r1',workflowId:'wf-product',status:'running',createdAt:'2026-01-01',
      executionContext:{issueId:'i1'},workflowSnapshot:state.data.workflows[0],
      nodes:{p1:{status:'running',attempt:1}}};
    state.data.runs=[running];
    const activeStage=issueCurrentStage(base);
    const activeActor=issueActor(base);
    const activeOutcome=issueOutcome(base);
    const failed={...running,id:'r2',status:'failed',createdAt:'2026-02-01',
      nodes:{p1:{status:'failed',error:'tests failed'}}};
    state.data.runs=[failed];
    const failedStage=issueCurrentStage(base);
    const failedOutcome=issueOutcome(base);
    const waiting={...running,id:'r3',status:'waiting',createdAt:'2026-03-01',
      nodes:{p1:{status:'waiting_approval'}}};
    state.data.runs=[waiting];
    const waitingStage=issueCurrentStage(base);
    state.data.runs=[{...waiting,status:'cancelled'}];
    const cancelledStage=issueCurrentStage(base);
    const cancelledActor=issueActor(base);
    state.data.runs=[waiting];
    const mrIssue={...base,deliveryState:'merged',deliveryMrState:'merged',
      deliveryMrs:[{url:'https://git.example.com/team/repo/-/merge_requests/17',state:'merged',repository:'repo'}]};
    const closed={...base,status:'closed',closeSource:'manual'};
    return {
      normalized:['产品','front','后端','uiux','bugfix','strange'].map(normalizeSOPLane),
      inferred,laneNames,playbooks,
      bindingOrder:projectSOPBindings(state.data.projects[0]).map(x=>x.workflowId),
      names:playbookNames(state.data.projects[0]),
      quick:issueSOPQuickAdds(base,new Set(['wf-product'])).map(x=>x.workflowId),
      activeStage,activeActor,activeOutcome,failedStage,failedOutcome,waitingStage,cancelledStage,cancelledActor,
      mrList:deliveryMRList(mrIssue),mrLabel:deliveryLockedLabel(mrIssue),
      mrButtons:deliveryMRButtons(mrIssue),block:deliveryBlockReason(mrIssue),
      closedOutcome:issueOutcome(closed),reopen:reopenDeliveredButton(closed),
      triggerClosed:triggerSOPButton(closed),retrigger:canRetriggerIssue(mrIssue,failed),
      retriggerHTML:retriggerButton(mrIssue,failed),
      chips:[laneStatusLabel('attention'),sopLaneLabel('repair'),issueOwnerSummary(base)]
    };
  })()`));
  assert.deepEqual(result.normalized, ['product','frontend','backend','design','repair','other']);
  assert.deepEqual(result.inferred, ['other','frontend','design','backend','repair','other']);
  assert.deepEqual(result.bindingOrder, ['wf-back','wf-product']);
  assert.equal(result.playbooks.length, 2);
  assert.equal(result.playbooks.filter(x => x.default).length, 1);
  assert.deepEqual(result.laneNames, [['product','not_started','产品交付'],['backend','not_started','后端交付']]);
  assert.deepEqual(result.quick, ['wf-back','wf-fix']);
  assert.equal(result.activeStage.label, '定义');
  assert.equal(result.activeActor.title, 'Agent 执行中');
  assert.equal(result.activeOutcome.key, 'active');
  assert.match(result.failedStage.label, /失败/);
  assert.equal(result.failedOutcome.title, '运行失败');
  assert.equal(result.waitingStage.key, 'waiting');
  assert.equal(result.cancelledStage.label, '已取消 · 定义');
  assert.notEqual(result.cancelledActor.kind, 'waiting');
  assert.equal(result.mrList[0].iid, 17);
  assert.equal(result.mrLabel, 'MR 已合入');
  assert.match(result.mrButtons, /merge_requests\/17/);
  assert.match(result.block, /MR 已合入/);
  assert.equal(result.closedOutcome.title, '需求已关闭');
  assert.match(result.reopen, /重新打开/);
  assert.match(result.triggerClosed, /关闭/);
  assert.equal(result.retrigger, true);
  assert.match(result.retriggerHTML, /重新触发/);
  assert.deepEqual(result.chips, ['需要介入','修复','未指定 · +1']);
  const edge = structuredClone(app.evaluate(`(() => {
    const base={id:'edge',projectId:'p1',title:'Edge',source:'local',kind:'requirement',
      status:'backlog',workflowId:'wf-product',clarification:{status:'ready'}};
    state.data.issues=[base];state.data.tasks=[];state.data.runs=[];
    const stages=[];
    stages.push(issueCurrentStage({...base,status:'closed',closeSource:'manual'}).label);
    stages.push(issueCurrentStage({...base,status:'done'}).label);
    stages.push(issueCurrentStage(base).label);
    state.data.tasks=[{id:'t-edge',issueId:'edge',status:'queued'}];
    stages.push(issueCurrentStage(base).label);
    state.data.tasks=[];state.data.runs=[{id:'success',workflowId:'wf-product',status:'succeeded',
      executionContext:{issueId:'edge'},nodes:{p1:{status:'succeeded'}}}];
    stages.push(issueCurrentStage(base).label);
    state.data.runs=[{id:'cancel',workflowId:'wf-product',status:'cancelled',
      executionContext:{issueId:'edge'},nodes:{p1:{status:'cancelled'}}}];
    stages.push(issueCurrentStage(base).label);
    state.data.tasks=[];state.data.runs=[];
    const asked={...base,clarification:{status:'in_progress',questions:[{id:'q1',question:'Q?',options:['A','B']}]}};
    stages.push(issueCurrentStage(asked).label,issueCurrentStage(asked).key,issueRunHealth(asked));
    stages.push(issueCurrentStage({...base,clarification:{status:'in_progress',questions:[]}}).label);
    const askedTrigger=triggerSOPButton(asked);
    const actionKinds=[
      issueActionButtons({...base,status:'closed',closeSource:'manual'}),
      issueActionButtons({...base,clarification:{status:'analyzing'}}),
      issueActionButtons({...base,clarification:{status:'needs_user',gated:true}})
    ];
    const triggers=[
      triggerSOPButton({...base,clarification:{status:'ready',writeBackStatus:'pending'},source:'tapd',
        externalRef:{externalId:'T-1'}}),
      triggerSOPButton({...base,clarification:{status:'needs_user',gated:true}})
    ];
    return {stages,actionKinds,triggers,askedTrigger,externals:[
      issueExternalState({externalRef:{externalState:' 已关闭 '}}),
      issueExternallyDone({externalRef:{externalState:'已完成'}}),
      issueInPlanning({externalRef:{externalState:'planning'}})
    ]};
  })()`));
  assert.deepEqual(edge.stages, ['已关闭','已完成','澄清已完成','排队中','交付闭环','已取消 · 定义','待澄清','clarifying','not_started','等待执行']);
  assert.match(edge.askedTrigger, /data-dispatch-issue/);
  assert.match(edge.actionKinds.join(' '), /更多操作/);
  assert.match(edge.triggers[0], /确认结论/);
  assert.match(edge.triggers[1], /触发/);
  assert.deepEqual(edge.externals, ['已关闭',true,true]);
  app.evaluate(`
    state.data.issues=[{id:'menu-edge',projectId:'p1',title:'Menu issue',status:'backlog',
      priority:'medium',closureAllowed:true,deletionAllowed:true,workflowId:'wf-product'}];
    state.projectFilter='p1';renderIssues();
    const button=document.querySelector('[data-issue-menu]');
    showIssueActionMenu({preventDefault(){},stopPropagation(){},currentTarget:button},'menu-edge');
  `);
  assert.match(app.document.querySelector('#issueActionPopover').textContent, /编辑需求/);
  assert.match(app.document.querySelector('#issueActionPopover').textContent, /关闭需求/);
});

test('a tracker reopened into its own state offers the local reopen', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = structuredClone(app.evaluate(`(() => {
    const base={id:'t1',source:'tapd',status:'closed',closeSource:'external',externalRef:{externalId:'T-1'}};
    const reopened=['progressing','new','status_4'].map(s=>issueExternalReopened({...base,externalRef:{...base.externalRef,externalState:s}}));
    return {
      reopened,
      stillClosed: [issueExternalReopened({...base,externalRef:{...base.externalRef,externalState:'closed'}}), issueExternalReopened({...base,externalRef:{...base.externalRef,externalState:'已关闭'}})],
      manual: issueExternalReopened({...base,closeSource:'manual'}),
      noRef: issueExternalReopened({...base,externalRef:null}),
      hint: issueExecutionBlocked({...base,externalRef:{...base.externalRef,externalState:'progressing'}}),
      terminal: ['done','rejected'].map(externalState=>issueExecutionBlocked({...base,externalRef:{...base.externalRef,externalState}})),
      canReopen: issueCanReopen({...base,externalRef:{...base.externalRef,externalState:'progressing'}}),
    };
  })()`));
  assert.deepEqual(result.reopened, [true, true, true]);
  for(const hint of result.terminal){assert.match(hint,/平台/);assert.doesNotMatch(hint,/已重新打开/);}
  assert.deepEqual(result.stillClosed, [false, false]);
  assert.equal(result.manual, false);
  assert.equal(result.noRef, false);
  assert.match(result.hint, /重新打开/);
  assert.equal(result.canReopen, true);
});

test('read-only project members can open requirements and logs without mutation controls', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(() => {
    state.authRequired = true;
    state.currentUser = { id: 62, loginName: 'viewer' };
    state.data.projects = [{ id: 'handoff', ownerId: 81, members: [{ userId: 62, role: 'viewer' }] }];
    const issue = { id: 'refund', projectId: 'handoff', status: 'todo', deletionAllowed: true };
    const run = { id: 'refund-run', status: 'failed', nodes: {} };
    const row = issueActionButtons(issue);
    const detail = issueProgressActionsHTML(issue, run, { includeIssueActions: true });
    const writable = issueCanDelete(issue);
    state.data.projects[0].members[0].role = 'member';
    return { row, detail, writable, restored: issueCanDelete(issue) };
  })()`);
  assert.match(result.row, /data-open-issue="refund"/);
  assert.match(result.detail, /data-open-logs="refund-run"/);
  assert.doesNotMatch(result.row + result.detail, /data-(?:edit|delete|trigger|dispatch|retry|reopen)-issue/);
  assert.equal(result.writable, false);
  assert.equal(result.restored, true);
});

test('a discarded drawer load leaves no cached run or live stream for the issue', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
  app.evaluate(`if(!(state.data.issues||[]).some(i=>i.id==='seed-issue'))state.data.issues.push({...structuredClone(state.data.issues[0]),id:'seed-issue'})`);
  const issue = (id) => ({ ...app.evaluate(`structuredClone((state.data.issues||[]).find(i=>i.id==='seed-issue'))`), id, tasks: [] });
  app.router.get('/api/issues/slow-live', async () => {
    await sleep(150);
    return { issue: issue('slow-live'), comments: [] };
  });
  app.router.get('/api/issues/fast-live', { issue: issue('fast-live'), comments: [] });
  app.router.get('/api/issues/slow-live/requirement', async () => {
    await sleep(150);
    return {};
  });
  app.router.get('/api/issues/fast-live/requirement', {});
  // The slow issue still has a run in progress, answered after the newer issue was picked.
  let pickedFast = false;
  app.router.get('/api/runs/run-for-slow-live', async () => {
    for (let i = 0; i < 100 && !pickedFast; i++) await sleep(10);
    return { id: 'run-for-slow-live', executionContext: { issueId: 'slow-live' }, status: 'running', nodes: {} };
  });
  const result = structuredClone(await app.evaluate(`(async () => {
    state.data.tasks.push({id:'task-slow',issueId:'slow-live',runId:'run-for-slow-live',status:'running',createdAt:'2026-12-07T00:00:00Z'});
    state.data.runs=[]; state.drawerOpen=false; state.selectedIssue=null;
    const slow=openIssueDetail('slow-live');
    await openIssueDetail('fast-live');
    return {picked:state.selectedIssue};
  })()`));
  pickedFast = true;
  await settle(3);
  await sleep(400);
  await settle(3);
  const after = structuredClone(app.evaluate(`({
    runs: (state.data.runs||[]).map(r=>r.id),
    selected: state.selectedIssue,
    data: state.issueDetailData?.issue?.id||null,
    run: state.issueDetailData?.run?.id||null,
    body: document.querySelector('#issueDetailBody').textContent,
  })`));
  assert.equal(result.picked, 'fast-live');
  assert.deepEqual(after.runs.filter((id) => id === 'run-for-slow-live'), [], 'a discarded load must not cache its run');
  assert.equal(after.selected, 'fast-live');
  assert.equal(after.data, 'fast-live');
  assert.notEqual(after.run, 'run-for-slow-live');
  assert.doesNotMatch(after.body, /加载失败/);
});

test('a synced issue keeps its local status until the user reopens it', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = structuredClone(app.evaluate(`(() => {
    const issue = {id:'sync-local',title:'Local status',source:'github',status:'in_progress',closeSource:'external',
      externalRef:{externalState:'open'},projectId:state.projectFilter};
    const closed={...issue,externalRef:{externalState:'closed'}};
    return {
      reopen: reopenDeliveredButton(issue),
      before: reopenDeliveredButton(closed),
      stage: issueCurrentStage(issue).key,
      hint: issueExecutionBlocked(issue),
    };
  })()`));
  assert.equal(result.before, '');
  assert.match(result.reopen, /data-reopen-issue/);
  assert.equal(result.stage, 'closed');
  assert.match(result.hint, /在平台重新打开/);
});

test('imported tracker requirements offer planning only to project writers before dispatch', async t => {
  const app=await loadApp();
  t.after(app.close);
  const result=app.evaluate(`(() => {
    state.authRequired=true;
    state.currentUser={id:92,loginName:'member'};
    state.data.projects=[{id:'qa',ownerId:93,members:[{userId:92,role:'member'}]}];
    const issue={id:'jira-test',title:'移交',projectId:'qa',source:'jira',status:'backlog',sopMode:'none',automationState:'ignored'};
    const writer=['jira','gitlab','github'].map(source=>issueActionButtons({...issue,source}));
    state.data.projects[0].members[0].role='viewer';
    return {writer,viewer:issueActionButtons(issue)};
  })()`);
  for(const action of result.writer){
    assert.match(action,/data-plan-row="jira-test"/);
    assert.doesNotMatch(action,/data-trigger-issue/);
  }
  assert.doesNotMatch(result.viewer,/data-plan-row/);
});
