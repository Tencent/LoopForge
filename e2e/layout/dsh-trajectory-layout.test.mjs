import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import { chromium } from '@playwright/test';

test('LoopForge keeps chat and its own trajectory visible across DSH slot layouts', async t => {
  const source = await readFile(new URL('../../integrations/dsh-plugin/src/client/compat/HostCompat.tsx', import.meta.url), 'utf8');
  const css = source.match(/const TRAJECTORY = `([^`]+)`/);
  assert.ok(css, 'expected the host trajectory rules');
  const browser = await chromium.launch({ headless: true });
  t.after(() => browser.close());
  const page = await browser.newPage();

  for (const wrapped of [false, true]) {
    // DSH 0.3 puts a display: contents slot item around each plugin view.
    const view = (plugin, body) => wrapped
      ? `<div data-slot-item data-plugin="${plugin}" style="display: contents">${body}</div>`
      : body;
    await page.setContent(`
      <style>${css[1]}</style>
      <div class="host_viewArea">
        <div data-slot="conversation.view" style="display: contents">
          ${view('@deepseek-ai/dsh-client-ui-chat', '<div><div data-slot="conversation.chat.flow">Chat</div></div>')}
          ${view('@deepseek-ai/dsh-client-ui-trajectory', '<div data-conversation-composer-overlay>Native</div>')}
          ${view('@tencent/loopforge-dsh', '<div class="lf"><div class="lfl-root">Calls</div></div>')}
        </div>
      </div>`);
    for (const [label, visible] of [['Chat', true], ['Native', false], ['Calls', true]]) {
      assert.equal(await page.getByText(label, { exact: true }).isVisible(), visible, `${label} (wrapped=${wrapped})`);
    }
  }
});
