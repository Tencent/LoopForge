// The LOOP editor only handles references. Secret inputs stay in Credentials.
function renderPersonalBindings(host, workflow) {
  if (!host || (host.workflow === workflow && host.contains(document.activeElement))) return;
  host.workflow = workflow;
  const t = (zh, en) => typeof window.lfT === 'function' ? window.lfT(zh, en) : zh;
  const bindings = workflow.personalCredentialEnv || [];
  const columns = [
    ['group', t('凭据组', 'Group'), 'registry'],
    ['field', t('字段', 'Field'), 'token'],
    ['variable', t('环境变量', 'Environment variable'), 'REGISTRY_TOKEN'],
  ];
  host.innerHTML = `<div class="flow-field-label">${t('个人凭据', 'Personal credentials')}</div>
    <div class="flow-field-hint">${t('只填组名、字段名和环境变量名。保存后，每位运行责任人需在「凭据管理 → 个人凭据」中授权该版本。', 'Enter only group, field and environment variable names. Each responsible user must grant access to the saved revision under Credentials → Personal credentials.')}</div>
    <div class="personal-fields"></div>
    <button type="button" class="button ghost small" data-add-binding>${t('添加映射', 'Add mapping')}</button>`;
  const list = host.querySelector('.personal-fields');
  function change() {
    workflow.personalCredentialEnv = bindings;
    if (!state.workflowDirty) dirty();
  }
  function append(binding) {
    const row = document.createElement('div');
    row.className = 'personal-credential-row';
    for (const [key, label, example] of columns) {
      const input = document.createElement('input');
      input.className = 'input';
      input.setAttribute('aria-label', label);
      input.placeholder = label + ' · ' + example;
      input.value = binding[key];
      input.oninput = () => { binding[key] = input.value.trim(); change(); };
      row.append(input);
    }
    const remove = document.createElement('button');
    remove.type = 'button';
    remove.className = 'button ghost small';
    remove.textContent = t('移除', 'Remove');
    remove.onclick = () => {
      bindings.splice(bindings.indexOf(binding), 1);
      row.remove();
      change();
    };
    row.append(remove);
    list.append(row);
    return row;
  }
  bindings.forEach(append);
  host.querySelector('[data-add-binding]').onclick = () => {
    const binding = { group: '', field: '', variable: '' };
    bindings.push(binding);
    append(binding).firstElementChild.focus();
    change();
  };
}

async function loadPersonalCredentials(stamp) {
  const host = $('#personalCredentialsContent');
  const create = $('#newPersonalCredential');
  const user = state.currentUser;
  if (!host || !create || !user?.id || user.isGuest) return;
  const endpoint = `/api/users/${user.id}/personal-credentials`;
  const t = (zh, en) => typeof window.lfT === 'function' ? window.lfT(zh, en) : zh;
  const current = () => stamp === projectCredentialsRequest && state.currentView === 'projectCredentials' && state.currentUser?.id === user.id;
  host.innerHTML = `<div class="project-credential-panel"><div class="project-credential-loading" role="status">${pcIcon('arc-spinner', 16)}${t('正在加载个人凭据…', 'Loading personal credentials…')}</div></div>`;
  pcHydrate(host);
  try {
    const { credentials, targets } = await api(endpoint, { silent: true });
    if (!current()) return;
    const rows = credentials.map(item => {
      const scopes = new Set(item.scopes || []);
      const grants = targets.filter(target => scopes.has(target.scope));
      const variables = new Set();
      for (const target of grants) {
        for (const binding of target.bindings) {
          if (binding.group === item.name) variables.add(binding.variable);
        }
      }
      const summary = grants.length
        ? t(`自定义 · 已授权 ${grants.length} 个 LOOP 版本`, `Custom · ${grants.length} authorized LOOP revision${grants.length === 1 ? '' : 's'}`)
        : t('自定义 · 暂无已授权的当前版本', 'Custom · No current revisions authorized');
      return { ...item, kind: 'custom', variables: [...variables], summary };
    });
    renderCredentialTable(host, {
      credentials: rows, canManage: true, title: t('个人凭据', 'Personal credentials'),
      variableLabel: t('环境变量', 'Environment variables'),
      hint: t('仅当前账号可见。LOOP 按运行责任人注入凭据，不随项目共享。', 'Only you can manage these credentials. Each LOOP uses its responsible user’s values.'),
      help: t('在「流程设计 → 流程设置 → 个人凭据」添加映射，再在这里授权对应的 LOOP 版本。', 'Add mappings in LOOP designer → LOOP settings → Personal credentials, then authorize the revision here.'),
      empty: t('还没有个人凭据。点击右上角「新增个人凭据」创建。', 'Use Add personal credential above to create your first group.'),
    }, item => edit(item, targets));
    create.hidden = false;
    create.onclick = () => edit(null, targets);
  } catch (error) {
    if (!current()) return;
    host.innerHTML = pcNoticeHTML({
      icon: 'alert', title: t('个人凭据加载失败', 'Could not load personal credentials'),
      body: error.message, isError: true,
      actionHTML: `<button type="button" class="button" data-retry-personal>${pcIcon('refresh')}${t('重试', 'Retry')}</button>`,
    });
    pcHydrate(host);
    host.querySelector('[data-retry-personal]').onclick = () => loadPersonalCredentials(stamp);
  }

  function edit(item, targets) {
    if (!current()) return;
    closeProjectCredentialsPage();
    host.innerHTML = `<div class="project-credential-panel project-credential-editor" data-i18n-skip>
      <form class="project-credential-form" autocomplete="off">
        <div class="project-credential-editor-head">
          <nav class="project-credential-crumbs" aria-label="${t('位置', 'Location')}">
            <button type="button" class="project-credential-crumb-link" data-back>${pcIcon('key')}${t('凭据管理', 'Credentials')}</button>
            ${pcIcon('chevron-right', 13)}
            <h2 class="project-credential-crumb-current">${item ? t('编辑个人凭据', 'Edit personal credential') : t('新增个人凭据', 'Add personal credential')}</h2>
          </nav>
        </div>
        <div class="project-credential-editor-body">
          <div class="project-credential-field-group">
            <label for="personalGroup" class="project-credential-label">${t('凭据组', 'Group')}</label>
            <input id="personalGroup" class="input project-credential-mono" name="group" required maxlength="48" pattern="[a-z][a-z0-9_\\-]{0,47}" placeholder="registry" ${item ? 'readonly' : ''}>
            <small class="project-credential-hint">${t('与 LOOP 中的组名一致。以小写字母开头，可包含小写字母、数字、短横线和下划线。', 'Use the group name from the LOOP. Start with a lowercase letter and use lowercase letters, digits, hyphens or underscores.')}</small>
          </div>
          <section class="project-credential-section">
            <div class="project-credential-section-head">
              <h3>${t('凭据字段', 'Credential fields')}</h3>
              <p>${t('字段值加密保存，保存后不再显示。', 'Values are encrypted and cannot be viewed after saving.')}</p>
            </div>
            <div class="personal-fields"></div>
            <button class="button ghost small" type="button" data-add>${pcIcon('plus')}${t('添加字段', 'Add field')}</button>
          </section>
          <section class="project-credential-section">
            <div class="project-credential-section-head">
              <h3>${t('授权 LOOP 版本', 'Allow LOOP revisions')}</h3>
              <p>${t('只授权可信的 LOOP 和执行机器。脚本和 Agent 能读取所列变量。每个新版本都需要重新授权。', 'Only authorize trusted LOOPs and runners. Scripts and agents can read the listed variables. Grant access again for each new revision.')}</p>
            </div>
            <div class="personal-grants"></div>
          </section>
          <p class="project-credential-error" role="alert" hidden></p>
        </div>
        <div class="project-credential-form-actions">
          ${item ? `<button type="button" class="button danger-outline" data-delete-credential>${pcIcon('trash')}${t('删除', 'Delete')}</button>` : ''}
          <button type="button" class="button ghost" data-cancel>${t('取消', 'Cancel')}</button>
          <button type="submit" class="button primary">${t('保存', 'Save')}</button>
        </div>
      </form>
    </div>`;
    pcHydrate(host);
    const form = host.querySelector('form');
    const group = form.elements.group;
    group.value = item?.name || '';
    const fields = form.querySelector('.personal-fields');
    function addField(name = '') {
      const row = document.createElement('div');
      row.className = 'personal-credential-row';
      row.innerHTML = `<input class="input" name="field" required maxlength="64" pattern="[a-zA-Z_][a-zA-Z0-9_]*" aria-label="${t('字段名', 'Field name')}" placeholder="${t('字段名', 'Field name')} · token" ${name ? 'readonly' : ''}>
        <input class="input" name="secret" type="password" autocomplete="new-password" aria-label="${t('字段值', 'Field value')}" ${name ? '' : 'required'} placeholder="${name ? t('留空保留原值', 'Leave blank to keep') : t('字段值', 'Field value')}">
        <button type="button" class="button ghost small">${t('移除', 'Remove')}</button>`;
      row.firstElementChild.value = name;
      row.lastElementChild.onclick = () => row.remove();
      fields.append(row);
    }
    (item?.fields || ['']).forEach(addField);
    form.querySelector('[data-add]').onclick = () => addField();
    function renderGrants() {
      const grants = form.querySelector('.personal-grants');
      grants.replaceChildren();
      const previous = new Set(item?.scopes || []);
      for (const target of targets) {
        const mappings = target.bindings.filter(b => b.group === group.value);
        if (!mappings.length) continue;
        const label = document.createElement('label');
        label.className = 'personal-credential-row';
        const input = document.createElement('input');
        input.type = 'checkbox';
        input.value = target.scope;
        input.checked = previous.delete(target.scope);
        const text = document.createElement('span');
        text.textContent = `${target.projectName} (${target.projectId}) / ${target.name} (${target.workflowId}) · r${target.revision} · ` +
          mappings.map(b => `${b.group}.${b.field} → ${b.variable}`).join(', ');
        label.append(input, text);
        grants.append(label);
      }
      if (!grants.childElementCount) grants.textContent = t('尚无 LOOP 申请该组。请检查组名或先在 LOOP 设置中添加映射。', 'No LOOP requests this group. Check its name or add a mapping in LOOP settings.');
      if (previous.size) grants.append(t('保存将撤销旧版本或已不可见的授权。', 'Saving revokes grants for older or unavailable revisions.'));
    }
    group.oninput = renderGrants;
    renderGrants();
    form.querySelector('[data-back]').onclick = loadProjectCredentialsPage;
    form.querySelector('[data-cancel]').onclick = loadProjectCredentialsPage;
    const error = form.querySelector('[role=alert]');
    async function save(method, path, body) {
      if (!form.isConnected || state.currentUser?.id !== user.id || form.inert) return;
      form.inert = true;
      error.hidden = true;
      try {
        await api(path, { method, body, silent: true });
        if (form.isConnected) await loadProjectCredentialsPage();
      } catch (failure) {
        error.textContent = failure.message;
        error.hidden = false;
      } finally {
        form.inert = false;
      }
    }
    if (item) form.querySelector('[data-delete-credential]').onclick = async () => {
      if (await afConfirm({ title: t('删除该凭据组并撤销所有授权？', 'Delete this group and revoke all access?'), danger: true, confirmText: t('删除', 'Delete') })) {
        await save('DELETE', `${endpoint}/${encodeURIComponent(item.name)}?version=${encodeURIComponent(item.version)}`);
      }
    };
    form.onsubmit = event => {
      event.preventDefault();
      const values = Object.create(null);
      for (const row of fields.children) {
        const key = row.querySelector('[name=field]').value;
        if (Object.hasOwn(values, key)) {
          error.textContent = t('字段名重复', 'Duplicate field name');
          error.hidden = false;
          return;
        }
        values[key] = row.querySelector('[name=secret]').value || null;
      }
      const scopes = [...form.querySelectorAll('input:checked')].map(input => input.value);
      save('PUT', endpoint, JSON.stringify({ name: group.value, version: item?.version, fields: values, scopes }));
    };
    (item ? form.querySelector('[name=secret]') : group).focus();
  }
}
