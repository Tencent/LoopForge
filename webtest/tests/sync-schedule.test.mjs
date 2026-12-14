import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle, chooseOption } from '../lib/load-app.mjs';

test('schedule helpers and job list describe timing, status, blockers, and project scope', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.runs=[{id:'align-1',status:'waiting',nodes:{resolve:{output:'resolved package.json'}}}];
    state.data.scheduleJobs=[
      {id:'job-dispatch',projectId:'project-1',name:'Hourly dispatch',intervalSec:3600,enabled:true,maxDispatch:4,source:'gongfeng',issueStatuses:['todo','blocked'],lastStatus:'waiting',lastError:'基线冲突',blockers:[{repositoryName:'atlas-web',defaultBranch:'main',integrateBranch:'develop',since:'2026-10-30T08:00:00Z',alignRunId:'align-1',conflictFiles:['package.json'],conflictBlocks:[{file:'package.json',ours:'"a": 1',theirs:'"a": 2'}]}]},
      {id:'job-ai',projectId:'project-1',name:'Daily summary',cron:'0 9 * * 1-5',skipDispatch:true,assistantPrompt:'summarize',enabled:true,lastStatus:'running',lastRunAt:'2026-10-30T08:00:00Z'},
      {id:'other',projectId:'other-project',name:'Hidden',intervalSec:60,enabled:true}
    ];
    state.data.schedulerEnabled=true;
    renderScheduleJobs();
  `);
  const text = app.document.querySelector('#scheduleJobList').textContent;
  assert.match(text, /每小时|只同步工蜂|待对齐基线/);
  assert.match(text, /package\.json|集成分支侧|默认分支侧|一键重新对齐/);
  assert.doesNotMatch(text, /Daily summary/);
  assert.match(app.document.querySelector('#aiScheduleJobList').textContent, /Daily summary.*运行中/s);
  assert.doesNotMatch(app.document.querySelector('#aiScheduleJobList').textContent, /Hourly dispatch|Hidden/);
  assert.doesNotMatch(text, /Hidden/);
  assert.equal(app.document.querySelector('#scheduleJobCount').textContent, '已启用');
  assert.equal(app.evaluate(`scheduleIntervalLabel(172800)`), '每 2 天');
  assert.equal(app.evaluate(`scheduleIntervalLabel(120)`), '每 2 分钟');
  assert.equal(app.evaluate(`scheduleJobTimingLabel({cron:'0 8 * * *'})`), '0 8 * * *');
  assert.equal(app.evaluate(`scheduleSourceLabel({source:'tapd'})`), '只同步 TAPD');
  assert.equal(JSON.stringify(app.evaluate(`scheduleIssueStatusValues({id:'old'})`)), JSON.stringify(['backlog', 'todo', 'in_progress', 'in_review', 'blocked']));
  assert.match(app.evaluate(`alignConflictPanelHTML(state.data.runs[0])`), /resolved package\.json|让 Agent 重新对齐/);
});

test('AI jobs with the same name fold into a collapsed group that keeps its expanded state', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.schedulerEnabled=true;
    state.data.scheduleJobs=[
      {id:'a1',projectId:'project-1',name:'巡检',skipDispatch:true,assistantPrompt:'x',enabled:true,intervalSec:3600,lastStatus:'running',lastRunAt:'2026-11-20T08:00:00Z'},
      {id:'solo',projectId:'project-1',name:'日报',skipDispatch:true,assistantPrompt:'y',enabled:true,cron:'0 9 * * *'},
      {id:'a2',projectId:'project-1',name:' 巡检 ',skipDispatch:true,assistantPrompt:'x',enabled:false,cron:'0 8 * * *',lastStatus:'failed',lastRunAt:'2026-11-21T08:00:00Z'},
      {id:'a3',projectId:'project-1',name:'巡检',skipDispatch:true,assistantPrompt:'x',enabled:true,intervalSec:3600}
    ];
    renderScheduleJobs();
  `);
  const list = app.document.querySelector('#aiScheduleJobList');
  const groups = list.querySelectorAll('.schedule-job-group');
  assert.equal(groups.length, 1);
  assert.equal(list.children[0], groups[0]);
  assert.ok(list.children[1].querySelector('[data-edit-schedule="solo"]'));
  let head = groups[0].querySelector('[data-schedule-group]');
  assert.equal(head.getAttribute('aria-expanded'), 'false');
  assert.match(head.textContent, /巡检.*3 个/s);
  assert.match(head.textContent, /每小时、0 8 \* \* \* · 已启用 2\/3 · 1 个运行中 · 1 个失败/);
  assert.ok(groups[0].classList.contains('is-running'));
  assert.equal(groups[0].querySelector('.schedule-job-group-body').hidden, true);

  head.focus();
  head.click();
  head = list.querySelector('[data-schedule-group]');
  assert.equal(head.getAttribute('aria-expanded'), 'true');
  assert.equal(app.document.activeElement, head);
  assert.deepEqual([...list.querySelectorAll('.schedule-job-group-body .schedule-job-main')].map(b => b.dataset.editSchedule), ['a1', 'a2', 'a3']);

  app.evaluate('renderScheduleJobs()');
  assert.equal(list.querySelector('[data-schedule-group]').getAttribute('aria-expanded'), 'true');
  list.querySelector('[data-schedule-group]').click();
  assert.equal(list.querySelector('.schedule-job-group-body').hidden, true);
});

test('collapsed AI groups show only subscriptions with an available newer version', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const jobs = [1, 2, 3, 4].map(version => ({
    id: `subscription-${version}`, projectId: 'project-1', name: '巡检', skipDispatch: true,
    sharedTaskId: 'shared-check', sharedTaskVersion: version, enabled: true, intervalSec: 3600,
  }));
  jobs.push({ ...jobs[0], id: 'unavailable', sharedTaskId: 'missing' });
  jobs.push({ ...jobs[0], id: 'standalone', sharedTaskId: '' });
  app.evaluate(`state.data.scheduleJobs=${JSON.stringify(jobs)};renderScheduleJobs()`);
  const list = app.document.querySelector('#aiScheduleJobList');
  assert.doesNotMatch(list.querySelector('[data-schedule-group]').textContent, /待升级/);

  app.evaluate(`sharedScheduleCatalog=[{id:'shared-check',version:3}];renderScheduleJobs()`);
  let head = list.querySelector('[data-schedule-group]');
  assert.equal(head.getAttribute('aria-expanded'), 'false');
  assert.match(head.textContent, /2 个待升级/);
  head.click();
  assert.deepEqual([...list.querySelectorAll('.schedule-job-row > [data-shared-versions]')].map(b => b.dataset.sharedVersions), ['subscription-1', 'subscription-2']);

  app.evaluate(`state.data.scheduleJobs.forEach(j=>{if(j.sharedTaskId==='shared-check'&&j.sharedTaskVersion<3)j.sharedTaskVersion=3});renderScheduleJobs()`);
  head = list.querySelector('[data-schedule-group]');
  assert.doesNotMatch(head.textContent, /待升级/);
  assert.equal(list.querySelector('.schedule-job-row > [data-shared-versions]'), null);
});

test('AI groups with line breaks and HTML characters can expand and retain focus across renders', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const names = ['Ops\rDaily', 'Ops\nDaily', 'Ops/"<Daily>'];
  const jobs = names.flatMap((name, group) => [0, 1].map(index => ({
    id: `group-${group}-${index}`, projectId: 'project-1', name, skipDispatch: true,
    assistantPrompt: 'check', enabled: true, intervalSec: 3600,
  })));
  app.evaluate(`state.data.scheduleJobs=${JSON.stringify(jobs)};renderScheduleJobs()`);
  const list = app.document.querySelector('#aiScheduleJobList');
  assert.equal(list.querySelectorAll('.schedule-job-group').length, names.length);
  for (let group = 0; group < names.length; group++) {
    let head = list.querySelectorAll('[data-schedule-group]')[group];
    head.focus();
    head.click();
    app.evaluate('renderScheduleJobs()');
    head = list.querySelectorAll('[data-schedule-group]')[group];
    assert.equal(head.getAttribute('aria-expanded'), 'true');
    assert.equal(app.document.activeElement, head);
    const body = app.document.getElementById(head.getAttribute('aria-controls'));
    assert.equal(body.hidden, false);
    assert.deepEqual([...body.querySelectorAll('[data-run-schedule]')].map(b => b.dataset.runSchedule), [`group-${group}-0`, `group-${group}-1`]);
    head.click();
    assert.equal(list.querySelectorAll('[data-schedule-group]')[group].getAttribute('aria-expanded'), 'false');
  }
});

test('schedule form switches job kind and timing and sends validated assistant and dispatch payloads', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.post('/api/schedule-jobs', call => ({ ...call.body, id: call.body.skipDispatch ? 'new-ai' : 'new-dispatch', lastStatus: '' }));
  app.evaluate(`(() => {
    state.data.scheduleJobs=[];
    fillScheduleJobForm({});
    const f=$('#scheduleJobForm');
    f.elements.jobKind.value='assistant';syncScheduleJobKind();
    f.elements.scheduleMode.value='cron';syncScheduleJobTiming();
  })()`);
  const form = app.document.querySelector('#scheduleJobForm');
  assert.equal(form.elements.timeoutMinutes.placeholder, '30');
  assert.equal(form.elements.timeoutMinutes.disabled, false);
  assert.equal(form.elements.workflowId.required, false);
  assert.equal(form.elements.assistantPrompt.required, true);
  assert.equal(form.elements.intervalSec.hidden, true);
  assert.equal(form.elements.cron.hidden, false);
  assert.match(form.querySelector('[data-schedule-hint]').textContent, /分、时、日、月、周/);

  form.elements.name.value = 'Morning summary';
  form.elements.assistantPrompt.value = 'Summarize failures';
  form.elements.assistantModel.value = 'glm-test';
  form.elements.cron.value = '0 9 * * 1-5';
  form.elements.timeoutMinutes.value = '241';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  assert.equal(app.router.calls.some(c => c.method === 'POST' && c.path === '/api/schedule-jobs'), false);
  form.elements.timeoutMinutes.value = '75';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const aiCall = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/schedule-jobs');
  assert.equal(aiCall.body.skipDispatch, true);
  assert.equal(aiCall.body.assistantPrompt, 'Summarize failures');
  assert.equal(aiCall.body.cron, '0 9 * * 1-5');
  assert.equal(aiCall.body.workflowId, '');
  assert.equal(aiCall.body.timeoutMinutes, 75);
  app.evaluate(`fillScheduleJobForm(state.data.scheduleJobs.find(j => j.id==='new-ai'))`);
  assert.equal(form.elements.timeoutMinutes.value, '75');

  app.evaluate(`(() => {
    fillScheduleJobForm({});
    const f=$('#scheduleJobForm');
    f.elements.name.value='Every hour';
    f.elements.jobKind.value='dispatch';syncScheduleJobKind();
    f.elements.scheduleMode.value='interval';syncScheduleJobTiming();
    f.elements.intervalSec.value='3600';
    f.elements.workflowId.value='flow-1';
    f.elements.maxDispatch.value='3';
    [...f.querySelectorAll('[name="issueStatus"]')].forEach(x=>x.checked=x.value==='todo');
  })()`);
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const calls = app.router.calls.filter(c => c.method === 'POST' && c.path === '/api/schedule-jobs');
  assert.equal(calls.length, 2);
  assert.equal(calls[1].body.skipDispatch, false);
  assert.equal(calls[1].body.intervalSec, 3600);
  assert.deepEqual(calls[1].body.issueStatuses, ['todo']);
  assert.equal(calls[1].body.maxDispatch, 3);
  assert.equal(form.elements.timeoutMinutes.disabled, true);
  assert.equal(calls[1].body.timeoutMinutes, undefined);
  assert.match(app.document.querySelector('#scheduleJobList').textContent, /每小时/);
});

test('an AI job is started and stopped from its row, not the editor', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  let fail = false;
  app.router.post('/api/schedule-jobs/job-ai/enabled', call => (fail ? { status: 403, body: { error: '没有该项目的定时任务访问权限' } } : { ...app.evaluate('state.data.scheduleJobs[0]'), enabled: call.body.enabled }));
  app.router.put('/api/schedule-jobs', call => ({ ...call.body }));
  app.router.get('/api/schedule-jobs', () => app.evaluate('state.data.scheduleJobs'));
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.schedulerEnabled=true;
    state.data.scheduleJobs=[{id:'job-ai',projectId:'project-1',name:'巡检',skipDispatch:true,assistantPrompt:'x',enabled:true,intervalSec:3600}];
    renderScheduleJobs();
  `);
  const list = app.document.querySelector('#aiScheduleJobList');
  let toggle = list.querySelector('[data-toggle-schedule="job-ai"]');
  assert.equal(toggle.getAttribute('role'), 'switch');
  assert.equal(toggle.checked, true);
  assert.match(toggle.closest('label').textContent, /已启用/);
  toggle.checked = false;
  toggle.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(4);
  const call = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/schedule-jobs/job-ai/enabled');
  assert.deepEqual(call.body, { enabled: false });
  assert.equal(app.evaluate('state.data.scheduleJobs[0].enabled'), false);
  toggle = list.querySelector('[data-toggle-schedule="job-ai"]');
  assert.equal(toggle.checked, false);
  assert.match(toggle.closest('label').textContent, /已停用/);
  assert.ok(list.querySelector('.schedule-job-item.is-paused'));

  // A refused toggle snaps back.
  fail = true;
  toggle.checked = true;
  toggle.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(4);
  assert.equal(list.querySelector('[data-toggle-schedule="job-ai"]').checked, false);

  // The editor no longer offers the switch, and saving keeps the row's state.
  app.evaluate(`openScheduleJobModal('assistant',state.data.scheduleJobs[0])`);
  await settle(4);
  const form = app.document.querySelector('#scheduleJobForm');
  assert.equal(form.elements.enabled.closest('label').hidden, true);
  form.elements.enabled.checked = true;
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const save = app.router.calls.find(c => c.method === 'PUT' && c.path === '/api/schedule-jobs');
  assert.equal(save.body.enabled, false);
  app.evaluate(`fillScheduleJobForm({});const f=$('#scheduleJobForm');f.elements.jobKind.value='dispatch';syncScheduleJobKind();`);
  assert.equal(form.elements.enabled.closest('label').hidden, false, 'the trigger config keeps its switch');
});

test('AI job rows keep 立即运行 visible and move the rest into a ⋯ menu', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.schedulerEnabled=true;
    state.data.scheduleJobs=[{id:'job-ai',projectId:'project-1',name:'巡检',skipDispatch:true,assistantPrompt:'x',enabled:true,intervalSec:3600,sessionMode:'fixed',fixedSessionId:'chat-pinned'}];
    window.__history=[];openScheduleExecutions=(id)=>{window.__history.push(id)};
    renderScheduleJobs();
  `);
  const list = app.document.querySelector('#aiScheduleJobList');
  const row = list.querySelector('.schedule-job-row');
  const visible = [...row.querySelectorAll(':scope > button')].map(b => b.textContent.trim());
  assert.deepEqual(visible, [visible[0], '立即运行'], 'only the row main and 立即运行 stay as row buttons');
  assert.match(row.textContent, /同一会话/);
  const trigger = row.querySelector('[data-schedule-menu="job-ai"]');
  const menu = row.querySelector('.schedule-row-menu');
  assert.equal(menu.hidden, true);
  trigger.click();
  assert.equal(menu.hidden, false);
  assert.equal(trigger.getAttribute('aria-expanded'), 'true');
  assert.deepEqual([...menu.querySelectorAll('[role="menuitem"]')].map(b => b.textContent.trim()), ['编辑', '执行记录', '发布共享', '删除']);
  assert.equal(app.document.activeElement, menu.querySelector('[data-edit-schedule]'));
  menu.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
  assert.equal(app.document.activeElement, menu.querySelector('[data-schedule-history]'));

  // A poll re-render keeps the menu open.
  app.evaluate('renderScheduleJobs()');
  const reopened = list.querySelector('.schedule-row-menu');
  assert.equal(reopened.hidden, false);
  reopened.querySelector('[data-schedule-history]').click();
  assert.equal(app.evaluate('JSON.stringify(window.__history)'), JSON.stringify(['job-ai']));
  assert.equal(reopened.hidden, true, 'choosing an item closes the menu');

  list.querySelector('[data-schedule-menu]').click();
  app.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  assert.equal(list.querySelector('.schedule-row-menu').hidden, true);
  assert.equal(app.document.activeElement, list.querySelector('[data-schedule-menu]'));
});

test('an AI job can keep running in one conversation', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.put('/api/schedule-jobs', call => ({ ...call.body }));
  app.evaluate(`(() => {
    state.projectFilter='project-1';
    state.data.scheduleJobs=[];
    fillScheduleJobForm({});
    const f=$('#scheduleJobForm');
    f.elements.jobKind.value='assistant';syncScheduleJobKind();
  })()`);
  const form = app.document.querySelector('#scheduleJobForm');
  const hint = app.document.querySelector('#scheduleSessionHint');
  assert.equal(form.elements.sessionMode.value, '', 'new jobs open a conversation per execution');
  assert.match(hint.textContent, /每次执行各开一个会话/);
  form.elements.sessionMode.value = 'fixed';
  form.elements.sessionMode.dispatchEvent(new app.window.Event('change'));
  assert.match(hint.textContent, /首次执行时创建/);

  app.evaluate(`fillScheduleJobForm({id:'job-ai',projectId:'project-1',name:'巡检',skipDispatch:true,assistantPrompt:'x',intervalSec:3600,enabled:true,sessionMode:'fixed',fixedSessionId:'chat-pinned'})`);
  assert.equal(form.elements.sessionMode.value, 'fixed');
  const link = hint.querySelector('[data-open-fixed-session]');
  assert.ok(link, 'a pinned conversation can be opened from the form');
  assert.equal(new URL(link.href).searchParams.get('chatSession'), 'chat-pinned');
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const call = app.router.calls.find(c => c.method === 'PUT' && c.path === '/api/schedule-jobs');
  assert.equal(call.body.sessionMode, 'fixed');
});

test('a job that opens a conversation per execution chooses how many to keep', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.put('/api/schedule-jobs', call => ({ ...call.body }));
  app.evaluate(`(() => {
    state.projectFilter='project-1';
    state.data.scheduleJobs=[];
    fillScheduleJobForm({});
    const f=$('#scheduleJobForm');
    f.elements.jobKind.value='assistant';syncScheduleJobKind();
  })()`);
  const form = app.document.querySelector('#scheduleJobForm');
  const field = app.document.querySelector('#scheduleSessionKeepField');
  assert.deepEqual([...form.elements.sessionKeep.options].map(o => o.textContent), ['最近 10 个', '最近 50 个', '最近 100 个', '不限']);
  assert.equal(form.elements.sessionKeep.value, '50', 'new jobs keep 50 by default');
  assert.equal(field.hidden, false);
  form.elements.sessionMode.value = 'fixed';
  form.elements.sessionMode.dispatchEvent(new app.window.Event('change'));
  assert.equal(field.hidden, true, 'a fixed conversation has nothing to keep');
  form.elements.sessionMode.value = '';
  form.elements.sessionMode.dispatchEvent(new app.window.Event('change'));
  assert.equal(field.hidden, false);

  app.evaluate(`fillScheduleJobForm({id:'job-ai',projectId:'project-1',name:'巡检',skipDispatch:true,assistantPrompt:'x',intervalSec:300,enabled:true,sessionKeep:-1})`);
  assert.equal(form.elements.sessionKeep.value, '-1');
  app.evaluate(`fillScheduleJobForm({id:'job-ai',projectId:'project-1',name:'巡检',skipDispatch:true,assistantPrompt:'x',intervalSec:300,enabled:true})`);
  assert.equal(form.elements.sessionKeep.value, '50', 'a job saved before the setting shows the default');
  form.elements.sessionKeep.value = '10';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const call = app.router.calls.find(c => c.method === 'PUT' && c.path === '/api/schedule-jobs');
  assert.equal(call.body.sessionKeep, 10);
});

test('an AI job runs with the saver\'s key without asking whose key to use', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const missing = '你还没有配置 CodeBuddy API Key，平台也没有配置共享 Key，定时任务无法执行';
  let reject = true;
  app.router.post('/api/schedule-jobs', call => reject ? { status: 400, body: { error: missing } } : ({ ...call.body, id: 'new-ai', runAsUserId: 7, runAsName: 'alice' }));
  app.evaluate(`(() => {
    state.currentUser={id:7,loginName:'alice',isGuest:false};
    state.projectFilter='project-1';
    state.data.scheduleJobs=[];
    fillScheduleJobForm({});
    const f=$('#scheduleJobForm');
    f.elements.jobKind.value='assistant';syncScheduleJobKind();
  })()`);
  const form = app.document.querySelector('#scheduleJobForm');
  assert.equal(form.elements.runAs, undefined, 'there is no run-as picker');
  assert.equal(app.document.querySelector('#scheduleRunAsHint'), null);
  assert.match(app.document.querySelector('#scheduleModalHint').textContent, /保存人的身份/);
  form.elements.name.value = 'Mine';
  form.elements.assistantPrompt.value = 'check';
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const messages = [...app.document.querySelectorAll('.toast-item-msg')].map(x => x.textContent).join('|');
  assert.match(messages, /平台也没有配置共享 Key/, 'a saver with no key and no shared key is told why');
  assert.equal(app.evaluate(`state.data.scheduleJobs.length`), 0);

  reject = false;
  form.dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const call = app.router.calls.filter(c => c.method === 'POST' && c.path === '/api/schedule-jobs').at(-1);
  assert.ok(!('runAs' in call.body), 'the binding is decided by the server');
  const row = app.document.querySelector('#aiScheduleJobList').textContent;
  assert.match(row, /Mine/);
  assert.doesNotMatch(row, /的 Key/, 'the row no longer says whose key runs the job');
});

test('running a schedule job updates the UI immediately and persists the server outcome', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`state.data.scheduleJobs=[{id:'job-1',projectId:'project-1',name:'Manual job',intervalSec:3600,enabled:true,lastStatus:''}];renderScheduleJobs()`);
  app.router.post('/api/schedule-jobs/job-1/run', { id: 'job-1', projectId: 'project-1', name: 'Manual job', intervalSec: 3600, enabled: true, lastStatus: 'succeeded', lastRunAt: '2026-10-31T03:00:00Z', lastPulled: 4, lastDispatched: 2 });
  await app.evaluate(`runScheduleJob('job-1')`);
  const call = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/schedule-jobs/job-1/run');
  assert.deepEqual(call.body, {});
  assert.equal(app.evaluate(`state.data.scheduleJobs[0].lastStatus`), 'succeeded');
  assert.match(app.document.querySelector('#scheduleJobList').textContent, /候选 4|启动 2/);
  app.evaluate(`
    scheduleJobOutcomeToast({skipDispatch:true,lastStatus:'failed',lastError:'model unavailable'});
    scheduleJobOutcomeToast({lastStatus:'waiting',lastError:'merge main'});
    scheduleJobOutcomeToast({lastStatus:'failed',lastError:'sync failed'});
    scheduleJobOutcomeToast({lastStatus:'succeeded',lastPulled:5,lastDispatched:3});
  `);
  const messages = [...app.document.querySelectorAll('.toast-item-msg')].map(x => x.textContent).join('|');
  assert.match(messages, /model unavailable|待对齐基线|sync failed|候选 5，启动 3/);
  assert.match(app.evaluate(`scheduleJobPollSignature([{id:'a',lastStatus:'running',lastPulled:2}], '')`), /a:running/);
});

test('realign and delete schedule actions send the confirmed mutation requests', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.post('/api/runs/align-1/reject', { ok: true });
  app.router.delete('/api/schedule-jobs/job-delete', { ok: true });
  app.evaluate(`
    state.data.runs=[{id:'align-1',status:'waiting',nodes:{confirm:{status:'waiting_approval'}}}];
    state.data.scheduleJobs=[{id:'job-delete',projectId:'project-1',name:'Delete me',intervalSec:3600,enabled:true}];
  `);
  const realign = app.evaluate(`realignBaseline('align-1')`);
  app.document.querySelector('#confirmOkBtn').click();
  await realign;
  const reject = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/runs/align-1/reject');
  assert.equal(reject.body.nodeId, 'confirm');
  assert.equal(reject.body.targetId, 'resolve');
  assert.match(reject.body.context, /git merge origin\/master/);

  const deletion = app.evaluate(`deleteScheduleJob('job-delete')`);
  app.document.querySelector('#confirmOkBtn').click();
  await deletion;
  assert.ok(app.router.calls.some(c => c.method === 'DELETE' && c.path === '/api/schedule-jobs/job-delete'));
  assert.equal(app.evaluate(`state.data.scheduleJobs.length`), 0);
});

test('sync configuration and issue push persist project-scoped integration settings', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.put('/api/sync/config', call => ({ ...call.body, autoSyncEnabled: call.body.autoSyncEnabled }));
  app.router.put('/api/projects', call => call.body);
  app.router.post('/api/sync/create', call => ({ ...app.evaluate(`state.data.issues[0]`), source: call.body.target, externalRef: { externalIid: 42, externalId: 'T-42' } }));
  app.evaluate(`
    state.data.syncConfig={gongfengProjectId:'1001'};
    $('#syncGongfengURL').value='https://mcp.example/gongfeng';
    $('#syncTAPDURL').value='https://mcp.example/tapd';
    $('#syncTAPDWorkspace').value='ws-9';
    $('#syncTAPDIteration').value='iter-3';
    $('#syncInterval').value='600';
    $('#syncAutoEnabled').checked=true;
  `);
  await app.evaluate(`saveSyncConfig()`);
  const config = app.router.calls.find(c => c.method === 'PUT' && c.path === '/api/sync/config');
  assert.equal(config.body.gongfengMcpUrl, 'https://mcp.example/gongfeng');
  assert.equal(config.body.autoSyncIntervalSec, 600);
  assert.equal(config.body.autoSyncEnabled, true);
  const project = app.router.calls.find(c => c.method === 'PUT' && c.path === '/api/projects');
  assert.equal(project.body.tapdWorkspaceId, 'ws-9');
  assert.equal(project.body.tapdIterationId, 'iter-3');

  app.evaluate(`renderSync();$('#syncPushIssue').value='issue-1'`);
  await app.evaluate(`pushIssue('gongfeng')`);
  const push = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/sync/create');
  assert.equal(push.body.issueId, 'issue-1');
  assert.equal(push.body.target, 'gongfeng');
  assert.equal(app.evaluate(`state.data.issues[0].source`), 'gongfeng');
});


test('external sync controls are platform-admin only because they sync every project', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const controls = ['#importGitHubIssues', '#syncNowBtn', '#syncAutoEnabledInline', '#syncAutoEnabled', '#syncInterval', '#saveSyncConfig'];
  const disabled = () => controls.map(id => app.document.querySelector(id).disabled);
  app.evaluate(`state.authRequired=true;state.data.syncing=false;renderSync()`);
  assert.deepEqual(disabled(), controls.map(() => false), 'platform admins keep every sync control');
  app.evaluate(`state.authRequired=false;state.currentUser.isPlatformAdmin=false;state.currentUser.isGuest=true;renderSync()`);
  assert.deepEqual(disabled(), controls.map(() => false), 'without login the server accepts every caller, so the controls stay usable');
  assert.equal(app.document.querySelector('#importGitHubIssues').title, '');
  app.evaluate(`state.authRequired=true;state.currentUser.isGuest=false;renderSync()`);
  assert.deepEqual(disabled(), controls.map(() => true), 'POST /api/sync/now and PUT /api/sync/config answer 403 for everyone else');
  assert.match(app.document.querySelector('#importGitHubIssues').title, /只有平台管理员/);
  assert.match(app.document.querySelector('#syncScopeHint').textContent, /项目 Owner/);
  app.evaluate(`state.currentUser.isPlatformAdmin=true;state.data.syncing=true;renderSync()`);
  assert.equal(app.document.querySelector('#importGitHubIssues').disabled, true, 'a running sync still blocks a second one');
  assert.equal(app.document.querySelector('#syncNowBtn').disabled, true);
});

test('AI schedule navigation separates existing tasks and preserves editor kind and project scope', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const tasks = [
    { id: 'ai-old', projectId: 'project-1', name: 'Existing AI job', skipDispatch: true, assistantPrompt: 'Review issues', intervalSec: 3600, enabled: true },
    { id: 'trigger-old', projectId: 'project-1', name: 'Existing trigger', workflowId: 'flow-1', intervalSec: 3600, enabled: true },
    { id: 'ai-other', projectId: 'other-project', name: 'Other AI job', skipDispatch: true, assistantPrompt: 'Other project', intervalSec: 3600 }
  ];
  app.router.get('/api/schedule-jobs', tasks);
  assert.equal(app.document.querySelector('.rail-btn[data-view="aiSchedules"]'), null, '定时任务 lives in the settings sidebar, not the rail');
  app.document.querySelector('#configurationNav .nav[data-view="aiSchedules"]').click();
  await settle(4);
  assert.equal(app.evaluate('state.currentView'), 'aiSchedules');
  assert.equal(app.window.location.hash, '#/aiSchedules');
  assert.equal(app.document.body.classList.contains('no-sidebar'), false);
  assert.equal(app.document.body.classList.contains('management-mode'), true);
  assert.match(app.document.querySelector('#aiScheduleJobList').textContent, /Existing AI job/);
  assert.doesNotMatch(app.document.querySelector('#aiScheduleJobList').textContent, /Existing trigger|Other AI job/);
  assert.equal(app.document.querySelector('#scheduleJobCount').textContent, '已启用');
  assert.equal(app.document.querySelector('#issueHeadingMenu #newScheduleJob'), null, 'LOOP 触发 moved out of the issue list menu');
  app.document.querySelector('#aiScheduleTriggerTab').click();
  await settle(2);
  assert.equal(app.document.querySelector('#aiScheduleTriggerPanel').hidden, false);
  assert.equal(app.document.querySelector('#aiScheduleProjectPanel').hidden, true);
  assert.match(app.document.querySelector('#aiScheduleTriggerList').textContent, /已启用/);
  assert.ok(app.document.querySelector('#aiScheduleTriggerList [data-run-schedule="trigger-old"]'));
  assert.equal(app.document.querySelector('#aiScheduleTriggerList [data-run-schedule="ai-old"]'), null);
  app.document.querySelector('#aiScheduleProjectTab').click();
  await settle(2);

  app.document.querySelector('#aiScheduleJobList [data-edit-schedule="ai-old"]').focus();
  app.document.querySelector('#aiScheduleJobList [data-edit-schedule="ai-old"]').click();
  await settle(4);
  const form = app.document.querySelector('#scheduleJobForm');
  assert.equal(form.elements.id.value, 'ai-old');
  assert.equal(form.elements.assistantPrompt.value, 'Review issues');
  assert.equal(form.elements.jobKind.value, 'assistant');
  assert.equal(app.document.querySelector('#scheduleModalTitle').textContent, 'AI 定时任务');
  assert.match(app.document.querySelector('#scheduleModalHint').textContent, /完全权限/);
  assert.match(app.document.querySelector('#scheduleModalHint').textContent, /保存人的身份/);
  assert.doesNotMatch(app.document.querySelector('#aiScheduleRuntimeHint').textContent, /不直接运行|不会派发/);
  assert.equal(app.document.querySelector('#scheduleJobList').hidden, true);
  app.evaluate('resetScheduleJobForm()');
  assert.equal(form.elements.id.value, '');
  assert.equal(form.elements.jobKind.value, 'assistant');

  app.evaluate('renderScheduleJobs()');
  app.window.document.dispatchEvent(new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
  assert.equal(app.document.activeElement.dataset.editSchedule, 'ai-old');
  assert.equal(app.document.querySelector('#scheduleModal').classList.contains('open'), false);
  await app.evaluate("openScheduleJobModal('dispatch')");
  assert.equal(form.elements.jobKind.value, 'dispatch');
  assert.equal(form.elements.workflowId.required, true);
  assert.equal(app.document.querySelector('#scheduleJobList').hidden, false);
  assert.equal(app.document.querySelector('#scheduleModalTitle').textContent, '触发配置');
  assert.equal(app.document.querySelector('#scheduleKindTabs'), null);
  assert.ok(app.document.querySelector('#issueHeadingMenu #importTAPDIssue[data-legacy-tracker][hidden]'));
  assert.equal(app.document.querySelectorAll('#importTAPDIssue').length, 1);

  app.evaluate("state.data.projects.push({id:'other-project',name:'Other',key:'OTHER'});renderProjectSwitcher()");
  chooseOption(app.document.querySelector('#projectSwitcher'), 'other-project');
  await settle(6);
  assert.equal(app.document.querySelector('#scheduleModal').classList.contains('open'), false);
  assert.match(app.document.querySelector('#aiScheduleJobList').textContent, /Other AI job/);
  assert.doesNotMatch(app.document.querySelector('#aiScheduleJobList').textContent, /Existing AI job/);
  assert.equal(app.document.querySelector('#scheduleJobCount').textContent, '未配置');
});

test('AI schedule actions retain task ids, notifications, scheduler availability and failed status', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const job = { id:'ai-1', projectId:'project-1', name:'Daily review', skipDispatch:true, assistantPrompt:'Review', intervalSec:3600, enabled:true, notifications:[] };
  app.router.get('/api/schedule-jobs', [job]);
  app.router.put('/api/schedule-jobs', call => ({ ...call.body }));
  app.router.post('/api/schedule-jobs/ai-1/run', { ...job, lastStatus:'failed', lastError:'model unavailable', lastRunAt:'2026-11-04T03:00:00Z' });
  app.router.delete('/api/schedule-jobs/ai-1', { ok:true });
  await app.evaluate('refreshAISchedules()');
  app.evaluate('state.data.schedulerEnabled=false;renderScheduleJobs()');
  assert.equal(app.document.querySelector('#aiScheduleJobList [data-run-schedule]').disabled, true);
  assert.match(app.document.querySelector('#aiScheduleRuntimeHint').textContent, /本实例不执行/);
  app.evaluate('state.data.schedulerEnabled=true;renderScheduleJobs()');
  app.document.querySelector('#aiScheduleJobList [data-edit-schedule]').click();
  await settle(4);
  const form=app.document.querySelector('#scheduleJobForm');
  form.elements.name.value='Updated review';
  form.dispatchEvent(new app.window.Event('submit', {bubbles:true,cancelable:true}));
  await settle(4);
  const saved=app.router.calls.find(c=>c.method==='PUT'&&c.path==='/api/schedule-jobs');
  assert.equal(saved.body.id, 'ai-1');
  assert.equal(saved.body.skipDispatch, true);
  assert.equal(saved.body.workflowId, '');
  assert.deepEqual(saved.body.notifications, []);
  app.evaluate('closeScheduleJobModal()');
  app.document.querySelector('#aiScheduleJobList [data-run-schedule]').click();
  await settle(4);
  assert.match(app.document.querySelector('#aiScheduleJobList').textContent, /model unavailable/);
  app.document.querySelector('#aiScheduleJobList [data-delete-schedule]').click();
  app.document.querySelector('#confirmOkBtn').click();
  await settle(4);
  assert.match(app.document.querySelector('#aiScheduleJobList').textContent, /还没有 AI 定时任务/);
  assert.equal(app.document.querySelector('#aiScheduleCount').textContent, '0 个任务');
});

test('project trigger config loads and updates the one saved configuration without a new action', async (t) => {
  const app=await loadApp();
  t.after(app.close);
  const saved={id:'trigger-existing',projectId:'project-1',name:'Saved trigger',workflowId:'flow-1',cron:'0 9 * * 1-5',enabled:false,maxDispatch:3};
  app.router.get('/api/schedule-jobs',[saved]);
  app.router.put('/api/schedule-jobs',call=>call.body);
  await app.evaluate("openScheduleJobModal('dispatch')");
  const f=app.document.querySelector('#scheduleJobForm');
  assert.equal(app.document.querySelector('#scheduleJobReset'),null);
  assert.doesNotMatch(app.document.querySelector('#scheduleModal').textContent,/新建配置|点击「新建/);
  assert.equal(f.elements.id.value,'trigger-existing');
  assert.equal(f.elements.cron.value,'0 9 * * 1-5');
  assert.equal(f.elements.enabled.checked,false);
  assert.equal(f.elements.name.closest('[data-schedule-kind]').hidden,true);
  assert.equal(f.elements.assistantPrompt.required,false);
  assert.equal(f.hidden,false);
  assert.equal(app.document.querySelector('#scheduleJobList [data-edit-schedule]'),null);
  assert.equal(app.document.querySelector('#scheduleJobList [data-delete-schedule]'),null);
  f.elements.maxDispatch.value='5';
  f.dispatchEvent(new app.window.Event('submit',{bubbles:true,cancelable:true}));
  await settle(4);
  const write=app.router.calls.find(c=>c.method==='PUT'&&c.path==='/api/schedule-jobs');
  assert.equal(write.body.id,'trigger-existing');
  assert.equal(write.body.maxDispatch,5);
  assert.equal(app.router.calls.filter(c=>c.method==='POST'&&c.path==='/api/schedule-jobs').length,0);
});

test('first trigger save reuses its id on reopen while AI schedules retain independent creation', async(t)=>{
  const app=await loadApp();
  t.after(app.close);
  let jobs=[];
  app.router.get('/api/schedule-jobs',()=>jobs);
  app.router.post('/api/schedule-jobs',call=>{const job={...call.body,id:'single-trigger'};jobs.push(job);return job});
  await app.evaluate("openScheduleJobModal('dispatch')");
  const f=app.document.querySelector('#scheduleJobForm');
  assert.equal(app.document.querySelector('#scheduleJobList').innerHTML,'');
  assert.equal(f.elements.name.value,'触发配置');
  f.dispatchEvent(new app.window.Event('submit',{bubbles:true,cancelable:true}));
  await settle(4);
  assert.equal(f.elements.id.value,'single-trigger');
  app.evaluate('closeScheduleJobModal()');
  await app.evaluate("openScheduleJobModal('dispatch')");
  assert.equal(f.elements.id.value,'single-trigger');
  app.evaluate('closeScheduleJobModal()');
  await app.evaluate("openScheduleJobModal('assistant')");
  assert.equal(f.elements.id.value,'');
  assert.equal(f.elements.name.value,'');
  assert.equal(f.elements.name.closest('[data-schedule-kind]').hidden,false);
});

test('save closes its own editor after success, retains input after failure and prevents duplicate submissions',async t=>{
 const app=await loadApp();t.after(app.close);
 let resolveSave;app.router.post('/api/schedule-jobs',call=>new Promise(resolve=>{resolveSave=()=>resolve({...call.body,id:'saved-local'})}));
 await app.evaluate("openScheduleJobModal('assistant')");
 const form=app.document.querySelector('#scheduleJobForm');form.elements.name.value='检查需求';form.elements.assistantPrompt.value='inspect';
 form.dispatchEvent(new app.window.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.equal(form.querySelector('[type=submit]').disabled,true);assert.equal(app.document.querySelector('#scheduleModal').classList.contains('open'),true);
 form.dispatchEvent(new app.window.Event('submit',{bubbles:true,cancelable:true}));await settle();
 assert.equal(app.router.calls.filter(c=>c.path==='/api/schedule-jobs'&&c.method==='POST').length,1);
 resolveSave();await settle(4);
 assert.equal(app.document.querySelector('#scheduleModal').classList.contains('open'),false);
 assert.match(app.document.querySelector('#aiScheduleJobList').textContent,/检查需求/);
 app.router.post('/api/schedule-jobs',{status:400,body:{error:'save failed'}});
 await app.evaluate("openScheduleJobModal('assistant')");form.elements.name.value='保留输入';form.elements.assistantPrompt.value='keep me';
 form.dispatchEvent(new app.window.Event('submit',{bubbles:true,cancelable:true}));await settle(4);
 assert.equal(app.document.querySelector('#scheduleModal').classList.contains('open'),true);
 assert.equal(form.elements.assistantPrompt.value,'keep me');assert.equal(form.querySelector('[type=submit]').disabled,false);
 assert.equal(form.querySelector('[type=submit]').textContent,'仅保存');
 assert.equal(form.querySelector('#scheduleSaveAndRun').hidden,false);
});

test('late save responses cannot close a newly opened editor',async t=>{
 const app=await loadApp();t.after(app.close);
 let resolveSave;app.router.post('/api/schedule-jobs',call=>new Promise(resolve=>{resolveSave=()=>resolve({...call.body,id:'old-save'})}));
 await app.evaluate("openScheduleJobModal('assistant')");
 const form=app.document.querySelector('#scheduleJobForm');form.elements.name.value='旧任务';form.elements.assistantPrompt.value='old';
 form.dispatchEvent(new app.window.Event('submit',{bubbles:true,cancelable:true}));await settle();
 app.evaluate('closeScheduleJobModal()');await app.evaluate("openScheduleJobModal('assistant')");
 form.elements.name.value='正在编辑的新任务';form.elements.assistantPrompt.value='new';resolveSave();await settle(4);
 assert.equal(app.document.querySelector('#scheduleModal').classList.contains('open'),true);
 assert.equal(form.elements.name.value,'正在编辑的新任务');assert.equal(form.elements.assistantPrompt.value,'new');
 assert.equal(form.querySelector('[type=submit]').disabled,false);
});

test('AI schedule model picker loads account login CLI models for its project and keeps a saved CLI model', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const scheduleCatalogQuery = '?schedule=1&projectId=project-1';
  app.router.get('/api/assistant/models', call => ({
    default: 'default',
    models: [
      { id: 'glm-test', name: 'GLM Test', family: 'glm' },
      { id: 'claude-test', name: 'Claude Test', family: 'claude' },
      { id: 'claude-code:opus', name: 'Saved Opus', engine: 'claude-code' },
      ...(call.search === scheduleCatalogQuery ? [{ id: 'codex:gpt-6-sol', name: 'GPT-6-Sol', family: 'gpt', engine: 'codex' }] : []),
    ],
    engines: [
      { id: 'codebuddy', name: 'CodeBuddy', configured: true },
      { id: 'codex', name: 'Codex', configured: call.search === scheduleCatalogQuery },
      { id: 'claude-code', name: 'Claude Code', configured: false },
    ],
  }));
  await app.evaluate(`(async () => {
    state.projectFilter='project-1';
    fillScheduleJobForm({});
    const f=$('#scheduleJobForm');
    f.elements.jobKind.value='assistant';syncScheduleJobKind();
    await loadScheduleModels();
  })()`);
  const doc = app.document;
  const form = doc.querySelector('#scheduleJobForm');
  const engine = doc.querySelector('#scheduleEngine');
  assert.deepEqual([...engine.options].map(o => [o.value, o.disabled]), [['codebuddy', false], ['codex', false]]);
  assert.equal(engine.value, 'codebuddy');
  assert.equal(form.elements.assistantModel.value, 'glm-test');

  const toggle = doc.querySelector('#scheduleModelPicker [data-model-toggle]');
  const menu = doc.querySelector('#scheduleModelPicker .ai-model-menu');
  toggle.click();
  assert.equal(menu.hidden, false);
  assert.deepEqual([...menu.querySelectorAll('.ai-model-option')].map(o => o.dataset.id), ['glm-test', 'claude-test']);
  assert.ok(menu.style.top && menu.style.maxHeight, 'menu is placed against the viewport');
  toggle.click();
  assert.equal(menu.hidden, true);

  engine.value = 'codex';
  engine.dispatchEvent(new app.window.Event('change'));
  assert.equal(form.elements.assistantModel.value, 'codex:gpt-6-sol');
  assert.equal(toggle.querySelector('[data-model-label]').textContent, 'GPT-6-Sol');
  toggle.click();
  assert.deepEqual([...menu.querySelectorAll('.ai-model-option')].map(o => o.dataset.id), ['codex:gpt-6-sol']);
  menu.querySelector('.ai-model-option').click();
  assert.equal(menu.hidden, true);

  engine.value = 'codebuddy';
  engine.dispatchEvent(new app.window.Event('change'));
  assert.equal(form.elements.assistantModel.value, 'glm-test');

  // A job saved on a CLI this editor has no key for stays on that CLI.
  app.evaluate(`$('#scheduleJobForm').elements.id.value='saved-task';paintScheduleModel('claude-code:opus')`);
  assert.equal(engine.value, 'claude-code');
  assert.equal(engine.selectedOptions[0].disabled, true);
  assert.equal(toggle.disabled, true);
  assert.equal(form.elements.assistantModel.value, 'claude-code:opus');

  app.router.get('/api/assistant/models', {
    default: 'default',
    models: [{ id: 'codex:gpt-6-sol', name: 'GPT-6-Sol', engine: 'codex' }],
    engines: [
      { id: 'codebuddy', name: 'CodeBuddy', configured: false },
      { id: 'codex', name: 'Codex', configured: true },
    ],
  });
  await app.evaluate("openScheduleJobModal('assistant')");
  assert.equal(engine.value, 'codex');
  assert.equal(form.elements.assistantModel.value, 'codex:gpt-6-sol');
});

test('Escape closes the AI job model menu first and keeps the editor and its draft open', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const $ = (s) => app.document.querySelector(s);
  app.router.get('/api/assistant/models', {
    default: 'glm-test',
    models: [{ id: 'glm-test', name: 'GLM Test', family: 'glm' }, { id: 'claude-test', name: 'Claude Test', family: 'claude' }],
    engines: [{ id: 'codebuddy', name: 'CodeBuddy', configured: true }],
  });
  app.evaluate("state.projectFilter='project-1'");
  await app.evaluate("openScheduleJobModal('assistant')");
  await settle(4);
  const form = $('#scheduleJobForm');
  assert.ok($('#scheduleModal').classList.contains('open'));
  form.elements.name.value = '未保存的草稿';
  const toggle = $('#scheduleModelPicker [data-model-toggle]');
  const menu = $('#scheduleModelPicker .ai-model-menu');
  toggle.click();
  assert.equal(menu.hidden, false);
  assert.equal(toggle.getAttribute('aria-expanded'), 'true');
  const esc = () => {
    const event = new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true });
    (app.document.activeElement || app.document.body).dispatchEvent(event);
    return event;
  };
  toggle.focus();
  assert.equal(esc().defaultPrevented, true);
  assert.equal(menu.hidden, true, 'the first Escape closes the model menu');
  assert.equal(toggle.getAttribute('aria-expanded'), 'false');
  assert.ok($('#scheduleModal').classList.contains('open'), 'the editor stays open');
  assert.equal(form.elements.name.value, '未保存的草稿');
  assert.equal(app.document.activeElement, toggle, 'focus returns to the model button');
  esc();
  await settle(2);
  assert.equal($('#scheduleModal').classList.contains('open'), false, 'a second Escape closes the editor as before');
});

test('closing the AI job editor with the model menu open does not swallow the next Escape', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const $ = (s) => app.document.querySelector(s);
  app.router.get('/api/assistant/models', {
    default: 'glm-test',
    models: [{ id: 'glm-test', name: 'GLM Test', family: 'glm' }],
    engines: [{ id: 'codebuddy', name: 'CodeBuddy', configured: true }],
  });
  app.evaluate("state.projectFilter='project-1'");
  await app.evaluate("openScheduleJobModal('assistant')");
  await settle(4);
  const toggle = $('#scheduleModelPicker [data-model-toggle]');
  const menu = $('#scheduleModelPicker .ai-model-menu');
  toggle.click();
  assert.equal(menu.hidden, false);
  // Save, a failed load and a project switch close the editor without a click.
  app.evaluate('closeScheduleJobModal()');
  assert.equal(menu.hidden, true, 'the model menu closes with the editor');
  assert.equal(toggle.getAttribute('aria-expanded'), 'false');
  const other = $('#customMcpModal');
  other.classList.add('open');
  const event = new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true });
  app.document.body.dispatchEvent(event);
  await settle(2);
  assert.equal(other.classList.contains('open'), false, 'the first Escape reaches the modal that is actually open');
});

test('a confirm dialog or the command palette above the AI job editor keeps its Escape while the model menu is open', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const $ = (s) => app.document.querySelector(s);
  app.router.get('/api/assistant/models', {
    default: 'glm-test',
    models: [{ id: 'glm-test', name: 'GLM Test', family: 'glm' }],
    engines: [{ id: 'codebuddy', name: 'CodeBuddy', configured: true }],
  });
  app.evaluate("state.projectFilter='project-1'");
  await app.evaluate("openScheduleJobModal('assistant')");
  await settle(4);
  const toggle = $('#scheduleModelPicker [data-model-toggle]');
  const menu = $('#scheduleModelPicker .ai-model-menu');
  const esc = () => {
    const event = new app.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true });
    (app.document.activeElement || app.document.body).dispatchEvent(event);
  };
  toggle.click();
  assert.equal(menu.hidden, false);
  // The confirm dialog binds its own capture-phase Esc handler on first use,
  // after the model picker has bound its handler.
  app.evaluate("window.__confirm=afConfirm({title:'确认',message:'继续？'})");
  await settle(2);
  assert.ok($('#confirmModal').classList.contains('open'));
  esc();
  await settle(2);
  assert.equal($('#confirmModal').classList.contains('open'), false, 'Escape cancels the confirm dialog on top');
  assert.equal(await app.evaluate('window.__confirm'), false);
  assert.ok($('#scheduleModal').classList.contains('open'), 'the editor stays open');
  toggle.click();
  if (menu.hidden) toggle.click();
  assert.equal(menu.hidden, false);
  app.evaluate('openCommandPalette()');
  await settle(1);
  assert.equal($('#commandPalette').hidden, false);
  esc();
  await settle(1);
  assert.equal($('#commandPalette').hidden, true, 'Escape closes the command palette on top');
  assert.ok($('#scheduleModal').classList.contains('open'), 'the editor stays open');
  esc();
  assert.equal(menu.hidden, true, 'the next Escape closes the model menu');
  assert.ok($('#scheduleModal').classList.contains('open'));
});

test('scheduled jobs show when they run next, and only while they are switched on', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const next = new Date(Date.now() + 3600e3).toISOString();
  app.evaluate(`
    state.projectFilter='project-1';
    state.data.schedulerEnabled=true;
    state.data.scheduleJobs=[
      {id:'job-dispatch',projectId:'project-1',name:'Hourly dispatch',intervalSec:3600,enabled:true,nextRunAt:'${next}'},
      {id:'job-new',projectId:'project-1',name:'New AI job',intervalSec:3600,skipDispatch:true,assistantPrompt:'p',enabled:true,nextRunAt:'${next}'},
      {id:'job-off',projectId:'project-1',name:'Stopped AI job',intervalSec:3600,skipDispatch:true,assistantPrompt:'p',enabled:false},
      {id:'job-running',projectId:'project-1',name:'Busy AI job',intervalSec:3600,skipDispatch:true,assistantPrompt:'p',enabled:true,lastStatus:'running',lastRunAt:'2026-10-30T08:00:00Z',nextRunAt:'${next}'}
    ];
    renderScheduleJobs();
  `);
  const rows = [...app.document.querySelectorAll('#aiScheduleJobList .schedule-job-item')];
  const row = name => rows.find(r => r.textContent.includes(name));
  const fresh = row('New AI job');
  assert.match(fresh.textContent, /尚未运行 · 下次执行：/, 'a never-run job says when its first run is');
  const nextEl = fresh.querySelector('.schedule-next-run');
  assert.match(nextEl.textContent, /今天 \d{2}:\d{2} \(UTC|明天 \d{2}:\d{2} \(UTC|\d{2}-\d{2} \d{2}:\d{2} \(UTC/, 'the time and UTC offset are formatted cleanly');
  assert.match(nextEl.getAttribute('title'), /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} \(UTC([+-]\d+(:\d{2})?)?\)$/, 'the hover tooltip uses a readable timestamp instead of Date.toString()');
  assert.doesNotMatch(row('Stopped AI job').textContent, /下次执行/);
  assert.doesNotMatch(row('Busy AI job').textContent, /下次执行/);
  assert.match(app.document.querySelector('#aiScheduleTriggerList').textContent, /下次执行：/);
  assert.match(app.evaluate(`scheduleNextRunHTML({enabled:true,nextRunAt:'2020-01-01T00:00:00Z'})`), /即将执行/);
  assert.match(app.evaluate(`scheduleNextRunHTML({enabled:true,nextRunAt:new Date(2026,11,1,12,9,26).toISOString()}, new Date(2026,11,1,11,9,0))`), /下次执行：今天 12:09 \(UTC/);
  assert.match(app.evaluate(`scheduleNextRunHTML({enabled:true,nextRunAt:new Date(2026,11,2,9,0,0).toISOString()}, new Date(2026,11,1,11,9,0))`), /下次执行：明天 09:00 \(UTC/);
  assert.match(app.evaluate(`scheduleNextRunHTML({enabled:true,nextRunAt:new Date(2026,11,5,9,0,0).toISOString()}, new Date(2026,11,1,11,9,0))`), /下次执行：12-05 09:00 \(UTC/);
  assert.match(app.evaluate(`scheduleNextRunHTML({enabled:true,nextRunAt:new Date(2027,0,1,9,0,0).toISOString()}, new Date(2026,11,1,11,9,0))`), /下次执行：2027-01-01 09:00 \(UTC/);
  assert.equal(app.evaluate(`scheduleNextRunHTML({enabled:true})`), '');

  // The editor's latest-run bar reuses the same readable next-run time and
  // does not repeat 尚未运行 next to the 尚未运行 badge.
  app.evaluate(`fillScheduleJobForm(state.data.scheduleJobs.find(j=>j.id==='job-new'))`);
  const bar = app.document.querySelector('#scheduleLatestExecBar');
  const barText = bar.textContent;
  assert.equal(barText.match(/尚未运行/g)?.length, 1, '尚未运行 is only shown once in the badge');
  assert.match(bar.querySelector('.schedule-next-run').textContent, /下次执行：(今天|明天|\d{2}-\d{2}) \d{2}:\d{2} \(UTC/);
  assert.match(bar.querySelector('.schedule-next-run').getAttribute('title'), /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} \(UTC([+-]\d+(:\d{2})?)?\)$/);
});

test('schedule editor previews a new Cron using server times and puts the prompt before session options', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get(/^\/api\/schedule-jobs\/cron-preview\?/, {
    timezone: 'Asia/Shanghai', next: ['2026-12-02T01:00:00Z', '2026-12-03T01:00:00Z', '2026-12-04T01:00:00Z'],
  });
  const form = app.document.querySelector('#scheduleJobForm');
  const prompt = form.querySelector('[data-schedule-prompt]');
  const sessions = form.querySelector('.schedule-session-settings');
  assert.ok(prompt.compareDocumentPosition(sessions) & app.window.Node.DOCUMENT_POSITION_FOLLOWING);
  assert.equal(sessions.open, false);
  app.evaluate(`scheduleEditorKind='assistant';fillScheduleJobForm({})`);
  assert.match(form.querySelector('#scheduleTimingPreview').textContent, /预计执行时间/);
  form.querySelector('[data-schedule-tab="cron"]').click();
  form.elements.cron.value = '0 9 * * 1-5';
  form.elements.cron.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  await new Promise(resolve => setTimeout(resolve, 320));
  assert.equal(app.router.calls.find(c => c.path.endsWith('/cron-preview'))?.url.searchParams.get('cron'), '0 9 * * 1-5');
  assert.match(form.querySelector('#scheduleCronMeaning').textContent, /周一至周五 09:00/);
  assert.match(form.querySelector('#scheduleTimingPreview').textContent, /Asia\/Shanghai.*09:00/);
});

test('the sync-complete notice reports whether the requirement list was refreshed', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  await settle();
  app.router.post('/api/sync/now', {});
  app.router.get('/api/sync/status', { syncing: false, logs: [] });
  const notices = () => app.document.querySelector('#toastContainer').textContent;
  const syncOnce = async () => {
    app.document.querySelector('#toastContainer').innerHTML = '';
    app.evaluate(`window.__setInterval=window.setInterval;window.setInterval=fn=>window.setTimeout(fn,0);syncNow()`);
    await settle(12);
    app.evaluate(`window.setInterval=window.__setInterval`);
  };

  app.router.get('/api/issues', { status: 503, body: { error: 'issues unavailable' } });
  await syncOnce();
  assert.match(notices(), /需求列表刷新失败：.*issues unavailable/);
  assert.doesNotMatch(notices(), /已刷新外部工作项/);

  app.router.get('/api/issues', []);
  await syncOnce();
  assert.match(notices(), /同步完成：已刷新外部工作项/);
  assert.doesNotMatch(notices(), /刷新失败/);
});

test('an example opens an editable paused schedule and never starts the job by itself', async t=>{
  const app=await loadApp();t.after(app.close);
  app.router.get('/api/schedule-jobs',[]);
  app.router.post('/api/schedule-jobs',call=>({...call.body,id:'weekly'}));
  await app.evaluate('refreshAISchedules()');
  app.document.querySelector('[data-schedule-starter="1"]').click();
  await settle(5);
  const form=app.document.querySelector('#scheduleJobForm');
  assert.equal(form.elements.cron.value,'0 17 * * 5');
  assert.equal(form.elements.enabled.checked,false);
  assert.equal(form.elements.enabled.closest('label').hidden,false);
  assert.ok(form.elements.assistantPrompt.value.length>10);
  form.dispatchEvent(new app.window.Event('submit',{bubbles:true,cancelable:true}));
  await settle(4);
  const call=app.router.calls.find(c=>c.method==='POST'&&c.path==='/api/schedule-jobs');
  assert.equal(call.body.enabled,false);
  assert.equal(app.router.calls.some(c=>c.path.endsWith('/run')),false);
});

test('list failures are retryable and a slow shared catalog does not block local schedules',async t=>{
  const app=await loadApp();t.after(app.close);
  app.router.get('/api/schedule-jobs',{status:503,body:{error:'offline'}});
  await app.evaluate('refreshAISchedules()');
  const box=app.document.querySelector('#scheduleLoadError');
  assert.equal(box.hidden,false);
  let finish;
  app.router.get('/api/schedule-jobs',[{id:'local',name:'first job',projectId:'project-1',skipDispatch:true,enabled:false,intervalSec:3600}]);
  app.router.get('/api/shared-schedule-tasks',()=>new Promise(resolve=>{finish=()=>resolve([])}));
  box.querySelector('button').click();
  await settle(4);
  assert.equal(box.hidden,true);
  assert.match(app.document.querySelector('#aiScheduleJobList').textContent,/first job/);
  finish();
  await settle(3);
});

test('weekday and time choices serialize to the scheduler without changing custom cron',async t=>{
  const app=await loadApp();t.after(app.close);
  await app.evaluate("openScheduleJobModal('assistant',{name:'weekly',cron:'0 17 * * 5',assistantPrompt:'inspect'})");
  const form=app.document.querySelector('#scheduleJobForm');
  const fields=form.elements;
  assert.equal(fields.scheduleMode.value,'clock');
  assert.equal(fields.clockTime.value,'17:00');
  assert.equal(fields.clockDays.value,'5');
  fields.clockDays.value='1-5';fields.clockTime.value='08:45';
  fields.clockTime.dispatchEvent(new app.window.Event('change',{bubbles:true}));
  assert.equal(fields.cron.value,'45 8 * * 1-5');
  form.querySelector('[data-schedule-tab="cron"]').click();
  assert.equal(fields.cron.hidden,false);
  app.evaluate("fillScheduleJobForm({cron:'*/15 9-18 * * 1-5'})");
  assert.equal(fields.scheduleMode.value,'cron');
  assert.equal(fields.cron.value,'*/15 9-18 * * 1-5');
  for(const mode of ['clock','interval','clock','cron']){
    form.querySelector('[data-schedule-tab="'+mode+'"]').click();
  }
  assert.equal(fields.cron.value,'*/15 9-18 * * 1-5');
});

test('a late list response cannot silently enable a paused task on the next edit',async t=>{
  const app=await loadApp();t.after(app.close);
  const job={id:'daily',projectId:'project-1',name:'daily',skipDispatch:true,intervalSec:3600,enabled:true};
  app.evaluate('state.data.scheduleJobs='+JSON.stringify([job]));
  let finish;
  app.router.get('/api/schedule-jobs',()=>new Promise(resolve=>{finish=()=>resolve([job])}));
  app.router.post('/api/schedule-jobs/daily/enabled',{...job,enabled:false});
  const pending=app.evaluate('refreshAISchedules()');
  await settle(2);
  await app.evaluate("toggleScheduleJobEnabled({dataset:{toggleSchedule:'daily'},checked:false})");
  finish();await pending;
  assert.equal(app.evaluate("scheduleSavedEnabled('daily')"),false);
});

test('a failed model catalog can recover without resetting the schedule form',async t=>{
  const app=await loadApp();t.after(app.close);
  app.router.get('/api/assistant/models',{status:503,body:{error:'offline'}});
  await app.evaluate("openScheduleJobModal('assistant',{name:'draft',assistantPrompt:'inspect'})");
  const notice=app.document.querySelector('#scheduleModelNotice');
  assert.equal(notice.hidden,false);
  assert.equal(notice.querySelector('a').hidden,true);
  app.router.get('/api/assistant/models',{engines:[],models:[]});
  notice.querySelector('button').click();
  await settle(4);
  assert.equal(notice.querySelector('a').hidden,false);
  assert.equal(app.document.querySelector('#scheduleJobForm').elements.name.value,'draft');
});
