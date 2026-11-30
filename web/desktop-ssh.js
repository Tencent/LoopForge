(() => {
  const status = document.getElementById('status');
  const approve = document.getElementById('approve');
  const signIn = document.getElementById('sign-in');
  const account = document.getElementById('account');
  const workspace = document.getElementById('workspace');
  const params = new URLSearchParams(location.hash.slice(1));
  const run = params.get('run') || '';
  const challenge = params.get('challenge') || '';
  const publicKey = params.get('publicKey') || '';

  if (!/^[A-Za-z0-9_.-]{1,128}$/.test(run) || run === '.' || run === '..' ||
      !/^[A-Za-z0-9_-]{43}$/.test(challenge) || !publicKey || publicKey.length > 4096) {
    status.textContent = '授权链接无效。请从 LoopForge 重新打开工作区。';
    return;
  }
  workspace.textContent = '工作区 ' + run;
  workspace.hidden = false;

  let approved = false;
  async function checkLogin() {
    if (approved || approve.disabled) return;
    try {
      const response = await fetch('/api/auth/current', { credentials: 'same-origin', cache: 'no-store' });
      if (!response.ok) throw new Error('登录状态暂时无法读取');
      const { user } = await response.json();
      const signedIn = !!user && !user.isGuest;
      if (approved || approve.disabled) return;
      account.textContent = signedIn ? '当前账号 ' + (user.chineseName || user.loginName) : '';
      account.hidden = !signedIn;
      approve.hidden = !signedIn;
      signIn.hidden = signedIn;
      status.textContent = signedIn ? '' : '请登录后返回此页授权。';
    } catch (error) {
      status.textContent = error.message;
    }
  }

  approve.addEventListener('click', async () => {
    approve.disabled = true;
    try {
      const response = await fetch('/api/runs/' + encodeURIComponent(run) + '/workspace/ssh/authorize', {
        method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ challenge, publicKey }),
      });
      if (!response.ok) throw new Error((await response.json()).error || '授权失败');
      approved = true;
      approve.hidden = true;
      status.textContent = '授权完成。请返回 VS Code，工作区会自动打开。';
      history.replaceState(null, '', location.pathname);
    } catch (error) {
      status.textContent = error.message;
      approve.disabled = false;
    }
  });

  window.addEventListener('focus', checkLogin);
  void checkLogin();
})();
