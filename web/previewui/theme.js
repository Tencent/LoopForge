(() => {
  const root = document.documentElement;
  const embedded = window.parent !== window;
  if (embedded) root.classList.add('is-embedded');

  const resolveInitialTheme = () => {
    try {
      const keys = ['agentflow.theme.v3', 'agentflow.native-chat.theme', 'loopforge.theme.v3'];
      for (const k of keys) {
        const pref = localStorage.getItem(k);
        if (pref === 'light' || pref === 'dark') return pref;
        if (pref === 'system') return matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
      }
      if (!embedded) {
        const saved = localStorage.getItem('loopforge.preview.theme');
        if (saved === 'light' || saved === 'dark') return saved;
      }
    } catch {}
    return '';
  };

  const applyTheme = theme => {
    if (theme === 'light' || theme === 'dark') root.dataset.previewTheme = theme;
  };
  applyTheme(resolveInitialTheme());

  let lang = /^zh(?:-|$)/i.test(navigator.language || '') ? 'zh' : 'en';
  try {
    const saved = localStorage.getItem('loopforge.lang');
    if (saved === 'en' || saved === 'zh') lang = saved;
  } catch {}
  const applyLang = nextLang => {
    if (nextLang !== 'en' && nextLang !== 'zh') return;
    lang = nextLang;
    root.lang = lang === 'en' ? 'en' : 'zh-CN';
    if (lang !== 'en') return;
    const titleEl = document.querySelector('[data-i18n-key="title"]');
    if (titleEl) titleEl.textContent = 'Select Preview Site';
    const countEl = document.querySelector('[data-site-count]');
    if (countEl) {
      const n = Number(countEl.dataset.siteCount || '0');
      countEl.textContent = `${n} site${n === 1 ? '' : 's'}`;
    }
    const descEl = document.querySelector('[data-i18n-key="desc"]');
    if (descEl) {
      const n = Number(countEl?.dataset.siteCount || '0');
      descEl.textContent = `${n} frontend ${n === 1 ? 'repository' : 'repositories'} built in this run. Select a site to preview.`;
    }
    document.querySelectorAll('[data-i18n-key="open"]').forEach(el => {
      el.textContent = 'Open preview';
    });
    const searchEl = document.querySelector('[data-site-search]');
    if (searchEl) {
      searchEl.placeholder = 'Filter by repository name or directory…';
      searchEl.setAttribute('aria-label', 'Filter preview sites');
    }
    const emptyEl = document.querySelector('[data-site-empty]');
    if (emptyEl) emptyEl.textContent = 'No matching preview sites';
  };

  const collectSites = () => {
    const links = [...document.querySelectorAll('main a[href]')];
    return links.map(link => {
      let name = link.dataset.siteName || '';
      let dir = link.dataset.siteDir || '';
      if (!name) {
        const clone = link.cloneNode(true);
        const small = clone.querySelector('small');
        if (small) {
          dir = small.textContent.trim();
          small.remove();
        }
        name = clone.textContent.trim();
      }
      return { name, dir, href: link.href };
    }).filter(s => s.href);
  };

  let parentOrigin = '';
  try {
    if (document.referrer) {
      const ref = new URL(document.referrer);
      if (ref.protocol === 'http:' || ref.protocol === 'https:') parentOrigin = ref.origin;
    }
  } catch {}

  const postToParent = payload => {
    if (!embedded || !parentOrigin) return;
    try {
      window.parent.postMessage(payload, parentOrigin);
    } catch {}
  };

  if (embedded) {
    window.addEventListener('message', event => {
      if (event.source !== window.parent || event.data?.type !== 'loopforge:preview-theme') return;
      if (event.origin && event.origin !== 'null') parentOrigin = event.origin;
      const { theme, lang: nextLang } = event.data;
      applyTheme(theme);
      if (nextLang) applyLang(nextLang);
      if (document.readyState !== 'loading') {
        postToParent({ type: 'loopforge:preview-sites', sites: collectSites() });
      }
    });
  }

  document.addEventListener('DOMContentLoaded', () => {
    applyLang(lang);
    const sites = collectSites();
    if (embedded) {
      postToParent({ type: 'loopforge:preview-sites', sites });
    }
    document.querySelector('main')?.addEventListener('click', event => {
      const link = event.target.closest?.('a[href]');
      if (!link || !embedded) return;
      const item = sites.find(s => s.href === link.href) || { name: link.dataset.siteName || link.textContent.trim(), dir: link.dataset.siteDir || '', href: link.href };
      postToParent({ type: 'loopforge:preview-site-selected', ...item });
    });
    const search = document.querySelector('[data-site-search]');
    const empty = document.querySelector('[data-site-empty]');
    if (search) {
      search.addEventListener('input', () => {
        const q = search.value.trim().toLocaleLowerCase();
        let shown = 0;
        document.querySelectorAll('.site-item').forEach(li => {
          const link = li.querySelector('a[href]');
          const hay = `${link?.dataset.siteName || ''} ${link?.dataset.siteDir || ''}`.toLocaleLowerCase();
          const match = !q || hay.includes(q);
          li.hidden = !match;
          if (match) shown++;
        });
        if (empty) empty.hidden = shown > 0;
      });
    }
    const toggle = document.querySelector('[data-site-theme-toggle]');
    if (toggle) {
      toggle.addEventListener('click', () => {
        const current = root.dataset.previewTheme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
        const next = current === 'dark' ? 'light' : 'dark';
        applyTheme(next);
        try { localStorage.setItem('loopforge.preview.theme', next); } catch {}
      });
    }
  });
})();
