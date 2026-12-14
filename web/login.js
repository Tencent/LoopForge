function updateThemeLabel(){
  const button=document.getElementById('loginTheme');
  const dark=document.documentElement.dataset.theme==='dark';
  const label=dark?t('切换到浅色','Use light theme'):t('切换到深色','Use dark theme');
  button.setAttribute('aria-label',label);
  button.title=label;
  button.querySelector('.login-theme-icon').textContent=dark?'☀':'☾';
  button.lastElementChild.textContent=label;
}
document.getElementById('loginTheme').onclick = () => {
  const next = document.documentElement.dataset.theme === 'light' ? 'dark' : 'light';
  document.documentElement.dataset.theme = next;
  updateThemeLabel();
  localStorage.setItem('agentflow.theme.v3', next);
};

const $ = id => document.getElementById(id);
const t = window.lfT || ((zh) => zh);
updateThemeLabel();
$('loginStory').textContent = t('从一个想法，到一次交付。', 'From idea to delivery.');
$('loginIntro').textContent = t('说说你想做什么。和 AI 一起拆解需求、编写代码，在每个关键步骤确认结果。', 'Describe your idea. Plan it with AI, write code together and review each milestone.');
$('loginForm').elements.login.placeholder = t('输入用户名', 'Username');
$('loginForm').elements.password.placeholder = t('输入密码', 'Password');
$('loginForm').elements.confirm.placeholder = t('再次输入密码', 'Re-enter password');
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

fetch('/api/auth/setup', {signal:AbortSignal.timeout(10000)})
  .then(response => response.ok ? response.json() : null)
  .catch(() => null)
  .then(state => {
    $('loginSubmit').disabled = false;
    if (!state) {
      // A failed setup request gives no information about signup policy.
      render();
      $('loginContact').hidden = true;
      $('loginError').textContent = t('服务暂时不可用，请稍后重试。', 'Service temporarily unavailable. Please try again later.');
      showDisabledNotice();
      return;
    }
    signup = !!state.signupEnabled;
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
    form.elements.confirm.setAttribute('aria-invalid','true');
    form.elements.confirm.focus();
    error.textContent = t('两次输入的密码不一致', 'Passwords do not match');
    return;
  }
  form.elements.confirm.removeAttribute('aria-invalid');
  button.disabled = true;
  error.textContent = '';
  try {
    const response = await fetch(creating ? '/api/auth/register' : '/api/auth/password', {
      method: 'POST', signal:AbortSignal.timeout(20000), headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({login: form.elements.login.value.trim(), password: form.elements.password.value}),
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(authErrorMessage(response.status, payload, creating));
    location.replace('/');
  } catch (err) { error.textContent = err.name === 'TimeoutError' ? t('请求超时，请刷新页面后重试', 'Request timed out. Refresh and retry.') : err.message; button.disabled = false; }
};
