// Runtime UI translation. The app renders Chinese copy directly; in English
// mode this layer rewrites text nodes and a few attributes as they appear,
// using the zh→en dictionary in i18n-en.js. Chinese mode is a no-op.
(() => {
  const root = document.documentElement;
  const lang = root.dataset.lang === 'en' ? 'en' : 'zh';
  window.lfLang = () => lang;
  window.lfSetLang = next => {
    const value = next === 'en' ? 'en' : 'zh';
    const current = root.dataset.lang === 'en' ? 'en' : 'zh';
    if (value === current || root.classList.contains('lang-leaving')) return;
    window.lfLanguageCookie?.(value);
    try { localStorage.setItem('loopforge.lang', value); } catch { /* A blocked store keeps the previous language after reload. */ }
    // Pages that hold unsaved input (the login form) stash it before the reload.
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
  window.lfT = (zh, en) => (lang === 'en' ? en : zh);

  function bindLangSwitch() {
    const current = root.dataset.lang === 'en' ? 'en' : 'zh';
    document.querySelectorAll('.lang-switch').forEach(group => {
      if (current === 'en') group.setAttribute('aria-label', 'Language');
      group.querySelectorAll('[data-lang-value]').forEach(btn => {
        const on = btn.dataset.langValue === current;
        if (current === 'en') {
          const chinese = btn.dataset.langValue === 'zh';
          if (chinese && btn.textContent.trim() === '中') btn.textContent = 'ZH';
          btn.setAttribute('aria-label', chinese ? 'Chinese' : 'English');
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

})();

(function installEnglish() {
  if (window.lfLang() !== 'en') return;
  const dictionary = document.getElementById('lfEnglishDictionary');
  if (dictionary && !window.LF_I18N_EN) {
    dictionary.addEventListener('load', installEnglish, { once: true });
    return;
  }

  const fragmentsDict = window.LF_I18N_EN || {};
  const dict = {...window.LF_I18N_EXACT_EN, ...fragmentsDict};
  const HAN = /[\u3400-\u9fff\u300c\u300d\uff0c\u3002\uff1a\uff08\uff09\u3001\uff1b\uff01\uff1f]/;
  const SKIP = new Set(['SCRIPT', 'STYLE', 'TEXTAREA', 'CODE', 'PRE', 'NOSCRIPT']);
  const SKIP_SEL = '[data-i18n-skip],.monaco-editor,.xterm,.log-line,.run-log,.markdown-body,[contenteditable="true"]';
  // User-authored text only gets whole-string dictionary hits, never fragment
  // rewrites, so a sentence typed by a person is not turned into mixed prose.
  const DATA_SEL = '[data-i18n-data],.ai-user-bubble,.ai-think-body,.collab-process-body,.collab-list-item,.issue-title-cell b,#issueDetailTitle,.detail-desc,.comment-row p';
  // Server error copy is product text that embeds names (models, users). It
  // may only use the explicit wrapped rules above, never general fragments.
  const MSG_SEL = '[data-i18n-message]';
  const ATTRS = ['placeholder', 'title', 'aria-label', 'data-tip', 'data-tooltip'];
  // data-i18n-data-attrs="aria-label title" marks only those attributes as
  // user data, for an element whose own copy must still be translated (a card
  // labelled with the asset name it shows).
  const dataAttr = (el, name) => !!el.closest(DATA_SEL) || (el.getAttribute('data-i18n-data-attrs') || '').split(/\s+/).includes(name);
  // data-i18n-skip-attrs="title" leaves those attributes untouched: the page
  // already wrote them in the active language around a name people typed.
  const skipAttr = (el, name) => (el.getAttribute('data-i18n-skip-attrs') || '').split(/\s+/).includes(name);
  const fragmentKeys = Object.keys(fragmentsDict).filter(key => key.length > 1).sort((a, b) => b.length - a.length);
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
  // Keep the previous left-to-right, longest-match behavior without compiling
  // every dictionary phrase into one large regular expression.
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
  const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  const UNITS = {次: ['time', 'times'], 步: ['step', 'steps'], 轮: ['round', 'rounds'], 项: ['item', 'items'], 个: ['', ''], 台: ['', ''], 条: ['', ''], 篇: ['doc', 'docs']};
  // Translate counted nouns before a fragment such as 个任务 can hide the number.
  // Only a count that stands apart from other Chinese text is UI copy ("3 个模型",
  // "每 10 次"). One inside a name such as "每 2 次重试的修复 LOOP（3 个模型）" is
  // what the user typed, and rewriting it would leave "Every 2 runs重试的修复…".
  const CJK = '[\\u3000-\\u303f\\u3400-\\u9fff\\uf900-\\ufaff\\uff00-\\uffef]';
  const counted = body => new RegExp(`(?<!${CJK}\\s*)${body}(?!\\s*${CJK})`, 'g');
  const countedNouns = [
    [counted('(?:共\\s*)?(\\d+)\\s*个自定义模型'), (_, n) => `${n} custom model${n === '1' ? '' : 's'}`],
    [counted('(?:共\\s*)?(\\d+)\\s*个模型'), (_, n) => `${n} model${n === '1' ? '' : 's'}`],
    [counted('(?:共\\s*)?(\\d+)\\s*个任务'), (_, n) => `${n} task${n === '1' ? '' : 's'}`],
    [counted('(?:共\\s*)?(\\d+)\\s*条\\s*LOOP'), (_, n) => `${n} LOOP${n === '1' ? '' : 's'}`],
    [counted('每\\s*(\\d+)\\s*次'), (_, n) => `Every ${n} run${n === '1' ? '' : 's'}`],
    [/每\s*(\d+)\s*分钟/g, (_, n) => `Every ${n} min`],
  ];
  const patterns = [
    // LOOP trace detection summary (internal/runeval/sop_detection.go): the fixed
    // wording survives whole-string lookup, the count needs a pattern.
    [/发现\s*(\d+)\s*条运行轨迹问题/g, (_, n) => `Found ${n} run trace issue${n === '1' ? '' : 's'}`],
    // Before the generic 步 counter, or "第 3 步，共 3 步" becomes "第 3 steps, 3 steps".
    [/第\s*(\d+)\s*步[，,]\s*共\s*(\d+)\s*步/g, (_, step, total) => `Step ${step} of ${total}`],
    [/第\s*(\d+)\s*(?:阶段|Stage)/g, 'Stage $1'],
    [/第\s*(\d+)\s*(?:轮|Round)/g, 'Round $1'],
    [/ · (高|中|低) · /g, (_, p) => ` · ${{高: 'High', 中: 'Medium', 低: 'Low'}[p]} · `],
    [/入\s*(\d+)\s*\/\s*出\s*(\d+)/g, 'In $1 / Out $2'],
    [/(\d{4})年(\d{1,2})月/g, (_, y, m) => `${MONTHS[m - 1] || m} ${y}`],
    [/(^|[^\d])(\d{1,2})月(?![\u3400-\u9fff])/g, (_, pre, m) => pre + (MONTHS[m - 1] || m)],
    [/共\s*(\d+)\s*(?=[A-Za-z])/g, '$1 '],
    [/Last\s*1\s*times?\s*·\s*/g, 'Last run · '],
    [/共\s*(\d+)\s*(条|个|项)/g, (_, n) => `${n} ${Number(n) === 1 ? 'item' : 'items'}`],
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
  const SHARED_REF = 'A project asset referenced by the shared task is unavailable: ';
  const REF = '([^\\s：]+)';
  // Causes returned by the sharing path (internal/repo/catalog_sharing.go) when publishing a task
  // shares a referenced LOOP; names in quotes are user data and stay as written.
  const shareCauses = [
    [/^共享 LOOP 只能使用已共享的沙箱$/, () => 'a shared LOOP can only use shared sandboxes'],
    [/^沙箱不属于当前项目且尚未共享$/, () => "its sandbox isn't in this project and isn't shared yet"],
    [/^角色 (".*") 不存在$/, (_, name) => `role ${name} doesn't exist`],
    [/^角色 (".*") 不属于当前项目且尚未共享$/, (_, name) => `role ${name} isn't in this project and isn't shared yet`],
  ];
  const shareCause = cause => {
    for (const [re, rep] of shareCauses) if (re.test(cause)) return cause.replace(re, rep);
    return HAN.test(cause) ? translate(cause) : cause;
  };
  // A slot in the chat sentences below holds either a placeholder the chat
  // writes itself or a name someone typed. Only the placeholders are product
  // copy; a name stays as typed even when it equals a dictionary key.
  const PLACEHOLDERS = new Set(['LoopForge 云端', '加载执行机器…', '执行机器加载失败', '由 Agent 选择', '任务运行环境']);
  const placeholder = name => PLACEHOLDERS.has(name) && Object.prototype.hasOwnProperty.call(dict, name) ? dict[name] : name;
  const nword = (n, one, many) => `${n} ${n === '1' ? one : many}`;
  const spoke = (n, partial) => `${nword(n, 'person', 'people')} spoke${partial ? ', some earlier speakers were not recorded' : ''}`;
  // A date the browser formats at runtime: zh-CN "2026年12月6日 12:58:55",
  // zh-CN short "2026/12/6 18:58:55", en-US "12/6/2026, 6:58:55 PM" and ISO
  // "2026-12-06T12:58:55Z". Only a real clock time matches, so an ordinary
  // sentence ending in 失败 never does. Trailing dots are left to the
  // punctuation cleanup.
  // A Chinese clock may carry a time-of-day marker ("2026/12/7 上午12:17:17",
  // "2026年12月7日 上午 12:17:17"). Only complete shapes match, so a partial
  // time followed by words is never claimed. Keep each alternative grouped:
  // it is spliced into rules that continue after it.
  const HINTTIME = String.raw`(?:(?:\d{4}(?:年\d{1,2}月\d{1,2}日|[/.-]\d{1,2}[/.-]\d{1,2}) (?:(?:上午|下午|凌晨|早上|中午|晚上|傍晚)\s?)?\d{1,2}:\d{2}(?::\d{2})?|\d{1,2}/\d{1,2}/\d{4}(?:, \d{1,2}:\d{2}(?::\d{2})? (?:[AP]M))?|\d{4}-\d{2}-\d{2}[T ]\d{1,2}:\d{2}(?::\d{2}(?:[.]\d{1,3})?)?(?:Z|[+-]\d{2}:?\d{2})?))`;
  // The dictionary only has the bare 最近同步 prefix (its value "Last synced "
  // ends in a space, the same copy workbench.js renders through lfT); the
  // timestamp holds dictionary keys such as 年月, so it is never looked up.
  // workbench.js renders the result through lfT('成功','Succeeded') /
  // lfT('失败','Failed'); the swept hint must read exactly like the rendered
  // one instead of the bare dictionary word (成功 → "Success").
  const HINT_RESULTS = { '成功': 'Succeeded', '失败': 'Failed' };
  const syncHint = (text, time, result) => {
    // The time is kept exactly as written; only the dictionary prefix is rewritten.
    // The hint rewrites the same text node on every refresh, so the copy must
    // not match the rule again (the dictionary suggests 下方 for the word itself).
    const hint = `${dict['最近同步'].trimEnd()} ${time}`;
    return result ? `${hint} · ${HINT_RESULTS[result]}` : hint;
  };
  // A sync log row (web/app/workbench.js): "<time> · <result>[ <message>]".
  const feedRow = (_, head, result, detail) => `${head}${dict[result]}${detail ? ` ${translate(detail.trim())}` : ''}`;
  // Only the runtime time may stand before " · "; a name ending in digits is not a time.
  const TIME_ROW = new RegExp(`^(${HINTTIME} · )(成功|失败)(?: (.*))?$`);
  const CODEBUDDY_SITE_LABELS = { 国际站: 'International', 国内站: 'Mainland China', iOA: 'iOA' };
  const wrapped = [
    // Dashboard hint (web/app/workbench.js): the sync time and the sync result
    // are filled in at runtime, so the exact-dictionary key "最近同步" can never
    // match the whole string, and the sync log rows end in a runtime status.
    // Only those two fixed shapes are claimed; an ordinary sentence that merely
    // ends in 失败 (e.g. 恢复如初，保存失败，…) keeps going through the usual
    // passes below. The time is kept exactly as written.
    // Every text node on screen goes through this layer, so the hint is claimed
    // only when the dictionary word is followed by a runtime time; a name that
    // merely starts with 最近同步 goes to the usual passes.
    [new RegExp(`^(最近同步) (${HINTTIME})(?: · (成功|失败))?$`), (_, hint, time, result) => syncHint(hint, time, result || '')],
    [TIME_ROW, feedRow],
    // Issue LOOP scope (internal/httpapi/issues.go requireWorkflowInIssueProject). Names in
    // 「」 are user data; only the built-in 默认流程 playbook name is translated.
    [/流程「(.+?)」里的 LOOP「(.+?)」不属于当前项目且未共享，请在项目设置里调整该流程，或为需求直接选择 LOOP(?=\s*$)/, (_, book, loop) => `LOOP "${loop}" in the flow "${book === '默认流程' ? translate(book) : book}" isn't in this project and isn't shared. Adjust the flow in project settings, or choose a LOOP for the requirement`],
    [/LOOP「(.+?)」不属于当前项目且未共享(?=\s*$)/, (_, loop) => `LOOP "${loop}" isn't in this project and isn't shared`],
    // First, so a cause ending in 不存在 etc. is not taken for a reference by the rules below.
    [new RegExp(`共享任务引用资产不可用：共享 ${REF} 失败：(.+?)(?=\\s*$)`), (_, ref, cause) => `${SHARED_REF}failed to share ${ref}: ${shareCause(cause)}`],
    [new RegExp(`共享任务引用资产不可用：${REF} 不存在或尚未共享(?=\\s*$)`), (_, ref) => `${SHARED_REF}${ref} doesn't exist or isn't shared yet`],
    [new RegExp(`共享任务引用资产不可用：${REF} 不属于当前项目且尚未共享(?=\\s*$)`), (_, ref) => `${SHARED_REF}${ref} isn't in this project and isn't shared yet`],
    [new RegExp(`共享任务引用资产不可用：${REF} 不支持随 AI 定时任务共享(?=\\s*$)`), (_, ref) => `${SHARED_REF}${ref} can't be shared with an AI scheduled task`],
    [new RegExp(`共享任务引用资产不可用：${REF} 的归属已变更，请发布新版本(?=\\s*$)`), (_, ref) => `${SHARED_REF}the owner of ${ref} has changed. Publish a new version`],
    [new RegExp(`共享任务引用资产不可用：${REF} 的权限或归属已变更(?=\\s*$)`), (_, ref) => `${SHARED_REF}the access or owner of ${ref} has changed`],
    [new RegExp(`共享任务引用资产不可用：${REF} 不存在(?=\\s*$)`), (_, ref) => `${SHARED_REF}${ref} doesn't exist`],
    [/共享任务引用资产不可用：最多引用 (\d+) 个资产(?=\s*$)/, (_, n) => `${SHARED_REF}a task can reference up to ${n} assets`],
    [/共享任务引用资产不可用：直接引用列表与共享版本不一致(?=\s*$)/, () => `${SHARED_REF}the referenced assets don't match the shared version`],
    [/CodeBuddy 企业服务拒绝了 API Key（HTTP (\d{3})）。请核对企业版本、服务地址、密钥和模型权限，再测试连接。(?=\s*$)/, (_, status) => `The CodeBuddy enterprise service rejected the API key (HTTP ${status}). Check the edition, service URL, API key, and model permissions, then test the connection again.`],
    [/自定义网关拒绝了 CodeBuddy API Key（HTTP (\d{3})）。请核对网关的 Base URL、密钥和模型权限，再测试连接。(?=\s*$)/, (_, status) => `The custom gateway rejected the CodeBuddy API key (HTTP ${status}). Check the gateway Base URL, API key, and model permissions, then test the connection again.`],
    [/(国际站|国内站|iOA)拒绝平台共享 CodeBuddy API Key（HTTP (\d{3})）。请联系管理员检查签发站点与模型权限。(?=\s*$)/, (_, site, status) => `The ${CODEBUDDY_SITE_LABELS[site]} site rejected the shared CodeBuddy API key (HTTP ${status}). Ask a platform administrator to check the issuing site and model permissions.`],
    [/CodeBuddy API Key 在(国际站|国内站|iOA)(鉴权失败|拒绝访问，请同时确认 Key 的模型权限)（HTTP (\d{3})）。Key 只在签发站点有效。请在个人配置核对站点和密钥，再测试连接。(?=\s*$)/, (_, site, detail, status) => {
      const denied = detail.startsWith('拒绝访问');
      const result = denied ? 'denied access' : 'could not authenticate the API key';
      const checks = denied ? 'issuing site, API key, and model permissions' : 'issuing site and API key';
      return `The CodeBuddy ${CODEBUDDY_SITE_LABELS[site]} site ${result} (HTTP ${status}). CodeBuddy keys only work on the site that issued them. In Personal settings, check the ${checks}, then test the connection again.`;
    }],
    [/执行机器需升级至 (\S+) 才能使用 CodeBuddy 企业域(?=\s*$)/, (_, version) => `Update Runner to ${version} or later to use CodeBuddy enterprise domains`],
    [/定时任务指定的模型 (\S+) 在负责人的账号下不可用，本次没有运行；请在定时任务里改选可用的模型$/, (_, model) => `The scheduled task's model ${model} isn't available to the owner's account, so the run was skipped. Choose an available model for this task.`],
    [/定时任务使用平台共享 Key 执行，只能用平台管理员允许的模型（(.+)），任务指定的 (\S+) 不在其中，本次没有运行；请在定时任务里改选允许的模型，或在个人配置中填写自己的 Key$/, (_, allowed, model) => `This scheduled task runs on the platform's shared key, so it can only use models a platform administrator allows (${allowed}). The task's model ${model} isn't one of them, so the run was skipped. Choose an allowed model for this task, or enter your own key in Personal settings.`],
    // Chat home: the count or the name is filled in, so no dictionary key can match.
    [/^执行机器：(.+)$/, (_, name) => `Runner: ${placeholder(name)}`],
    [/^运行环境：(.+)$/, (_, name) => `Environment: ${placeholder(name)}`],
    [/^当前项目：(.+)，切换项目$/, (_, name) => `Current project: ${name}. Switch project`],
    [/^当前项目：(.+)，点击切换项目$/, (_, name) => `Current project: ${name}. Click to switch`],
    [/^查看改动，共 (\d+) 个文件$/, (_, n) => `View changes, ${nword(n, 'file', 'files')}`],
    [/^(\d+) 个新产物$/, (_, n) => nword(n, 'new artifact', 'new artifacts')],
    [/^(\d+) 条未读$/, (_, n) => `${n} unread`],
    [/^(\d+) 个运行中$/, (_, n) => `${n} running`],
    [/^(\d+) 个失败$/, (_, n) => `${n} failed`],
    [/^(\d+) 个任务启用中$/, (_, n) => `${nword(n, 'task', 'tasks')} enabled`],
    [/^展开其余 (\d+) 条$/, (_, n) => `Show ${n} more`],
    [/^(.+) 未安装在平台服务器上。请联系管理员安装。$/, (_, name) => `${name} is not installed on the platform server. Ask an administrator to install it.`],
    [/^(.+) 未安装在平台服务器上。$/, (_, name) => `${name} is not installed on the platform server.`],
    [/^本对话使用 (.+)，对话开始后不能切换 CLI；换 CLI 请新建对话$/, (_, name) => `This conversation uses ${name}. The CLI can't be changed after it starts; start a new conversation to switch.`],
    [/^定时任务 (.+) 的会话$/, (_, name) => `Conversations for scheduled task ${name}`],
    [/^立即执行 (?!一次$)(.+)$/, (_, name) => `Run ${name} now`],
    [/^打开 (.+) 设置$/, (_, name) => `Open settings for ${name}`],
    // Requirement image actions carry the file name, and the notification
    // variable buttons carry the placeholder, so no dictionary key can match.
    [/^删除图片 (.+)$/, (_, name) => `Delete image ${name}`],
    [/^预览图片 (.+)$/, (_, name) => `Preview image ${name}`],
    [/^插入 \{\{([^{}]+)\}\}$/, (_, name) => `Insert {{${name}}}`],
    [/^(.+)的会话$/, (_, name) => `${name} conversations`],
    [/^(.+)的搜索结果$/, (_, name) => `Search results in ${name}`],
    [/^移除引用 (.+)$/, (_, name) => `Remove reference ${name}`],
    [/^已关联 · (.+)$/, (_, name) => `Linked · ${name}`],
    [/^(\d+) 人发过言(，部分历史发言人未记录)?：(.+)$/, (_, n, partial, names) => `${spoke(n, partial)}: ${names}`],
    [/^查看会话参与人，(\d+) 人发过言(，部分历史发言人未记录)?$/, (_, n, partial) => `View participants, ${spoke(n, partial)}`],
    [/^(\d+) 人发过言(，部分历史发言人未记录)?$/, (_, n, partial) => spoke(n, partial)],
    [/^你不是「(.+)」的成员，不能在这个项目里对话。请项目 Owner 把你加入项目，或先用「个人对话」。$/, (_, name) => `You aren't a member of “${name}”, so you can't chat in this project. Ask the owner to add you, or start from a personal chat.`],
    [/^你不是「(.+)」的 Owner，不能为它绑定仓库。请新建自己的项目并绑定，或关闭「绑定仓库」继续体验。$/, (_, name) => `You aren't the owner of “${name}”, so you can't link a repository to it. Create your own project and link it, or turn off “Link repository” to continue.`],
    [/^由 Runner 在所选机器上执行。会话已绑定到 (.+)。$/, (_, name) => `Runs on the selected machine via Runner. This conversation is bound to ${placeholder(name)}.`],
    [/^由平台托管的执行环境运行。会话已绑定到 (.+)。$/, (_, name) => `Runs in the platform-hosted environment. This conversation is bound to ${placeholder(name)}.`],
    [/^新建项目「(.+)」$/, (_, name) => `Create the project “${name}”`],
    [/^绑定 (.+)$/, (_, name) => `Link ${name}`],
    [/^使用 "(.+)"$/, (_, value) => `Use "${value}"`],
    [/^以本会话已发布的文件 (.+)（附件 ID (.+)）为准。$/, (_, file, id) => `Use the file published in this conversation, ${file} (attachment ID ${id}).`],
    [/^请读取本会话当前工作区中我选定的文件，工作区相对路径为 (.+)。$/, (_, path) => `Read the file I selected in this conversation's workspace. Workspace path: ${path}.`],
    [/^使用已有项目「(.+)」$/, (_, name) => `Use the existing project “${name}”`],
    [/^移除 (.+)$/, (_, name) => `Remove ${name}`],
    [/^查看图片 (.+)$/, (_, name) => `View image ${name}`],
    [/^正在上传 (.+)$/, (_, name) => `Uploading ${name}`],
    [/^环境已不可用 · (.+)$/, (_, name) => `Environment unavailable · ${name}`],
    // LOOP summary notes built in internal/httpapi/evolution_sop.go: the count,
    // date, asset name or failure reason varies, so no dictionary key can match.
    [/^休眠中（连续 (\d+) 次无收益，预计 (.+) 恢复）$/, (_, n, resume) => `Sleeping (no gain in ${nword(n, 'run', 'runs')} in a row; expected to resume ${resume})`],
    [/^(手动修改|Chatbot 已调整)「(.+)」 · 等待新运行验证$/, (_, source, name) => `${source === '手动修改' ? 'Manual edit' : 'Adjusted in chat'} “${name}” · waiting for a new run to verify`],
    [/^上次优化失败 · (.+)$/, (_, reason) => `Last optimization failed · ${translate(reason)}`],
    [/^运行 (.+) 的「(.+)」节点失败了，帮我分析具体卡在哪里、原因是什么、需要谁做什么。$/, (_, run, node) => `Run ${run}, node “${node}”, failed. Help me see where it is stuck, why, and who needs to do what.`],
    [/^运行 (.+) 的「(.+)」节点在等待人工确认，帮我分析具体卡在哪里、原因是什么、需要谁做什么。$/, (_, run, node) => `Run ${run}, node “${node}”, is waiting for approval. Help me see where it is stuck, why, and who needs to do what.`],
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
      out = text.replace(trimmed, dict[trimmed]);
    } else {
      out = text;
      for (const [re, rep] of countedNouns) out = out.replace(re, rep);
      out = replaceFragments(out, fragments, true);
      if (HAN.test(out)) out = replaceFragments(out, sentences, false);
      for (const [re, rep] of patterns) out = out.replace(re, rep);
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
  // For product-owned error copy rendered inside a skip element (a <pre>).
  window.lfTranslateError = text => translateWrapped(text) ?? translateExact(text);

  function skipped(el) {
    return !el || SKIP.has(el.tagName) || (el.closest && el.closest(SKIP_SEL));
  }
  function translateText(node) {
    const parent = node.parentElement;
    if (skipped(parent)) return;
    const text = node.nodeValue;
    const inline = window.LF_I18N_INLINE_EN;
    const next = parent.closest(MSG_SEL) ? (translateWrapped(text) ?? translateExact(text))
      : parent.closest(DATA_SEL) ? translateExact(text)
      : inline && Object.hasOwn(inline, text) ? inline[text] : translate(text);
    if (next !== node.nodeValue) node.nodeValue = next;
  }
  function translateAttrs(el) {
    if (el.closest && el.closest(SKIP_SEL)) return;
    for (const name of ATTRS) {
      if (el.getAttribute && skipAttr(el, name)) continue;
      const value = el.getAttribute && el.getAttribute(name);
      if (value && HAN.test(value)) {
        const buildTitle = name === 'title' && el.classList.contains('loopforge-build');
        const next = buildTitle ? value.replace(/^镜像版本 /, 'Build commit ')
          : dataAttr(el, name) ? translateExact(value) : translate(value);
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
