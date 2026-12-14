import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('sharing names the team catalog and offers a direct revoke action', async t => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  let workflow = { id: 'share-test', name: 'Launch SOP', projectId: 'project-1', nodes: [], edges: [] };
  app.router.get('/api/workflows/share-test', () => workflow);
  app.router.put('/api/workflows', call => workflow = call.body);
  app.evaluate(`state.projectFilter='project-1';state.data.workflows=[${JSON.stringify(workflow)}];renderSOPCatalog()`);

  const sharing = app.evaluate(`toggleShare('workflow','share-test')`);
  await settle(3);
  assert.match(app.document.querySelector('#confirmMessage').textContent, /other projects.*Team shared/i);
  app.document.querySelector('#confirmOkBtn').click();
  await sharing;
  assert.equal(workflow.shared, true);
  assert.ok(app.document.querySelector('[data-revoke-sop-share="share-test"]'));
  const receipt = app.document.querySelector('.toast-item:last-child');
  assert.match(receipt.textContent, /Launch SOP.*Team shared/);
  receipt.querySelector('.toast-item-action').click();
  await settle(3);
  assert.match(app.document.querySelector('#confirmTitle').textContent, /Unshare LOOP/);
  app.document.querySelector('#confirmOkBtn').click();
  await settle(4);
  assert.equal(workflow.shared, false);
  assert.equal(app.document.querySelector('[data-revoke-sop-share="share-test"]'), null);
});

test('a shared read-only workflow offers to copy into the selected project in the designer', async t => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const source = { id: 'foreign-copy', name: 'Release SOP', projectId: 'other', status: 'published',
    shared: true, revision: 1, nodes: [], edges: [] };
  app.router.post('/api/workflows/foreign-copy/clone', call => ({ ...source, ...call.body, id: 'project-copy', shared: false, status: 'draft' }));
  app.evaluate(`state.projectFilter='project-1';state.data.projects=[{id:'project-1',name:'Team Alpha'}];
    state.workflow=${JSON.stringify(source)};state.data.workflows=[state.workflow];renderFlowHeader()`);
  const copy = app.document.querySelector('#flowCopyToProject');
  assert.equal(copy.hidden, false);
  assert.match(copy.textContent, /Copy to this project and edit/);
  assert.equal(app.document.querySelector('#publishWorkflow').hidden, true);
  copy.click();
  assert.match(app.document.querySelector('#confirmMessage').textContent, /Team Alpha/);
  app.document.querySelector('#confirmOkBtn').click();
  await settle(2);
  app.document.querySelector('#confirmOkBtn').click();
  await settle(6);
  const request = app.router.calls.find(call => call.path === '/api/workflows/foreign-copy/clone');
  assert.equal(request.body.projectId, 'project-1');
  assert.equal(app.evaluate('state.workflow.id'), 'project-copy');
  assert.equal(copy.hidden, true);
});

test('draft configuration locates its gate and the AI drawer fits the workflow and restores the viewport', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.router.post('/api/runs/preflight', call => ({
    workflowId: call.body.workflowId, responsibleUser: 'Test owner', repositories: [],
  }));
  app.evaluate(`
    switchView('flow');
    Object.defineProperties($('#canvas'), {clientWidth:{value:840}, clientHeight:{value:500}});
    state.workflow={id:'unsaved-check',projectId:state.projectFilter,name:'Draft check',status:'draft',
      nodes:[
        {id:'plan',name:'Plan',type:'script',script:'true',position:{x:40,y:40}},
        {id:'gate',name:'Review',type:'approval',position:{x:1100,y:80}},
        {id:'deliver',name:'Deliver',type:'script',script:'true',position:{x:2200,y:40}}
      ],edges:[
        {id:'plan-review',source:'plan',target:'gate',when:'success'},
        {id:'review-deliver',source:'gate',target:'deliver',when:'success'}
      ]};
    state.workflowDirty=true;
    setFlowView('check');
  `);
  await settle(6);
  const request = app.router.calls.find(call => call.method === 'POST' && call.path === '/api/runs/preflight');
  assert.equal(request.body.draft.nodes[1].name, 'Review');
  assert.equal(app.router.calls.some(call => call.method === 'PUT' && call.path === '/api/workflows'), false);
  const gate = app.document.querySelector('[data-check-node="gate"]');
  assert.match(gate.closest('.flow-check-item').textContent, /上游连接Plan.*确认后继续Deliver/s);
  gate.click();
  await settle(6);
  assert.equal(app.evaluate('state.selectedNode'), 'gate');
  assert.ok(app.evaluate('flowViewport.zoom >= .7'));
  assert.match(app.document.querySelector('#properties .flow-gate-connections').textContent, /Plan.*Deliver/s);

  app.evaluate(`
    Object.defineProperty($('#aiOrchestrator'),'offsetWidth',{value:368});
    flowViewport._set({x:71,y:58,zoom:1.08});flowViewport.apply();setAIOrchestratorOpen(true);
  `);
  await settle(6);
  assert.ok(app.evaluate(`
    state.workflow.nodes.every(node=>{
      const {x,y,zoom}=flowViewport;
      const left=node.position.x*zoom+x,top=node.position.y*zoom+y;
      const right=left+244*zoom,bottom=top+132*zoom;
      return left>=0&&right<=$('#canvas').clientWidth-$('#aiOrchestrator').offsetWidth&&top>=0&&bottom<=$('#canvas').clientHeight;
    })
  `), 'the assistant leaves every node inside the unobstructed part of the canvas');
  app.evaluate(`setAIOrchestratorOpen(false)`);
  await settle(6);
  assert.equal(app.evaluate('JSON.stringify([flowViewport.x,flowViewport.y,flowViewport.zoom,state.selectedNode])'), '[71,58,1.08,"gate"]');
});

test('a review gate cannot send work back to a later step', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={...clone(state.data.workflows[0]),id:'review-flow',projectId:state.projectFilter,
      nodes:['plan','review','build','deliver'].map((id,i)=>({id,name:id,type:'approval',position:{x:i*300,y:80}})),
      edges:[{source:'plan',target:'review'},{source:'review',target:'build'},{source:'build',target:'deliver'}]};
    state.selectedNode='review';state.flowWantReject=true;renderProperties();
  `);
  const options = [...app.document.querySelectorAll('#rejectTarget option')].map(o=>o.value);
  assert.deepEqual(options, ['', 'plan']);
  assert.equal(app.evaluate("flowConnectCheck(state.workflow.nodes[1],state.workflow.nodes[3],'reject').ok"), false);
  assert.equal(app.evaluate("setRejectTo('review','deliver')"), false);
  assert.equal(app.evaluate("setRejectTo('review','plan')"), true);
});

test('closing the assistant before its scheduled fit runs keeps the saved viewport', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    Object.defineProperties($('#canvas'), {clientWidth:{value:840}, clientHeight:{value:500}});
    state.workflow={id:'unsaved-check',projectId:state.projectFilter,name:'Draft check',status:'draft',
      nodes:[
        {id:'plan',name:'Plan',type:'script',script:'true',position:{x:40,y:40}},
        {id:'gate',name:'Review',type:'approval',position:{x:1100,y:80}},
        {id:'deliver',name:'Deliver',type:'script',script:'true',position:{x:2200,y:40}}
      ],edges:[
        {id:'plan-review',source:'plan',target:'gate',when:'success'},
        {id:'review-deliver',source:'gate',target:'deliver',when:'success'}
      ]};
    state.workflowDirty=false;state.selectedNode='gate';setFlowView('canvas');
  `);
  await settle(6);
  // Hold the drawer-open fit on the next frame (a slow right panel or a busy
  // main thread), close the panel and restore the viewport before it runs.
  app.evaluate(`
    (()=>{const raf=window.requestAnimationFrame;window.__pendingRaf=[];window.requestAnimationFrame=f=>{window.__pendingRaf.push(f);return 1};
     Object.defineProperty($('#aiOrchestrator'),'offsetWidth',{value:368,configurable:true});
     flowViewport._set({x:71,y:58,zoom:1.08});flowViewport.apply();
     setAIOrchestratorOpen(true);
     setAIOrchestratorOpen(false);
     flowViewport._set({x:71,y:58,zoom:1.08});flowViewport.apply();
     const pending=window.__pendingRaf.splice(0);window.requestAnimationFrame=raf;pending.forEach(f=>f(1));})();
  `);
  await settle(6);
  assert.equal(app.evaluate('JSON.stringify([flowViewport.x,flowViewport.y,flowViewport.zoom,state.selectedNode])'), '[71,58,1.08,"gate"]', 'a fit queued by the closed assistant must not move the restored viewport');
});

test('flow designer adds, duplicates, connects, rejects, renames, arranges, and removes nodes', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={...clone(state.data.workflows[0]),id:'editable-flow',projectId:state.projectFilter,
      nodes:[
        {id:'plan',name:'Plan',type:'agent',agentId:state.data.agents[0]?.id||'',position:{x:80,y:80},artifactOutputs:[],onFailure:'fail'},
        {id:'gate',name:'Gate',type:'approval',position:{x:400,y:80},artifactOutputs:[],onFailure:'fail'}
      ],edges:[],sandboxProfileId:state.data.sandboxes[0]?.id||'local'};
    state.workflowDirty=false;state.selectedNode='plan';renderCanvas();renderProperties();
  `);
  assert.equal(app.evaluate(`connect('plan','gate')`), true);
  assert.equal(app.evaluate(`connect('gate','plan')`), false);
  assert.equal(app.evaluate(`setRejectTo('gate','plan')`), true);
  const copyId = app.evaluate(`duplicateNode('plan').id`);
  app.evaluate(`
    addNode('script',{at:{x:700,y:240}});
    addNode('approval',{at:{x:700,y:420}});
    addNode('sop',{at:{x:900,y:80}});
    addNode('preview',{at:{x:900,y:280}});
    addNode('preview',{at:{x:920,y:300}});
    arrange();setFlowView('check');setFlowView('canvas');
    startNodeRename('plan');
  `);
  const rename = app.document.querySelector('.fd-rename');
  // Enter that commits a pinyin candidate must keep the rename open with the half-typed text.
  rename.value = '需求 xq';
  rename.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Enter', isComposing: true, bubbles: true, cancelable: true }));
  rename.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Enter', keyCode: 229, bubbles: true, cancelable: true }));
  assert.equal(app.evaluate(`state.renamingNode`), 'plan', 'IME Enter must not finish the rename');
  assert.notEqual(app.evaluate(`state.workflow.nodes.find(n=>n.id==='plan').name`), '需求 xq');
  rename.value = 'Plan updated';
  rename.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
  app.evaluate(`openNodeDrawer('gate');closeNodeDrawer();removeNode(${JSON.stringify(copyId)})`);
  await settle(6);
  assert.equal(app.evaluate(`state.workflow.nodes.find(n=>n.id==='plan').name`), 'Plan updated');
  assert.ok(app.evaluate(`flowDiagnostics().length`) > 2);
});

test('flow node metadata, properties, artifact editors, menus, and edge deletion are interactive', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={...clone(state.data.workflows[0]),id:'properties-flow',projectId:state.projectFilter,
      nodes:[
        {id:'agent-node',name:'Agent',type:'agent',agentId:state.data.agents[0]?.id||'',position:{x:80,y:80},
          artifactOutputs:[{name:'report',path:'report.md',required:true}],onFailure:'reject',rejectTo:'script-node',
          retryStrategy:'targeted_fix',maxAttempts:2,maxReworks:2},
        {id:'script-node',name:'Script',type:'script',scriptLanguage:'python',script:'print("ok")',
          position:{x:420,y:80},artifactOutputs:[],onFailure:'fail'},
        {id:'sop-node',name:'Nested',type:'sop',sopWorkflowId:state.data.workflows[1]?.id||'missing',
          position:{x:740,y:80},artifactOutputs:[],onFailure:'fail'}
      ],edges:[{id:'edge-1',source:'agent-node',target:'script-node',when:'success'}],
      sandboxProfileId:state.data.sandboxes[0]?.id||'local'};
    state.selectedNode='agent-node';renderCanvas();renderProperties();
  `);
  const menuButton = app.document.querySelector('[data-id="agent-node"] [data-node-menu]');
  app.evaluate('setAIOrchestratorOpen(true)');
  menuButton?.click();
  app.document.querySelector('#flowNodeMenu [data-a="edit"]')?.click();
  assert.equal(app.document.querySelector('#aiOrchestrator').hidden, true);
  assert.equal(app.document.querySelector('#openBoundAgent').getAttribute('href'), '#/agents/agent-1');
  app.evaluate(`
    nodeMeta(state.workflow.nodes[0]);nodeMeta(state.workflow.nodes[1]);nodeMeta(state.workflow.nodes[2]);
    artifactRowsHTML(state.workflow.nodes[0]);
    listEditorHTML(['one','two'],'item');
    ensureNodeDefaults(state.workflow.nodes[0]);
    renderAgentSummary();renderAgentPreview(state.data.agents[0]);
    deleteEdgeById('edge-1','agent-node');deleteRejectEdgeByNodeId('agent-node');
  `);
  await settle(4);
  assert.equal(app.evaluate(`state.workflow.edges.length`), 0);
  assert.equal(app.evaluate(`state.workflow.nodes[0].rejectTo`), '');
  assert.match(app.document.querySelector('#properties').textContent, /Agent|角色|节点/);
});

test('approval nodes expose join rules for a real merge without conditional edge configuration', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow={...clone(state.data.workflows[0]),id:'approval-routing-flow',projectId:state.projectFilter,
      nodes:[
        {id:'gate',name:'人工确认',type:'approval',position:{x:80,y:80}},
        {id:'a',name:'分支 A',type:'script',position:{x:420,y:40}},
        {id:'b',name:'分支 B',type:'script',position:{x:420,y:160}}
      ],
      edges:[{id:'a-gate',source:'a',target:'gate'},{id:'b-gate',source:'b',target:'gate'}],
      sandboxProfileId:state.data.sandboxes[0]?.id||'local'};
    state.selectedNode='gate';renderCanvas();renderProperties();
  `);
  assert.equal(app.document.querySelector('#properties').textContent.includes('分支与汇合'), true);
  assert.ok(app.document.querySelector('#properties [data-p="joinRule"]'));
  assert.equal(app.document.querySelector('[data-route-edge]'), null);
});

test('linear default branches are included in join warnings', async (t) => {
  const app = await loadApp(); t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={id:'default-join',projectId:'project-1',name:'Default join',nodes:[
    {id:'route',name:'Route',type:'script',defaultTarget:'large',position:{x:20,y:30}},
    {id:'small',name:'Small',type:'script',position:{x:300,y:30}},
    {id:'large',name:'Large',type:'script',position:{x:300,y:160}},
    {id:'archive',name:'Archive',type:'script',position:{x:600,y:160}},
    {id:'delivery',name:'Delivery',type:'script',position:{x:900,y:90}}
  ],edges:[{id:'small-edge',source:'route',target:'small',condition:{type:'route',values:['small']}},{id:'large-edge',source:'route',target:'large'},{id:'small-delivery',source:'small',target:'delivery'},{id:'large-archive',source:'large',target:'archive'},{id:'archive-delivery',source:'archive',target:'delivery'}]};
    renderCanvas();renderProperties()`);
  assert.equal(app.evaluate(`flowDiagnostics().some(x=>x.title==='Delivery'&&x.level==='warn')`),true);
});
