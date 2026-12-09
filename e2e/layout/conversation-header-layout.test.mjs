import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from '@playwright/test';

async function loadChatbotCSS() {
  const read = name => readFile(new URL(`../../chatbot/src/${name}`, import.meta.url), 'utf8');
  const [referenceInput, styles, navigation, machine, sandbox, changes, artifactLayout] = await Promise.all([
    read('reference-input.css'),
    read('styles.css'),
    read('navigation.css'),
    read('execution-machine-picker.css'),
    read('sandbox-picker.css'),
    read('changes-panel.css'),
    read('artifact-layout.css'),
  ]);
  return [
    styles.replace('@import "./reference-input.css";', referenceInput),
    navigation,
    machine,
    sandbox,
    changes,
    artifactLayout,
  ].join('\n');
}

function headerHTML({
  title = 'GH CLI 冒烟复测与验证流水线排查',
  engine = 'Codex',
  visibilityLabel = '项目可见',
  visibilityNote = '有项目访问权的用户可查看会话与已发送的附件。其他登录用户持链接可只读查看。',
  project = 'GH CLI 冒烟复测 · US Test',
} = {}) {
  return `<div class="chat-shell">
    <header class="brand">
      <button class="brand-home" type="button"><strong>LoopForge</strong></button>
    </header>
    <header class="conversation-header">
      <div class="conversation-title">
        <span class="conversation-status" role="img" aria-label="空闲"><svg width="14" height="14"></svg></span>
        <button type="button" title="${title}" aria-label="${title}">${title}</button>
        <button type="button" class="icon-button" aria-label="重命名会话"><svg width="13" height="13"></svg></button>
        <span class="conversation-engine">${engine}</span>
        <span class="conversation-visibility" role="note" title="${visibilityNote}">
          <svg width="12" height="12" aria-hidden="true"></svg>
          ${visibilityLabel}
          <span class="sr-only">${visibilityNote}</span>
        </span>
      </div>
      <div class="header-actions">
        <div class="machine-context"><button class="machine-picker" type="button"><span>LoopForge 云端</span></button></div>
        <div class="menu-anchor conversation-project-anchor">
          <button type="button" class="conversation-project"><span>${project}</span></button>
        </div>
        <button class="context-pill knowledge-picker" type="button"><span>知识库</span></button>
        <button type="button" class="panel-toggle" aria-label="查看会话产物"><svg width="16" height="16"></svg></button>
      </div>
    </header>
  </div>`;
}

test('conversation header hides sr-only visibility copy and keeps the session title visible', async (t) => {
  const css = await loadChatbotCSS();
  const browser = await chromium.launch({ headless: true });
  t.after(() => browser.close());
  const page = await browser.newPage();

  for (const scenario of [
    { width: 1440, minTitleWidth: 200, visibilityExpected: true, visibilityLabel: '项目可见', visibilityNote: '有项目访问权的用户可查看会话与已发送的附件。其他登录用户持链接可只读查看。' },
    { width: 1280, minTitleWidth: 160, visibilityExpected: true, visibilityLabel: '项目可见', visibilityNote: '有项目访问权的用户可查看会话与已发送的附件。其他登录用户持链接可只读查看。' },
    { width: 1024, minTitleWidth: 120, visibilityExpected: false, visibilityLabel: 'Visible to the project', engine: 'Claude Code', visibilityNote: 'Anyone with access to the project can view the conversation and the files that were sent.' },
    { width: 920, minTitleWidth: 70, visibilityExpected: false, visibilityLabel: 'Visible to the project', engine: 'Claude Code', visibilityNote: 'Anyone with access to the project can view the conversation and the files that were sent.' },
  ]) {
    await page.setViewportSize({ width: scenario.width, height: 720 });
    await page.setContent(`<!doctype html><html><style>${css}</style><body>${headerHTML(scenario)}</body></html>`);

    const metrics = await page.evaluate(() => {
      const header = document.querySelector('.conversation-header');
      const titleBox = header.querySelector('.conversation-title');
      const titleBtn = titleBox.querySelector('button:not(.icon-button)');
      const visibility = titleBox.querySelector('.conversation-visibility');
      const srOnly = visibility.querySelector('.sr-only');
      const srStyle = getComputedStyle(srOnly);
      const srRect = srOnly.getBoundingClientRect();
      const visStyle = getComputedStyle(visibility);
      const visRect = visibility.getBoundingClientRect();
      const titleRect = titleBtn.getBoundingClientRect();
      const headerRect = header.getBoundingClientRect();
      const actionsRect = header.querySelector('.header-actions').getBoundingClientRect();
      return {
        srPosition: srStyle.position,
        srWidth: srRect.width,
        srHeight: srRect.height,
        titleWidth: titleRect.width,
        titleHeight: titleRect.height,
        titleRight: titleRect.right,
        actionsLeft: actionsRect.left,
        visDisplay: visStyle.display,
        visWidth: visRect.width,
        visHeight: visRect.height,
        headerScrollWidth: header.scrollWidth,
        headerClientWidth: header.clientWidth,
        headerHeight: headerRect.height,
      };
    });

    const label = JSON.stringify(scenario);
    assert.equal(metrics.srPosition, 'absolute', label);
    assert.ok(metrics.srWidth <= 1 && metrics.srHeight <= 1, `${label}: sr-only leaked (${metrics.srWidth}x${metrics.srHeight})`);
    assert.ok(metrics.titleWidth >= scenario.minTitleWidth, `${label}: title button squeezed to ${metrics.titleWidth}px`);
    assert.ok(metrics.titleRight <= metrics.actionsLeft, `${label}: title overlaps header actions`);
    assert.ok(metrics.headerScrollWidth <= metrics.headerClientWidth + 1, `${label}: header overflows horizontally`);
    if (scenario.visibilityExpected) {
      assert.notEqual(metrics.visDisplay, 'none', label);
      assert.ok(metrics.visWidth > 30 && metrics.visHeight <= 24, `${label}: visibility badge size ${metrics.visWidth}x${metrics.visHeight}`);
    } else {
      assert.equal(metrics.visDisplay, 'none', `${label}: expected visibility badge to yield when cramped`);
    }
  }
});
