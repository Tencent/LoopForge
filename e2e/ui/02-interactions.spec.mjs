// Key user journeys driven through the real UI: create and dispatch a requirement,
// approve waiting runs from the queue and detail page, and edit a LOOP in the
// designer. Fixtures are created through the API and cleaned up.
import { test, expect, watchErrors, openView } from './fixtures.mjs';
import { get, post, put, del, list, cleanup, track, waitFor, waitRun } from '../lib/api.mjs';
import { cfg } from '../lib/env.mjs';
import { createWorkflow, createAgent, script, approval, agentNode, startRun, trackRun } from '../lib/fixtures.mjs';

test.afterAll(cleanup);

test('requirement composer: create, find and dispatch a requirement from its drawer', async ({ page }) => {
  const errors = watchErrors(page);
  const title = `E2E UI 需求 ${cfg.runTag}-${Date.now() % 100000}`;
  const description = '自动化 UI 测试创建，会被关闭。'.repeat(10);
  // A requirement needs a runnable LOOP; a fresh database has none in the e2e project.
  const wf = await createWorkflow('ui-requirement', [script('only', 'echo UI_REQUIREMENT')]);
  await page.goto('/#/issues');
  await expect(page.locator('#issuesView')).toBeVisible();
  await page.locator('#newIssue').click();
  await expect(page.locator('#requirementModal')).toHaveClass(/open/);
  await page.locator('#chatInput').fill(`${title}\n\n${description}`);
  await expect(page.locator('#reqCreate')).toBeEnabled();
  await page.getByRole('button', { name: 'LOOP 流程', exact: true }).click();
  await page.getByRole('listbox', { name: 'LOOP 流程', exact: true })
    .getByRole('option', { name: /E2E ui-requirement/ }).click();
  await expect(page.locator('#reqWorkflow')).toHaveValue(wf);
  const [created] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === '/api/issues' && r.request().method() === 'POST'),
    page.locator('#reqCreate').click(),
  ]);
  expect(created.ok()).toBe(true);
  const issue = await created.json();
  track(`issue ${issue.id}`, () => post(`/api/issues/${issue.id}/close`, {}, { expect: [200, 404, 409] }));
  expect(issue.source || 'local').toBe('local');
  expect(issue.workflowId).toBe(wf);
  expect(issue.title).toBe(title);
  await expect(page.locator('#requirementModal')).not.toHaveClass(/open/);

  // Creation opens the drawer automatically. Close it, then exercise the
  // refreshed list's own click binding without reloading or fetching the row.
  const drawer = page.locator('#issueDetailDrawer');
  await expect(drawer).toHaveClass(/open/);
  await drawer.locator('.drawer-close').click();
  await expect(drawer).toHaveAttribute('aria-hidden', 'true');
  const row = page.locator(`#issuesView .issue-table-row[data-id="${issue.id}"]`);
  await expect(row).toBeVisible();
  await expect(row).toContainText(title);
  await row.locator('.issue-title-cell').click();
  await expect(drawer).toHaveAttribute('aria-hidden', 'false');
  await expect(drawer.locator('#issueDetailTitle')).toHaveText(title);
  await drawer.locator('[data-dtab="sop"]').click();
  await expect(drawer.locator('[data-dtab="sop"]')).toHaveClass(/active/);

  const dispatch = drawer.locator(`[data-dispatch-issue="${issue.id}"][data-workflow="${wf}"]`);
  await expect(dispatch).toBeVisible();
  const [preflight] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === `/api/issues/${issue.id}/dispatch-preflight` && r.request().method() === 'POST'),
    dispatch.click(),
  ]);
  expect(preflight.ok()).toBe(true);
  const readiness = await preflight.json();
  expect(readiness.blocker || '').toBe('');
  expect(readiness.steps).toContainEqual(expect.objectContaining({ id: 'only', type: 'script' }));
  expect(list(await get(`/api/issues/${issue.id}/runs`))).toHaveLength(0);
  const confirm = page.getByRole('dialog', { name: '启动 LOOP' }).getByRole('button', { name: '确认启动' });
  await expect(confirm).toBeEnabled();
  const [dispatched] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === `/api/issues/${issue.id}/dispatch` && r.request().method() === 'POST'),
    confirm.click(),
  ]);
  expect(dispatched.ok()).toBe(true);
  const runId = await waitFor('UI-dispatched requirement run', async () => {
    const runs = list(await get(`/api/issues/${issue.id}/runs`));
    return runs[0]?.id || runs[0]?.runId;
  }, { timeoutMs: 30_000 });
  trackRun(runId);
  const run = await waitRun(runId, r => r.status === 'succeeded', { label: 'requirement LOOP succeeds' });
  expect(run.workflowId).toBe(wf);
  expect(run.nodes.only.status).toBe('succeeded');
  await page.goto(`/?projectId=${encodeURIComponent(cfg.projectId)}#/runs/${encodeURIComponent(runId)}`);
  const runHeader = page.locator('.run-detail-header');
  await expect(runHeader.getByRole('heading', { level: 2 })).toHaveText(title);
  const runInfo = runHeader.locator('.run-info');
  await runInfo.locator(':scope > summary').click();
  await expect(runInfo.locator('.run-header-copy')).toHaveText(description);
  await runInfo.getByText('展开全文', { exact: true }).click();
  await expect(runInfo.getByText('收起全文', { exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});

test('requirement composer: create and clarify opens the chat with the requirement @-mentioned', async ({ page }) => {
  const errors = watchErrors(page);
  const title = `E2E UI 对话澄清 ${cfg.runTag}-${Date.now() % 100000}`;
  await openView(page, 'issues');
  await page.locator('#newIssue').click();
  await page.locator('#chatInput').fill(`${title}\n\n自动化 UI 测试创建，会被关闭。`);
  await page.locator('[data-req-delivery="none"]').click();
  await expect(page.locator('#reqWorkflowField')).toBeHidden();
  const [created] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === '/api/issues' && r.request().method() === 'POST'),
    page.locator('#reqCreateChat').click(),
  ]);
  expect(created.ok()).toBe(true);
  const issue = await created.json();
  track(`issue ${issue.id}`, () => post(`/api/issues/${issue.id}/close`, {}, { expect: [200, 404, 409] }));
  expect(issue.title).toBe(title);
  expect(issue.sopMode).toBe('none');
  expect(issue.workflowId || '').toBe('');
  expect(issue.automationState).toBe('ignored');
  await expect(page.locator('#requirementModal')).not.toHaveClass(/open/);
  await expect(page).toHaveURL(/#\/collaboration/);
  const chat = page.frameLocator('#chatNextFrame');
  const input = chat.locator('textarea').first();
  await expect(input).toHaveValue(new RegExp(`^@${title.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')} `), { timeout: 30_000 });
  await expect(chat.getByText(title).first()).toBeVisible();
  expect(errors).toEqual([]);
});

test('run detail: tabs render and a waiting approval is approved from the UI', async ({ page }) => {
  const wf = await createWorkflow('ui-approval', [
    script('prep', 'mkdir -p out && echo "# UI E2E" > out/result.md && echo UI_PREP', {
      artifactOutputs: [{ name: 'result', path: 'out/result.md', mediaType: 'text/markdown', required: true }],
    }),
    approval('gate', 'prep'),
    script('finish', 'echo UI_FINISH'),
  ]);
  const { id } = await startRun(wf, 'e2e UI 审批');
  await waitRun(id, r => r.nodes?.gate?.status === 'waiting_approval', { label: 'gate waiting' });

  const errors = watchErrors(page);
  await page.goto(`/#/runs/${encodeURIComponent(id)}`);
  await expect(page.locator('[data-run-tab="review"]')).toHaveClass(/active/);
  await expect(page.locator('#runReviewFrame')).toHaveAttribute('aria-label', 'LOOP 会话审阅');
  await expect(page.locator('#runReviewFrame')).not.toHaveAttribute('title', /./);
  // Review mode keeps the header compact: the run meta lives in the run-info
  // panel, the title keeps a readable width, and the review frame starts
  // inside the viewport.
  await expect(page.locator('.run-detail-header > .run-header-meta')).toHaveCount(0);
  await expect(page.locator('[data-run-tab="review"]')).toHaveAttribute('role', 'tab');
  await expect(page.locator('[data-run-tab="review"]')).toHaveAttribute('aria-selected', 'true');
  const titleBox = await page.locator('.run-detail-header h2').boundingBox();
  expect(titleBox.width).toBeGreaterThan(120);
  expect(titleBox.height).toBeLessThan(80);
  const viewport = page.viewportSize();
  expect((await page.locator('#runReviewFrame').boundingBox()).y).toBeLessThan(viewport.height);
  const review = page.frameLocator('#runReviewFrame');
  await expect(review.getByRole('region', { name: '人工审核' })).toBeVisible();
  await expect(review.getByRole('separator', { name: '调整产物侧栏宽度' }))
    .toHaveAttribute('aria-valuenow', '340');
  const artifacts = review.getByRole('complementary', { name: '会话产物' });
  const evidence = artifacts.getByRole('button', { name: /result\.md.*上游待审/ });
  await evidence.click();
  await expect(artifacts.getByRole('heading', { name: 'UI E2E' })).toBeVisible();
  await expect(review.getByRole('textbox', { name: '询问此节点' })).toBeVisible();
  await artifacts.getByRole('button', { name: '返回产物列表' }).click();
  await expect(evidence).toBeVisible();
  const detailTabs = page.locator('#runDetail .run-section-label');
  const initialTabsTop = (await detailTabs.boundingBox()).y;
  for (const tab of ['trace', 'logs']) {
    await page.locator(`[data-run-tab="${tab}"]`).click();
    const scope = page.locator(`[data-run-pane="${tab}"] [data-run-observation-scope]`);
    await expect(scope).toHaveValue('all');
    await expect(scope).toBeVisible();
    expect((await page.locator(`[data-run-pane="${tab}"]`).boundingBox()).height).toBeGreaterThan(100);
    expect(Math.abs((await detailTabs.boundingBox()).y - initialTabsTop)).toBeLessThan(3);
    await expect(page.locator('.run-detail-main > .approval-callout')).toHaveCount(0);
  }
  await page.locator('[data-run-pane="logs"] [data-run-observation-scope]').selectOption('node');
  await expect(page.locator('[data-run-pane="logs"] .empty-inline')).toContainText('人工审批节点没有 Worker 执行记录');
  await page.locator('[data-run-tab="overview"]').click();
  const gate = page.locator('[data-run-node="gate"]');
  await gate.click();
  const approvalOptions = page.locator('[data-run-pane="overview"] .run-approval-options');
  await expect(approvalOptions).toHaveJSProperty('open', false);
  await approvalOptions.locator('summary').click();
  await expect(approvalOptions.getByRole('button', { name: '确认通过，继续下游' })).toBeVisible();
  await expect(page.locator('.graph-legend')).toContainText('待确认');
  await expect(gate).toContainText('待确认');
  await expect(page.locator('.node-inspector-status')).toContainText('待确认');
  const preview = page.locator('.approval-callout').getByRole('button', { name: 'result', exact: true });
  await preview.click();
  const dialog = page.getByRole('dialog', { name: 'result' });
  await expect(dialog.getByRole('button', { name: '关闭', exact: true })).toBeFocused();
  await expect(page.locator('#artifactPreview')).toContainText('UI E2E');
  await page.context().grantPermissions(['clipboard-write']);
  await dialog.getByRole('button', { name: /复制内容/ }).click();
  const feedback = dialog.getByRole('status').filter({ hasText: '产物内容已复制到剪贴板' });
  await expect(feedback).toBeVisible();
  await expect.poll(() => feedback.evaluate(el => {
    const rect = el.getBoundingClientRect();
    return el.contains(document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2));
  })).toBe(true);
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(preview).toBeFocused();

  for (const tab of ['trace', 'logs', 'workspace', 'eval', 'review', 'overview']) {
    await page.locator(`[data-run-tab="${tab}"]`).click();
    const pane = page.locator(`[data-run-pane="${tab}"]`);
    // These panes are required by this fixture. Preview is optional
    // and deliberately not part of this list.
    await expect(pane).toBeVisible();
    await expect(page.locator('#runDetail [data-run-tab].active')).toHaveAttribute('data-run-tab', tab);
    await expect(page.locator('#runDetail [data-run-pane]:not([hidden])')).toHaveCount(1);
  }
  await page.locator('[data-run-node="prep"]').click();
  await expect(page.locator('[data-artifact]').first()).toBeVisible();

  await page.locator('[data-run-review-approval="gate"]').click();
  await review.getByRole('region', { name: '人工审核' }).getByRole('button', { name: '通过并继续' }).click();
  const run = await waitRun(id, r => r.status === 'succeeded', { label: 'succeeded after UI approval' });
  expect(run.nodes.finish.status).toBe('succeeded');
  await expect(page.locator('.run-status-wrap .status')).toContainText(/成功|完成|已完成|succeeded/, { timeout: 30_000 });
  expect(errors).toEqual([]);
});

test('approvals queue: approve a waiting run with context from the sidebar', async ({ page }) => {
  const wf = await createWorkflow('ui-approval-queue', [
    script('prep', 'mkdir -p out && echo "# Review fixture" > out/review.md', {
      artifactOutputs: [{ name: 'review', path: 'out/review.md', mediaType: 'text/markdown', required: true }],
    }),
    approval('gate', 'prep'),
    script('finish', 'echo QUEUE_FINISH'),
  ]);
  const { id } = await startRun(wf, 'e2e queue approval');
  await waitRun(id, r => r.nodes?.gate?.status === 'waiting_approval', { label: 'queue gate waiting' });

  const errors = watchErrors(page);
  await page.goto('/#/issues');
  await expect(page.locator('#issuesView')).toBeVisible();
  await page.locator('.nav[data-view="approvals"]').click();
  await expect(page).toHaveURL(/#\/approvals$/);
  await expect(page.locator('#approvalsView')).toBeVisible();
  const approve = page.locator(`#approvalList [data-approve="${id}"][data-node="gate"]`);
  const card = page.locator('#approvalList .ap-card').filter({
    has: page.locator(`[data-approve="${id}"][data-node="gate"]`),
  });
  await expect(card).toBeVisible();
  await expect(card).toContainText('E2E ui-approval-queue');
  const preview = card.getByRole('button', { name: 'review', exact: true });
  await preview.click();
  const dialog = page.getByRole('dialog', { name: 'review' });
  const close = dialog.getByRole('button', { name: '关闭', exact: true });
  const newWindow = dialog.getByRole('link', { name: /在新窗口打开/ });
  await expect(close).toBeFocused();
  await expect(page.locator('#artifactPreview')).toContainText('Review fixture');
  const [linkBox, closeBox] = await Promise.all([newWindow.boundingBox(), close.boundingBox()]);
  expect(linkBox.x + linkBox.width).toBeLessThanOrEqual(closeBox.x);
  await newWindow.click({ trial: true });
  await page.keyboard.press('Shift+Tab');
  await expect(newWindow).toBeFocused();
  await page.keyboard.press('Shift+Tab');
  await expect(dialog.getByRole('button', { name: /下载文件/ })).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(newWindow).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(preview).toBeFocused();
  await preview.click();
  await close.click();
  await expect(dialog).toBeHidden();
  await expect(preview).toBeFocused();
  const context = `Queue approval ${cfg.runTag}`;
  await card.locator('[data-human-context]').fill(context);
  const [response] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === `/api/runs/${id}/approve` && r.request().method() === 'POST'),
    approve.click(),
  ]);
  expect(response.ok()).toBe(true);
  const run = await waitRun(id, r => r.status === 'succeeded', { label: 'succeeded after queue approval' });
  expect(run.nodes.gate.status).toBe('succeeded');
  expect(run.nodes.finish.status).toBe('succeeded');
  expect(run.humanContext).toBe(context);
  await expect(card).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('LOOP designer: rename a node and save a new revision', async ({ page }) => {
  const wf = await createWorkflow('ui-designer', [script('first', 'echo 1'), script('second', 'echo 2')]);
  const before = await get(`/api/workflows/${wf}`);
  const errors = watchErrors(page);
  await page.goto(`/#/flow/${encodeURIComponent(wf)}`);
  await expect(page.locator('#canvas .flow-node')).toHaveCount(2);
  await page.locator('#canvas .flow-node[data-id="second"]').click();
  const name = page.locator('#properties [data-p="name"]');
  await expect(name).toBeVisible();
  await name.fill('UI 改名节点');
  await name.dispatchEvent('change');
  await expect(page.locator('#canvas .flow-node[data-id="second"]')).toContainText('UI 改名节点');
  await page.locator('#saveWorkflow').click();
  await expect.poll(async () => (await get(`/api/workflows/${wf}`)).nodes.find(n => n.id === 'second').name, { timeout: 20_000 }).toBe('UI 改名节点');
  const after = await get(`/api/workflows/${wf}`);
  expect(after.revision).toBeGreaterThan(before.revision);
  expect(errors).toEqual([]);
});

test('LOOP designer: all nodes stay in view when the AI assistant closes', async ({ page }) => {
  const wf = await createWorkflow('ui-designer-fit', [90, 425, 780].map((x, i) =>
    script(`step-${i+1}`, 'echo E2E', { position: { x, y: 200 } })));
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/#/flow/${encodeURIComponent(wf)}`);
  const palette = page.locator('#flowPalette');
  const assistant = page.locator('#aiOrchestrator');
  const nodes = page.locator('#nodes .flow-node');
  await expect(nodes).toHaveCount(3);
  const paletteWidth = () => palette.evaluate(el => Math.round(el.getBoundingClientRect().width));
  const nodesFit = () => nodes.evaluateAll(items => {
    const canvas = document.getElementById('canvas').getBoundingClientRect();
    const drawer = document.getElementById('aiOrchestrator');
    const right = drawer.hidden ? canvas.right : drawer.getBoundingClientRect().left;
    return items.every(node => {
      const rect = node.getBoundingClientRect();
      return rect.left >= canvas.left && rect.right <= right &&
        rect.top >= canvas.top && rect.bottom <= canvas.bottom;
    });
  });
  for (const reducedMotion of ['no-preference', 'reduce']) {
    await page.emulateMedia({ reducedMotion });
    await expect.poll(paletteWidth).toBe(256);
    await expect.poll(nodesFit).toBe(true);
    await page.locator('#openAIOrchestrator').click();
    await expect(assistant).toBeVisible();
    await expect.poll(paletteWidth).toBe(48);
    await expect.poll(nodesFit).toBe(true);
    await page.setViewportSize({ width: 1120, height: 820 });
    await expect.poll(nodesFit).toBe(true);
    await page.setViewportSize({ width: 1440, height: 900 });
    await expect.poll(paletteWidth).toBe(48);
    await expect.poll(nodesFit).toBe(true);
    await page.locator('#closeAIOrchestrator').click();
    await expect(assistant).toBeHidden();
    await expect.poll(paletteWidth).toBe(256);
    await expect.poll(nodesFit).toBe(true);
  }
});

test('LOOP designer: drag the failure outlet onto an upstream step to route rework', async ({ page }) => {
  const wf = await createWorkflow('ui-reject', [script('first', 'echo 1'), script('second', 'echo 2')]);
  const before = await get(`/api/workflows/${wf}`);
  const errors = watchErrors(page);
  await page.goto(`/#/flow/${encodeURIComponent(wf)}`);
  await expect(page.locator('#canvas .flow-node')).toHaveCount(2);
  const outlet = page.locator('#canvas .flow-node[data-id="second"] [data-outlet="reject"]');
  const from = await outlet.boundingBox();
  const to = await page.locator('#canvas .flow-node[data-id="first"]').boundingBox();
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 12 });
  await page.mouse.up();
  await expect(page.locator('#edges [data-reject-from="second"]')).toHaveCount(1);
  await page.locator('#saveWorkflow').click();
  await expect.poll(async () => (await get(`/api/workflows/${wf}`)).nodes.find(n => n.id === 'second').rejectTo, { timeout: 20_000 }).toBe('first');
  const after = await get(`/api/workflows/${wf}`);
  expect(after.nodes.find(n => n.id === 'second').onFailure).toBe('reject');
  expect(after.edges.map(e => [e.source, e.target])).toEqual(before.edges.map(e => [e.source, e.target]));
  expect(errors).toEqual([]);
});

test('LOOP designer: header controls keep one 32px row at narrow widths', async ({ page }) => {
  const wf = await createWorkflow('ui-header', [script('first', 'echo 1')]);
  const errors = watchErrors(page);
  await page.goto(`/#/flow/${encodeURIComponent(wf)}`);
  await expect(page.locator('#canvas .flow-node')).toHaveCount(1);
  for (const width of [1000, 820]) {
    await page.setViewportSize({ width, height: 800 });
    for (const id of ['#flowHistory', '#flowSettingsToggle', '#saveWorkflow', '#publishWorkflow']) {
      const box = await page.locator(id).boundingBox();
      expect(box, `${id} at ${width}px`).not.toBeNull();
      expect(Math.round(box.height), `${id} height at ${width}px`).toBe(32);
    }
    const tops = await Promise.all(['#flowSwitch', '#saveWorkflow', '#publishWorkflow'].map(async id => {
      const b = await page.locator(id).boundingBox();
      return b.y + b.height / 2;
    }));
    expect(Math.max(...tops) - Math.min(...tops), `header row at ${width}px`).toBeLessThan(16);
  }
  expect(errors).toEqual([]);
});

test('LOOP designer: the agent drawer shows name, role and on-failure in the first screen', async ({ page }) => {
  const agent = await createAgent('ui-drawer', '只用于界面测试');
  const wf = await createWorkflow('ui-drawer', [agentNode('worker', agent), script('after', 'echo 1')]);
  const errors = watchErrors(page);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`/#/flow/${encodeURIComponent(wf)}`);
  await expect(page.locator('#canvas .flow-node')).toHaveCount(2);
  await page.locator('#canvas .flow-node[data-id="worker"]').click();
  const body = await page.locator('#properties .fd-db').boundingBox();
  await expect(page.locator('#properties details[data-fold="gates"]')).not.toHaveAttribute('open', '');
  await expect(page.locator('#properties details[data-fold="adv"]')).not.toHaveAttribute('open', '');
  for (const sel of ['[data-p="name"]', '[data-p="agentId"]', '[data-fail="reject"]']) {
    const box = await page.locator(`#properties ${sel}`).boundingBox();
    expect(box, sel).not.toBeNull();
    expect(box.y + box.height, `${sel} in the first screen`).toBeLessThanOrEqual(body.y + body.height + 1);
  }
  expect(errors).toEqual([]);
});

test('LOOP designer: Auto layout stays clickable beside the step drawer', async ({ page }) => {
  const wf = await createWorkflow('ui-arrange-drawer', [script('first', 'echo 1'), script('second', 'echo 2')]);
  await page.setViewportSize({ width: 1060, height: 800 });
  await page.goto(`/#/flow/${encodeURIComponent(wf)}`);
  await page.locator('#nodes .flow-node[data-id="first"]').click();
  await expect(page.locator('#properties')).toHaveClass(/\bopen\b/);
  const arrange = page.locator('#canvasArrange');
  const toolbar = page.locator('#canvasToolbar');
  for (const width of [1060, 1080]) {
    await page.setViewportSize({ width, height: 800 });
    await expect.poll(() => toolbar.evaluate(el => {
      const canvas = el.parentElement.getBoundingClientRect();
      const drawer = document.getElementById('properties').getBoundingClientRect();
      return Math.abs(drawer.right - canvas.right) < 1 && el.getBoundingClientRect().right <= drawer.left;
    })).toBe(true);
    await arrange.click();
    await expect(page.locator('#flowToastMsg')).toContainText('已按依赖层级整理画布');
  }
});

// The reply to "让 AI 分析" must stay between the question and the alert while
// it streams and after it finishes; it used to stream below the alert and then
// jump above it, which read as "no answer".
test('chat: asking AI about a failed run keeps the reply above the run alert', async ({ page }) => {
  test.skip(!cfg.model, 'AGENTFLOW_E2E_MODEL=0');
  test.setTimeout(420_000);
  // A conversation that has never generated answers 404 to the generation
  // poll; the chat treats that as "nothing running".
  const errors = watchErrors(page, { allow: [/^HTTP 404 GET \/api\/assistant\/sessions\/[^/]+\/generation\?after=/] });
  const wf = await createWorkflow('chat-alert', [script('boom', 'exit 3', { name: '会失败的节点' })]);
  const run = await startRun(wf, 'chat run alert');
  await waitRun(run.id, r => r.status === 'failed', { timeoutMs: 180_000, label: 'run fails' });
  const sid = `chat-e2e${Date.now().toString(16)}`;
  track(`assistant session ${sid}`, () => del(`/api/assistant/sessions/${sid}`));
  await put(`/api/assistant/sessions/${sid}`, {
    id: sid, title: `E2E 运行提醒 ${cfg.runTag}`, projectId: cfg.projectId,
    messages: [
      { role: 'user', content: '帮我跑一下这个 LOOP' },
      { role: 'assistant', content: JSON.stringify({ drafts: [], message: `已启动运行 ${run.id}` }) },
    ],
  });
  await page.goto(`/chatbot/?session=${sid}&projectId=${cfg.projectId}`);
  const alert = page.locator('.message-column > .run-alerts');
  await expect(alert).toContainText('会失败的节点', { timeout: 60_000 });
  const tail = () => page.locator('.message-column').evaluate(col => [...col.children]
    .map(el => el.classList.contains('run-alerts') ? 'alert'
      : el.classList.contains('live') ? 'live'
      : el.classList.contains('user') ? 'user'
      : el.classList.contains('assistant') ? 'assistant' : '')
    .filter(Boolean).slice(-3).join(' > '));
  await alert.getByRole('button', { name: '让 AI 分析' }).click();
  await page.getByRole('button', { name: '发送消息' }).click();
  await expect.poll(tail).toBe('user > live > alert');
  await expect.poll(tail, { timeout: 300_000 }).toBe('user > assistant > alert');
  expect(errors).toEqual([]);
});

test('settings at ≤1000px: the drawer opens from the rail and closes once a page is picked', async ({ page }) => {
  await page.setViewportSize({ width: 820, height: 1000 });
  const drawerOpen = () => page.evaluate(() => document.body.classList.contains('sidebar-open'));
  // A deep link shows the page, not the navigation on top of it.
  await page.goto('/#/skills');
  await expect(page.locator('#pageTitle')).toHaveText('能力资产');
  expect(await drawerOpen()).toBe(false);
  // Coming into settings from the workbench offers the navigation…
  await page.evaluate(() => { location.hash = '#/collaboration'; });
  await expect(page.locator('#pageTitle')).toHaveText('AI 工作台');
  await page.locator('#railSettingsEntry').click();
  await expect.poll(drawerOpen).toBe(true);
  // …and picking a page closes it.
  await page.locator('.platform-sidebar .nav[data-view="runners"]').click();
  await expect(page.locator('#pageTitle')).toHaveText('执行机器');
  await expect.poll(drawerOpen).toBe(false);
  await expect(page.locator('#runnersView')).toBeVisible();
});
