import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('Markdown table escaped pipes remain inside their cells', async t => {
  const app=await loadApp();t.after(app.close);
  const md='| Name | Value |\n| --- | --- |\n| a\\|b | kept |';
  const host=app.document.createElement('div');host.innerHTML=app.evaluate(`renderMarkdown(${JSON.stringify(md)})`);
  assert.deepEqual([...host.querySelectorAll('tbody td')].map(x=>x.textContent),['a|b','kept']);
});
