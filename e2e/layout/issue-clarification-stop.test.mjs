import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';

const webFile = name => fileURLToPath(new URL(`../../web/${name}`, import.meta.url));

test('Stop stays under the pointer while the clarification transcript grows', async t => {
  const browser = await chromium.launch({executablePath: process.env.E2E_CHROMIUM || undefined, args: ['--no-sandbox']});
  t.after(() => browser.close());
  const page = await browser.newPage({ reducedMotion: 'reduce' });
  await page.route('http://loopforge.test/**', route => route.fulfill({ contentType: 'text/html', body: '<!doctype html><body></body>' }));
  await page.goto('http://loopforge.test/');
  await page.evaluate(html => {
    const drawer = new DOMParser().parseFromString(html, 'text/html').querySelector('#issueDetailDrawer');
    drawer.classList.add('open');
    drawer.setAttribute('aria-hidden', 'false');
    document.body.append(drawer);
  }, await readFile(webFile('index.html'), 'utf8'));
  for (const css of ['styles.css', 'platform.css', 'product-v4.css']) {
    await page.addStyleTag({ path: webFile(css) });
  }
  for (const js of ['i18n-en.js', 'i18n.js', 'app/issue-model.js', 'app.js', 'app/composer.js', 'app/sync-schedule.js', 'app/issue-drawer.js']) {
    await page.addScriptTag({ path: webFile(js) });
  }

  for (const viewport of [{width: 1440, height: 900}, {width: 1280, height: 720}, {width: 390, height: 640}]) {
    await page.setViewportSize(viewport);
    await page.evaluate(() => {
      const issue = {id: 'test', clarification: {status: 'analyzing'}};
      state.data = {issues: [issue]};
      state.issueDetailData = {issue};
      issueClarifyJobs.set(issue.id, {thinking: []});
      $('#issueDetailBody').innerHTML = clarifyPane(issue);
      $('[data-stop-clarify]').onclick = () => stopIssueClarification(issue.id);
    });
    const stop = page.locator('[data-stop-clarify]');
    await page.locator('.drawer-panel').evaluate(panel => Promise.all(panel.getAnimations().map(animation => animation.finished)));
    const rect = await stop.boundingBox();
    const point = {x: rect.x + rect.width / 2, y: rect.y + rect.height / 2};
    await page.mouse.move(point.x, point.y);
    const scroll = await page.evaluate(() => {
      for (let i = 1; i <= 100; i++) {
        issueClarifyThinking({kind: 'thinking', blockId: 1, text: 'A long line of reasoning.\n'.repeat(i)}, 'test');
      }
      const transcript = $('#issueClarifyThinking').parentElement;
      const bottom = transcript.scrollHeight - transcript.clientHeight;
      const following = Math.abs(transcript.scrollTop - bottom) <= 1;
      transcript.scrollTop = 0;
      issueClarifyThinking({kind: 'tool', tool: 'Read'}, 'test');
      return {bottom, following, readingPosition: transcript.scrollTop};
    });
    assert.ok(scroll.bottom > 0);
    assert.ok(scroll.following);
    assert.equal(scroll.readingPosition, 0);
    assert.equal(await page.locator('#issueClarifyThinking .think-idea').count(), 1);
    const after = await stop.boundingBox();
    // The button's hover style lifts it by one pixel.
    assert.ok(Math.abs(after.x - rect.x) <= 1 && Math.abs(after.y - rect.y) <= 1, JSON.stringify({viewport, rect, after}));
    assert.equal(await page.evaluate(({x, y}) => !!document.elementFromPoint(x, y)?.closest('[data-stop-clarify]'), point), true, JSON.stringify({viewport, point}));
    const cancelled = page.waitForRequest(req => req.method() === 'POST' && req.url().endsWith('/api/issues/test/chat-clarify/cancel'));
    await page.mouse.click(point.x, point.y);
    await cancelled;
  }
});
