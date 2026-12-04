import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';
import { JSDOM } from 'jsdom';

const webRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../web');
const userText = 'SOP 运行'; // A real English dictionary key: "SOP run".
const providerText = 'provider 需求<script>literal</script>';

async function localeWindow(lang) {
  const dom = new JSDOM(`<!doctype html><html data-lang="${lang}"><body></body></html>`, {
    runScripts: 'outside-only',
    url: 'http://127.0.0.1/',
  });
  // The upstream English snapshot has no VI dictionary. The Vietnamese fork
  // loads its own catalog here; the behavior expectations remain identical.
  for (const file of ['i18n-en.js', 'i18n-vi.js', 'i18n.js']) {
    let script;
    try {
      script = await readFile(path.join(webRoot, file), 'utf8');
    } catch (error) {
      if (file === 'i18n-vi.js' && error.code === 'ENOENT') continue;
      dom.window.close();
      throw error;
    }
    new vm.Script(script, { filename: file }).runInContext(dom.getInternalVMContext());
  }
  return dom.window;
}

function makeData(document, parentClass, childTag, value) {
  const parent = document.createElement('div');
  parent.className = parentClass;
  const child = document.createElement(childTag);
  child.textContent = value;
  parent.append(child);
  document.body.append(parent);
  return child;
}

for (const lang of ['en', 'vi']) {
  test(`${lang}: opaque issue/comment/provider text survives DOM translation while platform copy localizes`, async (t) => {
    const window = await localeWindow(lang);
    t.after(() => window.close());
    const { document } = window;

    const title = makeData(document, 'issue-title-cell', 'b', userText);
    const comment = makeData(document, 'comment-row', 'p', userText);
    const providerLiteral = makeData(document, 'detail-desc', 'p', providerText);
    const providerExact = makeData(document, 'detail-desc', 'p', userText);
    const nameAttribute = document.createElement('span');
    nameAttribute.setAttribute('data-i18n-data', '');
    nameAttribute.setAttribute('title', userText);
    document.body.append(nameAttribute);
    const platformCaption = document.createElement('button');
    platformCaption.textContent = window.lfT('保存', 'Save', 'Lưu');
    document.body.append(platformCaption);

    // Exercise the real mutation observer after dynamic UI rendering.
    await new Promise((resolve) => window.setTimeout(resolve, 0));

    await t.test('user issue title is byte-exact even when it is a dictionary key', () => {
      assert.equal(title.textContent, userText);
    });
    await t.test('user comment is byte-exact even when it is a dictionary key', () => {
      assert.equal(comment.textContent, userText);
    });
    await t.test('raw provider error is not rewritten or interpreted as markup', () => {
      assert.equal(providerLiteral.textContent, providerText);
      assert.equal(providerExact.textContent, userText);
      assert.equal(providerLiteral.querySelector('script'), null);
    });
    await t.test('user-authored attribute is not translated on exact dictionary match', () => {
      assert.equal(nameAttribute.getAttribute('title'), userText);
    });
    await t.test('the platform-owned save caption still uses the selected language', () => {
      assert.equal(platformCaption.textContent, lang === 'vi' ? 'Lưu' : 'Save');
    });
  });
}
