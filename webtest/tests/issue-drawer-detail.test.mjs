import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import { JSDOM } from 'jsdom';
import { loadApp, settle, WEB_ROOT } from '../lib/load-app.mjs';

test('the English overview localizes missing TAPD and branch defaults and keeps explicit values', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const facts = () => Array.from(app.document.querySelectorAll('#issueDetailBody .detail-fact'), fact => fact.textContent);
  app.evaluate(`{
    const issue={...state.data.issues[0], source:'local', workflowId:'flow-1', sopMode:'sop', tapdId:'',
      repositoryIds:['qa-repository'], repositoryBranches:{}};
    state.issueDetailData={issue,comments:[]};
    state.issueDetailTab='overview';state.drawerOpen=true;renderIssueDetailTab();
  }`);
  assert.ok(facts().some(text => text.includes('TAPD reporting link') && text.includes('Unbound (still counted)')));
  assert.ok(facts().some(text => text.includes('Create a new branch')));
  app.evaluate(`{
    const issue=state.issueDetailData.issue;
    issue.repositoryBranches={'qa-repository':'feature/退款'};
    issue.tapdId='TAPD-123';
    renderIssueDetailTab();
  }`);
  assert.ok(facts().some(text => text.includes('feature/退款')));
  assert.ok(facts().some(text => text.includes('TAPD-123')));
});

test('the overview joins multiple bound repositories with the language separator', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const facts = () => Array.from(app.document.querySelectorAll('#issueDetailBody .detail-fact'), fact => fact.textContent);
  app.evaluate(`{
    state.data.repositories.push({id:'repo-2',projectId:state.data.projects[0].id,name:'atlas-api',provider:'gongfeng',defaultBranch:'main'});
    const issue={...state.data.issues[0], source:'local', workflowId:'flow-1', sopMode:'sop', repositoryIds:['repo-1','repo-2']};
    state.issueDetailData={issue,comments:[]};
    state.issueDetailTab='overview';state.drawerOpen=true;renderIssueDetailTab();
  }`);
  assert.ok(facts().some(text => text.includes('atlas-web, atlas-api')), facts().join(' | '));
  assert.ok(facts().every(text => !text.includes('、')), facts().join(' | '));
  const zh = await loadApp();
  t.after(zh.close);
  const zhFacts = () => Array.from(zh.document.querySelectorAll('#issueDetailBody .detail-fact'), fact => fact.textContent);
  zh.evaluate(`{
    state.data.repositories.push({id:'repo-2',projectId:state.data.projects[0].id,name:'atlas-api',provider:'gongfeng',defaultBranch:'main'});
    const issue={...state.data.issues[0], source:'local', workflowId:'flow-1', sopMode:'sop', repositoryIds:['repo-1','repo-2']};
    state.issueDetailData={issue,comments:[]};
    state.issueDetailTab='overview';state.drawerOpen=true;renderIssueDetailTab();
  }`);
  assert.ok(zhFacts().some(text => text.includes('atlas-web、atlas-api')), zhFacts().join(' | '));
});

test('discussion posts the draft through the issue API, retains it on refresh, and respects viewers', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.router.post('/api/issues/issue-1/comments', call => ({
    ok: true, comment: { id: 'c1', authorType: 'member', authorId: 'Owner', body: call.body.body, createdAt: '2026-12-02T10:00:00Z' },
  }));
  app.evaluate(`{
    state.drawerOpen=true;
    state.issueDetailData={issue:state.data.issues[0],comments:[]};
    state.issueDetailTab='activity';
    renderIssueDetailTab();
  }`);
  const form = () => app.document.querySelector('[data-issue-comment]');
  form().elements.body.value = '<b>Acceptance reviewed.</b>';
  form().elements.body.dispatchEvent(new app.window.Event('input', { bubbles: true }));
  app.evaluate(`renderIssueDetailTab()`);
  assert.equal(form().elements.body.value, '<b>Acceptance reviewed.</b>');
  form().dispatchEvent(new app.window.Event('submit', { bubbles: true, cancelable: true }));
  await settle(4);
  const comment = app.document.querySelector('.comment-row p');
  assert.equal(comment.textContent, '<b>Acceptance reviewed.</b>');
  assert.equal(comment.children.length, 0);
  assert.equal(form().elements.body.value, '');
  app.evaluate(`{
    state.authRequired=true;state.currentUser={id:8};
    Object.assign(state.data.projects[0],{ownerId:2,members:[{userId:8,role:'viewer'}]});
    renderIssueDetailTab();
  }`);
  assert.equal(form(), null);
  assert.equal(app.router.calls.filter(c => c.method === 'POST' && c.path.endsWith('/comments')).length, 1);
});

test('issue drawer loads every tab and preserves clarification answers', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const issue = {
    ...app.evaluate('structuredClone(state.data.issues[0])'),
    source: 'tapd', externalId: 'TAPD-42',
    externalRef: { externalUrl: 'https://tapd.example/42' },
    clarification: {
      status: 'questions', summary: 'Needs browser details',
      dimensions: { goal: 80, scope: 60, acceptance: 40 },
      questions: [
        { question: 'Target browser?', options: ['Chrome', 'Firefox'], multiSelect: false },
        { question: 'Required checks?', options: ['Unit', 'E2E'], multiSelect: true },
      ],
      history: [{ role: 'assistant', content: 'Please clarify.' }],
    },
    tasks: [{ id: 'task-1', runId: 'run-1', workflowId: 'flow-1', status: 'waiting' }],
    operations: [{ action: 'updated', userName: 'Tester', createdAt: '2026-10-21T10:00:00Z' }],
  };
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'), status: 'waiting',
    workflowSnapshot: app.evaluate('structuredClone(state.data.workflows[0])'),
    nodes: { 'node-1': { status: 'succeeded', output: 'Implemented' }, 'node-2': { status: 'waiting_approval' } },
    artifacts: [{ id: 'artifact-1', name: 'Report', path: 'report.md' }],
  };
  app.router.get('/api/issues/issue-1', {
    issue, comments: [{ id: 'comment-1', authorName: 'Tester', content: 'Context', createdAt: '2026-10-21T10:00:00Z' }],
  });
  app.router.get('/api/issues/issue-1/requirement', {
    title: issue.title, description: issue.description, acceptanceCriteria: ['Charts render'],
  });
  app.router.get('/api/runs/run-1', run);
  app.router.get(/^\/api\/assistant\/sessions\?/, [{
    id: 'session-issue', projectId: 'project-1', runId: 'run-1', title: 'Issue discussion',
    messages: [], updatedAt: '2026-10-21T10:00:00Z',
  }]);
  await app.evaluate(`openIssueDetail('issue-1','clarify')`);
  await settle(5);
  const body = app.document.querySelector('#issueDetailBody');
  const first = body.querySelector('.issue-clarify-option');
  first?.click();
  const other = body.querySelector('.issue-clarify-other');
  if (other) other.value = 'Safari';
  app.evaluate(`window.__drawerDraft=captureIssueClarifyDraft(document.querySelector('#issueDetailBody'))`);
  for (const tab of ['overview', 'clarify', 'sop', 'artifacts', 'delivery', 'acceptance', 'activity', 'operations', 'conversations']) {
    app.evaluate(`state.issueDetailTab=${JSON.stringify(tab)};renderIssueDetailTab()`);
    await settle(3);
  }
  app.evaluate(`state.issueDetailTab='clarify';renderIssueDetailTab();restoreIssueClarifyDraft(document.querySelector('#issueDetailBody'),window.__drawerDraft)`);
  assert.match(app.document.querySelector('#issueDetailDrawer').textContent, /58\/100|Improve dashboard/);
});

test('issue clarification helpers handle thinking, protocol recovery, and action controls', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    const issue={...state.data.issues[0],clarification:{status:'analyzing',questions:[],history:[]}};
    state.issueDetailData={issue,comments:[],run:null,task:null,requirement:null};
    state.issueDetailTab='clarify';state.drawerOpen=true;renderIssueDetailTab();
  `);
  app.evaluate(`
    issueClarifyThinking({kind:'thinking',text:'Inspecting requirement'},'issue-1');
    issueClarifyThinking({kind:'tool',tool:'search',text:'Searching'},'issue-1');
    issueClarifyThinking({kind:'answer',text:'Draft answer'},'issue-1');
    setIssueClarifyLastError('issue-1','Temporary failure');
  `);
  const recovered = app.evaluate(`
    [
      recoverClarifyView('prefix {"summary":"Clear","questions":[],"score":88} suffix'),
      clarifyExtractProtocol('text {"result":{"summary":"Done"}}'),
      clarifyVisibleSummary('Visible summary'),
      clarifyThoughtShouldHide('submit_clarification_result payload')
    ]
  `);
  assert.ok(recovered.length === 4);
  app.evaluate(`finishIssueClarifyJob('issue-1',true);closeIssueDrawer()`);
});

test('clarification updates one row per block and restores the latest text when reopened', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    const issue = {...state.data.issues[0], clarification: {status: 'analyzing'}};
    state.issueDetailData = {issue, comments: []};
    state.issueDetailTab = 'clarify';
    state.drawerOpen = true;
    issueClarifyJobs.set(issue.id, {thinking: [], attached: true});
    renderIssueDetailTab();
  `);
  const send = event => app.evaluate(`issueClarifyThinking(${JSON.stringify(event)}, 'issue-1')`);
  const box = app.document.querySelector('#issueClarifyThinking');
  send({kind: 'thinking', blockId: 1, text: 'Read'});
  const first = box.firstElementChild;
  const text = 'Read the <file>\n再确认验收标准。';
  send({kind: 'thinking', blockId: 1, text});
  assert.equal(box.firstElementChild, first);
  assert.equal(first.querySelector('.think-text').textContent, text);
  assert.equal(first.querySelector('file'), null);
  send({kind: 'tool', tool: 'read'});
  send({kind: 'thinking', text: 'An entire unkeyed thought'});
  send({kind: 'thinking', blockId: 2, text: 'Next'});
  send({kind: 'thinking', blockId: 2, text: 'Next question'});
  send({kind: 'thinking', blockId: 3, text: 'Draft'});
  send({kind: 'thinking', blockId: 3, text: 'Draft {"summary":"done","questions":[]}'});
  app.evaluate("issueClarifyThinking({kind:'thinking', blockId:1, text:'Another issue'}, 'issue-2')");
  assert.equal(box.children.length, 4);
  assert.equal(box.querySelectorAll('.think-tool').length, 1);
  assert.equal(app.evaluate("issueClarifyJobs.get('issue-1').thinking.length"), 5);
  const rows = () => [...app.document.querySelectorAll('#issueClarifyThinking .think-text')].map(el => el.textContent);
  const expected = rows();
  assert.deepEqual([expected[0], ...expected.slice(2)], [text, 'An entire unkeyed thought', 'Next question']);
  app.evaluate("state.issueDetailTab='overview';renderIssueDetailTab();state.issueDetailTab='clarify';renderIssueDetailTab()");
  assert.deepEqual(rows(), expected);
});

for (const [pane, verify] of [
  ['sop', body => {
    const row = body.querySelector('.node-progress-row:has(.status.skipped)');
    assert.equal(row.querySelector('.status').textContent, '已跳过');
    assert.equal(row.querySelector('.node-progress-track i').style.width, '100%');
  }],
  ['acceptance', body => assert.equal(body.querySelector('.status.skipped').textContent, '已跳过')],
  ['activity', body => assert.equal(body.querySelector('.activity-row b').textContent, '节点已跳过')],
]) {
  test(`issue drawer ${pane} treats a skipped stage as terminal`, async (t) => {
    const app = await loadApp();
    t.after(app.close);
    app.evaluate(`{
      const issue={...state.data.issues[0],workflowId:'flow-1'};
      const run={...state.data.runs[0],status:'succeeded',workflowSnapshot:state.data.workflows[0],
        nodes:{'node-1':{status:'skipped'}},events:[{type:'node.skipped',timestamp:'2026-10-21T10:00:00Z',message:'未选择此分支'}]};
      const requirement={lanes:[{workflowId:'flow-1',latestRunId:run.id,started:true,stages:[{nodeId:'node-1',status:'skipped'}]}]};
      state.issueDetailData={issue,run,requirement};state.issueDetailTab=${JSON.stringify(pane)};
      state.drawerOpen=true;renderIssueDetailTab();
    }`);
    verify(app.document.querySelector('#issueDetailBody'));
  });
}

test('issue activity falls back to the frozen skip when run events are omitted', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const labels = app.evaluate(`(() => {
    const issue=state.data.issues[0];
    const run={workflowSnapshot:state.data.workflows[0],nodes:{'node-1':{status:'skipped',
      finishedAt:'2026-10-21T10:00:00Z',skipReason:'未选择此分支'}}};
    const fallback=activityPane(issue,{run});
    run.events=[{type:'node.skipped',nodeId:'node-1',timestamp:'2026-10-21T10:00:00Z',message:'已有跳过事件'}];
    return [fallback,activityPane(issue,{run})];
  })()`);
  assert.match(labels[0], /节点已跳过/);
  assert.match(labels[0], /Implement · 未选择此分支/);
  assert.equal(labels[1].match(/节点已跳过/g)?.length, 1);
  assert.match(labels[1], /已有跳过事件/);
});

// The attachment preview and HTML prototype modals open from inside the issue
// drawer, so their stacking must sit above .drawer (z-index:2000); otherwise
// the drawer covers the modal and the editor cannot be focused (see the
// review on z-index:1200 being below the drawer).
test('attachment preview and HTML prototype modals stack above the issue drawer', async () => {
  const css = await readFile(path.join(WEB_ROOT, 'platform.css'), 'utf8');
  const dom = new JSDOM(`<!doctype html><style>${css}</style><body>
    <div id="issueDetailDrawer" class="drawer"><div class="drawer-backdrop"></div><aside class="drawer-panel"></aside></div>
    <dialog class="modal req-asset-preview-modal" id="reqAssetPreviewModal"></dialog>
    <div class="modal req-html-proto-modal" id="reqHtmlProtoModal"></div>
  </body>`);
  const { document, getComputedStyle } = dom.window;
  const drawerZ = Number(getComputedStyle(document.querySelector('.drawer')).zIndex);
  assert.ok(Number.isFinite(drawerZ) && drawerZ > 0, `drawer exposes a stacking z-index (got ${drawerZ})`);
  for (const selector of ['.req-asset-preview-modal', '.req-html-proto-modal']) {
    const modalZ = Number(getComputedStyle(document.querySelector(selector)).zIndex);
    assert.ok(Number.isFinite(modalZ), `${selector} exposes a z-index (got ${modalZ})`);
    assert.ok(modalZ > drawerZ, `${selector} z-index ${modalZ} must stack above the drawer (${drawerZ})`);
  }
  dom.window.close();
});

test('the activity tab selected while a requirement loads stays open', async t => {
  const app = await loadApp();
  t.after(app.close);
  const issue = { id: 'shift-handoff', projectId: 'project-1', title: 'Shift handoff', status: 'backlog' };
  let finish;
  const response = new Promise(resolve => { finish = resolve; });
  app.router.get('/api/issues/' + issue.id, () => response);
  const opening = app.evaluate("openIssueDetail('shift-handoff')");
  app.document.querySelector('[data-dtab="activity"]').click();
  finish({ issue, comments: [{ id: 'receipt', authorId: 'Owner', body: 'Read at shift change', createdAt: '2026-12-02T00:00:00Z' }] });
  await opening;
  assert.equal(app.evaluate('state.issueDetailTab'), 'activity');
  assert.match(app.document.querySelector('#issueDetailBody').textContent, /Read at shift change/);
});

test('triggering from the drawer waits for an attachment upload started there', async t => {
  const app = await loadApp();
  t.after(app.close);
  const flow = { id: 'project-delivery', name: 'Project delivery', projectId: 'project-1', status: 'published', publishedRevision: 1 };
  const issue = { id: 'drawer-up', projectId: 'project-1', number: 9, title: '抽屉上传', description: '', status: 'todo',
    priority: 'medium', source: 'local', repositoryIds: ['repo-1'], workflowId: flow.id, sopMode: 'sop' };
  const order = [];
  let finishUpload;
  app.router.get('/api/issues/drawer-up', () => ({ issue, comments: [], attachments: [] }));
  app.router.get('/api/issues/drawer-up/requirement', {});
  app.router.get('/api/issues/drawer-up/attachments', []);
  app.router.post('/api/issues/drawer-up/attachments', () => {
    order.push('upload');
    return new Promise(resolve => { finishUpload = resolve; });
  }, 201);
  app.router.post('/api/issues/drawer-up/dispatch-preflight', () => {
    order.push('preflight');
    return { workflowId: flow.id, steps: [], repositories: [] };
  });
  app.router.post('/api/issues/drawer-up/dispatch', () => { order.push('dispatch'); return { id: 'task-9', issueId: issue.id, workflowId: flow.id, status: 'queued' }; });
  app.evaluate(`state.projectFilter='project-1';state.data.issues=[${JSON.stringify(issue)}];state.data.workflows=[${JSON.stringify(flow)}];state.data.tasks=[];state.data.runs=[]`);
  await app.evaluate(`openIssueDetail('drawer-up','overview')`);
  await settle(4);

  const body = app.document.querySelector('#issueDetailBody');
  const input = body.querySelector('#issueDrawerFileInput');
  Object.defineProperty(input, 'files', { configurable: true, value: [new app.window.File(['<p>drawer</p>'], 'drawer.html', { type: 'text/html' })] });
  input.dispatchEvent(new app.window.Event('change', { bubbles: true }));
  await settle(2);
  body.querySelector('[data-dispatch-issue]').click();
  await settle(6);
  const start = app.document.querySelector('#confirmOkBtn');
  assert.equal(start.disabled, false);
  start.click();
  await settle(6);
  assert.deepEqual(order, ['upload', 'preflight'], 'the run is not started while the drawer upload runs');
  assert.match(app.document.querySelector('#toastContainer').textContent, /正在等待附件上传完成/);

  finishUpload([{ id: 'att-drawer', name: 'drawer.html', kind: 'html', size: 13 }]);
  await settle(8);
  assert.deepEqual(order, ['upload', 'preflight', 'dispatch']);
});

test('an upload that fails while the retrigger confirmation is open stops the run', async t => {
  const app = await loadApp();
  t.after(app.close);
  const flow = { id: 'project-delivery', name: 'Project delivery', projectId: 'project-1', status: 'published', publishedRevision: 1 };
  const issue = { id: 'drawer-re', projectId: 'project-1', number: 10, title: '重新触发', description: '', status: 'in_progress',
    priority: 'medium', source: 'local', repositoryIds: ['repo-1'], workflowId: flow.id, sopMode: 'sop' };
  const task = { id: 'task-old', issueId: issue.id, workflowId: flow.id, status: 'failed' };
  const order = [];
  app.router.post('/api/issues/drawer-re/dispatch-preflight', () => {
    order.push('preflight');
    return { workflowId: flow.id, steps: [], repositories: [] };
  });
  app.router.post('/api/issues/drawer-re/dispatch', () => { order.push('dispatch'); return { ...task, id: 'task-new', status: 'queued' }; });
  app.evaluate(`state.projectFilter='project-1';state.data.issues=[${JSON.stringify(issue)}];state.data.workflows=[${JSON.stringify(flow)}];state.data.tasks=[${JSON.stringify(task)}];state.data.runs=[]`);
  app.evaluate(`window.pendingUpload=Promise.withResolvers();trackIssueAttachmentUpload('drawer-re',window.pendingUpload.promise)`);

  const retrigger = app.evaluate(`retriggerIssue('drawer-re')`);
  await settle(6);
  assert.deepEqual(order, ['preflight']);
  app.evaluate(`window.pendingUpload.resolve(false)`);
  await settle(2);
  app.document.querySelector('#confirmOkBtn').click();
  await retrigger;
  await settle(4);
  assert.deepEqual(order, ['preflight'], 'a run is not started after an upload failed during the confirmation');
});

test('a late attachment upload updates its own requirement', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.router.get('/api/issues/issue-a/attachments', []);
  app.router.get('/api/issues/issue-b/attachments', [
    { id: 'existing-b', name: 'brief.md', kind: 'markdown' },
  ]);
  let finishUpload;
  app.router.post('/api/issues/issue-a/attachments', () => new Promise(resolve => {
    finishUpload = resolve;
  }), 201);

  app.evaluate("setupIssueEditRichInput({id:'issue-a'})");
  const uploading = app.evaluate("addIssueEditFiles([new File(['Design notes'], 'spec.md', {type:'text/markdown'})])");
  await settle();
  assert.equal(typeof finishUpload, 'function');

  app.evaluate("setupIssueEditRichInput({id:'issue-b'})");
  await settle();
  finishUpload([{ id: 'new-a', name: 'spec.md', kind: 'markdown', size: 12 }]);
  await uploading;

  const edit = structuredClone(app.evaluate('issueEditAttachmentsState.items'));
  assert.deepEqual(edit.map(a => a.id), ['existing-b']);
});

test('requirement navigation groups delivery and records, and opens chat for new questions', async t => {
  const app = await loadApp();
  t.after(app.close);
  const d = app.document;
  const issue = { id: 'guided', projectId: 'project-1', title: 'Queue report', status: 'backlog' };
  app.router.get('/api/issues/guided', () => ({issue, comments: []}));
  app.router.get('/api/issues/guided/conversations', () => [{id:'chat1',title:'Reporting rules'}]);
  await app.evaluate("openIssueDetail('guided','overview')");
  assert.deepEqual([...d.querySelectorAll('#issueDetailTabs button')].map(b=>b.dataset.dtab), ['overview','conversations','sop','activity']);
  assert.equal(d.querySelector('[data-dtab="clarify"],#issueDetailBody [data-start-clarify]'),null);
  assert.equal(d.querySelector('#issueDetailSections [data-section]:not([hidden])'),null);
  for(const [section,leaves] of [['sop',['artifacts','delivery','acceptance']],['activity',['operations']]]){
    const tab=d.querySelector('#issueDetailTabs [data-dtab="'+section+'"]');
    tab.click();
    assert.equal(d.querySelector('#issueDetailSections [data-section]:not([hidden])').dataset.section,section);
    for(const leaf of leaves){
      const btn=d.querySelector('#issueDetailSections [data-dtab="'+leaf+'"]');
      btn.click();
      assert.equal(app.evaluate('state.issueDetailTab'),leaf);
      assert.equal(tab.getAttribute('aria-selected'),'true');
      assert.equal(btn.getAttribute('aria-pressed'),'true');
    }
  }
  d.querySelector('[data-dtab="conversations"]').click();
  await settle();
  assert.ok(d.querySelector('#issueDetailBody a[href*="chatIssue=guided"]'));
  assert.ok(d.querySelector('#issueDetailBody a[href*="chatSession=chat1"]'));
  assert.equal(d.querySelector('#issueDetailSections [data-section]:not([hidden])'),null);
});

test('rendering overview avoids unrelated pane work and preserves pending history', async t => {
  const app=await loadApp(); t.after(app.close);
  app.evaluate(`{
    const issue={...state.data.issues[0],clarification:{status:'in_progress',history:[{role:'user',content:'CSV report'}]}};
    state.issueDetailData={issue,comments:[]};state.drawerOpen=true;state.issueDetailTab='overview';
    artifactsPane=()=>{throw new Error('unexpected artifacts render')};
    renderIssueDetailTab();
  }`);
  assert.ok(app.document.querySelector('#issueDetailBody [data-start-clarify]'));
  app.evaluate("setIssueClarifyTab();renderIssueDetailTab()");
  assert.equal(app.document.querySelector('#issueDetailTabs .active').dataset.dtab,'conversations');
});

test('a successful run opens its artifacts directly without retriggering', async t => {
  const app=await loadApp(); t.after(app.close);
  app.evaluate(`{
    const issue={...state.data.issues[0],status:'done',sopMode:'sop',workflowId:'flow-1'};
    const run={id:'result-run',status:'succeeded',workflowId:'flow-1',artifacts:[{id:'a1',nodeId:'demo',name:'Proof',path:'proof.csv',size:25}]};
    state.issueDetailData={issue,run,comments:[]};state.drawerOpen=true;state.issueDetailTab='overview';
    renderIssueDetailTab();
  }`);
  const btn=app.document.querySelector('#issueDetailBody [data-review-results]');
  assert.ok(btn);
  assert.equal(btn.dataset.reviewResults,'artifacts');
  btn.click();
  assert.equal(app.evaluate('state.issueDetailTab'),'artifacts');
  assert.equal(app.document.activeElement.dataset.dtab,'artifacts');
});

test('the drawer reads independent sections together and discards requests superseded by another issue', async t => {
  const app=await loadApp(); t.after(app.close);
  const slow={id:'first',projectId:'project-1',title:'Pending',deletionBlock:{taskId:'other-task'}};
  const next={id:'second',projectId:'project-1',title:'Ready',source:'github',externalRef:{source:'github',externalId:'21'}};
  app.evaluate("state.data.tasks=[{id:'task',issueId:'first',runId:'old-run'}];state.data.runs=[]");
  const releases=[];
  const pending=()=>new Promise(resolve=>releases.push(resolve));
  app.router.get('/api/issues/first',{issue:slow});
  const paths=['/api/issues/first/requirement','/api/runs/old-run','/api/tasks/other-task'];
  for(const path of paths)app.router.get(path,pending);
  app.router.get('/api/issues/second',{issue:next});
  app.router.get('/api/issues/second/requirement',{});
  const opening=app.evaluate("openIssueDetail('first')");
  await settle();
  const reads=app.router.calls.filter(call=>paths.includes(call.path));
  assert.equal(reads.length,3);
  assert.ok(reads.every(c=>c.options.signal&&!c.options.signal.aborted));
  await app.evaluate("openIssueDetail('second','overview')");
  assert.ok(reads.every(c=>c.options.signal.aborted));
  await opening;
  for(const release of releases)release({id:'old-run',status:'running'});
  await settle();
  assert.equal(app.evaluate('state.data.runs.length'),0);
  assert.equal(app.evaluate('state.issueDetailData.issue.id'),'second');
  assert.equal(app.document.querySelector('#issueDetailTitle').textContent,'Ready');
  assert.match(app.document.querySelector('[data-tracker-push]').textContent,/GitHub/);
});

test('detail retry recovers on the requested tab and close cancels pending reads', async t => {
  const app=await loadApp();t.after(app.close);
  const path='/api/issues/recover';
  app.router.get(path,{error:'temporarily unavailable'},503);
  await app.evaluate("openIssueDetail('recover','activity')");
  const d=app.document;
  assert.match(d.querySelector('#issueDetailBody [role=alert]').textContent,/temporarily unavailable/);
  app.router.get(path,{issue:{id:'recover',projectId:'project-1',title:'Restored'},comments:[]});
  app.router.get(path+'/requirement',{});
  d.querySelector('#issueDetailBody [role=alert] button').click();
  await settle();
  assert.equal(app.evaluate('state.issueDetailData.issue.title'),'Restored');
  assert.equal(d.querySelector('#issueDetailTabs [aria-selected=true]').dataset.dtab,'activity');
  app.router.get(path,()=>new Promise(()=>{}));
  const opening=app.evaluate("openIssueDetail('recover')");
  app.evaluate("closeIssueDrawer()");
  await opening;
  assert.equal(app.router.calls.filter(c=>c.path===path).at(-1).options.signal.aborted,true);
  assert.equal(d.querySelector('#issueDetailDrawer').getAttribute('aria-hidden'),'true');
});

test('unavailable progress does not invite duplicate dispatch and can be reloaded', async t => {
  const app=await loadApp();t.after(app.close);
  const d=app.document;
  app.evaluate("state.data.tasks=[{id:'task',issueId:'recheck',runId:'blocked'}];state.data.runs=[]");
  const issue={id:'recheck',projectId:'project-1',title:'Check delivery',sopMode:'sop',status:'todo',workflowId:'flow-1'};
  app.router.get('/api/issues/recheck',{issue});
  app.router.get('/api/issues/recheck/requirement',{});
  app.router.get('/api/runs/blocked',{error:'down'},502);
  await app.evaluate("openIssueDetail('recheck','overview')");
  assert.equal(app.evaluate('state.issueDetailData.runUnavailable'),true);
  assert.equal(d.querySelector('#issueDetailBody [data-dispatch-issue]:enabled'),null);
  app.router.get('/api/runs/blocked',{id:'blocked',status:'succeeded',workflowId:'flow-1'});
  d.querySelector('#issueDetailStatus button').click();
  await settle();
  assert.equal(app.evaluate('state.issueDetailData.run.status'),'succeeded');
  assert.equal(d.querySelector('#issueDetailStatus button'),null);
  assert.ok(d.querySelector('[data-review-results]'));
});

test('top-level tabs support keyboard movement while preserving delivery sub-navigation', async t=>{
  const app=await loadApp();t.after(app.close);
  const d=app.document;
  app.router.get('/api/issues/keys',{issue:{id:'keys',projectId:'project-1',title:'Keyboard'}});
  app.router.get('/api/issues/keys/requirement',{});
  await app.evaluate("openIssueDetail('keys','overview')");
  const keys=[['ArrowLeft','activity'],['ArrowRight','overview'],['End','activity'],['ArrowLeft','sop'],['Home','overview']];
  for(const [key,target] of keys){
    const button=d.querySelector('#issueDetailTabs [aria-selected=true]');
    button.dispatchEvent(new app.window.KeyboardEvent('keydown',{key,bubbles:true,cancelable:true}));
    assert.equal(d.querySelectorAll('#issueDetailTabs [tabindex="0"]').length,1);
    assert.equal(d.activeElement.dataset.dtab,target);
    assert.equal(d.querySelector('#issueDetailBody').getAttribute('aria-labelledby'),d.activeElement.id);
  }
});

test('detail and requirement requests encode the entire tracker identifier as a single path segment', async t => {
  const app = await loadApp();
  t.after(app.close);
  const id = 'release/26 #40?d=1';
  const path = '/api/issues/release%2F26%20%2340%3Fd%3D1';
  app.router.get(path, {issue: {id, projectId: 'project-1', title: 'Import'}, comments: []});
  app.router.get(path + '/requirement', {overall: {status: 'active'}});
  await app.evaluate("openIssueDetail('release/26 #40?d=1', 'overview')");
  const calls = app.router.calls.filter(c => c.path.startsWith(path));
  assert.deepEqual(calls.map(c => c.path + c.search), [path, path + '/requirement']);
  assert.equal(app.evaluate('state.issueDetailData.requirement.overall.status'), 'active');
});
