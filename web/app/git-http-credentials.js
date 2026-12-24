const GIT_HTTP_PLATFORMS = [['github', 'GitHub / GitHub Enterprise'], ['gitlab', 'GitLab'], ['codeup', '云效 Codeup'], ['other', '其他平台']];

function gitHTTPDefaultUsername(platform) {
  // Codeup authenticates with the personal HTTPS clone account; there is no
  // shared placeholder username like x-access-token / oauth2.
  if (platform === 'codeup') return '';
  return platform === 'gitlab' ? 'oauth2' : 'x-access-token';
}

function openGitHTTPCredentials(options = {}) {
  const user = state.currentUser;
  if (!user?.id || user.isGuest) return;

  const previous = $('#gitHTTPCredentialDialog');
  if (previous?.open) return;
  const opener = document.activeElement;
  const endpoint = `/api/users/${encodeURIComponent(user.id)}/git-http-credentials`;
  let creds = [];
  let instances = [];
  let editing = null;
  let deleting = '';
  let busy = false;
  let repoCheckOpener = null;

  const dialog = document.createElement('dialog');
  dialog.id = 'gitHTTPCredentialDialog';
  dialog.className = 'git-ssh-dialog git-http-dialog';
  dialog.setAttribute('aria-labelledby', 'gitHTTPCredentialTitle');
  dialog.innerHTML = `
    <header class="git-ssh-dialog-head">
      <h2 id="gitHTTPCredentialTitle">Git 访问令牌（按主机）</h2>
      <button type="button" class="credential-btn ghost icon" data-http-cred-close aria-label="关闭">${credentialGlyph('close', 16)}</button>
    </header>
    <p class="git-ssh-description">令牌按协议、主机和端口匹配。平台与工作区使用本轮责任人或发言人的凭据。</p>
    <p class="git-ssh-status" role="status">正在读取凭据…</p>
    <div class="git-ssh-key-list"></div>
    <button type="button" class="credential-btn primary" data-http-cred-add disabled>添加令牌</button>
    <form class="git-ssh-key-form" hidden>
      <h3></h3>
      <label class="credential-field" data-git-https-instance hidden>
        <span>${lfT('Git 实例', 'Git instance')}</span>
        <div class="credential-input is-plain">
          <select name="instance" class="git-http-select"></select>
        </div>
      </label>
      ${credentialFieldHTML({label:'Git 主机', name:'host', type:'text', placeholder:'github.com 或 gitlab.example.org:8443', hint:'手动输入时填写 HTTPS 主机。HTTP 实例由平台管理员授权。'})}
      <label class="credential-field">
        <span>平台</span>
        <div class="credential-input is-plain">
          <select name="platform" class="git-http-select" aria-label="平台" aria-describedby="gitHTTPCredentialPlatformHint">
            ${GIT_HTTP_PLATFORMS.map(([value, label]) => `<option value="${value}">${escapeHTML(label)}</option>`).join('')}
          </select>
        </div>
        <small id="gitHTTPCredentialPlatformHint">GitHub 和 GitLab 支持 gh / glab 认证和 PR/MR 合并状态同步。云效 Codeup 使用个人访问令牌（PAT）与 HTTPS 克隆账号。其他平台也可由 Agent 创建 PR/MR，合并状态请到托管平台查看。</small>
      </label>
      ${credentialFieldHTML({label:'名称', name:'name', type:'text', placeholder:'例如 公司 GitLab', hint:null})}
      ${credentialFieldHTML({label:'个人访问令牌', name:'token', placeholder:'粘贴个人访问令牌', hint:'保存后不再显示；编辑时留空保留现有令牌。'})}
      ${credentialFieldHTML({label:'Git 认证用户名（选填）', name:'username', type:'text', placeholder:'x-access-token', hint:'Git 服务器要求指定用户名时填写。'})}
      <footer class="git-ssh-form-actions">
        <button type="button" class="credential-btn secondary" data-http-cred-cancel>取消</button>
        <button type="submit" class="credential-btn primary">保存令牌</button>
      </footer>
    </form>
    <form class="git-ssh-key-form" data-http-repo-check hidden>
      <h3>${lfT('检查仓库访问', 'Check repository access')}</h3>
      ${credentialFieldHTML({label:lfT('HTTP 仓库克隆地址', 'HTTP clone URL'), name:'repoUrl', type:'url'})}
      <footer class="git-ssh-form-actions">
        <button type="button" class="credential-btn secondary" data-http-repo-check-cancel>${lfT('取消', 'Cancel')}</button>
        <button type="submit" class="credential-btn primary">${lfT('检查', 'Check')}</button>
      </footer>
    </form>`;

  const list = dialog.querySelector('.git-ssh-key-list');
  const status = dialog.querySelector('.git-ssh-status');
  const add = dialog.querySelector('[data-http-cred-add]');
  const form = dialog.querySelector('form');
  const repoCheck = dialog.querySelector('[data-http-repo-check]');
  const repoURL = repoCheck.elements.repoUrl;
  repoURL.required = true;
  const field = key => form.elements.namedItem(key);
  const [instance, host, platform, name, username, token] = ['instance', 'host', 'platform', 'name', 'username', 'token'].map(field);
  const instanceField = instance.closest('.credential-field');
  const manualFields = [host, platform, name, username].map(input => input.closest('.credential-field'));
  const submit = form.querySelector('button[type="submit"]');
  host.maxLength = 267;
  name.maxLength = 80;
  username.maxLength = 128;
  token.maxLength = 4096;
  host.required = true;

  function setStatus(message = '', error = false) {
    status.textContent = message;
    status.classList.toggle('is-error', error);
    status.hidden = !message;
  }

  // Codeup names its two secrets differently: the HTTPS clone account and the PAT.
  function syncPlatformLabels() {
    const codeup = platform.value === 'codeup';
    const labelOf = input => input.closest('.credential-field')?.querySelector('span');
    const usernameLabel = labelOf(username), tokenLabel = labelOf(token);
    if (usernameLabel) usernameLabel.textContent = codeup ? 'HTTPS 克隆账号' : 'Git 认证用户名（选填）';
    if (tokenLabel) tokenLabel.textContent = codeup ? '个人访问令牌 PAT' : '个人访问令牌';
    username.placeholder = codeup ? '云效「个人设置 → HTTPS 密码」中的克隆账号' : gitHTTPDefaultUsername(platform.value);
  }

  function credentialSummary(cred) {
    const platformLabel = (GIT_HTTP_PLATFORMS.find(([value]) => value === cred.platform) || [, cred.platform])[1];
    const tags = [platformLabel, cred.managed ? '平台托管' : ''].filter(Boolean);
    return `<div class="git-ssh-key-summary"><b>${escapeHTML(cred.name)}</b><small><code>${escapeHTML(cred.host)}</code> · ${tags.map(escapeHTML).join(' · ')}</small></div>`;
  }

  function renderList() {
    list.innerHTML = creds.map(cred => {
      const id = escapeHTML(cred.id);
      const verify = cred.host.startsWith('http://')
        ? `<button type="button" class="credential-btn ghost" data-http-cred-verify="${id}">${lfT('检查仓库访问', 'Check repository access')}</button>`
        : cred.platform !== 'other' || cred.managed ? `<button type="button" class="credential-btn ghost" data-http-cred-verify="${id}">校验令牌</button>` : '';
      const actions = cred.managed
        ? verify
        : deleting === cred.id
          ? `<span>删除这条令牌？</span><button type="button" class="credential-btn ghost" data-http-cred-keep>取消</button><button type="button" class="credential-btn danger-solid" data-http-cred-remove="${id}">确认删除</button>`
          : `${verify}<button type="button" class="credential-btn ghost" data-http-cred-edit="${id}">编辑</button><button type="button" class="credential-btn ghost" data-http-cred-delete="${id}">删除</button>`;
      return `<div class="git-ssh-key-row">${credentialSummary(cred)}${actions}</div>`;
    }).join('');
  }

  function openForm(cred) {
    closeRepoCheck(false);
    editing = cred;
    deleting = '';
    renderList();
    form.reset();
    form.hidden = false;
    add.hidden = true;
    form.querySelector('h3').textContent = cred ? '编辑令牌' : '添加令牌';
    const choices = cred ? [] : instances.filter(item =>
      (!options.platform || item.platform === options.platform) && !creds.some(saved => saved.host === item.host));
    instanceField.hidden = !choices.length;
    instance.innerHTML = choices.length ? `
      <option value="" disabled selected>${lfT('选择实例', 'Select an instance')}</option>
      ${choices.map(item => `<option value="${escapeHTML(item.host)}">${escapeHTML(item.host)}</option>`).join('')}
      <option value="@manual">${lfT('手动输入 HTTPS 主机', 'Enter an HTTPS host')}</option>` : '';
    updateInstanceFields();
    host.value = cred?.host || '';
    host.readOnly = !!cred;
    platform.value = cred?.platform || options.platform || 'github';
    name.value = cred?.name || '';
    name.placeholder = '例如 公司 GitLab';
    username.value = cred?.username || '';
    syncPlatformLabels();
    token.required = !cred;
    token.placeholder = cred ? '留空保留现有令牌' : '粘贴个人访问令牌';
    (cred ? name : instanceField.hidden ? host : instance).focus();
  }

  function updateInstanceFields() {
    const manual = instanceField.hidden || instance.value === '@manual';
    manualFields.forEach(label => { label.hidden = !manual; });
    if (!manual) {
      const selected = instances.find(item => item.host === instance.value);
      if (selected?.host === 'codeup.aliyun.com' || instance.value.startsWith('http://')) username.closest('.credential-field').hidden = false;
      if (selected) platform.value = selected.host === 'codeup.aliyun.com' ? 'codeup' : selected.platform;
    }
    syncPlatformLabels();
    host.required = manual;
    instance.required = !instanceField.hidden;
    submit.disabled = busy || (!manual && !instance.value);
  }

  function closeForm() {
    form.reset();
    form.hidden = true;
    add.hidden = false;
    editing = null;
    add.focus();
  }

  function setBusy(on) {
    busy = on;
    dialog.toggleAttribute('aria-busy', on);
    updateInstanceFields();
  }

  async function request(method, body, id) {
    if (busy) return;
    closeRepoCheck(false);
    setBusy(true);
    setStatus(method === 'PUT' ? '正在保存…' : '正在删除…');
    try {
      if (method === 'PUT' && body.platform === 'codeup' && body.token) {
        setStatus('正在校验令牌…');
        const result = await verifyCodeupToken(body.token, body.username);
        if (!result.valid) return setStatus(result.error, true);
        if (user.id !== state.currentUser?.id) return setStatus(lfT('登录账号已切换，请刷新页面', 'Your account changed. Refresh the page.'), true);
        setStatus('正在保存…');
      }
      creds = await api(id ? `${endpoint}/${encodeURIComponent(id)}` : endpoint, {
        method, silent:true, ...(body ? {body:JSON.stringify(body)} : {}),
      });
      if (body?.platform === 'codeup') state.codeupVerify = null;
      storeCredentialUser({...rememberCodeupCredential(user,creds), gitHubCredentialConfigured:creds.some(credential=>credential.host==='github.com')});
      renderCredentialGitGroup();
      notifyCredentialsChanged();
      deleting = '';
      renderList();
      if (method === 'PUT') closeForm();
      setStatus(method === 'PUT' ? '令牌已保存' : '令牌已删除');
    } catch (error) {
      setStatus(error.message, true);
    } finally {
      setBusy(false);
    }
  }

  function closeRepoCheck(restoreFocus = true) {
    repoCheck.hidden = true;
    repoCheck.reset();
    repoCheck.onsubmit = null;
    if (restoreFocus) repoCheckOpener?.focus({preventScroll:true});
    repoCheckOpener = null;
  }

  function openRepoCheck(cred, button) {
    repoCheckOpener = button;
    repoCheck.reset();
    repoURL.placeholder = `${cred.host}/team/repo.git`;
    repoCheck.hidden = false;
    repoURL.focus();
    repoCheck.onsubmit = event => {
      event.preventDefault();
      const repoUrl = repoURL.value.trim();
      if (busy || !repoUrl) return;
      closeRepoCheck();
      return verify(cred, repoUrl);
    };
  }

  async function verify(cred, repoUrl) {
    if (busy) return;
    const body = repoUrl ? JSON.stringify({repoUrl}) : undefined;
    setBusy(true);
    setStatus('正在校验…');
    try {
      const result = await api(`${endpoint}/${encodeURIComponent(cred.id)}/verify`, {method:'POST', silent:true, ...(body ? {body} : {})});
      if (result?.repositoryReadable) setStatus(lfT('仓库可读', 'Repository is readable'));
      else if (result?.valid) setStatus(result.login ? `令牌有效，账号 ${result.login}` : '令牌有效');
      else setStatus(result?.error || '令牌校验未通过', true);
    } catch (error) {
      setStatus(error.message, true);
    } finally {
      setBusy(false);
    }
  }

  dialog.onclick = event => {
    const button = event.target.closest('button');
    if (!button || busy) return;
    const action = button.dataset;
    if ('httpCredClose' in action) return dialog.close();
    if ('httpCredCancel' in action) return closeForm();
    if ('httpRepoCheckCancel' in action) return closeRepoCheck();
    if ('httpCredAdd' in action) return openForm(null);
    if (action.httpCredVerify) {
      const cred = creds.find(item => item.id === action.httpCredVerify);
      if (cred?.host.startsWith('http://')) return openRepoCheck(cred, button);
      closeRepoCheck(false);
      if (cred) return verify(cred);
    }
    if (action.httpCredEdit) return openForm(creds.find(cred => cred.id === action.httpCredEdit));
    if (action.httpCredRemove) return request('DELETE', null, action.httpCredRemove);
    if (action.httpCredDelete || 'httpCredKeep' in action) {
      closeRepoCheck(false);
      deleting = action.httpCredDelete || '';
      renderList();
      (list.querySelector('[data-http-cred-remove]') || add).focus();
    }
  };
  host.addEventListener('change', () => {
    if (editing) return;
    const scope = globalThis.LoopForgeGitHTTPSHost(host.value);
    if (scope === 'github.com') platform.value = 'github';
    else if (scope === 'codeup.aliyun.com') platform.value = 'codeup';
    else if (/(^|\.)gitlab\./.test(scope)) platform.value = 'gitlab';
    syncPlatformLabels();
    name.placeholder = scope || '例如 公司 GitLab';
    if (!name.value.trim() && platform.value === 'codeup') name.value = '云效 Codeup';
  });
  platform.addEventListener('change', () => {
    if (!editing && platform.value === 'codeup') {
      if (!host.value.trim()) host.value = 'codeup.aliyun.com';
      if (!name.value.trim()) name.value = '云效 Codeup';
    }
    syncPlatformLabels();
  });
  instance.addEventListener('change', updateInstanceFields);
  form.onsubmit = event => {
    event.preventDefault();
    if (submit.disabled) return;
    const selected = instanceField.hidden ? null : instances.find(item => item.host === instance.value);
    const body = selected ? {
      host:selected.host, platform:selected.platform, name:selected.host.slice(0, 80), token:token.value,
      ...(selected.host.startsWith('http://') && username.value.trim() ? {username:username.value.trim()} : {}),
    } : {
      host:host.value, platform:platform.value, name:name.value.trim() || globalThis.LoopForgeGitHTTPSHost(host.value),
      username:username.value.trim() || (editing ? '' : gitHTTPDefaultUsername(platform.value)),
      token:token.value,
    };
    if (globalThis.LoopForgeGitHTTPSHost(body.host) === 'codeup.aliyun.com') {
      if (!username.value.trim()) {
        setStatus('请填写云效 HTTPS 克隆账号', true);
        username.focus();
        return;
      }
      body.platform = 'codeup';
      body.username = username.value.trim();
      body.token = token.value.trim();
    } else if (body.platform === 'codeup') {
      setStatus(lfT('云效 Codeup 的主机必须是 codeup.aliyun.com', 'The Codeup host must be codeup.aliyun.com.'), true);
      host.focus();
      return;
    }
    if (editing) body.id = editing.id;
    return request('PUT', body);
  };
  dialog.addEventListener('keydown', event => {
    if (event.key === 'Escape' || event.metaKey || event.ctrlKey) event.stopPropagation();
  });
  dialog.addEventListener('cancel', event => {
    if (busy || !repoCheck.hidden) event.preventDefault();
    if (!busy && !repoCheck.hidden) closeRepoCheck();
  });
  dialog.addEventListener('close', () => {
    form.reset();
    dialog.remove();
    (opener?.isConnected ? opener : $('#credentialPanel [data-credential-add-menu="platform"]'))?.focus({preventScroll:true});
  });
  document.body.append(dialog);
  dialog.showModal();
  hydrateCredentialIcons(dialog);
  Promise.all([
    api(endpoint, {silent:true}),
    api('/api/git-https-hosts', {silent:true}).catch(() => []),
    api('/api/git-http-hosts', {silent:true}).catch(() => []),
  ]).then(([items, secureChoices, plainChoices]) => {
    if (!dialog.open) return;
    creds = Array.isArray(items) ? items : [];
    instances = [secureChoices, plainChoices].flatMap(choices => Array.isArray(choices) ? choices : []);
    add.disabled = false;
    setStatus(creds.length ? '' : '还没有配置 Git 访问令牌');
    renderList();
    const selected = creds.find(cred => cred.id === options.id);
    if (selected && !selected.managed) openForm(selected);
    else if (options.add) openForm(null);
  }).catch(error => setStatus(error.message, true));
}
