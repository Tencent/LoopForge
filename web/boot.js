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
  // i18n.js imports the English dictionary and only then rewrites the page.
  // Start that fetch while the HTML is still arriving, and let the boot mask
  // (app.js finishBootLoader) wait for it so a cold cache never paints Chinese
  // in English mode. app.js caps the wait, so a failed fetch cannot hang boot.
  window.lfI18nWait = lang === 'en';
  if (lang === 'en' && !document.querySelector('link[data-i18n-dictionary]')) {
    const dictionary = document.createElement('link');
    dictionary.rel = 'preload';
    dictionary.as = 'script';
    dictionary.href = '/i18n-en.js';
    dictionary.setAttribute('data-i18n-dictionary', '');
    document.head.append(dictionary);
  }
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
