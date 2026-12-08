const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const code = fs.readFileSync(require('node:path').join(__dirname, 'app/runs.js'), 'utf8');
function extract(name) {
  const start = code.indexOf(`function ${name}(`);
  assert.ok(start >= 0, name);
  const end = code.indexOf('\n}', start) + 2;
  return (code.slice(start - 6, start) === 'async ' ? 'async ' : '') + code.slice(start, end);
}

const previewBackendLogic = ['previewSiteLink', 'activePreviewSite', 'previewBackendState'].map(extract).join('\n');
const previewBindings = [previewBackendLogic, ...['bindPreviewPane', 'syncPreviewPickerTheme', 'bindDesignReference'].map(extract)].join('\n');

async function testDownload({status = 200, type = 'application/zip', message = ''} = {}) {
  const calls = [], notifications = [], timers = [];
  const caption = {textContent: '下载静态文件'};
  const button = {disabled: false, querySelector: () => caption};
  const anchor = {click() { calls.push(['click', this.href, this.download]); }, remove() { calls.push(['remove']); }};
  let release;
  const waiting = new Promise(resolve => { release = resolve; });
  const context = {
    fetch: async path => {
      calls.push(['fetch', path]);
      await waiting;
      return {
        ok: status === 200, status,
        headers: {get: () => type},
        json: async () => ({error: message}),
        blob: async () => 'zip-content'
      };
    },
    document: {createElement: () => anchor, body: {appendChild() {}}},
    URL: {
      createObjectURL(blob) { assert.equal(blob, 'zip-content'); return 'blob:download'; },
      revokeObjectURL(url) { calls.push(['revoke', url]); }
    },
    toast: (...args) => notifications.push(args),
    setTimeout: callback => timers.push(callback)
  };
  vm.createContext(context);
  vm.runInContext(extract('downloadRunPreview'), context);
  const task = context.downloadRunPreview('run?test', button);
  assert.equal(button.disabled, true);
  assert.equal(caption.textContent, '正在打包…');
  await context.downloadRunPreview('run?test', button);
  assert.equal(calls.length, 1, 'repeated click must not start another request');
  release();
  await task;
  assert.equal(button.disabled, false);
  assert.equal(caption.textContent, '下载静态文件');
  assert.deepEqual(calls[0], ['fetch', '/api/runs/run%3Ftest/preview/download']);
  timers.forEach(callback => callback());
  return {calls, notifications};
}

(async () => {
  const context = {
    state: {runPreview: {runId: 'run-1', info: {status: 'ready', fileCount: 3}, session: {url: 'https://preview.test/'}}},
    runPreviewDeclared: () => true,
    runPreviewIsCompose: () => false,
    escapeHTML: value => String(value),
    window: {location: {protocol: 'http:'}}
  };
  vm.createContext(context);
  vm.runInContext(previewBackendLogic + '\n' + extract('previewPaneHTML'), context);
  const run = {id: 'run-1'};
  assert.match(context.previewPaneHTML(run), /data-preview-download/);
  assert.match(context.previewPaneHTML(run), /下载静态文件/);
  assert.doesNotMatch(context.previewPaneHTML(run), /data-preview-site-menu/);
  assert.match(context.previewPaneHTML(run), /aria-label="前端预览"/);
  assert.doesNotMatch(context.previewPaneHTML(run), /<iframe[^>]*title=/);
  context.state.runPreview.info.repositorySites = true;
  assert.match(context.previewPaneHTML(run), /data-preview-site-menu/);
  assert.match(context.previewPaneHTML(run), /data-preview-open aria-label="独立窗口"/);
  assert.match(context.previewPaneHTML(run), /data-icon="download"/);
  const sent = [];
  const siteFrame = {
    src: 'https://preview.test/',
    getAttribute: () => 'https://preview.test/',
    contentWindow: {postMessage: ({type, theme}, origin) => sent.push([type, theme, origin])}
  };
  context.document = {documentElement: {dataset: {theme: 'dark'}}};
  context.URL = URL;
  vm.runInContext(previewBindings, context);
  context.bindPreviewPane(run, {querySelector: selector => ({
    '[data-preview-frame]': siteFrame
  })[selector]});
  assert.equal(siteFrame.src, 'https://preview.test/');
  siteFrame.onload();
  assert.deepEqual(sent, [['loopforge:preview-theme', 'dark', 'https://preview.test']]);
  context.document.documentElement.dataset.theme = 'light';
  siteFrame.onload();
  assert.deepEqual(sent[1], ['loopforge:preview-theme', 'light', 'https://preview.test']);
  for (const status of ['pending', 'archiving', 'failed', 'expired', 'deleted']) {
    context.state.runPreview.info.status = status;
    assert.doesNotMatch(context.previewPaneHTML(run), /data-preview-download/, status);
  }
  context.runPreviewIsCompose = () => true;
  context.previewEnvCardsHTML = list => `cards:${list ? list.items.length : 'loading'}`;
  assert.equal(context.previewPaneHTML(run), 'cards:loading');
  context.state.runPreviewEnvs = {runId: 'run-1', list: {items: [{}]}};
  assert.equal(context.previewPaneHTML(run), 'cards:1', 'compose runs list environments instead of the static archive');
  context.runPreviewIsCompose = () => false;
  context.state.runPreview.info = {status: 'pending'};
  run.nodes = {'af-preview-build': {status: 'failed', error: 'admin 缺少预览入口'}};
  assert.match(context.previewPaneHTML(run), /admin 缺少预览入口/);
  let result = await testDownload();
  assert.deepEqual(result.calls.slice(1), [
    ['click', 'blob:download', 'preview-run?test.zip'], ['remove'], ['revoke', 'blob:download']
  ]);
  assert.equal(result.notifications[0][1], 'ok');
  for (const status of [401, 404, 409, 410, 500]) {
    result = await testDownload({status, message: '下载不可用'});
    assert.equal(result.calls.length, 1, 'failed requests must not download an error body');
    assert.deepEqual(result.notifications, [['下载不可用', 'err']]);
  }
  result = await testDownload({type: 'text/html'});
  assert.equal(result.calls.length, 1, 'a redirected login page is not a ZIP');
  assert.equal(result.notifications[0][1], 'err');

  // Toolbar upgrades: file size display, configured backend chip, and unified dropdown site selector.
  const toolbarRun = {id: 'run-1'};
  context.state.runPreview = {
    runId: 'run-1',
    info: {id: 'pv-1', status: 'ready', fileCount: 12, expandedSize: 131072, repositorySites: true},
    session: {url: 'https://preview.test/p/run-1/index.html', backendUrl: 'https://api.example.com'},
    sites: [
      {id: '1', name: 'Storefront', dir: 'apps/storefront', href: 'https://preview.test/p/run-1/_loopforge-sites/1/index.html'},
      {id: '2', name: 'Admin', dir: 'apps/admin', href: 'https://preview.test/p/run-1/_loopforge-sites/2/index.html'}
    ],
    activeSiteHref: 'https://preview.test/p/run-1/_loopforge-sites/2/index.html',
    activeSiteName: 'Admin'
  };
  const twoSiteHtml = context.previewPaneHTML(toolbarRun);
  assert.match(twoSiteHtml, /role="toolbar"/);
  assert.match(twoSiteHtml, /12 个文件 · 128 KB/);
  assert.match(twoSiteHtml, /run-preview-backend-btn is-configured/);
  assert.match(twoSiteHtml, /run-preview-site-select[^>]*data-preview-site-menu/);
  assert.match(twoSiteHtml, /<span class="run-preview-site-label" data-i18n-data>Admin<\/span>/);
  assert.doesNotMatch(twoSiteHtml, /data-preview-site-href/);

  context.state.runPreview.activeSiteHref = '';
  context.state.runPreview.activeSiteName = '';
  const defaultFirstHtml = context.previewPaneHTML(toolbarRun);
  assert.match(defaultFirstHtml, /<span class="run-preview-site-label" data-i18n-data>Storefront<\/span>/);

  const sites = context.state.runPreview.sites;
  context.state.runPreview.sites = [];
  const loadingSitesHtml = context.previewPaneHTML(toolbarRun);
  assert.match(loadingSitesHtml, /run-preview-site-select is-loading/);
  assert.match(loadingSitesHtml, /<span class="run-preview-site-label">站点列表<\/span>/);
  assert.match(loadingSitesHtml, /data-preview-backend-edit[^>]* disabled/);

  const backendPreview = context.state.runPreview;
  backendPreview.sites = [...sites, {id: '3', name: 'Other', href: 'https://preview.test/p/run-1/_loopforge-sites/3/'}];
  backendPreview.info.siteBackends = {
    '_loopforge-sites/1': 'https://shop-api.example.com',
    '_loopforge-sites/2': ''
  };
  backendPreview.activeSiteHref = sites[0].href;
  assert.equal(context.previewBackendState(backendPreview).url, 'https://shop-api.example.com');
  backendPreview.activeSiteHref = sites[1].href;
  assert.equal(context.previewBackendState(backendPreview).url, '');
  backendPreview.activeSiteHref = 'https://preview.test/p/run-1/_loopforge-sites/3/';
  assert.equal(context.previewBackendState(backendPreview).url, 'https://api.example.com');
  backendPreview.activeSiteHref = 'https://preview.test/p/another/_loopforge-sites/1/';
  assert.equal(context.previewBackendState(backendPreview).disabled, true);

  backendPreview.activeSiteHref = sites[1].href;
  backendPreview.activeSiteName = 'Admin';
  context.lfT = zh => zh;
  context.afPrompt = async options => {
    assert.equal(options.title, '站点后端 · Admin');
    assert.equal(options.defaultValue, '');
    return 'https://admin-api.example.com';
  };
  let backendRequest;
  context.api = async (route, options) => {
    backendRequest = [route, options.method, JSON.parse(options.body)];
    return {preview:{siteBackends:{'_loopforge-sites/2':'https://admin-api.example.com'}}};
  };
  context.renderPreviewPane = () => {};
  context.toast = () => {};
  vm.runInContext(extract('editPreviewBackend'), context);
  await context.editPreviewBackend(toolbarRun);
  assert.deepEqual(backendRequest, ['/api/runs/run-1/preview/sites/2/backend','PUT',{backendUrl:'https://admin-api.example.com'}]);
  assert.equal(backendPreview.info.siteBackends['_loopforge-sites/1'], 'https://shop-api.example.com');
  assert.equal(context.previewBackendState(backendPreview).url, 'https://admin-api.example.com');
  assert.equal(backendPreview.activeSiteName, 'Admin');

  // Unified selector default-first selection, site selection sync, and cross-origin postMessage filtering.
  const listeners = new Map();
  const opened = [];
  const docEl = {dataset: {theme: 'light', lang: 'en'}};
  const subBtnHandlers = {};
  const labelNode = {
    textContent: '站点列表',
    attrs: {},
    setAttribute(k, v) { this.attrs[k] = v; },
    removeAttribute(k) { delete this.attrs[k]; }
  };
  const leadIconNode = {
    attrs: {'data-icon': 'layers'},
    getAttribute(k) { return this.attrs[k] || ''; },
    setAttribute(k, v) { this.attrs[k] = v; }
  };
  const makeBtn = (attrs = {}) => {
    const classes = new Set();
    const store = {...attrs};
    return {
      attributes: store,
      classList: {toggle: (cls, force) => (force ? classes.add(cls) : classes.delete(cls)), add: cls => classes.add(cls), remove: cls => classes.delete(cls), has: cls => classes.has(cls)},
      getAttribute: k => store[k] || '',
      setAttribute: (k, v) => { store[k] = v; },
      removeAttribute: k => { delete store[k]; },
      querySelector: sel => (sel === '.run-preview-site-label' ? labelNode : sel === '.agent-icon[data-icon]' ? leadIconNode : null),
      addEventListener: (ev, fn) => { subBtnHandlers[store['data-test-id'] || ev] = fn; }
    };
  };
  const menuBtn = makeBtn({'data-test-id': 'menu'});
  const openBtn = makeBtn({'data-test-id': 'open'});
  const previewURL = 'https://preview.test/preview/0123456789abcdef0123456789abcdef/';
  const multiFrame = {
    src: previewURL,
    getAttribute: k => ({'data-run-id': 'run-1', 'data-session-url': previewURL, src: previewURL})[k] || '',
    contentWindow: {postMessage: () => {}}
  };
  const activePane = {
    querySelector: sel => ({
      '[data-preview-frame]': multiFrame,
      'iframe[data-preview-frame]': multiFrame,
      '[data-preview-site-menu]': menuBtn,
      '[data-preview-open]': openBtn
    })[sel] || null,
    querySelectorAll: () => []
  };
  const msgCtx = {
    state: {runPreview: {runId: 'run-1', info: {status: 'ready', repositorySites: true}, session: {url: previewURL}, sites: [], activeSiteHref: '', activeSiteName: ''}},
    document: {documentElement: docEl, querySelector: sel => (sel === '#runDetail [data-run-pane="preview"]' ? activePane : null)},
    window: {
      location: {href: 'https://app.test/runs/run-1'},
      addEventListener: (ev, fn) => listeners.set(ev, fn),
      open: (u, t, f) => opened.push([u, t, f])
    },
    URL,
    // Fork: compose preview runs list environments instead; this run is static.
    runPreviewIsCompose: () => false
  };
  vm.createContext(msgCtx);
  vm.runInContext(previewBindings, msgCtx);
  msgCtx.bindPreviewPane({id: 'run-1'}, activePane);
  const onMessage = listeners.get('message');
  assert.ok(onMessage);
  onMessage({
    origin: 'https://evil.test',
    source: multiFrame.contentWindow,
    data: {type: 'loopforge:preview-sites', sites: [{name: 'Evil', href: 'https://preview.test/p/run-1/a'}]}
  });
  assert.equal(msgCtx.state.runPreview.sites.length, 0);
  onMessage({
    origin: 'https://preview.test',
    source: multiFrame.contentWindow,
    data: {
      type: 'loopforge:preview-sites',
      sites: [
        {name: 'Storefront', href: previewURL+'_loopforge-sites/1/', dir: 'apps/storefront'},
        {name: 'Admin', href: previewURL+'_loopforge-sites/2/', dir: 'apps/admin'},
        {name: 'Duplicate', href: previewURL+'_loopforge-sites/2/index.html', dir: 'apps/admin'},
        {name: 'Invalid prefix', href: 'preview/_loopforge-sites/3/', dir: 'bad'},
        {name: 'Escape', href: 'https://preview.test/other/index.html', dir: 'bad'},
        {name: 'XSS', href: 'javascript:alert(1)', dir: 'bad'}
      ]
    }
  });
  assert.deepEqual(JSON.parse(JSON.stringify(msgCtx.state.runPreview.sites)), [
    {id: '1', name: 'Storefront', dir: 'apps/storefront', href: previewURL+'_loopforge-sites/1/'},
    {id: '2', name: 'Admin', dir: 'apps/admin', href: previewURL+'_loopforge-sites/2/'}
  ]);
  assert.equal(msgCtx.state.runPreview.activeSiteHref, previewURL+'_loopforge-sites/1/');
  assert.equal(msgCtx.state.runPreview.activeSiteName, 'Storefront');
  assert.equal(multiFrame.src, previewURL+'_loopforge-sites/1/');
  assert.equal(labelNode.textContent, 'Storefront');
  assert.equal(leadIconNode.getAttribute('data-icon'), 'globe');

  onMessage({
    origin: 'https://preview.test',
    source: multiFrame.contentWindow,
    data: {type: 'loopforge:preview-site-selected', href: previewURL+'_loopforge-sites/2/'}
  });
  assert.equal(msgCtx.state.runPreview.activeSiteHref, previewURL+'_loopforge-sites/2/');
  assert.equal(labelNode.textContent, 'Admin');
  subBtnHandlers['open']();
  assert.deepEqual(opened, [[previewURL+'_loopforge-sites/2/', '_blank', 'noopener']]);
})().catch(error => { console.error(error); process.exit(1); });
