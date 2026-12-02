document.getElementById('loginTheme').onclick = () => {
  const next = document.documentElement.dataset.theme === 'light' ? 'dark' : 'light';
  document.documentElement.dataset.theme = next;
  localStorage.setItem('agentflow.theme.v3', next);
};

const $ = id => document.getElementById(id);
const t = window.lfT || ((zh) => zh);
let mode = 'login', signup = false;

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

$('switchMode').onclick = () => { mode = mode === 'login' ? 'register' : 'login'; render(); };

fetch('/api/auth/setup')
  .then(response => response.ok ? response.json() : null)
  .catch(() => null)
  .then(state => {
    if (!state) {
      $('loginContact').hidden = false;
      return;
    }
    // passwordSignupEnabled drives the sign-up entry; older servers only send signupEnabled.
    signup = typeof state.passwordSignupEnabled === 'boolean' ? state.passwordSignupEnabled : !!state.signupEnabled;
    if (state.needsSetup) mode = 'setup';
    else if (location.hash === '#register' && signup) mode = 'register';
    if (state.feishuEnabled) {
      const block = $('feishuBlock'), link = $('feishuLogin');
      $('feishuDivider').textContent = t('或', 'or');
      link.textContent = t('飞书登录', 'Sign in with Feishu');
      // Carry an explicit return target when the login page was opened with one.
      const ret = new URLSearchParams(location.search).get('return_url');
      link.href = '/api/auth/feishu/start' + (ret ? ('?return_url=' + encodeURIComponent(ret)) : '');
      block.hidden = false;
    }
    render();
  });

// Fork: after login go back to the same-origin page that sent the user here
// (a Bot binding link). The URL parser decides the origin, so tabs, newlines,
// backslashes and protocol-relative forms cannot point elsewhere.
function loginReturnTarget(back, origin) {
  if (!back) return '/';
  try {
    const target = new URL(back, origin);
    return target.origin === origin ? target.href : '/';
  } catch { return '/'; }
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
    const payload = await response.json();
    if (!response.ok) throw new Error(payload.error || t('操作失败', 'Request failed'));
    location.replace(loginReturnTarget(new URLSearchParams(location.search).get('return_url'), location.origin));
  } catch (err) { error.textContent = err.message; button.disabled = false; }
};
