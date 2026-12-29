import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('Markdown links retain query separators and quotes in the destination', async t => {
  const app=await loadApp();t.after(app.close);
  const md='[search](https://example.com/?a=1&b=2)';
  const host=app.document.createElement('div');host.innerHTML=app.evaluate(`renderMarkdown(${JSON.stringify(md)})`);
  assert.equal(host.querySelector('a').href,'https://example.com/?a=1&b=2');
});
