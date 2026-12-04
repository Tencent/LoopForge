import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { loadApp, chooseOption, settle, sampleBootstrap } from '../lib/load-app.mjs';

const templateId = 'generic-backend-delivery';
const stages = [
  ['clarify', '需求定型', 'Chốt yêu cầu', 'Requirement scoping'],
  ['design', '方案设计', 'Thiết kế giải pháp', 'Solution design'],
  ['implement', '开发实现', 'Triển khai', 'Implementation'],
  ['review', '独立评审', 'Rà soát độc lập', 'Independent review'],
  ['test', '测试验证', 'Kiểm thử và xác minh', 'Testing and verification'],
  ['deliver', '交付汇总', 'Tổng hợp bàn giao', 'Delivery summary'],
  ['mr', '发起 MR', 'Tạo Merge Request', 'Create Merge Request'],
];
const seed = readFileSync(new URL('../../migrations/seed/001_public_catalog.sql', import.meta.url), 'utf8');

// Read the actual shipped SQL payload, including its MySQL string escaping.
// Exercising this payload catches locale regressions masked by older Chinese-only fixtures.
function freshSeedTemplates() {
  return seed.split('\n')
    .filter(line => line.startsWith('INSERT IGNORE INTO generic_templates '))
    .map(line => {
      const match = line.match(/VALUES \('([^']+)','([^']+)','(.*)',/);
      assert.ok(match, 'valid public template SQL');
      const payload = JSON.parse(match[3].replaceAll("''", "'").replaceAll('\\\\', '\\'));
      assert.equal(payload.Workflow.id, match[1]);
      assert.equal(payload.Workflow.name, match[2]);
      return payload;
    });
}

function fixture() {
  const agents = stages.map(([stage, name]) => ({
    id: templateId + '-' + stage, name, projectId: '', executorId: 'codebuddy',
    description: '', artifactOutputs: [], verification: [],
  }));
  agents.push({ id: 'custom-chinese-role', name: '自定义角色', projectId: '',
    executorId: 'codebuddy', description: '用户自定义内容' });
  const nodes = stages.map(([stage, name], index) => ({
    id: stage, name, type: 'agent', agentId: templateId + '-' + stage,
    position: { x: index * 260, y: 100 }, artifactOutputs: [], onFailure: 'fail',
  }));
  return { agents, workflow: { id: templateId, name: '通用后端交付 SOP', generic: true,
    status: 'published', tags: ['public'], nodes, edges: [], sandboxProfileId: 'local' } };
}

test('the shipped default role/node IDs and names remain stable in the SQL seed', () => {
  for (const [stage, , vi] of stages) {
    assert.ok(seed.includes('"id": "' + templateId + '-' + stage + '", "name": "' + vi + '"'),
      'the fresh seed must use the Vietnamese role name for ' + stage);
    assert.ok(seed.includes('"id": "' + stage + '", "name": "' + vi + '"'),
      'the fresh seed must use the Vietnamese node name for ' + stage);
  }
});

test('actual freshly shipped Vietnamese templates resolve canonical workflow, node and role names in all locales', async t => {
  const templates = freshSeedTemplates();
  assert.equal(templates.length, 4);
  const names = {
    'generic-backend-delivery': ['通用后端交付 LOOP', 'Generic backend delivery LOOP', 'LOOP bàn giao backend chung'],
    'generic-frontend-delivery': ['通用前端交付 LOOP', 'Generic frontend delivery LOOP', 'LOOP bàn giao frontend chung'],
    'issue-fix-production': ['通用缺陷修复 LOOP', 'Generic bug-fix LOOP', 'LOOP sửa lỗi chung'],
    'generic-product-delivery': ['通用产品方案 LOOP', 'Generic product proposal LOOP', 'LOOP đề xuất sản phẩm chung'],
  };
  const stagesById = Object.fromEntries(stages.map(([id, zh, vi, en]) => [id, [zh, en, vi]]));
  stagesById.accept = ['人工验收', 'Human acceptance', 'Nghiệm thu thủ công'];
  for (const [lang, index] of [['zh', 0], ['en', 1], ['vi', 2]]) {
    const app = await loadApp({ locale: lang });
    t.after(app.close);
    for (const { Workflow: workflow, Agents: agents } of templates) {
      const id = workflow.id;
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify(workflow) + ')'),
        names[id][index], lang + ' workflow: ' + id);
      for (const node of workflow.nodes) {
        assert.equal(app.evaluate('sopSeedNodeDisplayName(' + JSON.stringify(node) + ',' + JSON.stringify(workflow) + ')'),
          stagesById[node.id][index], lang + ' node: ' + id + '/' + node.id);
      }
      for (const role of agents) {
        assert.equal(app.evaluate('sopSeedRoleDisplayName(' + JSON.stringify(role) + ',' + JSON.stringify(workflow) + ')'),
          stagesById[role.id.slice(id.length + 1)][index], lang + ' role: ' + role.id);
      }
      // Verified IDs alone cannot override operator-renamed content.
      const renamed = { ...workflow, name: 'Tên riêng theo dự án' };
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify(renamed) + ')'), renamed.name);
      const node = { ...workflow.nodes[0], name: 'Bước do người dùng sửa' };
      assert.equal(app.evaluate('sopSeedNodeDisplayName(' + JSON.stringify(node) + ',' + JSON.stringify(workflow) + ')'), node.name);
      const role = { ...agents[0], name: 'Vai trò tự sửa' };
      assert.equal(app.evaluate('sopSeedRoleDisplayName(' + JSON.stringify(role) + ',' + JSON.stringify(workflow) + ')'), role.name);
    }
    const original = templates[0];
    const clone = { ...original.Workflow, id: 'project-copy', projectId: 'project-1',
      generic: false, tags: ['generic-source:generic-backend-delivery'], name: 'LOOP bàn giao backend' };
    assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify(clone) + ')'),
      ['后端交付 LOOP', 'Backend delivery LOOP', 'LOOP bàn giao backend'][index]);
    const clonedNode = original.Workflow.nodes[0];
    const clonedRole = { ...original.Agents[0], projectId: 'project-1',
      id: original.Agents[0].id + '-project-1' };
    assert.equal(app.evaluate('sopSeedNodeDisplayName(' + JSON.stringify(clonedNode) + ',' + JSON.stringify(clone) + ')'),
      stagesById.clarify[index]);
    assert.equal(app.evaluate('sopSeedRoleDisplayName(' + JSON.stringify(clonedRole) + ',' + JSON.stringify(clone) + ')'),
      stagesById.clarify[index]);
    assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify({...clone, name:'Tên dự án'}) + ')'),
      'Tên dự án');
  }
});

for (const [lang, displayIndex] of [['vi', 2], ['en', 3], ['zh', 1]]) {
  test('SOP seed roles render consistently in '+lang+' from API to palette, dropdown, drawer, canvas and rerender', async t => {
    const app = await loadApp({ locale: lang });
    t.after(app.close);
    const { agents, workflow } = fixture();
    app.router.get('/api/workflows/' + templateId + '/agents', agents);
    app.evaluate('switchView("flow")');
    app.evaluate('state.workflow=' + JSON.stringify(workflow) + ';state.selectedNode="clarify";'
      + 'state.genericTemplateAgents=[];state.genericTemplateAgentWorkflowId="";');
    await app.evaluate('refreshGenericWorkflowRoles()');
    assert.equal(app.document.querySelector('#flowPaletteRoles [data-agent-id="'+templateId+'-clarify"] b')?.textContent,
      stages[0][displayIndex], 'async API refresh must repaint the palette without manual refresh');
    app.evaluate('renderProperties();renderCanvas();');
    await settle(2);

    const optionTexts = [...app.document.querySelectorAll('#properties select[data-p="agentId"] option')]
      .map(option => option.textContent.trim());
    const titles = [...app.document.querySelectorAll('#nodes .node-title')]
      .map(el => el.textContent.trim());
    const subtitles = [...app.document.querySelectorAll('#nodes .node-subtitle')]
      .map(el => el.textContent.trim());
    const palette = [...app.document.querySelectorAll('#flowPaletteRoles .fd-pal-text b')]
      .map(el => el.textContent.trim());

    for (const [i, stage] of stages.entries()) {
      const wanted = stage[displayIndex];
      assert.ok(optionTexts.includes(wanted), 'dropdown: ' + wanted);
      assert.equal(titles[i], wanted, 'canvas title: ' + wanted);
      assert.equal(subtitles[i], wanted, 'canvas role: ' + wanted);
      assert.ok(palette.includes(wanted), 'palette: ' + wanted);
    }
    const first = stages[0][displayIndex];
    const accessibleLabel = { vi: 'Vai trò cho bước này', en: 'Role for this step',
      zh: '这个步骤用哪个角色' }[lang];
    assert.equal(app.document.querySelector('#flowAgentSelect')?.getAttribute('aria-label'), accessibleLabel);
    assert.equal(app.document.querySelector('label[for="flowAgentSelect"]')?.textContent, accessibleLabel);
    assert.equal(app.document.querySelector('#properties .fd-role-t b')?.textContent, first);
    assert.equal(app.document.querySelector('#properties .fd-dh-name')?.value, first);
    assert.match(app.document.querySelector('#properties .fd-field .prop-hint')?.textContent||'',
      lang==='vi'?/Những vai trò này thuộc mẫu chung/:lang==='en'?/These roles are bundled/:/这些角色打包/);

    // Names are presentation only, never a mutation of source payloads.
    assert.equal(app.evaluate('state.workflow.nodes[0].name'), '需求定型');
    assert.equal(app.evaluate('state.genericTemplateAgents[0].name'), '需求定型');
    assert.equal(app.evaluate('state.workflow.nodes[0].agentId'), templateId + '-clarify');
    assert.ok(optionTexts.includes('自定义角色'), 'custom Chinese role must remain untouched');

    // Changing an agent saves the stable ID, and repainting restores the same locale.
    const select = app.document.querySelector('#properties select[data-p="agentId"]');
    chooseOption(select, templateId + '-design');
    select.dispatchEvent(new app.window.Event('input', { bubbles: true }));
    assert.equal(app.evaluate('state.workflow.nodes[0].agentId'), templateId + '-design');
    app.evaluate('renderProperties();renderCanvas();flowPalette.render();');
    assert.equal(app.document.querySelector('#properties .fd-role-t b')?.textContent, stages[1][displayIndex]);
    assert.equal(app.evaluate('state.workflow.nodes[0].name'), '需求定型');
  });
}


test('cloned template roles and legacy seed names translate only with verified IDs', async t => {
  for (const [lang, expected] of [['vi', 'Triển khai'], ['en', 'Implementation'], ['zh', '实施']]) {
    const app = await loadApp({ locale: lang });
    t.after(app.close);
    const source = { id: 'copied-1', projectId: 'project-1',
      tags: ['generic-source:generic-backend-delivery'], generic: false };
    const role = { id: templateId + '-implement-project-1', projectId: 'project-1', name: '实施' };
    const node = { id: 'implement', name: '实施', type: 'agent' };
    app.evaluate('state.workflow=' + JSON.stringify(source) + ';');
    assert.equal(app.evaluate('sopSeedRoleDisplayName(' + JSON.stringify(role) + ',state.workflow)'), expected);
    assert.equal(app.evaluate('sopSeedNodeDisplayName(' + JSON.stringify(node) + ',state.workflow)'), expected);
    assert.equal(app.evaluate('sopSeedRoleDisplayName(' + JSON.stringify({ ...role, name: '自定义角色' }) + ',state.workflow)'), '自定义角色');
    assert.equal(app.evaluate('sopSeedRoleDisplayName(' + JSON.stringify({ ...role, id: 'custom-role' }) + ',state.workflow)'), '实施');
    assert.equal(app.evaluate('sopSeedNodeDisplayName(' + JSON.stringify({ ...node, name: '用户更名' }) + ',state.workflow)'), '用户更名');
    assert.equal(app.evaluate('sopSeedNodeDisplayName(' + JSON.stringify(node) + ',{id:"custom-sop",tags:[]})'), '实施');
  }
});

test('deep-link and reload open the public generic SOP without exposing private workflows', async t => {
  const { workflow, agents } = fixture();
  const bootstrap = sampleBootstrap();
  bootstrap.workflows.push(workflow);
  bootstrap.workflows.push({
    id: 'private-elsewhere', projectId: 'different-project', shared: false,
    name: 'Private', nodes: [{ id: 'x', name: 'Do not open', type: 'script',
      position: { x: 100, y: 80 } }], edges: [],
  });
  const routes = [
    { method: 'GET', path: '/api/bootstrap', body: bootstrap },
    { method: 'GET', path: '/api/workflows/' + templateId + '/agents', body: agents },
  ];
  const app = await loadApp({ locale: 'vi', hash: '#/flow/' + templateId, routes });
  t.after(app.close);
  await settle(8);
  assert.equal(app.evaluate('state.workflow?.id'), templateId, 'the link must restore the public template');
  assert.equal(app.document.querySelectorAll('#nodes .flow-node').length, stages.length);
  assert.equal(app.document.querySelector('#nodes [data-id="clarify"] .node-title')?.textContent, 'Chốt yêu cầu');
  assert.equal(app.evaluate('state.genericTemplateAgents.length'), agents.length);
  assert.equal(app.evaluate('openableWorkflow("private-elsewhere")'), null,
    'private workflows from other projects must remain inaccessible');
});

test('custom Chinese role names, descriptions and model IDs stay untouched in the role catalog', async t => {
  for (const lang of ['vi', 'en', 'zh']) {
    const app = await loadApp({ locale: lang });
    t.after(app.close);
    const role = { id: 'custom-l10n-role', projectId: 'project-1',
      name: '用户自定义角色', description: '用户手写的职责', model: '自定义模型' };
    app.evaluate('state.data.agents.push(' + JSON.stringify(role) + ');'
      + 'state.agentScope="project";renderAgents();');
    const row = app.document.querySelector('#agentList [data-agent-id="custom-l10n-role"]');
    assert.ok(row, 'custom role row exists in ' + lang);
    assert.equal(row.querySelector('.agent-row-who b').textContent, role.name);
    assert.equal(row.querySelector('.agent-row-who small').textContent, role.description);
    assert.equal(row.querySelector('.agent-row-model').textContent, role.model);
    assert.ok(row.querySelector('.agent-row-who b').hasAttribute('data-i18n-skip'));
    assert.ok(row.querySelector('.agent-row-who small').hasAttribute('data-i18n-skip'));
    assert.ok(row.querySelector('.agent-row-model').hasAttribute('data-i18n-skip'));
    assert.equal(app.evaluate('state.data.agents.find(a=>a.id==="custom-l10n-role").name'), role.name);
  }
});


test('all shipped template names localize by ID without translating user-created SOPs', async t => {
  const known = [
    ['generic-backend-delivery', '通用后端交付 SOP', 'Generic backend delivery SOP', 'SOP bàn giao backend chung'],
    ['generic-frontend-delivery', '通用前端交付 SOP', 'Generic frontend delivery SOP', 'SOP bàn giao frontend chung'],
    ['issue-fix-production', '通用缺陷修复 SOP', 'Generic bug-fix SOP', 'SOP sửa lỗi chung'],
    ['generic-product-delivery', '通用产品方案 SOP', 'Generic product proposal SOP', 'SOP đề xuất sản phẩm chung'],
  ];
  for (const [lang, offset] of [['zh',1],['en',2],['vi',3]]) {
    const app = await loadApp({ locale: lang });
    t.after(app.close);
    for (const [id, raw, en, vi] of known) {
      const current = raw.replace('SOP','LOOP');
      assert.ok(seed.includes('"id": "' + id + '", "name": "' + vi.replace('SOP','LOOP') + '"'), id + ' must still exist as a Vietnamese name in seed');
      const fresh = { id, name: current, generic: true };
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify(fresh) + ')'), { zh:current, en:en.replace('SOP','LOOP'), vi:vi.replace('SOP','LOOP') }[lang]);
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify({...fresh,generic:false}) + ')'),current);
      const source = { id, name: raw, generic: true };
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify(source) + ')'), { zh: raw, en, vi }[lang]);
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify({ ...source, generic: false }) + ')'), raw);
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify({ ...source, name: '用户改名' }) + ')'), '用户改名');
      const copiedDefaults = {
        'generic-backend-delivery': ['后端交付 SOP','Backend delivery SOP','SOP bàn giao backend'],
        'generic-frontend-delivery': ['前端交付 SOP','Frontend delivery SOP','SOP bàn giao frontend'],
        'issue-fix-production': ['缺陷修复 SOP','Bug-fix SOP','SOP sửa lỗi'],
        'generic-product-delivery': ['产品方案 SOP','Product proposal SOP','SOP đề xuất sản phẩm'],
      };
      const copy = copiedDefaults[id];
      const cloned = { id: 'copy-'+id, generic: false, projectId:'project-1',
        tags: ['generic-source:'+id], name: copy[0] };
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify(cloned) + ')'),
        {zh:copy[0],en:copy[1],vi:copy[2]}[lang]);
      const freshClone={...cloned,name:copy[0].replace('SOP','LOOP')};
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify(freshClone) + ')'), {zh:freshClone.name,en:copy[1].replace('SOP','LOOP'),vi:copy[2].replace('SOP','LOOP')}[lang]);
      assert.equal(app.evaluate('sopSeedWorkflowDisplayName(' + JSON.stringify({...cloned,name:'Tên riêng của người dùng'}) + ')'), 'Tên riêng của người dùng');
    }
  }
});

test('unchanged descriptions in a project copy stay localized without mutating the workflow', async t => {
  const original='后端需求从需求定型到独立评审与交付。';
  const cases=[['zh', original],['en', 'Take backend requirements from scoping through independent review to delivery.'],
    ['vi', 'Đưa yêu cầu backend từ bước làm rõ đến rà soát độc lập và bàn giao.']];
  for(const [lang,want] of cases){
    const app=await loadApp({locale:lang});
    t.after(app.close);
    const wf={id:'copy-1',name:'Tên do người dùng đặt',projectId:'project-1',
      tags:['generic-source:generic-backend-delivery'],description:original};
    assert.equal(app.evaluate('sopCatalogDescription('+JSON.stringify(wf)+')'),want);
    assert.equal(wf.description,original);
    assert.equal(app.evaluate('sopCatalogDescription('+JSON.stringify({...wf,description:'用户编写的描述'})+')'),'用户编写的描述');
  }
});


test('built-in template preview modal localizes its name, description, steps and MR label', async t => {
  const localized = {
    zh: ['使用「通用后端交付 SOP」', '后端需求从需求定型到独立评审与交付。', '含「发起 MR」节点'],
    en: ['Use “Generic backend delivery SOP”', 'Take backend requirements from scoping through independent review to delivery.', 'Includes a “Create Merge Request” step'],
    vi: ['Sử dụng “SOP bàn giao backend chung”', 'Đưa yêu cầu backend từ bước làm rõ đến rà soát độc lập và bàn giao.', 'Có bước “Tạo Merge Request”'],
  };
  const original='后端需求从需求定型到独立评审与交付。';
  for (const lang of ['zh','en','vi']) {
    const app=await loadApp({locale:lang});
    t.after(app.close);
    const {workflow}=fixture();
    workflow.description=original;
    app.router.get('/api/workflows/'+templateId+'/executor-requirements',[]);
    app.evaluate('state.data.workflows.push('+JSON.stringify(workflow)+')');
    await app.evaluate('openGenericTemplateModal('+JSON.stringify(templateId)+')');
    assert.equal(app.document.querySelector('#genericTemplateTitle')?.textContent,localized[lang][0]);
    assert.equal(app.document.querySelector('#genericTemplateIntro')?.textContent,localized[lang][1]);
    const structure=app.document.querySelector('#genericTemplateStructure');
    assert.ok(structure?.textContent.includes(localized[lang][2]));
    assert.ok(structure.textContent.includes(lang==='vi'?stages.length+' bước':lang==='en'?stages.length+' steps':stages.length+' 个节点'));
    if(lang!=='zh')assert.doesNotMatch(structure.textContent,/[\u3400-\u9fff]/u);
    assert.equal(app.evaluate('state.data.workflows.find(w=>w.id==='+JSON.stringify(templateId)+').name'),'通用后端交付 SOP');
    assert.equal(app.evaluate('state.data.workflows.find(w=>w.id==='+JSON.stringify(templateId)+').description'),original);
    assert.ok(app.document.querySelector('#genericTemplateTitle')?.hasAttribute('data-i18n-skip'));
    assert.ok(app.document.querySelector('#genericTemplateIntro')?.hasAttribute('data-i18n-skip'));
  }
});
