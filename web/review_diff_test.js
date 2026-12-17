'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const file = process.argv[2] || 'app/review-diff.js';
const ctx = {
  TextEncoder, TextDecoder, Uint8Array,
  lfT: zh => zh,
  escapeHTML: s => String(s ?? '').replace(/[&<>"']/g, c => ({'&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'}[c])),
};
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(file, 'utf8'), ctx, {filename: path.resolve(file)});

const diff = [
  'diff --git a/README.md b/README.md',
  'index 328b967..3c3eafe 100644',
  '--- a/README.md',
  '+++ b/README.md',
  '@@ -122,3 +122,4 @@ yd-demo/',
  ' ### Hosts',
  '+Example only.',
  '-10.0.0.1 db #mysql',
  '+192.0.2.10 db.example.com # MySQL',
  '--- not a header',
  '+--- still content',
  '',
  'diff --git a/new.go b/new.go',
  'new file mode 100644',
  'index 0000000..e69de29',
  '--- /dev/null',
  '+++ b/new.go',
  '@@ -0,0 +1,2 @@',
  '+package main',
  '+<script>alert(1)</script>',
  '\\ No newline at end of file',
  'diff --git a/old.txt b/old.txt',
  'deleted file mode 100644',
  '--- a/old.txt',
  '+++ /dev/null',
  '@@ -1 +0,0 @@',
  '-gone',
  'diff --git "a/docs/\\346\\226\\207\\346\\241\\243.md" "b/docs/\\346\\226\\207\\346\\241\\243.md"',
  'index 1..2 100644',
  'Binary files "a/docs/\\346\\226\\207\\346\\241\\243.md" and "b/docs/\\346\\226\\207\\346\\241\\243.md" differ',
  // git appends a tab to --- and +++ when the path has spaces.
  'diff --git a/dir b/x y.txt b/dir b/x y.txt',
  'index 3..4 100644',
  '--- a/dir b/x y.txt\t',
  '+++ b/dir b/x y.txt\t',
  '@@ -1,2 +1,2 @@',
  ' one',
  '-two',
  '+TWO',
  'diff --git a/run.sh b/run.sh',
  'old mode 100644',
  'new mode 100755',
  'diff --git a/empty.txt b/empty.txt',
  'new file mode 100644',
  'index 0000000..e69de29',
  '',
].join('\n');

const files = ctx.parseReviewDiff(diff);
assert.equal(files.length, 7);

const [readme, created, removed, binary, spaced, mode, empty] = files;
assert.equal(readme.path, 'README.md');
assert.equal(readme.status, 'M');
assert.equal(readme.additions, 3);
assert.equal(readme.deletions, 2);
assert.equal(readme.hunks.length, 1);
const lines = readme.hunks[0].lines;
assert.equal(readme.hunks[0].section, 'yd-demo/');
assert.deepEqual(JSON.parse(JSON.stringify(lines.map(l => [l.kind, l.oldNo, l.newNo]))), [
  ['context', 122, 122], ['add', '', 123], ['del', 123, ''], ['add', '', 124], ['del', 124, ''], ['add', '', 125],
]);
// "--- " and "+--- " inside a hunk are content, not file headers.
assert.equal(lines[4].text, '-- not a header');
assert.equal(lines[5].text, '--- still content');

assert.equal(created.path, 'new.go');
assert.equal(created.status, 'A');
assert.equal(created.additions, 2);
assert.equal(created.hunks[0].lines.at(-1).kind, 'meta');

assert.equal(removed.path, 'old.txt');
assert.equal(removed.status, 'D');
assert.equal(removed.deletions, 1);

assert.equal(binary.path, 'docs/文档.md');
assert.equal(binary.binary, true);

// The --- and +++ lines decide the path; "dir b/" must not split it.
assert.equal(spaced.path, 'dir b/x y.txt');
assert.equal(spaced.additions, 1);
assert.equal(spaced.deletions, 1);

assert.equal(mode.path, 'run.sh');
assert.equal(mode.oldMode, '100644');
assert.equal(mode.newMode, '100755');
assert.equal(mode.hunks.length, 0);

assert.equal(empty.path, 'empty.txt');
assert.equal(empty.status, 'A');
assert.equal(empty.hunks.length, 0);

assert.equal(ctx.parseReviewDiff(''), null);
assert.equal(ctx.parseReviewDiff('not a diff at all'), null);
assert.equal(ctx.reviewDiffHTML('not a diff at all'), '');

const html = ctx.reviewDiffHTML(diff);
assert.match(html, /^<div class="review-diff" data-i18n-skip>/);
assert.match(html, /<span>7 个文件<\/span><span class="review-diff-counts"><i class="is-add">\+6<\/i><i class="is-del">−4<\/i>/);
assert.match(html, /review-diff-status is-A">新增/);
assert.match(html, /review-diff-status is-D">删除/);
assert.equal((html.match(/review-diff-status/g) || []).length, 3, 'modified files carry no status label');
assert.match(html, /第 122 行起/);
assert.match(html, /二进制文件/);
assert.match(html, /docs\/文档\.md/);
assert.match(html, /文件权限 100644 → 100755/);
assert.match(html, /新增的空文件/);
assert.match(html, /data-icon="chevron-right"/);
assert.match(html, /&lt;script&gt;alert\(1\)&lt;\/script&gt;/);
assert.doesNotMatch(html, /<script>/);
// Files without text hunks show no +0 −0.
const cardFor = name => html.split('<details').find(part => part.includes(`>${name}</code>`));
assert.doesNotMatch(cardFor('run.sh'), /review-diff-counts/);
assert.doesNotMatch(cardFor('empty.txt'), /review-diff-counts/);
assert.match(cardFor('README.md'), /review-diff-counts/);
assert.equal((html.match(/<details class="review-diff-file" open>/g) || []).length, 7);

const added = (name, count) => [
  `diff --git a/${name} b/${name}`, 'new file mode 100644', '--- /dev/null', `+++ b/${name}`, `@@ -0,0 +1,${count} @@`,
  ...Array.from({length: count}, (_, i) => `+line ${i}`),
].join('\n');
const openCount = text => (text.match(/<details class="review-diff-file" open>/g) || []).length;
const closedCount = text => (text.match(/<details class="review-diff-file">/g) || []).length;

// Small diffs open every file, however many there are.
const many = Array.from({length: 12}, (_, i) => added(`f${i}.txt`, 2)).join('\n');
assert.equal(openCount(ctx.reviewDiffHTML(many)), 12);

// A single file is always open, even past the per-file limit.
assert.equal(openCount(ctx.reviewDiffHTML(added('big.txt', 2000))), 1);

// Large diffs open only the first files that fit the limits.
const large = Array.from({length: 12}, (_, i) => added(`g${i}.txt`, 140)).join('\n');
const largeHTML = ctx.reviewDiffHTML(large);
assert.equal(openCount(largeHTML), 10);
assert.equal(closedCount(largeHTML), 2);

// A truncated diff marks the totals and the last file as incomplete.
const cut = diff.slice(0, diff.indexOf('-two'));
const cutHTML = ctx.reviewDiffHTML(cut, {truncated: true});
assert.match(cutHTML, /已显示 5 个文件（不完整）/);
assert.equal((cutHTML.match(/后面的内容超出预览上限/g) || []).length, 1);
assert.match(cutHTML.split('<details').at(-1), /dir b\/x y\.txt[\s\S]*后面的内容超出预览上限/);
assert.doesNotMatch(ctx.reviewDiffHTML(diff), /不完整|超出预览上限/);

// Word highlighting inside paired removed/added lines.
const one = body => ctx.reviewDiffHTML(['diff --git a/w.txt b/w.txt', '--- a/w.txt', '+++ b/w.txt', ...body, ''].join('\n'));
const codeOf = (html, kind) => [...html.matchAll(new RegExp(`review-diff-line is-${kind}"><span[^>]*>[^<]*</span><span[^>]*>[^<]*</span><span[^>]*>[^<]*</span><code>(.*?)</code></div>`, 'g'))].map(m => m[1]);

let words = one(['@@ -1,2 +1,2 @@', '-\treturn s', '+\treturn s + "!"', ' }']);
assert.deepEqual(codeOf(words, 'del'), ['\treturn s']);
// Neighbouring changed tokens form one highlight.
assert.deepEqual(codeOf(words, 'add'), ['\treturn s<ins class="review-diff-word"> + &quot;!&quot;</ins>']);

// CJK compares by character; tokens stay escaped.
words = one(['@@ -1,2 +1,2 @@', '-需求列表 <b>', '-x', '+需求清单 <i>', '+x']);
assert.deepEqual(codeOf(words, 'del'), ['需求<del class="review-diff-word">列表</del> &lt;<del class="review-diff-word">b</del>&gt;', 'x']);
assert.deepEqual(codeOf(words, 'add'), ['需求<ins class="review-diff-word">清单</ins> &lt;<ins class="review-diff-word">i</ins>&gt;', 'x']);
assert.doesNotMatch(words, /<b>|<i>/);

// Extra lines in a CRLF replacement must not turn unmatched CRs into code.
words = one(['@@ -1 +1,2 @@', '-return value + 1;\r', '+prepare();\r', '+return value + 2;\r']);
assert.doesNotMatch(words, /is-cr|CRLF|\r/);
assert.match(words, /review-diff-word/);
assert.doesNotMatch(one(['@@ -1,2 +1 @@', '-prepare();\r', '-return value + 1;\r', '+return value + 2;\r']), /is-cr|CRLF|\r/);

// A change in line endings is reported once in the file header, outside code.
words = one(['@@ -1,2 +1,2 @@', '-line1\r', '+line1', ' line2\r']);
assert.match(words, /<summary>.*>CRLF → LF<\/span>.*<\/summary>/);
assert.deepEqual(codeOf(words, 'del'), ['line1']);
assert.deepEqual(codeOf(words, 'add'), ['line1']);
assert.deepEqual(codeOf(words, 'context'), ['line2']);

words = one(['@@ -1,2 +1,2 @@', '-first', '-second', '+first\r', '+second\r']);
assert.equal(words.match(/LF → CRLF/g).length, 1);
assert.doesNotMatch(words, /is-cr|review-diff-word/);
assert.match(one(['@@ -1 +1,2 @@', '-a\r', '+b', '+c']), /CRLF → LF/);
assert.match(one(['@@ -1 +1 @@', '-a', '+a\r', '@@ -8 +8 @@', '-b\r', '+b']), /LF ↔ CRLF/);
assert.doesNotMatch(one(['@@ -1 +1,2 @@', '-a\r', '+b', '+c\r']), /CRLF/);
assert.doesNotMatch(one(['@@ -1,2 +1,2 @@', '-a\r', ' same', '+b']), /CRLF/);
assert.doesNotMatch(ctx.reviewDiffHTML('diff --git a/x b/x\n@@ -1 +1 @@\n-a\r\n+b', {truncated: true}), /CRLF/);

// CRLF files: the hunk section copied from the file ends with \r.
const crlf = ctx.parseReviewDiff('diff --git a/w.cs b/w.cs\n--- a/w.cs\n+++ b/w.cs\n@@ -3,2 +3,2 @@ class Program\r\n-  int a = 1;\r\n+  int a = 2;\r\n   }\r\n')[0];
assert.equal(crlf.hunks.length, 1);
assert.equal(crlf.hunks[0].section, 'class Program');
assert.equal(crlf.hunks[0].header, '@@ -3,2 +3,2 @@ class Program');
assert.equal(crlf.additions, 1);
assert.equal(crlf.deletions, 1);

// An empty line still contributes to the summary.
words = one(['@@ -1,2 +1,2 @@', '-\r', '+', ' x']);
assert.match(words, /CRLF → LF/);
assert.deepEqual(codeOf(words, 'del'), [' ']);

// An unterminated line is not LF. Keep pairing and the Git notice.
words = one(['@@ -1 +1 @@', '-done', '\\ No newline at end of file', '+done.\r']);
assert.match(words, /No newline at end of file/);
assert.doesNotMatch(words, /CRLF|is-cr/);
assert.match(codeOf(words, 'add')[0], /^done<ins class="review-diff-word">\.<\/ins>$/);

// Rewrites and oversized runs keep whole-line colors.
assert.doesNotMatch(one(['@@ -1 +1 @@', '-alpha beta', '+gamma delta']), /review-diff-word/);
const wide = n => Array.from({length: n}, (_, i) => `value ${i} item`);
assert.doesNotMatch(one([`@@ -1,600 +1,600 @@`, ...wide(600).map(l => `-${l}`), ...wide(600).map(l => `+${l}x`)]), /review-diff-word/);
// A removed run without added lines is left alone.
assert.doesNotMatch(one(['@@ -1,2 +1 @@', '-gone', ' kept']), /review-diff-word/);

console.log('review diff checks passed');
