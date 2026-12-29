import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';

const source = fs.readFileSync(new URL('../../web/app.js', import.meta.url), 'utf8');
const ctx = vm.createContext({
  URL,
  location: { origin: 'https://loopforge.example' },
  escapeHTML: text => String(text).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])),
  highlightCode: text => text,
});
vm.runInContext(source.slice(source.indexOf('function renderMarkdown('), source.indexOf('function isHTMLArtifact(')), ctx);
vm.runInContext(source.slice(source.indexOf('function safeURL('), source.indexOf('\n', source.indexOf('function safeURL('))), ctx);

test('skill preview resolves sibling and parent links against the viewed file', () => {
  const baseURL = 'https://loopforge.example/api/skills/guide/files/docs/usage.md';
  const html = ctx.renderMarkdown('[details](details.md) [script](../scripts/check.sh)', { baseURL });
  assert.match(html, /href="https:\/\/loopforge.example\/api\/skills\/guide\/files\/docs\/details.md"/);
  assert.match(html, /href="https:\/\/loopforge.example\/api\/skills\/guide\/files\/scripts\/check.sh"/);
});

test('preview base leaves external links, inline code and ordinary rendering intact', () => {
  const html = ctx.renderMarkdown('[site](https://example.com/help) `[code](file.md)`\n\n```text\n[code](file.md)\n```', { baseURL: 'https://loopforge.example/api/skills/guide/files/SKILL.md' });
  assert.match(html, /href="https:\/\/example.com\/help"/);
  assert.match(html, /<code>\[code\]\(file.md\)<\/code>/);
  assert.equal((html.match(/<a /g) || []).length, 1);
  assert.match(ctx.renderMarkdown('[home](/help)'), /href="https:\/\/loopforge.example\/help"/);
  assert.match(ctx.renderMarkdown('[bad](javascript:alert)'), /href="#"/);
});
