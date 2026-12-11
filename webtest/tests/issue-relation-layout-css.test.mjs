import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { JSDOM } from 'jsdom';
import { WEB_ROOT } from '../lib/load-app.mjs';

// The prerequisite titles do not wrap. With the default 1fr columns their
// width sets the column minimum and squeezes the parent picker; both
// columns of the relation fields must be allowed to shrink.
test('requirement relation columns may shrink below long prerequisite titles', async () => {
  const css = (await Promise.all(['platform.css', 'product-v4.css'].map(file => readFile(path.join(WEB_ROOT, file), 'utf8')))).join('\n');
  const dom = new JSDOM(`<!doctype html><style>${css}</style><form id="issueForm"><div id="issueRelationFields"><div class="form-grid"><div></div><div></div></div></div><div class="form-grid" id="other"></div></form>`);
  const { document, getComputedStyle } = dom.window;
  const columns = selector => getComputedStyle(document.querySelector(selector)).gridTemplateColumns.replace(/\s+/g, '');
  assert.equal(columns('#issueRelationFields .form-grid'), 'minmax(0,1fr)minmax(0,1fr)');
  assert.equal(columns('#other'), '1fr1fr', 'other forms keep their columns');
  dom.window.close();
});
