import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[㐀-鿿]/;
// Names a person gave the LOOP, its steps and the requirement. English mode
// must show them as typed, never rewrite pieces of them.
const LOOP_NAME = '走查缺陷修复 LOOP（五执行器）';
const USER_DATA = [LOOP_NAME, '测试验证', '人工验收', '开发实现', '发起 MR', 'count_words 多个空格和换行计数错误', '只看测试报告'];

const run = {
  id: 'run-gate', projectId: 'p1', status: 'waiting', workflowId: 'sweep-fix', createdAt: '2026-11-29T02:00:00Z',
  executionContext: { responsibleUserId: 7, projectId: 'p1', issueId: 'gh-3' },
  workflowSnapshot: {
    id: 'sweep-fix', name: LOOP_NAME, version: 1, revision: 1,
    nodes: [
      { id: 'implement', name: '开发实现', type: 'agent' },
      { id: 'test', name: '测试验证', type: 'agent' },
      { id: 'skipped', name: '跳过的分支', type: 'agent' },
      { id: 'accept', name: '人工验收', type: 'approval', rejectTo: 'implement', taskPrompt: '只看测试报告' },
      { id: 'mr', name: '发起 MR', type: 'agent' },
    ],
    edges: [
      { source: 'implement', target: 'test' }, { source: 'test', target: 'accept' },
      { source: 'skipped', target: 'accept' }, { source: 'accept', target: 'mr' },
    ],
  },
  nodes: {
    implement: { status: 'succeeded' }, test: { status: 'succeeded' },
    skipped: { status: 'skipped' }, accept: { status: 'waiting_approval' },
  },
};

async function approvalCard(lang) {
  const app = await loadApp({ lang });
  app.router.get('/api/runs/run-gate', run);
  app.router.get('/api/runs', [run]);
  app.router.get('/api/tasks', []);
  app.router.get('/api/issues', []);
  const waitingSince = new Date(Date.now() - 20 * 1000).toISOString();
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];state.projectFilter='p1';
    state.data.issues=[{id:'gh-3',projectId:'p1',number:3,source:'github',title:'count_words 多个空格和换行计数错误'}];
    state.data.runs=[${JSON.stringify({ ...run, events: [{ type: 'gate.waiting', nodeId: 'accept', timestamp: waitingSince }] })}];
    state.data.tasks=[{id:'task-3',runId:'run-gate',issueId:'gh-3',status:'running'}];
  `);
  await app.evaluate('renderApprovals(true)');
  const card = app.document.querySelector('#approvalList .ap-card');
  if (!card) throw new Error('no card: ' + app.document.querySelector('#approvalList')?.textContent + ' calls=' + JSON.stringify(app.router.calls.map(c => c.path)));
  const html = card.outerHTML;
  const reason = app.evaluate(`approvalWaitReason(state.data.runs[0],'accept')`);
  return { app, html, reason };
}

// Runs the real i18n.js pass (with its MutationObserver) over rendered markup.
async function translatedInEnglish(html) {
  const dom = new JSDOM('<!doctype html><html data-lang="en"><body></body></html>', {
    runScripts: 'outside-only', url: 'http://127.0.0.1/',
  });
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file })
      .runInContext(dom.getInternalVMContext());
  }
  const host = dom.window.document.createElement('div');
  host.innerHTML = html;
  dom.window.document.body.appendChild(host);
  await new Promise(r => setTimeout(r, 30));
  return { dom, card: host.firstElementChild };
}

const squash = s => s.replace(/\s+/g, ' ').trim();

test('English approvals card shows a whole English gate reason and keeps LOOP and step names as typed', async (t) => {
  const { app, html } = await approvalCard('en');
  t.after(app.close);
  const { dom, card } = await translatedInEnglish(html);
  t.after(() => dom.window.close());
  const reason = [...card.querySelectorAll('.callout-section')]
    .find(s => s.querySelector('.callout-label')?.textContent === 'Why approval is needed');
  assert.ok(reason, `no translated reason label in: ${squash(card.textContent)}`);
  assert.equal(squash(reason.querySelector('.callout-text').textContent),
    `The LOOP “${LOOP_NAME}” has a human approval gate at this step: “测试验证” is done, and a member with access needs to check the results and approve. ` +
    'Approving continues to “发起 MR”; if it does not pass, send it back to “开发实现” to redo. Approval requirements: 只看测试报告');
  const meta = squash(card.querySelector('.ap-meta').textContent);
  assert.match(meta, /Stuck at “人工验收”/);
  assert.match(meta, /Just started waiting/);
  assert.equal(squash(card.querySelector('[data-reject]').textContent), 'Send back to “开发实现” and rerun downstream');
  // Apart from the user's own names, nothing on the card is left in Chinese.
  let rest = card.textContent;
  for (const name of USER_DATA) rest = rest.split(name).join('');
  assert.ok(!HAN.test(rest), `Chinese left on the English card: ${squash(rest).match(/.{0,30}[㐀-鿿].{0,30}/)?.[0]}`);
});

test('Chinese approvals card keeps the original gate reason and stuck-at line', async (t) => {
  const { app, html, reason } = await approvalCard('zh');
  t.after(app.close);
  assert.equal(reason,
    `LOOP「${LOOP_NAME}」在这一步设置了人工门禁：「测试验证」已完成，需要有权限的成员检查结果后确认，确认后继续「发起 MR」；不通过可打回到「开发实现」重做。确认要求：只看测试报告`);
  const card = new JSDOM(html).window.document.body.firstElementChild;
  assert.match(squash(card.querySelector('.ap-meta').textContent), /·卡在「人工验收」·刚刚进入等待$/);
  assert.match(card.textContent, /为什么需要人工确认/);
  assert.equal(squash(card.querySelector('[data-reject]').textContent), '退回上游「开发实现」并重跑后续');
});

test('English approval displays the seeded welcome LOOP and its rework step in English', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const result = app.evaluate(`(() => {
    const workflow = {
      id:'welcome-workflow', name:'平台验收 · 脚本与审批', nodes:[
        {id:'prepare',name:'生成验收报告',type:'script'},
        {id:'approve',name:'请确认验收报告',type:'approval',rejectTo:'prepare'},
        {id:'finish',name:'完成验收',type:'script'},
      ],
    };
    const run={id:'run-welcome',status:'waiting',workflowSnapshot:workflow,nodes:{
      prepare:{status:'succeeded'},approve:{status:'waiting_approval'},
    }};
    return {
      reason:approvalWaitReason(run,'approve'),
      button:waitingActionButtons(run.id,'approve',run.nodes.approve,workflow.nodes[1],workflow.nodes,run),
      customized:workflowStepDisplayName(workflow,{id:'prepare',name:'用户自定义'}),
      customLoop:workflowStepDisplayName({id:'my-loop'},workflow.nodes[0]),
    };
  })()`);
  assert.match(result.reason, /The LOOP “Platform check · script & approval”/);
  assert.match(result.reason, /“Generate acceptance report” is done/);
  assert.match(result.reason, /Approving continues to “Finish acceptance”/);
  assert.match(result.button, /Send back to “Generate acceptance report” and rerun downstream/);
  assert.equal(result.customized, '用户自定义');
  assert.equal(result.customLoop, '生成验收报告');
});

test('gate reason without neighbours or LOOP name and waiting time read naturally in English', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const out = app.evaluate(`(() => {
    const lone={workflowSnapshot:{nodes:[{id:'only',name:'确认',type:'approval'}],edges:[]}};
    const two={workflowSnapshot:{name:'发布',nodes:[{id:'a',name:'构建'},{id:'b',name:'评审'},{id:'g',name:'门禁',type:'approval'}],
      edges:[{source:'a',target:'g'},{source:'b',target:'g'}]},
      nodes:{a:{status:'succeeded'},b:{status:'succeeded'}}};
    const ago=s=>({events:[{type:'gate.waiting',nodeId:'g',timestamp:new Date(Date.now()-s*1000).toISOString()}]});
    return {
      lone:approvalWaitReason(lone,'only'),
      two:approvalWaitReason(two,'g'),
      wait:[30,5*60,3600,3*3600,86400,2*86400].map(s=>waitingForText(ago(s),'g')),
      callout:approvalCalloutHTML({id:'g',name:'门禁',type:'approval',rejectTo:'a'},{status:'waiting_approval'},two.workflowSnapshot.nodes),
    };
  })()`);
  assert.equal(out.lone, 'This LOOP has a human approval gate at this step, and a member with access needs to approve. Approving ends the run.');
  assert.equal(out.two, 'The LOOP “发布” has a human approval gate at this step: “构建”, “评审” are done, and a member with access needs to check the results and approve. Approving ends the run.');
  // Run detail: the step and rework target are the user's names, kept out of fragment translation.
  assert.match(out.callout, /Step: <b data-i18n-data>门禁<\/b>/);
  assert.match(out.callout, /data-i18n-data>Send back to “构建” and rerun downstream</);
  assert.deepEqual(JSON.parse(JSON.stringify(out.wait)), ['Just started waiting', 'Waiting 5 min', 'Waiting 1 hour', 'Waiting 3 hours', 'Waiting 1 day', 'Waiting 2 days']);
});

// The reject flow's toast and dialog quote the step name the user typed, so they
// have to be built per language and kept out of fragment translation.
test('sending a run back prompts and toasts in English, with the step name as typed', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.post('/api/runs/run-gate/reject', { ok: true });
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];
    state.data.runs=${JSON.stringify([{ ...run, events: [] }])};
    const b=document.createElement('button');b.dataset.target='implement';b.dataset.targetName='开发实现';window.__rejectBtn=b;
  `);
  const pending = app.evaluate(`rejectRun('run-gate','accept',window.__rejectBtn)`);
  await new Promise(r => setTimeout(r, 50));
  const dialog = app.document.querySelector('#confirmModal');
  assert.ok(dialog?.classList.contains('open'), 'reject prompt did not open');
  assert.equal(app.document.querySelector('#confirmTitle').textContent, 'Send work back to “开发实现”');
  const message = app.document.querySelector('#confirmMessage');
  assert.equal(message.textContent, 'This resets “开发实现” and everything after it. Enter the reason:');
  assert.ok(message.hasAttribute('data-i18n-data'));
  // The title quotes the step name too: 开发实现 is a dictionary word, and the fragment pass
  // used to turn the title into “Implementation” while the message kept “开发实现”.
  assert.ok(app.document.querySelector('#confirmTitle').hasAttribute('data-i18n-data'));
  const { dom: header, card: translatedHeader } = await translatedInEnglish(app.document.querySelector('.confirm-header-text').outerHTML);
  t.after(() => header.window.close());
  assert.equal(translatedHeader.querySelector('#confirmTitle').textContent, 'Send work back to “开发实现”');
  assert.equal(translatedHeader.querySelector('#confirmMessage').textContent, 'This resets “开发实现” and everything after it. Enter the reason:');
  // The input label defaults to the title, so it must keep the step name as typed as well.
  const label = app.document.querySelector('#confirmPromptLabel');
  assert.equal(label.textContent, 'Send work back to “开发实现”');
  assert.ok(label.hasAttribute('data-i18n-data'), 'prompt label must not be re-translated piecewise');
  const { dom: promptWrap, card: translatedWrap } = await translatedInEnglish(app.document.querySelector('#confirmPromptWrap').outerHTML);
  t.after(() => promptWrap.window.close());
  assert.equal(translatedWrap.querySelector('#confirmPromptLabel').textContent, 'Send work back to “开发实现”');
  app.document.querySelector('#confirmOkBtn').click();
  await pending;
  await new Promise(r => setTimeout(r, 50));
  const last = [...app.document.querySelectorAll('.toast-item-msg')].pop();
  assert.ok(last, 'no toast after rejecting');
  assert.equal(last.textContent, 'Sent back to “开发实现”. Rerunning downstream');
  assert.ok(last.hasAttribute('data-i18n-data'), 'toast message must not be re-translated piecewise');
  const call = app.router.calls.find(c => c.path === '/api/runs/run-gate/reject');
  assert.equal(call?.body?.targetId, 'implement');
  assert.equal(call?.body?.reason, 'Verification failed — fix it upstream and resubmit');
});

test('bulk approve and bulk reject report counts in English', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.post(/\/api\/runs\/[^/]+\/approve$/, { ok: true });
  app.router.post(/\/api\/runs\/[^/]+\/reject$/, { ok: true });
  const runs = ['run-a', 'run-b'].map(id => ({ ...run, id, events: [] }));
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];
    state.data.runs=${JSON.stringify(runs)};
    state.approvalItems=${JSON.stringify(runs)};
    approvalSelection().add(approvalKey('run-a','accept'));approvalSelection().add(approvalKey('run-b','accept'));
  `);
  const toasts = () => [...app.document.querySelectorAll('.toast-item-msg')].map(e => e.textContent);
  const approve = app.evaluate(`batchApproveApprovals()`);
  await new Promise(r => setTimeout(r, 50));
  app.document.querySelector('#confirmOkBtn').click();
  await approve;
  await new Promise(r => setTimeout(r, 50));
  assert.equal(toasts().pop(), 'Approved 2 runs');
  assert.equal(app.router.calls.filter(c => /\/approve$/.test(c.path)).length, 2);

  app.evaluate(`
    state.approvalItems=${JSON.stringify(runs)};
    approvalSelection().add(approvalKey('run-a','accept'));approvalSelection().add(approvalKey('run-b','accept'));
  `);
  const reject = app.evaluate(`batchRejectApprovals()`);
  await new Promise(r => setTimeout(r, 50));
  app.document.querySelector('#confirmOkBtn').click();
  await reject;
  await new Promise(r => setTimeout(r, 50));
  assert.equal(toasts().pop(), 'Sent back 2 runs');
  const last = [...app.document.querySelectorAll('.toast-item-msg')].pop();
  assert.ok(last.hasAttribute('data-i18n-data'));
});

test('the next dialog after a reject prompt translates its own title again', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const prompt = app.evaluate(`afPrompt({title:'退回上游「开发实现」重做',titleData:true,message:'x',messageData:true})`);
  await new Promise(r => setTimeout(r, 20));
  assert.ok(app.document.querySelector('#confirmTitle').hasAttribute('data-i18n-data'));
  assert.ok(app.document.querySelector('#confirmPromptLabel').hasAttribute('data-i18n-data'));
  app.document.querySelector('#confirmCancelBtn').click();
  await prompt;
  const confirm = app.evaluate(`afConfirm({title:'操作确认',message:'确定要继续吗？'})`);
  await new Promise(r => setTimeout(r, 20));
  assert.ok(!app.document.querySelector('#confirmTitle').hasAttribute('data-i18n-data'), 'title marker leaked into the next dialog');
  assert.ok(!app.document.querySelector('#confirmMessage').hasAttribute('data-i18n-data'), 'message marker leaked into the next dialog');
  app.document.querySelector('#confirmCancelBtn').click();
  await confirm;
  // A later prompt with its own label (or no titleData) translates that label normally.
  const next = app.evaluate(`afPrompt({title:'重命名',label:'新名称'})`);
  await new Promise(r => setTimeout(r, 20));
  assert.ok(!app.document.querySelector('#confirmPromptLabel').hasAttribute('data-i18n-data'), 'label marker leaked into the next prompt');
  app.document.querySelector('#confirmCancelBtn').click();
  await next;
  const own = app.evaluate(`afPrompt({title:'退回上游「开发实现」重做',titleData:true,label:'返工原因'})`);
  await new Promise(r => setTimeout(r, 20));
  assert.ok(app.document.querySelector('#confirmTitle').hasAttribute('data-i18n-data'));
  assert.ok(!app.document.querySelector('#confirmPromptLabel').hasAttribute('data-i18n-data'), 'an explicit label is not user data');
  app.document.querySelector('#confirmCancelBtn').click();
  await own;
});

test('bulk bar reads in English and keeps the count in sync', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  const runs = ['run-a', 'run-b', 'run-c'].map(id => ({ ...run, id, events: [] }));
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];
    state.data.runs=${JSON.stringify(runs)};state.approvalItems=state.data.runs;
  `);
  const bar = app.evaluate(`approvalBatchBarHTML(state.approvalItems)`);
  const host = app.document.createElement('div');host.innerHTML = bar;
  assert.equal(squash(host.querySelector('.ap-batch-all').textContent), 'Select all 3 approvable');
  assert.equal(host.querySelector('[data-ap-batch-count]').textContent, '0 selected');
  assert.equal(host.querySelector('.ap-batch-tip').textContent, 'Each run is approved in turn; results are summed up');
  assert.equal(host.querySelector('[data-ap-batch-reject]').textContent, 'Send back upstream');
  assert.equal(host.querySelector('[data-ap-batch-approve]').textContent, 'Approve selected');
  assert.ok(!HAN.test(host.textContent), squash(host.textContent));
  app.document.querySelector('#approvalBatch')?.remove();
  host.id = 'approvalBatch';app.document.body.appendChild(host);
  app.evaluate(`approvalSelection().add(approvalKey('run-a','accept'));approvalSelection().add(approvalKey('run-c','accept'));refreshApprovalBatchUI()`);
  assert.equal(host.querySelector('[data-ap-batch-count]').textContent, '2 selected');
});

// The failure summary is marked as user data (it quotes LOOP names), so the server's
// Chinese error has to be translated before it is joined in, or English mode shows it raw.
test('bulk approve failures keep the LOOP name and translate the server error in English', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.post('/api/runs/run-a/approve', { ok: true });
  app.router.post('/api/runs/run-b/approve', { status: 409, body: { error: '工作项已交付闭环，请先重新打开后再触发 LOOP' } });
  const runs = ['run-a', 'run-b'].map(id => ({ ...run, id, events: [] }));
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];
    state.data.runs=${JSON.stringify(runs)};state.approvalItems=state.data.runs;
    approvalSelection().add(approvalKey('run-a','accept'));approvalSelection().add(approvalKey('run-b','accept'));
  `);
  const approve = app.evaluate(`batchApproveApprovals()`);
  await new Promise(r => setTimeout(r, 50));
  app.document.querySelector('#confirmOkBtn').click();
  await approve;
  await new Promise(r => setTimeout(r, 50));
  const last = [...app.document.querySelectorAll('.toast-item-msg')].pop();
  assert.equal(last.textContent, `Approved 1, 1 failed: ${LOOP_NAME}: Work item is delivered. Reopen it before triggering a LOOP`);
  assert.ok(last.hasAttribute('data-i18n-data'));
});

test('bulk approve failures stay in Chinese in Chinese mode', async (t) => {
  const app = await loadApp({ lang: 'zh' });
  t.after(app.close);
  app.router.post('/api/runs/run-a/approve', { status: 409, body: { error: '工作项已交付闭环，请先重新打开后再触发 LOOP' } });
  const runs = [{ ...run, id: 'run-a', events: [] }];
  app.evaluate(`
    state.currentUser={id:7,loginName:'reviewer'};
    state.data.projects=[{id:'p1',key:'SWP',name:'Sweep',ownerId:7,members:[]}];
    state.data.runs=${JSON.stringify(runs)};state.approvalItems=state.data.runs;
    approvalSelection().add(approvalKey('run-a','accept'));
  `);
  const approve = app.evaluate(`batchApproveApprovals()`);
  await new Promise(r => setTimeout(r, 50));
  app.document.querySelector('#confirmOkBtn').click();
  await approve;
  await new Promise(r => setTimeout(r, 50));
  const last = [...app.document.querySelectorAll('.toast-item-msg')].pop();
  assert.equal(last.textContent, `已通过 0 条，1 条失败：${LOOP_NAME}：工作项已交付闭环，请先重新打开后再触发 LOOP`);
});
