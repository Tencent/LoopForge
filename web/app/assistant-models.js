// Shared AI model catalog for the classic SPA. The LOOP preview, role, Bot,
// scheduler, run-eval and requirement-clarification pickers all read
// window.AgentFlowAssistantModels, so this file must load before them.
// Only the picker chrome lives here; per-feature selections stay in the
// callers (localStorage keys, hidden inputs, form fields).
(() => {
  const DEFAULT_MODEL = 'default';
  const FAMILY_MARK = {claude:'',gpt:'',glm:'智',gemini:'G',kimi:'K',deepseek:'D',minimax:'M',hunyuan:'混',mimo:'Mi',echo:'E',other:'AI'};
  const FAMILY_ICON = {
    claude:'/images/credentials/claude.svg',
    codebuddy:'/images/credentials/codebuddy.svg',
    cursor:'/images/credentials/cursor.svg',
    gpt:'/images/credentials/codex.svg',
    glm:'/images/credentials/glm.svg',
    gemini:'/images/credentials/gemini.svg',
    grok:'/images/credentials/xai.svg',
    muse:'/images/credentials/meta.svg',
    kimi:'/images/credentials/kimi.svg',
    moonshot:'/images/credentials/moonshot.svg',
    qwen:'/images/credentials/qwen.svg',
    doubao:'/images/credentials/doubao.svg',
    qianfan:'/images/credentials/qianfan.svg',
    deepseek:'/images/credentials/deepseek.svg',
    minimax:'/images/credentials/minimax.svg',
    hunyuan:'/images/credentials/hunyuan.svg',
    mimo:'/images/credentials/mimo.svg'
  };
  const CLI_ICON = {
    codebuddy:'codebuddy.svg', codex:'codex.svg', 'claude-code':'claude.svg',
    opencode:'opencode.svg', cursor:'cursor.svg', agy:'antigravity.svg',
    kimi:'kimi-code.png', pi:'pi.svg', dsh:'deepseek.svg', zcode:'glm.svg'
  };
  let catalog = {
    default: DEFAULT_MODEL,
    models: []
  };
  let loading = null;

  function familyOf(id) {
    const raw = String(id || '').toLowerCase();
    const v = raw.replace(/^(?:codebuddy|codex|claude-code|opencode|cursor|agy|kimi|pi|dsh|zcode):/, '').split('/').at(-1);
    if (/^(?:claude|anthropic|opus|sonnet|haiku|fable)(?:$|[-_.\s:\d])/.test(v)) return 'claude';
    if (/^composer(?:$|[-_.\s:\d])/.test(v) || (raw.startsWith('cursor:') && /^auto(?:-smart)?$/.test(v))) return 'cursor';
    if (v.startsWith('gpt') || v.includes('codex')) return 'gpt';
    if (v.startsWith('glm')) return 'glm';
    if (v.startsWith('gemini')) return 'gemini';
    if (/^(?:cursor-)?grok(?:$|[-_.\s:\d])/.test(v)) return 'grok';
    if (/^muse(?:$|[-_.\s:\d])/.test(v)) return 'muse';
    if (/^(?:kimi|k[23])(?:$|[-_.\s:])/.test(v)) return 'kimi';
    if (/^moonshot(?:ai)?(?:$|[-_.\s:\d])/.test(v)) return 'moonshot';
    if (/^(?:qwen|qvq|alibaba)(?:$|[-_.\s:\d])/.test(v)) return 'qwen';
    if (/^(?:doubao|seed|seedream|bytedance)(?:$|[-_.\s:\d])/.test(v)) return 'doubao';
    if (/^(?:ernie|wenxin|baidu|qianfan)(?:$|[-_.\s:\d])/.test(v)) return 'qianfan';
    if (v.startsWith('deepseek')) return 'deepseek';
    if (v.startsWith('minimax')) return 'minimax';
    if (v.startsWith('hy') || v.includes('hunyuan')) return 'hunyuan';
    if (v.startsWith('mimo') || v.startsWith('xiaomi')) return 'mimo';
    if (v === 'echo') return 'echo';
    return 'other';
  }
  // engineOf names the CLI that runs a model: catalog entries carry it, and a
  // saved "codex:…" id that the viewer cannot list still keeps its prefix.
  function engineOf(id, source = catalog) {
    const listed = (source.models || []).find(m => m.id === id);
    if (listed) return listed.engine || 'codebuddy';
    const value = String(id || '');
    const prefix = value.slice(0, Math.max(0, value.indexOf(':')));
    return Object.hasOwn(CLI_ICON, prefix) ? prefix : 'codebuddy';
  }
  function modelMeta(id) {
    const value = id || DEFAULT_MODEL;
    const listed = catalog.models.find(m => m.id === value || ('codebuddy:' + m.id === value && !m.engine));
    if (listed) return {...listed, id: value};
    return {id: value, family: familyOf(value), name: value === DEFAULT_MODEL ? '默认' : value};
  }
  function concreteModelId(id) {
    const value = String(id || '').trim();
    const separator = value.indexOf(':');
    const prefix = value.slice(0, Math.max(0, separator));
    const qualified = Object.hasOwn(CLI_ICON, prefix);
    const engine = qualified ? prefix : 'codebuddy';
    const model = qualified ? value.slice(separator + 1) : value;
    return model === DEFAULT_MODEL || (engine === 'codebuddy' && model === 'default-model') || !model ? '' : value;
  }
  function fillModelIcon(el, family, id) {
    if (!el) return;
    if (!family || family === 'other') family = familyOf(id);
    el.dataset.family = family || 'other';
    const src = FAMILY_ICON[family];
    if (src) {
      el.innerHTML = `<img src="${src}" alt="">` + (family === 'kimi' ? '<img src="/images/credentials/kimi-dark.svg" alt="">' : '');
      return;
    }
    el.textContent = FAMILY_MARK[family] || String(id || 'AI').slice(0, 1).toUpperCase();
  }
  function creditLabel(item) {
    const credits = String(item?.credits || '').trim();
    if (!credits) return '';
    return credits.endsWith('credits') ? credits : credits + ' credits';
  }
  // paint draws a catalog entry into a <button class="ai-model-toggle">.
  function paint(toggle, selectedId) {
    if (!toggle) return;
    const meta = modelMeta(selectedId);
    const icon = toggle.querySelector('.ai-model-icon');
    if (icon) fillModelIcon(icon, meta.family || familyOf(meta.id), meta.id);
    const label = toggle.querySelector('[data-model-label]');
    if (label) label.textContent = meta.name || meta.id;
    const credits = creditLabel(meta);
    toggle.title = credits ? `${meta.name || meta.id} ${credits}` : (meta.id || '');
  }
  // paintItem draws an arbitrary {id,name,family,credits} item (agent efforts,
  // executor models) into the same toggle chrome.
  function paintItem(toggle, item) {
    if (!toggle) return;
    const id = item?.id || '';
    const icon = toggle.querySelector('.ai-model-icon');
    if (icon) fillModelIcon(icon, item?.family || familyOf(id), id);
    const label = toggle.querySelector('[data-model-label]');
    if (label) label.textContent = item?.name || id || '选择模型';
    const credits = creditLabel(item);
    toggle.title = credits ? `${item?.name || id} ${credits}` : (item?.name || id || '');
  }
  // renderOptions renders any {id,name,family,credits,icon} list; icon:false
  // skips the icon slot (effort levels, custom model entry).
  function renderOptions(menu, items, selectedId, onPick) {
    if (!menu) return;
    menu.replaceChildren();
    for (const item of items || []) {
      const opt = document.createElement('button');
      opt.type = 'button';
      opt.setAttribute('role', 'option');
      opt.setAttribute('aria-selected', String(item.id === selectedId));
      opt.className = 'ai-model-option' + (item.id === selectedId ? ' is-active' : '');
      opt.dataset.id = item.id;
      if (item.icon !== false) {
        const icon = document.createElement('span');
        icon.className = 'ai-model-icon';
        fillModelIcon(icon, item.family || familyOf(item.id), item.id);
        opt.append(icon);
      }
      const label = document.createElement('span');
      label.className = 'ai-model-name';
      label.textContent = item.name || item.id;
      label.title = item.name ? `${item.name} (${item.id})` : item.id;
      const credits = document.createElement('span');
      credits.className = 'ai-model-credits';
      credits.textContent = creditLabel(item);
      opt.append(label, credits);
      opt.onclick = () => {
        try { onPick(item.id); } finally {
          menu.hidden = true;
          const toggle = menu.parentElement?.querySelector('[data-model-toggle]');
          if (toggle) toggle.setAttribute('aria-expanded', 'false');
        }
      };
      menu.append(opt);
    }
  }
  function renderList(menu, selectedId, onPick) {
    renderOptions(menu, catalog.models || [], selectedId, onPick);
  }
  function featurePickerHTML(modelName = '') {
    return `<select class="select" data-feature-executor aria-label="选择执行器" disabled><option value="">执行器</option></select>
      <select class="select" data-feature-model ${modelName ? 'name="' + modelName + '"' : ''} aria-label="选择模型" disabled><option value="">模型</option></select>`;
  }
  function qualifiedModel(engine, id) {
    return id.startsWith(engine + ':') ? id : engine + ':' + id;
  }
  function featureExecutors(source, allowRunnerLogin = false) {
    const engines = (source.engines || []).filter(engine => (engine.personal ?? engine.configured) || (allowRunnerLogin && engine.id === 'codex' && engine.runnerLogin))
      .map(engine => ({...engine, models: []}));
    for (const model of source.models || []) {
      if (!concreteModelId(model.id)) continue;
      const engine = engines.find(engine => engine.id === engineOf(model.id, source));
      if (engine) engine.models.push({...model, id: qualifiedModel(engine.id, model.id)});
    }
    return engines;
  }
  function preferredFeatureModel(source, executor, models) {
    if (!executor) return '';
    const preferred = source.preferences?.executor === executor && concreteModelId(source.preferences.model);
    const providerDefault = executor === 'codebuddy' && concreteModelId(source.default);
    for (const id of [preferred, providerDefault]) {
      if (id && models.some(item => item.id === qualifiedModel(executor,id))) return qualifiedModel(executor,id);
    }
    return models[0]?.id || '';
  }
  function bindFeaturePicker(host, {model = '', legacyModel = '', readOnly = false, keepSaved = false, allowRunnerLogin = false, onChange, loadCatalog = fetchCatalog} = {}) {
    if (!host || host.modelPickerReady) return host?.modelPickerReady;
    const executor = host.querySelector('[data-feature-executor]');
    const models = host.querySelector('[data-feature-model]');
    if (!executor || !models) return;
    const status = host.querySelector('[data-feature-status]');
    const showStatus = text => { if (status) { status.textContent = text; status.hidden = !text; } };
    host.modelPickerReady = loadCatalog().then(source => {
      if (!host.isConnected) return;
      const engines = featureExecutors(source, allowRunnerLogin);
      let selected = concreteModelId(model || (!source.preferences?.executor && legacyModel));
      const savedExecutor = selected && engineOf(selected, source);
      let engine = engines.find(item => item.id === savedExecutor);
      if (keepSaved && savedExecutor && !engine) {
        const saved = source.engines?.find(item => item.id === savedExecutor);
        engine = {id: savedExecutor, name: saved?.name || savedExecutor, models: [], unavailable: true, runnerLoginError: saved?.runnerLoginError};
        engines.push(engine);
      }
      if (engine && !engine.unavailable) selected = qualifiedModel(engine.id, selected);
      if (keepSaved && selected && engine && !engine.models.some(item => item.id === selected)) {
        engine.models.push({id: selected, name: modelMeta(selected).name});
      }
      if (!engine?.models.some(item => item.id === selected)) {
        selected = '';
        engine = engines.find(item => item.id === source.preferences?.executor && item.models.length && !item.unavailable) ||
          engines.find(item => item.models.length && !item.unavailable) || engines[0];
      }
      executor.replaceChildren(...engines.map(item => {
        const option = new Option(item.unavailable ? `${item.name}（未配置）` : item.name, item.id);
        option.disabled = item.unavailable || !item.models.length;
        return option;
      }));
      if (!engine) executor.prepend(new Option('暂无可用执行器', ''));
      executor.value = engine?.id || '';
      executor.disabled = readOnly || !engines.some(item => item.models.length && !item.unavailable);

      const paintStatus = current => {
        if (!allowRunnerLogin) return;
        if (current?.runnerLogin) showStatus('当前目录来自你的本人默认执行机器；每次执行仍会校验实际执行者的登录与模型权限。');
        else if (current?.unavailable || !engines.some(item => item.models.length && !item.unavailable)) {
          showStatus(current?.runnerLoginError || source.engines?.find(item => item.id === 'codex')?.runnerLoginError || '请在个人配置填写 API Key，或配置本人默认执行机器并登录 Codex。');
        } else showStatus('');
      };
      const remembered = new Map();
      const paintModels = (current, value) => {
        const items = current?.models || [];
        const next = value || preferredFeatureModel(source, current?.id, items);
        models.replaceChildren(...items.map(item => new Option(item.name || item.id, item.id)));
        if (!items.length) models.append(new Option('暂无可选模型', ''));
        models.value = next;
        models.disabled = readOnly || current?.unavailable || !items.length;
      };
      paintModels(engine, selected);
      paintStatus(engine);
      executor.onchange = () => {
        if (engine) remembered.set(engine.id, models.value);
        engine = engines.find(item => item.id === executor.value);
        paintModels(engine, remembered.get(engine?.id));
        paintStatus(engine);
        onChange?.(models.value);
      };
      models.onchange = () => onChange?.(models.value);
    }).catch(error => {
      if (!host.isConnected) return;
      const saved = keepSaved && concreteModelId(model);
      executor.replaceChildren(new Option(saved ? engineOf(saved) + '（目录不可用）' : '暂无可用执行器', saved ? engineOf(saved) : ''));
      models.replaceChildren(new Option(saved || '暂无可选模型', saved || ''));
      executor.value = saved ? engineOf(saved) : '';
      models.value = saved || '';
      executor.disabled = models.disabled = true;
      showStatus((error?.message || '模型列表加载失败') + '，请检查项目权限和执行机器后重试。');
    });
    return host.modelPickerReady;
  }
  async function fetchCatalog(path = '/api/assistant/models') {
    const resp = await fetch(path, {headers: {Accept: 'application/json'}, credentials: 'same-origin'});
    if (!resp.ok) throw new Error(`模型列表加载失败（${resp.status}）`);
    return resp.json();
  }
  // Share the in-flight request and retain the last catalog on a refresh failure.
  function load(options) {
    const refresh = !!(options && options.refresh);
    const path = refresh ? '/api/assistant/models?refresh=1' : '/api/assistant/models';
    if (!loading || refresh) {
      loading = fetchCatalog(path).then(data => {
        if (Array.isArray(data?.models)) {
          const models = data.models.filter(m => concreteModelId(m.id));
          catalog = {default: data.default || DEFAULT_MODEL, models, engines: data.engines || [], preferences: data.preferences};
        }
        return catalog;
      }).catch(() => catalog).finally(() => { loading = null; });
    }
    return loading;
  }
  window.AgentFlowAssistantModels = {
    DEFAULT: DEFAULT_MODEL,
    catalog: () => catalog,
    cliIcon: id => Object.hasOwn(CLI_ICON, id) ? '/images/credentials/' + CLI_ICON[id] : '',
    bindFeaturePicker,
    concreteModelId,
    engineOf,
    familyOf,
    featureExecutors,
    featurePickerHTML,
    fetchCatalog,
    load,
    modelIcon: item => FAMILY_ICON[item?.family || familyOf(item?.id)] || '',
    paint,
    paintItem,
    preferredFeatureModel,
    renderList,
    renderOptions
  };
})();
