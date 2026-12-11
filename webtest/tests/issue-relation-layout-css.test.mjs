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
  const dom = new JSDOM(`<!doctype html><style>${css}</style><form id="issueForm"><div id="issueRelationFields"><div class="form-grid"><div></div><div><div class="repo-checks issue-dependency-checks"><label class="repo-check"><input type="checkbox"><span>LOOP-4 很长的标题</span><small>待规划</small></label></div></div></div></div><div class="form-grid" id="other"><div class="repo-checks"><label class="repo-check"><span>仓库</span></label></div></div></form>`);
  const { document, getComputedStyle } = dom.window;
  const columns = selector => getComputedStyle(document.querySelector(selector)).gridTemplateColumns.replace(/\s+/g, '');
  assert.equal(columns('#issueRelationFields .form-grid'), 'minmax(0,1fr)minmax(0,1fr)');
  assert.equal(columns('#other'), '1fr1fr', 'other forms keep their columns');
  // Titles show in full and the list scrolls sideways; every row is as wide
  // as the longest, so the statuses form one column pinned to the right
  // edge. Other check lists still cut their names off.
  const style = selector => getComputedStyle(document.querySelector(selector));
  assert.equal(style('.issue-dependency-checks').gridTemplateColumns.replace(/\s+/g, ''), 'minmax(max-content,1fr)');
  assert.equal(style('.issue-dependency-checks .repo-check span').textOverflow, 'clip');
  assert.equal(style('.issue-dependency-checks .repo-check small').position, 'sticky');
  assert.equal(style('#other .repo-check span').textOverflow, 'ellipsis');
  dom.window.close();
});
