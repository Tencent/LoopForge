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
  const assets = document.querySelector('meta[name="loopforge-chat-assets"]');
  if (!assets) return;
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
