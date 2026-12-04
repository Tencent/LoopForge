import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// Same project, two LOOPs, each owning a role that is named exactly alike.
// The role catalog and every role picker must say which LOOP a role belongs to,
// otherwise users cannot tell 「开发实现」 from 「开发实现」.
function catalog() {
  const projectId = 'project-1';
  const agent = (id, name) => ({
    id, projectId, name, description: `${name} fixture`, prompt: '', enabled: true,
    rules: [], skills: [], mcpServers: [], artifactOutputs: [], verification: [],
  });
  const agents = [
    agent('atlas-dev-delivery', '开发实现'),
    agent('atlas-design-delivery', '方案设计'),
    agent('atlas-dev-fix', '开发实现'),
    agent('atlas-design-fix', '方案设计'),
    agent('atlas-verify', '测试验证'),
  ];
  const nodes = (prefix, ids) => ids.map((id, index) => ({
    id: `${prefix}-node-${index + 1}`, type: 'agent', name: `步骤 ${index + 1}`, agentId: id,
    position: { x: 120 + index * 220, y: 100 }, config: {},
  }));
  const workflows = [
    { id: 'backend-delivery', projectId, name: '后端交付 LOOP', nodes: nodes('backend', ['atlas-dev-delivery', 'atlas-design-delivery']), edges: [] },
    { id: 'issue-fix', projectId, name: 'Issue 修复 LOOP', nodes: nodes('issue', ['atlas-dev-fix', 'atlas-design-fix']), edges: [] },
  ];
  return { projectId, agents, workflows };
}

const seed = `
  state.projectFilter = 'project-1';
  state.agentScope = 'project';
  state.data.projects = [{ id: 'project-1', name: 'Atlas' }];
  state.data.executors = [];
  state.data.agents = ${JSON.stringify(catalog().agents)};
  state.data.workflows = ${JSON.stringify(catalog().workflows)};
`;

test('role catalog names the owning LOOP for roles that share a name', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}switchView('agents');renderAgents()`);

  const rowOf = (id) => app.document.querySelector(`#agentList .agent-row[data-agent-id="${id}"]`);
  // Colliding names carry their owning LOOP, so the two rows read differently.
  assert.match(rowOf('atlas-dev-delivery').textContent, /后端交付 LOOP/);
  assert.match(rowOf('atlas-dev-fix').textContent, /Issue 修复 LOOP/);
  assert.match(rowOf('atlas-design-delivery').textContent, /后端交付 LOOP/);
  assert.match(rowOf('atlas-design-fix').textContent, /Issue 修复 LOOP/);
  assert.doesNotMatch(rowOf('atlas-dev-delivery').textContent, /Issue 修复 LOOP/);

  const badges = (id) => [...rowOf(id).querySelectorAll('.agent-owner-tag')].map((el) => el.textContent.trim());
  // The 引用 column already names the LOOP, so no duplicate badge is added.
  assert.deepEqual(badges('atlas-dev-delivery'), []);
  assert.deepEqual(badges('atlas-verify'), []);
  const usesText = (id) => rowOf(id).querySelector('.agent-row-uses').textContent.trim();
  assert.match(usesText('atlas-dev-delivery'), /后端交付 LOOP/);
  assert.match(usesText('atlas-dev-fix'), /Issue 修复 LOOP/);

  // A unique name needs no extra label; keep the row quiet.
  assert.equal(rowOf('atlas-verify').querySelector('.agent-owner-tag'), null);
  assert.doesNotMatch(usesText('atlas-verify'), /LOOP/);
});

test('role catalog reference column lists the LOOP behind the node count', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}switchView('agents');renderAgents()`);

  const uses = (id) => app.document.querySelector(`#agentList .agent-row[data-agent-id="${id}"] .agent-row-uses`).textContent.trim();
  assert.match(uses('atlas-dev-delivery'), /1 个节点/);
  assert.match(uses('atlas-dev-delivery'), /后端交付 LOOP/);
  assert.match(uses('atlas-dev-fix'), /Issue 修复 LOOP/);
  assert.doesNotMatch(uses('atlas-dev-delivery'), /Issue 修复 LOOP/);
  assert.equal(uses('atlas-verify'), '未使用');

  // Cross-realm arrays need JSON before deepEqual can compare them.
  const owners = JSON.parse(app.evaluate(`JSON.stringify([...agentReferenceWorkflows()].map(([id,list])=>[id,list.map(w=>w.name)]))`));
  assert.deepEqual(owners, [
    ['atlas-dev-delivery', ['后端交付 LOOP']],
    ['atlas-design-delivery', ['后端交付 LOOP']],
    ['atlas-dev-fix', ['Issue 修复 LOOP']],
    ['atlas-design-fix', ['Issue 修复 LOOP']],
  ]);
});

test('node role picker labels roles with their LOOP instead of the bare name', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}state.workflow = state.data.workflows[0];
    state.selectedNode = state.workflow.nodes[0].id; renderProperties()`);

  const select = app.document.querySelector('#properties select[data-p="agentId"]');
  assert.ok(select, 'agent node drawer renders the role picker');
  const label = (id) => [...select.options].find((option) => option.value === id)?.textContent.trim();

  assert.match(label('atlas-dev-delivery'), /开发实现/);
  assert.match(label('atlas-dev-delivery'), /后端交付 LOOP/);
  assert.match(label('atlas-dev-fix'), /开发实现/);
  assert.match(label('atlas-dev-fix'), /Issue 修复 LOOP/);
  assert.notEqual(label('atlas-dev-delivery'), label('atlas-dev-fix'));
  // The selected option is the one bound on the node.
  assert.equal(select.value, 'atlas-dev-delivery');
});

test('flow palette role list disambiguates same-named roles', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}state.workflow = state.data.workflows[1];flowPalette.render()`);

  const items = [...app.document.querySelectorAll('#flowPaletteRoles .fd-pal-item')];
  const byId = (id) => items.find((item) => item.dataset.agentId === id);
  assert.match(byId('atlas-dev-fix').textContent, /Issue 修复 LOOP/);
  assert.match(byId('atlas-dev-delivery').textContent, /后端交付 LOOP/);
  assert.doesNotMatch(byId('atlas-verify').textContent, /LOOP/);
});

test('a role no LOOP references is labelled as unreferenced, not with a fake owner', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}
    state.data.agents.push({ id: 'atlas-dev-orphan', projectId: 'project-1', name: '开发实现',
      description: 'orphan', prompt: '', rules: [], skills: [], mcpServers: [], artifactOutputs: [], verification: [] });
    state.workflow = state.data.workflows[0];
    state.selectedNode = state.workflow.nodes[0].id; renderProperties()`);

  const select = app.document.querySelector('#properties select[data-p="agentId"]');
  const label = (id) => [...select.options].find((option) => option.value === id)?.textContent.trim();
  assert.match(label('atlas-dev-orphan'), /未被 LOOP 引用/);
  assert.notEqual(label('atlas-dev-orphan'), label('atlas-dev-delivery'));
});

test('the owner label ignores roles filtered out by the shared scope', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}
    state.data.agents = state.data.agents.map(a => ({ ...a, projectId: 'other-project', shared: false }));
    state.agentScope = 'project';
    switchView('agents');renderAgents()`);
  // Nothing is owned here, so the list is empty and nothing claims an owner.
  assert.equal(app.document.querySelectorAll('#agentList .agent-row[data-agent-id]').length, 0);
});
