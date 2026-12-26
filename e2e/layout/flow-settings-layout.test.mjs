import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from '@playwright/test';

test('flow settings scroll between the header and footer, including in read-only mode', async t => {
  const read = name => readFile(new URL('../../web/' + name, import.meta.url), 'utf8');
  const html = await read('index.html');
  const panel = html.slice(html.indexOf('<div id="flowSettingsPanel"'), html.indexOf('<div class="fd-body" id="flowBody"'));
  const css = (await Promise.all(['styles.css', 'platform.css', 'product-v3.css', 'product-v4.css', 'bots.css', 'app/flow-canvas.css'].map(read))).join('\n');
  const browser = await chromium.launch({ headless: true, executablePath: process.env.E2E_CHROMIUM || undefined });
  t.after(() => browser.close());
  const page = await browser.newPage();
  for (const [width, height, readOnly] of [[1130, 800, false], [990, 720, true], [390, 660, false], [320, 568, true]]) {
    await page.setViewportSize({ width, height });
    await page.emulateMedia({ reducedMotion: 'reduce', colorScheme: readOnly ? 'dark' : 'light' });
    await page.setContent('<!doctype html><style>' + css + '\n#flowSettingsPanel{animation:none}</style>' +
      '<section id="flowView" class="view active flow-designer" style="height:calc(100vh - 64px)">' + panel + '</section>');
    await page.evaluate(disabled => {
      document.documentElement.dataset.theme = disabled ? 'dark' : 'light';
      document.querySelector('#flowView').classList.toggle('fd-readonly', disabled);
      document.querySelector('#flowSettingsPanel').hidden = false;
      document.querySelector('#flowSettingsFields').disabled = disabled;
      if (disabled) document.querySelector('#flowSettingsStatusHint').textContent = '此项目仅可查看';
      document.querySelector('#workflowProjectCredentials').hidden = false;
      document.querySelector('#workflowNotificationEditor').style.height = '300px';
    }, readOnly);
    const box = selector => page.locator(selector).boundingBox();
    const head = await box('.flow-settings-head');
    const foot = await box('.flow-settings-footer');
    const body = await box('#flowSettingsFields');
    const view = await box('#flowView');
    const save = await box('#flowSettingsQuickSave');
    assert.equal(await page.locator('#workflowName').isDisabled(), readOnly);
    assert.ok(head.y >= view.y && foot.y + foot.height <= view.y + view.height);
    assert.ok(save.x + save.width <= foot.x + foot.width && save.y + save.height <= foot.y + foot.height);
    assert.ok(foot.y > head.y + head.height, 'the form needs room to scroll');
    if (readOnly) assert.ok(await page.locator('#flowSettingsStatusHint').isVisible());
    await page.mouse.move(body.x + 8, body.y + 8);
    await page.mouse.wheel(0, 3000);
    await page.waitForFunction(() => document.querySelector('.flow-settings-notifications').getBoundingClientRect().bottom <=
      document.querySelector('#flowSettingsPanel').getBoundingClientRect().bottom + 1, null, { timeout: 2500 });
    assert.deepEqual(await box('.flow-settings-head'), head);
    assert.deepEqual(await box('.flow-settings-footer'), foot);
    const last = await box('.flow-settings-notifications');
    assert.ok(last.y + last.height <= foot.y + 1, 'last setting must be reachable above the footer');
    const scroll = page.locator('.flow-settings-scroll');
    await scroll.press('Home');
    await page.waitForFunction(() => document.querySelector('.flow-settings-scroll').scrollTop === 0);
    assert.deepEqual(await box('#flowSettingsFields'), body);
  }
});
