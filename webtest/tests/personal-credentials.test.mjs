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

test('personal settings require opt-in, preserve blank values, revoke old grants and delete by version', async t => {
  const app = await loadApp();
  t.after(app.close);
  const { document, router, window } = app;
  const url = '/api/users/1/personal-credentials';
  const target = { projectName: 'Project', projectId: 'demo', name: 'Build', workflowId: 'build', revision: 1, scope: 'first', bindings: [mapping] };
  let credentials = [];
  router.get(url, () => ({ credentials, targets: [target] }));
  router.put(url, ({ body }) => {
    credentials = [{ name: body.name, fields: Object.keys(body.fields), scopes: body.scopes, version: 'saved' }];
    return credentials[0];
  });
  app.evaluate(`state.currentUser={...state.data.users[0],id:1,isGuest:false};
    state.data.users[0]=state.currentUser;renderPersonalSettings();`);
  const section = document.querySelector('[data-personal-credentials]');
  section.open = true;
  await settle(4);
  const find = selector => section.querySelector(selector);
  const submit = () => find('form').dispatchEvent(new window.Event('submit', { cancelable: true }));
  find('[data-create]').click();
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
  find('[data-edit]').click();
  assert.equal(find('[type=checkbox]').checked, true);
  assert.equal(find('[name=secret]').value, '');
  target.scope = 'second';
  target.revision++;
  find('[data-cancel]').click();
  await settle(4);
  find('[data-edit]').click();
  assert.equal(find('[type=checkbox]').checked, false);
  assert.match(section.textContent, /撤销旧版本/);
  submit();
  await settle(4);
  assert.deepEqual(last(), { name: 'registry', version: 'saved', fields: { token: null }, scopes: [] });
  router.delete(url + '/registry', () => { credentials = []; }, 204);
  find('[data-edit]').click();
  find('[data-delete]').click();
  document.querySelector('#confirmOkBtn').click();
  await settle(4);
  assert.equal(find('[data-edit]'), null);
});
