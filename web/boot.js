// Apply the language before paint and share it with requests and return pages.
(() => {
  const root = document.documentElement;
  const valid = value => ['zh', 'en', 'vi'].includes(value);
  let lang = 'vi';
  try {
    const cookie = (document.cookie || '').match(/(?:^|;\s*)loopforge_lang=(en|zh|vi)(?:;|$)/)?.[1];
    if (valid(cookie)) lang = cookie;
    const saved = localStorage.getItem('loopforge.lang');
    if (valid(saved)) lang = saved;
  } catch (_) { /* Restricted storage still permits the Vietnamese default. */ }
  window.lfLanguageCookie = value => {
    if (!valid(value)) return;
    try {
      document.cookie = `loopforge_lang=${value}; Path=/; Max-Age=31536000; SameSite=Lax${window.location?.protocol === 'https:' ? '; Secure' : ''}`;
    } catch (_) { /* The browser can restrict cookies in embedded views. */ }
  };
  window.lfLanguageCookie(lang);
  window.lfT = (zh, en, vi) => lang === 'vi' ? (vi ?? en ?? zh) : lang === 'en' ? (en ?? zh) : zh;
  root.dataset.lang = lang;
  root.lang = lang === 'vi' ? 'vi-VN' : lang === 'en' ? 'en' : 'zh-CN';
  try {
    if (sessionStorage.getItem('loopforge.lang.motion') === 'in') {
      if (matchMedia('(prefers-reduced-motion: reduce)').matches) sessionStorage.removeItem('loopforge.lang.motion');
      else root.classList.add('lang-enter');
    }
  } catch (_) { /* Enter animation is optional when storage is blocked. */ }
})();
