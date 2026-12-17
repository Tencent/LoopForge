import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const mapping = { group: 'registry', field: 'token', variable: 'REGISTRY_TOKEN' };

test('LOOP settings save only field references and can remove the last binding', async t => {
  const app = await loadApp({ routes: [{ path: '/api/projects/project-1/credentials', body: { credentials: [] } }] });
  t.after(app.close);
  await app.evaluate(`state.currentView = 'flow';
    state.workflow = { ...state.data.workflows[0] };
    renderWorkflowProjectCredentials(state.workflow);`);
  const host = app.document.querySelector('[data-personal-bindings]');
  host.querySelector('[data-add-binding]').click();
  const inputs = [...host.querySelectorAll('input')];
  assert.equal(inputs.length, 3);
  inputs.forEach((input, index) => {
    input.value = Object.values(mapping)[index];
    input.dispatchEvent(new app.window.Event('input'));
  });
  const bindings = () => JSON.parse(app.evaluate('JSON.stringify(state.workflow.personalCredentialEnv)'));
  assert.deepEqual(bindings(), [mapping]);
  assert.equal(app.evaluate('state.workflowDirty'), true);
  host.querySelector('.personal-fields button').click();
  assert.deepEqual(bindings(), []);
});

test('personal credentials require opt-in, preserve blank values, revoke old grants and delete by version', async t => {
  const app = await loadApp();
  t.after(app.close);
  const { document, router, window } = app;
  const url = '/api/users/user-1/personal-credentials';
  const target = { projectName: 'Project', projectId: 'demo', name: 'Build', workflowId: 'build', revision: 1, scope: 'first', bindings: [mapping] };
  let credentials = [];
  router.get(url, () => ({ credentials, targets: [target] }));
  router.put(url, ({ body }) => {
    credentials = [{ name: body.name, fields: Object.keys(body.fields), scopes: body.scopes, version: 'saved' }];
    return credentials[0];
  });
  router.get('/api/projects/project-1/credentials', { credentials: [], canManage: true });
  app.evaluate("state.currentView='projectCredentials';loadProjectCredentialsPage()");
  const section = document.querySelector('#personalCredentialsContent');
  await settle(4);
  const find = selector => section.querySelector(selector);
  const submit = () => find('form').dispatchEvent(new window.Event('submit', { cancelable: true }));
  assert.match(section.textContent, /还没有个人凭据/);
  document.querySelector('#newPersonalCredential').click();
  find('[name=group]').value = 'registry';
  find('[name=group]').dispatchEvent(new window.Event('input'));
  find('[name=field]').value = 'token';
  find('[name=secret]').value = 'test-only-value';
  assert.match(section.textContent, /registry.token → REGISTRY_TOKEN/);
  assert.equal(find('[type=checkbox]').checked, false);
  find('[type=checkbox]').click();
  submit();
  await settle(4);
  const last = () => router.calls.filter(c => c.method === 'PUT' && c.path === url).at(-1).body;
  assert.deepEqual(last(), { name: 'registry', fields: { token: 'test-only-value' }, scopes: ['first'] });
  assert.doesNotMatch(section.innerHTML, /test-only-value/);
  assert.equal(find('.project-credential-variables code').textContent, mapping.variable);
  find('[data-edit-credential]').click();
  assert.equal(find('[type=checkbox]').checked, true);
  assert.equal(find('[name=secret]').value, '');
  target.scope = 'second';
  target.revision++;
  find('[data-cancel]').click();
  await settle(4);
  find('[data-edit-credential]').click();
  assert.equal(find('[type=checkbox]').checked, false);
  assert.match(section.textContent, /撤销旧版本/);
  submit();
  await settle(4);
  assert.deepEqual(last(), { name: 'registry', version: 'saved', fields: { token: null }, scopes: [] });
  router.delete(url + '/registry', () => { credentials = []; }, 204);
  find('[data-edit-credential]').click();
  find('[data-delete-credential]').click();
  document.querySelector('#confirmOkBtn').click();
  await settle(4);
  assert.equal(find('[data-edit-credential]'), null);
  assert.equal(document.querySelector('#newPersonalCredential').hidden, false);
});

test('the Credentials page lists personal grants below project credentials with independent permissions', async t => {
  const project = { name: 'Shared mirror', kind: 'token', variables: ['MIRROR_TOKEN'] };
  const personal = { name: 'registry', fields: ['token'], scopes: ['allowed'] };
  const bindings = [mapping, { ...mapping, group: 'other', variable: 'OTHER_TOKEN' }];
  const app = await loadApp({ hash: 'projectCredentials', routes: [
    { path: '/api/projects/project-1/credentials', body: { credentials: [project], canManage: false } },
    { path: '/api/users/user-1/personal-credentials', body: { credentials: [personal], targets: [
      { scope: 'allowed', bindings },
      { scope: 'other', bindings: [{ ...mapping, variable: 'UNGRANTED_TOKEN' }] },
    ] } },
  ] });
  t.after(app.close);
  const { document } = app;
  const page = document.querySelector('#projectCredentialsView');
  assert.deepEqual([...page.querySelectorAll('.project-credential-panel-head h2')].map(h => h.textContent.trim()),
    ['项目凭据 1', '个人凭据 1']);
  assert.deepEqual([...page.querySelectorAll('.heading-actions button')].map(b => b.textContent.trim()),
    ['新增个人凭据', '新增项目凭据']);
  assert.equal(page.querySelector('#newProjectCredential').hidden, true);
  assert.equal(page.querySelector('#newPersonalCredential').hidden, false);
  assert.equal(page.querySelector('#projectCredentialsContent [data-edit-credential]'), null);
  assert.ok(page.querySelector('#personalCredentialsContent [data-edit-credential]'));
  assert.deepEqual([...page.querySelectorAll('code')].map(c => c.textContent), ['MIRROR_TOKEN', 'REGISTRY_TOKEN']);
  app.evaluate("state.projectFilter='';loadProjectCredentialsPage()");
  await settle();
  assert.match(page.textContent, /请先选择一个项目/);
  assert.equal(page.querySelector('#newPersonalCredential').hidden, false);
  page.querySelector('#newPersonalCredential').click();
  page.querySelector('[name=secret]').value = 'example-only';
  app.evaluate('closeProjectCredentialsPage()');
  assert.equal(page.querySelector('input'), null);
  assert.equal(page.querySelector('#newPersonalCredential').onclick, null);
});

test('a late personal response cannot replace the project editor or reopen a closed view', async t => {
  let finish;
  const pending = new Promise(resolve => { finish = resolve; });
  const app = await loadApp({ hash: 'projectCredentials', routes: [
    { path: '/api/projects/project-1/credentials', body: { credentials: [], canManage: true } },
    { path: '/api/users/user-1/personal-credentials', body: () => pending },
  ] });
  t.after(app.close);
  const page = app.document.querySelector('#projectCredentialsView');
  page.querySelector('#newProjectCredential').click();
  finish({ credentials: [], targets: [] });
  await settle();
  assert.ok(page.querySelector('#projectCredentialsContent form'));
  assert.equal(page.querySelector('#personalCredentialsContent').childElementCount, 0);
  assert.equal(page.querySelector('#newPersonalCredential').hidden, true);
});
