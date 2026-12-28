import test from 'node:test';
import assert from 'node:assert/strict';
import { chooseOption, loadApp, settle } from '../lib/load-app.mjs';

function openNewSandbox(app) {
  app.evaluate(`state.assetType='sandboxes';state.selectedAsset='__new__';renderAssets()`);
  return app.document.querySelector('#assetForm');
}

// AC-01 / AC-02 / AC-03 / AC-05（前端侧）：Microsandbox 表单、受限开关隐藏且
// 不提交、毫核换算与回显、列表展示驱动与 Dockerfile 行数。
test('microsandbox form hides restricted switches, converts CPU to millicores and lists the driver', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.put(/^\/api\/sandboxes$/, (call) => ({ status: 200, body: call.body }));
  const form = openNewSandbox(app);
  assert.deepEqual(
    [...form.elements.driver.options].map((o) => [o.value, o.textContent]),
    [['docker', 'Docker'], ['microsandbox', 'Microsandbox'], ['native', '系统轻量隔离']],
  );
  chooseOption(form.elements.driver, 'microsandbox');
  const buildCard = form.querySelector('section[data-sandbox-drivers="docker microsandbox"]');
  assert.equal(buildCard.hidden, false, 'the shared build card stays visible for microsandbox');
  assert.match(form.textContent, /KVM/);
  assert.equal(app.router.calls.some((c) => c.path.includes('probe') || c.method !== 'GET'), false, 'no machine probe requests');
  for (const name of ['privileged', 'readOnlyRootFS']) {
    const toggle = form.elements[name];
    assert.equal(toggle.closest('[data-sandbox-drivers]').hidden, true, `${name} section hidden`);
    assert.equal(toggle.disabled, true, `${name} disabled`);
  }
  const cache = form.elements.dependencyCache;
  assert.equal(cache.disabled, false, 'the cache toggle stays independent of the restricted switches');

  form.elements.id.value = 'msb-new';
  form.elements.name.value = 'MSB box';
  form.elements.dockerfileContent.value = 'FROM alpine:3.20\nRUN true\n';
  form.elements.cpuCores.value = '1.5';
  form.elements.memoryMiB.value = '256';
  form.elements.dependencyCache.checked = true;
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(3);
  const saved = app.router.calls.find((c) => c.path === '/api/sandboxes' && c.method === 'PUT').body;
  assert.equal(saved.driver, 'microsandbox');
  assert.equal('privileged' in saved, false, 'microsandbox must not submit privileged');
  assert.equal('readOnlyRootFS' in saved, false, 'microsandbox must not submit readOnlyRootFS');
  assert.equal(saved.cpuMillicores, 1500);
  assert.equal(saved.memoryMiB, 256);
  assert.equal(saved.dependencyCache, true);

  // AC-05：回显 0.5 核；AC-01：列表显示驱动与行数。
  app.evaluate(`state.assetDetailKey='';renderAssets()`);
  const form2 = app.document.querySelector('#assetForm');
  assert.equal(form2.elements.driver.value, 'microsandbox');
  assert.equal(form2.elements.cpuCores.value, '1.5');
  assert.equal(form2.elements.memoryMiB.value, '256');
  chooseOption(form2.elements.driver, 'microsandbox');
  app.evaluate(`renderAssetGrid()`);
  const list = app.document.querySelector('#assetList').textContent;
  assert.match(list, /Microsandbox/);
  assert.match(list, /Dockerfile 2 行/);
});

// AC-11（前端）：驱动分区输入留在 DOM，未保存往返保留临时输入；
// Microsandbox → 系统轻量隔离在保存前确认丢失风险，取消则不提交。
test('driver switching keeps unsaved input and confirms the microsandbox-to-native loss', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.put(/^\/api\/sandboxes$/, (call) => ({ status: 200, body: call.body }));
  const form = openNewSandbox(app);
  form.elements.dockerfileContent.value = 'FROM node:22\nCOPY . /app\n';
  form.elements.cpuCores.value = '0.5';
  chooseOption(form.elements.driver, 'native');
  assert.equal(form.elements.dockerfileContent.disabled, true);
  chooseOption(form.elements.driver, 'docker');
  assert.equal(form.elements.dockerfileContent.disabled, false);
  assert.equal(form.elements.dockerfileContent.value, 'FROM node:22\nCOPY . /app\n', 'unsaved input survives the round trip');
  assert.equal(form.elements.cpuCores.value, '0.5');

  // 未保存往返（docker → microsandbox → docker）同样保留输入。
  chooseOption(form.elements.driver, 'microsandbox');
  form.elements.toolchain.value = 'Go 1.22';
  chooseOption(form.elements.driver, 'docker');
  assert.equal(form.elements.toolchain.value, 'Go 1.22');

  // Microsandbox → 系统轻量隔离：确认对话框，取消不提交，确认后清理不适用字段。
  app.evaluate(`state.data.sandboxes.push({id:'msb-rt',name:'MSB RT',projectId:'project-1',driver:'microsandbox',dockerfile:{content:'FROM x'},cpuMillicores:1500,dependencyCache:true});openAssetDetail('msb-rt')`);
  const msbForm = app.document.querySelector('#assetForm');
  chooseOption(msbForm.elements.driver, 'native');
  let confirmed = false;
  app.evaluate(`afConfirm=async()=>false`);
  msbForm.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(2);
  assert.equal(app.router.calls.some((c) => c.path === '/api/sandboxes' && c.method === 'PUT'), false, 'cancel keeps the drawer open without saving');
  app.evaluate(`afConfirm=async(op)=>{window.__confirmSeen=op;return true}`);
  msbForm.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(3);
  const saved = app.router.calls.find((c) => c.path === '/api/sandboxes' && c.method === 'PUT').body;
  assert.ok(confirmed || app.evaluate('!!window.__confirmSeen'), 'the loss-risk dialog was shown');
  assert.equal(saved.driver, 'native');
  assert.equal('dockerfile' in saved, false, 'native saves must not carry a dockerfile');
  assert.equal('dependencyCache' in saved, false);
  assert.equal('cpuMillicores' in saved, false);
});

// AC-13（前端）：影响确认两条路径——取消不重发，确认携带 acknowledgeReferences。
test('referenced sandbox saves ask for impact confirmation', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get(/^\/api\/sandboxes\/references/, () => ({ status: 200, body: { loops: [{ id: 'flow-1', name: 'Delivery Flow' }], scheduleJobs: [], repositories: [], total: 1 } }));
  let putCount = 0;
  app.router.put(/^\/api\/sandboxes$/, (call) => {
    putCount += 1;
    if (!call.body.acknowledgeReferences) return { status: 409, body: { error: '需要确认影响范围', code: 'sandbox-references-impact', impact: { loops: 1, scheduleJobs: 0, repositories: 0, total: 1 } } };
    return { status: 200, body: call.body };
  });
  app.evaluate(`state.assetType='sandboxes';openAssetDetail('sandbox-1')`);
  const form = app.document.querySelector('#assetForm');
  form.elements.dockerfileContent.value = 'FROM node:22\nRUN make\n';
  app.evaluate(`afConfirm=async()=>false`);
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const firstCalls = putCount;
  assert.equal(firstCalls, 1, 'cancel does not resend');
  assert.equal(app.router.calls.filter((c) => c.method === 'GET' && c.path === '/api/sandboxes/references').length >= 1, true, 'the impact list is fetched');

  app.evaluate(`afConfirm=async()=>true`);
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const resent = app.router.calls.filter((c) => c.path === '/api/sandboxes' && c.method === 'PUT');
  assert.equal(resent.length, 3, 'the acknowledged save is resent once more');
  assert.equal(resent[2].body.acknowledgeReferences, true);
  assert.equal(resent[2].body.dockerfile.content, 'FROM node:22\nRUN make\n', 'the acknowledged save carries the edited value');
});

// AC-14（前端）：缓存开关独立于特权与只读开关，docker 分区可独立提交。
test('dependency cache toggle is independent of the restricted switches', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.put(/^\/api\/sandboxes$/, (call) => ({ status: 200, body: call.body }));
  const form = openNewSandbox(app);
  chooseOption(form.elements.driver, 'docker');
  form.elements.id.value = 'cache-box';
  form.elements.name.value = 'Cache box';
  form.elements.dockerfileContent.value = 'FROM alpine:3.20\n';
  form.elements.readOnlyRootFS.checked = true;
  form.elements.privileged.checked = true;
  form.elements.dependencyCache.checked = true;
  assert.equal(form.elements.dependencyCache.disabled, false, 'no interlock forces the cache off');
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(3);
  const saved = app.router.calls.find((c) => c.path === '/api/sandboxes' && c.method === 'PUT').body;
  assert.equal(saved.dependencyCache, true);
  assert.equal(saved.readOnlyRootFS, true);
  assert.equal(saved.privileged, true);
});
