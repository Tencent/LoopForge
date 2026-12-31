import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

test('revision history diffs and restores workflows and imports MCP JSON', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const revision = {
    id: 'rev-1', version: 1, revision: 2, summary: 'Before review',
    createdAt: '2026-10-20T10:00:00Z',
    payload: JSON.stringify({ ...app.evaluate(`structuredClone(state.workflow)`), name: 'Previous flow' }),
  };
  const draft = { ...revision, id: 'rev-draft', name: 'Previous flow', summary: 'Previous flow v4 #1', version: 4, revision: 1,
    payload: { name: 'Previous flow', status: 'draft', version: 4 } };
  const archived = { ...draft, id: 'rev-archived', payload: { ...draft.payload, status: 'archived' } };
  app.router.get(`/api/workflows/${app.evaluate(`state.workflow.id`)}/revisions`, [revision, archived, draft]);
  app.router.post(new RegExp('/api/workflows/.+/revisions/rev-1/restore'), {
    ...app.evaluate(`structuredClone(state.workflow)`), name: 'Previous flow',
  });
  await app.evaluate(`openRevisionHistory('workflow',state.workflow.id,state.workflow.name)`);
  assert.match(app.document.querySelector('[data-rev="rev-draft"]').textContent, /草稿 · #1/);
  assert.doesNotMatch(app.document.querySelector('[data-rev="rev-draft"]').textContent, /v4/);
  assert.match(app.document.querySelector('[data-rev="rev-archived"]').textContent, /已归档 · #1/);
  assert.doesNotMatch(app.document.querySelector('[data-rev="rev-archived"]').textContent, /草稿|v4/);
  app.document.querySelector('[data-rev="rev-1"]').click();
  assert.match(app.document.querySelector('#revisionDiff').textContent, /Previous flow/);
  const restore = app.evaluate(`restoreSelectedRevision()`);
  await settle();
  app.document.querySelector('#confirmOkBtn').click();
  await restore;
  assert.equal(app.evaluate(`state.workflow.name`), 'Previous flow');
  app.evaluate(`closeRevisionHistory()`);

  app.router.post('/api/mcp-servers/import', {
    imported: 1, servers: [{ id: 'mcp-new', name: 'Imported MCP', projectId: 'project-1' }],
  });
  app.evaluate(`state.data.mcpServers=[]`);
  await app.evaluate(`importMcpJsonFile({target:{files:[{text:async()=>'{\"mcpServers\":{}}'}],value:'x'}})`);
  assert.ok(app.router.calls.some((call) => call.path === '/api/mcp-servers/import'));
});

test('flow history merges edits and supports undo, redo, clear, and workflow rebinding', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`
    (() => {
      state.workflow={id:'history-a',nodes:[],edges:[]};flowHistory.clear();
      flowHistory.record({merge:'typing'});state.workflow.nodes.push({id:'a',position:{x:0,y:0}});
      flowHistory.record({merge:'typing'});state.workflow.nodes[0].name='A';
      const canUndo=flowHistory.canUndo(),undone=flowHistory.undo(),empty=state.workflow.nodes.length;
      const redone=flowHistory.redo(),restored=state.workflow.nodes.length;
      flowHistory.clear();
      state.workflow={id:'history-b',nodes:[],edges:[],preview:{enabled:true}};
      return {canUndo,undone,empty,redone,restored,afterClear:flowHistory.canUndo(),version:flowHistory.current()};
    })()
  `);
  assert.deepEqual({ canUndo: result.canUndo, undone: result.undone, empty: result.empty }, { canUndo: true, undone: true, empty: 0 });
  assert.equal(result.restored, 1);
  assert.equal(result.afterClear, false);
});

test('issue bulk selection synchronizes filters, page checkboxes, clear and failure summaries', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.issues=[
      {id:'bulk-1',title:'Delete one',projectId:state.projectFilter,status:'backlog',source:'local',deletionAllowed:true},
      {id:'bulk-2',title:'Delete two',projectId:state.projectFilter,status:'backlog',source:'gongfeng',deletionAllowed:true},
      {id:'bulk-3',title:'Running',projectId:state.projectFilter,status:'in_progress',source:'local'}
    ];
    state.issueSelection=new Set();state.issueView='table';setIssueSelectionMode(true);
    renderIssues();
  `);
  const first = app.document.querySelector('[data-issue-select="bulk-1"]');
  first.checked = true;
  first.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  const all = app.document.querySelector('[data-issue-select-page]');
  all.checked = true;
  all.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  assert.ok(app.evaluate(`state.issueSelection.size`) >= 2);
  app.evaluate(`
    state.issueBulkDeleteResult={deleted:1,failures:[{id:'bulk-2',title:'Delete two',message:'conflict'}]};
    renderIssueBulkActions(filteredIssues());
  `);
  assert.match(app.document.querySelector('#issueBulkActions').textContent, /conflict|未删除/);
  app.document.querySelector('[data-issue-clear-selection]').click();
  assert.equal(app.evaluate(`state.issueSelection.size`), 0);
  app.document.querySelector('[data-issue-cancel-selection]').click();
  assert.equal(app.evaluate(`state.issueSelectionMode`), false);
});

test('notification editors load bots, add bindings, choose presets, insert variables, preview, and remove', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/notification-bots?projectId=project-1', [{
    id: 'bot-1', name: 'Delivery Bot', enabled: true, target: { type: 'group', name: 'Dev group' },
  }]);
  app.router.post('/api/notification-preview', { content: '### Preview\nGenerated successfully' });
  const host = app.document.createElement('div');
  app.document.body.append(host);
  const bindings = [];
  app.window.__bindings = bindings;
  app.window.__notifyHost = host;
  app.evaluate(`mountNotificationEditor(__notifyHost,__bindings,{projectId:'project-1',sourceType:'run',kind:'workflow'},()=>{})`);
  await settle(8);
  host.querySelector('[data-notification-add]').click();
  await settle(2);
  host.querySelector('[data-notification-preset="complete"]').click();
  await settle(2);
  host.querySelector('[data-notification-variable="project"]')?.click();
  const mode = host.querySelector('[data-notification-mode]');
  mode.value = 'ai';
  mode.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(2);
  host.querySelector('[data-notification-remove]').click();
  assert.equal(bindings.length, 0);

  const sopBindings = [{ botId: 'bot-1', events: ['succeeded'], scope: 'run', contentMode: 'ai', template: '' }];
  app.window.__sopBindings = sopBindings;
  app.evaluate(`mountSOPNotificationEditor(__notifyHost,__sopBindings,{projectId:'project-1'},()=>{})`);
  const details = host.querySelector('[data-sop-notification-custom]');
  details.open = true;
  details.dispatchEvent(new app.window.Event('toggle'));
  host.querySelector('[data-sop-notification-recommended]').click();
  host.querySelector('[data-sop-notification-field="project"]')?.click();
  await new Promise((resolve) => setTimeout(resolve, 300));
  await settle(4);
  assert.match(host.textContent, /Generated successfully|完成汇报/);
});

test('a WeCom group webhook notification chooses who to remind', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/notification-bots?projectId=project-1', [
    { id: 'bot-1', name: 'Delivery Bot', channel: 'wecom', enabled: true, target: { type: 'group', name: 'Dev group' } },
    { id: 'bot-wh', name: 'Ops Webhook', channel: 'wecom_webhook', enabled: true, target: { id: 'webhook', type: 'group', name: 'Webhook 所在群聊' } },
  ]);
  app.router.post('/api/notification-preview', { content: 'preview' });
  const host = app.document.createElement('div');
  app.document.body.append(host);
  const bindings = [{ botId: 'bot-1', events: ['succeeded', 'failed'], template: '', scope: 'node', contentMode: 'template' }];
  app.window.__bindings = bindings;
  app.window.__notifyHost = host;
  app.evaluate(`nodeBotCache.clear();mountNotificationEditor(__notifyHost,__bindings,{projectId:'project-1',sourceType:'schedule_job'},()=>{})`);
  await settle(8);
  assert.equal(host.querySelector('[data-notification-mentions]'), null);

  const bot = host.querySelector('[data-notification-bot]');
  bot.value = 'bot-wh';
  bot.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(4);
  const box = host.querySelector('[data-notification-mentions]');
  assert.match(box.textContent, /通讯录/);
  box.querySelector('[data-mention-user-ids]').value = 'lisi\nwangwu、lisi';
  box.querySelector('[data-mention-mobiles]').value = '13800000000';
  box.querySelector('[data-mention-user-ids]').dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.deepEqual(JSON.parse(app.evaluate(`JSON.stringify(notificationPayload(__bindings)[0].mentions)`)),
    { userIds: ['lisi', 'wangwu', 'lisi'], mobiles: ['13800000000'], all: false });

  box.querySelector('[data-mention-user-ids]').value = '';
  box.querySelector('[data-mention-mobiles]').value = '';
  box.querySelector('[data-mention-mobiles]').dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(app.evaluate(`'mentions' in notificationPayload(__bindings)[0]`), false);

  box.querySelector('[data-mention-all]').checked = true;
  box.querySelector('[data-mention-all]').dispatchEvent(new app.window.Event('change', { bubbles: true }));
  assert.equal(app.evaluate(`__bindings[0].mentions.all`), true);
  host.querySelector('[data-notification-bot]').value = 'bot-1';
  host.querySelector('[data-notification-bot]').dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(4);
  assert.equal(app.evaluate(`'mentions' in __bindings[0]`), false);

  const sopBindings = [{ botId: 'bot-wh', events: ['succeeded'], scope: 'run', contentMode: 'ai', template: '', mentions: { userIds: ['lisi'], mobiles: [], all: false } }];
  app.window.__sopBindings = sopBindings;
  app.evaluate(`mountSOPNotificationEditor(__notifyHost,__sopBindings,{projectId:'project-1'},()=>{})`);
  assert.equal(host.querySelector('[data-mention-user-ids]').value, 'lisi');
  host.querySelector('[data-mention-user-ids]').value = 'lisi\nzhaoliu';
  host.querySelector('[data-mention-user-ids]').dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.deepEqual(JSON.parse(app.evaluate(`JSON.stringify(__sopBindings[0].mentions.userIds)`)), ['lisi', 'zhaoliu']);
});

test('a step can remind its own members when the LOOP notifies through a WeCom group webhook', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/notification-bots?projectId=project-1', [
    { id: 'bot-1', name: 'Delivery Bot', channel: 'wecom', enabled: true, target: { type: 'group', name: 'Dev group' } },
    { id: 'bot-wh', name: 'Ops Webhook', channel: 'wecom_webhook', enabled: true, target: { id: 'webhook', type: 'group', name: 'Webhook 所在群聊' } },
  ]);
  app.evaluate(`nodeBotCache.clear();switchView('flow');
    state.workflow={id:'node-mentions',projectId:'project-1',name:'需求开发',status:'draft',version:1,sandboxProfileId:'sandbox-1',
      notifications:[{botId:'bot-wh',scope:'run',events:['succeeded'],contentMode:'ai',template:'',mentions:{userIds:['zhangsan'],mobiles:[],all:false}}],
      nodes:[{id:'review',name:'代码评审',type:'script',script:'true',position:{x:20,y:30}},{id:'build',name:'构建',type:'script',script:'true',position:{x:320,y:30}}],edges:[]};
    state.workflowDirty=false;state.selectedNode='review';renderCanvas();renderProperties();`);
  await settle(8);
  const pane = () => app.document.querySelector('#properties [data-fold="nodeMentions"]');
  assert.ok(pane(), 'the step shows its own member fields');
  assert.match(pane().textContent, /沿用 LOOP：zhangsan/);
  const ids = pane().querySelector('[data-mention-user-ids]');
  ids.value = 'lisi';
  ids.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.deepEqual(JSON.parse(app.evaluate(`JSON.stringify(state.workflow.nodes[0].notificationMentions)`)), { userIds: ['lisi'], mobiles: [], all: false });
  assert.equal(app.evaluate(`'notificationMentions' in state.workflow.nodes[1]`), false);
  assert.equal(app.evaluate(`state.workflowDirty`), true);

  ids.value = '';
  ids.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  assert.equal(app.evaluate(`'notificationMentions' in state.workflow.nodes[0]`), false, 'clearing the step falls back to the LOOP members');

  app.evaluate(`state.workflow.notifications[0].botId='bot-1';renderProperties()`);
  assert.equal(pane(), null, 'channels that cannot @ members hide the step fields');
});

test('issue bulk delete confirms, deletes each issue, and keeps failures selected', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.delete('/api/issues/bulk-1', { ok: true });
  app.router.delete('/api/issues/bulk-2', { body: { error: 'conflict' }, status: 409 });
  const seed = `
    state.data.issues=[
      {id:'bulk-1',title:'Delete one',projectId:state.projectFilter,status:'backlog',source:'local',deletionAllowed:true},
      {id:'bulk-2',title:'Delete two',projectId:state.projectFilter,status:'backlog',source:'gongfeng',deletionAllowed:true}
    ];
    state.data.tasks=[{id:'t-1',issueId:'bulk-1',status:'failed'}];
    state.issueSelection=new Set();state.issueView='table';setIssueSelectionMode(true);renderIssues();
  `;
  app.evaluate(seed);
  await app.evaluate(`deleteSelectedIssues()`);

  const page = app.document.querySelector('[data-issue-select-page]');
  page.checked = true;
  page.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  assert.equal(app.evaluate(`state.issueSelection.size`), 2);

  const cancelled = app.evaluate(`deleteSelectedIssues()`);
  await settle(2);
  app.document.querySelector('#confirmCancelBtn').click();
  await cancelled;
  assert.equal(app.evaluate(`state.issueSelection.size`), 2);
  assert.equal(app.router.calls.filter((c) => c.method === 'DELETE').length, 0);

  const done = app.evaluate(`deleteSelectedIssues()`);
  await settle(2);
  assert.match(app.document.querySelector('#issueBulkActions').textContent, /等待确认/);
  app.document.querySelector('#confirmOkBtn').click();
  await done;
  await settle(4);
  assert.deepEqual(app.router.calls.filter((c) => c.method === 'DELETE').map((c) => c.path),
    ['/api/issues/bulk-1', '/api/issues/bulk-2']);
  assert.equal(app.evaluate(`state.issueBulkDeleteResult.deleted`), 1);
  assert.equal(app.evaluate(`state.issueSelectionMode`), true);
  assert.equal(app.evaluate(`state.issueBulkDeleteResult.failures[0].id`), 'bulk-2');
  assert.equal(app.evaluate(`state.issueBulkDeleting`), false);
});
