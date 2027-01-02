import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { loadApp, sampleBootstrap, WEB_ROOT } from '../lib/load-app.mjs';

test('a single-step template copied with null edges can be restored and edited', async t => {
  const shell = sampleBootstrap();
  const [workflow] = shell.workflows;
  workflow.nodes = workflow.nodes.slice(0, 1);
  workflow.edges = null;
  const app = await loadApp({ hash: '/agents', routes: [{ path: '/api/bootstrap', body: shell }] });
  t.after(app.close);
  assert.equal(app.evaluate('state.currentView'), 'agents');
  assert.equal(app.evaluate('state.workflow.edges.length'), 0);
  assert.equal(app.evaluate('state.workflowDirty'), false);
  app.evaluate("switchView('flow'); addNode('approval', { at: { x: 420, y: 100 } })");
  assert.equal(app.evaluate('connect(state.workflow.nodes[0].id, state.workflow.nodes[1].id)'), true);
  assert.equal(app.document.querySelectorAll('#edges [data-edge]').length, 1);
  assert.equal(app.evaluate('state.data.workflows[0].edges'), null);
});

test('designer configures routing conditions and join behavior', async (t) => {
  const app = await loadApp(); t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'route',projectId:'project-1',name:'Routing',status:'draft',sandboxProfileId:'local',nodes:[
    {id:'route',name:'Route',type:'script',script:'echo ok',position:{x:20,y:30}},
    {id:'small',name:'Small',type:'script',script:'echo small',position:{x:300,y:30}},
    {id:'large',name:'Large',type:'script',script:'echo large',position:{x:300,y:150}},
    {id:'join',name:'Join',type:'script',script:'echo join',position:{x:600,y:80}}
  ],edges:[{id:'small-edge',source:'route',target:'small',when:'success'},{id:'large-edge',source:'route',target:'large',when:'success'},{id:'sj',source:'small',target:'join',when:'success'},{id:'lj',source:'large',target:'join',when:'success'}]};state.selectedNode='route';renderCanvas();renderProperties()`);
  let type=app.document.querySelector('[data-route-edge="small-edge"] [data-route-field="type"]');
  type.value='route';type.dispatchEvent(new app.window.Event('change'));
  const labels=app.document.querySelector('[data-route-edge="small-edge"] [data-route-field="values"]');
  labels.value='small, medium';labels.dispatchEvent(new app.window.Event('change'));
  assert.deepEqual(Array.from(app.evaluate(`state.workflow.edges[0].condition.values`)),['small','medium']);
  assert.match(app.document.querySelector('#edges').textContent,/route: small/);
  app.evaluate(`state.selectedNode='join';renderProperties()`);
  const join=app.document.querySelector('#properties [data-p="joinRule"]');
  assert.match(app.document.querySelector('#properties').textContent,/汇合条件分支/);
  assert.equal(app.evaluate(`flowDiagnostics().some(x=>x.title==='Join'&&x.detail.includes('汇合条件分支'))`),true);
  join.value='none_failed_min_one_success';join.dispatchEvent(new app.window.Event('input'));
  assert.equal(app.evaluate(`state.workflow.nodes.find(n=>n.id==='join').joinRule`),'none_failed_min_one_success');
  assert.doesNotMatch(app.document.querySelector('#properties').textContent,/汇合条件分支/);
  app.evaluate(`state.selectedNode='route';renderProperties()`);
  const fallback=app.document.querySelector('#properties [data-p="defaultTarget"]');
  fallback.value='large';fallback.dispatchEvent(new app.window.Event('input'));
  assert.equal(app.evaluate(`state.workflow.nodes[0].defaultTarget`),'large');
  app.evaluate(`state.workflow.edges[0].condition={type:'artifact',artifact:'classification',pointer:'/size',equals:null};renderProperties()`);
  assert.equal(app.document.querySelector('[data-route-edge="small-edge"] [data-route-field="equals"]').value,'null');
});

async function loadDuplicateEdgeDesigner(t) {
  const app = await loadApp(); t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'duplicate-edges',projectId:'project-1',name:'Routing',status:'draft',nodes:[
    {id:'left',name:'Left',type:'script',position:{x:20,y:30}},
    {id:'right',name:'Right',type:'script',position:{x:20,y:200}},
    {id:'join',name:'Join',type:'script',position:{x:350,y:30}},
    {id:'other',name:'Other',type:'script',position:{x:350,y:200}}
  ],edges:[{id:'shared',source:'left',target:'join'},{id:'shared',source:'right',target:'join'},{id:'other',source:'right',target:'other'}]};
  state.selectedNode='right';renderCanvas();renderProperties()`);
  return app;
}

test('routing condition edits only the edge from the selected source when IDs match', async (t) => {
  const app = await loadDuplicateEdgeDesigner(t);
  const field = key => app.document.querySelector(`[data-route-edge="shared"] [data-route-field="${key}"]`);
  field('type').value = 'route';
  field('type').dispatchEvent(new app.window.Event('change'));
  assert.equal(app.evaluate(`state.workflow.edges[0].condition`), undefined);
  field('values').value = 'right';
  field('values').dispatchEvent(new app.window.Event('change'));
  assert.equal(app.evaluate(`state.workflow.edges[1].condition.values[0]`), 'right');
});

test('canvas opens the clicked source when edge IDs match across sources', async (t) => {
  const app = await loadDuplicateEdgeDesigner(t);
  const rightEdge = () => [...app.document.querySelectorAll('#edges [data-edge="shared"]')]
    .find(edge => edge.querySelector('title').textContent.startsWith('Right →'));
  rightEdge().querySelector('.fd-e-hit').dispatchEvent(new app.window.MouseEvent('click', {bubbles:true}));
  assert.equal(app.evaluate(`state.selectedNode`), 'right');
});

test('canvas deletion preserves an edge with the same ID from another source', async (t) => {
  const app = await loadDuplicateEdgeDesigner(t);
  const rightEdge = [...app.document.querySelectorAll('#edges [data-edge="shared"]')]
    .find(edge => edge.querySelector('title').textContent.startsWith('Right →'));
  rightEdge.querySelector('.fd-e-del').dispatchEvent(new app.window.MouseEvent('click', {bubbles:true}));
  assert.equal(app.evaluate(`state.workflow.edges.find(e=>e.id==='shared')?.source`), 'left');
  assert.equal(app.evaluate(`state.workflow.edges.some(e=>e.id==='shared'&&e.source==='right')`), false);
});

test('join diagnostics refresh immediately when clearing a default branch or changing the join rule', async (t) => {
  const app = await loadDuplicateEdgeDesigner(t);
  app.evaluate(`state.workflow.edges.find(e=>e.id==='other').condition={type:'route',values:['other']};
    state.workflow.nodes.find(n=>n.id==='right').defaultTarget='join';renderProperties();setFlowView('check')`);
  const warnings = () => app.document.querySelector('#flowCheckPanel').textContent;
  const edit = (key, value) => {
    const select = app.document.querySelector(`#properties [data-p="${key}"]`);
    select.value = value;
    select.dispatchEvent(new app.window.Event('input'));
  };
  assert.match(warnings(), /汇合条件分支/);
  edit('defaultTarget', '');
  assert.equal(app.document.querySelector('[data-route-edge="shared"] [data-route-field="type"]').disabled, false);
  assert.doesNotMatch(warnings(), /汇合条件分支/);
  edit('defaultTarget', 'join');
  assert.match(warnings(), /汇合条件分支/);
  app.evaluate(`state.selectedNode='join';renderProperties()`);
  edit('joinRule', 'none_failed_min_one_success');
  assert.doesNotMatch(warnings(), /汇合条件分支/);
  assert.doesNotMatch(app.document.querySelector('#properties').textContent, /汇合条件分支/);
  edit('joinRule', '');
  assert.match(warnings(), /汇合条件分支/);
});

test('linear agent drawer hides branch configuration', async (t) => {
  const app = await loadApp(); t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'drawer',projectId:'project-1',name:'Drawer',nodes:[
    {id:'agent',name:'Agent',type:'agent',agentId:'agent-1',position:{x:20,y:30}},
    {id:'next',name:'Next',type:'script',script:'echo ok',position:{x:300,y:30}}
  ],edges:[{id:'edge',source:'agent',target:'next',when:'success'}]};state.selectedNode='agent';renderProperties()`);
  const body=app.document.querySelector('#properties .fd-db');
  const failure=body.querySelector('[data-fail="reject"]');
  const routing=body.querySelector('[data-route-edge="edge"]');
  assert.ok(failure);
  assert.equal(routing, null);
  assert.equal(body.textContent.includes('分支与汇合'), false);
});

test('agent drawer hides the node artifact editor without dropping existing contracts', async (t) => {
  const app = await loadApp(); t.after(app.close);
  app.evaluate(`switchView('flow');
    state.currentUser={...state.currentUser,isGuest:false,isPlatformAdmin:true};
    state.workflow={id:'artifact-template',name:'通用缺陷修复 LOOP',generic:true,status:'draft',nodes:[
      {id:'review',name:'独立评审',type:'agent',agentId:'review-role',position:{x:20,y:30},
       artifactOutputs:[{name:'review',path:'review.md',mediaType:'text/markdown',required:true}]}
    ],edges:[]};
    state.genericTemplateAgents=[{id:'review-role',name:'独立评审',artifactOutputs:[{name:'role-report',path:'role/report.md',mediaType:'text/markdown',required:true}]}];
    state.genericTemplateAgentWorkflowId=state.workflow.id;
    state.selectedNode='review';renderProperties()`);
  const find = (selector) => app.document.querySelector(`#properties ${selector}`);
  const assertNoEditor = () => {
    assert.equal(find('#artifactContractRows, #addNodeArtifact, #addSOPHandoff'), null);
    assert.doesNotMatch(app.document.querySelector('#properties').textContent, /本节点补充\/覆盖产物契约|增加本节点补充产物/);
    assert.ok(find('#openBoundAgent'));
  };
  assertNoEditor();
  assert.match(find('.fd-stats').textContent, /2\s*产物/);
  assert.match(find('[data-fold="gates"]').textContent, /role\/report\.md/);
  const contract = JSON.stringify(app.evaluate('state.workflow.nodes[0].artifactOutputs'));
  const name = find('[data-p="name"]');
  name.value = '独立评审（更新）';
  name.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  app.router.put('/api/workflows', (call) => ({ status: 200, body: {...call.body, revision: 1} }));
  await app.evaluate('saveWorkflow()');
  const call = app.router.calls.find(c => c.path === '/api/workflows' && c.method === 'PUT');
  assert.equal(call.body.nodes[0].name, '独立评审（更新）');
  assert.equal(JSON.stringify(call.body.nodes[0].artifactOutputs), contract);
  assertNoEditor();

  app.evaluate(`state.workflow.nodes[0].artifactOutputs=[];renderProperties()`);
  assertNoEditor();
  assert.match(find('.fd-stats').textContent, /1\s*产物/);
  assert.match(find('[data-fold="gates"]').textContent, /role\/report\.md/);
});

test('agent nodes show the same executor on the canvas, drawer, and config check', async (t) => {
  const app = await loadApp(); t.after(app.close);
  const result = app.evaluate(`(()=>{
    switchView('flow');
    state.data.executors=[{id:'codebuddy',name:'CodeBuddy'},{id:'codex',name:'Codex'}];
    state.data.workflows=[{id:'generic-backend',generic:true,nodes:[{id:'design',type:'agent',agentId:'design-role'}]}];
    state.data.agents=[
      {id:'design-role-project-1',projectId:'project-1',name:'方案设计',executorId:'codebuddy'},
      {id:'follow',projectId:'project-1',name:'未指定执行器'},
      {id:'pinned-codebuddy',projectId:'project-1',name:'指定 CodeBuddy',executorId:'codebuddy'},
      {id:'pinned-codex',projectId:'project-1',name:'指定 Codex',executorId:'codex',model:'gpt-5.5'}
    ];
    state.workflow={id:'copy',projectId:'project-1',name:'Copy',status:'draft',tags:['generic-source:generic-backend'],nodes:[
      {id:'design',name:'方案设计',type:'agent',agentId:'design-role-project-1',position:{x:20,y:30}},
      {id:'follow',name:'跟随',type:'agent',agentId:'follow',position:{x:300,y:30}},
      {id:'codebuddy',name:'CodeBuddy',type:'agent',agentId:'pinned-codebuddy',position:{x:600,y:30}},
      {id:'codex',name:'Codex',type:'agent',agentId:'pinned-codex',position:{x:900,y:30}}
    ],edges:[]};
    const tag=id=>nodeMeta(state.workflow.nodes.find(n=>n.id===id)).tags[0];
    const drawer=id=>{state.selectedNode=id;renderProperties();return $('#properties .fd-stats b').textContent};
    return {
      tags:['design','follow','codebuddy','codex'].map(tag),
      drawers:['design','follow','codebuddy','codex'].map(drawer),
      missingModel:flowDiagnostics().filter(x=>x.detail.includes('角色未选模型')).map(x=>x.title)
    };
  })()`);
  assert.deepEqual(Array.from(result.tags, tag => tag.text), ['跟随责任人', '跟随责任人', 'CodeBuddy', 'gpt-5.5']);
  assert.equal(result.tags.some(tag => tag.warn), false);
  assert.deepEqual(Array.from(result.drawers), ['跟随责任人', '跟随责任人', 'CodeBuddy', 'gpt-5.5']);
  assert.deepEqual(Array.from(result.missingModel), []);
});

test('copied LOOP roles still packaged in the source template follow the responsible user', async (t) => {
  const app = await loadApp(); t.after(app.close);
  app.router.get('/api/workflows/generic-backend/agents', [{id:'design-role'},{id:'retired-role'}]);
  app.evaluate(`switchView('flow');
    state.data.executors=[{id:'codebuddy',name:'CodeBuddy'}];
    state.data.workflows=[{id:'generic-backend',generic:true,nodes:[{id:'design',type:'agent',agentId:'design-role'}]}];
    state.data.agents=[{id:'retired-role-project-1',projectId:'project-1',name:'已移出模板节点',executorId:'codebuddy'}];
    state.workflow={id:'copy',projectId:'project-1',name:'Copy',status:'draft',tags:['generic-source:generic-backend'],nodes:[
      {id:'retired',name:'已移出模板节点',type:'agent',agentId:'retired-role-project-1',position:{x:20,y:30}}
    ],edges:[]};
    state.selectedNode='retired';renderCanvas();renderProperties()`);
  const label = () => app.evaluate(`[nodeMeta(state.workflow.nodes[0]).tags[0].text,$('#properties .fd-stats b').textContent]`);
  assert.deepEqual(Array.from(label()), ['CodeBuddy', 'CodeBuddy']);
  await app.evaluate('refreshGenericWorkflowRoles()');
  assert.deepEqual(Array.from(label()), ['跟随责任人', '跟随责任人']);
  assert.match(app.document.querySelector('#nodes .flow-node[data-id="retired"]').textContent, /跟随责任人/);
});

test('routing picker disables unsupported node kinds and scopes', async (t) => {
  const app = await loadApp(); t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'route-guards',projectId:'project-1',name:'Guards',nodes:[
    {id:'repo-script',name:'Repo script',type:'script',executionScope:'repositories',position:{x:20,y:30}},
    {id:'nested',name:'Nested SOP',type:'sop',position:{x:300,y:30}},
    {id:'next',name:'Next',type:'script',position:{x:600,y:30}},
    {id:'other',name:'Other',type:'script',position:{x:600,y:160}}
  ],edges:[{id:'repo-edge',source:'repo-script',target:'next',when:'success'},{id:'repo-other',source:'repo-script',target:'other',when:'success'},{id:'sop-edge',source:'nested',target:'next',when:'success'},{id:'sop-other',source:'nested',target:'other',when:'success'}]};
    state.selectedNode='repo-script';renderProperties()`);
  assert.equal(app.document.querySelector('[data-route-edge="repo-edge"] [data-route-field="type"] option[value="route"]').disabled,true);
  app.evaluate(`state.selectedNode='nested';renderProperties()`);
  assert.equal(app.document.querySelector('[data-route-edge="sop-edge"] [data-route-field="type"] option[value="route"]').disabled,true);
});

test('routing picker keeps backend-supported agent routes enabled', async (t) => {
  const app = await loadApp(); t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'agent-route',projectId:'project-1',name:'Agent route',nodes:[
    {id:'router',name:'Router',type:'agent',executionScope:'repositories',position:{x:20,y:30}},
    {id:'next',name:'Next',type:'script',position:{x:300,y:30}},
    {id:'other',name:'Other',type:'script',position:{x:300,y:160}}
  ],edges:[{id:'next-edge',source:'router',target:'next',when:'success'},{id:'other-edge',source:'router',target:'other',when:'success'}]};
    state.selectedNode='router';renderProperties()`);
  assert.equal(app.document.querySelector('[data-route-edge="next-edge"] [data-route-field="type"] option[value="route"]').disabled,false);
});

test('flow editor manages preview contracts, nodes, connections, diagnostics, and properties', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(()=>{
    switchView('flow');
    state.workflow={id:'edit-flow',projectId:'project-1',name:'Editor',status:'draft',version:1,
      sandboxProfileId:'sandbox-1',nodes:[
        {id:'a',name:'Build',type:'script',script:'echo ok',position:{x:20,y:30}},
        {id:'b',name:'Approve',type:'approval',position:{x:320,y:30}}
      ],edges:[]};
    state.workflowDirty=false;renderAll();
    const contract=ensurePreviewContract();syncPreviewBuildGraph();
    const preview=state.workflow.nodes.find(n=>n.id===PREVIEW_BUILD_NODE_ID);
    const sinks=state.workflow.edges.filter(e=>e.target===PREVIEW_BUILD_NODE_ID).length;
    const cycle=flowConnectCheck(state.workflow.nodes[0],state.workflow.nodes[1],'success');
    connect('a','b');
    const back=flowConnectCheck(state.workflow.nodes[1],state.workflow.nodes[0],'success');
    setRejectTo('b','a');
    const duplicate=duplicateNode('a');
    const beforeRemove=state.workflow.nodes.length;
    removeNode(duplicate.id);
    state.selectedNode='a';renderCanvas();renderProperties();
    const scriptMeta=nodeMeta(state.workflow.nodes.find(n=>n.id==='a'));
    const diagnostics=flowDiagnostics();
    return {contract,preview,sinks,cycle,back,beforeRemove,afterRemove:state.workflow.nodes.length,
      reject:state.workflow.nodes.find(n=>n.id==='b').rejectTo,scriptMeta,diagnostics,
      properties:$('#properties').textContent,dirty:state.workflowDirty};
  })()`);
  assert.equal(result.contract.enabled, true);
  assert.equal(result.contract.kind, 'static');
  assert.equal(result.preview.agentId, 'af-preview-builder');
  assert.equal(result.preview.joinRule, 'none_failed_min_one_success');
  assert.equal(result.sinks, 2);
  assert.equal(result.cycle.ok, true);
  assert.equal(result.back.ok, false);
  assert.match(result.back.why, /循环/);
  assert.equal(result.afterRemove, result.beforeRemove - 1);
  assert.equal(result.reject, 'a');
  assert.match(result.scriptMeta.subtitle, /Shell/);
  assert.ok(result.diagnostics.some((d) => d.title === '运行沙箱'));
  assert.match(result.properties, /脚本内容|失败后/);
  assert.equal(result.dirty, true);
});

test('flow editor handles artifact/list editors and saves workflow changes', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'save-flow',projectId:'project-1',name:'Save me',
    status:'draft',version:1,revision:0,sandboxProfileId:'sandbox-1',nodes:[
      {id:'sub',name:'Sub LOOP',type:'sop',sopWorkflowId:'flow-1',position:{x:10,y:10},
       artifactOutputs:[{name:'report',path:'report.md',mediaType:'text/markdown',required:true}]}
    ],edges:[]};state.selectedNode='sub';state.workflowDirty=true;renderAll();renderProperties()`);
  const name = app.document.querySelector('#properties [data-ak="name"]');
  name.value = 'handoff';
  name.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  app.document.querySelector('#addSOPHandoff')?.click();
  assert.equal(app.evaluate(`state.workflow.nodes[0].artifactOutputs.length`), 2);
  assert.equal(app.evaluate(`state.workflow.nodes[0].artifactOutputs[0].name`), 'handoff');

  app.router.put('/api/workflows', (call) => ({ status: 200, body: { ...call.body, revision: 1 } }));
  await app.evaluate(`saveWorkflow()`);
  const call = app.router.calls.find((c) => c.path === '/api/workflows' && c.method === 'PUT');
  assert.equal(call.body.id, 'save-flow');
  assert.equal(call.body.nodes[0].artifactOutputs[0].name, 'handoff');
  assert.equal(app.evaluate(`state.workflowDirty`), false);
});

test('LOOP browser verification defaults off and saves the switch value', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow=clone(state.data.workflows[0]);markWorkflowClean();renderAll()`);
  const toggle = app.document.querySelector('#workflowBrowserVerification');
  assert.equal(toggle.checked, false);
  assert.equal(toggle.disabled, false);
  app.router.put('/api/workflows', (call) => ({ status: 200, body: { ...call.body, revision: 2 } }));

  toggle.click();
  assert.equal(app.evaluate('state.workflowDirty'), true);
  await app.evaluate('saveWorkflow()');
  assert.equal(toggle.checked, true);
  toggle.click();
  await app.evaluate('saveWorkflow()');
  assert.equal(toggle.checked, false);
  const values = app.router.calls
    .filter((call) => call.path === '/api/workflows' && call.method === 'PUT')
    .map((call) => call.body.browserVerification);
  assert.deepEqual(values, [true, false]);
});

test('the canvas toolbar labels automatic arrangement and clicking it lays out dependencies', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'arrange-flow',projectId:'project-1',name:'Arrange',status:'draft',
    nodes:[{id:'a',name:'Build',type:'script',position:{x:320,y:30}},
      {id:'b',name:'Approve',type:'approval',position:{x:20,y:30}}],
    edges:[{id:'edge',source:'a',target:'b',when:'success'}]};markWorkflowClean();renderAll()`);
  const button = app.document.querySelector('#canvasToolbar #canvasArrange');
  assert.equal(button.textContent, '自动整理');
  assert.equal(button.disabled, false);
  button.click();
  assert.equal(app.evaluate('state.workflow.nodes.map(n=>n.position.x).join(",")'), '80,400');
  assert.equal(app.evaluate('state.workflowDirty'), true);
  app.document.querySelector('#canvasUndo').click();
  assert.equal(app.evaluate('state.workflow.nodes.map(n=>n.position.x).join(",")'), '320,20');
});

test('flow preview properties persist the CLI, model and SPA fallback', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const catalog = {
    codebuddy: {models:[{id:'deepseek-v4.1-flash',name:'DeepSeek Flash'}]},
    codex: {configured:true,models:[{id:'preview-model',name:'Preview model'},{id:'preview-other',name:'Other model'}]},
    claude: {models:[]},
  };
  app.router.get('/api/executor-models', catalog);
  app.evaluate(`state.data.executors=[{id:'codebuddy',name:'CodeBuddy'},{id:'codex',name:'Codex'}];switchView('flow');addNode('preview',{at:{x:200,y:100}});renderProperties()`);
  await app.evaluate('loadExecutorModelCatalogs()');
  const executor = app.document.querySelector('#previewNodeExecutor');
  assert.deepEqual([...executor.options].map(option => option.value), ['', 'codex']);
  assert.equal(app.document.querySelector('#previewNodeExecutorStatus').hidden, true);
  assert.equal(executor.value, '');
  assert.equal(app.evaluate('state.workflow.preview.executorId'), '');
  assert.equal(app.document.querySelector('#previewNodeModel').disabled, true);
  executor.value = 'codex';
  executor.dispatchEvent(new app.window.Event('change'));
  const model = app.document.querySelector('#previewNodeModel');
  assert.equal(model.value, 'preview-model');
  assert.deepEqual([...model.options].map(option => option.value), ['preview-model', 'preview-other']);
  model.value = model.options[model.options.length - 1].value;
  model.dispatchEvent(new app.window.Event('change'));
  const spa = app.document.querySelector('#previewNodeSpa');
  spa.checked = false;
  spa.dispatchEvent(new app.window.Event('change'));
  assert.equal(app.evaluate(`state.workflow.preview.model`), model.value);
  assert.equal(app.evaluate(`state.workflow.preview.spaFallback`), false);
  assert.equal(app.evaluate(`state.workflow.preview.executorId`), 'codex');
  assert.equal(app.evaluate(`state.workflow.nodes.find(n=>isPreviewBuildNode(n.id)).executorId`), 'codex');
  assert.equal(model.value, 'preview-other');

  app.router.get('/api/executor-models', {...catalog, codex: {...catalog.codex, configured:false}});
  app.evaluate('renderProperties()');
  await app.evaluate('loadExecutorModelCatalogs()');
  const savedExecutor = app.document.querySelector('#previewNodeExecutor');
  const savedModel = app.document.querySelector('#previewNodeModel');
  assert.deepEqual([...savedExecutor.options].map(option => [option.value, option.disabled]), [['', false], ['codex', true]]);
  assert.equal(savedExecutor.value, 'codex');
  assert.equal(savedModel.value, 'preview-other');
  assert.equal(savedModel.disabled, true);
  const status = app.document.querySelector('#previewNodeExecutorStatus');
  assert.equal(status.hidden, false);
  assert.equal(status.textContent, '无可用执行器');

  savedExecutor.value = '';
  savedExecutor.dispatchEvent(new app.window.Event('change'));
  app.evaluate('renderProperties()');
  await app.evaluate('loadExecutorModelCatalogs()');
  const inherited = app.document.querySelector('#previewNodeExecutor');
  assert.equal(inherited.disabled, true);
  assert.equal(inherited.selectedOptions[0].text, '无可用执行器');
  assert.equal(app.evaluate('state.workflow.preview.executorId'), '');
});

test('LOOP wizard creates a workflow and publish/delete actions send expected requests', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`afConfirm=async()=>true;openSOPWizard()`);
  const form = app.document.querySelector('#sopCreateForm');
  form.elements.name.value = 'Release checks';
  form.elements.description.value = 'Verify release';
  form.elements.owner.value = 'QA';
  form.elements.tags.value = 'release, qa';
  app.evaluate(`state.sopTemplate='blank';setSOPWizardStep(2);setSOPWizardStep(3)`);
  app.router.put('/api/workflows', (call) => ({ status: 200, body: { ...call.body, revision: 1 } }));
  await app.evaluate(`createSOPFromWizard`).call(null, {
    preventDefault() {},
    currentTarget: form,
  });
  assert.equal(app.evaluate(`state.workflow.name`), 'Release checks');
  assert.deepEqual(app.evaluate(`state.workflow.tags`).join(','), 'release,qa');
  assert.doesNotMatch(app.document.querySelector('#workflowMeta').textContent, /v1/);

  const current = app.evaluate(`structuredClone(state.workflow)`);
  app.router.post(/^\/api\/workflows\/[^/]+\/publish$/, { ...current, status: 'published', version: 1, revision: 2, publishedRevision: 2 });
  await app.evaluate(`publishWorkflow()`);
  assert.equal(app.evaluate(`state.workflow.status`), 'published');
  assert.match(app.document.querySelector('#workflowMeta').textContent, /v1/);
  const id = app.evaluate(`state.workflow.id`);
  app.router.delete(`/api/workflows/${id}`, { ok: true });
  await app.evaluate(`deleteWorkflow(${JSON.stringify(id)})`);
  assert.equal(app.evaluate(`state.data.workflows.some(w=>w.id===${JSON.stringify(id)})`), false);
});

test('publishing blocks double clicks and stays disabled until new changes are saved', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.workflow={id:'publish-check',projectId:'project-1',name:'Check',status:'published',version:2,revision:4,publishedRevision:4,nodes:[],edges:[]};markWorkflowClean()`);
  assert.equal(app.document.querySelector('#publishWorkflow').disabled, true);
  await app.evaluate(`publishWorkflow()`);
  assert.equal(app.router.calls.filter(c=>c.path.endsWith('/publish')).length, 0);
  app.evaluate(`state.workflow.revision=5;state.workflowSaved=clone(state.workflow);renderFlowHeader()`);
  assert.equal(app.document.querySelector('#publishWorkflow').disabled, false);
  let finish;
  app.router.post('/api/workflows/publish-check/publish', () => new Promise(resolve=>{finish=resolve}));
  const first=app.evaluate(`publishWorkflow()`);
  await app.evaluate(`publishWorkflow()`);
  assert.equal(app.document.querySelector('#publishWorkflow').disabled, true);
  assert.equal(app.router.calls.filter(c=>c.path.endsWith('/publish')).length, 1);
  assert.equal(app.router.calls.filter(c=>c.path==='/api/workflows'&&c.method==='PUT').length, 0);
  finish({...app.evaluate(`structuredClone(state.workflow)`),version:3,revision:6,publishedRevision:6});
  await first;
  assert.equal(app.document.querySelector('#publishWorkflow').disabled, true);
  app.evaluate(`state.workflow.description='Changed';dirty()`);
  assert.equal(app.document.querySelector('#publishWorkflow').disabled, false);
});

test('switching workflows explicitly offers to discard edits or continue editing', async (t) => {
  const app=await loadApp();t.after(app.close);
  app.evaluate(`state.data.workflows.push({id:'another-flow',name:'Another',nodes:[],edges:[]});state.workflowDirty=true`);
  const pending=app.evaluate(`switchFlowWorkflow('another-flow')`);
  assert.equal(app.document.querySelector('#confirmOkBtn').textContent,'放弃修改并切换');
  assert.equal(app.document.querySelector('#confirmCancelBtn').textContent,'继续编辑');
  app.document.querySelector('#confirmCancelBtn').click();
  assert.equal(await pending,false);
});

test('switching a routed script to repository scope clears its conditions after confirmation', async (t) => {
  const app = await loadApp(); t.after(app.close);
  const build = () => app.evaluate(`switchView('flow');state.workflow={id:'scope-guard',projectId:'project-1',name:'Scope guard',nodes:[
    {id:'route',name:'Route',type:'script',executionScope:'run',position:{x:20,y:30}},
    {id:'small',name:'Small',type:'script',position:{x:300,y:30}},
    {id:'large',name:'Large',type:'script',position:{x:300,y:160}}
  ],edges:[{id:'small-edge',source:'route',target:'small',when:'success',condition:{type:'route',values:['small']}},{id:'large-edge',source:'route',target:'large',when:'success'}]};
  state.selectedNode='route';renderProperties()`);
  const switchScope = async (confirmed) => {
    app.evaluate(`afConfirm=async()=>${confirmed}`);
    const scope = app.document.querySelector('#properties [data-p="executionScope"]');
    scope.value = 'repositories';
    scope.dispatchEvent(new app.window.Event('input'));
    await new Promise(resolve => setTimeout(resolve, 50));
  };
  build();
  await switchScope(false);
  assert.equal(app.evaluate(`state.workflow.nodes[0].executionScope`), 'run');
  assert.equal(app.evaluate(`!!state.workflow.edges[0].condition`), true);
  await switchScope(true);
  assert.equal(app.evaluate(`state.workflow.nodes[0].executionScope`), 'repositories');
  assert.equal(app.evaluate(`state.workflow.edges[0].condition==null`), true);
  assert.equal(app.evaluate(`!!state.workflow.nodes[0].defaultTarget`), false);
  // Undo restores the condition the switch removed.
  assert.equal(app.evaluate(`flowHistory.undo()`), true);
  assert.equal(app.evaluate(`!!state.workflow.edges[0].condition`), true);
});

test('saving after dragging flowchart nodes forces auto-arrange and fits the canvas before PUT', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    Object.defineProperties($('#canvas'), {clientWidth:{value:960}, clientHeight:{value:540}});
    state.workflow={id:'drag-save',projectId:'project-1',name:'Drag save',status:'draft',version:1,revision:1,
      sandboxProfileId:'sandbox-1',nodes:[
        {id:'a',name:'Plan',type:'script',script:'echo a',position:{x:80,y:80}},
        {id:'b',name:'Build',type:'script',script:'echo b',position:{x:400,y:80}},
        {id:'c',name:'Test',type:'script',script:'echo c',position:{x:400,y:270}}
      ],edges:[
        {id:'e1',source:'a',target:'b',when:'success'},
        {id:'e2',source:'a',target:'c',when:'success'}
      ]};
    markWorkflowClean();renderAll();
  `);

  const nodeA = app.document.querySelector('#nodes .flow-node[data-id="a"]');
  nodeA.setPointerCapture = () => {};
  nodeA.dispatchEvent(new app.window.MouseEvent('pointerdown', { button: 0, clientX: 100, clientY: 100, bubbles: true }));
  nodeA.dispatchEvent(new app.window.MouseEvent('pointermove', { button: 0, clientX: 700, clientY: 460, bubbles: true }));
  nodeA.dispatchEvent(new app.window.MouseEvent('pointerup', { button: 0, clientX: 700, clientY: 460, bubbles: true }));
  assert.notEqual(app.evaluate('state.workflow.nodes[0].position.x'), 80);
  assert.equal(app.evaluate('state.workflowDirty'), true);

  // Move b out of alignment as well, then save via the header Save button.
  app.evaluate(`state.workflow.nodes[1].position={x:1200,y:900};renderCanvas()`);
  app.router.put('/api/workflows', (call) => ({ status: 200, body: { ...call.body, revision: 2 } }));
  app.document.querySelector('#saveWorkflow').click();
  await new Promise((resolve) => setTimeout(resolve, 30));

  const putCall = app.router.calls.find((c) => c.path === '/api/workflows' && c.method === 'PUT');
  assert.ok(putCall);
  assert.deepEqual(putCall.body.nodes.map((n) => n.position), [
    { x: 80, y: 80 },
    { x: 400, y: 80 },
    { x: 400, y: 270 },
  ]);
  assert.equal(app.evaluate('state.workflowDirty'), false);
  assert.equal(app.document.querySelector('#nodes .flow-node[data-id="a"]').style.left, '80px');
  assert.equal(app.document.querySelector('#nodes .flow-node[data-id="b"]').style.left, '400px');
  assert.ok(app.evaluate(`
    state.workflow.nodes.every(node=>{
      const {x,y,zoom}=flowViewport;
      const left=node.position.x*zoom+x,top=node.position.y*zoom+y;
      return left>=0&&left+244*zoom<=$('#canvas').clientWidth&&top>=0&&top+132*zoom<=$('#canvas').clientHeight;
    })
  `), 'auto-arranged nodes stay inside the visible canvas');
});

test('publishing forces auto-arrange and saves layout even on an unarranged clean draft', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={id:'publish-arrange',projectId:'project-1',name:'Publish arrange',status:'draft',version:1,revision:2,
      sandboxProfileId:'sandbox-1',nodes:[
        {id:'b',name:'Second',type:'approval',position:{x:60,y:260}},
        {id:'a',name:'First',type:'script',script:'echo ok',position:{x:580,y:40}}
      ],edges:[{id:'e1',source:'a',target:'b',when:'success'}]};
    markWorkflowClean();renderAll();
  `);
  assert.equal(app.evaluate('state.workflowDirty'), false);
  assert.equal(app.document.querySelector('#publishWorkflow').disabled, false);

  app.router.put('/api/workflows', (call) => ({ status: 200, body: { ...call.body, revision: 3 } }));
  app.router.post('/api/workflows/publish-arrange/publish', () => {
    const lastPut = app.router.calls.filter((c) => c.path === '/api/workflows' && c.method === 'PUT').at(-1);
    return { status: 200, body: { ...lastPut.body, status: 'published', version: 1, revision: 4, publishedRevision: 4 } };
  });

  app.document.querySelector('#publishWorkflow').click();
  await new Promise((resolve) => setTimeout(resolve, 40));

  const putCalls = app.router.calls.filter((c) => c.path === '/api/workflows' && c.method === 'PUT');
  const publishCalls = app.router.calls.filter((c) => c.path === '/api/workflows/publish-arrange/publish');
  assert.equal(putCalls.length, 1);
  assert.equal(publishCalls.length, 1);
  assert.deepEqual(putCalls[0].body.nodes.map((n) => [n.id, n.position]), [
    ['b', { x: 400, y: 80 }],
    ['a', { x: 80, y: 80 }],
  ]);
  assert.equal(app.evaluate('state.workflow.status'), 'published');
  assert.equal(app.evaluate('state.workflowDirty'), false);
});

test('failed save after auto-arrange preserves arranged canvas, keeps dirty state, and supports undo', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={id:'fail-arrange',projectId:'project-1',name:'Fail arrange',status:'draft',version:1,revision:1,
      sandboxProfileId:'sandbox-1',nodes:[
        {id:'a',name:'First',type:'script',script:'echo 1',position:{x:520,y:320}},
        {id:'b',name:'Second',type:'script',script:'echo 2',position:{x:10,y:40}}
      ],edges:[{id:'e1',source:'a',target:'b',when:'success'}]};
    markWorkflowClean();flowHistory.clear();renderAll();
  `);
  app.router.put('/api/workflows', () => ({ status: 500, body: { error: 'save failed' } }));
  await assert.rejects(() => app.evaluate('saveWorkflow()'));
  assert.deepEqual(JSON.parse(app.evaluate('JSON.stringify(state.workflow.nodes.map(n=>n.position))')), [
    { x: 80, y: 80 },
    { x: 400, y: 80 },
  ]);
  assert.equal(app.evaluate('state.workflowDirty'), true);
  assert.equal(app.evaluate('flowHistory.undo()'), true);
  assert.deepEqual(JSON.parse(app.evaluate('JSON.stringify(state.workflow.nodes.map(n=>n.position))')), [
    { x: 520, y: 320 },
    { x: 10, y: 40 },
  ]);
});

test('read-only workflows are not rearranged or mutated on save or publish attempts', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={id:'ro-flow',projectId:'other-project',shared:true,name:'Shared RO',status:'draft',version:1,revision:1,
      sandboxProfileId:'sandbox-1',nodes:[
        {id:'a',name:'First',type:'script',script:'echo 1',position:{x:520,y:320}},
        {id:'b',name:'Second',type:'script',script:'echo 2',position:{x:10,y:40}}
      ],edges:[{id:'e1',source:'a',target:'b',when:'success'}]};
    markWorkflowClean();renderAll();
  `);
  await assert.rejects(() => app.evaluate('saveWorkflow()'), /shared LOOP is read-only/);
  await app.evaluate('publishWorkflow()');
  assert.deepEqual(JSON.parse(app.evaluate('JSON.stringify(state.workflow.nodes.map(n=>n.position))')), [
    { x: 520, y: 320 },
    { x: 10, y: 40 },
  ]);
  assert.equal(app.router.calls.some((c) => c.path.includes('/api/workflows')), false);
});

test('saving from check view avoids clearing check panel and fits canvas on return', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.post('/api/runs/preflight', () => ({ workflowId: 'check-arrange', responsibleUser: 'Tester', repositories: [] }));
  app.evaluate(`
    switchView('flow');
    Object.defineProperties($('#canvas'), {clientWidth:{value:900}, clientHeight:{value:500}});
    state.workflow={id:'check-arrange',projectId:'project-1',name:'Check arrange',status:'draft',version:1,revision:1,
      sandboxProfileId:'sandbox-1',nodes:[
        {id:'a',name:'First',type:'script',script:'echo 1',position:{x:2000,y:1200}},
        {id:'b',name:'Second',type:'script',script:'echo 2',position:{x:100,y:40}}
      ],edges:[{id:'e1',source:'a',target:'b',when:'success'}]};
    state.workflowDirty=true;setFlowView('check');
  `);
  await new Promise((resolve) => setTimeout(resolve, 30));
  const checkHeading = app.document.querySelector('#flowCheckPanel .flow-check-heading');
  app.router.put('/api/workflows', (call) => ({ status: 200, body: { ...call.body, revision: 2 } }));
  await app.evaluate('saveWorkflow()');
  assert.equal(app.document.querySelector('#flowCheckPanel .flow-check-heading'), checkHeading);
  app.evaluate(`setFlowView('canvas')`);
  assert.ok(app.evaluate(`
    state.workflow.nodes.every(node=>{
      const {x,y,zoom}=flowViewport;
      const left=node.position.x*zoom+x,top=node.position.y*zoom+y;
      return left>=0&&left+244*zoom<=$('#canvas').clientWidth&&top>=0&&top+132*zoom<=$('#canvas').clientHeight;
    })
  `), 'returning to canvas fits the newly arranged nodes');
});

function parseTranslate(el) {
  const m = /translate\(\s*([-\d.]+)[,\s]+([-\d.]+)\s*\)/.exec(el.getAttribute('transform') || '');
  assert.ok(m, `missing translate() on ${el.outerHTML}`);
  return { x: Number(m[1]), y: Number(m[2]) };
}

function cubicAt([p0, p1, p2, p3], t) {
  const u = 1 - t;
  return {
    x: u*u*u*p0.x + 3*u*u*t*p1.x + 3*u*t*t*p2.x + t*t*t*p3.x,
    y: u*u*u*p0.y + 3*u*u*t*p1.y + 3*u*t*t*p2.y + t*t*t*p3.y,
  };
}

function minDistanceToPath(d, pt) {
  const tokens = d.match(/[MLC]|-?\d*\.?\d+(?:e[-+]?\d+)?/gi) || [];
  let i = 0;
  let cmd = '';
  let cur = { x: 0, y: 0 };
  let min = Infinity;
  const num = () => Number(tokens[i++]);
  while (i < tokens.length) {
    if (/^[MLC]$/i.test(tokens[i])) cmd = tokens[i++];
    if (cmd === 'M') {
      cur = { x: num(), y: num() };
      cmd = 'L';
    } else if (cmd === 'L') {
      const next = { x: num(), y: num() };
      const vx = next.x - cur.x, vy = next.y - cur.y;
      const lenSq = vx*vx + vy*vy || 1;
      const t = Math.max(0, Math.min(1, ((pt.x - cur.x)*vx + (pt.y - cur.y)*vy) / lenSq));
      min = Math.min(min, Math.hypot(pt.x - (cur.x + t*vx), pt.y - (cur.y + t*vy)));
      cur = next;
    } else if (cmd === 'C') {
      const p1 = { x: num(), y: num() }, p2 = { x: num(), y: num() }, p3 = { x: num(), y: num() };
      const seg = [cur, p1, p2, p3];
      for (let s = 0; s <= 400; s++) {
        const q = cubicAt(seg, s / 400);
        min = Math.min(min, Math.hypot(pt.x - q.x, pt.y - q.y));
      }
      cur = p3;
    }
  }
  return min;
}

function pathMidpoint(d) {
  const m = /^M\s+([-\d.]+)\s+([-\d.]+)\s+C\s+([-\d.]+)\s+([-\d.]+),\s*([-\d.]+)\s+([-\d.]+),\s*([-\d.]+)\s+([-\d.]+)$/.exec(d.trim());
  assert.ok(m, `unexpected cubic path: ${d}`);
  return cubicAt([
    { x: Number(m[1]), y: Number(m[2]) },
    { x: Number(m[3]), y: Number(m[4]) },
    { x: Number(m[5]), y: Number(m[6]) },
    { x: Number(m[7]), y: Number(m[8]) },
  ], 0.5);
}

test('edge delete button sits on the rendered curve for horizontal, steep vertical, loopback, and labeled edges', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={id:'edge-geom',projectId:'project-1',name:'Edge geometry',status:'draft',nodes:[
      {id:'h1',name:'H1',type:'script',position:{x:0,y:100}},
      {id:'h2',name:'H2',type:'script',position:{x:400,y:100}},
      {id:'s1',name:'S1',type:'script',position:{x:0,y:500}},
      {id:'s2',name:'S2',type:'script',position:{x:320,y:100}},
      {id:'b1',name:'B1',type:'script',position:{x:600,y:300}},
      {id:'b2',name:'B2',type:'script',position:{x:100,y:520}},
      {id:'short1',name:'Short1',type:'script',position:{x:0,y:800}},
      {id:'short2',name:'Short2',type:'script',position:{x:320,y:869}},
      {id:'sd1',name:'SD1',type:'script',position:{x:0,y:920}},
      {id:'sd2',name:'SD2',type:'script',position:{x:320,y:920}},
      {id:'cw1',name:'CW1',type:'script',position:{x:0,y:1080}},
      {id:'cw2',name:'CW2',type:'script',position:{x:600,y:1080}},
      {id:'cs1',name:'CS1',type:'script',position:{x:0,y:1480}},
      {id:'cs2',name:'CS2',type:'script',position:{x:320,y:1130}},
      {id:'rw-src',name:'RWS',type:'script',rejectTo:'rw-tgt',position:{x:500,y:1780}},
      {id:'rw-tgt',name:'RWT',type:'script',position:{x:100,y:1780}},
      {id:'rn-src',name:'RNS',type:'script',rejectTo:'rn-tgt',position:{x:0,y:2080}},
      {id:'rn-tgt',name:'RNT',type:'script',position:{x:280,y:1980}},
      {id:'rf-src',name:'RFS',type:'script',rejectTo:'rf-tgt',position:{x:0,y:2480}},
      {id:'rf-tgt',name:'RFT',type:'script',position:{x:360,y:2230}}
    ],edges:[
      {id:'horiz',source:'h1',target:'h2'},
      {id:'steep',source:'s1',target:'s2'},
      {id:'back',source:'b1',target:'b2'},
      {id:'short-lbl',source:'short1',target:'short2',condition:{type:'route',values:['ok']}},
      {id:'short-diag',source:'sd1',target:'sd2',condition:{type:'route',values:['ok']}},
      {id:'cond-wide',source:'cw1',target:'cw2',condition:{type:'route',values:['ok']}},
      {id:'cond-steep',source:'cs1',target:'cs2',condition:{type:'route',values:['ok']}}
    ]};
    // jsdom has no layout engine, so stub offsetWidth via a deterministic metric cache.
    flowNodeMetrics.cache=new Map(state.workflow.nodes.map(n=>[n.id,{w:244,h:132,ok:96,rj:120}]));
    renderEdges();
  `);

  for (const id of ['horiz', 'steep', 'back']) {
    const g = app.document.querySelector(`#edges .fd-e[data-edge="${id}"]`);
    const d = g.querySelector('.fd-e-path').getAttribute('d');
    const del = parseTranslate(g.querySelector('.fd-e-del'));
    const mid = pathMidpoint(d);
    assert.ok(Math.hypot(del.x - mid.x, del.y - mid.y) < 0.01, `${id}: expected delete at curve midpoint ${JSON.stringify(mid)}, got ${JSON.stringify(del)}`);
    assert.ok(minDistanceToPath(d, del) < 0.05, `${id}: delete button must sit on rendered curve`);
  }

  for (const id of ['short-diag', 'cond-wide', 'cond-steep']) {
    const g = app.document.querySelector(`#edges .fd-e[data-edge="${id}"]`);
    const d = g.querySelector('.fd-e-path').getAttribute('d');
    const lbl = parseTranslate(g.querySelector('.fd-e-label'));
    const del = parseTranslate(g.querySelector('.fd-e-del'));
    assert.ok(minDistanceToPath(d, del) < 0.6, `${id}: labeled delete button must stay on curve`);
    assert.ok(Math.abs(del.x - lbl.x) >= 76 || Math.abs(del.y - lbl.y) >= 21, `${id}: labeled delete button must clear the label pill`);
  }

  {
    const g = app.document.querySelector('#edges .fd-e[data-edge="short-lbl"]');
    const lbl = parseTranslate(g.querySelector('.fd-e-label'));
    const del = parseTranslate(g.querySelector('.fd-e-del'));
    assert.equal(del.x, lbl.x + 73, 'short stub labeled edge attaches delete button cleanly to the label pill');
    assert.equal(del.y, lbl.y);
  }

  for (const from of ['rw-src', 'rn-src', 'rf-src']) {
    const g = app.document.querySelector(`#edges .fd-e.rj[data-reject-from="${from}"]`);
    const d = g.querySelector('.fd-e-path').getAttribute('d');
    const lbl = parseTranslate(g.querySelector('.fd-e-label'));
    const del = parseTranslate(g.querySelector('.fd-e-del'));
    assert.ok(minDistanceToPath(d, del) < 0.6, `${from}: reject delete button must sit on rendered reject path`);
    assert.ok(Math.abs(del.x - lbl.x) >= 41 || Math.abs(del.y - lbl.y) >= 21, `${from}: reject delete button must clear the reject pill`);
  }
});

test('edge CSS keeps delete button visible and interactive on hover or selection and enables label hover', async () => {
  const css = await readFile(path.join(WEB_ROOT, 'app', 'flow-canvas.css'), 'utf8');
  assert.match(css, /\.fd-edges \.fd-e:hover \.fd-e-del,\s*#flowView \.fd-edges \.fd-e\.sel \.fd-e-del\{opacity:1;pointer-events:all\}/);
  assert.match(css, /\.fd-edges \.fd-e-label\{pointer-events:all;cursor:pointer\}/);
  assert.match(css, /\.fd-edges \.fd-e:hover \.fd-e-path,\s*#flowView \.fd-edges \.fd-e\.sel \.fd-e-path\{/);
});

test('clicking an edge keeps it selected after mouse leave and delete clears selection cleanly', async (t) => {
  const app = await loadDuplicateEdgeDesigner(t);
  const findEdge = (source) => app.document.querySelector(`#edges .fd-e[data-edge-source="${source}"][data-edge="shared"]`);

  findEdge('right').querySelector('.fd-e-hit').dispatchEvent(new app.window.MouseEvent('click', { bubbles: true }));
  assert.equal(app.evaluate('state.selectedNode'), 'right');
  assert.ok(findEdge('right').classList.contains('sel'));
  assert.ok(!findEdge('left').classList.contains('sel'), 'duplicate edge ID from another source must not be selected');

  findEdge('right').dispatchEvent(new app.window.MouseEvent('mouseleave', { bubbles: false }));
  findEdge('right').dispatchEvent(new app.window.MouseEvent('mouseout', { bubbles: true }));
  app.evaluate('renderEdges()');
  assert.ok(findEdge('right').classList.contains('sel'), 'selected edge stays marked after cursor leaves and edges re-render');

  // Clicking the delete button on the selected edge removes only that edge and clears selection.
  findEdge('right').querySelector('.fd-e-del').dispatchEvent(new app.window.MouseEvent('click', { bubbles: true }));
  assert.equal(app.evaluate('state.selectedEdge'), null);
  assert.equal(findEdge('right'), null);
  assert.equal(app.evaluate(`state.workflow.edges.some(e=>e.id==='shared'&&e.source==='left')`), true);

  // Undo restores the removed edge without re-selecting it.
  app.evaluate('flowHistory.undo()');
  assert.ok(findEdge('right'));
  assert.ok(!findEdge('right').classList.contains('sel'));

  // Selecting an edge and closing the drawer, clicking a node, or removing a connected node clears selection.
  findEdge('left').querySelector('.fd-e-hit').dispatchEvent(new app.window.MouseEvent('click', { bubbles: true }));
  assert.ok(findEdge('left').classList.contains('sel'));
  app.evaluate('closeNodeDrawer()');
  assert.equal(app.evaluate('state.selectedEdge'), null);
  assert.ok(!findEdge('left').classList.contains('sel'));

  findEdge('left').querySelector('.fd-e-hit').dispatchEvent(new app.window.MouseEvent('click', { bubbles: true }));
  app.evaluate(`openNodeDrawer('other')`);
  assert.equal(app.evaluate('state.selectedEdge'), null);
  assert.ok(!findEdge('left').classList.contains('sel'));

  findEdge('right').querySelector('.fd-e-hit').dispatchEvent(new app.window.MouseEvent('click', { bubbles: true }));
  app.evaluate(`removeNode('right')`);
  assert.equal(app.evaluate('state.selectedEdge'), null);
});

test('read-only workflows do not select edges on click', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={id:'ro-edge',projectId:'other-project',shared:true,name:'RO',status:'published',nodes:[
      {id:'a',name:'A',type:'script',position:{x:0,y:100}},
      {id:'b',name:'B',type:'script',position:{x:400,y:100}}
    ],edges:[{id:'e1',source:'a',target:'b'}]};
    renderCanvas();
  `);
  const edge = app.document.querySelector('#edges .fd-e[data-edge="e1"]');
  edge.querySelector('.fd-e-hit').dispatchEvent(new app.window.MouseEvent('click', { bubbles: true }));
  assert.equal(app.evaluate('state.selectedEdge || null'), null);
  assert.ok(!app.document.querySelector('#edges .fd-e[data-edge="e1"]').classList.contains('sel'));
});

test('clicking a labeled edge pill selects the edge and keeps it selected', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={id:'label-edge',projectId:'project-1',name:'Label',status:'draft',nodes:[
      {id:'a',name:'A',type:'script',position:{x:0,y:100}},
      {id:'b',name:'B',type:'script',position:{x:600,y:100}}
    ],edges:[{id:'e1',source:'a',target:'b',condition:{type:'route',values:['ok']}}]};
    renderCanvas();
  `);
  const label = app.document.querySelector('#edges .fd-e[data-edge="e1"] .fd-e-label');
  label.dispatchEvent(new app.window.MouseEvent('click', { bubbles: true }));
  assert.equal(app.evaluate('state.selectedNode'), 'a');
  assert.ok(app.document.querySelector('#edges .fd-e[data-edge="e1"]').classList.contains('sel'));
});
