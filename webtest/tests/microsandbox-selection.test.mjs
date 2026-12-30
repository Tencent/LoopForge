import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle, chooseOption } from '../lib/load-app.mjs';

const MSB_HINT = '仅支持已就绪的 Microsandbox 执行机器。';
const UNAVAILABLE_PREFIX = '已不可用 · ';

function sandboxes() {
  return [
    { id: 'java-msb', name: 'Java 开发环境', projectId: 'project-1', shared: false, driver: 'microsandbox' },
    { id: 'msb-two', name: 'Go 构建环境', projectId: 'project-1', shared: false, driver: 'microsandbox' },
    { id: 'fe-msb', name: '前端开发环境', projectId: 'project-other', shared: true, driver: 'microsandbox' },
    { id: 'secret-msb', name: '其他项目秘密沙箱', projectId: 'project-other', shared: false, driver: 'microsandbox' },
    { id: 'project-docker', name: '项目 Docker', projectId: 'project-1', shared: false, driver: 'docker' },
    { id: 'native-box', name: '系统轻量', projectId: 'project-1', shared: false, driver: 'native' },
  ];
}

function setupSandboxes(app, list = sandboxes()) {
  app.evaluate(`state.projectFilter='project-1';state.data.sandboxes=${JSON.stringify(list)};`);
}

function openDrawer(app, repoId = '') {
  app.evaluate(`state.projectAdminDetailId='project-1';state.projectDraftFor='project-1';
    state.projectDraft=projectDraftFrom(state.data.projects[0]);
    state.projectDraftBase=clone(state.projectDraft);
    openRepoDrawer(${JSON.stringify(repoId)});`);
  return app.document.querySelector('#repoDrawerForm');
}

function optionTexts(select) {
  return [...select.options].map(o => o.textContent);
}

function putCounter(app, path = '/api/workflows') {
  return app.router.calls.filter(c => c.method === 'PUT' && c.path === path).length;
}

function loopFixture(overrides = {}) {
  return {
    id: 'loop-fr002', name: 'FR002 LOOP', projectId: 'project-1', description: '原始说明', owner: 'maintainer',
    tags: ['keep-tag'], status: 'draft', version: 1, revision: 3, shared: false,
    autoSelectSandbox: false, sandboxProfileId: 'project-docker',
    projectCredentialIds: [], nodes: [], edges: [], ...overrides,
  };
}

function setLoopInSettings(app, wf) {
  app.evaluate(`
    switchView('flow');
    state.workflow=${JSON.stringify(wf)};
    markWorkflowClean();
    renderAll();
  `);
}

async function submitRepoDrawer(app) {
  const form = app.document.querySelector('#repoDrawerForm');
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(8);
}

test('R1.8/R1.4/R4.1/AC-16: labels show name, driver and shared badge, private hidden, defaults follow LOOP', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);

  // LOOP settings existing selection preserved, not auto-switched to Microsandbox.
  setLoopInSettings(app, loopFixture({ sandboxProfileId: 'project-docker' }));
  const wfSelect = app.document.querySelector('#workflowSandbox');
  const wfLabels = optionTexts(wfSelect);
  assert.ok(wfLabels.includes('Java 开发环境 · Microsandbox'), wfLabels.join('|'));
  assert.ok(wfLabels.includes('前端开发环境 · Microsandbox · 共享'), wfLabels.join('|'));
  assert.ok(wfLabels.includes('项目 Docker · Docker'), wfLabels.join('|'));
  assert.ok(!wfLabels.some(l => l.includes('其他项目秘密沙箱')), 'foreign private sandbox hidden in LOOP dropdown');
  assert.equal(wfSelect.value, 'project-docker');
  assert.ok(wfLabels.includes('由 Agent 选择'), 'Auto option remains available');

  // New wizard defaults to Auto even with available Microsandbox.
  app.evaluate(`state.data.workflows=[];openSOPWizard()`);
  const wizSelect = app.document.querySelector('#sopCreateSandbox');
  assert.equal(wizSelect.value, app.evaluate('SOP_AUTO_SANDBOX'));
  assert.equal(wizSelect.selectedOptions[0].textContent, '由 Agent 选择');
  assert.equal(wizSelect.disabled, false);

  // newWorkflow blank creation defaults to Auto and never blocks on empty sandbox list.
  app.evaluate(`state.data.sandboxes=[];newWorkflow()`);
  assert.deepEqual(JSON.parse(app.evaluate('JSON.stringify({auto:state.workflow.autoSelectSandbox,id:state.workflow.sandboxProfileId})')), { auto: true, id: '' });
  app.evaluate(`state.data.sandboxes=${JSON.stringify(sandboxes())};openSOPWizard()`);
  assert.equal(wizSelect.value, app.evaluate('SOP_AUTO_SANDBOX'));
  app.evaluate(`state.data.sandboxes=[];syncSOPSandboxSelection()`);
  assert.equal(app.document.querySelector('#sopFinish').disabled, false, 'Auto remains selectable when no sandboxes exist');

  // New repository drawer defaults to empty "跟随 LOOP 的设置" and shows Microsandbox labels.
  setupSandboxes(app);
  const form = openDrawer(app, '');
  const repoSelect = form.elements.preferredSandboxId;
  assert.equal(repoSelect.value, '');
  assert.equal(repoSelect.selectedOptions[0].textContent, '跟随 LOOP 的设置');
  const repoLabels = optionTexts(repoSelect);
  assert.ok(repoLabels.includes('Java 开发环境 · Microsandbox'), repoLabels.join('|'));
  assert.ok(repoLabels.includes('前端开发环境 · Microsandbox · 共享'), repoLabels.join('|'));
  assert.ok(!repoLabels.some(l => l.includes('其他项目秘密沙箱')), 'foreign private sandbox hidden in repo dropdown');
});

test('R1.6/AC-06/NFR-001: selecting Microsandbox shows exact static hint with zero runner queries or timers and saves without ready machines', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);
  app.router.put('/api/workflows', call => ({ status: 200, body: { ...call.body, revision: (call.body.revision || 0) + 1 } }));
  app.router.put('/api/repositories', call => ({ status: 200, body: { ...call.body } }));
  app.router.post('/api/repositories', call => ({ status: 200, body: { ...call.body, id: call.body.id || 'repo-msb-new' } }));

  // LOOP settings
  setLoopInSettings(app, loopFixture());
  const wfSelect = app.document.querySelector('#workflowSandbox');
  const callsBefore = app.router.calls.length;
  let intervalsCreated = 0;
  app.evaluate(`globalThis.__origSetInterval=window.setInterval;window.setInterval=(...a)=>{globalThis.__intervalCount=(globalThis.__intervalCount||0)+1;return __origSetInterval(...a)}`);
  chooseOption(wfSelect, 'java-msb');
  intervalsCreated = app.evaluate('globalThis.__intervalCount||0');
  assert.equal(app.document.querySelector('#workflowSandboxHint').textContent, MSB_HINT);
  assert.equal(app.document.body.textContent.includes('台就绪'), false);
  await app.evaluate('saveWorkflow()');
  const wfSave = app.router.calls.filter(c => c.path === '/api/workflows' && c.method === 'PUT').at(-1);
  assert.equal(wfSave.body.sandboxProfileId, 'java-msb');
  assert.equal(intervalsCreated, 0);
  const newCalls = app.router.calls.slice(callsBefore);
  assert.equal(newCalls.filter(c => c.method === 'GET' && /runner|probe|readiness|status/i.test(c.path)).length, 0, 'no machine status queries');

  // Wizard
  app.evaluate(`state.data.workflows=[];openSOPWizard();setSOPWizardStep(2)`);
  const wizSelect = app.document.querySelector('#sopCreateSandbox');
  chooseOption(wizSelect, 'java-msb');
  assert.equal(app.document.querySelector('#sopSandboxHint').textContent, MSB_HINT);
  const wizardCallsBefore = app.router.calls.length;
  chooseOption(wizSelect, 'msb-two');
  assert.equal(app.document.querySelector('#sopSandboxHint').textContent, MSB_HINT);
  assert.equal(app.router.calls.slice(wizardCallsBefore).filter(c => c.method === 'GET').length, 0);

  // Repo drawer
  const form = openDrawer(app, '');
  form.elements.repoUrl.value = 'https://git.example.com/group/msb-repo.git';
  form.elements.repoUrl.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  chooseOption(form.elements.preferredSandboxId, 'java-msb');
  assert.equal(app.document.querySelector('#repoPreferredSandboxHint').textContent, MSB_HINT);
  await submitRepoDrawer(app);
  const repoSave = app.router.calls.find(c => c.path === '/api/repositories' && (c.method === 'POST' || c.method === 'PUT'));
  assert.ok(repoSave, 'repository saved without ready machines');
  assert.equal(repoSave.body.preferredSandboxId, 'java-msb');
});

test('R1.1/R1.2/R4.2/AC-01/AC-02: wizard and settings save Microsandbox and reopen with correct echo, other fields kept', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);
  app.router.put('/api/workflows', call => ({ status: 200, body: { ...call.body, revision: (call.body.revision || 0) + 1 } }));

  // Wizard create with Microsandbox then reopen in settings.
  app.evaluate(`state.data.workflows=[];openSOPWizard()`);
  const form = app.document.querySelector('#sopCreateForm');
  form.elements.name.value = 'Micro LOOP';
  form.elements.description.value = 'Wizard desc';
  app.evaluate('setSOPWizardStep(2)');
  chooseOption(form.elements.sandboxProfileId, 'java-msb');
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(8);
  const createCall = app.router.calls.find(c => c.path === '/api/workflows' && c.method === 'PUT');
  assert.equal(createCall.body.sandboxProfileId, 'java-msb');
  assert.notEqual(createCall.body.shared, true);
  assert.equal(app.evaluate('state.workflow.sandboxProfileId'), 'java-msb');

  // Reopen settings and verify echo + label.
  app.evaluate(`state.data.workflows=[${JSON.stringify(app.evaluate('state.workflow'))}];renderWorkflowMeta()`);
  const wfSelect = app.document.querySelector('#workflowSandbox');
  assert.equal(wfSelect.value, 'java-msb');
  assert.match(wfSelect.selectedOptions[0].textContent, /Java 开发环境 · Microsandbox/);

  // Switch from Docker to Microsandbox in settings: other config unchanged.
  setLoopInSettings(app, loopFixture({ sandboxProfileId: 'project-docker', tags: ['a', 'b'], projectCredentialIds: [] }));
  chooseOption(wfSelect, 'java-msb');
  assert.equal(app.document.querySelector('#workflowSandboxHint').textContent, MSB_HINT);
  await app.evaluate('saveWorkflow()');
  const switchCall = app.router.calls.filter(c => c.path === '/api/workflows' && c.method === 'PUT').at(-1);
  assert.equal(switchCall.body.sandboxProfileId, 'java-msb');
  assert.equal(switchCall.body.name, 'FR002 LOOP');
  assert.equal(switchCall.body.description, '原始说明');
  assert.deepEqual(switchCall.body.tags, ['a', 'b']);
  assert.equal(switchCall.body.shared, false);
});

test('R1.3/R1.7/R4.2/AC-03/AC-15: repository preferred Microsandbox save, change, clear, reopen and independence', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);
  let storedRepo = null;
  app.router.post('/api/repositories', call => {
    storedRepo = { ...call.body, id: call.body.id || 'repo-pref-1' };
    return { status: 200, body: storedRepo };
  });
  app.router.put('/api/repositories', call => {
    storedRepo = { ...storedRepo, ...call.body };
    return { status: 200, body: storedRepo };
  });
  app.router.put('/api/projects', call => call.body);

  setLoopInSettings(app, loopFixture({ sandboxProfileId: 'java-msb' }));
  app.router.put('/api/workflows', call => ({ status: 200, body: { ...call.body, revision: (call.body.revision || 0) + 1 } }));

  // Create with preferred Microsandbox A.
  let form = openDrawer(app, '');
  form.elements.repoUrl.value = 'https://git.example.com/group/preferred.git';
  form.elements.repoUrl.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  chooseOption(form.elements.preferredSandboxId, 'java-msb');
  await submitRepoDrawer(app);
  assert.ok(storedRepo && storedRepo.preferredSandboxId === 'java-msb', JSON.stringify(storedRepo));
  app.evaluate(`state.data.repositories=[${JSON.stringify(storedRepo)}]`);

  // Reopen -> change to shared foreign Microsandbox B -> reopen -> clear -> reopen.
  form = openDrawer(app, storedRepo.id);
  assert.equal(form.elements.preferredSandboxId.value, 'java-msb');
  chooseOption(form.elements.preferredSandboxId, 'fe-msb');
  await submitRepoDrawer(app);
  assert.equal(storedRepo.preferredSandboxId, 'fe-msb');
  app.evaluate(`state.data.repositories=[${JSON.stringify(storedRepo)}]`);

  form = openDrawer(app, storedRepo.id);
  assert.equal(form.elements.preferredSandboxId.value, 'fe-msb');
  assert.equal(form.elements.preferredSandboxId.selectedOptions[0].textContent, '前端开发环境 · Microsandbox · 共享');
  chooseOption(form.elements.preferredSandboxId, '');
  await submitRepoDrawer(app);
  assert.equal(storedRepo.preferredSandboxId, '');
  app.evaluate(`state.data.repositories=[${JSON.stringify(storedRepo)}]`);
  form = openDrawer(app, storedRepo.id);
  assert.equal(form.elements.preferredSandboxId.value, '');
  assert.equal(form.elements.preferredSandboxId.selectedOptions[0].textContent, '跟随 LOOP 的设置');

  // Saving LOOP did not clobber repo preference and vice versa.
  await app.evaluate('saveWorkflow()');
  const wfAfter = app.evaluate('state.workflow.sandboxProfileId');
  assert.equal(wfAfter, 'java-msb');
  assert.equal(storedRepo.preferredSandboxId, '');
});

test('R2.1-R2.4/R2.7/R2.8/AC-07/AC-08: share confirmation strings, cancel writes nothing, confirm shares atomically and locally updates', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);
  app.router.put('/api/workflows', call => ({ status: 200, body: { ...call.body, revision: (call.body.revision || 0) + 1 } }));

  for (const sbId of ['java-msb', 'project-docker', 'native-box']) {
    // Scenario: shared LOOP switches to a private sandbox (R2.3), user cancels -> zero writes, edits kept.
    setLoopInSettings(app, loopFixture({ shared: false, sandboxProfileId: 'project-docker' }));
    // Make a shared workflow first: create shared with already-shared sandbox to avoid dialog, or directly seed shared=true with shared sandbox.
    const sharedSeed = loopFixture({ id: `shared-${sbId}`, shared: true, sandboxProfileId: 'fe-msb' });
    app.evaluate(`state.workflow=${JSON.stringify(sharedSeed)};renderAll()`);
    chooseOption(app.document.querySelector('#workflowSandbox'), sbId);
    const nameInput = app.document.querySelector('#workflowName');
    nameInput.value = `Edited for ${sbId}`;
    nameInput.dispatchEvent(new app.window.Event('input', { bubbles: true }));
    assert.equal(app.document.querySelector('#confirmModal').classList.contains('open'), false);

    const saving = app.evaluate('saveWorkflow()');
    await settle(4);
    const modal = app.document.querySelector('#confirmModal');
    assert.equal(modal.classList.contains('open'), true, `share dialog opens for ${sbId}`);
    assert.equal(app.document.querySelector('#confirmTitle').textContent, '确认共享沙箱');
    assert.equal(app.document.querySelector('#confirmMessage').textContent, '其他项目将可以使用该沙箱。');
    assert.equal(app.document.querySelector('#confirmOkBtn').textContent, '确认共享并保存');
    assert.equal(app.document.querySelector('#confirmCancelBtn').textContent, '取消');

    const beforeCancelPuts = putCounter(app);
    app.document.querySelector('#confirmCancelBtn').click();
    await saving;
    assert.equal(putCounter(app), beforeCancelPuts, 'cancel sends zero PUT requests');
    assert.equal(nameInput.value, `Edited for ${sbId}`, 'cancel keeps edited DOM input');
    assert.equal(app.evaluate('state.workflow.name'), `Edited for ${sbId}`, 'cancel keeps state.workflow edit');
    assert.equal(app.evaluate(`state.data.sandboxes.find(s=>s.id===${JSON.stringify(sbId)}).shared`), false, 'sandbox stays private');

    // Re-submit and confirm -> one PUT with confirmShareSandbox:true.
    const savingConfirmed = app.evaluate('saveWorkflow()');
    await settle(4);
    app.document.querySelector('#confirmOkBtn').click();
    const saved = await savingConfirmed;
    assert.equal(saved.shared, true);
    assert.equal(saved.sandboxProfileId, sbId);
    const puts = app.router.calls.filter(c => c.method === 'PUT' && c.path === '/api/workflows');
    const confirmedPut = puts.at(-1);
    assert.equal(confirmedPut.body.confirmShareSandbox, true);
    assert.equal(app.evaluate(`state.data.sandboxes.find(s=>s.id===${JSON.stringify(sbId)}).shared`), true, 'local sandbox marked shared after save');

    // Saving again with already-shared sandbox does NOT prompt again.
    app.evaluate(`state.workflow.name='Again';`);
    await app.evaluate('saveWorkflow()');
    assert.equal(app.document.querySelector('#confirmTitle').textContent !== '确认共享沙箱' || !modal.classList.contains('open'), true, 'already-shared sandbox does not re-prompt');
  }

  // Brand-new shared LOOP with private sandbox (R2.1) -> direct saveWorkflow unconfirmed must confirm first.
  app.evaluate(`state.workflow=${JSON.stringify(loopFixture({ id: 'brand-shared', revision: 0, shared: true, sandboxProfileId: 'java-msb' }))}`);
  const freshSave = app.evaluate('saveWorkflow()');
  await settle(4);
  assert.equal(app.document.querySelector('#confirmTitle').textContent, '确认共享沙箱');
  app.document.querySelector('#confirmOkBtn').click();
  await freshSave;

  // Shared LOOP with Auto (R2.7) -> saves directly with no dialog.
  app.evaluate(`state.workflow=${JSON.stringify(loopFixture({ id: 'auto-shared', shared: true, autoSelectSandbox: true, sandboxProfileId: '' }))}`);
  await app.evaluate('saveWorkflow()');
  assert.equal(app.document.querySelector('#confirmModal').classList.contains('open'), false);
});

test('R2.2/AC-07/AC-08: catalog toggleShare private->shared confirms sandbox share, cancel on either layer sends no PUT', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);
  const wf = loopFixture({ id: 'catalog-share-wf', shared: false, autoSelectSandbox: false, sandboxProfileId: 'java-msb' });
  app.router.get('/api/workflows/catalog-share-wf', () => ({ ...wf, shared: app.evaluate('state.data.workflows.find(w=>w.id==="catalog-share-wf")?.shared||false') }));
  app.router.put('/api/workflows', call => ({ ...call.body, shared: call.body.shared }));
  app.evaluate(`state.data.workflows=[${JSON.stringify(wf)}];state.workflow=null;state.workflowDirty=false;`);

  // Cancel on the sandbox share layer after confirming generic layer.
  let p = app.evaluate(`toggleShare('workflow','catalog-share-wf',true)`);
  await settle(4);
  app.document.querySelector('#confirmOkBtn').click(); // generic 共享 LOOP confirm
  await settle(4);
  assert.equal(app.document.querySelector('#confirmTitle').textContent, '确认共享沙箱');
  app.document.querySelector('#confirmCancelBtn').click();
  await p;
  assert.equal(putCounter(app), 0, 'cancel on sandbox share layer writes nothing');

  // Confirm both layers -> PUT carries confirmShareSandbox:true and shared:true.
  p = app.evaluate(`toggleShare('workflow','catalog-share-wf',true)`);
  await settle(4);
  app.document.querySelector('#confirmOkBtn').click();
  await settle(4);
  assert.equal(app.document.querySelector('#confirmTitle').textContent, '确认共享沙箱');
  assert.equal(app.document.querySelector('#confirmOkBtn').textContent, '确认共享并保存');
  app.document.querySelector('#confirmOkBtn').click();
  await p;
  const put = app.router.calls.find(c => c.method === 'PUT' && c.path === '/api/workflows');
  assert.ok(put, 'PUT sent after both confirms');
  assert.equal(put.body.shared, true);
  assert.equal(put.body.confirmShareSandbox, true);
});

test('R2.5/AC-09: no sandbox share permission error text is toasted and inputs preserved', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);
  app.router.put('/api/workflows', () => ({ status: 403, body: { error: '你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。' } }));
  setLoopInSettings(app, loopFixture({ shared: true, sandboxProfileId: 'java-msb' }));
  const p = app.evaluate('saveWorkflow().catch(e=>e)');
  await settle(4);
  app.document.querySelector('#confirmOkBtn').click();
  await p;
  assert.equal(app.document.querySelector('#toastContainer').textContent.includes('你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。'), true);
  assert.equal(app.document.querySelector('#workflowName').value, 'FR002 LOOP');
  assert.equal(app.evaluate('state.data.sandboxes.find(s=>s.id==="java-msb").shared'), false);
});

test('R3.1/R3.2/AC-13: invalid LOOP and repo references show disabled original ID and block saving until fixed', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  // Sandbox exists in catalog list as other-project private (unshared/unavailable), plus a deleted ID missing from list.
  const list = sandboxes();
  setupSandboxes(app, list);
  for (const invalidId of ['secret-msb', 'deleted-sandbox-99']) {
    // LOOP settings
    setLoopInSettings(app, loopFixture({ id: `inv-${invalidId}`, sandboxProfileId: invalidId, autoSelectSandbox: false }));
    const select = app.document.querySelector('#workflowSandbox');
    const opt = [...select.options].find(o => o.value === invalidId);
    assert.ok(opt, `invalid option retained for ${invalidId}`);
    assert.equal(opt.disabled, true);
    assert.equal(opt.textContent, `${UNAVAILABLE_PREFIX}${invalidId}`);
    assert.equal(select.value, invalidId);

    const nameInput = app.document.querySelector('#workflowName');
    nameInput.value = `Only rename ${invalidId}`;
    nameInput.dispatchEvent(new app.window.Event('input', { bubbles: true }));
    const beforePuts = putCounter(app);
    await app.evaluate('saveWorkflow().catch(()=>{})');
    assert.equal(putCounter(app), beforePuts, `unrepaired invalid LOOP reference must not PUT (${invalidId})`);

    // Repair to Auto -> saves.
    chooseOption(select, app.evaluate('SOP_AUTO_SANDBOX'));
    app.router.put('/api/workflows', call => ({ status: 200, body: { ...call.body, revision: 4 } }));
    await app.evaluate('saveWorkflow()');
    assert.equal(putCounter(app), beforePuts + 1);

    // Repository drawer with invalid preferredSandboxId.
    const repoId = `repo-inv-${invalidId}`;
    app.evaluate(`state.data.repositories=[{id:'${repoId}',projectId:'project-1',name:'InvRepo',repoUrl:'https://git.example.com/a/inv',webUrl:'https://git.example.com/a/inv',cloneUrl:'https://git.example.com/a/inv.git',provider:'https',preferredSandboxId:'${invalidId}'}]`);
    const form = openDrawer(app, repoId);
    const rSelect = form.elements.preferredSandboxId;
    const rOpt = [...rSelect.options].find(o => o.value === invalidId);
    assert.ok(rOpt, 'repo invalid option retained');
    assert.equal(rOpt.disabled, true, 'repo invalid option must be disabled');
    assert.equal(rOpt.textContent, `${UNAVAILABLE_PREFIX}${invalidId}`);
    assert.equal(rSelect.value, invalidId);

    form.elements.defaultBranch.value = 'branch-only-change';
    app.router.calls.length = 0;
    await submitRepoDrawer(app);
    assert.equal(app.router.calls.filter(c => c.path === '/api/repositories' && (c.method === 'POST' || c.method === 'PUT')).length, 0, 'unrepaired repo invalid preferred blocks PUT even when only branch changed');
    assert.equal(form.elements.defaultBranch.value, 'branch-only-change', 'repo inputs kept');
    assert.equal(app.evaluate(`document.querySelector('#repoDrawer').classList.contains('open')`), true, 'drawer stays open');

    // Repair to follow LOOP ("") -> saves with explicit empty preferredSandboxId.
    chooseOption(rSelect, '');
    app.router.put('/api/repositories', call => ({ status: 200, body: { ...call.body } }));
    await submitRepoDrawer(app);
    const repoPut = app.router.calls.find(c => c.path === '/api/repositories' && (c.method === 'POST' || c.method === 'PUT'));
    assert.ok(repoPut, 'repo save proceeds after repair');
    assert.equal(repoPut.body.preferredSandboxId, '');
  }
});

test('R3.5/AC-14: server rejects concurrent invalidation, UI keeps inputs, refreshes options with disabled original ID, allows save after fix', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);
  // Initially bound to foreign shared sandbox fe-msb.
  setLoopInSettings(app, loopFixture({ sandboxProfileId: 'fe-msb' }));
  const select = app.document.querySelector('#workflowSandbox');
  assert.equal(select.value, 'fe-msb');

  // User edits other fields; meanwhile fe-msb is unshared so it becomes invisible.
  const nameInput = app.document.querySelector('#workflowName');
  const descInput = app.document.querySelector('#workflowDescription');
  nameInput.value = '并发编辑名称保留';
  nameInput.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  descInput.value = '并发编辑说明保留';
  descInput.dispatchEvent(new app.window.Event('input', { bubbles: true }));

  const remaining = sandboxes().filter(s => s.id !== 'fe-msb');
  let failNextPut = true;
  app.router.put('/api/workflows', call => {
    if (failNextPut) {
      failNextPut = false;
      return { status: 400, body: { error: '所选运行沙箱不可用，请重新选择或选择由 Agent 选择', code: 'sandbox-reference-unavailable' } };
    }
    return { status: 200, body: { ...call.body, revision: (call.body.revision || 0) + 1 } };
  });
  app.router.get('/api/sandboxes', () => remaining);

  await app.evaluate('saveWorkflow().catch(e=>e)');
  assert.equal(app.router.calls.some(c => c.method === 'GET' && c.path === '/api/sandboxes'), true, 'refresh fetches GET /api/sandboxes');
  assert.equal(nameInput.value, '并发编辑名称保留', 'name input preserved after concurrent failure');
  assert.equal(descInput.value, '并发编辑说明保留', 'description input preserved after concurrent failure');
  const staleOpt = [...select.options].find(o => o.value === 'fe-msb');
  assert.ok(staleOpt, 'original ID option re-inserted');
  assert.equal(staleOpt.disabled, true);
  assert.equal(staleOpt.textContent, `${UNAVAILABLE_PREFIX}fe-msb`);
  assert.equal(select.value, 'fe-msb');
  assert.match(app.document.querySelector('#workflowSandboxHint').textContent, /重新选择/);

  // User repairs by selecting java-msb -> save succeeds.
  chooseOption(select, 'java-msb');
  await app.evaluate('saveWorkflow()');
  assert.equal(app.evaluate('state.workflow.sandboxProfileId'), 'java-msb');

  // Repository concurrent invalidation case.
  app.evaluate(`state.data.repositories=[{id:'repo-conc',projectId:'project-1',name:'ConcRepo',repoUrl:'https://git.example.com/a/conc',webUrl:'https://git.example.com/a/conc',cloneUrl:'https://git.example.com/a/conc.git',provider:'https',preferredSandboxId:'msb-two'}]`);
  const form = openDrawer(app, 'repo-conc');
  const rSelect = form.elements.preferredSandboxId;
  form.elements.defaultBranch.value = 'feature/keep-me';
  let repoFail = true;
  app.router.put('/api/repositories', call => {
    if (repoFail) {
      repoFail = false;
      return { status: 400, body: { error: '所选首选沙箱不可用', code: 'sandbox-reference-unavailable' } };
    }
    return { status: 200, body: { ...call.body, id: 'repo-conc' } };
  });
  app.router.get('/api/sandboxes', () => sandboxes().filter(s => s.id !== 'msb-two'));
  await submitRepoDrawer(app);
  assert.equal(form.elements.defaultBranch.value, 'feature/keep-me', 'repo branch input preserved');
  assert.equal(app.evaluate(`document.querySelector('#repoDrawer').classList.contains('open')`), true, 'repo drawer stays open');
  const repoStaleOpt = [...rSelect.options].find(o => o.value === 'msb-two');
  assert.ok(repoStaleOpt && repoStaleOpt.disabled, 'repo stale disabled option rendered');
  assert.equal(repoStaleOpt.textContent, `${UNAVAILABLE_PREFIX}msb-two`);
  assert.match(app.document.querySelector('#repoPreferredSandboxHint').textContent, /重新选择/);

  chooseOption(rSelect, '');
  await submitRepoDrawer(app);
  assert.equal(app.evaluate(`document.querySelector('#repoDrawer').classList.contains('open')`), false, 'drawer closes after repaired save');
});

test('Review P1: publish and preflight save-draft stop cleanly when sandbox share is cancelled or reference invalid', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  setupSandboxes(app);
  app.router.put('/api/workflows', call => ({ status: 200, body: { ...call.body, revision: (call.body.revision || 0) + 1 } }));
  app.router.post(/\/api\/workflows\/[^/]+\/publish$/, call => ({ status: 200, body: { ...call.body, status: 'published', version: 2 } }));
  const publishCalls = () => app.router.calls.filter(c => c.method === 'POST' && /\/api\/workflows\/[^/]+\/publish$/.test(c.path));

  // 1. Shared LOOP save triggers share dialog; cancelling inside publishWorkflow must NOT publish or overwrite draft.
  setLoopInSettings(app, loopFixture({ shared: true, sandboxProfileId: 'java-msb' }));
  app.evaluate('state.workflowDirty=true');
  const nameInput = app.document.querySelector('#workflowName');
  nameInput.value = '未保存草稿标题';
  nameInput.dispatchEvent(new app.window.Event('input', { bubbles: true }));

  let publishing = app.evaluate('publishWorkflow()');
  await settle(4);
  assert.equal(app.document.querySelector('#confirmTitle').textContent, '确认共享沙箱');
  app.document.querySelector('#confirmCancelBtn').click();
  await publishing;
  await settle(4);
  assert.equal(putCounter(app), 0, 'cancelled publish must not PUT workflow');
  assert.equal(publishCalls().length, 0, 'cancelled publish must NOT call publish endpoint');
  assert.equal(app.evaluate('state.workflowDirty'), true, 'unsaved draft flag kept');
  assert.equal(nameInput.value, '未保存草稿标题', 'DOM draft edit not overwritten');

  // 2. Invalid local sandbox reference blocks publishWorkflow before any write.
  setLoopInSettings(app, loopFixture({ shared: false, sandboxProfileId: 'secret-msb' }));
  app.evaluate('state.workflowDirty=true');
  await app.evaluate('publishWorkflow()');
  await settle(4);
  assert.equal(putCounter(app), 0, 'invalid reference must not PUT workflow during publish');
  assert.equal(publishCalls().length, 0, 'invalid reference must NOT publish old definition');
  assert.equal(app.evaluate('state.workflowDirty'), true);

  // 3. Valid workflow publish still saves and publishes (positive control).
  setLoopInSettings(app, loopFixture({ shared: false, sandboxProfileId: 'java-msb' }));
  app.evaluate('state.workflowDirty=true');
  app.router.post(/\/api\/workflows\/[^/]+\/publish$/, () => ({ status: 200, body: { ...loopFixture({ shared: false, sandboxProfileId: 'java-msb' }), status: 'published', version: 2, revision: 6 } }));
  await app.evaluate('publishWorkflow()');
  await settle(4);
  assert.equal(publishCalls().length, 1, 'valid draft still publishes');

  // 4. Preflight "save draft then prepare run" button must not invoke onSaved when share dialog is cancelled.
  app.evaluate(`
    globalThis.__preflightHost=document.createElement('div');
    document.body.appendChild(__preflightHost);
    globalThis.__onSavedCalls=[];
    window.__preflightDone=null;
    globalThis.__preflightDone=renderWorkflowStartPreflight(__preflightHost, state.workflow, {
      draft:true,
      onSaved:(saved)=>{ globalThis.__onSavedCalls.push(saved); },
    });
  `);
  await settle(6);
  app.evaluate(`state.workflow.shared=true;state.workflow.sandboxProfileId='msb-two';state.data.sandboxes.find(s=>s.id==='msb-two').shared=false;`);
  const saveBtn = app.document.querySelector('[data-check-save]');
  assert.ok(saveBtn, 'draft preflight save button rendered');
  // Trigger the button click and then cancel its share confirmation dialog.
  saveBtn.click();
  await settle(4);
  assert.equal(app.document.querySelector('#confirmTitle').textContent, '确认共享沙箱');
  app.document.querySelector('#confirmCancelBtn').click();
  await settle(6);
  assert.equal(app.evaluate('globalThis.__onSavedCalls.length'), 0, 'onSaved must NOT fire when draft save was cancelled');
  assert.equal(saveBtn.disabled, false, 'save button re-enabled so user can retry');
});
