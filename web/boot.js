// Apply the language before paint and share it with requests and return pages.
(() => {
  const root = document.documentElement;
  const browserLanguage = typeof navigator === 'object' ? navigator.language : '';
  const valid = value => value === 'en' || value === 'zh';
  let lang = /^zh(?:-|$)/i.test(browserLanguage || '') ? 'zh' : 'en';
  try {
    const cookie = (document.cookie || '').match(/(?:^|;\s*)loopforge_lang=(en|zh)(?:;|$)/)?.[1];
    if (valid(cookie)) lang = cookie;
    const saved = localStorage.getItem('loopforge.lang');
    if (valid(saved)) lang = saved;
  } catch (_) { /* Restricted storage still permits the browser language. */ }
  window.lfLanguageCookie = value => {
    if (!valid(value)) return;
    try {
      document.cookie = `loopforge_lang=${value}; Path=/; Max-Age=31536000; SameSite=Lax${window.location?.protocol === 'https:' ? '; Secure' : ''}`;
    } catch (_) { /* The browser can restrict cookies in embedded views. */ }
  };
  window.lfLanguageCookie(lang);
  window.lfT = (zh, en) => (lang === 'en' && en !== undefined ? en : zh);
  root.dataset.lang = lang;
  // Load only the active language. Both the shell and the embedded chat
  // use the URL stamped by the server, with the same cache key.
  const dictionary = document.querySelector?.('script[data-dictionary-src]')?.dataset.dictionarySrc;
  if (lang === 'en' && dictionary && !window.LF_I18N_EN) {
    const script = document.createElement('script');
    script.id = 'lfEnglishDictionary';
    script.src = dictionary;
    document.head.appendChild(script);
  }
  root.lang = lang === 'en' ? 'en' : 'zh-CN';
  try {
    if (sessionStorage.getItem('loopforge.lang.motion') === 'in') {
      if (matchMedia('(prefers-reduced-motion: reduce)').matches) sessionStorage.removeItem('loopforge.lang.motion');
      else root.classList.add('lang-enter');
    }
  } catch (_) { /* Enter animation is optional when storage is blocked. */ }
})();

// The management shell and the native chat share an origin and immutable Vite assets.
// Start the cold chat downloads while the shell is still parsing its own scripts.
(() => {
  const assets = document.querySelector?.('meta[name="loopforge-chat-assets"]');
  if (!assets || !assets.content || typeof fetch !== "function") return;
  const url = new URL(location.href);
  if (url.searchParams.has('code')) return;
  let view = url.hash.replace(/^#\/?/, '').split(/[/?]/)[0];
  if (!view) {
    try { view = localStorage.getItem('agentflow.activeView'); } catch { /* First visit. */ }
  }
  if (view && view !== 'collaboration') return;
  for (const path of assets.content.split(' ').filter(Boolean)) {
    const link = document.createElement('link');
    link.rel = 'preload';
    link.as = path.endsWith('.css') ? 'style' : 'script';
    link.crossOrigin = 'anonymous';
    link.fetchPriority = 'high';
    link.href = path;
    document.head.append(link);
  }
  const href = url.href;
  const response = fetch('/api/auth/current?return_url=' + encodeURIComponent(href), { priority: 'high' })
    .then(res => res.ok ? res.json() : null)
    .catch(() => null);
  window.lfChatEntryAuth = { href, response };
})();
