'use strict';
const assert = require('node:assert/strict');
const { createDOM } = require('./hui_fake_dom');

async function testPicker() {
  const { window, document, html, load, settle } = createDOM();
  const host = html('<section></section>');
  const get = name => host.querySelector('[data-codeup-' + name + ']');
  const user = {id: 7, gitHttpCredentialsConfigured: true};
  const requests = [];
  const selected = [];
  Object.assign(window, {
    state: {currentUser: user},
    userById: () => user,
    Option: function (text, value) {
      const option = document.createElement('option');
      option.textContent = text;
      option.value = value;
      return option;
    },
    api: async path => {
      if (path === '/api/users/7/git-http-credentials') return [{id: 'c1', host: 'codeup.aliyun.com'}];
      if (path === '/api/auth/codeup/organizations') return {organizations: [{id: 'a'}, {id: 'b'}]};
      return new Promise((resolve, reject) => requests.push({path, resolve, reject}));
    },
  });
  load('app/codeup-connect.js');
  await window.mountCodeupRepoPicker(host, repo => selected.push(repo));
  await settle();
  assert.equal(get('connect'), null, '进入项目页即可复用已保存的云效凭据');
  const choose = value => {
    get('org').value = value;
    get('org').onchange();
  };
  choose('a');
  choose('b');
  assert.deepEqual(requests.map(r => r.path), [
    '/api/auth/codeup/repositories?organizationId=a&page=1',
    '/api/auth/codeup/repositories?organizationId=b&page=1',
  ]);
  requests[0].resolve({repositories: [{pathWithNamespace: 'group/stale'}]});
  await settle();
  assert.equal(get('repo'), null);
  assert.equal(get('load').disabled, true, '旧组织的请求结束时不能解锁当前加载');
  requests[1].resolve({repositories: [{pathWithNamespace: 'group/new', defaultBranch: 'dev'}], hasMore: true});
  await settle();
  assert.equal(get('load').disabled, false);
  get('repo').value = 'b/group/new';
  get('repo').onchange();
  assert.equal(selected[0].clone_url, 'https://codeup.aliyun.com/b/group/new.git');
  assert.equal(selected[0].default_branch, 'dev');

  // 分页过程中切换组织再切回来，旧的分页响应和错误都应丢弃。
  get('more').onclick();
  assert.match(requests[2].path, /organizationId=b&page=2$/);
  choose('a');
  choose('b');
  requests[4].resolve({repositories: [{pathWithNamespace: 'group/latest'}]});
  await settle();
  requests[2].resolve({repositories: [{pathWithNamespace: 'group/old-page'}]});
  requests[3].reject(new Error('旧组织读取失败'));
  await settle();
  assert.deepEqual(get('repo').options.map(option => option.value), ['', 'b/group/latest']);
  choose('a');
  choose('');
  requests[5].resolve({repositories: [{name: 'stale'}]});
  await settle();
  assert.equal(get('repo'), null);
  assert.equal(get('load').disabled, false);
}

async function testHostEditor() {
  const { window, document, load, settle } = createDOM();
  const user = {id: 7}, calls = [];
  const create = document.createElement.bind(document);
  document.createElement = tag => {
    const element = create(tag);
    if (tag === 'dialog') {
      element.showModal = () => { element.open = true; };
      element.toggleAttribute = () => {};
    }
    if (tag === 'form') {
      element.elements = {
        namedItem: key => element.querySelector('[name="' + key + '"]'),
        get repoUrl() { return this.namedItem('repoUrl'); },
      };
    }
    return element;
  };
  Object.assign(window, {
    URL, state: {currentUser: user, data: {users: [user]}},
    userById: () => user, $: selector => document.querySelector(selector), escapeHTML: String,
    api: async (path, options = {}) => {
      if (options.method) calls.push([path, options.method]);
      if (path.endsWith('/verify')) throw new Error('HTTP 404');
      return [];
    },
  });
  load('app/workbench.js');
  load('app/git-ssh.js');
  load('app/git-http-credentials.js');
  window.openGitHTTPCredentials({add: true});
  await settle();
  const form = document.querySelector('form'), field = key => form.elements.namedItem(key);
  field('platform').value = 'codeup';
  field('platform').dispatchEvent(new window.Event('change'));
  assert.equal(field('host').value, 'codeup.aliyun.com');
  field('token').value = 'pt-test';
  await form.onsubmit({preventDefault() {}});
  assert.equal(calls.length, 0, '未填写克隆账号时不提交');
  field('username').value = 'clone-account';
  await form.onsubmit({preventDefault() {}});
  assert.equal(document.querySelector('.git-ssh-status').textContent, 'HTTP 404');
  assert.deepEqual(calls, [['/api/auth/codeup/verify', 'POST']]);
}

Promise.all([testPicker(), testHostEditor()]).then(() => console.log('codeup picker ok')).catch(error => {
  console.error(error);
  process.exitCode = 1;
});
