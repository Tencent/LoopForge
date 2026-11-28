// Apply the language before paint; boot-theme.js owns the theme.
// i18n.js replaces this. Boot must still render if that script fails to load.
window.lfT = window.lfT || ((zh) => zh);
(() => {
  const root = document.documentElement;
  let lang = 'zh';
  try {
    lang = localStorage.getItem('loopforge.lang') === 'en' ? 'en' : 'zh';
  } catch (_) { /* Restricted storage still permits the default interface. */ }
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
