import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT, loadApp, settle } from '../lib/load-app.mjs';

// The password endpoints answer a wrong password and the rate limit in English
// only; the login page shows them in its own language.
async function loginPage({ lang = 'zh', status, error, code, search = '' }) {
  const html = (await readFile(path.join(WEB_ROOT, 'login.html'), 'utf8')).replace(/<script[^>]*><\/script>/g, '');
  const dom = new JSDOM(lang === 'en' ? html.replace('<html', '<html data-lang="en"') : html, { runScripts: 'outside-only', url: 'http://127.0.0.1/login.html' + search });
  const { window } = dom;
  window.matchMedia = () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
  const reply = (code, body) => ({ ok: code < 400, status: code, json: async () => body });
  window.fetch = async (url) => (String(url).includes('/api/auth/setup') ? reply(200, { signupEnabled: true }) : reply(status, { error, code }));
  for (const file of ['i18n-en.js', 'i18n.js', 'login.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  return window;
}

async function submit(window, { register = false } = {}) {
  const { document } = window;
  await new Promise((resolve) => window.setTimeout(resolve, 0));
  if (register) document.getElementById('switchMode').click();
  const form = document.getElementById('loginForm');
  form.elements.login.value = 'alice';
  form.elements.password.value = 'wrong-password';
  if (register) form.elements.confirm.value = 'wrong-password';
  form.dispatchEvent(new window.Event('submit', { cancelable: true }));
  for (let i = 0; i < 5; i += 1) await new Promise((resolve) => window.setTimeout(resolve, 0));
  return document.getElementById('loginError').textContent;
}

test('a wrong password is reported in the page language', async () => {
  let window = await loginPage({ status: 401, error: 'Invalid username or password' });
  assert.equal(await submit(window), '用户名或密码错误');
  window.close();
  window = await loginPage({ lang: 'en', status: 401, error: 'Invalid username or password' });
  assert.equal(await submit(window), 'Invalid username or password');
  window.close();
});

test('the rate limit is reported in the page language for sign-in and sign-up', async () => {
  let window = await loginPage({ status: 429, error: 'Too many attempts. Try again in a minute.' });
  assert.equal(await submit(window), '尝试次数过多，请一分钟后再试');
  window.close();
  window = await loginPage({ status: 429, error: 'Too many attempts. Try again in a minute.' });
  assert.equal(await submit(window, { register: true }), '尝试次数过多，请一分钟后再试');
  window.close();
});

test('other server messages are still shown as returned', async () => {
  const window = await loginPage({ status: 409, error: '该用户名已被使用' });
  assert.equal(await submit(window, { register: true }), '该用户名已被使用');
  window.close();
});

test('switching the language keeps the sign-up form and the typed user name', async () => {
  const html = (await readFile(path.join(WEB_ROOT, 'login.html'), 'utf8')).replace(/<script[^>]*><\/script>/g, '');
  const dom = new JSDOM(html, { runScripts: 'outside-only', url: 'http://127.0.0.1/login.html' });
  let { window } = dom;
  window.matchMedia = () => ({ matches: true, addEventListener() {}, removeEventListener() {} });
  window.fetch = async () => ({ ok: true, status: 200, json: async () => ({ signupEnabled: true }) });
  for (const file of ['i18n-en.js', 'i18n.js', 'login.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  for (let i = 0; i < 3; i += 1) await new Promise((resolve) => window.setTimeout(resolve, 0));
  const { document } = window;
  document.getElementById('switchMode').click();
  assert.equal(window.location.hash, '#register', 'the sign-up state is in the URL');
  assert.ok(!document.getElementById('confirmField').hidden);
  document.getElementById('loginForm').elements.login.value = 'testuser_lang';
  document.getElementById('loginForm').elements.password.value = 'secret-pass';
  // jsdom cannot reload; capture what the page stashes right before it would.
  try { window.lfSetLang('en'); } catch { /* location.reload is not implemented in jsdom. */ }
  const stored = JSON.parse(window.sessionStorage.getItem('loopforge.login.draft'));
  assert.deepEqual(stored, { mode: 'register', login: 'testuser_lang' });
  assert.ok(!JSON.stringify(stored).includes('secret-pass'), 'passwords are never stored');

  // A fresh page (as after the reload) without the hash still reopens sign-up from the stash.
  const next = new JSDOM(html.replace('<html', '<html data-lang="en"'), { runScripts: 'outside-only', url: 'http://127.0.0.1/login.html' });
  window = next.window;
  window.matchMedia = () => ({ matches: true, addEventListener() {}, removeEventListener() {} });
  window.fetch = async () => ({ ok: true, status: 200, json: async () => ({ signupEnabled: true }) });
  window.sessionStorage.setItem('loopforge.login.draft', JSON.stringify(stored));
  for (const file of ['i18n-en.js', 'i18n.js', 'login.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(next.getInternalVMContext());
  }
  for (let i = 0; i < 3; i += 1) await new Promise((resolve) => window.setTimeout(resolve, 0));
  const doc = window.document;
  assert.equal(doc.getElementById('loginForm').elements.login.value, 'testuser_lang');
  assert.ok(!doc.getElementById('confirmField').hidden, 'still on the sign-up form');
  assert.equal(doc.getElementById('loginSubmit').textContent, 'Sign up');
  assert.equal(window.location.hash, '#register');
  assert.equal(window.sessionStorage.getItem('loopforge.login.draft'), null, 'the stash is used once');
  window.close();
  dom.window.close();
});

test('workbench password sign-in keeps the server return link and disabled notice', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const destination = app.evaluate('passwordLoginURL');
  const loginUrl = '/login.html?return=%2F%3FprojectId%3Dp1%23%2Fissues';
  assert.equal(destination({ loginUrl }), loginUrl);
  assert.equal(destination({ loginUrl, accountDisabled: true }), '/login.html?reason=disabled');
  for (const other of [undefined, '', '/login.html', 'https://sso.example/login', '/another-page']) {
    assert.equal(destination({ loginUrl: other }), '/login.html');
  }
});

// Issue #11: a 停用 account is told why it cannot sign in, both when the
// password is refused and when the workbench sends its ended session here.
test('a disabled account is told so in the page language', async () => {
  let window = await loginPage({ status: 403, error: '账号已停用，请联系平台管理员', code: 'account_disabled' });
  assert.equal(await submit(window), '账号已停用，请联系平台管理员');
  window.close();
  window = await loginPage({ lang: 'en', status: 403, error: '账号已停用，请联系平台管理员', code: 'account_disabled' });
  assert.equal(await submit(window), 'This account has been disabled. Contact a platform administrator.');
  window.close();
  window = await loginPage({ status: 200, search: '?reason=disabled' });
  for (let i = 0; i < 5; i += 1) await new Promise((resolve) => window.setTimeout(resolve, 0));
  assert.equal(window.document.getElementById('loginError').textContent, '账号已停用，请联系平台管理员');
  window.close();
});

// An SSO sign-in of a 停用 account comes back through /api/auth/exchange; the
// workbench keeps the reason from that answer instead of asking again.
test('an SSO sign-in of a disabled account keeps the reason from the exchange', async (t) => {
  const app = await loadApp({ origin: 'http://127.0.0.1/?code=sso-code', routes: [
    { path: /^\/api\/auth\/exchange/, body: { user: { isGuest: true }, accountDisabled: true, authRequired: true, loginUrl: 'https://sso.example/login' } },
  ] });
  t.after(app.close);
  await settle(6);
  assert.equal(app.evaluate('state.accountDisabled'), true);
  const paths = app.router.calls.map((call) => call.path);
  assert.ok(!paths.includes('/api/auth/current'), 'the exchange answer is used as is');
  assert.ok(!paths.includes('/api/bootstrap'), 'the workbench stops at the login redirect');
  assert.equal(app.window.sessionStorage.getItem('agentflow_auth_err'), null, 'a disabled account is not an SSO failure');
});

// A sign-in started from another page (?return=, e.g. the chat account
// binding page) goes back there; anything that is not a path on this site
// goes to the workbench.
test('after signing in the page returns only to a path on this site', async () => {
  const cases = {
    '?return=%2Fbot-bind.html': '/bot-bind.html',
    '?return=%2Fbot-approve.html%3Fx%3D1%23d': '/bot-approve.html?x=1#d',
    '?return=%2F%23%2Fruns%2Fr1': '/#/runs/r1',
    '': '/',
    '?return=https%3A%2F%2Fevil.example%2F': '/',
    '?return=%2F%2Fevil.example%2Fx': '/',
    '?return=%2F%5Cevil.example': '/',
    '?return=javascript%3Aalert(1)': '/',
    '?return=%2Flogin.html%3Freturn%3D%2F': '/',
  };
  for (const [search, want] of Object.entries(cases)) {
    const window = await loginPage({ status: 200, search });
    for (let i = 0; i < 3; i += 1) await new Promise((resolve) => window.setTimeout(resolve, 0));
    assert.equal(window.loginReturnTarget(), want, search);
    window.close();
  }
});
