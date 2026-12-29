import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('Markdown fences keep shorter fences and tilde examples literal', async t => {
  const app=await loadApp();t.after(app.close);
  for(const [md,expected] of [['````md\n```js\nconst a=1;\n```\n````','```js\nconst a=1;\n```'],['~~~md\n[example](./file.md)\n~~~','[example](./file.md)']]){
    const host=app.document.createElement('div');host.innerHTML=app.evaluate(`renderMarkdown(${JSON.stringify(md)})`);
    assert.equal(host.querySelector('pre code')?.textContent,expected);
    assert.equal(host.querySelector('a'),null);
  }
});
