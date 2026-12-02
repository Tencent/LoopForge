const GIT_HTTP_PLATFORMS = [['github', 'GitHub / GitHub Enterprise'], ['gitlab', 'GitLab'], ['other', '其他平台']];

function gitHTTPDefaultUsername(platform) {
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
  // 打开删除确认时读一次「我的账号」，说明有几个仓库会被改成跟随当前账号。
  let deleteImpact = null;

  const dialog = document.createElement('dialog');
  dialog.id = 'gitHTTPCredentialDialog';
  dialog.className = 'git-ssh-dialog git-http-dialog';
  dialog.setAttribute('aria-labelledby', 'gitHTTPCredentialTitle');
  dialog.innerHTML = `
    <header class="git-ssh-dialog-head">
      <h2 id="gitHTTPCredentialTitle">Git 访问令牌（按主机）</h2>
      <button type="button" class="credential-btn ghost icon" data-http-cred-close aria-label="关闭">${credentialGlyph('close', 16)}</button>
    </header>
    <p class="git-ssh-description">${lfT('同一主机可以保存多个账号。平台与工作区按协议、主机和端口匹配，使用责任人或发言人设为当前的账号。','Save multiple accounts for each host. The platform and workspaces match the protocol, host and port, then use the active account of the person running the task.')}</p>
    <p class="git-ssh-status" role="status">正在读取凭据…</p>
    <div class="git-ssh-form-actions" data-http-cred-status-actions hidden></div>
    <div class="github-connect" data-http-cred-oauth hidden></div>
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
        <small id="gitHTTPCredentialPlatformHint">GitHub 和 GitLab 支持 gh / glab 认证和 PR/MR 合并状态同步。其他平台也可由 Agent 创建 PR/MR，合并状态请到托管平台查看。</small>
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
  const statusActions = dialog.querySelector('[data-http-cred-status-actions]');
  const oauth = dialog.querySelector('[data-http-cred-oauth]');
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

  function setStatusActions(actions = []) {
    statusActions.replaceChildren(...actions.map(({label, onClick}) => {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'credential-btn ghost';
      button.textContent = label;
      button.onclick = onClick;
      return button;
    }));
    statusActions.hidden = !actions.length;
  }

  function setStatus(message = '', error = false) {
    setStatusActions();
    status.textContent = message;
    status.classList.toggle('is-error', error);
    status.hidden = !message;
  }

  function credentialSummary(cred) {
    const platformLabel = (GIT_HTTP_PLATFORMS.find(([value]) => value === cred.platform) || [, cred.platform])[1];
    const tags = [platformLabel, cred.managed ? '平台托管' : '', cred.username].filter(Boolean);
    const active = cred.active ? `<span class="credential-default-badge">${lfT('当前账号', 'Active account')}</span>` : '';
    return `<div class="git-ssh-key-summary"><b>${escapeHTML(cred.name)}${active}</b><small><code>${escapeHTML(cred.host)}</code> · ${tags.map(escapeHTML).join(' · ')}</small></div>`;
  }

  // removePrompt 说明删除这条账号会影响哪些仓库；读不到影响面时仍然允许删除。
  function removePrompt(cred) {
    const impact = deleteImpact && deleteImpact.credId === cred.id ? deleteImpact : null;
    const switchNote = cred.active && creds.some(other => other.id !== cred.id && other.host === cred.host)
      ? lfT('删除后将切换到该主机的另一条令牌。', 'Deleting this token switches to another token for this host.')
      : '';
    const paths = impact?.status === 'ready' ? impact.paths : null;
    if (paths && paths.length) {
      // 仓库名来自服务端，仍按不可信内容转义后再拼进提示。
      const shown = paths.slice(0, 5).map(escapeHTML).join(lfT('、', ', ')) + (paths.length > 5 ? lfT('等', ' and others') : '');
      return lfT(
        `有 ${paths.length} 个仓库指定了这个账号：${shown}。删除后这些仓库改为跟随当前账号。`,
        `${paths.length} repositories use this account: ${shown}. They will follow the active account after deleting.`,
      ) + switchNote;
    }
    if (impact?.status === 'error') {
      return lfT('无法读取指定了这个账号的仓库。删除后这些仓库会改为跟随当前账号。',
        'Could not read which repositories use this account. They will follow the active account after deleting.');
    }
    return switchNote || lfT('删除这条令牌？', 'Delete this token?');
  }

  function renderList() {
    list.innerHTML = creds.map(cred => {
      const id = escapeHTML(cred.id);
      const verify = cred.host.startsWith('http://')
        ? `<button type="button" class="credential-btn ghost" data-http-cred-verify="${id}">${lfT('检查仓库访问', 'Check repository access')}</button>`
        : cred.platform !== 'other' || cred.managed ? `<button type="button" class="credential-btn ghost" data-http-cred-verify="${id}">校验令牌</button>` : '';
      const activate = cred.active || cred.managed ? '' :
        `<button type="button" class="credential-btn ghost" data-http-cred-activate="${id}">${lfT('设为当前', 'Set as active')}</button>`;
      const remove = removePrompt(cred);
      const actions = cred.managed
        ? verify
        : deleting === cred.id
          ? `<span>${remove}</span><button type="button" class="credential-btn ghost" data-http-cred-keep>取消</button><button type="button" class="credential-btn danger-solid" data-http-cred-remove="${id}">确认删除</button>`
          : `${activate}${verify}<button type="button" class="credential-btn ghost" data-http-cred-edit="${id}">编辑</button><button type="button" class="credential-btn ghost" data-http-cred-delete="${id}">删除</button>`;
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
      !options.platform || item.platform === options.platform);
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
    username.placeholder = gitHTTPDefaultUsername(platform.value);
    token.required = !cred;
    token.placeholder = cred ? '留空保留现有令牌' : '粘贴个人访问令牌';
    (cred ? name : instanceField.hidden ? host : instance).focus();
  }

  function updateInstanceFields() {
    const manual = instanceField.hidden || instance.value === '@manual';
    manualFields.forEach(label => { label.hidden = !manual; });
    if (!manual && instance.value.startsWith('http://')) username.closest('.credential-field').hidden = false;
    if (!manual && creds.some(saved => saved.host === instance.value)) name.closest('.credential-field').hidden = false;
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
    const[stateText,doneText] = {
      PUT:['正在保存…','令牌已保存'],
      DELETE:['正在删除…','令牌已删除'],
      POST:[lfT('正在切换账号…','Switching account…'),lfT('已切换当前账号','Active account switched')],
    }[method];
    const target = id ? `${endpoint}/${encodeURIComponent(id)}` : endpoint;
    setStatus(stateText);
    try {
      creds = await api(method === 'POST' ? `${target}/activate` : target, {
        method, silent:true, ...(body ? {body:JSON.stringify(body)} : {}),
      });
      storeCredentialUser({...credentialUser(), id:user.id, gitHttpCredentialsConfigured:creds.length > 0, gitHubCredentialConfigured:creds.some(credential=>credential.host==='github.com')});
      state.gitTokenVerify = null;
      renderCredentialGitGroup();
      notifyCredentialsChanged();
      deleting = '';
      deleteImpact = null;
      renderList();
      if (method === 'PUT') closeForm();
      if (method === 'DELETE' && typeof repoAccountReload === 'function') repoAccountReload();
      if (method === 'POST') list.querySelector('[data-http-cred-edit="'+CSS.escape(id)+'"]')?.focus();
      setStatus(doneText);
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

  // reconnect 修复授权过期：OAuth 账号重走 GitHub 授权，令牌账号打开编辑表单。
  function reconnect(cred) {
    const kind = String(cred?.authKind || 'token');
    if (kind === 'oauth' && typeof githubConnectHTML === 'function' && typeof startGitHubConnect === 'function') {
      oauth.hidden = false;
      oauth.innerHTML = githubConnectHTML();
      const host = oauth.querySelector('[data-github-connect]');
      if (host) hydrateGitHubConnections(host).then(() => startGitHubConnect(host)).catch(() => {});
      return;
    }
    openForm(cred || null);
  }

  async function verify(cred, repoUrl) {
    if (busy) return;
    const body = repoUrl ? JSON.stringify({repoUrl}) : undefined;
    setBusy(true);
    setStatus('正在校验…');
    try {
      const result = await api(`${endpoint}/${encodeURIComponent(cred.id)}/verify`, {method:'POST', silent:true, ...(body ? {body} : {})});
      if (result?.code === 'expired') {
        setStatus(lfT('授权已过期，请重新连接', 'The authorization expired. Reconnect to continue.'), true);
        setStatusActions([{label: lfT('重新连接', 'Reconnect'), onClick: () => reconnect(cred)}]);
      } else if (result?.repositoryReadable) setStatus(lfT('仓库可读', 'Repository is readable'));
      else if (result?.valid) setStatus(result.login ? `令牌有效，账号 ${result.login}` : '令牌有效');
      else setStatus(result?.error || '令牌校验未通过', true);
    } catch (error) {
      setStatus(error.message, true);
    } finally {
      setBusy(false);
    }
  }

  // 删除确认打开时读一次本人的仓库选择，说明删除会影响几个仓库。
  async function loadDeleteImpact(id) {
    try {
      const rows = await api(`/api/users/${encodeURIComponent(user.id)}/git-repository-accounts`, {silent:true});
      if (!dialog.open || deleting !== id) return;
      deleteImpact = {
        credId:id, status:'ready',
        paths:(Array.isArray(rows) ? rows : [])
          .filter(row => String(row?.host || '') === 'github.com' && row.credentialId === id)
          .map(row => String(row.repoPath || ''))
          .filter(Boolean),
      };
    } catch {
      if (!dialog.open || deleting !== id) return;
      deleteImpact = {credId:id, status:'error', paths:[]};
    }
    renderList();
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
    if (action.httpCredActivate) return request('POST', null, action.httpCredActivate);
    if (action.httpCredEdit) return openForm(creds.find(cred => cred.id === action.httpCredEdit));
    if (action.httpCredRemove) return request('DELETE', null, action.httpCredRemove);
    if (action.httpCredDelete || 'httpCredKeep' in action) {
      closeRepoCheck(false);
      deleting = action.httpCredDelete || '';
      deleteImpact = deleting ? {credId:deleting, status:'loading', paths:[]} : null;
      renderList();
      (list.querySelector('[data-http-cred-remove]') || add).focus();
      if (deleting) loadDeleteImpact(deleting);
    }
  };
  host.addEventListener('change', () => {
    if (editing) return;
    const scope = globalThis.LoopForgeGitHTTPSHost(host.value);
    if (scope === 'github.com') platform.value = 'github';
    else if (/(^|\.)gitlab\./.test(scope)) platform.value = 'gitlab';
    username.placeholder = gitHTTPDefaultUsername(platform.value);
    name.placeholder = scope || '例如 公司 GitLab';
  });
  platform.addEventListener('change', () => { username.placeholder = gitHTTPDefaultUsername(platform.value); });
  instance.addEventListener('change', updateInstanceFields);
  form.onsubmit = event => {
    event.preventDefault();
    if (submit.disabled) return;
    const selected = instanceField.hidden ? null : instances.find(item => item.host === instance.value);
    const body = selected ? {
      host:selected.host, platform:selected.platform, name:name.value.trim() || selected.host.slice(0, 80), token:token.value,
      ...(selected.host.startsWith('http://') && username.value.trim() ? {username:username.value.trim()} : {}),
    } : {
      host:host.value, platform:platform.value, name:name.value.trim() || globalThis.LoopForgeGitHTTPSHost(host.value),
      username:username.value.trim() || (editing ? '' : gitHTTPDefaultUsername(platform.value)),
      token:token.value,
    };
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
  async function load() {
    try {
      const [items, secureChoices, plainChoices] = await Promise.all([
        api(endpoint, {silent:true}),
        api('/api/git-https-hosts', {silent:true}).catch(() => []),
        api('/api/git-http-hosts', {silent:true}).catch(() => []),
      ]);
      if (!dialog.open) return;
      creds = Array.isArray(items) ? items : [];
      instances = [secureChoices, plainChoices].flatMap(choices => Array.isArray(choices) ? choices : []);
      add.disabled = false;
      setStatus(creds.length ? '' : '还没有配置 Git 访问令牌');
      renderList();
      const selected = creds.find(cred => cred.id === options.id);
      if (selected && !selected.managed) openForm(selected);
      else if (options.add) openForm(null);
    } catch (error) {
      setStatus(error.message, true);
    }
  }
  // 授权完成后重新读取账号列表，列表里会出现新的 GitHub 账号。
  dialog.addEventListener('github-connected', () => {
    oauth.hidden = true;
    oauth.replaceChildren();
    load();
  });
  return load();
}
