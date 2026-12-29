import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from '@playwright/test';

const read = file => readFile(new URL('../../web/' + file, import.meta.url), 'utf8');

async function editorPage(t, form) {
  const css = await Promise.all(['app/hui-controls.css', 'styles.css', 'platform.css', 'product-v3.css', 'product-v4.css'].map(read));
  const browser = await chromium.launch({ executablePath: process.env.E2E_CHROMIUM || undefined });
  t.after(() => browser.close());
  const page = await browser.newPage({ reducedMotion: 'reduce' });
  await page.setContent(`<!doctype html><html data-lang="en"><meta name="viewport" content="width=device-width"><style>${css.join('\n')}</style>
    ${form}`);
  return page;
}

test('a long prerequisite leaves the parent picker usable and exposes its full title', async t => {
  const page = await editorPage(t, '<form id="issueForm" class="modal-card issue-modal-card"><div id="issueRelationFields"></div></form>');
  for (const file of ['i18n-en.js', 'i18n.js', 'app/issues.js', 'app/hui-tooltip.js']) {
    await page.addScriptTag({ content: await read(file) });
  }
  // The title contains UI phrases which must remain user data even in English.
  const title = '编辑需求 创建项目 "' + 'W'.repeat(100) + '"';
  await page.evaluate(title => {
    window.$ = selector => document.querySelector(selector);
    window.escapeHTML = value => value.replaceAll('"', '&quot;');
    window.state = { data: { issues: [
      { id: 'P', projectId: 'demo', number: 1, title: 'Parent' },
      { id: 'A', projectId: 'demo', number: 2, title },
    ] } };
    fillIssueRelations('demo', { id: 'B', parentId: 'P' });
  }, title);
  for (const width of [1100, 280, 320, 390]) {
    await page.setViewportSize({ width, height: 660 });
    await page.evaluate(theme => document.documentElement.dataset.theme = theme, width < 500 ? 'dark' : 'light');
    // Wait for the dialog to resize in both directions.
    await page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))));
    const grid = page.locator('#issueRelationFields .form-grid');
    const picker = grid.locator('select');
    const text = grid.locator('.repo-check span');
    const status = await grid.locator('.repo-check small').boundingBox();
    const box = await grid.boundingBox();
    const parent = await picker.boundingBox();
    t.diagnostic(`viewport ${width}px, parent picker ${parent.width}px of ${box.width}px`);
    assert.ok(box.width <= width, 'relation fields fit in the viewport');
    assert.ok(parent.width >= box.width * 0.45, `parent width ${parent.width} of ${box.width}`);
    assert.ok(status.x + status.width <= box.x + box.width, 'status fits beside the truncated title');
    if (width === 1100) assert.ok(parent.width < box.width * 0.55, 'desktop fields stay side by side');
    const visible = await text.evaluate(el => el.clientWidth);
    assert.ok(visible >= status.width, `viewport ${width}px leaves only ${visible}px for the prerequisite key and title`);
    assert.ok(await text.evaluate(el => el.scrollWidth > el.clientWidth && getComputedStyle(el).textOverflow === 'ellipsis'));
    assert.equal(await picker.inputValue(), 'P');
    await text.hover();
    await page.locator('#huiTooltip').waitFor({ state: 'visible', timeout: 2000 });
    assert.equal(await page.locator('#huiTooltip').textContent(), 'ISS-2 ' + title);
    await page.keyboard.press('Escape');
    await page.mouse.move(0, 0);
  }
});

async function issueEditor(t) {
  const html = await read('index.html');
  return editorPage(t, html.match(/<form id="issueForm"[\s\S]*?<\/form>/)[0]);
}

test('long titles and assignees fit the issue editor without pushing priority off screen', async t => {
  const page = await issueEditor(t);
  await page.addScriptTag({ content: await read('app/projects.js') });
  const editor = page.locator('#issueForm');
  for (const [title, assignee] of [
    ['Routine update', 'Alex'],
    ['W'.repeat(100), 'Alex'],
    ['Routine update', 'W'.repeat(64) + '(' + 'W'.repeat(64) + ')'],
    ['核对需求'.repeat(28), '项目负责人'.repeat(12)],
  ]) {
    await page.evaluate(({ title, assignee }) => {
      window.state = { data: { users: [{ id: 1 }] } };
      window.userById = () => state.data.users[0];
      window.userDisplay = () => assignee;
      window.escapeHTML = String;
      document.querySelector('#issueModalTitle').textContent = title;
      const picker = document.querySelector('#issueAssigneePicker');
      picker.innerHTML = userCombobox('assigneeUserId', 1, '');
      picker.querySelector('[data-user-combobox-panel]').hidden = false;
    }, { title, assignee });
    for (const width of [1100, 760, 390, 320]) {
      await page.setViewportSize({ width, height: 660 });
      await page.waitForFunction(() => document.querySelector('#issueForm').offsetWidth <= innerWidth);
      const layout = await editor.evaluate(form => {
        const fits = el => el.clientWidth > 0 && el.scrollWidth <= el.clientWidth + 1 && el.scrollHeight <= el.clientHeight + 1;
        const priority = form.elements.priority.getBoundingClientRect();
        const grid = form.elements.priority.closest('.form-grid').getBoundingClientRect();
        const options = form.querySelector('#issueAssigneePicker .user-combobox-options');
        return {
          title: fits(form.querySelector('#issueModalTitle')),
          assignee: fits(form.querySelector('#issueAssigneePicker .user-combobox-trigger span')),
          option: options.scrollWidth <= options.clientWidth + 1 && fits(options.querySelector('.user-combobox-option span')),
          priority: priority.right <= grid.right + 1 && priority.width >= grid.width * 0.45,
          noHorizontalScroll: form.scrollWidth <= form.clientWidth + 1,
        };
      });
      assert.deepEqual(layout, { title: true, assignee: true, option: true, priority: true, noHorizontalScroll: true },
        `viewport ${width}px, title length ${title.length}, assignee length ${assignee.length}`);
    }
  }
});

test('English attachment buttons and footer actions fit the narrow issue editor', async t => {
  const page = await issueEditor(t);
  for (const file of ['i18n-en.js', 'i18n.js']) {
    await page.addScriptTag({ content: await read(file) });
  }
  assert.equal(await page.locator('#issueEditAttachBtn').textContent(), 'Upload attachment / image');
  const editor = page.locator('#issueForm');
  for (const width of [280, 320, 360, 375, 768, 1440]) {
    await page.setViewportSize({ width, height: 660 });
    // Let the viewport and its media queries settle before comparing button edges.
    await page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))));
    const layout = await editor.evaluate(form => {
      const buttonsFit = (selector, count) => {
        const panel = form.querySelector(selector);
        const bounds = panel.getBoundingClientRect();
        const buttons = [...panel.querySelectorAll('button:not([hidden])')];
        return buttons.length === count && buttons.every(button => {
          const rect = button.getBoundingClientRect();
          return rect.width > 0 && rect.left >= bounds.left && rect.right <= bounds.right;
        });
      };
      return {
        attachments: buttonsFit('.issue-edit-attachments-wrap', 2),
        footer: buttonsFit('.modal-actions', 3),
        noHorizontalScroll: form.scrollWidth <= form.clientWidth + 1,
      };
    });
    assert.deepEqual(layout, { attachments: true, footer: true, noHorizontalScroll: true }, `viewport ${width}px`);
  }
});
