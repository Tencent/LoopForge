import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

// Dark mode paints primary buttons with the light violet accent (#a08aff), so
// their label must use the dark on-accent ink: white text on it is only 2.8:1.
// styles.css sets the dark label, but a later stylesheet with the same
// specificity used to force #fff again. Apply every stylesheet index.html loads,
// in order, and check which label colour wins.
async function consoleStyles() {
  const html = await readFile(path.join(WEB_ROOT, 'index.html'), 'utf8');
  const hrefs = [...html.matchAll(/<link rel="stylesheet" href="\/([^"?]+)[^"]*">/g)].map((m) => m[1]);
  assert.ok(hrefs.includes('styles.css') && hrefs.includes('app/frame.css'), 'index.html loads the console stylesheets');
  return (await Promise.all(hrefs.map((href) => readFile(path.join(WEB_ROOT, href), 'utf8')))).map((css) => `<style>${css}</style>`).join('');
}

const WHITE = /^(#fff(fff)?|white|rgb\(255, ?255, ?255\))$/i;

test('primary buttons use the on-accent label colour in both themes', async () => {
  const styles = await consoleStyles();
  for (const theme of ['dark', 'light']) {
    const dom = new JSDOM(`<!doctype html><html data-theme="${theme}"><head>${styles}</head><body><button class="button primary" id="run">Run</button><button class="button primary danger" id="danger">Delete</button></body></html>`);
    const color = dom.window.getComputedStyle(dom.window.document.getElementById('run')).color.trim();
    if (theme === 'dark') assert.doesNotMatch(color, WHITE, `dark primary button label is forced to white: ${color}`);
    assert.match(color, /var\(--hui-on-accent/, `${theme} primary button label follows --hui-on-accent: ${color}`);
    dom.window.close();
  }
  const harness = await readFile(path.join(WEB_ROOT, 'app/harness-ui.css'), 'utf8');
  const onAccent = [...harness.matchAll(/--hui-on-accent:\s*([^;]+);/g)].map((m) => m[1].trim());
  assert.deepEqual(onAccent, ['#fff', '#141417'], 'light theme keeps white labels, dark theme uses dark ink');
});
