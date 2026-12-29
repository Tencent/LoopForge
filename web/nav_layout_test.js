const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

function makeElement(tag, { id = '', className = '', dataset = {}, attrs = {} } = {}) {
  const classes = new Set(className ? className.split(/\s+/).filter(Boolean) : []);
  const attributes = new Map(Object.entries(attrs));
  const el = {
    tagName: tag.toUpperCase(),
    id,
    dataset: { ...dataset },
    children: [],
    parentElement: null,
    style: {},
    tabIndex: 0,
    classList: {
      add(...names) { names.forEach(n => classes.add(n)); },
      remove(...names) { names.forEach(n => classes.delete(n)); },
      toggle(name, force) {
        if (force === undefined) {
          if (classes.has(name)) { classes.delete(name); return false; }
          classes.add(name); return true;
        }
        if (force) classes.add(name); else classes.delete(name);
        return Boolean(force);
      },
      contains(name) { return classes.has(name); },
    },
    setAttribute(name, value) { attributes.set(name, String(value)); },
    getAttribute(name) { return attributes.has(name) ? attributes.get(name) : null; },
    append(...nodes) {
      for (const node of nodes) {
        if (node.parentElement) {
          const prev = node.parentElement.children;
          const idx = prev.indexOf(node);
          if (idx >= 0) prev.splice(idx, 1);
        }
        node.parentElement = el;
        el.children.push(node);
      }
    },
    prepend(...nodes) {
      for (const node of [...nodes].reverse()) {
        if (node.parentElement) {
          const prev = node.parentElement.children;
          const idx = prev.indexOf(node);
          if (idx >= 0) prev.splice(idx, 1);
        }
        node.parentElement = el;
        el.children.unshift(node);
      }
    },
    querySelectorAll(selector) {
      const out = [];
      const visit = node => {
        for (const child of node.children) {
          if (selector === '[data-nav-layout]' && 'navLayout' in child.dataset) out.push(child);
          if (selector === '[data-upp-lang]' && 'uppLang' in child.dataset) out.push(child);
          visit(child);
        }
      };
      visit(el);
      return out;
    },
    querySelector() { return null; },
  };
  return el;
}

function loadNavLayoutHarness(savedValue, { compact = false, lang = 'zh' } = {}) {
  const storage = new Map();
  if (savedValue !== undefined) storage.set('agentflow.navLayout.v1', savedValue);
  let isCompact = compact;

  const rail = makeElement('aside', { id: 'platformRail', className: 'platform-rail' });
  const railNav = makeElement('nav', { className: 'rail-nav' });
  const railBottom = makeElement('div', { className: 'rail-bottom' });
  const profileWrap = makeElement('div', { id: 'userProfileWrap', className: 'user-profile-wrap rail-profile-wrap is-open' });
  const userBadge = makeElement('div', { id: 'userBadge', attrs: { 'aria-expanded': 'true' } });
  const seg = makeElement('div', { className: 'upp-nav-layout-seg' });
  const leftBtn = makeElement('button', { dataset: { navLayout: 'left' } });
  const topBtn = makeElement('button', { dataset: { navLayout: 'top' } });
  seg.append(leftBtn, topBtn);
  const langSeg = makeElement('div', { className: 'upp-lang-seg' });
  const zhBtn = makeElement('button', { dataset: { uppLang: 'zh' } });
  const enBtn = makeElement('button', { dataset: { uppLang: 'en' } });
  langSeg.append(zhBtn, enBtn);
  profileWrap.append(userBadge, seg, langSeg);
  railBottom.append(profileWrap);
  rail.append(railNav, railBottom);

  const topbar = makeElement('header', { className: 'topbar' });
  const searchBtn = makeElement('button', { id: 'commandPaletteTrigger', className: 'command-trigger' });
  topbar.append(searchBtn);

  const body = makeElement('body');
  const docEl = makeElement('html', { dataset: { lang } });

  const flowsSrc = fs.readFileSync(path.join(__dirname, 'app/flows.js'), 'utf8');
  const start = flowsSrc.indexOf("const NAV_LAYOUT_STORAGE_KEY='agentflow.navLayout.v1';");
  assert.ok(start >= 0, 'flows.js must define NAV_LAYOUT_STORAGE_KEY');
  const end = flowsSrc.indexOf('\nfunction statusText(', start);
  assert.ok(end > start, 'flows.js must keep nav layout helpers before statusText');
  const snippet = flowsSrc.slice(start, end);

  const byId = {
    platformRail: rail,
    userProfileWrap: profileWrap,
    userBadge,
    commandPaletteTrigger: searchBtn,
  };
  const ctx = {
    localStorage: {
      getItem: k => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => { storage.set(k, String(v)); },
    },
    matchMedia: query => ({ matches: query === '(max-width: 1000px)' ? isCompact : false }),
    document: {
      documentElement: docEl,
      body,
      getElementById: id => byId[id] || null,
      querySelector: sel => ({ '.topbar': topbar, '.rail-nav': railNav, '.rail-bottom': railBottom }[sel] || null),
      querySelectorAll: sel => ({ '.upp-nav-layout-seg': [seg], '.upp-lang-seg': [langSeg] }[sel] || []),
    },
    window: {},
    requestAnimationFrame: fn => fn(),
  };
  vm.createContext(ctx);
  vm.runInContext(snippet, ctx);
  return {
    ctx, storage, rail, railNav, railBottom, topbar, searchBtn, body, docEl,
    profileWrap, userBadge, leftBtn, topBtn, zhBtn, enBtn,
    setCompact(next) { isCompact = next; },
  };
}

test('readNavLayout defaults to left and accepts only left or top', () => {
  assert.equal(loadNavLayoutHarness(undefined).ctx.readNavLayout(), 'left');
  assert.equal(loadNavLayoutHarness('invalid').ctx.readNavLayout(), 'left');
  assert.equal(loadNavLayoutHarness('left').ctx.readNavLayout(), 'left');
  assert.equal(loadNavLayoutHarness('top').ctx.readNavLayout(), 'top');
});

test('applyNavLayout moves rail containers into topbar and restores them to platformRail', () => {
  const h = loadNavLayoutHarness(undefined);
  h.ctx.applyNavLayout('top', { persist: true });
  assert.equal(h.storage.get('agentflow.navLayout.v1'), 'top');
  assert.equal(h.docEl.dataset.navLayout, 'top');
  assert.equal(h.body.classList.contains('nav-layout-top'), true);
  assert.equal(h.topbar.children[0], h.railNav);
  assert.equal(h.topbar.children[1], h.searchBtn);
  assert.equal(h.topbar.children[2], h.railBottom);
  assert.equal(h.rail.children.length, 0);
  assert.equal(h.topBtn.classList.contains('active'), true);
  assert.equal(h.topBtn.getAttribute('aria-checked'), 'true');
  assert.equal(h.leftBtn.classList.contains('active'), false);
  assert.equal(h.leftBtn.getAttribute('aria-checked'), 'false');

  h.ctx.applyNavLayout('left', { persist: true });
  assert.equal(h.storage.get('agentflow.navLayout.v1'), 'left');
  assert.equal(h.docEl.dataset.navLayout, 'left');
  assert.equal(h.body.classList.contains('nav-layout-top'), false);
  assert.deepEqual(h.rail.children, [h.railNav, h.railBottom]);
  assert.deepEqual(h.topbar.children, [h.searchBtn]);
  assert.equal(h.leftBtn.classList.contains('active'), true);
  assert.equal(h.topBtn.classList.contains('active'), false);
});

test('compact mobile viewport auto-merges nav into topbar without overwriting saved left preference', () => {
  const h = loadNavLayoutHarness('left', { compact: true });
  h.ctx.applyNavLayout(h.ctx.readNavLayout(), { persist: false });
  assert.equal(h.storage.get('agentflow.navLayout.v1'), 'left');
  assert.equal(h.docEl.dataset.navLayout, 'top');
  assert.equal(h.body.classList.contains('nav-layout-top'), true);
  assert.equal(h.topbar.children[0], h.railNav);
  assert.equal(h.topbar.children[2], h.railBottom);
  assert.equal(h.leftBtn.classList.contains('active'), true);

  h.setCompact(false);
  h.ctx.applyNavLayout(h.ctx.readNavLayout(), { persist: false });
  assert.equal(h.docEl.dataset.navLayout, 'left');
  assert.equal(h.body.classList.contains('nav-layout-top'), false);
  assert.deepEqual(h.rail.children, [h.railNav, h.railBottom]);
});

test('renderLangSegment activates the current document language radio option', () => {
  const zh = loadNavLayoutHarness('left', { lang: 'zh' });
  zh.ctx.renderLangSegment();
  assert.equal(zh.zhBtn.classList.contains('active'), true);
  assert.equal(zh.zhBtn.getAttribute('aria-checked'), 'true');
  assert.equal(zh.enBtn.classList.contains('active'), false);
  assert.equal(zh.enBtn.getAttribute('aria-checked'), 'false');

  const en = loadNavLayoutHarness('left', { lang: 'en' });
  en.ctx.renderLangSegment();
  assert.equal(en.enBtn.classList.contains('active'), true);
  assert.equal(en.enBtn.getAttribute('aria-checked'), 'true');
  assert.equal(en.zhBtn.classList.contains('active'), false);
});

test('setNavLayout closes open profile popover when switching layout', () => {
  const h = loadNavLayoutHarness('left');
  h.ctx.applyNavLayout('left', { persist: false });
  assert.equal(h.profileWrap.classList.contains('is-open'), true);
  h.ctx.setNavLayout('top');
  assert.equal(h.profileWrap.classList.contains('is-open'), false);
  assert.equal(h.userBadge.getAttribute('aria-expanded'), 'false');
  assert.equal(h.storage.get('agentflow.navLayout.v1'), 'top');
});

test('boot-theme.js restores dataset.navLayout before first paint and forces top on compact viewports', () => {
  const bootSrc = fs.readFileSync(path.join(__dirname, 'boot-theme.js'), 'utf8');
  const runBoot = (savedLayout, compact = false) => {
    const docEl = { dataset: {} };
    const ctx = {
      localStorage: {
        getItem: k => (k === 'agentflow.navLayout.v1' ? savedLayout : null),
      },
      matchMedia: query => ({ matches: query === '(max-width: 1000px)' ? compact : false }),
      document: { documentElement: docEl },
    };
    vm.runInNewContext(bootSrc, ctx);
    return docEl.dataset;
  };
  assert.equal(runBoot(null, false).navLayout, 'left');
  assert.equal(runBoot('bogus', false).navLayout, 'left');
  assert.equal(runBoot('top', false).navLayout, 'top');
  assert.equal(runBoot('left', true).navLayout, 'top');
  assert.equal(runBoot(null, true).navLayout, 'top');
});

test('static invariants for index.html, navigation.css, platform.css, and topbar-harness.css', () => {
  const html = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
  const navCSS = fs.readFileSync(path.join(__dirname, 'app/navigation.css'), 'utf8');
  const platformCSS = fs.readFileSync(path.join(__dirname, 'platform.css'), 'utf8');
  const topbarCSS = fs.readFileSync(path.join(__dirname, 'app/topbar-harness.css'), 'utf8');

  // Keep static #platformRail intact for rail_sidebar_toggle_test.go and syntax_test.go.
  const railIdx = html.indexOf('id="platformRail"');
  const sidebarIdx = html.indexOf('class="platform-sidebar"');
  assert.ok(railIdx > 0 && railIdx < sidebarIdx, '#platformRail must stay before .platform-sidebar in index.html');
  assert.ok(html.indexOf('class="rail-bottom"') < html.indexOf('id="railSettingsEntry"'));

  // Mobile media query must tuck both #themeToggle and #langToggle into the profile menu.
  assert.ok(navCSS.includes('.topbar #themeToggle,\n  .topbar #langToggle {\n    display: none !important;'));
  assert.ok(navCSS.includes('.upp-lang {\n    display: none;'));
  assert.ok(navCSS.includes('.upp-nav-layout {\n    display: none;'));

  // Never declare --hui-* outside harness-ui.css.
  assert.equal(/--hui-[a-z0-9-]+\s*:/.test(navCSS), false, 'navigation.css must not declare --hui-* tokens');
  assert.equal(/--hui-[a-z0-9-]+\s*:/.test(platformCSS), false, 'platform.css must not declare --hui-* tokens');

  // Preserve theme_sync_test.go literal CSS assertions.
  for (const needle of ['.upp-theme{', '.upp-theme-seg>button{', '[data-theme="dark"] .upp-theme-seg']) {
    assert.ok(platformCSS.includes(needle), `platform.css missing ${needle}`);
  }

  // Topbar harness must not force visible display with !important.
  assert.equal(/display:\s*(?:flex|inline-flex|grid|block)[^;]*!important/.test(topbarCSS), false);
});
