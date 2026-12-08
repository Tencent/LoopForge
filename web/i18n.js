// Runtime UI translation. The app renders Chinese copy directly; in English and Vietnamese
// modes this layer rewrites text nodes and a few attributes as they appear,
// using the zh→en dictionary in i18n-en.js. Vietnamese falls back to English for future missing entries; Chinese mode is a no-op.
(() => {
  const root = document.documentElement;
  const lang = ['zh', 'en', 'vi'].includes(root.dataset.lang) ? root.dataset.lang : 'vi';
  window.lfLang = () => lang;
  window.lfSetLang = next => {
    const value = ['zh', 'en', 'vi'].includes(next) ? next : 'vi';
    const current = ['zh', 'en', 'vi'].includes(root.dataset.lang) ? root.dataset.lang : 'vi';
    if (value === current || root.classList.contains('lang-leaving')) return;
    window.lfLanguageCookie?.(value);
    try { localStorage.setItem('loopforge.lang', value); } catch { /* A blocked store keeps the previous language after reload. */ }
    // Let forms save drafts before the language switch forces a reload.
    try { window.dispatchEvent(new Event('loopforge:lang-leave')); } catch { /* Listeners must not block the switch. */ }
    const groups = [...document.querySelectorAll('.lang-switch')];
    for (const group of groups) {
      group.querySelectorAll('[data-lang-value]').forEach(btn => {
        const on = btn.dataset.langValue === value;
        btn.classList.toggle('active', on);
        btn.setAttribute('aria-checked', String(on));
      });
    }
    const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (reduce) { location.reload(); return; }
    try { sessionStorage.setItem('loopforge.lang.motion', 'in'); } catch { /* Fade-in is skipped when the flag cannot be stored. */ }
    root.classList.add('lang-leaving');
    let done = false;
    const finish = () => { if (!done) { done = true; location.reload(); } };
    const indicator = groups.find(group => group.getClientRects().length)?.querySelector(':scope > [data-sliding-indicator]');
    if (indicator) {
      indicator.addEventListener('transitionend', event => {
        if (event.target === indicator && (event.propertyName === 'transform' || event.propertyName === 'width')) finish();
      });
    }
    setTimeout(finish, 560);
  };
  // Runtime values may supply Vietnamese explicitly rather than falling back to English.
  window.lfT = (zh, en, vi) => lang === 'vi'
    ? (vi ?? (Object.hasOwn(window.LF_I18N_VI || {}, zh) ? window.LF_I18N_VI[zh] : undefined) ?? (Object.hasOwn(window.LF_I18N_EXACT_VI || {}, zh) ? window.LF_I18N_EXACT_VI[zh] : undefined) ?? en ?? zh)
    : (lang === 'en' ? en : zh);

  function bindLangSwitch() {
    const current = ['zh', 'en', 'vi'].includes(root.dataset.lang) ? root.dataset.lang : 'vi';
    document.querySelectorAll('.lang-switch').forEach(group => {
      if (current === 'en') group.setAttribute('aria-label', 'Language');
      group.querySelectorAll('[data-lang-value]').forEach(btn => {
        const on = btn.dataset.langValue === current;
        if (current === 'en') {
          const chinese = btn.dataset.langValue === 'zh';
          if (chinese && btn.textContent.trim() === '中') btn.textContent = 'ZH';
          btn.setAttribute('aria-label', chinese ? 'Chinese' : btn.dataset.langValue === 'vi' ? 'Vietnamese' : 'English');
        }
        btn.classList.toggle('active', on);
        btn.setAttribute('aria-checked', String(on));
        btn.tabIndex = on ? 0 : -1;
        if (btn.dataset.langBound) return;
        btn.dataset.langBound = '1';
        btn.addEventListener('click', () => window.lfSetLang(btn.dataset.langValue));
      });
      if (!group.dataset.langKeys) {
        group.dataset.langKeys = '1';
        group.addEventListener('keydown', event => {
          if (event.altKey || event.ctrlKey || event.metaKey || !['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
          const buttons = [...group.querySelectorAll('[data-lang-value]')];
          if (!buttons.length) return;
          event.preventDefault();
          const index = Math.max(0, buttons.findIndex(btn => btn.classList.contains('active')));
          const nextIndex = event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1 : (index + (event.key === 'ArrowRight' ? 1 : -1) + buttons.length) % buttons.length;
          buttons[nextIndex].focus();
          buttons[nextIndex].click();
        });
      }
      window.AgentFlowSlidingTabs?.mount(group, { activeSelector: '.active', auto: true, compact: true, cacheKey: group.id || 'lang-switch' });
    });
  }
  function finishLangEnter() {
    if (!root.classList.contains('lang-enter')) return;
    try { sessionStorage.removeItem('loopforge.lang.motion'); } catch { /* The flag only skips the splash on the next load. */ }
    const shell = document.querySelector('.app-shell, .login-card');
    const clear = () => root.classList.remove('lang-enter', 'lang-shown');
    requestAnimationFrame(() => requestAnimationFrame(() => {
      root.classList.add('lang-shown');
      if (!shell) { clear(); return; }
      shell.addEventListener('transitionend', event => {
        if (event.target === shell && event.propertyName === 'opacity') clear();
      });
      setTimeout(clear, 700);
    }));
  }
  function startLangMotion() {
    bindLangSwitch();
    finishLangEnter();
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', startLangMotion, { once: true });
  else startLangMotion();

  // Use only exact translations and anchored platform-owned templates at server-error display boundaries.
  // Unknown diagnostics may contain user paths or arbitrary provider output.
  const serverErrorPatterns = lang === 'vi' ? [
    [/^无法重连原执行环境：agent\s*(.*?)\s*不存在$/, (_, id) => `Không thể kết nối lại môi trường thực thi cũ: vai trò/agent ${id || '(trống)'} không tồn tại`],
    [/^无法重连原执行环境：执行机器\s+(.+?)（(.+?)）当前离线$/, (_, id, name) => `Không thể kết nối lại môi trường thực thi cũ: máy thực thi ${id} (${name}) hiện ngoại tuyến`],
    [/^无法重连原执行环境：执行机器\s+(.+?)\s+暂不可用$/, (_, id) => `Không thể kết nối lại môi trường thực thi cũ: máy thực thi ${id} tạm thời không khả dụng`],
    [/^无法重连原执行环境：执行机器\s+(.+?)\s+不存在$/, (_, id) => `Không thể kết nối lại môi trường thực thi cũ: máy thực thi ${id} không tồn tại`],
    [/^无法重连原执行环境：执行机器\s+(.+?)\s+不再提供\s+(.+)$/, (_, id, provider) => `Không thể kết nối lại môi trường thực thi cũ: máy thực thi ${id} không còn hỗ trợ ${provider}`],
    [/^无法重连原执行环境：快照中不存在节点\s+(.+)$/, (_, nodeId) => `Không thể kết nối lại môi trường thực thi cũ: không tìm thấy bước ${nodeId} trong bản chụp quy trình`],
    [/^无法重连原执行环境：(.+)$/, (_, inner) => `Không thể kết nối lại môi trường thực thi cũ: ${window.lfServerErrorText(inner)}`],
    [/^启动子 LOOP：(.+)$/, (_, inner) => `Không thể khởi chạy LOOP con: ${window.lfServerErrorText(inner)}`],
    [/^子 LOOP\s+(.+?)\s+failed$/, (_, id) => `LOOP con ${id} thất bại`],
    [/^原执行机器\s+(.+?)\s+已退出平台执行池$/, (_, id) => `Máy thực thi cũ ${id} đã rời khỏi nhóm thực thi của nền tảng`],
    [/^run\s+(.+?)\s+的工作区绑定在\s+(.+?)，请在绑定实例上重试（或清理该 run 的 workspace 绑定后重试）$/, (_, id, host) => `Workspace của lượt chạy ${id} đang gắn với ${host}; hãy thử lại trên instance đó (hoặc xóa gắn kết workspace rồi thử lại)`],
    [/^执行机器任务失败：(.+)$/, (_, inner) => `Tác vụ trên máy thực thi thất bại: ${window.lfServerErrorText(inner)}`],
    [/^任务下发到执行机器\s+(.+)$/, (_, runner) => `Đã giao tác vụ tới máy thực thi ${runner}`],
    [/^执行器退出\s+(\d+)$/, (_, code) => `Trình thực thi thoát với mã ${code}`],
    [/^执行机器任务完成(.*)$/, (_, tail) => `Tác vụ trên máy thực thi hoàn tất${tail}`],
    [/^收到 Agent 节点终态：(.+)$/, (_, st) => `Đã nhận trạng thái kết thúc của bước Agent: ${st}`],
    [/^过期执行租约已接管(.*)$/, (_, tail) => `Đã tiếp quản phiên thực thi hết hạn${tail}`],
  ] : lang === 'en' ? [
    [/^无法重连原执行环境：agent\s*(.*?)\s*不存在$/, (_, id) => `Cannot reconnect to original execution environment: agent ${id || '(empty)'} does not exist`],
    [/^无法重连原执行环境：执行机器\s+(.+?)（(.+?)）当前离线$/, (_, id, name) => `Cannot reconnect to original execution environment: runner ${id} (${name}) is currently offline`],
    [/^无法重连原执行环境：执行机器\s+(.+?)\s+暂不可用$/, (_, id) => `Cannot reconnect to original execution environment: runner ${id} is temporarily unavailable`],
    [/^无法重连原执行环境：执行机器\s+(.+?)\s+不存在$/, (_, id) => `Cannot reconnect to original execution environment: runner ${id} does not exist`],
    [/^无法重连原执行环境：执行机器\s+(.+?)\s+不再提供\s+(.+)$/, (_, id, provider) => `Cannot reconnect to original execution environment: runner ${id} no longer provides ${provider}`],
    [/^无法重连原执行环境：快照中不存在节点\s+(.+)$/, (_, nodeId) => `Cannot reconnect to original execution environment: step ${nodeId} was not found in workflow snapshot`],
    [/^无法重连原执行环境：(.+)$/, (_, inner) => `Cannot reconnect to original execution environment: ${window.lfServerErrorText(inner)}`],
    [/^启动子 LOOP：(.+)$/, (_, inner) => `Failed to start child LOOP: ${window.lfServerErrorText(inner)}`],
    [/^子 LOOP\s+(.+?)\s+failed$/, (_, id) => `Child LOOP ${id} failed`],
    [/^原执行机器\s+(.+?)\s+已退出平台执行池$/, (_, id) => `Original runner ${id} left the platform execution pool`],
    [/^run\s+(.+?)\s+的工作区绑定在\s+(.+?)，请在绑定实例上重试（或清理该 run 的 workspace 绑定后重试）$/, (_, id, host) => `Run ${id}'s workspace is bound to ${host}; retry on that instance (or clear the workspace binding and retry)`],
    [/^执行机器任务失败：(.+)$/, (_, inner) => `Runner task failed: ${window.lfServerErrorText(inner)}`],
    [/^任务下发到执行机器\s+(.+)$/, (_, runner) => `Dispatched task to runner ${runner}`],
    [/^执行器退出\s+(\d+)$/, (_, code) => `Executor exited with code ${code}`],
    [/^执行机器任务完成(.*)$/, (_, tail) => `Runner task completed${tail}`],
    [/^收到 Agent 节点终态：(.+)$/, (_, st) => `Received Agent step terminal state: ${st}`],
    [/^过期执行租约已接管(.*)$/, (_, tail) => `Took over expired execution lease${tail}`],
  ] : [];
  window.lfServerErrorText = value => {
    const raw = String(value ?? '');
    const source = lang === 'vi' ? window.LF_I18N_VI : lang === 'en' ? window.LF_I18N_EN : null;
    if (!source) return raw;
    if (Object.hasOwn(source, raw)) return source[raw];
    for (const [re, rep] of serverErrorPatterns) {
      if (re.test(raw)) return raw.replace(re, rep);
    }
    return raw;
  };
  if (lang === 'zh') return;

  // Broad fragments are only the established platform dictionary. Tencent's
  // exact English catalog includes sentence fragments and command-like strings:
  // never allow those entries to replace substrings in user-authored content.
  const fragmentsDict = lang === 'vi'
    ? {...(window.LF_I18N_EN || {}), ...(window.LF_I18N_VI || {})}
    : (window.LF_I18N_EN || {});
  const exactDict = lang === 'vi'
    ? (window.LF_I18N_EXACT_VI || {})
    : (window.LF_I18N_EXACT_EN || {});
  const dict = {...fragmentsDict, ...exactDict};
  const HAN = /[\u3400-\u9fff\u300c\u300d\uff0c\u3002\uff1a\uff08\uff09\u3001\uff1b\uff01\uff1f]/;
  const SKIP = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'CODE', 'PRE', 'NOSCRIPT']);
  const SKIP_SEL = '[data-i18n-skip],.monaco-editor,.xterm,.log-line,.run-log,.markdown-body,[contenteditable="true"]';
  // User-authored text is opaque, including whole-string dictionary collisions.
  // Platform labels should be separate DOM nodes outside these data selectors.
  const DATA_SEL = '[data-i18n-data],.ai-user-bubble,.ai-think-body,.collab-process-body,.collab-list-item,.issue-title-cell b,#issueDetailTitle,.detail-desc,.comment-row p';
  const ATTRS = ['placeholder', 'title', 'aria-label', 'data-tip', 'data-tooltip', ...(lang === 'vi' ? ['data-meta'] : [])];
  // data-i18n-data-attrs="aria-label title" marks only those attributes as
  // user data, for an element whose own copy must still be translated (a card
  // labelled with the asset name it shows).
  const dataAttr = (el, name) => !!el.closest(DATA_SEL) || (el.getAttribute('data-i18n-data-attrs') || '').split(/\s+/).includes(name);
  // A component may already write a localized title containing user-owned data.
  const skipAttr = (el, name) => (el.getAttribute('data-i18n-skip-attrs') || '').split(/\s+/).includes(name);
  const apiErrors = window.LF_I18N_API_ERRORS_EN || {};
  const fragmentKeys = Object.keys(fragmentsDict).filter(key => key.length > 1 && !Object.hasOwn(apiErrors, key)).sort((a, b) => b.length - a.length);
  const fragmentHan = /[\u3400-\u9fff]/;
  const groupFragments = keys => {
    const groups = new Map();
    for (const key of keys) {
      const candidates = groups.get(key[0]) || [];
      candidates.push(key);
      groups.set(key[0], candidates);
    }
    return groups;
  };
  const fragments = groupFragments(fragmentKeys);
  const sentences = groupFragments(fragmentKeys.filter(key => key.length >= 6 && HAN.test(key)));
  // Match the longest platform fragment without compiling a giant regular expression.
  // Exact-only entries are intentionally excluded from substring matching.
  function replaceFragments(text, groups, bounded) {
    let out = '';
    let previousEnd = 0;
    for (let i = 0; i < text.length; i++) {
      const candidates = groups.get(text[i]);
      if (!candidates || (bounded && i > 0 && fragmentHan.test(text[i - 1]))) continue;
      const key = candidates.find(candidate => text.startsWith(candidate, i) &&
        (!bounded || !fragmentHan.test(text[i + candidate.length] || '')));
      if (!key) continue;
      out += text.slice(previousEnd, i) + fragmentsDict[key];
      previousEnd = i + key.length;
      i = previousEnd - 1;
    }
    return previousEnd ? out + text.slice(previousEnd) : text;
  }
  const punct = [[/，/g, ', '], [/。/g, '. '], [/：/g, ': '], [/；/g, '; '], [/、/g, ', '], [/！/g, '! '], [/？/g, '? '], [/（/g, ' ('], [/）/g, ') '], [/「|」/g, '"'], [/『|』/g, '"']];
  const isVi = lang === 'vi';
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const UNITS = isVi ? {次: ['lần', 'lần'], 步: ['bước', 'bước'], 轮: ['vòng', 'vòng'], 项: ['mục', 'mục'], 个: ['', ''], 台: ['máy', 'máy'], 条: ['', ''], 篇: ['tài liệu', 'tài liệu']} : {次: ['time', 'times'], 步: ['step', 'steps'], 轮: ['round', 'rounds'], 项: ['item', 'items'], 个: ['', ''], 台: ['', ''], 条: ['', ''], 篇: ['doc', 'docs']};
  // Translate counted nouns before a fragment such as 个任务 can hide the number.
  // Only a count that stands apart from other Chinese text is UI copy ("3 个模型",
  // "每 10 次"). One inside a name such as "每 2 次重试的修复 LOOP（3 个模型）" is
  // what the user typed, and rewriting it would leave "Every 2 runs重试的修复…".
  const CJK = '[\\u3000-\\u303f\\u3400-\\u9fff\\uf900-\\ufaff\\uff00-\\uffef]';
  const counted = body => new RegExp(`(?<!${CJK}\\s*)${body}(?!\\s*${CJK})`, 'g');
  const countedNouns = [
    [counted('(?:共\\s*)?(\\d+)\\s*个自定义模型'), (_, n) => isVi ? `${n} mô hình tùy chỉnh` : `${n} custom model${n === '1' ? '' : 's'}`],
    [counted('(?:共\\s*)?(\\d+)\\s*个模型'), (_, n) => isVi ? `${n} mô hình` : `${n} model${n === '1' ? '' : 's'}`],
    [counted('(?:共\\s*)?(\\d+)\\s*个任务'), (_, n) => isVi ? `${n} tác vụ` : `${n} task${n === '1' ? '' : 's'}`],
    [counted('每\\s*(\\d+)\\s*次'), (_, n) => isVi ? `Mỗi ${n} lần chạy` : `Every ${n} run${n === '1' ? '' : 's'}`],
    [/每\s*(\d+)\s*分钟/g, (_, n) => sharedCopy(`Every ${n} min`, `Mỗi ${n} phút`)],
  ];
  const patterns = [
    // Dynamic provider errors must be translated before individual text fragments.
    ...(isVi ? [
      [/^((?:Claude Code|Codex|CodeBuddy|OpenCode|Cursor|Kimi Code|Pi|ZCode):\s*)?请先在个人配置中配置 (.+?) API Key 后再使用 \2 (?:模型|Mô hình)$/, (_, prefix, engine) => (prefix || '') + 'Chưa cấu hình ' + engine + ' API Key trong Cấu hình cá nhân. Hãy lưu API Key và Base URL của nhà cung cấp (nếu dùng gateway) trước khi chọn mô hình ' + engine + '.'],
    ] : []),
    // Vietnamese-only user-facing API validation messages. Never rewrite SOP identifiers.
    ...(isVi ? [
      [/^SOP ([A-Za-z0-9._:\/-]+) 不存在$/, (_, id) => `Không tìm thấy SOP ${id}`],
      [/^SOP ([A-Za-z0-9._:\/-]+) 不属于当前项目$/, (_, id) => `SOP ${id} không thuộc dự án hiện tại`],
    ] : []),
    // LOOP trace detection summary (internal/runeval/sop_detection.go)
    [/发现\s*(\d+)\s*条运行轨迹问题/g, (_, n) => isVi ? `Phát hiện ${n} vấn đề trong dấu vết chạy` : `Found ${n} run trace issue${n === '1' ? '' : 's'}`],
    // Before the generic step counter, or it becomes half-translated.
    [/第\s*(\d+)\s*步[，,]\s*共\s*(\d+)\s*步/g, (_, step, total) => isVi ? `Bước ${step} / ${total}` : `Step ${step} of ${total}`],
    [/第\s*(\d+)\s*(?:阶段|Stage)/g, isVi ? 'Giai đoạn $1' : 'Stage $1'],
    [/第\s*(\d+)\s*(?:轮|Round)/g, isVi ? 'Lượt $1' : 'Round $1'],
    [/ · (高|中|低) · /g, (_, p) => ` · ${(isVi ? {高: 'Cao', 中: 'Trung bình', 低: 'Thấp'} : {高: 'High', 中: 'Medium', 低: 'Low'})[p]} · `],
    [/入\s*(\d+)\s*\/\s*出\s*(\d+)/g, isVi ? 'Vào $1 / Ra $2' : 'In $1 / Out $2'],
    [/(\d{4})年(\d{1,2})月/g, (_, y, m) => isVi ? `Tháng ${Number(m)}/${y}` : `${MONTHS[m - 1] || m} ${y}`],
    [/(^|[^\d])(\d{1,2})月(?![\u3400-\u9fff])/g, (_, pre, m) => pre + (isVi ? `Tháng ${Number(m)}` : (MONTHS[m - 1] || m))],
    [/共\s*(\d+)\s*(?=[A-Za-z])/g, '$1 '],
    [/Last\s*1\s*times?\s*·\s*/g, 'Last run · '],
    [/共\s*(\d+)\s*(条|个|项)/g, (_, n) => isVi ? `${n} mục` : `${n} ${Number(n) === 1 ? 'item' : 'items'}`],
    [/(\d{4}-\d{2}-\d{2})\s*至\s*(\d{4}-\d{2}-\d{2})/g, '$1 – $2'],
    [/(\d+(?:\.\d+)?)\s*(次|步|轮|项|个|台|条|篇)(?![\u3400-\u9fff])/g, (_, n, u) => {
      const word = UNITS[u][Number(n) === 1 ? 0 : 1];
      return word ? `${n} ${word}` : n;
    }],
  ];
  // Server errors wrapping ErrSharedScheduleReferences (internal/repo/shared_schedule_assets.go)
  // read "共享任务引用资产不可用：<detail>", and the detail carries asset ids and names. No
  // dictionary key can match such a message whole, and translating only the prefix leaves the
  // detail Chinese, so the whole message is translated here and the fragment passes never see it
  // (they would rewrite a role named "代码审查" into "Code review"). An asset reference is
  // "type/id" or a bare type: no spaces, no full-width colon.
  const sharedCopy = (en, vi) => isVi ? vi : en;
  const SHARED_REF = sharedCopy('A project asset referenced by the shared task is unavailable: ', 'Tài nguyên được tác vụ dùng chung tham chiếu không khả dụng: ');
  const REF = '([^\\s：]+)';
  // Causes returned by the sharing path (internal/repo/catalog_sharing.go) when publishing a task
  // shares a referenced LOOP; names in quotes are user data and stay as written.
  const shareCauses = [
    [/^共享 LOOP 只能使用已共享的沙箱$/, () => sharedCopy('a shared LOOP can only use shared sandboxes', 'LOOP dùng chung chỉ có thể sử dụng sandbox đã chia sẻ')],
    [/^沙箱不属于当前项目且尚未共享$/, () => sharedCopy("its sandbox isn't in this project and isn't shared yet", 'sandbox không thuộc dự án hiện tại và chưa được chia sẻ')],
    [/^角色 (".*") 不存在$/, (_, name) => sharedCopy(`role ${name} doesn't exist`, `vai trò ${name} không tồn tại`)],
    [/^角色 (".*") 不属于当前项目且尚未共享$/, (_, name) => sharedCopy(`role ${name} isn't in this project and isn't shared yet`, `vai trò ${name} không thuộc dự án hiện tại và chưa được chia sẻ`)],
  ];
  const shareCause = cause => {
    for (const [re, rep] of shareCauses) if (re.test(cause)) return cause.replace(re, rep);
    return HAN.test(cause) ? translate(cause) : cause;
  };
  // Patterns with a user-written name are translated atomically, before fragment
  // rewriting could accidentally translate their names or protocol identifiers.
  const placeholderKeys = new Set(['LoopForge 云端', '加载执行机器…', '执行机器加载失败', '由 Agent 选择', '任务运行环境']);
  const placeholder = name => placeholderKeys.has(name) && Object.hasOwn(dict,name) ? dict[name] : name;
  const nword = (n, enOne, enMany, vi) => isVi ? `${n} ${vi}` : `${n} ${n === '1' ? enOne : enMany}`;
  const speakers = (n,partial) => isVi ? `${n} người đã phát biểu${partial ? ', một số người nói trước đây không có trong dữ liệu' : ''}` : `${nword(n,'person','people','người')} spoke${partial ? ', some earlier speakers were not recorded' : ''}`;
  const wrapped = [
    // First, so a cause ending in 不存在 etc. is not taken for a reference by the rules below.
    [new RegExp(`共享任务引用资产不可用：共享 ${REF} 失败：(.+?)(?=\\s*$)`), (_, ref, cause) => SHARED_REF + sharedCopy(`failed to share ${ref}: `, `không thể chia sẻ ${ref}: `) + shareCause(cause)],
    [new RegExp(`共享任务引用资产不可用：${REF} 不存在或尚未共享(?=\\s*$)`), (_, ref) => SHARED_REF + sharedCopy(`${ref} doesn't exist or isn't shared yet`, `${ref} không tồn tại hoặc chưa được chia sẻ`)],
    [new RegExp(`共享任务引用资产不可用：${REF} 不属于当前项目且尚未共享(?=\\s*$)`), (_, ref) => SHARED_REF + sharedCopy(`${ref} isn't in this project and isn't shared yet`, `${ref} không thuộc dự án hiện tại và chưa được chia sẻ`)],
    [new RegExp(`共享任务引用资产不可用：${REF} 不支持随 AI 定时任务共享(?=\\s*$)`), (_, ref) => SHARED_REF + sharedCopy(`${ref} can't be shared with an AI scheduled task`, `${ref} không hỗ trợ chia sẻ cùng tác vụ AI theo lịch`)],
    [new RegExp(`共享任务引用资产不可用：${REF} 的归属已变更，请发布新版本(?=\\s*$)`), (_, ref) => SHARED_REF + sharedCopy(`the owner of ${ref} has changed. Publish a new version`, `chủ sở hữu của ${ref} đã thay đổi. Hãy phát hành phiên bản mới`)],
    [new RegExp(`共享任务引用资产不可用：${REF} 的权限或归属已变更(?=\\s*$)`), (_, ref) => SHARED_REF + sharedCopy(`the access or owner of ${ref} has changed`, `quyền truy cập hoặc chủ sở hữu của ${ref} đã thay đổi`)],
    [new RegExp(`共享任务引用资产不可用：${REF} 不存在(?=\\s*$)`), (_, ref) => SHARED_REF + sharedCopy(`${ref} doesn't exist`, `${ref} không tồn tại`)],
    [/共享任务引用资产不可用：最多引用 (\d+) 个资产(?=\s*$)/, (_, n) => SHARED_REF + sharedCopy(`a task can reference up to ${n} assets`, `một tác vụ có thể tham chiếu tối đa ${n} tài nguyên`)],
    [/共享任务引用资产不可用：直接引用列表与共享版本不一致(?=\s*$)/, () => SHARED_REF + sharedCopy(`the referenced assets don't match the shared version`, 'danh sách tài nguyên tham chiếu không khớp phiên bản dùng chung')],
    // Upstream chat/meta copy; translated as a complete wrapper, preserving each free-form slot.
    [/^发现\s*(\d+)\s*条运行轨迹问题$/, (_, n) => sharedCopy(`Found ${n} run trace issue${n === '1' ? '' : 's'}`, `Phát hiện ${n} vấn đề trong lịch sử chạy`)],
    [/^执行机器：(.+)$/, (_, name) => sharedCopy(`Runner: ${placeholder(name)}`, `Runner: ${placeholder(name)}`)],
    [/^运行环境：(.+)$/, (_, name) => sharedCopy(`Environment: ${placeholder(name)}`, `Môi trường thực thi: ${placeholder(name)}`)],
    [/^当前项目：(.+)，切换项目$/, (_, name) => sharedCopy(`Current project: ${name}. Switch project`, `Dự án hiện tại: ${name}. Chuyển dự án`)],
    [/^当前项目：(.+)，点击切换项目$/, (_, name) => sharedCopy(`Current project: ${name}. Click to switch`, `Dự án hiện tại: ${name}. Nhấp để chuyển dự án`)],
    [/^查看改动，共 (\d+) 个文件$/, (_, n) => sharedCopy(`View changes, ${nword(n, 'file', 'files','tệp')}`, `Xem thay đổi, tổng ${n} tệp`)],
    [/^(\d+) 个新产物$/, (_, n) => sharedCopy(nword(n, 'new artifact', 'new artifacts', 'sản phẩm mới'), `${n} sản phẩm mới`)],
    [/^(\d+) 条未读$/, (_, n) => sharedCopy(`${n} unread`, `${n} chưa đọc`)],
    [/^(\d+) 个运行中$/, (_, n) => sharedCopy(`${n} running`, `${n} đang chạy`)],
    [/^(\d+) 个失败$/, (_, n) => sharedCopy(`${n} failed`, `${n} thất bại`)],
    [/^(\d+) 个任务启用中$/, (_, n) => sharedCopy(`${nword(n,'task','tasks','tác vụ')} enabled`, `${n} tác vụ đã bật`)],
    [/^展开其余 (\d+) 条$/, (_, n) => sharedCopy(`Show ${n} more`, `Hiện thêm ${n}`)],
    [/^(.+) 未安装在平台服务器上。请联系管理员安装。$/, (_, name) => sharedCopy(`${name} is not installed on the platform server. Ask an administrator to install it.`, `${name} chưa được cài trên máy chủ nền tảng. Hãy liên hệ quản trị viên để cài đặt.`)],
    [/^(.+) 未安装在平台服务器上。$/, (_, name) => sharedCopy(`${name} is not installed on the platform server.`, `${name} chưa được cài trên máy chủ nền tảng.`)],
    [/^本对话使用 (.+)，对话开始后不能切换 CLI；换 CLI 请新建对话$/, (_, name) => sharedCopy(`This conversation uses ${name}. The CLI can't be changed after it starts; start a new conversation to switch.`, `Cuộc trò chuyện dùng ${name}. Không thể đổi CLI sau khi bắt đầu; hãy tạo cuộc trò chuyện mới để đổi CLI.`)],
    [/^定时任务 (.+) 的会话$/, (_, name) => sharedCopy(`Conversations for scheduled task ${name}`, `Cuộc trò chuyện của tác vụ theo lịch ${name}`)],
    [/^立即执行 (?!一次$)(.+)$/, (_, name) => sharedCopy(`Run ${name} now`, `Chạy ngay ${name}`)],
    [/^打开 (.+) 设置$/, (_, name) => sharedCopy(`Open settings for ${name}`, `Mở cài đặt của ${name}`)],
    [/^(.+)的会话$/, (_, name) => sharedCopy(`${name} conversations`, `Cuộc trò chuyện của ${name}`)],
    [/^(.+)的搜索结果$/, (_, name) => sharedCopy(`Search results in ${name}`, `Kết quả tìm kiếm trong ${name}`)],
    [/^移除引用 (.+)$/, (_, name) => sharedCopy(`Remove reference ${name}`, `Xóa tham chiếu ${name}`)],
    [/^已关联 · (.+)$/, (_, name) => sharedCopy(`Linked · ${name}`, `Đã liên kết · ${name}`)],
    [/^(\d+) 人发过言(，部分历史发言人未记录)?：(.+)$/, (_, n, partial, names) => `${speakers(n,partial)}: ${names}`],
    [/^查看会话参与人，(\d+) 人发过言(，部分历史发言人未记录)?$/, (_, n, partial) => sharedCopy(`View participants, ${speakers(n,partial)}`, `Xem người tham gia, ${speakers(n,partial)}`)],
    [/^(\d+) 人发过言(，部分历史发言人未记录)?$/, (_, n, partial) => speakers(n,partial)],
    [/^你不是「(.+)」的成员，不能在这个项目里对话。请项目 Owner 把你加入项目，或先用「个人对话」。$/, (_, name) => sharedCopy(`You aren't a member of “${name}”, so you can't chat in this project. Ask the owner to add you, or start from a personal chat.`, `Bạn không phải thành viên của “${name}” nên không thể trò chuyện trong dự án. Hãy nhờ Owner thêm bạn hoặc dùng trò chuyện cá nhân.`)],
    [/^你不是「(.+)」的 Owner，不能为它绑定仓库。请新建自己的项目并绑定，或关闭「绑定仓库」继续体验。$/, (_, name) => sharedCopy(`You aren't the owner of “${name}”, so you can't link a repository to it. Create your own project and link it, or turn off “Link repository” to continue.`, `Bạn không phải Owner của “${name}” nên không thể gắn repository. Hãy tạo dự án riêng hoặc tắt “Gắn repository” để tiếp tục.`)],
    [/^由 Runner 在所选机器上执行。会话已绑定到 (.+)。$/, (_, name) => sharedCopy(`Runs on the selected machine via Runner. This conversation is bound to ${placeholder(name)}.`, `Chạy trên máy đã chọn qua Runner. Cuộc trò chuyện đã gắn với ${placeholder(name)}.`)],
    [/^由平台托管的执行环境运行。会话已绑定到 (.+)。$/, (_, name) => sharedCopy(`Runs in the platform-hosted environment. This conversation is bound to ${placeholder(name)}.`, `Chạy trong môi trường do nền tảng quản lý. Cuộc trò chuyện đã gắn với ${placeholder(name)}.`)],
    [/^新建项目「(.+)」$/, (_, name) => sharedCopy(`Create the project “${name}”`, `Tạo dự án “${name}”`)],
    [/^绑定 (.+)$/, (_, name) => sharedCopy(`Link ${name}`, `Liên kết ${name}`)],
    [/^使用 "(.+)"$/, (_, value) => sharedCopy(`Use "${value}"`, `Sử dụng "${value}"`)],
    [/^以本会话已发布的文件 (.+)（附件 ID (.+)）为准。$/, (_, file, id) => sharedCopy(`Use the file published in this conversation, ${file} (attachment ID ${id}).`, `Dùng tệp ${file} đã phát hành trong cuộc trò chuyện (ID tệp đính kèm ${id}).`)],
    [/^请读取本会话当前工作区中我选定的文件，工作区相对路径为 (.+)。$/, (_, path) => sharedCopy(`Read the file I selected in this conversation's workspace. Workspace path: ${path}.`, `Đọc tệp đã chọn trong workspace cuộc trò chuyện, đường dẫn tương đối: ${path}.`)],
    [/^使用已有项目「(.+)」$/, (_, name) => sharedCopy(`Use the existing project “${name}”`, `Sử dụng dự án có sẵn “${name}”`)],
    [/^移除 (.+)$/, (_, name) => sharedCopy(`Remove ${name}`, `Xóa ${name}`)],
    [/^查看图片 (.+)$/, (_, name) => sharedCopy(`View image ${name}`, `Xem ảnh ${name}`)],
    [/^正在上传 (.+)$/, (_, name) => sharedCopy(`Uploading ${name}`, `Đang tải lên ${name}`)],
    [/^环境已不可用 · (.+)$/, (_, name) => sharedCopy(`Environment unavailable · ${name}`, `Môi trường không còn khả dụng · ${name}`)],
    [/^运行 (.+) 的「(.+)」节点失败了，帮我分析具体卡在哪里、原因是什么、需要谁做什么。$/, (_, run, node) => sharedCopy(`Run ${run}, node “${node}”, failed. Help me see where it is stuck, why, and who needs to do what.`, `Run ${run}, node “${node}” đã thất bại. Hãy phân tích chỗ bị kẹt, nguyên nhân và việc cần làm.`)],
    [/^运行 (.+) 的「(.+)」节点在等待人工确认，帮我分析具体卡在哪里、原因是什么、需要谁做什么。$/, (_, run, node) => sharedCopy(`Run ${run}, node “${node}”, is waiting for approval. Help me see where it is stuck, why, and who needs to do what.`, `Run ${run}, node “${node}” đang chờ phê duyệt. Hãy phân tích chỗ bị kẹt, nguyên nhân và việc cần làm.`)],
  ];
  // Text before the wrapped error (a caller's own prefix) still goes through the usual passes.
  function translateWrapped(text) {
    for (const [re, rep] of wrapped) {
      const m = re.exec(text);
      if (!m) continue;
      const head = translate(text.slice(0, m.index));
      return head + (head && !/\s$/.test(head) ? ' ' : '') + text.slice(m.index).replace(re, rep);
    }
    return null;
  }
  const cache = new Map();

  // Labels added for product chrome. A requirement or role titled the same way
  // stays as typed; product surfaces still go through translate().
  const productOnly = window.LF_I18N_PRODUCT_ONLY || {};
  function translateExact(text) {
    const trimmed = text && text.trim();
    if (!trimmed || Object.prototype.hasOwnProperty.call(productOnly, trimmed)) return text;
    return Object.prototype.hasOwnProperty.call(dict, trimmed) ? text.replace(trimmed, dict[trimmed]) : text;
  }

  // Output of translateWrapped can still hold user names in Chinese. Writing it back to a text
  // node fires the observer again, and that second pass must not run the fragment rules over it.
  const wrappedDone = new Set();

  function translate(text) {
    if (!text || !HAN.test(text) || wrappedDone.has(text)) return text;
    const hit = cache.get(text);
    if (hit !== undefined) return hit;
    const trimmed = text.trim();
    let out;
    const whole = Object.prototype.hasOwnProperty.call(dict, trimmed) ? null : translateWrapped(text);
    if (whole !== null) {
      if (cache.size > 20000) { cache.clear(); wrappedDone.clear(); }
      cache.set(text, whole);
      if (HAN.test(whole)) wrappedDone.add(whole);
      return whole;
    }
    if (Object.prototype.hasOwnProperty.call(dict, trimmed)) {
      out = text.replace(trimmed, () => dict[trimmed]);
    } else {
      out = text;
      // Vietnamese dynamic phrases must be matched before fragments consume their units.
      for (const [re, rep] of countedNouns) out = out.replace(re, rep);
      if (isVi) for (const [re, rep] of patterns) out = out.replace(re, rep);
      if (HAN.test(out)) out = replaceFragments(out, fragments, true);
      if (HAN.test(out)) out = replaceFragments(out, sentences, false);
      if (!isVi) for (const [re, rep] of patterns) out = out.replace(re, rep);
    }
    if (out !== text) {
      for (const [re, rep] of punct) out = out.replace(re, rep);
      out = out.replace(/:\s*:/g, ':').replace(/ {2,}/g, ' ').replace(/ ([,.:;!?)])/g, '$1').replace(/\( /g, '(');
      if (/^\s/.test(text) === false) out = out.replace(/^\s+/, '');
      if (/\s$/.test(text) === false) out = out.replace(/\s+$/, '');
    }
    if (cache.size > 20000) cache.clear();
    cache.set(text, out);
    return out;
  }
  window.lfTranslate = translate;
  window.lfTranslateExact = translateExact;

  function skipped(el) {
    return !el || SKIP.has(el.tagName) || (el.closest && el.closest(SKIP_SEL));
  }
  function translateText(node) {
    const parent = node.parentElement;
    if (skipped(parent)) return;
    const text = node.nodeValue;
    const inline = isVi ? window.LF_I18N_INLINE_VI : window.LF_I18N_INLINE_EN;
    // Source data is opaque even if it equals a platform dictionary key.
    if (parent.closest(DATA_SEL) && !parent.matches('[data-i18n-platform]')) return;
    const next = inline && Object.hasOwn(inline, text) ? inline[text] : translate(text);
    if (next !== node.nodeValue) node.nodeValue = next;
  }
  function translateAttrs(el) {
    if (el.closest && el.closest(SKIP_SEL)) return;
    for (const name of ATTRS) {
      if (el.getAttribute && skipAttr(el, name)) continue;
      // Some source-localized accessibility labels include user-owned names.
      if (name === 'aria-label' && el.hasAttribute?.('data-i18n-aria-skip')) continue;
      // Option metadata is rendered as a visible subtitle by HuiSelect.
      if (name === 'data-meta' && el.tagName !== 'OPTION') continue;
      const value = el.getAttribute && el.getAttribute(name);
      if (value && HAN.test(value)) {
        const buildTitle = name === 'title' && el.classList.contains('loopforge-build');
        // User-provided names, provider output, and other data attributes must
        // not be translated even on a whole-string dictionary collision.
        if (dataAttr(el, name)) continue;
        const next = buildTitle ? value.replace(/^镜像版本 /, 'Build commit ') : translate(value);
        if (next !== value) el.setAttribute(name, next);
      }
    }
    if (el.tagName === 'INPUT' && /^(button|submit|reset)$/i.test(el.type) && HAN.test(el.value)) el.value = translate(el.value);
  }
  function walk(node) {
    if (node.nodeType === 3) return translateText(node);
    if (node.nodeType !== 1) return;
    if (skipped(node)) { if (node.tagName === 'TEXTAREA') translateAttrs(node); return; }
    translateAttrs(node);
    for (const child of [...node.childNodes]) walk(child);
  }
  function translateTitle() {
    const next = translate(document.title);
    if (next !== document.title) document.title = next;
  }

  const observer = new MutationObserver(records => {
    for (const r of records) {
      if (r.type === 'childList') r.addedNodes.forEach(walk);
      else if (r.type === 'characterData') translateText(r.target);
      else if (r.type === 'attributes') translateAttrs(r.target);
    }
  });
  window.lfTranslateRoot = node => {
    if (node.nodeType === 11) node.childNodes.forEach(walk);
    else walk(node);
    observer.observe(node, {subtree: true, childList: true, characterData: true, attributes: true, attributeFilter: ATTRS});
  };
  function start() {
    window.lfTranslateRoot(document.body);
    translateTitle();
    const title = document.querySelector('title');
    if (title) new MutationObserver(translateTitle).observe(title, {childList: true, characterData: true, subtree: true});
  }
  if (document.body) start();
  else document.addEventListener('DOMContentLoaded', start, {once: true});

  const nativeConfirm = window.confirm.bind(window);
  const nativeAlert = window.alert.bind(window);
  const nativePrompt = window.prompt.bind(window);
  window.confirm = message => nativeConfirm(translate(String(message ?? '')));
  window.alert = message => nativeAlert(translate(String(message ?? '')));
  window.prompt = (message, value) => nativePrompt(translate(String(message ?? '')), value);
})();
