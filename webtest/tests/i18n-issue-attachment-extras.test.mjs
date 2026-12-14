import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;

// Requirement attachments and inline HTML prototype blocks are rendered by
// issue-attachments.js. Two labels there are user-visible product copy and used
// to stay Chinese in the English UI: the "fill description" action on a
// Markdown attachment, and the header/title of an inline HTML prototype.

async function englishApp(t) {
  const app = await loadApp();
  t.after(() => app.close());
  // The page runs i18n.js in Chinese here; lfT answers in English like a page
  // loaded with data-lang="en".
  app.evaluate('window.lfT = (zh, en) => en;');
  return app;
}

function trayButtons(app) {
  app.evaluate(`
    const tray = document.createElement('ul');
    tray.id = 'probeAttachmentTray';
    document.body.appendChild(tray);
    renderReqAttachmentTray(tray, [
      { kind: 'markdown', name: 'notes.md', size: 12, url: 'blob:notes' },
    ], { onInsertMarkdown: () => {} });
  `);
  const buttons = [...app.document.querySelectorAll('#probeAttachmentTray button')];
  return buttons.map((button) => ({
    text: button.textContent.trim(),
    aria: button.getAttribute('aria-label') || '',
  }));
}

test('English requirement attachments translate the fill-description action', async (t) => {
  const app = await englishApp(t);
  const buttons = trayButtons(app);
  const insert = buttons.find((button) => button.text === 'Fill description');
  assert.ok(insert, `no English insert action in ${JSON.stringify(buttons)}`);
  // The remaining labels are covered by the runtime dictionary (预览 -> Preview)
  // or by #2017; this test guards the action the dictionary never translated.
  for (const button of buttons) {
    assert.ok(!HAN.test(button.aria), `Chinese aria-label: ${button.aria}`);
  }
  // The file name the person uploaded stays exactly as typed.
  assert.equal(app.document.querySelector('#probeAttachmentTray .req-att-name').textContent, 'notes.md');
});

test('English inline HTML prototype keeps its label and frame title in English', async (t) => {
  const app = await englishApp(t);
  app.evaluate(`
    const root = document.createElement('div');
    root.id = 'probeMarkdown';
    root.innerHTML = '<div class="md-code-block" data-lang="html filename=preview.html">'
      + '<pre><code>&lt;button&gt;ok&lt;/button&gt;</code></pre></div>';
    document.body.appendChild(root);
    enhanceMarkdownHtmlBlocks(root);
  `);
  const label = app.document.querySelector('#probeMarkdown .md-code-lang').textContent.trim();
  assert.equal(label, 'HTML prototype · preview.html');
  assert.ok(!HAN.test(label), `Chinese prototype header: ${label}`);
  // A prototype without a file name still gets an English frame title.
  const fallback = app.evaluate(`
    (() => {
      const root = document.createElement('div');
      root.id = 'probeMarkdownFallback';
      root.innerHTML = '<div class="md-code-block" data-lang="html">'
        + '<pre><code>&lt;button&gt;ok&lt;/button&gt;</code></pre></div>';
      document.body.appendChild(root);
      enhanceMarkdownHtmlBlocks(root);
      return root.querySelector('iframe')?.getAttribute('title') || '';
    })()
  `);
  assert.equal(fallback, 'HTML prototype preview 1');
});

test('Chinese UI keeps the original copy', async (t) => {
  const app = await loadApp({ lang: 'zh' });
  t.after(() => app.close());
  const buttons = trayButtons(app);
  assert.ok(buttons.some((button) => button.text === '填入描述'), JSON.stringify(buttons));
  app.evaluate(`
    const root = document.createElement('div');
    root.id = 'probeMarkdownZh';
    root.innerHTML = '<div class="md-code-block" data-lang="html filename=原型.html">'
      + '<pre><code>&lt;button&gt;ok&lt;/button&gt;</code></pre></div>';
    document.body.appendChild(root);
    enhanceMarkdownHtmlBlocks(root);
  `);
  assert.equal(app.document.querySelector('#probeMarkdownZh .md-code-lang').textContent.trim(), 'HTML 原型 · 原型.html');
});
