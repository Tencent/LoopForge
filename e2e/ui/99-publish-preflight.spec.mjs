// The shared-publish preflight of this branch, driven from the UI: open a
// skip-dispatch job's ⋯ menu, pick "publish as shared", and the preflight
// modal shows the preview the server computed before anything is written.
import { test, expect } from '@playwright/test';
import { cfg } from '../lib/env.mjs';
import { api } from '../lib/api.mjs';

const base = cfg.base;
const jobId = 'pr1669-ui-preflight';

// The optional setup hint is the job form's own "configure a CLI credential"
// refusal; the browser job's acceptance account has no model key, so the test
// skips with that reason instead of failing in setup.
async function createJob() {
  const ready = await fetch(`${base}/api/schedule-jobs`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${cfg.token}`, 'Content-Type': 'application/json', Accept: 'application/json' },
    body: JSON.stringify({ id: jobId, name: '预检界面实测', projectId: cfg.projectId, skipDispatch: true, assistantPrompt: '汇总本周需求进展', cron: '0 9 * * 1' }),
  });
  const text = await ready.text();
  if (ready.status === 400 && /CLI 的凭据|model credentials/.test(text)) return false;
  if (!ready.ok) throw new Error(`create job: ${ready.status} ${text}`);
  return true;
}

test.describe('shared schedule publish preflight', () => {
  let created = false;
  test.beforeAll(async () => { created = await createJob(); });
  test.afterAll(async () => {
    if (created) await api('DELETE', `/api/schedule-jobs/${jobId}`, undefined, { expect: [200, 204, 404] }).catch(() => {});
  });

  test('the ⋯ menu opens the preflight with the server preview', async ({ page }) => {
    test.skip(!created, 'the signed-in account has no CLI credential, so it cannot create a scheduled AI job');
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
