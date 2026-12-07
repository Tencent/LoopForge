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

// One LOOP binds two roles that share a name to different nodes. The LOOP name
// alone reads alike, so every list adds the nodes that use each role.
const sameLoopSeed = `${seed}
  state.data.agents.push({ id: 'atlas-dev-api', projectId: 'project-1', name: '开发实现',
    description: 'api', prompt: '', rules: [], skills: [], mcpServers: [], artifactOutputs: [], verification: [] });
  state.data.workflows[0].nodes.push({ id: 'backend-node-api', type: 'agent', name: '更新 API', agentId: 'atlas-dev-api',
    position: { x: 600, y: 100 }, config: {} });
  state.data.workflows[0].nodes[0].name = '更新 UI';
`;

test('same-named roles in one LOOP are told apart by the nodes that use them', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${sameLoopSeed}state.workflow = state.data.workflows[0];
    state.selectedNode = 'backend-node-api'; renderProperties()`);

  const select = app.document.querySelector('#properties select[data-p="agentId"]');
  const label = (id) => [...select.options].find((option) => option.value === id)?.textContent.trim();
  assert.equal(label('atlas-dev-delivery'), '开发实现 · 后端交付 LOOP / 更新 UI');
  assert.equal(label('atlas-dev-api'), '开发实现 · 后端交付 LOOP / 更新 API');
  // A LOOP-level label that is already unique stays short.
  assert.equal(label('atlas-dev-fix'), '开发实现 · Issue 修复 LOOP');
  assert.equal(select.value, 'atlas-dev-api');

  app.evaluate('flowPalette.render()');
  const desc = (id) => app.document.querySelector(`#flowPaletteRoles [data-agent-id="${id}"] small`).textContent;
  // The palette truncates the description, so the distinguishing owner comes first.
  assert.match(desc('atlas-dev-delivery'), /^后端交付 LOOP \/ 更新 UI · /);
  assert.match(desc('atlas-dev-api'), /^后端交付 LOOP \/ 更新 API · /);
  const tip = (id) => app.document.querySelector(`#flowPaletteRoles [data-agent-id="${id}"]`).dataset.tip;
  assert.match(tip('atlas-dev-api'), /^开发实现 · 后端交付 LOOP \/ 更新 API · /);
  assert.equal(tip('atlas-verify'), '测试验证');
});

test('role catalog keeps same-named roles of one LOOP apart, including on a narrow list', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${sameLoopSeed}switchView('agents');renderAgents()`);

  const rowOf = (id) => app.document.querySelector(`#agentList .agent-row[data-agent-id="${id}"]`);
  const uses = (id) => rowOf(id).querySelector('.agent-row-uses').textContent.trim();
  assert.match(uses('atlas-dev-delivery'), /后端交付 LOOP \/ 更新 UI/);
  assert.match(uses('atlas-dev-api'), /后端交付 LOOP \/ 更新 API/);
  // The narrow layout hides the 引用 column; the same references sit under the name.
  const owner = (id) => rowOf(id).querySelector('.agent-row-who .agent-row-owner')?.textContent.trim();
  assert.equal(owner('atlas-dev-delivery'), '1 个节点 · 后端交付 LOOP / 更新 UI');
  assert.equal(owner('atlas-dev-api'), '1 个节点 · 后端交付 LOOP / 更新 API');
  assert.equal(owner('atlas-dev-fix'), '1 个节点 · Issue 修复 LOOP');
  assert.equal(rowOf('atlas-dev-api').querySelector('.agent-owner-tag'), null);
});

test('same-named roles no node references fall back to the role ID', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}
    for (const id of ['atlas-review-a', 'atlas-review-b']) state.data.agents.push({ id, projectId: 'project-1', name: '代码审查',
      description: id, prompt: '', rules: [], skills: [], mcpServers: [], artifactOutputs: [], verification: [] });
    state.workflow = state.data.workflows[0];
    state.selectedNode = state.workflow.nodes[0].id; renderProperties()`);

  const select = app.document.querySelector('#properties select[data-p="agentId"]');
  const label = (id) => [...select.options].find((option) => option.value === id)?.textContent.trim();
  assert.equal(label('atlas-review-a'), '代码审查 · atlas-review-a / 未被 LOOP 引用');
  assert.equal(label('atlas-review-b'), '代码审查 · atlas-review-b / 未被 LOOP 引用');

  app.evaluate(`switchView('agents');renderAgents()`);
  const badge = (id) => app.document.querySelector(`#agentList .agent-row[data-agent-id="${id}"] .agent-owner-tag`).textContent.trim();
  assert.equal(badge('atlas-review-a'), 'atlas-review-a / 未被 LOOP 引用');
  assert.equal(badge('atlas-review-b'), 'atlas-review-b / 未被 LOOP 引用');
  const owner = (id) => app.document.querySelector(`#agentList .agent-row[data-agent-id="${id}"] .agent-row-owner`);
  assert.equal(owner('atlas-review-a'), null, 'the badge already says the role is unreferenced');
});

test('a narrow role list keeps the references of every role, not only same-named ones', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}switchView('agents');renderAgents()`);

  const rowOf = (id) => app.document.querySelector(`#agentList .agent-row[data-agent-id="${id}"]`);
  const owner = (id) => rowOf(id).querySelector('.agent-row-who .agent-row-owner')?.textContent.trim();
  // Each line mirrors the 引用 column it replaces.
  assert.equal(owner('atlas-dev-delivery'), '1 个节点 · 后端交付 LOOP');
  assert.equal(owner('atlas-verify'), '未使用');
  app.evaluate(`state.data.workflows[0].nodes.push({ id: 'backend-node-verify', type: 'agent', name: '发布验收', agentId: 'atlas-verify',
    position: { x: 600, y: 100 }, config: {} });renderAgents()`);
  assert.equal(owner('atlas-verify'), '1 个节点 · 后端交付 LOOP');
  assert.equal(rowOf('atlas-verify').querySelector('.agent-row-uses').textContent.trim(), '1 个节点后端交付 LOOP');
});

// Project A shares two same-named roles; one LOOP in project B binds each to its own node.
const sharedSeed = `
  state.projectFilter = 'project-b';
  state.data.projects = [{ id: 'project-a', name: '项目 A' }, { id: 'project-b', name: '项目 B' }];
  state.data.executors = [];
  state.data.agents = ['qa-api', 'qa-ui'].map(id => ({ id, projectId: 'project-a', shared: true, name: '质量验证', model: 'deepseek-v4',
    description: id, prompt: '', rules: [], skills: [], mcpServers: [], artifactOutputs: [], verification: [] }));
  state.data.workflows = [{ id: 'joint-acceptance', projectId: 'project-b', name: '联合验收 LOOP', edges: [], nodes: [
    { id: 'verify-api', type: 'agent', name: '验证接口', agentId: 'qa-api', position: { x: 120, y: 100 }, config: {} },
    { id: 'verify-ui', type: 'agent', name: '验证界面', agentId: 'qa-ui', position: { x: 340, y: 100 }, config: {} },
  ] }];
  state.workflow = state.data.workflows[0];
`;

test('flow palette tells shared same-named roles apart and finds them by node', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${sharedSeed}flowPalette.render()`);

  const item = (id) => app.document.querySelector(`#flowPaletteRoles [data-agent-id="${id}"]`);
  assert.equal(item('qa-api').querySelector('small').textContent, '联合验收 LOOP / 验证接口 · deepseek-v4 · 共享自 项目 A');
  assert.equal(item('qa-ui').querySelector('small').textContent, '联合验收 LOOP / 验证界面 · deepseek-v4 · 共享自 项目 A');
  assert.notEqual(item('qa-api').dataset.tip, item('qa-ui').dataset.tip);

  app.evaluate(`document.getElementById('flowPaletteQ').value = '验证接口'; flowPalette.render()`);
  const found = [...app.document.querySelectorAll('#flowPaletteRoles .fd-pal-item')].map((el) => el.dataset.agentId);
  assert.deepEqual(found, ['qa-api']);
});

test('flow palette search matches every node using a role, beyond the summarized label', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${sharedSeed}
    state.workflow.nodes.push(
      { id: 'verify-api-auth', type: 'agent', name: '验证鉴权', agentId: 'qa-api', position: { x: 560, y: 100 }, config: {} },
      { id: 'verify-api-billing', type: 'agent', name: '验证计费', agentId: 'qa-api', position: { x: 780, y: 100 }, config: {} });
    flowPalette.render()`);

  const desc = app.document.querySelector('#flowPaletteRoles [data-agent-id="qa-api"] small').textContent;
  assert.match(desc, /^联合验收 LOOP \/ 验证接口、验证鉴权 \+1 · /, 'the list keeps the summary');
  const visible = () => [...app.document.querySelectorAll('#flowPaletteRoles .fd-pal-item')].filter((el) => !el.hidden).map((el) => el.dataset.agentId);
  app.evaluate(`document.getElementById('flowPaletteQ').value = '验证计费'; flowPalette.render()`);
  assert.deepEqual(visible(), ['qa-api']);
  assert.equal(app.document.querySelector('[data-pal-group="role"]').hidden, false);

  // A role without a same-named twin shows no node names, but is still found by them.
  app.evaluate(`state.data.agents.push({ id: 'pm', projectId: 'project-b', name: '产品经理', description: 'pm', prompt: '',
      rules: [], skills: [], mcpServers: [], artifactOutputs: [], verification: [] });
    state.workflow.nodes.push({ id: 'scope', type: 'agent', name: '确认范围', agentId: 'pm', position: { x: 1000, y: 100 }, config: {} });
    document.getElementById('flowPaletteQ').value = '确认范围'; flowPalette.render()`);
  assert.deepEqual(visible(), ['pm']);
});

test('flow palette search follows node renames in the unsaved editor copy', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  // The editor works on a clone of the saved LOOP, so the rename only exists in the draft.
  app.evaluate(`${sharedSeed}
    state.workflow = JSON.parse(JSON.stringify(state.data.workflows[0]));
    state.workflow.nodes.find(n => n.id === 'verify-api').name = '接口回归';
    flowPalette.render()`);

  const visible = () => [...app.document.querySelectorAll('#flowPaletteRoles .fd-pal-item')].filter((el) => !el.hidden).map((el) => el.dataset.agentId);
  app.evaluate(`document.getElementById('flowPaletteQ').value = '接口回归'; flowPalette.render()`);
  assert.deepEqual(visible(), ['qa-api'], 'the new node name finds the role before saving');
  app.evaluate(`document.getElementById('flowPaletteQ').value = '验证接口'; flowPalette.render()`);
  assert.deepEqual(visible(), [], 'the old name no longer matches');
  assert.equal(app.evaluate(`state.data.workflows[0].nodes[0].name`), '验证接口', 'the saved LOOP is left untouched');
});

test('the role ID leads when it is all that tells two roles apart', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`${seed}
    for (const id of ['qa-same-node-a', 'qa-same-node-b']) state.data.agents.push({ id, projectId: 'project-1', name: '阶段审查',
      description: id, prompt: '', rules: [], skills: [], mcpServers: [], artifactOutputs: [], verification: [] });
    state.data.workflows[0].nodes.push(
      { id: 'review-a', type: 'agent', name: '审查', agentId: 'qa-same-node-a', position: { x: 600, y: 100 }, config: {} },
      { id: 'review-b', type: 'agent', name: '审查', agentId: 'qa-same-node-b', position: { x: 820, y: 100 }, config: {} });
    state.workflow = state.data.workflows[0];
    state.selectedNode = 'review-b'; renderProperties()`);

  const select = app.document.querySelector('#properties select[data-p="agentId"]');
  const label = (id) => [...select.options].find((option) => option.value === id)?.textContent.trim();
  // The picker cuts long labels at the end, so the ID sits right after the name.
  assert.equal(label('qa-same-node-a'), '阶段审查 · qa-same-node-a / 后端交付 LOOP / 审查');
  assert.equal(label('qa-same-node-b'), '阶段审查 · qa-same-node-b / 后端交付 LOOP / 审查');
});
