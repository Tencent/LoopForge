import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('syntax highlighting does not classify tokens inside quoted strings', async t => {
  const app=await loadApp();t.after(app.close);
  for(const [language,source] of [['shell','echo "if true 123"'],['json','{"text":"true 123 null"}']]){
    const host=app.document.createElement('div');host.innerHTML=app.evaluate(`highlightCode(${JSON.stringify(source)},${JSON.stringify(language)})`);
    assert.equal(host.textContent,source);
    assert.equal(host.querySelector('.tok-str .tok-kw,.tok-str .tok-num,.tok-str .tok-cmd'),null);
  }
});
