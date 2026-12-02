import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

const USER = 8;
const repo = {
  id: 'repo-gh', projectId: 'project-1', name: 'acme-api', provider: 'github',
  gongfengProjectId: 'github:Acme/API', webUrl: 'https://github.com/Acme/API',
  defaultBranch: 'main', integrateBranch: 'develop',
};
const SELECTIONS = `/api/users/${USER}/git-repository-accounts`;
const CREDENTIALS = `/api/users/${USER}/git-http-credentials`;
const ACCOUNTS = [
  { id: 'acc-1', name: 'GitHub · alice', host: 'github.com', active: true, authKind: 'oauth' },
  { id: 'acc-2', name: 'GitHub · alice-corp', host: 'github.com', authKind: 'token' },
  { id: 'gl-1', name: '公司 GitLab', host: 'gitlab.example.com' },
];
const SELECTION_ROW = {
  host: 'github.com', repoPath: 'acme/api', credentialId: 'acc-2', updatedAt: '2026-12-03T08:00:00Z',
};

// openRepoAccounts lands on the repository tab of 项目配置 as a read-only member,
// which is the case that must still be able to pick a personal account.
async function openRepoAccounts(t, { accounts = ACCOUNTS, selections = [SELECTION_ROW] } = {}) {
  const app = await loadApp();
  t.after(app.close);
  app.router.get(CREDENTIALS, () => accounts);
  app.router.get(SELECTIONS, () => selections);
  app.evaluate(`
    state.authRequired=true;
    state.currentUser={...state.data.users[0],id:${USER},isGuest:false,loginName:'alice'};
    state.data.users=[{id:${USER},loginName:'alice'},{id:2,loginName:'owner'}];
    state.data.repositories=[${JSON.stringify(repo)}];
    Object.assign(state.data.projects[0],{ownerId:2,members:[{userId:${USER},role:'viewer'}]});
    switchView('projects');
    openProjectAdminDetail('project-1','repos');
  `);
  await settle(4);
  return app;
}

async function openDialog(app) {
  app.document.querySelector('[data-repo-account="repo-gh"]').click();
  await settle(6);
  return app.document.querySelector('#repoAccountDialog');
}

const radios = (dialog) => [...dialog.querySelectorAll('input[name="repoAccount"]')];
const checkedId = (dialog) => dialog.querySelector('input[name="repoAccount"]:checked')?.value;
const errorText = (dialog) => dialog.querySelector('[data-repo-account-error]');
const actionLabels = (dialog) => [...dialog.querySelectorAll('[data-repo-account-actions] button')].map(b => b.textContent);
const toasts = (app) => [...app.document.querySelectorAll('#toastContainer .toast-item')]
  .map(item => [item.className, item.querySelector('.toast-item-msg')?.textContent || '']);

test('a read-only member picks a personal GitHub account per repository', async (t) => {
  const app = await openRepoAccounts(t);
  const button = app.document.querySelector('[data-repo-account="repo-gh"]');
  assert.ok(button, 'the repository card offers 我的账号');
  assert.equal(button.textContent, '我的账号');
  assert.equal(button.disabled, false, 'read-only project settings keep the personal entry usable');

  const dialog = await openDialog(app);
  assert.ok(dialog.open);
  assert.match(dialog.querySelector('[data-repo-account-repo]').textContent, /acme\/api/);
  // Only the user's own github.com accounts are offered, plus 跟随当前账号.
  assert.deepEqual(radios(dialog).map(input => input.value), ['', 'acc-1', 'acc-2']);
  assert.match(dialog.querySelector('input[value=""]').closest('label').textContent, /跟随当前账号（GitHub · alice）/);
  assert.equal(checkedId(dialog), 'acc-2', 'the saved selection for the repository is preselected');
  assert.equal(dialog.querySelector('[data-repo-account-save]').disabled, false);

  let saved = null;
  app.router.put(SELECTIONS, ({ body }) => {
    saved = body;
    return { host: 'github.com', repoPath: 'acme/api', selection: SELECTION_ROW };
  });
  dialog.querySelector('[data-repo-account-save]').click();
  await settle(6);
  assert.deepEqual(saved, { repositoryId: 'repo-gh', credentialId: 'acc-2' }, 'repoPath stays server-side');
  assert.equal(dialog.open, false);
  assert.deepEqual(toasts(app).at(-1), ['toast-item toast-ok', '已保存']);
  assert.equal(app.evaluate(`repoAccountSelection('acme/api').credentialId`), 'acc-2');

  // Choosing 跟随当前账号 sends an empty credentialId and drops the cache row.
  let followBody = null;
  app.router.put(SELECTIONS, ({ body }) => {
    followBody = body;
    return { host: 'github.com', repoPath: 'acme/api', selection: null };
  });
  const reopened = await openDialog(app);
  const follow = reopened.querySelector('input[value=""]');
  follow.checked = true;
  follow.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  reopened.querySelector('[data-repo-account-save]').click();
  await settle(6);
  assert.equal(followBody.credentialId, '');
  assert.equal(reopened.open, false);
  assert.equal(app.evaluate(`repoAccountSelection('acme/api')`), null);

  // A stored credential that is no longer in the account list falls back to 跟随当前账号.
  const orphan = await openRepoAccounts(t, {
    selections: [{ host: 'github.com', repoPath: 'acme/api', credentialId: 'deleted-account' }],
  });
  const orphanDialog = await openDialog(orphan);
  assert.equal(checkedId(orphanDialog), '', 'a deleted credential is shown as 跟随当前账号');
});

test('the account list reports read failures and offers a retry', async (t) => {
  const app = await openRepoAccounts(t);
  let fail = { status: 403, body: { error: '只能管理当前登录用户的 Git 访问令牌' } };
  app.router.get(SELECTIONS, () => fail);
  const dialog = await openDialog(app);
  assert.match(errorText(dialog).textContent, /只能管理当前登录用户的 Git 访问令牌/);
  assert.deepEqual(radios(dialog).map(input => input.disabled), [true, true, true]);
  assert.equal(dialog.querySelector('[data-repo-account-save]').disabled, true);
  assert.deepEqual(actionLabels(dialog), ['重试']);

  fail = [SELECTION_ROW];
  dialog.querySelector('[data-repo-account-actions] button').click();
  await settle(6);
  assert.equal(errorText(dialog).hidden, true);
  assert.deepEqual(radios(dialog).map(input => input.disabled), [false, false, false]);
  assert.equal(checkedId(dialog), 'acc-2');
  assert.deepEqual(actionLabels(dialog), []);

  // An instance without the route cannot offer the selection at all.
  app.router.get(SELECTIONS, { status: 404, body: { error: '404 page not found' } });
  dialog.querySelector('[data-repo-account-close]').click();
  await settle(2);
  const unavailable = await openDialog(app);
  assert.match(errorText(unavailable).textContent, /暂不可用，请刷新页面/);
  assert.equal(unavailable.querySelector('[data-repo-account-save]').disabled, true);
});

test('saving reports every contract code without closing the dialog', async (t) => {
  const app = await openRepoAccounts(t);
  let reply = null;
  app.router.put(SELECTIONS, () => reply);
  const saveAndRead = async () => {
    const dialog = await openDialog(app);
    dialog.querySelector('[data-repo-account-save]').click();
    await settle(6);
    const result = {
      open: dialog.open,
      text: errorText(dialog).textContent,
      actions: actionLabels(dialog),
      checked: checkedId(dialog),
    };
    dialog.querySelector('[data-repo-account-close]').click();
    await settle(2);
    return result;
  };

  reply = { status: 400, body: { error: 'unexpected EOF' } };
  let result = await saveAndRead();
  assert.equal(result.open, true);
  assert.equal(result.text, 'unexpected EOF');
  assert.deepEqual(result.actions, []);

  reply = { status: 400, body: { error: '本期只支持为 GitHub 仓库指定账号', code: 'not_github' } };
  result = await saveAndRead();
  assert.equal(result.text, '本期只支持为 GitHub 仓库指定账号');

  reply = { status: 403, body: { error: '只能管理当前登录用户的 Git 访问令牌' } };
  result = await saveAndRead();
  assert.equal(result.text, '只能管理当前登录用户的 Git 访问令牌');

  reply = { status: 404, body: { error: '仓库不存在或你不是该项目成员', code: 'repository_not_found' } };
  result = await saveAndRead();
  assert.equal(result.text, '仓库不存在或你不是该项目成员');
  assert.equal(result.open, true);

  const credentialReads = () => app.router.calls.filter(call => call.method === 'GET' && call.path === CREDENTIALS).length;
  const beforeAccounts = credentialReads();
  reply = { status: 404, body: { error: '所选账号不存在，请刷新后重新选择', code: 'account_not_found' } };
  result = await saveAndRead();
  assert.equal(result.text, '所选账号不存在，请刷新后重新选择');
  assert.ok(credentialReads() > beforeAccounts, 'a deleted account refreshes the account list');

  reply = { status: 422, body: { error: 'GitHub 账号 GitHub · alice-corp 无权访问 acme/api', code: 'no_access' } };
  result = await saveAndRead();
  assert.equal(result.text, 'GitHub 账号 GitHub · alice-corp 无权访问 acme/api');
  assert.equal(result.checked, 'acc-2', 'the rejected account stays selected so the member can pick another');
  assert.deepEqual(result.actions, []);

  reply = { status: 502, body: { error: '暂时无法连接 GitHub，未保存，请稍后重试', code: 'unreachable' } };
  const dialog = await openDialog(app);
  dialog.querySelector('[data-repo-account-save]').click();
  await settle(6);
  assert.equal(errorText(dialog).textContent, '暂时无法连接 GitHub，未保存，请稍后重试');
  assert.deepEqual(actionLabels(dialog), ['重试']);
  const puts = () => app.router.calls.filter(call => call.method === 'PUT' && call.path === SELECTIONS).length;
  const beforeRetry = puts();
  reply = { host: 'github.com', repoPath: 'acme/api', selection: SELECTION_ROW, warningCode: 'read_only', warning: '该账号对仓库只有读权限，推送和创建 PR 会失败' };
  dialog.querySelector('[data-repo-account-actions] button').click();
  await settle(6);
  assert.equal(puts(), beforeRetry + 1, 'retry re-sends the same selection');
  assert.equal(dialog.open, false);
  assert.deepEqual(toasts(app).at(-1), ['toast-item toast-warn', '该账号对仓库只有读权限，推送和创建 PR 会失败']);
});

test('an expired token account reconnects through the token editor', async (t) => {
  const app = await openRepoAccounts(t);
  app.router.put(SELECTIONS, {
    status: 422,
    body: { error: 'GitHub 账号 GitHub · alice-corp 授权已过期，请重新连接', code: 'expired', repoPath: 'acme/api', account: 'GitHub · alice-corp' },
  });
  app.router.get('/api/auth/github', { enabled: false });

  const dialog = await openDialog(app);
  dialog.querySelector('[data-repo-account-save]').click();
  await settle(6);
  assert.match(errorText(dialog).textContent, /授权已过期，请重新连接/);
  assert.deepEqual(actionLabels(dialog), ['重新连接']);
  assert.equal(dialog.querySelector('input[value="acc-2"]').checked, true, 'the expired account stays selected');
  dialog.querySelector('[data-repo-account-actions] button').click();
  await settle(8);
  const editor = app.document.querySelector('#gitHTTPCredentialDialog');
  assert.ok(editor, 'a token account opens the token editor');
  assert.equal(editor.querySelector('form').elements.name.value, 'GitHub · alice-corp');
});

test('an OAuth account reconnects with the GitHub device flow', async (t) => {
  const app = await openRepoAccounts(t);
  app.router.put(SELECTIONS, {
    status: 422,
    body: { error: 'GitHub 账号 GitHub · alice-corp 授权已过期，请重新连接', code: 'expired' },
  });
  app.router.get('/api/auth/github', { enabled: true });
  app.router.post('/api/auth/github/device', { flowId: 'flow-1', userCode: 'ABCD-1234', expiresIn: 900, interval: 5 });
  const dialog = await openDialog(app);
  dialog.querySelector('input[value="acc-1"]').checked = true;
  dialog.querySelector('input[value="acc-1"]').dispatchEvent(new app.window.Event('change', { bubbles: true }));
  dialog.querySelector('[data-repo-account-save]').click();
  await settle(6);
  dialog.querySelector('[data-repo-account-actions] button').click();
  await settle(8);
  assert.ok(app.router.calls.some(call => call.method === 'GET' && call.path === '/api/auth/github'));
  assert.ok(app.router.calls.some(call => call.method === 'POST' && call.path === '/api/auth/github/device'));
  assert.match(dialog.querySelector('[data-repo-account-oauth]').textContent, /ABCD-1234/);
  assert.deepEqual(actionLabels(dialog), [], 'the reconnect action is replaced by the device flow');
});

test('the repository account shortcut is only offered for github.com repositories', async (t) => {
  const app = await openRepoAccounts(t);
  app.evaluate(`
    state.data.repositories=[${JSON.stringify(repo)},{
      id:'repo-gf',projectId:'project-1',name:'legacy',provider:'gongfeng',
      gongfengProjectId:'1001',webUrl:'https://git.example/legacy',defaultBranch:'main'
    }];
    renderProjectDetail({force:true});
  `);
  await settle(2);
  assert.ok(app.document.querySelector('[data-repo-account="repo-gh"]'));
  assert.equal(app.document.querySelector('[data-repo-account="repo-gf"]'), null, 'other hosts keep the existing card');
});
