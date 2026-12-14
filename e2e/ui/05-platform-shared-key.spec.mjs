// 平台管理 → 共享模型 Key keeps one shared credential per CLI. The journey
// switches to the Codex tab (its built-in catalog is empty, so the model ID is
// typed in), probes before a key exists, saves a key limited to one model,
// reads the status back (the key itself stays write-only) and disables it
// again through the confirmation dialog. The legacy single-Key endpoint
// older cached frontends call must keep answering the CodeBuddy status.
import { test, expect, watchErrors } from './fixtures.mjs';
import { get, del, track, cleanup } from '../lib/api.mjs';

test.afterAll(cleanup);

test('shared model key: the Codex tab probes, saves and clears its own key', async ({ page }) => {
  // The shared key is write-only: a deployment that already shares one cannot
  // have it restored, so the journey only runs against an unconfigured CLI.
  const before = await get('/api/platform/model-keys/codex');
  test.skip(!!before?.configured, 'a shared Codex key is already configured');

  const errors = watchErrors(page);
  await page.goto('/#/platform');
  // The shared credential sits behind the 平台管理 partition tabs.
  await page.locator('[data-platform-tab="sharedKey"]').click();
  const card = page.locator('#platformSharedKeyCard');
  await expect(card).toBeVisible();
  const form = card.locator('#platformSharedKeyForm');

  // CodeBuddy is the opening tab: its models come with the network
  // environment, so the Base URL field and the probe button stay hidden.
  await expect(form.locator('[name="internetEnvironment"]')).toBeVisible();
  await expect(form.locator('[name="baseUrl"]')).toBeHidden();
  await expect(form.locator('[data-shared-probe]')).toBeHidden();

  // One tab per CLI.
  await expect(card.locator('[data-shared-provider]')).toHaveCount(3);

  // Switching to Codex loads its own credential and offers the Base URL field
  // and the probe button; its built-in catalog is tickable.
  const codexStatus = page.waitForResponse(r => r.url().endsWith('/api/platform/model-keys/codex') && r.request().method() === 'GET');
  await card.locator('[data-shared-provider="codex"]').click();
  expect((await codexStatus).status()).toBe(200);
  await expect(card.locator('[data-shared-key-badge]')).toHaveText('未启用');
  await expect(form.locator('[name="baseUrl"]')).toBeVisible();
  await expect(form.locator('[data-shared-probe]')).toBeVisible();
  const firstModel = card.locator('[data-shared-models] input[type="checkbox"]').first();
  await expect(firstModel).toBeVisible();
  const firstModelID = await firstModel.inputValue();

  // Probing without any key answers inline instead of reaching the endpoint.
  const probeReply = page.waitForResponse(r => r.url().endsWith('/api/platform/model-keys/codex/probe') && r.request().method() === 'POST');
  await form.locator('[data-shared-probe]').click();
  const probe = await probeReply;
  expect(probe.status()).toBe(200);
  expect((await probe.json()).error).toContain('请先填写 Codex API Key');

  // Save a key limited to one ticked catalog model and one typed model; the
  // cleanup covers a journey that fails between the save and the disable.
  track('platform shared codex key', () => del('/api/platform/model-keys/codex'));
  await firstModel.check();
  await form.locator('[name="apiKey"]').fill('sk-e2e-shared-codex');
  await form.locator('[name="extraModels"]').fill('e2e-codex-shared-model');
  const saveReply = page.waitForResponse(r => r.url().endsWith('/api/platform/model-keys/codex') && r.request().method() === 'PUT');
  await form.locator('button[type="submit"]').click();
  expect((await saveReply).status()).toBe(200);
  await expect(card.locator('[data-shared-key-badge]')).toHaveText('已启用');
  await expect(form.locator('[data-shared-key-clear]')).toBeVisible();
  await expect(card.locator('[data-shared-provider-state="codex"]')).toBeVisible();

  // The status names the shared models but never echoes the key, and both
  // the ticked and the typed model stay ticked choices.
  const saved = await get('/api/platform/model-keys/codex');
  expect(saved.configured).toBe(true);
  expect(saved.models).toContain(firstModelID);
  expect(saved.models).toContain('e2e-codex-shared-model');
  expect(saved.apiKey).toBeUndefined();
  await expect(card.locator(`[data-shared-models] input[type="checkbox"][value="${firstModelID}"]`)).toBeChecked();
  await expect(card.locator('[data-shared-models] input[type="checkbox"][value="e2e-codex-shared-model"]')).toBeChecked();

  // 停用 asks first, then clears this CLI's own key.
  const clearReply = page.waitForResponse(r => r.url().endsWith('/api/platform/model-keys/codex') && r.request().method() === 'DELETE');
  await form.locator('[data-shared-key-clear]').click();
  await expect(page.locator('#confirmModal #confirmMessage')).toContainText('确定停用');
  await page.locator('#confirmOkBtn').click();
  expect((await clearReply).status()).toBe(200);
  await expect(card.locator('[data-shared-key-badge]')).toHaveText('未启用');
  await expect(form.locator('[data-shared-key-clear]')).toBeHidden();

  // Older cached frontends still call the single-Key endpoint; it keeps
  // answering the CodeBuddy status.
  const legacy = await page.request.get('/api/platform/codebuddy-key');
  expect(legacy.status()).toBe(200);
  expect(typeof (await legacy.json()).configured).toBe('boolean');

  expect(errors).toEqual([]);
});
