(() => {
  if (window.parent === window) return;
  window.addEventListener('message', event => {
    if (event.source !== window.parent || event.data?.type !== 'loopforge:preview-theme') return;
    const { theme } = event.data;
    if (theme === 'light' || theme === 'dark') document.documentElement.dataset.previewTheme = theme;
  });
})();
