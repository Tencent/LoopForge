import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from '@playwright/test';

// Same order as the chat page: App's component styles load before main.jsx's sheets.
async function loadChatbotCSS() {
  const read = name => readFile(new URL(`../../chatbot/src/${name}`, import.meta.url), 'utf8');
  const [machine, sandbox, changes, artifactLayout, referenceInput, styles, home, navigation, navigationMotion] = await Promise.all([
    read('execution-machine-picker.css'),
    read('sandbox-picker.css'),
    read('changes-panel.css'),
    read('artifact-layout.css'),
    read('reference-input.css'),
    read('styles.css'),
    read('home.css'),
    read('navigation.css'),
    read('navigation-motion.css'),
  ]);
  return [
    machine,
    sandbox,
    changes,
    artifactLayout,
    styles.replace('@import "./reference-input.css";', referenceInput),
    home,
    navigation,
    navigationMotion,
  ].join('\n');
}

const SHORT_TITLE = 'GH CLI 冒烟复测与验证';
const LONG_TITLE = 'GH CLI 冒烟复测与验证流水线排查：回归、权限说明核对与发布前检查清单';
const ZH_NOTE = '有项目访问权的用户可查看会话与已发送的附件。其他登录用户持链接可只读查看。';

const icon = size => `<svg width="${size}" height="${size}" aria-hidden="true"></svg>`;

function headerHTML({
  title = SHORT_TITLE,
  engine = 'Codex',
  visibilityLabel = '项目可见',
  visibilityNote = ZH_NOTE,
  machine = 'LoopForge 云端',
  project = 'GH CLI 冒烟复测 · US Test',
  sidebarWidth = 304,
  sidebarHidden = false,
  environment = false,
  changes = false,
  approval = false,
  lockedMachine = false,
  sandboxTag = false,
  people = 2,
  participantCount = false,
} = {}) {
  const machineEntry = lockedMachine
    ? `<span class="machine-context machine-fixed${sandboxTag ? ' has-sandbox' : ''}">
          <span class="machine-name" title="会话已绑定到 ${machine}">${icon(13)}<span>${machine}</span>${icon(11)}</span>
          ${sandboxTag ? `<span class="machine-sandbox" title="Docker-sbx-7f3a9c">${icon(13)}<span>sbx-7f3a9c</span></span>` : ''}
        </span>`
    : `<span class="menu-anchor machine-context">
          <button type="button" class="context-pill machine-picker" aria-label="执行机器：${machine}">
            ${icon(13)}<span>${machine}</span><i class="connection-dot online" aria-hidden="true"></i>${icon(12)}
          </button>
        </span>`;
  const faces = ['你', '李', '王'].slice(0, people)
    .map((name, i) => `<span class="human-avatar${i ? ' is-stacked' : ''}">${name}</span>`).join('');
  return `<div class="chat-shell${sidebarHidden ? ' sidebar-hidden' : ''}" style="--sidebar-width: ${sidebarWidth}px">
    <header class="brand">
      <button class="brand-home" type="button"><strong>LoopForge</strong></button>
    </header>
    <header class="conversation-header">
      <div class="conversation-title">
        <span class="conversation-status" role="img" aria-label="${approval ? '待审批' : '空闲'}">${icon(14)}</span>
        ${approval ? '<span class="conversation-status-chip" title="等待你批准外部写入">待审批</span>' : ''}
        <button type="button" title="${title}" aria-label="${title}">${title}</button>
        <button type="button" class="icon-button" aria-label="重命名会话">${icon(13)}</button>
        <span class="conversation-engine">${icon(12)}<span>${engine}</span></span>
        <span class="conversation-visibility" role="note" title="${visibilityNote}">
          ${icon(12)}
          ${visibilityLabel}
          <span class="sr-only">${visibilityNote}</span>
        </span>
      </div>
      <div class="header-actions">
        ${machineEntry}
        <div class="menu-anchor conversation-project-anchor">
          <button type="button" class="conversation-project" aria-label="当前项目：${project}，切换项目">
            ${icon(12)}<span>${project}</span>${icon(11)}
          </button>
        </div>
        <button class="context-pill knowledge-picker" type="button" aria-label="关联我的知识库">
          ${icon(13)}<span>知识库 · 2</span>${icon(12)}
        </button>
        ${environment ? `<span class="menu-anchor sandbox-context" title="Docker 沙箱 · 默认镜像">
          <button type="button" class="context-pill sandbox-picker" aria-label="运行环境：Docker 沙箱 · 默认镜像">
            ${icon(13)}<span>Docker 沙箱 · 默认镜像</span>${icon(12)}
          </button>
        </span>` : ''}
        <details class="conversation-people">
          <summary aria-label="查看会话参与人">${faces}${participantCount ? '<span class="participant-count">+4</span>' : ''}</summary>
        </details>
        ${changes ? `<button type="button" class="panel-toggle changes-toggle" aria-label="查看改动，共 12 个文件">
          ${icon(15)}<span class="changes-toggle-label">改动</span><span class="changes-toggle-count">12</span>
        </button>` : ''}
        <button type="button" class="panel-toggle" aria-label="查看会话产物"><span class="artifact-toggle-glyph">${icon(16)}</span></button>
      </div>
    </header>
    <aside class="conversation-sidebar" aria-label="会话导航"></aside>
    <main class="conversation-main"></main>
  </div>`;
}

async function measure(page) {
  return page.evaluate(() => {
    const header = document.querySelector('.conversation-header');
    const titleBox = header.querySelector('.conversation-title');
    const titleBtn = titleBox.querySelector('button:not(.icon-button)');
    const visibility = titleBox.querySelector('.conversation-visibility');
    const srOnly = visibility.querySelector('.sr-only');
    const actions = header.querySelector('.header-actions');
    const probe = titleBtn.cloneNode(true);
    probe.style.cssText = 'position:absolute;visibility:hidden;width:max-content;min-width:0;max-width:none';
    titleBox.append(probe);
    const titleContentWidth = probe.getBoundingClientRect().width;
    probe.remove();
    const titleRect = titleBtn.getBoundingClientRect();
    const headerRect = header.getBoundingClientRect();
    const actionsRect = actions.getBoundingClientRect();
    const engine = titleBox.querySelector('.conversation-engine > span');
    const controls = [...actions.querySelectorAll('button, summary, .machine-fixed')].map(el => {
      const rect = el.getBoundingClientRect();
      return { label: el.getAttribute('aria-label') || el.textContent.trim(), left: rect.left, right: rect.right, width: rect.width };
    });
    return {
      srPosition: getComputedStyle(srOnly).position,
      srWidth: srOnly.getBoundingClientRect().width,
      srHeight: srOnly.getBoundingClientRect().height,
      titleContentWidth,
      titleWidth: titleRect.width,
      titleClipped: titleBtn.scrollWidth > titleBtn.clientWidth + 1,
      engineClipped: engine.scrollWidth > engine.clientWidth + 1,
      engineRight: titleBox.querySelector('.conversation-engine').getBoundingClientRect().right,
      titleBoxRight: titleBox.getBoundingClientRect().right,
      titleBoxWidth: titleBox.getBoundingClientRect().width,
      titleRight: titleRect.right,
      actionsLeft: actionsRect.left,
      actionsRight: actionsRect.right,
      headerLeft: headerRect.left,
      headerRight: headerRect.right,
      visDisplay: getComputedStyle(visibility).display,
      visWidth: visibility.getBoundingClientRect().width,
      visHeight: visibility.getBoundingClientRect().height,
      headerScrollWidth: header.scrollWidth,
      headerClientWidth: header.clientWidth,
      controls,
    };
  });
}

function assertHeader(metrics, scenario) {
  const label = JSON.stringify(scenario);
  assert.equal(metrics.srPosition, 'absolute', label);
  assert.ok(metrics.srWidth <= 1 && metrics.srHeight <= 1, `${label}: sr-only leaked (${metrics.srWidth}x${metrics.srHeight})`);
  if (scenario.fullTitle) {
    assert.ok(!metrics.titleClipped && metrics.titleWidth >= metrics.titleContentWidth - 0.5,
      `${label}: title clipped to ${metrics.titleWidth}px of ${metrics.titleContentWidth}px`);
  }
  assert.ok(metrics.titleWidth >= scenario.minTitleWidth, `${label}: title button squeezed to ${metrics.titleWidth}px`);
  assert.ok(metrics.titleRight <= metrics.actionsLeft, `${label}: title overlaps header actions`);
  assert.ok(metrics.engineRight <= metrics.titleBoxRight + 0.5, `${label}: engine badge is cut off by the title segment`);
  if (scenario.engineFull) {
    assert.ok(!metrics.engineClipped, `${label}: engine name should stay whole`);
  }
  assert.ok(metrics.headerScrollWidth <= metrics.headerClientWidth + 1, `${label}: header overflows horizontally`);
  for (const control of metrics.controls) {
    assert.ok(control.width >= 24, `${label}: ${control.label} collapsed to ${control.width}px`);
    assert.ok(control.left >= metrics.actionsLeft - 0.5 && control.right <= metrics.headerRight + 0.5,
      `${label}: ${control.label} spills out of the header`);
  }
  assert.equal(metrics.visDisplay !== 'none', metrics.titleBoxWidth > 320,
    `${label}: visibility badge display ${metrics.visDisplay} disagrees with a ${metrics.titleBoxWidth}px title segment`);
  if (scenario.visibilityExpected === true) {
    assert.notEqual(metrics.visDisplay, 'none', `${label}: visibility badge should show`);
    assert.ok(metrics.visWidth > 30 && metrics.visHeight <= 24, `${label}: visibility badge size ${metrics.visWidth}x${metrics.visHeight}`);
  } else if (scenario.visibilityExpected === false) {
    assert.equal(metrics.visDisplay, 'none', `${label}: expected visibility badge to yield when cramped`);
  }
}

test('conversation header keeps a readable session title next to the real header actions', async (t) => {
  const css = await loadChatbotCSS();
  const browser = await chromium.launch({ headless: true });
  t.after(() => browser.close());
  const page = await browser.newPage();
  const en = { visibilityLabel: 'Visible to the project', engine: 'Claude Code', visibilityNote: 'Anyone with access to the project can view the conversation and the files that were sent.' };

  const cc = { engine: 'Claude Code' };
  const busy = { approval: true, ...cc, environment: true, changes: true };

  for (const scenario of [
    { width: 1440, fullTitle: true, minTitleWidth: 120, visibilityExpected: true, engineFull: true },
    { width: 1440, title: LONG_TITLE, minTitleWidth: 200, visibilityExpected: true, engineFull: true },
    { width: 1280, fullTitle: true, minTitleWidth: 120, visibilityExpected: true, engineFull: true },
    { width: 1280, title: LONG_TITLE, minTitleWidth: 150, engineFull: true, ...cc },
    { width: 1280, fullTitle: true, minTitleWidth: 120, ...busy },
    { width: 1024, fullTitle: true, minTitleWidth: 120, visibilityExpected: false, engineFull: true },
    { width: 1024, fullTitle: true, minTitleWidth: 120, environment: true, changes: true, engineFull: true },
    { width: 1024, fullTitle: true, minTitleWidth: 120, environment: true, changes: true, sidebarWidth: 420 },
    { width: 1024, fullTitle: true, minTitleWidth: 120, engineFull: true, ...en },
    { width: 1024, fullTitle: true, minTitleWidth: 120, approval: true, engineFull: true, ...cc },
    { width: 1024, fullTitle: true, minTitleWidth: 120, ...en, approval: true, environment: true, changes: true },
    { width: 1024, fullTitle: true, minTitleWidth: 120, ...busy },
    { width: 1024, fullTitle: true, minTitleWidth: 120, ...busy, people: 3, participantCount: true },
    { width: 1024, fullTitle: true, minTitleWidth: 120, ...busy, lockedMachine: true, sandboxTag: true },
    { width: 1024, fullTitle: true, minTitleWidth: 120, lockedMachine: true, sandboxTag: true, engineFull: true },
    { width: 1024, fullTitle: true, minTitleWidth: 120, approval: true, sidebarWidth: 420 },
    { width: 1024, fullTitle: true, minTitleWidth: 120, ...busy, sidebarWidth: 380 },
    { width: 1024, fullTitle: true, minTitleWidth: 120, ...busy, sidebarWidth: 420 },
    { width: 1024, fullTitle: true, minTitleWidth: 120, ...busy, sidebarWidth: 220 },
    { width: 1024, title: LONG_TITLE, minTitleWidth: 120, engineFull: true },
    { width: 1024, title: LONG_TITLE, minTitleWidth: 120, environment: true, changes: true, ...en },
    { width: 1024, title: LONG_TITLE, minTitleWidth: 120, ...busy, sidebarWidth: 420 },
    { width: 1024, fullTitle: true, minTitleWidth: 120, sidebarHidden: true, engineFull: true },
    { width: 1024, fullTitle: true, minTitleWidth: 120, sidebarHidden: true, environment: true, changes: true, engineFull: true },
    { width: 1024, fullTitle: true, minTitleWidth: 120, sidebarHidden: true, ...busy },
    { width: 920, minTitleWidth: 70, ...en },
    { width: 851, minTitleWidth: 70, environment: true, changes: true },
  ]) {
    await page.setViewportSize({ width: scenario.width, height: 720 });
    await page.setContent(`<!doctype html><html><style>${css}</style><body>${headerHTML(scenario)}</body></html>`);
    const metrics = await measure(page);
    if (scenario.fullTitle && !scenario.title) {
      assert.ok(metrics.titleContentWidth >= 120 && metrics.titleContentWidth <= 170,
        `fixture title should be about 143px wide, got ${metrics.titleContentWidth}px`);
    }
    assertHeader(metrics, scenario);
  }
});

test('the session title segment stays hidden at tablet width and the project switcher at phone width', async (t) => {
  const css = await loadChatbotCSS();
  const browser = await chromium.launch({ headless: true });
  t.after(() => browser.close());
  const page = await browser.newPage();
  for (const { width, titleShown, projectShown } of [
    { width: 851, titleShown: true, projectShown: true },
    { width: 850, titleShown: false, projectShown: true },
    { width: 520, titleShown: false, projectShown: false },
  ]) {
    await page.setViewportSize({ width, height: 720 });
    await page.setContent(`<!doctype html><html><style>${css}</style><body>${headerHTML({ sidebarHidden: true })}</body></html>`);
    const state = await page.evaluate(() => ({
      title: getComputedStyle(document.querySelector('.conversation-title')).display,
      project: getComputedStyle(document.querySelector('.conversation-project-anchor')).display,
    }));
    assert.equal(state.title !== 'none', titleShown, `${width}px: title display ${state.title}`);
    assert.equal(state.project !== 'none', projectShown, `${width}px: project display ${state.project}`);
  }
});
