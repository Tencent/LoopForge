import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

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
