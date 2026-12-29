import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from '@playwright/test';

test('a long prerequisite leaves the parent picker usable and exposes its full title', async t => {
  const read = file => readFile(new URL('../../web/' + file, import.meta.url), 'utf8');
  const css = await Promise.all(['app/hui-controls.css', 'styles.css', 'platform.css', 'product-v3.css', 'product-v4.css'].map(read));
  const browser = await chromium.launch({ executablePath: process.env.E2E_CHROMIUM || undefined });
  t.after(() => browser.close());
  const page = await browser.newPage({ reducedMotion: 'reduce' });
  await page.setContent(`<!doctype html><html data-lang="en"><meta name="viewport" content="width=device-width"><style>${css.join('\n')}</style>
    <form id="issueForm" class="modal-card issue-modal-card"><div id="issueRelationFields"></div></form>`);
  for (const file of ['i18n-en.js', 'i18n.js', 'app/issues.js', 'app/hui-tooltip.js']) {
    await page.addScriptTag({ content: await read(file) });
  }
  // The title contains UI phrases which must remain user data even in English.
  const title = '编辑需求 创建项目 "' + 'W'.repeat(100) + '"';
  await page.evaluate(title => {
    window.$ = selector => document.querySelector(selector);
    window.escapeHTML = value => value.replaceAll('"', '&quot;');
    window.state = { data: { issues: [
      { id: 'P', projectId: 'demo', number: 1, title: 'Parent' },
      { id: 'A', projectId: 'demo', number: 2, title },
    ] } };
    fillIssueRelations('demo', { id: 'B', parentId: 'P' });
  }, title);
  for (const width of [1100, 390, 320]) {
    await page.setViewportSize({ width, height: 660 });
    await page.evaluate(theme => document.documentElement.dataset.theme = theme, width < 500 ? 'dark' : 'light');
    // Reduced motion still leaves a short transition on the dialog after a resize.
    await page.waitForFunction(() => document.querySelector('#issueForm').offsetWidth <= innerWidth);
    const grid = page.locator('#issueRelationFields .form-grid');
    const picker = grid.locator('select');
    const text = grid.locator('.repo-check span');
    const status = await grid.locator('.repo-check small').boundingBox();
    const box = await grid.boundingBox();
    const parent = await picker.boundingBox();
    t.diagnostic(`viewport ${width}px, parent picker ${parent.width}px of ${box.width}px`);
    assert.ok(box.width <= width, 'relation fields fit in the viewport');
    assert.ok(parent.width >= box.width * 0.45, `parent width ${parent.width} of ${box.width}`);
    assert.ok(status.x + status.width <= box.x + box.width, 'status fits beside the truncated title');
    assert.ok(await text.evaluate(el => el.clientWidth > 0 && el.scrollWidth > el.clientWidth && getComputedStyle(el).textOverflow === 'ellipsis'));
    assert.equal(await picker.inputValue(), 'P');
    await text.hover();
    await page.locator('#huiTooltip').waitFor({ state: 'visible', timeout: 2000 });
    assert.equal(await page.locator('#huiTooltip').textContent(), 'ISS-2 ' + title);
    await page.keyboard.press('Escape');
    await page.mouse.move(0, 0);
  }
});
