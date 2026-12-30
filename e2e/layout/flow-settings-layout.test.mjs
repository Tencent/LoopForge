import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from '@playwright/test';

test('LOOP settings keep the header and save bar visible while scrolling to notifications', async t => {
  const web = new URL('../../web/', import.meta.url);
  const html = await readFile(new URL('index.html', web), 'utf8');
  const browser = await chromium.launch();
  t.after(() => browser.close());
  const page = await browser.newPage();
  await page.setContent('<!doctype html><main id="flowView"></main>');
  for (const css of ['product-v4.css', 'bots.css', 'app/flow-canvas.css']) {
    await page.addStyleTag({ content: await readFile(new URL(css, web), 'utf8') });
  }
  await page.evaluate(html => {
    const panel = new DOMParser().parseFromString(html, 'text/html').querySelector('#flowSettingsPanel');
    panel.hidden = false;
    panel.style.animation = 'none';
    document.querySelector('#flowView').append(panel);
  }, html);

  for (const width of [1280, 820]) {
    await page.setViewportSize({ width, height: 608 });
    const bounds = await page.locator('#flowSettingsPanel').evaluate(panel => {
      const rect = selector => panel.querySelector(selector).getBoundingClientRect();
      const bars = () => [rect('.flow-settings-head').top, rect('.flow-settings-footer').top];
      panel.querySelector('#workflowName').scrollIntoView({ block: 'start' });
      const before = bars();
      panel.querySelector('.flow-settings-notifications').scrollIntoView({ block: 'end' });
      return { before, after: bars(), bottom: rect('.flow-settings-notifications').bottom };
    });
    assert.deepEqual(bounds.after, bounds.before, `settings bars moved at ${width}px`);
    assert.ok(bounds.bottom <= bounds.after[1] + 1, `notifications behind the save bar at ${width}px`);
  }
});
