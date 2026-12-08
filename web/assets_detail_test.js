const assert = require('assert');
const fs = require('fs');
const vm = require('vm');

// argv[2]: app/assets.js, argv[3]: app.js
const assetsSrc = fs.readFileSync(process.argv[2], 'utf8');
const appSrc = fs.readFileSync(process.argv[3], 'utf8');
function slice(src, from, to) {
  const start = src.indexOf(from);
  assert.ok(start >= 0, `${from} not found`);
  const end = src.indexOf(to, start);
  assert.ok(end > start, `${to} not found after ${from}`);
  return src.slice(start, end);
}

const calls = [];
const ctx = {
  state: {},
  location: { hash: '' },
  history: { state: null, pushState() {}, replaceState() {}, back() {} },
  escapeHTML: v => String(v ?? '').replace(/[&<>'"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;' }[c])),
  lfT: zh => zh,
  huiIcon: name => `<i data-icon="${name}"></i>`,
  catalogOwned: projectId => !!ctx.state.projectFilter && projectId === ctx.state.projectFilter,
  catalogForeign: projectId => !!projectId && projectId !== ctx.state.projectFilter,
  catalogShared: (projectId, shared) => !projectId || (!!shared && projectId !== ctx.state.projectFilter),
  catalogVisible: (projectId, shared) => ctx.catalogOwned(projectId) || ctx.catalogShared(projectId, shared),
  catalogGeneric: () => false,
  workflowDisplayName: workflow => workflow.name || workflow.id,
  runnableWorkflowOptions: () => [],
  renderMarkdown: md => `<p>${md}</p>`,
  lines: v => String(v || '').split('\n').map(x => x.trim()).filter(Boolean),
  toast: msg => calls.push(['toast', msg]),
  api: async (url, opts) => { calls.push(['api', url, opts]); return {}; },
  afConfirm: async () => true,
  activeViewName: () => ctx.state.assetType,
  $: () => null,
  $$: () => [],
  renderWorkflowMeta() {},
  renderProperties() {},
  renderAgentAssetsPanel() {},
};
vm.createContext(ctx);
vm.runInContext(assetsSrc, ctx);
vm.runInContext(slice(appSrc, 'function routePart(', 'function runRouteId('), ctx);
vm.runInContext(slice(appSrc, 'function assetRouteId(', 'async function applyAgentRoute('), ctx);

function reset(type, data) {
  ctx.state = {
    projectFilter: 'p1',
    assetType: type,
    selectedAsset: null,
    assetQuery: '',
    ruleScope: 'project', skillScope: 'project', sandboxScope: 'project',
    data: { projects: [{ id: 'p1', name: '本项目' }, { id: 'p2', name: '平台公共' }], agents: [], sandboxes: [], workflows: [], rules: [], skills: [], ...data },
  };
}

// Vietnamese create forms must never emit mixed-language dynamic labels.
ctx.window = { lfLang: () => 'vi' };
reset('sandboxes');
let vietnameseHeader = ctx.assetDetailHeadHTML({}, { creating: true, dirty: false });
assert.ok(vietnameseHeader.includes('Sandbox mới') && vietnameseHeader.includes('Nhập mã định danh'), vietnameseHeader);
assert.ok(!vietnameseHeader.includes('填写标识和名称后创建'), vietnameseHeader);
let vietnameseFields = ctx.assetBasicFieldsHTML({}, { creating: true });
assert.ok(vietnameseFields.includes('Đặt tên cho sandbox') && !vietnameseFields.includes('给沙箱起个名字'), vietnameseFields);
let vietnamesePane = ctx.assetMainPanesHTML({}, { creating: true, readonly: false });
assert.ok(vietnamesePane.includes('không lưu thông tin xác thực'), vietnamesePane);
// Upstream stores Dockerfile and environment configuration inside the sandbox.
assert.ok(vietnamesePane.includes('name="dockerfileContent"'), vietnamesePane);
assert.ok(vietnamesePane.includes('name="environment"'), vietnamesePane);
assert.ok(vietnamesePane.includes('name="privileged"'), vietnamesePane);
delete ctx.window;

// ---------- Cards: three share states, no actions on the card ----------
reset('rules', {
  rules: [
    { id: 'core', name: 'LoopForge 核心规则', description: '通用纪律', projectId: 'p1', shared: false, priority: 110, global: true, workflowIds: ['a', 'b'] },
    { id: 'go-sql', name: 'Go/SQL', description: '', projectId: 'p1', shared: true, priority: 100 },
    { id: 'tapd', name: 'TAPD 同步', description: '回写约定', projectId: 'p2', shared: true, priority: 80 },
  ],
  agents: [{ id: 'clarify', name: '需求澄清', rules: ['core'] }],
});
const own = ctx.assetCardHTML(ctx.state.data.rules[0]);
assert.ok(own.includes('class="asset-card" role="link" tabindex="0" data-asset-id="core"'), own);
assert.ok(own.includes('<span class="asset-status "><i></i>未共享</span>'), own);
assert.ok(own.includes('编辑<i data-icon="chevron-right">'), own);
assert.ok(own.includes('data-icon="gate"'), 'rules use the gate icon');
assert.ok(own.includes('优先级 110') && own.includes('全局 · 2 个 LOOP') && own.includes('1 个角色引用'), own);
const shared = ctx.assetCardHTML(ctx.state.data.rules[1]);
assert.ok(shared.includes('<span class="asset-status is-on"><i></i>已共享</span>'), shared);
assert.ok(shared.includes('暂无说明') && shared.includes('未被引用'), shared);
const foreign = ctx.assetCardHTML(ctx.state.data.rules[2]);
assert.ok(foreign.includes('<span class="asset-status is-from"><i></i>来自 <span data-i18n-skip>平台公共</span></span>'), foreign);
assert.ok(foreign.includes('查看<i data-icon="chevron-right">'), foreign);
for (const html of [own, shared, foreign]) {
  assert.ok(!/<button/.test(html), 'cards carry no buttons');
  assert.ok(!/data-(share|delete)-asset/.test(html), 'share/delete moved off the card');
  assert.ok(!/class="[^"]*\bopen\b/.test(html), 'card classes must not collide with .open menu state');
}
for (const [type, icon] of [['rules', 'gate'], ['skills', 'skills'], ['sandboxes', 'server']]) {
  assert.strictEqual(ctx.assetIconName(type), icon);
}

// ---------- Search filter and scope counts ----------
assert.deepStrictEqual(ctx.assetFilteredItems().map(a => a.id), ['core', 'go-sql']);
ctx.state.assetQuery = 'GO';
assert.deepStrictEqual(ctx.assetFilteredItems().map(a => a.id), ['go-sql']);
ctx.state.assetQuery = '纪律';
assert.deepStrictEqual(ctx.assetFilteredItems().map(a => a.id), ['core'], 'description matches');
ctx.state.assetQuery = 'zzz';
assert.strictEqual(ctx.assetFilteredItems().length, 0);
assert.ok(ctx.assetGridEmptyHTML().includes('没有匹配「zzz」的规则'), 'search empty state wins');
ctx.state.assetQuery = '';
assert.ok(ctx.assetGridEmptyHTML().includes('当前项目还没有规则') && ctx.assetGridEmptyHTML().includes('data-empty-new'));
ctx.state.ruleScope = 'shared';
assert.deepStrictEqual(ctx.assetFilteredItems().map(a => a.id), ['tapd']);
assert.ok(ctx.assetGridEmptyHTML().includes('其他项目还没有共享规则'));
assert.ok(!ctx.assetGridEmptyHTML().includes('data-empty-new'), 'no create in shared scope');
assert.strictEqual(ctx.assetScopeItems('project').length, 2);
assert.strictEqual(ctx.assetScopeItems('shared').length, 1);
assert.deepStrictEqual({ ...ctx.assetFindVisible('tapd') }.scope, 'shared');
assert.deepStrictEqual({ ...ctx.assetFindVisible('core') }.scope, 'project');
assert.strictEqual(ctx.assetFindVisible('missing'), null);
ctx.state.ruleScope = 'project';

// ---------- Detail head: owned, new, read-only, delete blocked ----------
const buttons = html => (html.match(/data-asset-(back|cancel|share|delete|save)\b/g) || []).map(s => s.replace('data-asset-', ''));
let head = ctx.assetDetailHeadHTML({ id: 'plain', name: 'Plain', projectId: 'p1', shared: false }, {});
assert.deepStrictEqual(buttons(head), ['back', 'share', 'delete', 'save']);
assert.ok(head.includes('共享给其他项目') && head.includes('未共享') && head.includes('删除规则'));
assert.ok(head.includes('data-asset-dirty hidden'), 'dirty hint hidden until edited');
assert.ok(head.includes('type="submit" form="assetForm"'), 'head save submits the persistent form');
assert.ok(!head.includes('data-asset-delete disabled'), 'unblocked delete stays enabled');
assert.ok(ctx.assetDetailHeadHTML({ id: 'plain', name: 'Plain', projectId: 'p1' }, { dirty: true }).includes('data-asset-dirty >'));

head = ctx.assetDetailHeadHTML({ id: 'go-sql', name: 'Go', projectId: 'p1', shared: true }, {});
assert.ok(head.includes('取消共享') && head.includes('asset-badge is-on">已共享'));
assert.ok(head.includes('data-asset-delete disabled aria-disabled="true"'));
assert.ok(head.includes('共享状态的规则不能删除，请先取消共享'), 'shared reason is written out');

head = ctx.assetDetailHeadHTML(ctx.state.data.rules[0], {});
assert.ok(head.includes('data-asset-delete disabled') && head.includes('仍被 1 个角色引用（需求澄清）'), head);

reset('sandboxes', { sandboxes: [{ id: 'generic-docker', name: '通用 Docker', projectId: 'p1', driver: 'docker' }] });
head = ctx.assetDetailHeadHTML(ctx.state.data.sandboxes[0], {});
assert.ok(head.includes('内置沙箱 generic-docker 不能删除'), 'builtin reason');
assert.ok(ctx.assetOverviewCardHTML(ctx.state.data.sandboxes[0]).includes('<dt>类型</dt><dd>内置</dd>'));
assert.ok(ctx.assetCardHTML({ id: 'd', projectId: 'p1', driver: 'docker', dockerfile: { content: 'FROM x\nRUN y\n' } }).includes('Dockerfile 2 行'));
assert.ok(ctx.assetCardHTML({ id: 'd', projectId: 'p1', driver: 'docker' }).includes('Docker'));
assert.ok(ctx.assetCardHTML({ id: 'n', projectId: 'p1', driver: 'seatbelt' }).includes('系统轻量隔离'));
assert.ok(ctx.assetCardHTML({ id: 'l', projectId: 'p1', driver: 'local' }).includes('系统轻量隔离'), 'an unmigrated local row reads as native');

reset('skills', {});
ctx.state.selectedAsset = '__new__';
head = ctx.assetDetailHeadHTML({ id: '', name: '' }, { creating: true });
assert.deepStrictEqual(buttons(head), ['back', 'cancel', 'save']);
assert.ok(head.includes('新建技能') && head.includes('创建技能') && head.includes('在「文件」里上传本地技能'));
assert.ok(!head.includes('asset-badge'), 'no status badge while creating');

reset('rules', { rules: [{ id: 'tapd', name: 'TAPD', projectId: 'p2', shared: true }] });
head = ctx.assetDetailHeadHTML(ctx.state.data.rules[0], {});
assert.deepStrictEqual(buttons(head), ['back']);
assert.ok(head.includes('来自 <span data-i18n-skip>平台公共</span>') && head.includes('只读 · 可直接在本项目使用'));

// ---------- Routes ----------
const route = hash => { ctx.location.hash = hash; return ctx.assetRouteId(); };
assert.strictEqual(route('#/rules/a%2Fb'), 'a/b');
assert.strictEqual(route('#/rules'), '');
assert.strictEqual(route('#/agents/x'), '');
assert.strictEqual(route('#/sandboxes/new'), 'new');
assert.strictEqual(ctx.assetViewHash('rules', 'a/b'), '#/rules/a%2Fb');
assert.strictEqual(ctx.assetViewHash('skills', '__new__'), '#/skills/new');
assert.strictEqual(ctx.assetViewHash('skills'), '#/skills');

// ---------- Form fields and save payloads per type ----------
function fakeForm(values) {
  const { contextFiles = {}, ...fields } = values;
  const elements = {};
  for (const [name, value] of Object.entries(fields)) elements[name] = typeof value === 'boolean' ? { checked: value, value: '' } : { value };
  const rows = Object.entries(contextFiles).map(([path, content]) => ({ querySelector: name => ({ value: name === '[data-context-path]' ? path : content }) }));
  return { elements, querySelectorAll: name => name === '[data-context-file]' ? rows : [], querySelector: () => null };
}
function renderedFieldNames(type, asset) {
  const form = { innerHTML: '', elements: { driver: { value: asset.driver || 'docker', form: null } }, querySelectorAll: () => [], querySelector: () => null };
  const saved$ = ctx.$;
  ctx.$ = sel => (sel === '#assetForm' ? form : null);
  ctx.state.selectedAsset = asset.id;
  ctx.renderAssetForm(asset);
  ctx.$ = saved$;
  return [...form.innerHTML.matchAll(/ name="([^"]+)"/g)].map(m => m[1]).sort();
}
async function save(type, existing, values) {
  reset(type, { [type]: [existing] });
  ctx.state.selectedAsset = existing.id;
  calls.length = 0;
  await ctx.saveAsset({ preventDefault() {}, currentTarget: fakeForm(values) });
  const put = calls.find(c => c[0] === 'api');
  assert.ok(put, `${type} save issued no request: ${JSON.stringify(calls)}`);
  assert.strictEqual(put[1], `/api/${type}`);
  return JSON.parse(put[2].body);
}

(async () => {
  const base = { name: 'N', description: 'D' };
  const sandboxFields = [
    'cpuCores', 'dependencyCache', 'description', 'dockerfileContent', 'driver',
    'environment', 'id', 'memoryMiB', 'name', 'privileged', 'readOnlyRootFS', 'storageMiB', 'toolchain',
  ];
  const cases = [
    ['rules', { id: 'r', projectId: 'p1', shared: true, priority: 100, content: 'x' },
      { id: 'r', ...base, priority: '120', content: '# hi', global: false },
      { id: 'r', name: 'N', description: 'D', projectId: 'p1', shared: true, priority: 120, content: '# hi', global: false, workflowIds: [] },
      ['content', 'description', 'global', 'id', 'name', 'priority']],
    ['skills', { id: 's', projectId: 'p1', fileRefs: [{ path: 'SKILL.md', size: 3 }], content: 'c', files: {} },
      { id: 's', ...base },
      { id: 's', name: 'N', description: 'D', projectId: 'p1', shared: false },
      ['description', 'id', 'name']],
    ['sandboxes', { id: 'x', projectId: 'p1', driver: 'docker', dockerfile: { content: 'FROM old' } },
      {
        id: 'x', ...base, driver: 'docker', toolchain: ' Python 3.12 ', environment: '{}',
        dockerfileContent: 'FROM x', contextFiles: { a: 'b' }, readOnlyRootFS: true,
        privileged: true, cpuCores: '1.25', memoryMiB: '1536', storageMiB: '8192',
      },
      {
        id: 'x', ...base, projectId: 'p1', shared: false, driver: 'docker', toolchain: 'Python 3.12',
        environment: {}, dockerfile: { content: 'FROM x', files: { a: 'b' } }, readOnlyRootFS: true,
        privileged: true, cpuMillicores: 1250, memoryMiB: 1536, storageMiB: 8192,
      },
      sandboxFields],
    ['sandboxes', { id: 'n', projectId: 'p1', driver: 'native', toolchain: 'JDK 21' },
      {
        id: 'n', ...base, driver: 'native', toolchain: '', environment: '{"JAVA_HOME":"/opt/jdk"}',
        dockerfileContent: 'FROM x', readOnlyRootFS: true,
        privileged: true, cpuCores: '1.25', memoryMiB: '1536', storageMiB: '8192',
      },
      { id: 'n', name: 'N', description: 'D', projectId: 'p1', shared: false, driver: 'native', toolchain: '', environment: { JAVA_HOME: '/opt/jdk' } },
      sandboxFields],
  ];
  for (const [type, existing, values, body, fields] of cases) {
    assert.deepStrictEqual(await save(type, existing, values), body, `${type} save payload`);
    assert.deepStrictEqual(renderedFieldNames(type, existing), fields, `${type} form fields`);
    assert.ok(calls.some(c => c[0] === 'toast' && c[1] === '资产修改已保存'), `${type} save toast`);
    assert.strictEqual(ctx.state.assetDirty, false, `${type} save clears dirty`);
  }
  reset('rules', { rules: [{ id: 'dup', projectId: 'p1' }] });
  ctx.state.selectedAsset = '__new__';
  calls.length = 0;
  await ctx.saveAsset({ preventDefault() {}, currentTarget: fakeForm({ id: 'dup', name: 'N', description: '' }) });
  assert.ok(calls.some(c => c[0] === 'toast' && /该标识已存在/.test(c[1])), 'duplicate id stays on the create page');
  assert.ok(!calls.some(c => c[0] === 'api'));

  const skill = { id: 'zip-skill', projectId: 'p1' };
  const savedSkill = { ...skill, fileRefs: [{ path: 'SKILL.md', size: 179 }, { path: 'rules/marker.txt', size: 19 }] };
  reset('skills', { skills: [skill] });
  ctx.state.selectedAsset = skill.id;
  Object.assign(ctx, {
    AbortController, Blob, FormData, setTimeout, clearTimeout, setInterval, clearInterval,
    fetch: async (url, { body }) => {
      assert.strictEqual(url, '/api/skills/zip-skill/files');
      assert.strictEqual(body.get('files').size, 410, 'request contains one ZIP');
      assert.strictEqual(body.get('paths'), 'skill.zip', 'preserve the opaque uploaded filename');
      return { ok: true, json: async () => savedSkill };
    },
  });
  calls.length = 0;
  await ctx.uploadSkillFiles({ files: [{ name: 'skill.zip', size: 410, arrayBuffer: async () => new ArrayBuffer(410) }] });
  assert.strictEqual(ctx.state.data.skills[0], savedSkill);
  assert.match(ctx.state.skillUploadStatus, /已替换为 2 个文件 · 198 B/);
  assert.ok(calls.some(c => c[0] === 'toast' && c[1] === '已替换为 2 个文件 · 198 B'));
  // A ZIP is one browser file, but the success surfaces summarize the saved files.
  const uploadStatus = [];
  const statusNode = { set innerHTML(html) { uploadStatus.push(html); } };
  ctx.$ = selector => selector === '#skillUploadStatus' ? statusNode : null;
  ctx.Blob = Blob;
  ctx.FormData = class { append() {} };
  ctx.AbortController = AbortController;
  ctx.setTimeout = setTimeout;
  ctx.clearTimeout = clearTimeout;
  ctx.setInterval = callback => { callback(); return 1; };
  ctx.clearInterval = () => {};
  // The preceding request used the real clock: keep the dedupe clock monotonic.
  let now = Date.now();
  ctx.Date = class extends Date { static now() { return now += 1000; } };
  const archive = { size: 410, name: 'skill.zip', async arrayBuffer() { return new ArrayBuffer(this.size); } };
  for (const [locale, expected] of [[0, '已替换为 2 个文件 · 198 B'], [1, 'Replaced with 2 files · 198 B'], [2, 'Đã thay thế bằng 2 tệp · 198 B']]) {
    ctx.lfT = (...strings) => strings[locale] ?? strings[0];
    reset('skills', { skills: [{ id: 'demo', projectId: 'p1', fileRefs: [{ path: 'previous.md', size: 42 }] }] });
    ctx.state.selectedAsset = 'demo';
    const saved = { id: 'demo', projectId: 'p1', fileRefs: [{ path: 'SKILL.md', size: 132 }, { path: 'rules/marker.txt', size: 66 }] };
    ctx.fetch = async () => ({ ok: true, json: async () => saved });
    ctx.renderAssets = () => {};
    uploadStatus.length = 0;
    calls.length = 0;
    await ctx.uploadSkillFiles({ files: [archive] });
    assert.ok(uploadStatus.some(html => html.includes('上传中') && html.includes('410 B')), 'progress reports input archive size');
    assert.ok(ctx.state.skillUploadStatus.includes(expected), ctx.state.skillUploadStatus);
    assert.ok(calls.some(([kind, message]) => kind === 'toast' && message === expected), JSON.stringify(calls));
    assert.strictEqual(ctx.state.data.skills[0], saved, 'saved skill replaces the previous record');
    assert.ok(!ctx.state.skillUploadStatus.includes('rules/marker.txt'), 'success summary must not leak user paths');
  }
  console.log('assets detail ok');
})().catch(err => { console.error(err); process.exit(1); });
