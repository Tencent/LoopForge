import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;

// The sync dialog hint splits a sentence around <strong>, so every text node is
// translated on its own. The dictionary renders the leading 「按」 as
// "Pulls issues from "; when the markup had no space after it, the rendered
// English glued the words together ("Pulls issues fromGitHub repositories…").
test('English sync hint keeps a space between the leading phrase and the emphasized repositories', async () => {
  const index = await readFile(path.join(WEB_ROOT, 'index.html'), 'utf8');
  const match = index.match(/<p class="sync-auth-hint" id="syncScopeHint">[\s\S]*?<\/p>/);
  assert.ok(match, 'sync scope hint is present in web/index.html');

  const dom = new JSDOM(`<!doctype html><html data-lang="en"><body>${match[0]}</body></html>`, {
    runScripts: 'outside-only',
    url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  await new Promise((resolve) => dom.window.setTimeout(resolve, 0));

  const hint = dom.window.document.querySelector('#syncScopeHint');
  const text = hint.textContent.replace(/\s+/g, ' ').trim();
  assert.match(text, /Pulls issues from GitHub repositories bound to this project/);
  assert.doesNotMatch(text, /fromGitHub/);
  assert.ok(!HAN.test(text), `left Chinese in ${text}`);
  dom.window.close();
});
