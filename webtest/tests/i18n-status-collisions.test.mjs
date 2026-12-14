import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

// i18n-en.js is one flat dictionary assembled by several Object.assign blocks.
// A later block may re-use a short source word for a sentence fragment and
// silently overwrite the label translation used by a button or status pill.
async function englishWindow() {
  const dom = new JSDOM('<!doctype html><html data-lang="en"><body></body></html>', {
    runScripts: 'outside-only', url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  return dom.window;
}

test('status and clarification action labels keep their own translations', async () => {
  const window = await englishWindow();
  try {
    // The overview card's "继续" button must not inherit the sentence-fragment
    // mapping ("for") that used to overwrite the dictionary entry.
    assert.equal(window.lfTranslate('继续'), 'Continue');
    // Run/issue status pills use the same capitalisation as the other statuses
    // (Running, Failed, Cancelled, Done), not a raw lowercase value.
    assert.equal(window.lfTranslate('已完成'), 'Done');
  } finally {
    window.close();
  }
});
