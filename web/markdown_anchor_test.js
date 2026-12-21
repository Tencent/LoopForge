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

const ctx = {
  location: {origin: 'https://loopforge.example'},
  URL,
  escapeHTML: value => String(value ?? '').replace(/[&<>'"]/g, ch => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&quot;'}[ch])),
  highlightCode: raw => raw,
  document: {getElementById: () => null},
};
vm.createContext(ctx);
for (const name of ['markdownHeadingAnchor', 'safeURL', 'parseInlineMarkdown', 'renderMarkdown', 'markdownAnchorTarget', 'handleMarkdownAnchorClick']) {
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
let prevented = false;
const heading = {id: '模块关系'};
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
};
const event = {target: link, preventDefault() { prevented = true; }};
assert.equal(ctx.handleMarkdownAnchorClick(event), true);
assert.equal(prevented, true);
assert.equal(scrolled.block, 'start');
let missingPrevented = false;
const missing = ctx.handleMarkdownAnchorClick({target: {closest: selector => selector === 'a[data-markdown-anchor]' ? {getAttribute: () => '不存在', closest: () => null} : null}, preventDefault() { missingPrevented = true; }});
assert.equal(missing, false);
assert.equal(missingPrevented, true);

console.log('MARKDOWN_ANCHORS_OK');
