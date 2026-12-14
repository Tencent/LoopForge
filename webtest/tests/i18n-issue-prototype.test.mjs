import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

// The requirement attachment drawer and the HTML prototype composer render
// their controls in Chinese; English mode must swap every visible label,
// placeholder and tooltip. lfT answers in English like a page loaded with
// data-lang="en".
async function englishApp(t) {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate('window.lfT = (zh, en) => en; toast = () => {};');
  return app;
}

test('the HTML prototype composer and its live preview switch are localized', async (t) => {
  const app = await englishApp(t);
  app.evaluate('openHtmlPrototypeComposer(() => {})');
  const $ = (selector) => app.document.querySelector(selector);

  assert.equal($('#reqHtmlProtoTitle').textContent.trim(), 'Add HTML prototype');
  assert.equal($('#reqHtmlProtoTogglePreview').textContent.trim(), 'Live preview');
  assert.equal($('#reqHtmlProtoConfirm').textContent.trim(), 'Add prototype');
  assert.match($('#reqHtmlProtoName').placeholder, /e\.g\. checkout-prototype\.html/);
  assert.match($('#reqHtmlProtoCode').placeholder, /^Paste or write HTML prototype code/);
  assert.match($('.req-html-proto-foot .req-foot-note').textContent, /isolated sandbox/);
  assert.equal($('#reqHtmlProtoFrame').title, 'HTML prototype preview');

  $('#reqHtmlProtoTogglePreview').click();
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal($('#reqHtmlProtoTogglePreview').textContent.trim(), 'Back to code');
  assert.equal($('#reqHtmlProtoFrame').title, 'HTML prototype preview');

  app.evaluate("document.querySelector('[data-close-html-proto]').click()");
});

test('the HTML attachment preview names its controls in English', async (t) => {
  const app = await englishApp(t);
  await app.evaluate(`openReqAssetPreview({id:"att-1",name:"prototype.html",kind:"html",size:64,
    url:"/api/issues/iss-1/attachments/att-1/raw",downloadUrl:"/api/issues/iss-1/attachments/att-1/raw?download=1",
    text:"<!doctype html><html><body>hi</body></html>"})`);
  await new Promise((resolve) => setTimeout(resolve, 20));

  const modal = app.document.querySelector('#reqAssetPreviewModal');
  assert.ok(modal, 'the preview modal opens');
  const labels = [...modal.querySelectorAll('button, a.button')].map((el) => el.textContent.trim());
  assert.ok(labels.includes('View source'), `source toggle is localized, got ${JSON.stringify(labels)}`);
  assert.ok(labels.includes('Copy HTML'), `copy button is localized, got ${JSON.stringify(labels)}`);
  assert.ok(labels.includes('Download'), `download button is localized, got ${JSON.stringify(labels)}`);
  assert.equal(modal.querySelector('[data-close-asset-preview]').getAttribute('aria-label'), 'Close preview');
  app.evaluate("document.querySelector('[data-close-asset-preview]').click()");
});
