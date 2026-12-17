// The LOOP editor only handles references. Secret inputs exist in personal settings.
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
    <div class="flow-field-hint">${t('只填组名、字段名和环境变量名。保存后，每位运行责任人需在个人配置中授权该版本。', 'Enter only group, field and environment variable names. Each responsible user must grant access to the saved revision in personal settings.')}</div>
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

function bindPersonalCredentials(section, userId) {
  if (!section || !userId) return;
  const host = section.querySelector('.personal-credentials');
  const endpoint = `/api/users/${userId}/personal-credentials`;
  const t = (zh, en) => typeof window.lfT === 'function' ? window.lfT(zh, en) : zh;
  let request = 0;
  section.ontoggle = () => {
    if (section.open) load();
    else { request++; host.replaceChildren(); }
  };

  async function load() {
    const stamp = ++request;
    host.textContent = t('正在加载…', 'Loading…');
    try {
      const { credentials, targets } = await api(endpoint, { silent: true });
      if (stamp !== request || !section.isConnected) return;
      host.innerHTML = `<p class="credential-group-note">${t('按运行责任人提供凭据。值加密保存，保存后无法查看。', 'Each run uses its responsible user’s credentials. Values are encrypted and write-only.')}</p>
        ${credentials.map(item => `<div class="personal-credential-row">
          <b>${escapeHTML(item.name)}</b><span>${item.fields.map(escapeHTML).join(', ')}</span>
          <button class="button ghost small" type="button" data-edit>${t('编辑授权与字段', 'Edit access and fields')}</button></div>`).join('')}
        <button class="button ghost small" type="button" data-create>${t('添加凭据组', 'Add credential group')}</button>`;
      host.querySelectorAll('[data-edit]').forEach((button, i) => {
        button.onclick = () => edit(credentials[i], targets);
      });
      host.querySelector('[data-create]').onclick = () => edit(null, targets);
    } catch (error) {
      if (stamp === request) host.textContent = error.message;
    }
  }

  function edit(item, targets) {
    const stamp = request;
    host.innerHTML = `<form autocomplete="off">
      <label class="personal-credential-row">${t('凭据组', 'Group')}
        <input class="input" name="group" required maxlength="48" pattern="[a-z][a-z0-9_\\-]{0,47}" placeholder="registry" ${item ? 'readonly' : ''}>
      </label>
      <div class="personal-fields"></div>
      <button class="button ghost small" type="button" data-add>${t('添加字段', 'Add field')}</button>
      <b>${t('授权 LOOP 版本', 'Allow LOOP revisions')}</b>
      <p class="credential-group-note">${t('只授权可信的 LOOP 和执行机器。脚本和 Agent 能读取所列变量。每个新版本都需要重新授权。', 'Only authorize trusted LOOPs and runners. Scripts and agents can read the listed variables. Grant access again for each new revision.')}</p>
      <div class="personal-grants"></div>
      <div role="alert" hidden></div>
      <div class="personal-credential-row">
        <button type="submit" class="button primary small">${t('保存', 'Save')}</button>
        <button type="button" class="button ghost small" data-cancel>${t('取消', 'Cancel')}</button>
        ${item ? `<button type="button" class="button ghost small" data-delete>${t('删除组', 'Delete group')}</button>` : ''}
      </div>
    </form>`;
    const form = host.querySelector('form');
    const group = form.elements.group;
    group.value = item?.name || '';
    const fields = form.querySelector('.personal-fields');
    function addField(name = '') {
      const row = document.createElement('div');
      row.className = 'personal-credential-row';
      row.innerHTML = `<input class="input" name="field" required maxlength="64" pattern="[a-zA-Z_][a-zA-Z0-9_]*" aria-label="${t('字段名', 'Field name')}" placeholder="token" ${name ? 'readonly' : ''}>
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
    form.querySelector('[data-cancel]').onclick = load;
    const error = form.querySelector('[role=alert]');
    async function save(method, path, body) {
      if (stamp !== request || !form.isConnected || form.inert) return;
      form.inert = true;
      error.hidden = true;
      try {
        await api(path, { method, body, silent: true });
        if (stamp === request) await load();
      } catch (failure) {
        error.textContent = failure.message;
        error.hidden = false;
      } finally {
        form.inert = false;
      }
    }
    if (item) form.querySelector('[data-delete]').onclick = async () => {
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
