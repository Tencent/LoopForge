// The shared-publish preflight of this branch, driven from the UI: open a
// skip-dispatch job's ⋯ menu, pick "publish as shared", and the preflight
// modal shows the preview the server computed before anything is written.
import { test, expect } from '@playwright/test';
import { cfg } from '../lib/env.mjs';

const base = cfg.base;
const token = cfg.token;
const api = (method, path, body) => fetch(base + path, {
  method,
  headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
  body: body === undefined ? undefined : JSON.stringify(body),
});
const jobId = 'pr1669-ui-preflight';

test.describe('shared schedule publish preflight', () => {
  test.beforeAll(async () => {
    const res = await api('POST', '/api/schedule-jobs', { id: jobId, name: '预检界面实测', projectId: cfg.projectId, skipDispatch: true, assistantPrompt: '汇总本周需求进展', cron: '0 9 * * 1' });
    expect(res.ok, `create job: ${res.status} ${await res.text()}`).toBeTruthy();
  });
  test.afterAll(async () => { await api('DELETE', `/api/schedule-jobs/${jobId}`); });

  test('the ⋯ menu opens the preflight with the server preview', async ({ page }) => {
    await page.goto(`${base}/#/aiSchedules`);
    await page.waitForSelector('#newAISchedule:visible');
    await page.locator('[data-ai-schedule-tab="project"]').click();
    const menu = page.locator(`[data-schedule-menu="${jobId}"]`);
    await expect(menu).toBeVisible();
    await menu.click();
    const preview = page.waitForResponse(r => r.url().includes(`/api/schedule-jobs/${jobId}/publish-preview`));
    await page.locator(`[data-publish-schedule="${jobId}"]`).click();
    const res = await preview;
    expect(res.status()).toBe(200);
    expect(await res.json()).toMatchObject({ canPublish: true, blockers: [] });
    await expect(page.locator('#sharedSchedulePublishModal')).toHaveClass(/open/);
    await expect(page.locator('#sharedSchedulePublishError')).toHaveText('');
  });
});