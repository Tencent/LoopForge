import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

test('expired preview pane falls back to the delivery screenshot', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const html = await app.evaluate(`
    (() => {
      const run = { id: 'run-shot', status: 'succeeded' };
      state.runPreview = { runId: 'run-shot', loading: false, error: '', info: {
        status: 'expired',
        screenshotUrl: '/api/runs/run-shot/preview/screenshot',
        screenshotAt: '2026-12-01T08:25:11Z',
      } };
      return previewPaneHTML(run);
    })()
  `);
  assert.ok(html.includes('data-preview-screenshot-img'), 'renders the snapshot image');
  assert.ok(html.includes('/api/runs/run-shot/preview/screenshot'), 'points the image at the screenshot endpoint');
  assert.ok(html.includes('data-preview-screenshot-open'), 'offers the full-image button');
  assert.ok(html.includes('交付快照'), 'labels the pane as a delivery snapshot');
  assert.ok(html.includes('预览已过期，静态包已按 TTL 回收'), 'explains the expired bundle');
});

test('expired preview without a screenshot keeps the original message', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const html = await app.evaluate(`
    (() => {
      const run = { id: 'run-shot', status: 'succeeded' };
      state.runPreview = { runId: 'run-shot', loading: false, error: '', info: { status: 'expired' } };
      return previewPaneHTML(run);
    })()
  `);
  assert.ok(html.includes('预览已过期'), 'keeps the expired notice');
  assert.ok(!html.includes('data-preview-screenshot-img'), 'does not render a missing screenshot');
});

test('delivery snapshot is translatable in English mode', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const translated = await app.evaluate(`
    (() => {
      const dict = window.LF_I18N_EN || {};
      return {
        snapshot: dict['交付快照'] || '',
        view: dict['查看原图'] || '',
      };
    })()
  `);
  assert.equal(translated.snapshot, 'Delivery snapshot');
  assert.equal(translated.view, 'View full image');
});
