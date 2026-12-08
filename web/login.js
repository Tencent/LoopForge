document.getElementById('loginTheme').onclick = () => {
  const next = document.documentElement.dataset.theme === 'light' ? 'dark' : 'light';
  document.documentElement.dataset.theme = next;
  localStorage.setItem('agentflow.theme.v3', next);
};

const $ = id => document.getElementById(id);
const t = window.lfT || ((zh) => zh);
let mode = 'login', signup = false;

// The password endpoints answer a wrong password and the rate limit in English
// only; show them in the page language like every other message here.
const DISABLED_MESSAGE = () => t('账号已停用，请联系平台管理员', 'This account has been disabled. Contact a platform administrator.');
function authErrorMessage(status, payload, creating) {
  if (payload?.code === 'account_disabled') return DISABLED_MESSAGE();
  if (status === 429) return t('尝试次数过多，请一分钟后再试', 'Too many attempts. Try again in a minute.');
  if (!creating && status === 401) return t('用户名或密码错误', 'Invalid username or password');
  return payload?.error || t('操作失败', 'Request failed');
}

function render() {
  const creating = mode !== 'login';
  $('loginSubtitle').textContent = mode === 'setup' ? t('创建管理员账号', 'Create the administrator account') : creating ? t('创建你的账号', 'Create your account') : t('登录你的交付工作台', 'Sign in to your delivery workspace');
  $('setupNotice').hidden = mode !== 'setup';
  $('confirmField').hidden = !creating;
  $('passwordRule').hidden = !creating;
  $('loginForm').elements.confirm.required = creating;
  $('loginForm').elements.password.autocomplete = creating ? 'new-password' : 'current-password';
  $('loginSubmit').textContent = mode === 'setup' ? t('创建并进入', 'Create and continue') : creating ? t('注册并进入', 'Sign up') : t('登录', 'Sign in');
  $('loginSwitch').hidden = mode === 'setup' || !signup;
  $('switchText').textContent = creating ? t('已有账号？', 'Already have an account?') : t('还没有账号？', 'No account yet?');
  $('switchMode').textContent = creating ? t('登录', 'Sign in') : t('注册', 'Sign up');
  $('loginContact').hidden = mode === 'setup' || signup;
  $('loginError').textContent = '';
}

// Keep the sign-up state in the URL so a reload (switching 中 / EN reloads the
// page) or a shared link opens the same form.
function setMode(next) {
  mode = next;
  const hash = mode === 'register' ? '#register' : '';
  if (location.hash !== hash) history.replaceState(history.state, '', location.pathname + location.search + hash);
  render();
}
$('switchMode').onclick = () => setMode(mode === 'login' ? 'register' : 'login');

// Switching the language reloads the page; carry the form mode and the user
// name across that one reload. Passwords are never written to storage.
const DRAFT_KEY = 'loopforge.login.draft';
window.addEventListener('loopforge:lang-leave', () => {
  try { sessionStorage.setItem(DRAFT_KEY, JSON.stringify({mode, login: $('loginForm').elements.login.value})); } catch { /* Storage blocked: the form starts empty. */ }
});
let draft = null;
try { draft = JSON.parse(sessionStorage.getItem(DRAFT_KEY) || 'null'); sessionStorage.removeItem(DRAFT_KEY); } catch { draft = null; }
if (draft && typeof draft.login === 'string') $('loginForm').elements.login.value = draft.login.slice(0, 64);

fetch('/api/auth/setup')
  .then(response => response.ok ? response.json() : null)
  .catch(() => null)
  .then(state => {
    if (!state) {
      $('loginContact').hidden = false;
      showDisabledNotice();
      return;
    }
    signup = !!state.signupEnabled;
    // An OIDC-configured deployment makes the provider the primary entry;
    // the password form below it stays as break-glass.
    wireOidcLogin(state.oidcLoginUrl);
    if (state.needsSetup) mode = 'setup';
    else if ((location.hash === '#register' || draft?.mode === 'register') && signup) mode = 'register';
    setMode(mode);
    showDisabledNotice();
    if (draft?.login && mode !== 'setup') $('loginForm').elements.password.focus();
  });

// The workbench sends a 停用 account here with ?reason=disabled once its
// session is refused; say why instead of showing an empty form.
function showDisabledNotice() {
  if (mode === 'login' && new URLSearchParams(location.search).get('reason') === 'disabled') $('loginError').textContent = DISABLED_MESSAGE();
}

$('loginForm').onsubmit = async event => {
  event.preventDefault();
  const form = event.currentTarget, button = $('loginSubmit'), error = $('loginError');
  const creating = mode !== 'login';
  if (creating && form.elements.password.value !== form.elements.confirm.value) {
    error.textContent = t('两次输入的密码不一致', 'Passwords do not match');
    return;
  }
  button.disabled = true;
  error.textContent = '';
  try {
    const response = await fetch(creating ? '/api/auth/register' : '/api/auth/password', {
      method: 'POST', headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({login: form.elements.login.value.trim(), password: form.elements.password.value}),
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(authErrorMessage(response.status, payload, creating));
    location.replace('/');
  } catch (err) { error.textContent = err.message; button.disabled = false; }
};

// Enterprise OIDC sign-in. The server advertises the provider entry in
// /api/auth/setup (guest) and /api/auth/current (signed in). Explaining an
// oidc_error here instead of leaving a bare form is the difference between
// "contact the administrator" and "your login is broken".

const OIDC_ERRORS = {
  invalid: () => t('企业登录校验失败，请重新尝试', 'Enterprise sign-in could not be verified. Try again.'),
  // Not a dead end: the name may well be the person's own account, so the
  // notice says what to do next instead of only what went wrong.
  nametaken: (login) => login
    ? t(`企业账号登录被拒绝：平台上已有账号「${login}」，但没有绑定企业身份。请先用该账号和密码登录，再点下方「绑定企业账号」完成绑定。`,
        `Enterprise sign-in was refused: this platform already has an account named “${login}” that is not linked to an enterprise identity. Sign in with that account and its password, then use “Bind enterprise account” below.`)
    : t('企业账号登录被拒绝：企业账号的用户名已被平台上的某个账号占用，且该账号未绑定企业身份。请先用那个账号和密码登录，再绑定企业账号。',
        'Enterprise sign-in was refused: the enterprise account name is already held by a platform account that is not linked to an enterprise identity. Sign in with that account and its password, then bind the enterprise account.'),
  linkfailed: () => t('绑定失败：该企业账号可能已关联到其他平台账号', 'Linking failed: the enterprise account may already belong to another platform account.'),
  unavailable: () => t('企业登录暂时不可用，请联系管理员', 'Enterprise sign-in is temporarily unavailable. Contact an administrator.'),
  disabled: () => t('账号已停用，请联系平台管理员', 'This account has been disabled. Contact a platform administrator.'),
  linked: () => t('绑定成功，下次可以直接使用企业账号登录', 'Linked. You can sign in with the enterprise account from now on.'),
};

function showOidcNotice() {
  const params = new URLSearchParams(location.search);
  const reason = params.get('oidc_error');
  const notice = $('oidcNotice');
  if (!notice || !reason) return;
  const login = params.get('oidc_login') || '';
  const message = OIDC_ERRORS[reason];
  notice.textContent = message ? message(login) : t('企业登录未完成', 'Enterprise sign-in did not complete.');
  // A refusal is an error, not a status line: colour it and keep it on screen.
  notice.classList.toggle('is-error', reason !== 'linked');
  notice.hidden = false;
  if (reason === 'nametaken') {
    // The way forward is the password form, so put the account name there and
    // hand it the focus. The password itself is never pre-filled.
    const form = $('loginForm');
    if (form && login && !form.elements.login.value) form.elements.login.value = login;
    if (form) form.elements.password.focus();
  }
  // The reason is one-shot: a reload should show a clean page, and the
  // return path is carried separately.
  const clean = new URL(location.href);
  clean.searchParams.delete('oidc_error');
  clean.searchParams.delete('oidc_login');
  history.replaceState(history.state, '', clean.pathname + clean.search + clean.hash);
}

// Entry point: a guest is sent to the provider from /api/auth/oidc/start,
// which parks the one-time state and carries return_url back.
function wireOidcLogin(loginUrl) {
  const link = $('oidcLogin');
  if (!link || !loginUrl) return;
  link.href = loginUrl;
  link.hidden = false;
}

// Link panel: only meaningful for a signed-in account on a deployment that
// requires login, which is exactly when the server advertises the provider.
async function wireOidcLink() {
  const form = $('oidcLinkForm');
  if (!form) return;
  let current = null;
  try {
    const response = await fetch('/api/auth/current');
    if (!response.ok) return;
    current = await response.json();
  } catch { return; }
  if (!current?.authRequired || !current?.user || current.user.isGuest) return;
  if (!current.user.id) return;
  form.hidden = false;
  const submit = $('oidcLinkSubmit'), error = $('oidcLinkError'), unlink = $('oidcUnlink');
  const refresh = async () => {
    try {
      const response = await fetch('/api/auth/oidc/identities');
      if (!response.ok) return;
      const body = await response.json();
      unlink.hidden = !(body.identities || []).length;
    } catch { /* leave the button hidden */ }
  };
  refresh();
  form.onsubmit = async event => {
    event.preventDefault();
    error.textContent = '';
    submit.disabled = true;
    try {
      const response = await fetch('/api/auth/oidc/link', {
        method: 'POST', headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({password: form.elements.password.value}),
      });
      const payload = await response.json().catch(() => ({}));
      if (!response.ok || !payload.redirectUrl) throw new Error(authErrorMessage(response.status, payload, true));
      location.href = payload.redirectUrl;
    } catch (err) { error.textContent = err.message; submit.disabled = false; }
  };
  unlink.onclick = async () => {
    if (!(await askOidcUnlink())) return;
    unlink.disabled = true;
    try {
      const response = await fetch('/api/auth/oidc/identities', {method: 'DELETE'});
      if (!response.ok) throw new Error(t('解除绑定失败', 'Could not unlink'));
      await refresh();
    } catch (err) { error.textContent = err.message; }
    finally { unlink.disabled = false; }
  };
}

// Confirm before unlinking: one click here ends enterprise sign-in for the
// account, and binding it again needs another provider round-trip. The app's
// shared dialog lives in app.js, which this page does not load, so this drives
// the .modal markup in login.html. 取消 takes the initial focus so a stray
// Enter cannot confirm, Escape and the backdrop cancel, and Tab wraps inside.
function askOidcUnlink() {
  return new Promise(resolve => {
    const modal = $('oidcUnlinkModal'), confirmButton = $('oidcUnlinkConfirm'), cancelButton = $('oidcUnlinkCancel');
    if (!modal || !confirmButton || !cancelButton) { resolve(false); return; }
    const opener = document.activeElement;
    let settled = false;
    const close = value => {
      if (settled) return;
      settled = true;
      modal.classList.remove('open');
      confirmButton.onclick = cancelButton.onclick = modal.onclick = null;
      document.removeEventListener('keydown', onKey, true);
      if (!value && opener && typeof opener.focus === 'function') opener.focus();
      resolve(value);
    };
    const onKey = event => {
      if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close(false); return; }
      if (event.key !== 'Tab') return;
      const active = document.activeElement;
      if (event.shiftKey && active === cancelButton) { event.preventDefault(); confirmButton.focus(); }
      else if (!event.shiftKey && active === confirmButton) { event.preventDefault(); cancelButton.focus(); }
    };
    confirmButton.onclick = () => close(true);
    cancelButton.onclick = () => close(false);
    modal.onclick = event => { if (event.target === modal) close(false); };
    document.addEventListener('keydown', onKey, true);
    modal.classList.add('open');
    cancelButton.focus();
  });
}

showOidcNotice();
wireOidcLink();
