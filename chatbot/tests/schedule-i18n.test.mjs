import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { URL as NodeURL } from 'node:url';
import { expect, test } from 'vitest';
import { JSDOM } from 'jsdom';

const code = readFileSync(new NodeURL('../../web/app/sync-schedule.js', import.meta.url), 'utf8');
function helpers(language) {
  const interval = code.slice(code.indexOf('function scheduleIntervalLabel('), code.indexOf('function scheduleJobKind('));
  const source = code.slice(code.indexOf('function scheduleSourceLabel('), code.indexOf('function scheduleIssueStatusValues('));
  return runInNewContext(`${interval}\n${source}\n({scheduleIntervalLabel, scheduleSourceLabel})`, {
    lfT: (zh, en) => language === 'en' ? en : zh,
  });
}

test('schedule timing and source labels follow the selected language', () => {
  const en = helpers('en');
  expect([86400, 172800, 3600, 7200, 60, 120, 1, 2, 0].map(en.scheduleIntervalLabel)).toEqual([
    'Daily', 'Every 2 days', 'Hourly', 'Every 2 hours', 'Every 1 minute', 'Every 2 minutes', 'Every 1 second', 'Every 2 seconds', '',
  ]);
  expect(en.scheduleSourceLabel({ source: 'gongfeng' })).toBe('Gongfeng only');
  expect(en.scheduleSourceLabel({ source: 'github' })).toBe('GitHub only');
  expect(en.scheduleSourceLabel({ source: '' })).toBe('All configured sources');
  const zh = helpers('zh');
  expect(zh.scheduleIntervalLabel(172800)).toBe('每 2 天');
  expect(zh.scheduleIntervalLabel(60)).toBe('每 1 分钟');
  expect(zh.scheduleSourceLabel({ source: 'gongfeng' })).toBe('只同步工蜂');
});

test('latest execution actions keep IDs and follow language', () => {
  const action = code.slice(code.indexOf('function scheduleLatestExecutionAction('), code.indexOf('function openScheduleLatestExecution('));
  for (const [language, expected] of [['en', 'View live execution ↗'], ['zh', '查看实时执行 ↗']]) {
    const fn = runInNewContext(`${action}\nscheduleLatestExecutionAction`, {
      lfT: (zh, en) => language === 'en' ? en : zh,
      scheduleJobRunning: job => job.lastStatus === 'running', knownTime: value => value ? new Date(value) : null,
    });
    const result = fn({ skipDispatch: true, lastStatus: 'running', lastSessionId: '保存', projectId: '项目' });
    expect(result.label).toBe(expected);
    expect(result.sessionId).toBe('保存');
    expect(result.projectId).toBe('项目');
  }
});

test('command catalog localizes built-in navigation and keeps Chinese search aliases', () => {
  const source = readFileSync(new NodeURL('../../web/app/access.js', import.meta.url), 'utf8');
  const catalog = source.slice(source.indexOf('function commandCatalog('), source.indexOf('let commandOpener'));
  for (const language of ['en', 'zh']) {
    const build = runInNewContext(`${catalog}\ncommandCatalog`, {
      lfT: (zh, en) => language === 'en' ? en : zh,
      state: { data: { projects: [], issues: [], runs: [], workflows: [], agents: [] } },
      $: () => null, sopRuns: () => [], openSOPWizard: () => {}, openNativeChatSearch: () => {},
    });
    const entries = build();
    const page = entries.find(x => x.aliases?.includes('访问密钥'));
    expect(page.title).toBe(language === 'en' ? 'Access keys' : '访问密钥');
    expect(page.kind).toBe('页面');
    expect(entries.find(x => x.workflowShortcut && x.kind === '操作').title).toBe(language === 'en' ? 'New LOOP' : '新建 LOOP');
  }
});

test('access key list translates controls while preserving external names', () => {
  const source = readFileSync(new NodeURL('../../web/app/access.js', import.meta.url), 'utf8');
  const setup = source.slice(source.indexOf('function renderAccessTokens('), source.indexOf('async function createPersonalToken('));
  for (const language of ['en', 'zh']) {
    const dom = new JSDOM('<div id="accessBody"></div>');
    const state = { currentUser: {}, accessTokensStatus: 'loaded', accessTokens: [{ id: 'key-1', name: '保存<script>', prefix: 'pre', createdAt: '2026-01-01' }] };
    const render = runInNewContext(`${setup}\nrenderAccessTokens`, {
      $: selector => dom.window.document.querySelector(selector), state, window: dom.window,
      lfT: (zh, en) => language === 'en' ? en : zh,
      escapeHTML: text => String(text).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('"', '&quot;'),
      huiIcon: () => '', relativeTime: () => '1 day ago', createPersonalToken: () => {}, revokePersonalToken: () => {},
    });
    render();
    const doc = dom.window.document;
    expect(doc.querySelector('#token-list-title').textContent).toBe(language === 'en' ? 'My access keys' : '我的访问密钥');
    expect(doc.querySelector('.token-row-main b').textContent).toBe('保存<script>');
    expect(doc.querySelector('script')).toBeNull();
    expect(doc.querySelector('[data-revoke-token]').dataset.revokeToken).toBe('key-1');
    expect(doc.querySelector('[name="expiresInDays"]').value).toBe('90');
    dom.window.close();
  }
});

test('access key setup translates visible instructions without altering the key', () => {
  const source = readFileSync(new NodeURL('../../web/app/access.js', import.meta.url), 'utf8');
  const setup = source.slice(source.indexOf('function accessTokenSetupHTML('), source.indexOf('function bindAccessTokenSetup('));
  for (const language of ['en', 'zh']) {
    const render = runInNewContext(`${setup}\naccessTokenSetupHTML`, {
      lfT: (zh, en) => language === 'en' ? en : zh,
      escapeHTML: text => String(text).replaceAll('&', '&amp;').replaceAll('<', '&lt;'), huiIcon: () => '',
    });
    const dom = new JSDOM(render('保存<&'));
    expect(dom.window.document.querySelector('h2').textContent).toBe(language === 'en' ? 'Connect to LoopForge MCP' : '连接 LoopForge 平台 MCP');
    expect(dom.window.document.querySelector('code').textContent).toBe('保存<&');
    expect(dom.window.document.querySelector('code').hasAttribute('data-i18n-skip')).toBe(true);
    expect(dom.window.document.querySelectorAll('input[name="token-client"]')).toHaveLength(4);
    dom.window.close();
  }
});

test('execution details translate labels and preserve agent and model data', () => {
  const source = readFileSync(new NodeURL('../../web/app/schedule-executions.js', import.meta.url), 'utf8');
  const usage = source.slice(source.indexOf('function scheduleExecUsageDetailHTML('), source.indexOf('function scheduleExecTimeLabel('));
  const detail = source.slice(source.indexOf('function scheduleExecDetailHTML('), source.indexOf('// Every row has the same'));
  const escapeHTML = text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
  for (const language of ['en', 'zh']) {
    const render = runInNewContext(`${usage}\n${detail}\nscheduleExecDetailHTML`, {
      lfT: (zh, en) => language === 'en' ? en : zh, escapeHTML, scheduleExecExpanded: new Set(),
      scheduleExecTokenLabel: x => String(x), scheduleExecUsageTotal: () => 10,
      scheduleExecTriggerLabel: () => 'Manual', scheduleExecTimeLabel: () => '2026/01/01',
      scheduleExecDurationLabel: () => '1s', scheduleExecIcon: () => '', knownTime: () => null,
    });
    const html = `<table><tbody>${render({ id: 'id', jobKind: 'assistant', status: 'running', model: '保存', usage: { inputTokens: 7, outputTokens: 3, cacheReadTokens: 0, cacheWriteTokens: 0 }, assistantMessage: '保存<script>' }, 'detail')}</tbody></table>`;
    const dom = new JSDOM(html);
    expect(dom.window.document.querySelector('dl').textContent).toContain(language === 'en' ? 'Total tokens' : 'Token 总量');
    expect(dom.window.document.querySelector('dl').textContent).toContain(language === 'en' ? 'In progress' : '进行中');
    expect(dom.window.document.querySelector('dd[data-i18n-skip]').textContent).toBe('保存');
    expect(dom.window.document.querySelector('pre').textContent).toBe('保存<script>');
    expect(dom.window.document.querySelector('script')).toBeNull();
    dom.window.close();
  }
});

test('execution engine options preserve external names and values', () => {
  const source = code.slice(code.indexOf('function paintScheduleEngines('), code.indexOf('function closeScheduleModelMenu('));
  for (const language of ['en', 'zh']) {
    const dom = new JSDOM('<select id="engine"></select>');
    const select = dom.window.document.querySelector('select');
    const paint = runInNewContext(`${source}\npaintScheduleEngines`, {
      $: selector => selector === '#scheduleEngine' ? select : { elements: { id: { value: 'editing' } } },
      lfT: (zh, en) => language === 'en' ? en : zh,
      Option: dom.window.Option, scheduleModelEngine: () => 'saved',
      scheduleModelCatalog: () => ({ engines: [{ id: 'saved', name: '保存', configured: false }] }),
      scheduleEngineModels: () => [],
    });
    paint('saved');
    expect(select.options[0].textContent).toBe(language === 'en' ? '保存 (credentials missing)' : '保存（缺少凭据）');
    expect(select.options[0].value).toBe('saved');
    expect(select.options[0].hasAttribute('data-i18n-data')).toBe(true);
    expect(select.options[0].disabled).toBe(true);
    dom.window.close();
  }
});

test('sync reports partial failure in both languages', async () => {
  const source = code.slice(code.indexOf('async function syncNow('), code.indexOf('async function saveSyncConfig('));
  for (const language of ['en', 'zh']) {
    const messages = [], button = {}, state = { data: { syncing: false, syncLogs: [] }, projectFilter: '' };
    let poll;
    const sync = runInNewContext(`${source}\nsyncNow`, {
      lfT: (zh, en) => language === 'en' ? en : zh,
      $: () => button, state, toast: text => messages.push(text), renderSync() {}, renderIssues() {},
      setInterval: fn => { poll = fn; return 1; }, clearInterval() {},
      api: async path => path === '/api/sync/status' ? { syncing: false, logs: [{ source: 'gongfeng', status: 'failed' }] } : [],
    });
    await sync();
    await poll();
    expect(messages.at(-1)).toBe(language === 'en' ? 'Sync partially failed: Gongfeng. See diagnostics.' : '同步未完全成功：工蜂，详见诊断');
    expect(state.data.syncing).toBe(false);
  }
});

test('session mode hints localize without changing the fixed-session link', () => {
  const source = code.slice(code.indexOf('function scheduleSessionModeHint('), code.indexOf('function fillScheduleJobForm('));
  const escapeHTML = text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
  for (const language of ['en', 'zh']) {
    const dom = new JSDOM('<div id="hint"></div><div id="keep"></div>');
    const form = { elements: { sessionMode: { value: 'fixed' } } };
    const nodes = { '#scheduleJobForm': form, '#scheduleSessionHint': dom.window.document.querySelector('#hint'), '#scheduleSessionKeepField': dom.window.document.querySelector('#keep') };
    const hint = runInNewContext(`${source}\nscheduleSessionModeHint`, {
      $: selector => nodes[selector], lfT: (zh, en) => language === 'en' ? en : zh,
      state: { projectFilter: 'project' }, escapeHTML,
      scheduleExecConversationURL: () => 'https://example.test/?chatSession=a&projectId=b',
    });
    hint({ sessionMode: 'fixed', fixedSessionId: 'session', projectId: 'project' });
    expect(nodes['#scheduleSessionHint'].textContent).toContain(language === 'en' ? 'Open current session' : '打开当前会话');
    expect(nodes['#scheduleSessionHint'].querySelector('a').getAttribute('href')).toBe('https://example.test/?chatSession=a&projectId=b');
    expect(nodes['#scheduleSessionKeepField'].hidden).toBe(true);
    form.elements.sessionMode.value = '';
    hint({});
    expect(nodes['#scheduleSessionHint'].textContent).toContain(language === 'en' ? 'separate session' : '各开一个会话');
    expect(nodes['#scheduleSessionKeepField'].hidden).toBe(false);
    dom.window.close();
  }
});

test('schedule form validates an empty AI task name in both languages', async () => {
  const source = code.slice(code.indexOf('async function saveScheduleJob('), code.indexOf('// Saving an AI job'));
  for (const language of ['en', 'zh']) {
    const messages = [];
    const value = value => ({ value });
    const f = { elements: {
      scheduleMode: value('interval'), jobKind: value('assistant'), id: value(''), name: value(''),
      workflowId: value(''), useIssueWorkflow: {}, maxDispatch: value(''), intervalSec: value('60'),
      assistantPrompt: value(''), assistantModel: value(''), timeoutMinutes: value(''),
    } };
    const save = runInNewContext(`${source}\nsaveScheduleJob`, {
      lfT: (zh, en) => language === 'en' ? en : zh, toast: text => messages.push(text),
      scheduleModalVersion: 1, state: { projectFilter: 'project' },
      notificationPayload: () => [], scheduleNotificationBindings: [], scheduleReferenceIdentities: () => [],
      scheduleAssistantReferences: [], scheduleSavedEnabled: () => true,
    });
    await save({ preventDefault() {}, currentTarget: f });
    expect(messages).toEqual([language === 'en' ? 'Enter a task name' : '请填写任务名称']);
  }
});

test('schedule results localize status while preserving backend error text', () => {
  const source = code.slice(code.indexOf('function scheduleJobOutcomeToast('), code.indexOf('function noteScheduleJobOutcomes('));
  for (const language of ['en', 'zh']) {
    const messages = [];
    const outcome = runInNewContext(`${source}\nscheduleJobOutcomeToast`, {
      lfT: (zh, en) => language === 'en' ? en : zh,
      toast: (...args) => messages.push(args),
    });
    outcome({ skipDispatch: true, lastStatus: 'failed', lastError: '保存 <external>' });
    outcome({ lastStatus: 'waiting' });
    outcome({ lastStatus: 'ok', lastPulled: 3, lastDispatched: 2 });
    expect(messages[0][0]).toBe(language === 'en' ? 'Failed: 保存 <external>' : '失败：保存 <external>');
    expect(messages[0][1]).toBe('err');
    expect(messages[1][0]).toContain(language === 'en' ? 'Waiting for baseline alignment' : '待对齐基线');
    expect(messages[2][0]).toContain(language === 'en' ? '3 candidates, 2 started' : '候选 3，启动 2');
  }
});

test('conflict blocks localize labels without translating or interpreting code', () => {
  const source = code.slice(code.indexOf('function conflictBlockHTML('), code.indexOf('function alignConflictPanelHTML('));
  const escapeHTML = text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
  for (const [language, heading, empty] of [['en', 'Conflict block 1', '(empty)'], ['zh', '冲突块 1', '（空）']]) {
    const render = runInNewContext(`${source}\nconflictBlockHTML`, { escapeHTML, lfT: (zh, en) => language === 'en' ? en : zh });
    const dom = new JSDOM(render({ file: '<路径>', ours: '保存<script>', theirs: '' }, 0));
    expect(dom.window.document.querySelector('.align-conflict-file').textContent).toContain(heading);
    expect(dom.window.document.querySelector('code').textContent).toBe('<路径>');
    expect(dom.window.document.querySelectorAll('pre')[0].textContent).toBe('保存<script>');
    expect(dom.window.document.querySelectorAll('pre')[1].textContent).toBe(empty);
    expect(dom.window.document.querySelector('script')).toBeNull();
    dom.window.close();
  }
});

test('dispatch blocker keeps repository and paths as data in both languages', () => {
  const source = code.slice(code.indexOf('function scheduleBlockerHTML('), code.indexOf('function renderScheduleJobs('));
  const escapeHTML = text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
  for (const [language, heading] of [['en', 'Automatic dispatch paused'], ['zh', '自动派发已暂停']]) {
    const render = runInNewContext(`${source}\nscheduleBlockerHTML`, {
      lfT: (zh, en) => language === 'en' ? en : zh, escapeHTML, relativeTime: () => '2 分钟前',
      findAlignRun: () => ({ status: 'waiting' }), conflictBlockHTML: () => '',
    });
    const dom = new JSDOM(render({ lastStatus: 'waiting', blockers: [{ repositoryName: '保存', defaultBranch: '<main>', since: 'now', conflictFiles: ['<file>'], alignRunId: 'run' }] }));
    expect(dom.window.document.querySelector('b').textContent).toBe(heading);
    expect(dom.window.document.querySelectorAll('[data-i18n-skip]')[0].textContent).toBe('保存');
    expect(dom.window.document.body.textContent).toContain('<main>');
    expect(dom.window.document.body.textContent).toContain('<file>');
    if (language === 'en') expect(dom.window.document.body.textContent).toContain('Paused 2 minutes ago');
    expect(dom.window.document.querySelector('main, file')).toBeNull();
    dom.window.close();
  }
});

test('baseline conflict panel localizes UI but not agent output', () => {
  const source = code.slice(code.indexOf('function alignConflictPanelHTML('), code.indexOf('async function realignBaseline('));
  const escapeHTML = text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
  for (const [language, heading] of [['en', 'Baseline conflict details'], ['zh', '基线冲突详情']]) {
    const render = runInNewContext(`${source}\nalignConflictPanelHTML`, {
      lfT: (zh, en) => language === 'en' ? en : zh, escapeHTML, findAlignBlocks: () => [], conflictBlockHTML: () => '',
    });
    const dom = new JSDOM(render({ id: 'one', status: 'waiting', nodes: { resolve: { output: '保存 <script>' } } }));
    expect(dom.window.document.querySelector('h3').textContent).toBe(heading);
    expect(dom.window.document.querySelector('pre[data-i18n-skip]').textContent).toBe('保存 <script>');
    expect(dom.window.document.querySelector('script')).toBeNull();
    dom.window.close();
  }
});

test('schedule switches and menus are bilingual and preserve names', () => {
  const switchSource = code.slice(code.indexOf('function scheduleEnabledSwitchHTML('), code.indexOf('async function toggleScheduleJobEnabled('));
  const menuSource = code.slice(code.indexOf('function scheduleRowMenuHTML('), code.indexOf('function closeScheduleRowMenus('));
  const escapeHTML = text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
  for (const [language, expected] of [['en', 'Execution history'], ['zh', '执行记录']]) {
    const context = { escapeHTML, lfT: (zh, en) => language === 'en' ? en : zh, sharedScheduleRowMenuItem: () => '' };
    const renderSwitch = runInNewContext(`${switchSource}\nscheduleEnabledSwitchHTML`, context);
    const renderMenu = runInNewContext(`${menuSource}\nscheduleRowMenuHTML`, context);
    const dom = new JSDOM(renderSwitch({ id: '1', name: '保存', enabled: true }) + renderMenu({ id: '1', name: '保存' }));
    expect(dom.window.document.querySelector('[data-schedule-history]').textContent).toBe(expected);
    expect(dom.window.document.querySelector('input').getAttribute('aria-label')).toContain('保存');
    expect(dom.window.document.querySelector('[data-schedule-enabled-label]').textContent).toBe(language === 'en' ? 'Enabled' : '已启用');
    dom.window.close();
  }
});

test('schedule status labels localize known values and keep unknown values', () => {
  const source = code.slice(code.indexOf('function scheduleIssueStatusLabel('), code.indexOf('function scheduleJobTimingLabel('));
  const issueStatusLabel = value => ({ todo: '待处理' }[value] || value);
  for (const [language, expected] of [['en', 'To do'], ['zh', '待处理']]) {
    const label = runInNewContext(`${source}\nscheduleIssueStatusLabel`, { issueStatusLabel, lfT: (zh, en) => language === 'en' ? en : zh });
    expect(label('todo')).toBe(expected);
    expect(label('自定义')).toBe('自定义');
  }
});

test('dispatch configuration localizes controls and escapes dynamic status values', () => {
  const source = code.slice(code.indexOf('function renderScheduleJobList('), code.indexOf('async function saveScheduleJob('));
  for (const language of ['en', 'zh']) {
    const dom = new JSDOM('<div id="list"></div>');
    const list = dom.window.document.querySelector('#list');
    const escapeHTML = text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
    const render = runInNewContext(`${source}\nrenderScheduleJobList`, {
      document: dom.window.document, window: dom.window, escapeHTML, lfT: (zh, en) => language === 'en' ? en : zh,
      knownTime: () => null, scheduleJobTimingLabel: () => 'Hourly', scheduleSourceLabel: () => 'GitHub',
      scheduleIssueStatusValues: () => ['<custom>'], scheduleIssueStatusLabel: value => value,
      scheduleJobStatusText: () => '', scheduleNextRunSuffix: () => '', scheduleJobTraceActionsHTML: () => '',
      scheduleJobRunning: () => false, scheduleBlockerHTML: () => '', bindSharedScheduleRowActions: () => {},
      bindScheduleJobTraceActions: () => {}, bindScheduleRowMenus: () => {},
    });
    render(list, [{ id: 'dispatch', enabled: true }], 'dispatch', true);
    expect(list.textContent).toContain(language === 'en' ? 'Enabled' : '已启用');
    expect(list.textContent).toContain('<custom>');
    expect(list.querySelector('custom')).toBeNull();
    expect(list.querySelector('[data-run-schedule]').textContent).toBe(language === 'en' ? 'Run now' : '立即运行');
    dom.window.close();
  }
});

test('scheduled task rows localize labels and preserve task names', () => {
  const dom = new JSDOM('<div id="list"></div>');
  const list = dom.window.document.querySelector('#list');
  const source = code.slice(code.indexOf('function renderScheduleJobList('), code.indexOf('async function saveScheduleJob('));
  const escapeHTML = text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
  const context = {
    document: dom.window.document, window: {}, lfT: (_zh, en) => en, escapeHTML,
    scheduleJobGroups: jobs => jobs.map(job => ({ jobs: [job] })), scheduleJobRunning: () => false,
    scheduleUserTextHTML: text => `<span data-i18n-skip>${escapeHTML(text)}</span>`,
    scheduleJobTimingLabel: () => 'Hourly', scheduleJobStatusText: () => '', scheduleNextRunSuffix: () => '',
    scheduleLatestExecutionAction: () => null, sharedScheduleRowInfo: () => '', sharedScheduleRowAction: () => '',
    scheduleEnabledSwitchHTML: () => '', scheduleRowMenuHTML: () => '',
    bindSharedScheduleRowActions: () => {}, bindScheduleJobTraceActions: () => {}, bindScheduleRowMenus: () => {},
  };
  const render = runInNewContext(`${source}\nrenderScheduleJobList`, context);
  render(list, [{ id: '1', name: '保存', skipDispatch: true, sessionMode: 'fixed' }], 'assistant', true);
  expect(list.querySelector('.schedule-job-main').title).toBe('Edit AI scheduled task');
  expect(list.querySelector('[data-i18n-skip]').textContent).toBe('保存');
  expect(list.textContent).toContain('Same session');
  expect(list.textContent).toContain('Not yet run');
  expect(list.querySelector('[data-run-schedule]').textContent).toBe('Run now');
  dom.window.close();
});

test('grouped schedule summary is bilingual and preserves user names and timing', () => {
  const source = code.slice(code.indexOf('function scheduleJobGroupHTML('), code.indexOf('function renderScheduleJobList('));
  for (const [language, expected] of [['en', '1/2 enabled'], ['zh', '已启用 1/2']]) {
    const render = runInNewContext(`${source}\nscheduleJobGroupHTML`, {
      scheduleGroupExpanded: new Set(), scheduleJobRunning: job => job.lastStatus === 'running',
      sharedScheduleAvailableUpdate: () => false, scheduleJobTimingLabel: job => job.cron,
      knownTime: () => null, lfT: (zh, en) => language === 'en' ? en : zh,
      escapeHTML: text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;'),
    });
    const html = render({ key: 'group', name: '保存', jobs: [{ id: '1', enabled: true, cron: '0 0 * * *' }, { id: '2', cron: '0 0 * * *' }] }, () => '');
    const dom = new JSDOM(html);
    expect(dom.window.document.querySelector('.schedule-job-group-name').textContent).toBe('保存');
    expect(dom.window.document.querySelector('.schedule-job-group-text > span[data-i18n-skip]').textContent).toContain(expected);
    expect(dom.window.document.body.textContent).toContain('0 0 * * *');
    dom.window.close();
  }
});

test('latest execution panel localizes controls without translating agent content', () => {
  const dom = new JSDOM('<div id="scheduleLatestExecBar"></div>');
  const host = dom.window.document.querySelector('#scheduleLatestExecBar');
  const render = code.slice(code.indexOf('function renderScheduleLatestExecBar('), code.indexOf('function scheduleJobStatusText('));
  const form = { elements: { jobKind: { value: 'assistant' } } };
  const context = {
    $: selector => selector === '#scheduleLatestExecBar' ? host : form,
    state: { data: { schedulerEnabled: true } }, window: {},
    lfT: (_zh, en) => en, scheduleJobRunning: job => job.lastStatus === 'running',
    scheduleLatestExecutionAction: () => null, scheduleNextRunHTML: () => '', knownTime: () => null,
    escapeHTML: text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;'),
  };
  const fn = runInNewContext(`${render}\nrenderScheduleLatestExecBar`, context);
  fn(null);
  expect(host.textContent).toContain('Not yet executed');
  fn({ id: 'one', lastStatus: 'success', lastAssistantMessage: '保存 <script>' });
  expect(host.textContent).toContain('Run once now');
  expect(host.querySelector('[data-i18n-skip]').textContent).toBe('保存 <script>');
  expect(host.querySelector('script')).toBeNull();
  dom.window.close();
});

test('sync status labels are localized while log data remains untouched and escaped', () => {
  const ids = ['syncBadge','issueHeadingMore','syncPanelSummary','syncGongfengRepos','syncPanelConfig','syncGongfengURL','syncTAPDWorkspace','syncTAPDIteration','syncTAPDURL','syncInterval','syncAutoEnabled','syncAutoEnabledInline','syncPushIssue','syncNowBtn','syncLogList'];
  const dom = new JSDOM(ids.map(id => `<div id="${id}"></div>`).join(''));
  const { document } = dom.window;
  const log = { source: 'github', status: 'failed', direction: 'pull', startedAt: new Date().toISOString(), message: '保存 <script>' };
  const context = {
    document, $: s => document.querySelector(s), state: { data: { syncLogs: [log], repositories: [{ id: 'r', projectId: 'p', provider: 'github', name: '保存' }], issues: [{ id: 'i"<', projectId: 'p', repositoryId: 'r', title: '保存' }] }, projectFilter: 'p', authRequired: false },
    lfT: (_zh, en) => en, knownTime: value => value ? new Date(value) : null,
    currentProject: () => ({ name: '保存', defaultRepositoryId: 'r' }), renderScheduleJobs: () => {},
    escapeHTML: text => String(text ?? '').replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;'),
  };
  const render = code.slice(code.indexOf('function renderSync(){'), code.indexOf('function scheduleJobRunning('));
  runInNewContext(`${render}\nrenderSync()`, context);
  expect(document.querySelector('#syncBadge').textContent).toBe('Sync failed');
  expect(document.querySelector('#syncNowBtn').textContent).toBe('⟳ Sync now');
  expect(document.querySelector('.sync-log-direction').textContent).toBe('Pull');
  expect(document.querySelector('.sync-log-message').textContent).toBe('保存 <script>');
  expect(document.querySelector('.sync-log-message').hasAttribute('data-i18n-data')).toBe(true);
  expect(document.querySelector('#syncLogList script')).toBeNull();
  expect(document.querySelector('.sync-error-detail [data-i18n-data]').textContent).toBe('保存 <script>');
  expect(document.querySelector('.sync-repo-head').textContent).toBe('GitHub repositories for 保存');
  expect(document.querySelector('.sync-repo-head [data-i18n-data]').textContent).toBe('保存');
  expect(document.querySelector('.sync-repo-item b[data-i18n-data]').textContent).toBe('保存');
  const option = document.querySelector('#syncPushIssue option');
  expect(option.textContent).toBe('保存 · 保存');
  expect(option.value).toBe('i"<');
  expect(option.hasAttribute('data-i18n-data')).toBe(true);
  dom.window.close();
});
