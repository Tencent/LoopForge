import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { chromium } from '@playwright/test';

test('a project tab opened before registration can search, select and save the new member', async t => {
  const browser = await chromium.launch({ headless: true });
  t.after(() => browser.close());
  const page = await browser.newPage();
  const web = name => readFile(new URL('../../web/' + name, import.meta.url), 'utf8');
  await page.setContent('<form id="projectAdminForm" data-project-for="demo"></form>');
  await page.addStyleTag({ content: await web('platform.css') });
  await page.addScriptTag({ content: await web('app/projects.js') });
  await page.evaluate(() => {
    const owner = { id: 1, loginName: 'owner' };
    window.state = {
      currentUser: owner, data: { users: [owner], projects: [] },
      projectDraftFor: 'demo', projectDraft: { id: 'demo', membersVersion: 'v1', name: 'unsaved' },
    };
    window.$ = selector => document.querySelector(selector);
    window.escapeHTML = String;
    window.userById = id => state.data.users.find(user => user.id === Number(id));
    window.userDisplay = u => u.loginName;
    window.requests = [];
    window.api = (path, options) => {
      if (path === '/api/projects') return window.saved = JSON.parse(options.body);
      return new Promise((resolve, reject) => requests.push({ path, options, resolve, reject }));
    };
    const form = $('#projectAdminForm');
    form.innerHTML = '<input type="hidden" name="ownerId" value="1"><div data-member-row>' +
      '<select data-m="role"><option value="viewer" selected>Viewer</option></select>' +
      userCombobox('member-0', 0) + '</div>';
    form.onchange = captureProjectAdminForm;
    bindUserSearches(form);
  });
  const toggle = page.locator('[data-user-combobox-trigger]');
  const search = page.locator('[data-user-combobox-search]');
  await toggle.click();
  await search.fill('NeW');
  assert.deepEqual(await page.evaluate(() => requests.map(r => [r.path, r.options.cache])), [['/api/users', 'no-store']]);
  await page.evaluate(() => requests[0].resolve([...state.data.users, { id: 2, loginName: 'new', chineseName: '新成员' }]));
  assert.equal(await search.inputValue(), 'NeW');
  assert.equal(await page.locator('[data-user-option]:visible').count(), 1);
  await search.fill('新成员');
  await page.locator('[data-user-option="2"]').click({ timeout: 2500 });
  await page.evaluate(() => persistProject(buildProjectPayload(state.projectDraft)));
  const saved = await page.evaluate(() => window.saved);
  assert.equal(saved.name, 'unsaved');
  assert.equal(saved.membersVersion, 'v1');
  assert.deepEqual(saved.members, [{ userId: 2, role: 'viewer' }]);

  await toggle.click();
  await toggle.click();
  await toggle.click();
  await page.evaluate(() => {
    requests[2].resolve([...state.data.users, { id: 3, loginName: 'later' }]);
    requests[1].resolve([{ id: 1, loginName: 'owner' }]);
  });
  assert.equal(await page.locator('[data-user-option="3"]').count(), 1);
  assert.equal(await page.locator('[data-user-option="2"].selected').count(), 1);
  await toggle.click();
  await toggle.click();
  await page.evaluate(() => requests[3].reject(new Error('offline')));
  assert.equal(await page.locator('[data-user-option="3"]').count(), 1);
  assert.match(await page.locator('.user-combobox-empty').innerText(), /刷新失败/);

  await toggle.click();
  await page.evaluate(() => { window.lfLang = () => 'en'; });
  await toggle.click();
  await search.fill('unknown');
  assert.equal(await page.locator('.user-combobox-empty').innerText(), 'Refreshing users…');
  await page.evaluate(() => requests[4].reject(new Error('offline')));
  assert.match(await page.locator('.user-combobox-empty').innerText(), /Reopen to retry/);
});
