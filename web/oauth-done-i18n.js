// OAuth completion pages are separate windows, so read the shared preference here.
(() => {
  let english = false;
  try { english = localStorage.getItem('loopforge.lang') === 'en'; } catch { /* Keep the Chinese default. */ }
  if (!english) return;
  document.documentElement.lang = 'en';
  document.title = document.documentElement.dataset.titleEn;
  document.querySelectorAll('[data-i18n-en]').forEach(element => {
    element.textContent = element.dataset.i18nEn;
  });
})();
