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
  root.lang = lang === 'en' ? 'en' : 'zh-CN';
  // i18n.js imports the English dictionary and only then rewrites the page, so on
  // a cold cache the first paint would still be Chinese. The boot mask
  // (app.js finishBootLoader) waits for it; app.js caps the wait, so a dictionary
  // that never arrives cannot hang the boot.
  window.lfI18nWait = lang === 'en';
  // The console requests this identity after its scripts load. Begin that
  // same read while the HTML is arriving. SSO callbacks exchange a code first.
  if ((location.pathname === '/' || location.pathname === '/index.html') &&
      !new URLSearchParams(location.search).has('code')) {
    const auth = document.createElement('link');
    auth.rel = 'preload';
    auth.as = 'fetch';
    auth.crossOrigin = 'anonymous';
    auth.href = '/api/auth/current?return_url=' + encodeURIComponent(location.href);
    document.head.append(auth);
  }
  try {
    if (sessionStorage.getItem('loopforge.lang.motion') === 'in') {
      if (matchMedia('(prefers-reduced-motion: reduce)').matches) sessionStorage.removeItem('loopforge.lang.motion');
      else root.classList.add('lang-enter');
    }
  } catch (_) { /* Enter animation is optional when storage is blocked. */ }
})();
