// The shared-publish preflight of this branch, driven from the UI: open a
// skip-dispatch job's ⋯ menu, pick "publish as shared", and the preflight
// modal shows the preview the server computed before anything is written.
import { test, expect } from '@playwright/test';
import { cfg } from '../lib/env.mjs';
import { api } from '../lib/api.mjs';

const base = cfg.base;
// A scheduled AI job needs the owner to have a CLI credential. The browser job's
// acceptance account has none, so this says so instead of failing on the job
// form's own "configure a CLI credential" error.
const hasExecutable = Boolean(cfg.token);
const jobId = 'pr1669-ui-preflight';

test.describe('shared schedule publish preflight', () => {
  test.skip(!hasExecutable, 'AGENTFLOW_E2E_TOKEN is not set, so the suite cannot create the scheduled AI job');
  test.beforeAll(async () => {
    await api('POST', '/api/schedule-jobs', { id: jobId, name: '预检界面实测', projectId: cfg.projectId, skipDispatch: true, assistantPrompt: '汇总本周需求进展', cron: '0 9 * * 1' }).catch(err => {
      if (/CLI 的凭据|model credentials/.test(err.message)) return test.skip(true, 'the signed-in account has no CLI credential, so it cannot create a scheduled AI job');
      throw err;
    });
  });
  test.afterAll(async () => {
    if (hasExecutable) await api('DELETE', `/api/schedule-jobs/${jobId}`, undefined, { expect: [200, 204, 404] });
  });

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