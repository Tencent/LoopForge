import assert from 'node:assert/strict';
import test from 'node:test';
import {chooseOption, loadApp, settle} from '../lib/load-app.mjs';

const endpoint = '/api/workflows/import';
const files = {'SKILL.md': 'Read references/guide.md', 'references/guide.md': 'Check the delivery date.'};
const template = {
  metadata: {schemaVersion: 1},
  Workflow: {name: 'Review', nodes: [{id: 'review', name: 'Review', type: 'agent', agentId: 'reviewer'}], edges: []},
  Agents: [{id: 'reviewer', name: 'Reviewer', executorId: 'codex', skills: ['guide'], mcpServers: ['orders']}],
  Skills: [{id: 'guide', name: 'Order guide', files}],
  MCPServers: [{id: 'orders', name: 'Orders', type: 'business', required: true,
    tools: [{name: 'update_order', access: 'write', parameters: {id: 'string'}}]}],
  Sandbox: {driver: 'docker', name: 'Test environment', tools: ['git'], dockerfile: {content: 'FROM scratch'}},
};

async function wizard(t) {
  const app = await loadApp({hash: '/sops'});
  t.after(app.close);
  app.window.TextEncoder ??= TextEncoder;
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.projects=[{id:'project-1',name:'First'}, {id:'project-2',name:'Second'}];
    state.data.executors=[{id:'codex',name:'Codex'}];
    state.data.mcpServers=[{id:'local',name:'Local',marketId:'orders',transport:'http',projectId:'project-1',scope:'project'}];
  `);
  app.router.get('/api/executor-models', {codex:{configured:true,models:[]}});
  app.router.post(endpoint, {id:'imported',projectId:'project-1',name:'Review',nodes:[],edges:[],status:'draft'});
  app.document.querySelector('#importSOP').click();
  const find = selector => app.document.querySelector('#loopImport '+selector);
  const click = action => find(`[data-action="${action}"]`).click();
  const paste = text => {
    const area = find('#li-json');
    area.value = text;
    area.dispatchEvent(new app.window.InputEvent('input', {bubbles:true, inputType:'insertFromPaste'}));
  };
  const submissions = () => app.router.calls.filter(c => c.method === 'POST' && c.path === endpoint);
  return {app, find, click, paste, submissions};
}

test('clipboard preview keeps skill files, resets project bindings and saves a draft only on confirmation', async t => {
  const {app, find, click, paste, submissions} = await wizard(t);
  paste('{');
  assert.equal(find('.li-error').hidden, false);
  paste(JSON.stringify(template));
  assert.equal(find('#li-doc-name').textContent, 'Review');
  assert.equal(find('[aria-selected="true"]').dataset.group, 'nodes');
  assert.equal(find('.li-node .li-logo').getAttribute('src'), '/images/credentials/codex.svg');
  assert.match(find('.li-fields').textContent, /Orders/);
  find('[data-jump="skills"]').click();
  assert.equal(find('#li-doc-name').textContent, 'SKILL.md');
  assert.match(find('.li-fields').textContent, /Reviewer/);
  find('[data-item="1"]').click();
  assert.equal(find('#li-doc-name').textContent, 'references/guide.md');
  assert.equal(find('.li-prose').textContent, files['references/guide.md']);
  find('[data-raw]').click();
  assert.equal(find('#li-reader pre').textContent, files['references/guide.md']);
  click('next');
  const service = () => find('select[data-resource="0"]');
  assert.equal(service().value, '', 'business MCP requires explicit selection');
  chooseOption(service(), 'local');
  chooseOption(find('#li-project'), 'project-2');
  assert.equal(service().value, '');
  assert.equal(service().options.length, 1, 'another project cannot use the original service');
  chooseOption(find('#li-project'), 'project-1');
  click('next');
  assert.match(find('.li-note').textContent,/Orders/);
  assert.equal(submissions().length, 0);
  click('next');
  await settle();
  assert.equal(submissions().length, 1);
  const {body} = submissions()[0];
  assert.equal(body.projectId, 'project-1');
  assert.equal(body.bindings.mcpServers.orders, '');
  assert.deepEqual(body.package.Skills[0].files, files);
  assert.ok(find('[data-action="open"]'));
  assert.equal(app.evaluate("state.data.workflows.some(w=>w.id==='imported')"), true);
});

test('template reader links roles, nodes in execution order, rules and commands without changing the package', async t => {
  const {app, find, click, paste, submissions} = await wizard(t);
  const pkg = structuredClone(template);
  pkg.Agents[0].prompt = '### Input\n\n- {{input}}\n- <img src="ignored">\n- [docs](https://example.invalid)';
  pkg.Agents[0].rules = ['policy'];
  pkg.Agents[0].verification = [{name: 'Verify', commands: ['check --all']}];
  pkg.Rules = [{id: 'policy', name: 'Review policy', content: 'Read all changes.'}];
  pkg.Workflow.nodes.unshift({id:'approve', type:'approval', name:'Approve', rejectTo:'review', taskPrompt:'Approve the review.'});
  pkg.Workflow.edges.push({source:'review', target:'approve'});
  pkg.Workflow.nodes[1].artifactOutputs = [{name:'report',path:'report.md'}];
  paste(JSON.stringify(pkg));
  assert.equal(find('.li-prose h3').textContent, 'Input');
  assert.equal(find('.li-prose img, .li-prose a[href]'), null);
  assert.match(find('.li-prose').textContent, /<img src="ignored">/);
  find('[data-raw]').click();
  assert.equal(find('#li-reader pre').textContent, pkg.Agents[0].prompt);
  find('[data-item="0"]').click();
  assert.equal(find('[data-item="0"]').getAttribute('aria-pressed'), 'true');
  assert.match(find('.li-fields').textContent, /report.md/);
  const press = key => app.document.activeElement.dispatchEvent(new app.window.KeyboardEvent('keydown', {key, bubbles:true}));
  press('ArrowDown');
  assert.equal(find('#li-doc-name').textContent, 'Approve');
  assert.equal(find('.li-prose').textContent, 'Approve the review.');
  press('ArrowUp');
  find('[data-jump="roles"]').click();
  find('[data-jump="rules"]').click();
  assert.equal(find('.li-prose').textContent, 'Read all changes.');
  find('[data-jump="roles"]').click();
  find('[data-jump="checks"]').click();
  assert.equal(find('#li-reader pre').textContent, 'check --all');
  find('[data-group="checks"]').click();
  press('Home');
  assert.equal(find('[aria-selected="true"]').dataset.group, 'nodes');
  press('ArrowRight');
  assert.equal(find('[aria-selected="true"]').dataset.group, 'roles');
  press('End');
  assert.equal(find('[aria-selected="true"]').dataset.group, 'checks');
  click('next');
  click('back');
  assert.equal(find('#li-reader pre').textContent, 'check --all');
  click('next');
  click('next');
  assert.equal(submissions().length, 0);
  find('.li-details summary').click();
  assert.equal(find('details[open] pre').textContent, 'check --all');
  find('#li-review').click();
  click('next');
  await settle();
  assert.equal(submissions().length, 1);
  assert.deepEqual(submissions()[0].body.package.Workflow.nodes, pkg.Workflow.nodes);
});

test('the role list follows first use, shows outputs and keeps one keyboard stop', async t => {
  const {app, find, click, paste, submissions} = await wizard(t);
  const pkg = structuredClone(template);
  pkg.Agents.unshift({id:'unused', name:'Spare'}, {id:'writer', name:'Writer'});
  pkg.Agents.push({id:'lead', name:'Lead'});
  pkg.Workflow.nodes[0].artifactOutputs = [{path:'<notes>.md'}];
  pkg.Workflow.nodes.push(
    {id:'draft', type:'agent', name:'Draft', agentId:'writer'},
    {id:'edit', type:'agent', name:'Edit', agentId:'writer'},
    {id:'finish', type:'agent', name:'Finish', agentId:'lead', artifactOutputs:[{path:'a'},{path:'b'}]},
  );
  pkg.Workflow.edges = [{source:'review',target:'draft'}, {source:'draft',target:'edit'}, {source:'edit',target:'finish'}];
  paste(JSON.stringify(pkg));
  find('[data-group="roles"]').click();
  const entries = [...app.document.querySelectorAll('#loopImport .li-index [data-item]')];
  assert.deepEqual(entries.map(b => b.querySelector('.li-entry span').textContent), ['Reviewer','Writer','Lead','Spare']);
  assert.deepEqual(entries.map(b => b.tabIndex), [0,-1,-1,-1]);
  assert.equal(entries[0].querySelector('small').textContent, '<notes>.md');
  assert.equal(find('.li-index notes'), null);
  assert.match(entries[1].querySelector('small').textContent, /2/);
  assert.match(entries[2].querySelector('small').textContent, /2/);
  assert.equal(find('.li-index summary'), null);
  entries[1].click();
  assert.deepEqual(entries.map(b => b.tabIndex), [-1,0,-1,-1]);
  assert.equal(find('#li-doc-name').textContent, 'Writer');
  assert.match(find('.li-fields').textContent, /Draft.*Edit/);
  click('next');
  click('next');
  click('next');
  await settle();
  assert.deepEqual(submissions()[0].body.package.Agents.map(a => a.id), pkg.Agents.map(a => a.id));
});

test('replacement handles role-free workflows and bundled or project-bound skills', async t => {
  const {find, click, paste, submissions} = await wizard(t);
  const pkg = structuredClone(template);
  pkg.Skills = [{id:'guide',name:'Guide',content:'---\nname: guide\n---\n# Checklist'}, {id:'custom',name:'Local'}];
  pkg.Agents[0].skills.push('custom');
  paste(JSON.stringify(pkg));
  find('[data-group="skills"]').click();
  assert.equal(find('.li-prose h1').textContent, 'Checklist');
  find('[data-raw]').click();
  assert.equal(find('pre').textContent, pkg.Skills[0].content);
  find('[data-item="1"]').click();
  assert.equal(find('#li-doc-name').textContent, 'Local');
  click('reset');
  paste(JSON.stringify({Workflow:{nodes:[{id:'s', name:'Check', type:'script', script:'echo test'}], edges:[]}}));
  assert.equal(find('[data-group="roles"]'), null);
  assert.equal(find('[aria-selected="true"]').dataset.group, 'nodes');
  assert.equal(find('#li-reader pre').textContent, 'echo test');
  assert.equal(submissions().length, 0);
});

test('MCP mismatches prevent import and build files and writes have separate reviews', async t => {
  const {app, find, click, paste, submissions} = await wizard(t);
  const probe = '/api/mcp-servers/local/probe';
  app.router.post(probe, {code:'ok',checks:['parameters']});
  paste(JSON.stringify(template));
  click('next');
  chooseOption(find('#li-sandbox'), '__loophub_build__');
  chooseOption(find('select[data-resource="0"]'), 'local');
  click('probe');
  await settle();
  assert.match(find('[data-check]').textContent, /update_order/);
  click('next');
  assert.equal(find('.li-error').hidden, false);
  assert.ok(find('#li-project'));
  app.router.post(probe, {code:'ok',checks:['match']});
  click('probe');
  await settle();
  click('next');
  assert.match(find('pre').textContent, /FROM scratch/);
  click('next');
  assert.equal(find('.li-error').hidden, false);
  find('#li-review').click();
  click('next');
  assert.equal(find('.li-error').hidden, false);
  assert.equal(submissions().length, 0);
  find('#li-write').click();
  click('next');
  await settle();
  assert.equal(submissions().length, 1);
  const {body} = submissions()[0];
  assert.equal(body.createSandbox, true);
  assert.equal(body.confirmedWrites, true);
  assert.equal(body.reviewed, true);
  assert.equal(body.bindings.mcpServers.orders, 'local');
});

function agentNodes() {
  const pkg = structuredClone(template);
  pkg.Workflow.nodes.push(
    {id:'check', name:'Check', type:'agent', agentId:'reviewer'},
    {id:'finish', name:'Finish', type:'approval', rejectTo:'review'},
  );
  pkg.Workflow.edges = [{source:'review',target:'check'}, {source:'check',target:'finish'}];
  return pkg;
}

test('canvas and inspector edit one node, isolate models, and split a reused role only when needed', async t => {
  const {app, find, click, paste, submissions} = await wizard(t);
  app.evaluate("state.data.executors.push({id:'claude',kind:'claude-code',name:'Claude Code'}, {id:'pi',name:'Pi'})");
  const pkg = agentNodes();
  paste(JSON.stringify(pkg));
  const all = s => [...app.document.querySelectorAll('#loopImport '+s)];
  assert.equal(all('.li-edge').length, 3);
  assert.equal(all('.li-quick').length, 2);
  assert.equal(all('.li-edge.li-reject').length, 1);
  assert.deepEqual(all('.li-node').map(b => b.tabIndex), [0,-1,-1]);
  assert.ok(find('[data-quick="0"] option[data-brand="claude.svg"]'));
  chooseOption(find('[data-quick="1"]'), 'claude');
  assert.equal(find('#li-doc-name').textContent, 'Check');
  assert.equal(find('[data-executor]').value, 'claude');
  assert.match(find('[data-item="1"] img').src, /claude\.svg$/);
  assert.equal(find('[data-quick="0"]').value, 'codex');
  click('restore');
  assert.equal(find('[data-executor]').value, 'codex');
  chooseOption(find('[data-executor]'), 'pi');
  find('[data-item="2"]').click();
  assert.equal(find('[data-executor]'), null, 'approval remains a manual step');
  click('next');
  assert.equal(find('#li-doc-name').textContent, 'Check');
  assert.equal(find('.li-error').hidden, false);
  const model = find('[data-model]');
  model.value = 'test-model';
  model.dispatchEvent(new app.window.Event('input', {bubbles:true}));
  click('next');
  chooseOption(find('#li-project'), 'project-2');
  chooseOption(find('#li-project'), 'project-1');
  find('[data-action="edit-node"][data-index="1"]').click();
  assert.equal(find('[data-model]').value, 'test-model');
  assert.equal(find('[data-quick="1"]').value, 'pi');
  click('next');
  click('next');
  assert.equal(submissions().length, 0);
  click('next');
  await settle();
  const {body} = submissions()[0];
  const {Agents, Workflow} = body.package;
  assert.equal(Agents.length, 2);
  const assigned = Workflow.nodes.slice(0,2).map(n=>Agents.find(a=>a.id===n.agentId));
  assert.notEqual(assigned[0].id, assigned[1].id);
  assert.deepEqual(assigned.map(a=>body.executors[a.executorId]), [{id:'codex',model:''}, {id:'pi',model:'test-model'}]);
  assert.deepEqual(assigned[1].skills, ['guide']);
  assert.deepEqual(assigned[1].mcpServers, ['orders']);
  assert.deepEqual(Workflow.edges, pkg.Workflow.edges);
  assert.equal(Workflow.nodes[2].rejectTo, 'review');
});

test('role changes update the graph and links, keep unused roles, and do not duplicate identical bindings', async t => {
  const {app, find, click, paste, submissions} = await wizard(t);
  const pkg = agentNodes();
  pkg.Agents.push({id:'lead', name:'Lead', executorId:'codex', prompt:'Sign off.'});
  paste(JSON.stringify(pkg));
  chooseOption(find('[data-role]'), 'lead');
  assert.equal(find('.li-prose').textContent, 'Sign off.');
  assert.equal(find('[data-jump="skills"]'), null);
  find('[data-jump="roles"]').click();
  assert.equal(find('#li-doc-name').textContent, 'Lead');
  find('[data-jump="nodes"]').click();
  assert.equal(find('#li-doc-name').textContent, 'Review');
  find('[data-item="1"]').click();
  chooseOption(find('[data-role]'), 'lead');
  find('[data-group="roles"]').click();
  find('[data-item="1"]').click();
  assert.ok(find('#li-reader [data-executor]'), 'unused roles still have configuration');
  find('[data-group="nodes"]').click();
  const zoom = () => find('[data-graph="reset"]').textContent;
  find('[data-graph="reset"]').click();
  assert.equal(zoom(), '100%');
  find('[data-graph="in"]').click();
  assert.equal(zoom(), '120%');
  find('[data-graph="out"]').click();
  find('[data-graph="fit"]').click();
  find('[data-graph="expand"]').click();
  assert.ok(find('.li-expanded'));
  find('[data-graph="expand"]').dispatchEvent(new app.window.KeyboardEvent('keydown',{key:'Escape',bubbles:true}));
  assert.equal(find('.li-expanded'), null);
  click('next');
  click('next');
  click('next');
  await settle();
  const {body} = submissions()[0];
  assert.equal(body.package.Agents.length, 2);
  assert.deepEqual(body.package.Workflow.nodes.slice(0,2).map(n=>n.agentId), ['lead','lead']);
});

test('branch layout keeps parallel nodes separate and draws joins, bypasses and rework at both orientations', async t => {
  const {app, find, paste, submissions} = await wizard(t);
  const pkg = agentNodes();
  pkg.Workflow.nodes.splice(2,0,{id:'audit',type:'script',script:'echo audit',name:'Audit'});
  pkg.Workflow.edges.push({source:'review',target:'audit',condition:'<rule>'},
    {source:'audit',target:'finish'}, {source:'review',target:'finish'});
  paste(JSON.stringify(pkg));
  assert.equal(app.document.querySelectorAll('#loopImport .li-edge').length,6);
  assert.match(find('.li-fields').textContent, /<rule>/);
  assert.equal(find('.li-fields rule'), null);
  const {nodes,edges} = pkg.Workflow;
  for (const width of [390,840]) {
    const layout=app.window.loopGraphLayout(nodes,edges,width,480);
    const main=width<500?'y':'x',cross=main==='y'?'x':'y';
    const [start,check,audit,end]=layout.positions;
    assert.equal(check[main],audit[main]);
    assert.notEqual(check[cross],audit[cross]);
    assert.ok(start[main]<check[main]&&check[main]<end[main]);
    assert.ok(layout.links.every(edge=>edge.d.startsWith('M')&&!/NaN/.test(edge.d)));
  }
  assert.equal(submissions().length,0);
});
