import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

// Values from the page's realm compare by content, not by prototype.
const plain = (value) => JSON.parse(JSON.stringify(value));

test('orchestrator normalizes graphs and parses streamed drafts and operations', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`(()=>{
    const graph=normalizeAIWorkflow({nodes:[{id:'a',name:'Plan'},{id:'b',type:'approval',position:{x:9,y:8}}],
      edges:[{source:'a',target:'b'},{source:'missing',target:'b'},{source:'a',target:'a'}]});
    const escaped=aiDecodePartialString('hello\\\\nworld"',0);
    const encoded=JSON.stringify({body:JSON.stringify({name:'Quoted',nodes:[{id:'q',name:'Q'}],edges:[]})});
    const parsed=parseStreamingWorkflow(encoded);
    const ops=parseStreamingOperations('{"message":"x","drafts":[{"tool":"workflows_save","body":{"operations":[{"op":"add_node","node":{"id":"r","name":"Review"}},{"op":"update_node","id":"a","set":{}},{"op":"add_edge","source":"a","target":"r"},{"op":"add_node","node":{"id":"half"');
    const merged=mergeAIEdit({name:'Old',nodes:[{id:'old',name:'Build',prompt:'keep me',script:'keep',position:{x:1,y:2}}],edges:[]},
      {name:'New',nodes:[{id:'old',name:'Build v2',type:'script'},{id:'new',name:'Build',type:'approval'}],edges:[{source:'old',target:'new'}]});
    const cleared=mergeAIEdit({nodes:[{id:'a',name:'Plan',prompt:'clear me'}],edges:[]},{nodes:[{id:'a',name:'Plan',prompt:''}],edges:[]});
    return {graph,escaped,parsed,ops,merged,cleared};
  })()`);
  const plainResult = plain(result);
  assert.equal(result.graph.edges.length, 1);
  assert.equal(`${result.graph.nodes[0].position.x},${result.graph.nodes[0].position.y}`, '80,80');
  assert.equal(result.escaped, 'hello\nworld');
  assert.equal(result.parsed.name, 'Quoted');
  assert.equal(result.parsed.nodes[0].id, 'q');
  assert.deepEqual(plainResult.ops.nodes.map((n) => n.id), ['r'], 'only complete add_node operations are placed');
  assert.deepEqual(plainResult.ops.edges, [{ source: 'a', target: 'r', when: 'success' }]);
  // Ids are stable now: a node with the same name is a new node, not a match.
  assert.deepEqual(plainResult.merged.nodes.map((n) => n.id), ['old', 'new']);
  assert.equal(result.merged.nodes[0].name, 'Build v2');
  assert.equal(result.merged.nodes[0].script, 'keep');
  // A draft that leaves out a node prompt keeps it; an empty prompt clears it.
  assert.equal(result.merged.nodes[0].prompt, 'keep me');
  assert.equal(result.cleared.nodes[0].prompt, '');
  assert.equal(result.merged.nodes[0].position.x, 1);
  assert.equal(result.merged.edges.length, 1);
});

function bridge(app) {
  const frame = app.document.querySelector('#aiOrchestratorFrame');
  const posted = [];
  frame.contentWindow.postMessage = (data) => posted.push(plain(data));
  const send = (data) => app.evaluate(`handleAIOrchestratorMessage({data:${JSON.stringify(data)},source:$('#aiOrchestratorFrame').contentWindow,origin:location.origin})`);
  return { frame, posted, send };
}

test('starting a turn includes canvas edits made while refreshing roles', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`switchView('flow');renderAll();refreshWorkflowAgents=()=>new Promise(resolve=>{window.finishRoleRefresh=resolve})`);
  app.document.querySelector('#openAIOrchestrator')?.click();
  const { posted, send } = bridge(app);
  const begun = send({ type: 'agentflow-sop-designer-begin', requestId: 'refreshing' });
  app.evaluate(`state.workflow.nodes.push({id:'manual-node',name:'My change',type:'approval',position:{x:100,y:100}});window.finishRoleRefresh()`);
  await begun;
  assert.equal(posted.at(-1).ok, true);
  assert.ok(posted.at(-1).canvas.nodes.some(node => node.id === 'manual-node'));
});

test('the panel embeds the designer chat and builds the streamed draft on an empty canvas', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`switchView('flow');state.workflow={...state.workflow,nodes:[],edges:[]};state.workflowDirty=false;renderAll()`);
  app.document.querySelector('#openAIOrchestrator')?.click();
  const { frame, posted, send } = bridge(app);
  const workflowId = app.evaluate('state.workflow.id');
  assert.match(frame.src, new RegExp(`/chatbot/\\?surface=sop-designer&projectId=[^&]+&workflowId=${workflowId}$`));
  for (const legacy of ['#aiOrchestratorInput', '#aiOrchestratorForm', '#aiOrchestratorSuggest', '#aiOrchestratorRuntime']) {
    assert.equal(app.document.querySelector(legacy), null, `${legacy} still rendered`);
  }

  // A message from another window is ignored.
  await app.evaluate(`handleAIOrchestratorMessage({data:{type:'agentflow-sop-designer-begin',requestId:'x'},source:window,origin:location.origin})`);
  assert.equal(posted.length, 0);

  await send({ type: 'agentflow-sop-designer-begin', requestId: 'r1' });
  const begun = posted.find((m) => m.type === 'agentflow-sop-designer-begun');
  assert.equal(begun.requestId, 'r1');
  assert.equal(begun.ok, true);
  assert.equal(begun.workflowId, workflowId);
  assert.deepEqual(begun.canvas.nodes, []);
  assert.equal(app.evaluate('aiBuild.mode'), 'create');

  await send({ type: 'agentflow-sop-designer-begin', requestId: 'r2' });
  assert.equal(posted.at(-1).ok, false, 'a second turn waits for the running build');

  const body = { id: workflowId, name: 'Streamed', nodes: [{ id: 'one', name: 'Only step', type: 'approval' }, { id: 'two', name: 'Ship', type: 'approval' }], edges: [{ source: 'one', target: 'two', when: 'success' }] };
  await send({ type: 'agentflow-sop-designer-draft', buffer: JSON.stringify({ message: '好', drafts: [{ tool: 'workflows_save', body: { name: 'Streamed', nodes: [body.nodes[0]] } }] }) });
  await send({ type: 'agentflow-sop-designer-reply', draft: { body } });
  assert.equal(app.evaluate('state.workflow.name'), 'Streamed');
  assert.deepEqual(plain(app.evaluate('state.workflow.nodes.map(n=>n.id)')), ['one', 'two']);
  assert.equal(app.evaluate('state.workflow.edges.length'), 1);
  assert.equal(app.evaluate('aiBuild'), null);
});

test('an edit keeps the canvas, applies the expanded draft, and a failed turn restores it', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`switchView('flow');renderAll()`);
  app.document.querySelector('#openAIOrchestrator')?.click();
  const { posted, send } = bridge(app);
  const original = app.evaluate('structuredClone(state.workflow)');
  assert.ok(original.nodes.length > 0);

  await send({ type: 'agentflow-sop-designer-begin', requestId: 'e1' });
  assert.equal(posted.at(-1).ok, true);
  assert.equal(posted.at(-1).canvas.nodes.length, original.nodes.length, 'the full canvas goes to the server');
  assert.equal(app.evaluate('aiBuild.mode'), 'edit');
  const last = original.nodes.at(-1).id;
  await send({ type: 'agentflow-sop-designer-draft', buffer: `{"drafts":[{"tool":"workflows_save","body":{"operations":[{"op":"add_node","node":{"id":"final","name":"Final approval","type":"approval"}}` });
  assert.ok(app.evaluate(`state.workflow.nodes.some(n=>n.id==='final')`), 'an added node appears while the edit streams');
  const existingNodes = original.nodes.map((node, index) => index === 0 ? { ...node, nodePrompt: 'Verify the edge cases' } : node);
  const body = { ...original, nodes: [...existingNodes, { id: 'final', name: 'Final approval', type: 'approval' }], edges: [...original.edges, { id: 'edge-final', source: last, target: 'final', when: 'success' }] };
  await send({ type: 'agentflow-sop-designer-reply', draft: { body } });
  assert.equal(app.evaluate('state.workflow.nodes.length'), original.nodes.length + 1);
  assert.equal(app.evaluate(`state.workflow.nodes.find(n=>n.id===${JSON.stringify(original.nodes[0].id)}).position.x`), original.nodes[0].position.x);
  assert.ok(app.evaluate(`Number.isFinite(state.workflow.nodes.find(n=>n.id==='final').position.x)`));
  app.evaluate('state.selectedNode=state.workflow.nodes[0].id;renderProperties()');
  assert.equal(app.document.querySelector('textarea[data-p="nodePrompt"]').value, 'Verify the edge cases');
  app.router.put('/api/workflows', (call) => call.body);
  await app.evaluate('saveWorkflow()');
  const saved = app.router.calls.find((call) => call.method === 'PUT' && call.path === '/api/workflows');
  assert.equal(saved.body.nodes[0].nodePrompt, 'Verify the edge cases');

  const edited = app.evaluate('structuredClone(state.workflow)');
  await send({ type: 'agentflow-sop-designer-begin', requestId: 'e2' });
  await send({ type: 'agentflow-sop-designer-draft', buffer: `{"drafts":[{"tool":"workflows_save","body":{"operations":[{"op":"add_node","node":{"id":"tmp","name":"Temp"}}` });
  await send({ type: 'agentflow-sop-designer-end', error: '模型超时' });
  assert.deepEqual(plain(app.evaluate('state.workflow.nodes.map(n=>n.id)')), plain(edited.nodes.map((n) => n.id)));
  assert.equal(app.document.querySelector('#aiBuildStatus').textContent, '模型超时');

  // 新对话 in the panel header tells the chat to start over.
  app.document.querySelector('#aiOrchestratorReset').click();
  assert.equal(posted.at(-1).type, 'agentflow-sop-designer-new');
});

test('the chat learns when the canvas switches to another LOOP', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`switchView('flow');renderAll()`);
  app.document.querySelector('#openAIOrchestrator')?.click();
  const { posted } = bridge(app);
  app.evaluate(`state.workflow={...state.workflow,id:'other-sop'};renderCanvas()`);
  const context = posted.filter((m) => m.type === 'agentflow-sop-designer-context').at(-1);
  assert.equal(context.workflowId, 'other-sop');
  const count = posted.length;
  app.evaluate('renderCanvas()');
  assert.equal(posted.length, count, 'an unchanged LOOP is not announced again');
});

test('the AI role edit review speaks the page language end to end', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.evaluate(`switchView('flow');renderAll()`);
  app.document.querySelector('#openAIOrchestrator').click();
  const { send } = bridge(app);
  const role = { id: 'agent-1', name: 'Developer', projectId: 'project-1', prompt: 'Original prompt', updatedAt: '2026-12-02T07:00:00Z' };
  app.router.get('/api/agents/agent-1', role);
  app.router.put('/api/agents', (call) => ({ ...role, ...call.body.changes, updatedAt: '2026-12-02T07:30:00Z' }));
  const draft = { id: role.id, name: role.name, updatedAt: role.updatedAt, changes: { prompt: 'Verify the evidence' } };
  const review = (body) => send({ type: 'agentflow-sop-designer-role', projectId: role.projectId, workflowId: 'flow-1', role: body });
  const saveCalls = () => app.router.calls.filter((call) => call.method === 'PUT' && call.path === '/api/agents');

  // A draft without the revision it was read from is refused in English.
  await review({ ...draft, updatedAt: '' });
  await settle();
  assert.match(app.document.querySelector('#toastContainer').textContent, /missing the role revision it was read from; ask the AI to re-read the role and draft again/);
  assert.equal(saveCalls().length, 0);

  // The confirm dialog stays English, quoting the role name, and so does the saved toast.
  const confirmed = review(draft);
  await settle();
  const modal = app.document.querySelector('#confirmModal');
  assert.equal(modal.classList.contains('open'), true);
  assert.equal(modal.querySelector('#confirmTitle').textContent, 'Save role changes');
  assert.equal(modal.querySelector('#confirmMessage').textContent, 'This updates "Developer". Flows that reference this role use the updated content on later runs.');
  assert.equal(modal.querySelector('#confirmOkBtn').textContent, 'Save changes');
  modal.querySelector('#confirmOkBtn').click();
  await confirmed;
  await settle();
  assert.equal(saveCalls().length, 1);
  assert.match(app.document.querySelector('#toastContainer').textContent, /Role changes saved/);
});

test('orchestration refreshes project roles and restores the canvas for an unavailable role', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    switchView('flow');
    state.workflow = {...state.workflow, nodes: [], edges: []};
    state.workflowDirty = false;
    state.data.agents.push({id:'private', name:'Private role', projectId:'other'});
    renderAll();
  `);
  const workflowName = app.evaluate('state.workflow.name');
  app.router.get('/api/agents?projectId=project-1', [{id:'new-role', name:'New role', projectId:'project-1'}]);
  app.document.querySelector('#openAIOrchestrator')?.click();
  const { posted, send } = bridge(app);
  await send({ type: 'agentflow-sop-designer-begin', requestId: 'roles' });
  assert.equal(posted.at(-1).ok, true);
  assert.equal(app.evaluate("!!workflowAgent('new-role')"), true);
  assert.equal(app.evaluate("!!workflowAgent('private')"), false);
  await send({ type: 'agentflow-sop-designer-reply', draft: { tool: 'workflows_save', body: {
    name: 'Unavailable draft', nodes: [{id:'bad', name:'Review', type:'agent', agentId:'private'}], edges: [],
  } } });
  assert.equal(app.evaluate('state.workflow.name'), workflowName);
  assert.equal(app.evaluate('state.workflow.nodes.length'), 0);
  assert.equal(app.evaluate('state.workflowDirty'), false);
  assert.match(app.document.querySelector('#aiBuildStatus').textContent, /Review（private）/);
});

test('an existing role draft requires confirmation and saves only its proposed fields', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate("switchView('flow');renderAll()");
  app.document.querySelector('#openAIOrchestrator').click();
  const { send } = bridge(app);
  const role = {
    id: 'agent-1', name: 'Developer', projectId: 'project-1',
    prompt: 'Original prompt', updatedAt: '2026-11-28T10:00:00Z', version: 2,
  };
  app.router.get('/api/agents/agent-1', role);
  app.router.get('/api/agents/foreign', { ...role, id: 'foreign', projectId: 'project-2' });
  app.router.put('/api/agents', (call) => ({ ...role, ...call.body.changes, version: 3 }));
  const draft = { id: role.id, name: role.name, updatedAt: role.updatedAt, changes: { prompt: 'Verify the evidence' } };
  const saveCalls = () => app.router.calls.filter((call) => call.method === 'PUT' && call.path === '/api/agents');
  const review = (body) => send({
    type: 'agentflow-sop-designer-role', projectId: role.projectId, workflowId: 'flow-1', role: body,
  });

  await review({ ...draft, id: 'foreign' });
  assert.equal(saveCalls().length, 0);
  assert.match(app.document.body.textContent, /请在角色所属的项目修改该角色/);

  const canceled = review(draft);
  await settle();
  assert.equal(app.document.querySelector('#confirmTitle').textContent, '保存角色修改');
  assert.equal(saveCalls().length, 0);
  app.document.querySelector('#confirmCancelBtn').click();
  await canceled;
  assert.equal(saveCalls().length, 0);

  const confirmed = review(draft);
  await settle();
  app.document.querySelector('#confirmOkBtn').click();
  await confirmed;
  assert.equal(saveCalls().length, 1);
  assert.deepEqual(plain(saveCalls()[0].body), {
    id: role.id, projectId: role.projectId, updatedAt: role.updatedAt, changes: draft.changes,
  });
  assert.equal(app.evaluate("state.data.agents.find(role => role.id==='agent-1').prompt"), draft.changes.prompt);

  await review({ id: 'fresh-role', name: 'Fresh role', prompt: 'New instructions' });
  assert.equal(app.evaluate('state.agentModalMode'), 'create');
  assert.equal(app.evaluate("$('#agentForm').elements.id.value"), 'fresh-role');
});

test('a role edit saves against the revision the assistant read', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate("switchView('flow');renderAll()");
  app.document.querySelector('#openAIOrchestrator').click();
  const { send } = bridge(app);
  const read = '2026-11-28T10:00:00.123456789Z';
  let stored = { id: 'agent-1', name: 'Developer', projectId: 'project-1', prompt: 'Original prompt', updatedAt: read };
  app.router.get('/api/agents/agent-1', () => stored);
  app.router.put('/api/agents', (call) => call.body.updatedAt === stored.updatedAt
    ? { ...stored, ...call.body.changes, updatedAt: '2026-11-28T11:00:00Z' }
    : { status: 409, body: { error: '角色已更新，请重新审阅修改' } });
  const calls = (method, path) => app.router.calls.filter((call) => call.method === method && call.path === path);
  const review = (role) => send({ type: 'agentflow-sop-designer-role', projectId: 'project-1', workflowId: 'flow-1', role });
  const changes = { prompt: 'Verify the evidence' };

  // Without the revision it read there is nothing safe to save against.
  await review({ id: 'agent-1', name: 'Developer', changes });
  assert.equal(calls('GET', '/api/agents/agent-1').length, 0);
  assert.match(app.document.body.textContent, /缺少读取时的角色版本/);

  // Someone saved the role after the assistant read it: no dialog, no save.
  stored = { ...stored, prompt: 'Saved by someone else', updatedAt: '2026-11-28T10:30:00Z' };
  await review({ id: 'agent-1', name: 'Developer', updatedAt: read, changes });
  assert.equal(app.document.querySelector('#confirmModal')?.open ?? false, false);
  assert.equal(calls('PUT', '/api/agents').length, 0);
  assert.match(app.document.body.textContent, /在 AI 起草后已被修改/);

  // A changes-only draft (no name) still opens the review, and the save
  // carries the revision from the draft, not one read at click time.
  const fresh = stored.updatedAt;
  const pending = review({ id: 'agent-1', updatedAt: fresh, changes });
  await settle();
  assert.equal(app.document.querySelector('#confirmTitle').textContent, '保存角色修改');
  stored = { ...stored, prompt: 'Saved during review', updatedAt: '2026-11-28T10:45:00Z' };
  app.document.querySelector('#confirmOkBtn').click();
  await pending;
  assert.equal(calls('PUT', '/api/agents').length, 1);
  assert.equal(calls('PUT', '/api/agents')[0].body.updatedAt, fresh);
  assert.match(app.document.body.textContent, /角色已更新，请重新审阅修改/);
  assert.notEqual(app.evaluate("state.data.agents.find(role => role.id==='agent-1')?.prompt"), changes.prompt);
});
test('AI orchestrator never falls back to removed local sandbox and preserves autoSelectSandbox', async (t) => {
  const app = await loadApp();
  t.after(app.close);

  // Empty catalog falls back to generic-docker, never the removed 'local'.
  const emptyShell = plain(app.evaluate(`(()=>{
    state.data.sandboxes = [];
    state.workflow = null;
    return shellForAIWorkflow({ id: 'ai-fresh', name: 'Fresh AI LOOP' });
  })()`));
  assert.equal(emptyShell.sandboxProfileId, 'generic-docker');
  assert.equal(!!emptyShell.autoSelectSandbox, false);

  // Project sandbox is preferred when available.
  const projectShell = plain(app.evaluate(`(()=>{
    state.data.sandboxes = [
      { id: 'generic-docker', name: 'Docker', shared: true, driver: 'docker' },
      { id: 'proj-native', name: 'Project Native', projectId: 'project-1', driver: 'native' }
    ];
    state.workflow = null;
    return shellForAIWorkflow({ id: 'ai-proj', name: 'Project AI LOOP' });
  })()`));
  assert.equal(projectShell.sandboxProfileId, 'proj-native');

  // Empty canvas with autoSelectSandbox keeps autoSelectSandbox across beginAIOrchestration.
  app.evaluate(`
    switchView('flow');
    state.workflow = { id: 'ai-auto-draft', name: 'Auto Draft', projectId: 'project-1', autoSelectSandbox: true, sandboxProfileId: '', nodes: [], edges: [] };
    state.workflowDirty = false;
    renderAll();
  `);
  app.document.querySelector('#openAIOrchestrator')?.click();
  const { send } = bridge(app);
  await send({ type: 'agentflow-sop-designer-begin', requestId: 'auto-1' });
  assert.equal(app.evaluate('state.workflow.autoSelectSandbox'), true);
  assert.equal(app.evaluate('state.workflow.sandboxProfileId'), '');

  await send({ type: 'agentflow-sop-designer-reply', draft: { body: {
    id: 'ai-auto-draft', name: 'Auto Built', autoSelectSandbox: true, sandboxProfileId: '',
    nodes: [{ id: 'step-1', name: 'Approve', type: 'approval' }], edges: [],
  } } });
  assert.equal(app.evaluate('state.workflow.autoSelectSandbox'), true);
  assert.equal(app.evaluate('state.workflow.sandboxProfileId'), '');

  // mergeAIEdit preserves base sandboxProfileId when incoming omits it.
  const mergedFixed = plain(app.evaluate(`mergeAIEdit(
    { id: 'wf-1', name: 'Old', sandboxProfileId: 'proj-native', nodes: [{ id: 'a', name: 'A', type: 'approval' }], edges: [] },
    { name: 'Edited', nodes: [{ id: 'a', name: 'A', type: 'approval' }], edges: [] }
  )`));
  assert.equal(mergedFixed.sandboxProfileId, 'proj-native');
  assert.equal(!!mergedFixed.autoSelectSandbox, false);

  // An explicit sandbox in the AI edit replaces the base's automatic selection.
  const mergedExplicit = plain(app.evaluate(`mergeAIEdit(
    { id: 'wf-2', name: 'Auto', autoSelectSandbox: true, sandboxProfileId: '', nodes: [{ id: 'a', name: 'A', type: 'approval' }], edges: [] },
    { nodes: [{ id: 'a', name: 'A', type: 'approval' }], edges: [], sandboxProfileId: 'proj-native' }
  )`));
  assert.equal(mergedExplicit.sandboxProfileId, 'proj-native');
  assert.equal(!!mergedExplicit.autoSelectSandbox, false);

  // The shell for a fresh AI LOOP follows an explicit sandbox even when the canvas was automatic.
  const explicitShell = plain(app.evaluate(`(()=>{
    state.workflow = { id: 'ai-explicit', name: 'Auto', autoSelectSandbox: true, sandboxProfileId: '', nodes: [], edges: [] };
    return shellForAIWorkflow({ id: 'ai-explicit', name: 'Explicit', sandboxProfileId: 'proj-native' });
  })()`));
  assert.equal(explicitShell.sandboxProfileId, 'proj-native');
  assert.equal(!!explicitShell.autoSelectSandbox, false);
});
