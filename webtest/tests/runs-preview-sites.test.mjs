import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('the preview toolbar switches gateway sites and restores the saved site backend in a new session', async t => {
  const app = await loadApp();
  t.after(app.close);
  const runId = 'run-preview-sites';
  const api = '/api/runs/' + runId + '/preview';
  const siteBackends = {};
  const preview = () => ({id:'pv-test', status:'ready', repositorySites:true, siteSearchMin:5, siteBackends});
  let sessionCount = 0;
  const origin = 'https://preview.example';
  const sessionRoot = () => origin + '/preview/' + String(sessionCount).padStart(32, '0') + '/';
  const siteURL = id => sessionRoot() + '_loopforge-sites/' + id + '/';
  app.router.get(api, () => preview());
  app.router.post(api + '/session', () => {
    sessionCount++;
    return {id:'ps-test', previewId:'pv-test', url:sessionRoot()};
  });
  app.router.put(api + '/sites/3/backend', ({body}) => {
    siteBackends['_loopforge-sites/3'] = body.backendUrl;
    return {preview:preview()};
  });
  const query = s => app.document.querySelector(s);
  const frame = () => query('[data-preview-frame]');
  const backend = () => query('[data-preview-backend-edit]');
  const menu = () => query('[data-preview-site-menu]');
  const sites = ['1', '3', '4', '5', '6'];
  const names = ['Storefront', 'Admin', 'Docs', 'Portal', 'Console'];

  async function reopen() {
    await app.evaluate("state.activeRun={id:'run-preview-sites',workflowSnapshot:{preview:{enabled:true,kind:'static'}}};" +
      "state.runPreview=null;$('#runDetail').dataset.runId='run-preview-sites';" +
      "$('#runDetail').innerHTML='<div data-run-pane=\"preview\"></div>';loadRunPreview('run-preview-sites')");
    app.window.dispatchEvent(new app.window.MessageEvent('message', {
      source:frame().contentWindow,
      origin,
      data:{type:'loopforge:preview-sites', sites:sites.map((id, i)=>({name:names[i],href:siteURL(id)}))}
    }));
    assert.equal(frame().getAttribute('src'), siteURL('1'));
    assert.equal(menu().textContent.trim(), 'Storefront');
  }

  function chooseAdmin() {
    menu().click();
    assert.ok(query('.run-preview-site-popover input[type="search"]'), 'five sites show the search field');
    const admin = [...app.document.querySelectorAll('.run-preview-site-popover [role="option"]')]
      .find(option => option.textContent.trim() === 'Admin');
    assert.ok(admin);
    admin.click();
    assert.equal(menu().textContent.trim(), 'Admin');
    assert.equal(frame().getAttribute('src'), siteURL('3'));
  }

  await reopen();
  chooseAdmin();
  app.evaluate("window.afPrompt=async options=>{window.lastPreviewPrompt=options;return 'https://admin-api.example';}");
  backend().click();
  await settle();
  assert.equal(app.evaluate('window.lastPreviewPrompt.title'), '站点后端 · Admin');
  assert.equal(backend().title, 'https://admin-api.example');
  assert.equal(frame().getAttribute('src'), siteURL('3'));
  const writes = app.router.calls.filter(call => call.method === 'PUT' && call.path.startsWith(api));
  assert.deepEqual(writes.map(({path, body})=>({path, body})), [
    {path:api+'/sites/3/backend', body:{backendUrl:'https://admin-api.example'}}
  ]);

  await reopen();
  assert.equal(sessionCount, 2);
  assert.notEqual(backend().title, 'https://admin-api.example');
  chooseAdmin();
  assert.equal(backend().title, 'https://admin-api.example');
});
