// Model provider management: shared OpenAI/Anthropic-compatible backends that
// any executor can consume. Providers are stored on the user's credential row
// and edited here; the Claude Code executor can be bound to one.
const MODEL_PROVIDER_PROTOCOLS = [['chat', 'Chat Completions（OpenAI 兼容）'], ['messages', 'Messages（Anthropic 兼容）']];

function openModelProviders(options = {}) {
  const user = state.currentUser;
  if (!user?.id || user.isGuest) return;

  const previous = $('#modelProviderDialog');
  if (previous?.open) return;
  const endpoint = `/api/users/${encodeURIComponent(user.id)}/credentials`;
  let providers = [];
  let editing = null;
  let deleting = '';
  let busy = false;

  const dialog = document.createElement('dialog');
  dialog.id = 'modelProviderDialog';
  dialog.className = 'git-ssh-dialog model-provider-dialog';
  dialog.setAttribute('aria-labelledby', 'modelProviderTitle');
  dialog.innerHTML = `
    <header class="git-ssh-dialog-head">
      <h2 id="modelProviderTitle">模型后端</h2>
      <button type="button" class="credential-btn ghost icon" data-provider-close aria-label="关闭">${credentialGlyph('close', 16)}</button>
    </header>
    <p class="git-ssh-description">一处配置模型后端（Base URL + 协议 + Key + 模型），多个执行器可复用。执行器与后端协议不一致时，平台自动做 Messages ↔ Chat Completions 转换。</p>
    <p class="git-ssh-status" role="status">正在读取模型后端…</p>
    <div class="git-ssh-key-list"></div>
    <button type="button" class="credential-btn primary" data-provider-add>添加模型后端</button>
    <form class="git-ssh-key-form" hidden>
      <h3></h3>
      ${credentialFieldHTML({label:'名称', name:'name', type:'text', placeholder:'例如 DeepSeek', hint:null})}
      ${credentialFieldHTML({label:'Base URL', name:'baseUrl', type:'text', placeholder:'https://api.deepseek.com/v1', hint:'留空表示该协议对应的官方服务地址'})}
      <label class="credential-field">
        <span>接口协议</span>
        <div class="credential-input is-plain">
          <select name="protocol" class="git-http-select">${MODEL_PROVIDER_PROTOCOLS.map(([value, label]) => `<option value="${value}">${escapeHTML(label)}</option>`).join('')}</select>
        </div>
      </label>
      ${credentialFieldHTML({label:'API Key', name:'apiKey', placeholder:'粘贴 API Key', hint:'保存后不再显示；编辑时留空保留现有 Key。'})}
      ${credentialFieldHTML({label:'模型（每行一个 ID）', name:'models', type:'text', multiline:true, placeholder:'deepseek-chat\ndeepseek-reasoner', hint:'留空则使用后端发布的模型目录'})}
      <footer class="git-ssh-form-actions">
        <button type="button" class="credential-btn secondary" data-provider-cancel>取消</button>
        <button type="submit" class="credential-btn primary">保存模型后端</button>
      </footer>
    </form>`;

  const list = dialog.querySelector('.git-ssh-key-list');
  const status = dialog.querySelector('.git-ssh-status');
  const add = dialog.querySelector('[data-provider-add]');
  const form = dialog.querySelector('form');
  const field = key => form.elements.namedItem(key);
  const [name, baseUrl, protocol, apiKey, models] = ['name', 'baseUrl', 'protocol', 'apiKey', 'models'].map(field);
  const submit = form.querySelector('button[type="submit"]');
  name.maxLength = 80;
  name.required = true;
  let bound = String((state.currentUser && state.currentUser.claudeCodeProviderId) || '');

  function setStatus(message = '', error = false) {
    status.textContent = message;
    status.classList.toggle('is-error', error);
    status.hidden = !message;
  }

  function providerLabel(protocol) {
    return (MODEL_PROVIDER_PROTOCOLS.find(([value]) => value === protocol) || [, protocol || '—'])[1];
  }

  function renderList() {
    list.innerHTML = providers.map(provider => {
      const id = escapeHTML(provider.id);
      const summary = `<div class="git-ssh-key-summary"><b>${escapeHTML(provider.name)}</b><small><code>${escapeHTML(provider.baseUrl || '官方服务')}</code> · ${escapeHTML(providerLabel(provider.protocol))} · ${(provider.models || []).length} 个模型</small></div>`;
      const claude = bound === provider.id
        ? `<button type="button" class="credential-btn ghost" data-provider-unbind="${id}" title="已绑定为 Claude Code 执行器的模型后端">Claude Code ✓</button>`
        : `<button type="button" class="credential-btn ghost" data-provider-bind="${id}">用于 Claude Code</button>`;
      const actions = deleting === provider.id
        ? `<span>删除这个后端？</span><button type="button" class="credential-btn ghost" data-provider-keep>取消</button><button type="button" class="credential-btn danger-solid" data-provider-remove="${id}">确认删除</button>`
        : `${claude}<button type="button" class="credential-btn ghost" data-provider-edit="${id}">编辑</button><button type="button" class="credential-btn ghost" data-provider-delete="${id}">删除</button>`;
      return `<div class="git-ssh-key-row">${summary}${actions}</div>`;
    }).join('');
  }

  async function saveBinding(providerId) {
    if (busy) return;
    busy = true;
    setStatus('正在保存绑定…');
    try {
      const response = await fetch(endpoint, {
        method: 'PUT', headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({claudeCodeProviderId: providerId}),
      });
      if (!response.ok) {
        const data = await response.json().catch(() => ({}));
        throw new Error(data.error || '保存失败');
      }
      bound = providerId;
      state.currentUser = {...state.currentUser, claudeCodeProviderId: providerId};
      setStatus('');
      renderList();
    } catch (error) {
      setStatus(String(error.message || error), true);
    } finally {
      busy = false;
    }
  }

  function openForm(provider) {
    editing = provider;
    deleting = '';
    renderList();
    form.reset();
    form.hidden = false;
    add.hidden = true;
    form.querySelector('h3').textContent = provider ? `编辑「${provider.name}」` : '添加模型后端';
    if (provider) {
      name.value = provider.name || '';
      baseUrl.value = provider.baseUrl || '';
      protocol.value = provider.protocol || 'chat';
      apiKey.value = '';
      models.value = (provider.models || []).map(model => model.id || model.name).filter(Boolean).join('\n');
    } else {
      protocol.value = 'chat';
    }
    name.focus();
  }

  function closeForm() {
    editing = null;
    form.hidden = true;
    form.reset();
    add.hidden = false;
    renderList();
  }

  async function saveProviders(next, mode) {
    if (busy) return;
    busy = true;
    submit.disabled = true;
    setStatus('正在保存…');
    try {
      const response = await fetch(endpoint, {method: 'GET', headers: {'Accept': 'application/json'}});
      const current = response.ok ? await response.json() : {};
      // Preserve the key when the form leaves it blank.
      const kept = next.map(provider => {
        if (mode === 'edit' && !provider.apiKey && editing && provider.id === editing.id) {
          const old = (current.modelProviders || []).find(p => p.id === editing.id);
          if (old?.apiKeyConfigured) delete provider.apiKey;
        }
        return provider;
      });
      const body = {modelProviders: kept};
      const saved = await fetch(endpoint, {method: 'PUT', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)});
      if (!saved.ok) {
        const data = await saved.json().catch(() => ({}));
        throw new Error(data.error || '保存失败');
      }
      providers = (await saved.json()).modelProviders || [];
      closeForm();
      setStatus('');
      if (typeof renderCredentialPanel === 'function') renderCredentialPanel();
    } catch (error) {
      setStatus(String(error.message || error), true);
    } finally {
      busy = false;
      submit.disabled = false;
    }
  }

  function formValue() {
    return {
      id: editing?.id || ('provider-' + Date.now().toString(36)),
      name: name.value.trim(),
      baseUrl: baseUrl.value.trim(),
      protocol: protocol.value,
      apiKey: apiKey.value.trim(),
      models: models.value.split('\n').map(line => line.trim()).filter(Boolean).map(id => ({id})),
    };
  }

  dialog.addEventListener('click', event => {
    const target = event.target;
    if (target.closest('[data-provider-close]') || target === dialog) { dialog.close(); return; }
    if (target.closest('[data-provider-add]')) { openForm(null); return; }
    if (target.closest('[data-provider-cancel]')) { closeForm(); return; }
    if (target.closest('[data-provider-keep]')) { deleting = ''; renderList(); return; }
    const edit = target.closest('[data-provider-edit]');
    if (edit) { openForm(providers.find(p => p.id === edit.dataset.providerEdit)); return; }
    const bind = target.closest('[data-provider-bind]');
    if (bind) { saveBinding(bind.dataset.providerBind); return; }
    const unbind = target.closest('[data-provider-unbind]');
    if (unbind) { saveBinding(''); return; }
    const remove = target.closest('[data-provider-remove]');
    if (remove) {
      deleting = remove.dataset.providerRemove;
      renderList();
      const confirmed = confirm('删除这个模型后端？');
      if (confirmed) saveProviders(providers.filter(p => p.id !== deleting), 'remove');
      else { deleting = ''; renderList(); }
      return;
    }
    const del = target.closest('[data-provider-delete]');
    if (del) { deleting = del.dataset.providerDelete; renderList(); return; }
  });

  form.addEventListener('submit', event => {
    event.preventDefault();
    const value = formValue();
    if (!value.name) { setStatus('请填写名称', true); return; }
    const rest = providers.filter(p => p.id !== value.id);
    saveProviders([...rest, value], editing ? 'edit' : 'add');
  });

  dialog.addEventListener('close', () => dialog.remove());
  document.body.appendChild(dialog);
  dialog.showModal();

  (async function load() {
    try {
      const response = await fetch(endpoint, {headers: {'Accept': 'application/json'}});
      if (!response.ok) throw new Error('读取失败');
      providers = (await response.json()).modelProviders || [];
      setStatus('');
      renderList();
    } catch (error) {
      setStatus(String(error.message || error), true);
    }
  })();
}
