// Both the SOP editor / run modal and the conversation composer use the same selection UI.
window.editKnowledgeRefs = async function editKnowledgeRefs(project, refs, save) {
  // Shared dialog renders in both the platform console and the native-chat iframe.
  // Unlike the console, the iframe must not rely on a document-wide translator.
  const copy = (zh, en, vi) => {
    if (typeof window.lfT === 'function') return window.lfT(zh, en, vi);
    let lang = document.documentElement.dataset.lang;
    if (!['zh', 'en', 'vi'].includes(lang)) {
      try { const saved = localStorage.getItem('loopforge.lang'); lang = ['zh', 'en', 'vi'].includes(saved) ? saved : 'vi'; } catch { lang = 'vi'; }
    }
    return lang === 'vi' ? vi : lang === 'en' ? en : zh;
  };
  // Exact, known API validation copy only. Never rewrite connector names/IDs or
  // arbitrary user data; keep unrecognized diagnostics untouched.
  const errorCopy = raw => {
    const message = String(raw || '');
    const dictionary = [
      ['知识库来源失效或未授权：', 'Knowledge source expired or unauthorized: ', 'Nguồn tri thức đã hết hiệu lực hoặc chưa được cấp quyền: '],
      ['无法校验子知识库范围', 'Could not validate sub-source scope', 'Không thể xác minh phạm vi kho tri thức con'],
      ['知识库 MCP 服务不可用或调用失败', 'Knowledge MCP is unavailable or failed', 'MCP kho tri thức không khả dụng hoặc gọi thất bại'],
      ['知识库连接器不存在或无权访问', 'Knowledge connector missing or unauthorized', 'Connector kho tri thức không tồn tại hoặc không có quyền truy cập'],
      ['知识服务探测超时', 'Knowledge service probe timed out', 'Hết thời gian kiểm tra dịch vụ tri thức'],
      ['知识连接器标识为空或重复', 'Connector ID is empty or duplicated', 'ID connector trống hoặc bị trùng'],
      ['全部范围不能同时指定来源', 'All sources cannot be combined with an allowlist', 'Không thể chọn tất cả nguồn và danh sách nguồn cụ thể cùng lúc'],
      ['指定范围至少需要一个来源', 'Select at least one source', 'Hãy chọn ít nhất một nguồn'],
      ['无效的知识库范围模式', 'Invalid knowledge scope mode', 'Chế độ phạm vi kho tri thức không hợp lệ'],
      ['知识库标识不能为空', 'Knowledge source ID is required', 'Cần nhập ID nguồn tri thức'],
    ];
    for (const [zh, en, vi] of dictionary) {
      if (message.includes(zh)) return message.replace(zh, copy(zh, en, vi));
    }
    return message;
  };
  // Built-in connector *type* labels are platform metadata, not user-defined
  // connector names. Translate exact known types, leave custom types unchanged.
  const connectorTypeCopy = raw => {
    const types = [
      ['Notion 知识库', 'Notion knowledge base', 'Kho tri thức Notion'],
      ['飞书知识库 / 云文档', 'Feishu knowledge base / cloud documents', 'Kho tri thức Feishu / tài liệu đám mây'],
      ['WeKnora 知识库', 'WeKnora knowledge base', 'Kho tri thức WeKnora'],
      ['Obsidian 本地知识库', 'Obsidian local knowledge base', 'Kho tri thức cục bộ Obsidian'],
      ['思源笔记（SiYuan）', 'SiYuan Notes', 'Ghi chú SiYuan'],
      ['通用知识 MCP（Streamable HTTP）', 'Generic knowledge MCP (Streamable HTTP)', 'MCP tri thức chung (Streamable HTTP)'],
    ];
    const match = types.find(([zh]) => zh === raw);
    return match ? copy(...match) : raw;
  };
  const getRefId = r => String(r?.connectorId || r?.mcpServerId || '').trim();
  const parseSourceDisplay = (rawName, rawId) => {
    const text = String(rawName || rawId || '').trim();
    const m = text.match(/^\[([^\]]+)\]\s*(.+)$/);
    if (m) return { name: m[2].trim(), space: m[1].trim() };
    return { name: text, space: '' };
  };

  const dialog = document.createElement('dialog');
  dialog.className = 'knowledge-ref-dialog';

  const head = document.createElement('div');
  head.className = 'kr-head';
  const title = document.createElement('h3');
  title.textContent = copy('关联我的知识库', 'Link my knowledge base', 'Liên kết kho tri thức của tôi');
  const lead = document.createElement('p');
  lead.className = 'kr-lead';
  lead.textContent = copy('选择当前对话、节点或本次运行可只读检索的个人知识库连接器。', 'Choose personal knowledge connectors for read-only retrieval in this conversation, node, or run.', 'Chọn connector kho tri thức cá nhân để truy xuất chỉ đọc trong cuộc trò chuyện, bước hoặc lượt chạy này.');
  const sublead = document.createElement('p');
  sublead.className = 'kr-sublead';
  sublead.textContent = copy('仅展示你本人已启用的连接器；凭证加密托管在服务端，不会进入执行沙箱，且只放行只读工具。', 'Only your enabled connectors are shown. Credentials stay encrypted on the server and only read-only tools are allowed.', 'Chỉ hiển thị connector bạn đã bật. Thông tin xác thực được mã hóa trên máy chủ, không vào sandbox; chỉ cho phép công cụ chỉ đọc.');
  head.append(title, lead, sublead);

  const list = document.createElement('div');
  list.className = 'kr-list';

  const status = document.createElement('p');
  status.className = 'kr-status';
  status.setAttribute('role', 'status');

  const footer = document.createElement('div');
  footer.className = 'knowledge-ref-footer';
  const cancel = document.createElement('button');
  cancel.type = 'button';
  cancel.className = 'button ghost';
  cancel.textContent = copy('取消', 'Cancel', 'Hủy');
  cancel.onclick = () => dialog.close();
  const apply = document.createElement('button');
  apply.type = 'button';
  apply.className = 'button primary';
  apply.textContent = copy('保存', 'Save', 'Lưu');
  apply.disabled = true;
  footer.append(cancel, apply);

  dialog.append(head, list, status, footer);
  dialog.onclose = () => dialog.remove();
  document.body.append(dialog);
  dialog.showModal();

  const readers = [];
  const load = async path => {
    const sep = project ? (path.includes('?') ? '&' : '?') + 'projectId=' + encodeURIComponent(project) : '';
    const response = await fetch(path + sep);
    if (!response.ok) throw new Error(copy('知识库列表加载失败', 'Failed to load knowledge connectors', 'Không tải được danh sách connector tri thức'));
    return response.json();
  };

  const refreshApplyState = () => {
    let valid = true;
    for (const read of readers) {
      const state = read(true);
      if (state && state.error) {
        valid = false;
        break;
      }
    }
    apply.disabled = !valid;
  };

  try {
    status.textContent = copy('正在加载你的知识库连接器…', 'Loading your knowledge connectors…', 'Đang tải các connector tri thức của bạn…');
    const rawOptions = await load('/api/knowledge/reference-options');
    const options = Array.isArray(rawOptions) ? [...rawOptions] : [];
    for (const ref of (refs || [])) {
      const rid = getRefId(ref);
      if (rid && !options.some(s => s.id === rid)) {
        options.push({ id: rid, name: rid + copy('（已失效或无权限）', ' (expired or unauthorized)', ' (đã hết hiệu lực hoặc không có quyền)'), missing: true });
      }
    }

    for (const s of options) {
      const card = document.createElement('div');
      card.className = 'kr-service';

      const srvHead = document.createElement('label');
      srvHead.className = 'kr-service-head';
      const srvTitle = document.createElement('span');
      srvTitle.className = 'kr-service-title';
      const enabled = document.createElement('input');
      enabled.type = 'checkbox';
      const previous = (refs || []).find(r => getRefId(r) === s.id);
      enabled.checked = !!previous;
      srvTitle.dataset.i18nSkip = '';
      srvTitle.append(enabled, document.createTextNode(s.name || s.id));
      const srvId = document.createElement('span');
      srvId.className = 'kr-service-id';
      srvId.dataset.i18nSkip = '';
      srvId.textContent = s.typeName ? `${connectorTypeCopy(s.typeName)} · ${s.id}` : s.id;
      srvHead.append(srvTitle, srvId);
      card.append(srvHead);

      const body = document.createElement('div');
      body.className = 'kr-service-body';

      const scopeField = document.createElement('div');
      scopeField.className = 'kr-field';
      const scopeLabel = document.createElement('span');
      scopeLabel.className = 'kr-label';
      scopeLabel.textContent = copy('可检索范围', 'Search scope', 'Phạm vi truy xuất');
      const mode = document.createElement('select');
      mode.className = 'kr-control';
      mode.add(new Option(copy('该连接器可读的全部来源', 'All sources readable by this connector', 'Tất cả nguồn có thể đọc của connector này'), 'all'));
      mode.add(new Option(copy('仅指定子知识库', 'Only selected sub-sources', 'Chỉ các kho tri thức con được chọn'), 'allowlist'));
      mode.value = (previous?.mode === 'allowlist' || previous?.sources?.length) ? 'allowlist' : 'all';
      scopeField.append(scopeLabel, mode);

      const allowField = document.createElement('div');
      allowField.className = 'kr-field';
      const allowLabelRow = document.createElement('div');
      allowLabelRow.className = 'kr-label-row';
      const allowLabel = document.createElement('span');
      allowLabel.className = 'kr-label';
      allowLabel.textContent = copy('选择子知识库', 'Select sub-sources', 'Chọn kho tri thức con');
      const allowCount = document.createElement('span');
      allowCount.className = 'kr-count';
      allowLabelRow.append(allowLabel, allowCount);

      const choices = document.createElement('div');
      choices.className = 'kr-sources';

      const adv = document.createElement('details');
      adv.className = 'kr-advanced';
      const advSum = document.createElement('summary');
      advSum.textContent = copy('高级：手动输入或查看来源 ID', 'Advanced: enter or inspect source IDs', 'Nâng cao: nhập hoặc xem ID nguồn');
      const sourcesInput = document.createElement('input');
      sourcesInput.className = 'kr-control';
      sourcesInput.placeholder = copy('来源 ID，以逗号分隔', 'Source IDs, separated by commas', 'ID nguồn, phân cách bằng dấu phẩy');
      sourcesInput.dataset.i18nSkipAttrs = 'aria-label';
      sourcesInput.setAttribute('aria-label', copy(`${s.name || s.id}允许的来源 ID`, `Allowed source IDs for ${s.name || s.id}`, `ID nguồn được phép cho ${s.name || s.id}`));
      sourcesInput.value = (previous?.sources || []).join(', ');
      adv.append(advSum, sourcesInput);

      allowField.append(allowLabelRow, choices, adv);

      const canScope = s.scoped !== false || !!(previous?.sources?.length);
      if (canScope) body.append(scopeField, allowField);
      card.append(body);
      list.append(card);

      const selectedSet = () => new Set(
        sourcesInput.value.split(/[,，]/).map(x => x.trim()).filter(Boolean)
      );

      const syncChoiceUI = () => {
        const ids = selectedSet();
        choices.querySelectorAll('.kr-source-row').forEach(row => {
          const cb = row.querySelector('input[type="checkbox"]');
          const on = ids.has(row.dataset.sourceId);
          if (cb) cb.checked = on;
          row.classList.toggle('selected', on);
        });
        if (mode.value === 'allowlist') {
          if (ids.size === 0) {
            allowCount.textContent = copy('请选择至少一个子知识库', 'Select at least one sub-source', 'Hãy chọn ít nhất một kho tri thức con');
            allowCount.className = 'kr-count warn';
          } else {
            allowCount.textContent = copy(`已选 ${ids.size} 个子知识库`, `${ids.size} ${ids.size === 1 ? 'sub-source' : 'sub-sources'} selected`, `Đã chọn ${ids.size} kho tri thức con`);
            allowCount.className = 'kr-count ok';
          }
        } else {
          allowCount.textContent = '';
          allowCount.className = 'kr-count';
        }
        refreshApplyState();
      };

      let loaded = false;
      const update = async () => {
        body.hidden = !enabled.checked || !canScope;
        mode.disabled = !enabled.checked;
        const showAllow = enabled.checked && canScope && mode.value === 'allowlist';
        allowField.hidden = !showAllow;

        if (showAllow && !loaded && !s.missing) {
          loaded = true;
          choices.replaceChildren();
          const pendingRow = document.createElement('div');
          pendingRow.className = 'kr-source-row';
          const pendingMeta = document.createElement('span');
          pendingMeta.className = 'kr-source-meta';
          pendingMeta.textContent = copy('正在加载子知识库列表…', 'Loading sub-sources…', 'Đang tải danh sách kho tri thức con…');
          pendingRow.append(pendingMeta);
          choices.append(pendingRow);
          try {
            const response = await fetch(`/api/knowledge/connectors/${encodeURIComponent(s.id)}/sources`);
            if (!response.ok) throw new Error(copy('子知识库列表加载失败', 'Failed to load sub-sources', 'Không tải được danh sách kho tri thức con'));
            const available = await response.json();
            const items = Array.isArray(available) ? available : [];
            choices.innerHTML = '';
            if (!items.length) {
              const emptyRow = document.createElement('div');
              emptyRow.className = 'kr-source-row';
              const emptyMeta = document.createElement('span');
              emptyMeta.className = 'kr-source-meta';
              emptyMeta.textContent = copy('该连接器未返回可细分列表，可改选「全部来源」', 'This connector returned no sub-source list. Choose all sources instead.', 'Connector không trả về danh sách kho tri thức con; bạn có thể chọn tất cả nguồn.');
              emptyRow.append(emptyMeta);
              choices.append(emptyRow);
            }
            for (const source of items) {
              const info = parseSourceDisplay(source.name, source.id);
              const row = document.createElement('label');
              row.className = 'kr-source-row';
              row.dataset.sourceId = source.id;
              const cb = document.createElement('input');
              cb.type = 'checkbox';
              const box = document.createElement('span');
              box.className = 'kr-source-info';
              const nm = document.createElement('span');
              nm.className = 'kr-source-name';
              nm.dataset.i18nSkip = '';
              nm.textContent = info.name;
              const meta = document.createElement('span');
              meta.className = 'kr-source-meta';
              meta.dataset.i18nSkip = '';
              meta.textContent = info.space ? copy(`空间：${info.space}`, `Space: ${info.space}`, `Không gian: ${info.space}`) : source.id;
              box.append(nm, meta);
              row.append(cb, box);

              cb.addEventListener('change', () => {
                const ids = selectedSet();
                if (cb.checked) ids.add(source.id);
                else ids.delete(source.id);
                sourcesInput.value = [...ids].join(', ');
                syncChoiceUI();
              });
              choices.append(row);
            }
          } catch (e) {
            loaded = false;
            choices.innerHTML = '';
            const errRow = document.createElement('div');
            errRow.className = 'kr-source-row';
            const errMeta = document.createElement('span');
            errMeta.className = 'kr-source-meta';
            errMeta.textContent = e?.message || copy('子知识库列表加载失败', 'Failed to load sub-sources', 'Không tải được danh sách kho tri thức con');
            errRow.append(errMeta);
            choices.append(errRow);
          }
        }
        syncChoiceUI();
      };

      sourcesInput.addEventListener('input', syncChoiceUI);
      enabled.addEventListener('change', update);
      mode.addEventListener('change', update);
      update();

      readers.push(silent => {
        if (!enabled.checked) return null;
        if (s.missing) {
          if (silent) return { error: copy('请移除已失效连接器', 'Remove expired connectors', 'Hãy gỡ các connector đã hết hiệu lực') };
          throw new Error(copy('请移除已失效连接器：', 'Remove expired connector: ', 'Hãy gỡ connector đã hết hiệu lực: ') + s.name);
        }
        const selected = mode.value === 'allowlist' ? [...selectedSet()] : [];
        if (mode.value === 'allowlist' && !selected.length) {
          if (silent) return { error: copy('请选择至少一个子知识库', 'Select at least one sub-source', 'Hãy chọn ít nhất một kho tri thức con') };
          throw new Error(copy(`请为「${s.name || s.id}」选择至少一个子知识库`, `Select at least one sub-source for “${s.name || s.id}”`, `Chọn ít nhất một kho tri thức con cho “${s.name || s.id}”`));
        }
        return { connectorId: s.id, mode: mode.value, sources: selected };
      });
    }

    if (options.length) {
      status.textContent = '';
    } else {
      status.textContent = copy('你还没有可用的个人知识库连接器。', 'You have no available personal knowledge connectors.', 'Bạn chưa có connector kho tri thức cá nhân khả dụng.');
      const goBtn = document.createElement('button');
      goBtn.type = 'button';
      goBtn.className = 'button ghost small kr-goto-kb';
      goBtn.textContent = copy('去「我的知识库」添加连接器', 'Open My Knowledge to add a connector', 'Vào “Kho tri thức của tôi” để thêm connector');
      goBtn.onclick = () => {
        dialog.close();
        if (typeof window.switchView === 'function') {
          window.switchView('knowledge');
        } else if (window.parent && window.parent !== window) {
          window.parent.postMessage({ type: 'agentflow-chat-open-view', view: 'knowledge' }, window.location.origin);
        } else {
          window.location.assign('/#knowledge');
        }
      };
      list.append(goBtn);
    }
    refreshApplyState();

    apply.onclick = async () => {
      apply.disabled = true;
      status.className = 'kr-status';
      status.textContent = copy('正在校验并保存…', 'Validating and saving…', 'Đang xác minh và lưu…');
      try {
        const nextRefs = readers.map(read => read(false)).filter(Boolean);
        const sep = project ? '?projectId=' + encodeURIComponent(project) : '';
        const response = await fetch('/api/knowledge/reference-check' + sep, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ knowledgeRefs: nextRefs }),
        });
        if (!response.ok) {
          const errPayload = await response.json().catch(() => ({}));
          throw new Error(errorCopy(errPayload.error) || copy('引用校验失败', 'Knowledge reference validation failed', 'Xác minh tham chiếu tri thức thất bại'));
        }
        await save(nextRefs);
        dialog.close();
      } catch (e) {
        status.className = 'kr-status error';
        status.textContent = errorCopy(e.message);
        refreshApplyState();
      }
    };
  } catch (e) {
    status.className = 'kr-status error';
    status.textContent = errorCopy(e.message);
  }
};
