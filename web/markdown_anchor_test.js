const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

const bundle = fs.readFileSync(process.argv[2], 'utf8');
function source(name) {
  const match = new RegExp('^(?:async )?function ' + name + '\\(', 'm').exec(bundle);
  assert(match, name);
  const tail = bundle.slice(match.index);
  const next = /\n(?:async )?function |\n(?:let|const) [A-Za-z]|\n\/\//.exec(tail);
  return next ? tail.slice(0, next.index) : tail;
}

const inserted = [];
function fakeButton() {
  return {
    tagName: 'BUTTON', type: '', className: '', textContent: '', attrs: {}, listeners: {}, parentNode: null,
    setAttribute(key, value) { this.attrs[key] = value; },
    getAttribute(key) { return this.attrs[key] ?? null; },
    addEventListener(type, handler) { this.listeners[type] = handler; },
    remove() {
      const parent = this.parentNode;
      if (parent) parent.removeChild(this);
      this.parentNode = null;
    },
  };
}
const ctx = {
  location: {origin: 'https://loopforge.example'},
  URL,
  escapeHTML: value => String(value ?? '').replace(/[&<>'"]/g, ch => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;'}[ch])),
  highlightCode: raw => raw,
  document: {
    getElementById: () => null,
    createElement(tag) {
      const node = fakeButton();
      node.tagName = String(tag).toUpperCase();
      inserted.push(node);
      return node;
    },
  },
};
vm.createContext(ctx);
vm.runInContext('var markdownAnchorReturn=null;', ctx);
for (const name of ['markdownHeadingAnchor', 'safeURL', 'parseInlineMarkdown', 'renderMarkdown', 'markdownAnchorTarget', 'clearMarkdownAnchorReturn', 'showMarkdownAnchorReturn', 'handleMarkdownAnchorClick']) {
  vm.runInContext(source(name), ctx);
}

assert.equal(ctx.markdownHeadingAnchor('规则、资源和 NFR 承接'), '规则资源和-nfr-承接');
assert.equal(ctx.markdownHeadingAnchor('  Task Summary Cards  '), 'task-summary-cards');

const html = ctx.renderMarkdown('# 标题\n\n## 模块关系\n\n### 规则、资源和 NFR 承接\n\n## 模块关系\n');
assert.match(html, /<h2 id="模块关系">模块关系<\/h2>/);
assert.match(html, /<h3 id="规则资源和-nfr-承接">规则、资源和 NFR 承接<\/h3>/);
assert.match(html, /<h2 id="模块关系-1">模块关系<\/h2>/);

const links = ctx.renderMarkdown('[模块关系](#模块关系)');
assert.match(links, /<a href="#模块关系" data-markdown-anchor="模块关系">模块关系<\/a>/);
assert.doesNotMatch(links, /target="_blank"/);
assert.equal(ctx.safeURL('#模块关系', true), '#模块关系');
const encoded = ctx.renderMarkdown('[模块关系](#%E6%A8%A1%E5%9D%97%E5%85%B3%E7%B3%BB)');
assert.match(encoded, /data-markdown-anchor="模块关系"/);

const external = ctx.renderMarkdown('[docs](https://example.com/docs)');
assert.match(external, /href="https:\/\/example\.com\/docs"/);
assert.match(external, /target="_blank"/);
const unsafe = ctx.renderMarkdown('[bad](javascript:alert(1))');
assert.match(unsafe, /href="#"/);

let scrolled = null;
let returned = null;
let focused = false;
let prevented = false;
const parent = {
  children: [],
  insertBefore(node, before) {
    this.children.push(node);
    node.parentNode = this;
  },
  removeChild(node) {
    const index = this.children.indexOf(node);
    if (index >= 0) this.children.splice(index, 1);
  },
};
const heading = {id: '模块关系', parentNode: parent, nextSibling: null};
heading.scrollIntoView = options => { scrolled = options; };
const root = {querySelectorAll: selector => selector === '[id]' ? [heading] : []};
const link = {
  closest(selector) {
    if (selector === 'a[data-markdown-anchor]') return link;
    if (selector === '.markdown-body') return root;
    return null;
  },
  getAttribute(key) {
    return key === 'data-markdown-anchor' ? '模块关系' : null;
  },
  scrollIntoView(options) { returned = options; },
  focus(options) { focused = options; },
};
const event = {target: link, preventDefault() { prevented = true; }};
assert.equal(ctx.handleMarkdownAnchorClick(event), true);
assert.equal(prevented, true);
assert.equal(scrolled.block, 'start');
const returnButton = inserted.at(-1);
assert(returnButton, 'return control created after jump');
assert.equal(returnButton.className, 'md-anchor-return');
assert.match(returnButton.textContent, /返回链接位置/);
assert.equal(returnButton.parentNode, parent);
assert.equal(parent.children[0], returnButton);
let returnPrevented = false;
let returnStopped = false;
returnButton.listeners.click({preventDefault() { returnPrevented = true; }, stopPropagation() { returnStopped = true; }});
assert.equal(returnPrevented, true);
assert.equal(returnStopped, true);
assert.equal(returned.block, 'center');
assert.equal(focused.preventScroll, true);
assert.equal(parent.children.length, 0, 'return control removed after returning');
let missingPrevented = false;
const missing = ctx.handleMarkdownAnchorClick({target: {closest: selector => selector === 'a[data-markdown-anchor]' ? {getAttribute: () => '不存在', closest: () => null} : null}, preventDefault() { missingPrevented = true; }});
assert.equal(missing, false);
assert.equal(missingPrevented, true);

console.log('MARKDOWN_ANCHORS_OK');
