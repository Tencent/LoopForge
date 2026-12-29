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
  assert.equal(find('#li-doc-name').textContent, 'Reviewer');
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
  find('[data-jump="nodes"]').click();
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
  assert.equal(find('[aria-selected="true"]').dataset.group, 'roles');
  press('ArrowRight');
  assert.equal(find('[aria-selected="true"]').dataset.group, 'nodes');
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
