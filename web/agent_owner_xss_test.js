const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const source = fs.readFileSync(process.argv[2], 'utf8');
const maliciousName = '<img src=x onerror=alert(1)> "quoted"';
const workflow = {id: 'wf-untrusted', projectId: 'p1', name: maliciousName, nodes: [{type: 'agent', agentId: 'role-1'}]};
const role = {id: 'role-1', name: 'Developer', projectId: 'p1', shared: false};
const other = {id: 'role-2', name: 'developer', projectId: 'p1', shared: false};
const menu = {
  hidden: true, innerHTML: '', dataset: {}, style: {},
  offsetHeight: 100, offsetWidth: 180,
  querySelectorAll: () => [], querySelector: () => null, contains: () => false,
};
const button = {
  setAttribute() {},
  closest: () => ({classList: {add() {}}}),
  getBoundingClientRect: () => ({top: 20, bottom: 40, right: 300}),
};
const escapeHTML = v => String(v ?? '').replace(/[&<>"']/g,
  c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c]));
const context = vm.createContext({
  state: {
    currentUser: {id: 1}, projectFilter: 'p1', agentUsage: new Map([['role-1', 1]]),
    data: {agents: [role, other], workflows: [workflow], projects: []},
  },
  window: {lfLang: () => 'vi', lfT: (_zh, _en, vi) => vi || _en, innerHeight: 800, innerWidth: 1000, addEventListener() {}},
  document: {addEventListener() {}},
  lfT: (_zh, _en, vi) => vi || _en,
  $: selector => selector === '#agentRowMenu' ? menu : null,
  $$: () => [],
  catalogOwned: projectId => projectId === 'p1',
  agentReferenceWorkflows: () => new Map([['role-1', [workflow]]]),
  normalizeRoleName: name => String(name || '').trim().toLowerCase(),
  agentsNeedingOwnerLabel: roles => new Set(roles.filter(a => roles.some(b => b.id !== a.id && b.name.toLowerCase() === a.name.toLowerCase())).map(a => a.name.toLowerCase())),
  escapeHTML,
});
vm.runInContext(source, context, {filename: process.argv[2]});

const reason = context.agentDeleteBlockReason(role);
assert.ok(reason.includes(maliciousName), 'blocked deletion names the referencing user-authored LOOP');
assert.ok(reason.includes('Vai trò'), 'the deletion warning is localized to Vietnamese');
context.openAgentRowMenu(button, role);
assert.equal(menu.hidden, false, 'owned role menu opens');
assert.ok(menu.innerHTML.includes('disabled title='), menu.innerHTML);
assert.ok(!menu.innerHTML.includes(maliciousName), 'raw workflow markup must not reach the HTML parser');
assert.ok(!menu.innerHTML.includes('<img '), 'untrusted workflow name may not create an HTML element');
const escapedName = escapeHTML(maliciousName);
const title = menu.innerHTML.match(/disabled title="([^"]*)"/);
const detail = menu.innerHTML.match(/<small>([^<]*)<\/small>/);
assert.ok(title && title[1].includes(escapedName), 'button title escapes the workflow name, including quotes');
assert.ok(detail && detail[1].includes(escapedName), 'explanatory HTML text escapes the workflow name');
const tag = context.agentOwnerTag(other, new Set(['developer']), new Map([['role-1', [workflow]]]));
assert.ok(tag.includes('Chưa được LOOP tham chiếu'), 'unused duplicate-role badge is Vietnamese');
// A LOOP title is user data even when it equals a built-in translation key.
// Exercise the actual render and i18n traversal functions for both text and
// title; otherwise an innocent title "规则" silently becomes "Quy tắc".
const list = {innerHTML: '', querySelectorAll: () => [], querySelector: () => null};
const stats = {innerHTML: ''};
context.$ = selector => ({
  '#agentRowMenu': menu, '#agentList': list, '#agentCatalogStats': stats,
}[selector] || null);
context.renderCatalogScopes = () => {};
context.scopedAgents = () => [role];
context.syncTabIndicator = () => {};
context.state.data.workflows = [{
  id: 'wf-i18n-collision', projectId: 'p1', name: '规则',
  nodes: [{type: 'agent', agentId: role.id}],
}];
context.agentReferenceWorkflows = () => new Map([['role-1', context.state.data.workflows]]);
context.renderAgents();
const em = list.innerHTML.match(/<em\b([^>]*)>([^<]*)<\/em>/);
assert.ok(em, 'role usage renders the owning LOOP in the catalogue');
const attrs = {title: em[1].match(/\btitle="([^"]*)"/)?.[1] || ''};
const hasSkip = /\bdata-i18n-skip\b/.test(em[1]);
const el = {
  tagName: 'EM',
  closest: selector => hasSkip && selector.includes('data-i18n-skip') ? el : null,
  getAttribute: name => attrs[name] ?? null,
  setAttribute: (name, value) => {attrs[name] = value;},
};
const node = {parentElement: el, nodeValue: em[2]};
const i18nSource = fs.readFileSync(path.resolve(path.dirname(process.argv[2]), '..', 'i18n.js'), 'utf8');
const from = i18nSource.indexOf('  function skipped(el) {');
const to = i18nSource.indexOf('  function walk(node) {', from);
assert.ok(from >= 0 && to > from, 'real i18n DOM translation functions found');
const i18n = vm.createContext({
  SKIP: new Set(), SKIP_SEL: '[data-i18n-skip]', DATA_SEL: '[data-i18n-data]',
  ATTRS: ['title'], HAN: /[\u3400-\u9fff]/, isVi: true,
  window: {LF_I18N_INLINE_VI: {}},
  translate: text => text === '规则' ? 'Quy tắc' : text,
  translateExact: text => text,
  skipAttr: () => false, dataAttr: () => false,
});
vm.runInContext(i18nSource.slice(from, to), i18n);
i18n.translateText(node);
i18n.translateAttrs(el);
assert.deepEqual({text: node.nodeValue, title: attrs.title},
  {text: '规则', title: '规则'},
  'data-i18n-skip protects user-authored LOOP name and tooltip from dictionary translation');
console.log('role ownership menu XSS + locale regression ok');
