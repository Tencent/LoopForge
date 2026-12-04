import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from '@playwright/test';

// Mirrors the rows renderAgents writes: two same-named roles of one LOOP and a
// role whose name is unique.
const row = (id, owner, name = '开发实现') => `<div class="agent-row" role="button" tabindex="0" data-agent-id="${id}">
  <div class="agent-row-who"><div><b>${name}</b><span class="agent-row-owner">1 个节点 · ${owner}</span><small>根据已确认的方案实现改动</small></div></div>
  <div class="agent-row-model">deepseek-v4.1-flash</div>
  <div class="agent-row-config agent-col-config"><span class="empty">未配置</span></div>
  <div class="agent-row-uses agent-col-uses">1 个节点<em>${owner}</em></div>
  <div class="agent-row-more"><button type="button" class="agent-more-btn">…</button></div>
</div>`;

// 630, 605 and 560 px are the list widths of a 1100, 1024 and 1016 px window
// with the settings sidebar open; the viewport alone never hides a column there.
test('role list keeps the role name column and its owner LOOP at every list width', async (t) => {
  const css = (await Promise.all(['app/harness-ui.css', 'product-v4.css'].map(name => readFile(new URL(`../../web/${name}`, import.meta.url), 'utf8')))).join('\n');
  const browser = await chromium.launch({ headless: true });
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 1280, height: 600 } });
  for (const width of [1200, 630, 605, 597, 560, 420]) {
    await page.setContent(`<!doctype html><html><style>* { box-sizing: border-box; } body { margin: 24px; } ${css}</style>
      <main id="agentsView"><div id="agentList" class="agent-list-table" style="width:${width}px">
        <div class="agent-row agent-row-head" aria-hidden="true"><div>角色</div><div>模型</div><div class="agent-col-config">配置</div><div class="agent-col-uses">引用</div><div></div></div>
        ${row('dev-ui', '后端交付 LOOP / 更新 UI')}${row('dev-api', '后端交付 LOOP / 更新 API')}${row('release', '后端交付 LOOP', '发布验收')}
      </div></main></html>`);
    const result = await page.locator('#agentList').evaluate(list => {
      const visible = el => !!el && getComputedStyle(el).display !== 'none' && el.getBoundingClientRect().width > 0;
      const rows = [...list.querySelectorAll('.agent-row[data-agent-id]')];
      const head = list.querySelector('.agent-row-head');
      return {
        nameWidth: Math.min(...rows.map(r => r.querySelector('.agent-row-who').getBoundingClientRect().width)),
        headAligned: rows.every(r => Math.abs(r.querySelector('.agent-row-who').getBoundingClientRect().width - head.firstElementChild.getBoundingClientRect().width) < 1),
        ownerShown: rows.map(r => visible(r.querySelector('.agent-row-uses em')) || visible(r.querySelector('.agent-row-owner'))),
        ownerTwice: rows.some(r => visible(r.querySelector('.agent-row-uses em')) && visible(r.querySelector('.agent-row-owner'))),
        rowsFit: rows.every(r => r.scrollWidth <= r.clientWidth + 1) && list.scrollWidth <= list.clientWidth + 1,
        whoFits: rows.every(r => { const who = r.querySelector('.agent-row-who > div').getBoundingClientRect(), box = r.getBoundingClientRect(); return who.top >= box.top && who.bottom <= box.bottom; }),
      };
    });
    const label = `list width ${width}px`;
    assert.ok(result.nameWidth >= 150, `${label}: role name column is ${result.nameWidth}px`);
    assert.equal(result.headAligned, true, label);
    assert.deepEqual(result.ownerShown, [true, true, true], label);
    assert.equal(result.ownerTwice, false, label);
    assert.equal(result.rowsFit, true, label);
    assert.equal(result.whoFits, true, `${label}: name, references and description fit the row`);
  }
});
