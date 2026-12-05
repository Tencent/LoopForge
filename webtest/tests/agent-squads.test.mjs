import assert from 'node:assert/strict';
import test from 'node:test';
import {loadApp} from '../lib/load-app.mjs';

test('squad form sends the chosen opener, allowed teammates, project and budget', async t => {
  const app = await loadApp();
  t.after(app.close);
  app.evaluate(`
    state.data.agents = [
      {id:'writer',name:'Writer',projectId:'project-1'},
      {id:'audit',name:'Audit',projectId:'other',shared:true},
      {id:'hidden',name:'Hidden',projectId:'other'}
    ];
    showRunDetail = () => {};
    bindSquadForm();
  `);
  const get = id => app.document.getElementById(id);
  get('openAgentSquad').click();
  const checkboxes = [...get('squadMembers').querySelectorAll('input')];
  assert.deepEqual(checkboxes.map(el => el.value), ['writer', 'audit']);
  assert.equal(get('startAgentSquad').disabled, true);
  checkboxes.forEach(el => el.click());
  get('squadFirst').value = 'audit';
  get('squadLimit').value = '3';
  get('squadGoal').value = 'Verify the bill';
  app.router.post('/api/runs', {id:'run-squad', status:'running'});
  await get('squadForm').onsubmit({preventDefault() {}});
  const call = app.router.calls.find(c => c.method === 'POST' && c.path === '/api/runs');
  assert.deepEqual(call.body, {
    projectId:'project-1', input:'Verify the bill',
    squad:{memberIds:['audit','writer'],maxTurns:3,sandboxProfileId:''},
  });
});

test('squad stream follows the current route after a handoff or rewind', async t => {
  const app = await loadApp();
  t.after(app.close);
  const result = app.evaluate(`
    state.activeRun = {id:'s',workflowSnapshot:{id:'agent-squad',squad:{},nodes:[{id:'stale'}]},nodes:{stale:{status:'failed'}}};
    mergeLiveRun('s',{id:'s',workflowSnapshot:{id:'agent-squad',squad:{},nodes:[{id:'new'}]},nodes:{new:{status:'running'}}},{})
  `);
  assert.deepEqual(Object.keys(result.nodes), ['new']);
  assert.equal(result.workflowSnapshot.nodes[0].id, 'new');
});

test('English squad form translates the goal label and the auto sandbox option', async t => {
  const app = await loadApp({lang:'en'});
  t.after(app.close);
  app.evaluate(`
    state.data.agents = [{id:'writer',name:'Writer',projectId:'project-1'},{id:'audit',name:'Audit',projectId:'project-1'}];
    showRunDetail = () => {};
    bindSquadForm();
  `);
  const get = id => app.document.getElementById(id);
  get('openAgentSquad').click();
  await new Promise(resolve => setTimeout(resolve, 50));
  assert.equal(app.document.querySelector('label[for="squadGoal"]').textContent.trim(), 'Goal');
  assert.equal(get('squadSandbox').options[0].textContent, 'Auto select');
  assert.equal(get('squadSandbox').options[0].value, '');
  assert.doesNotMatch(get('squadForm').textContent, /任务目标|自动选择/);
});

test('squad approvals can return to the previous turn and an exhausted handoff is not shown as delivered', async (t) => {
  const app = await loadApp({lang:'en'});
  t.after(app.close);
  const result = app.evaluate(`(() => {
    const first = {id:'turn-one', name:'Write', type:'agent'};
    const second = {id:'turn-two', name:'Review', type:'agent'};
    const nodes = [first,second];
    const run={id:'review',workflowSnapshot:{squad:{maxTurns:2,members:[{id:'writer',name:'Writer'}]},nodes,edges:[{source:first.id,target:second.id}]},
      nodes:{'turn-one':{status:'succeeded'},'turn-two':{status:'failed',squadDecision:{action:'handoff',to:'writer',summary:'Check again'}}}};
    return {target:reworkTarget(second,nodes,run)?.id, first:reworkTarget(first,nodes,run), regular:reworkTarget(second,nodes),
      history:squadHistoryHTML(run)};
  })()`);
  assert.equal(result.target,'turn-one');
  assert.equal(result.first,null);
  assert.equal(result.regular,null);
  assert.match(result.history,/Turn limit reached/);
  assert.doesNotMatch(result.history,/Handoff to Writer/);
});

test('English squad history keeps role names and handoff summaries as written', async (t) => {
  const app = await loadApp({lang:'en'});
  t.after(app.close);
  const summary = '写手已完成 note.md（仓库根），工作分支 feature/x，提交已推送。';
  app.evaluate(`(() => {
    const nodes = [{id:'turn-one', name:'1 · 写手', type:'agent'},{id:'turn-two', name:'2 · 审阅', type:'agent'}];
    const run={id:'r',workflowSnapshot:{squad:{maxTurns:4,members:[{id:'sq-reviewer',name:'审阅'}]},nodes,edges:[]},
      nodes:{'turn-one':{status:'succeeded',squadDecision:{action:'handoff',to:'sq-reviewer',summary:${JSON.stringify(summary)}}}}};
    const host=document.createElement('div');host.id='squadHost';host.innerHTML=squadHistoryHTML(run);document.body.appendChild(host);
  })()`);
  const { document, window } = app;
  // Translate the rows the way i18n.js's MutationObserver would.
  const english = el => [...el.childNodes].map(n => n.nodeType === 3 ? window.lfTranslate(n.textContent) : n.closest?.('[data-i18n-data],[data-i18n-skip]') ? n.textContent : english(n)).join('');
  const rows = [...document.querySelectorAll('#squadHost li')];
  assert.equal(window.lfTranslate(summary) === summary, false, 'the dictionary would rewrite this summary');
  assert.equal(english(rows[0]), `1 · 写手 · Handoff to 审阅${summary}`);
  assert.equal(english(rows[1]).startsWith('2 · 审阅 · '), true);
});

test('English squad history keeps role names that equal dictionary keys, translated by the real i18n.js', async (t) => {
  const { readFile } = await import('node:fs/promises');
  const path = await import('node:path');
  const vm = await import('node:vm');
  const { JSDOM } = await import('jsdom');
  const { WEB_ROOT } = await import('../lib/load-app.mjs');
  const app = await loadApp({lang:'en'});
  t.after(app.close);
  // Every role name and the summary below is also a whole dictionary key.
  const html = app.evaluate(`(() => {
    const nodes = [{id:'t1', name:'1 · 需求分析师', type:'agent'},{id:'t2', name:'代码审查员', type:'agent'},{id:'t3', name:'3 · 测试工程师', type:'agent'}];
    const members = [{id:'pm',name:'需求分析师'},{id:'cr',name:'代码审查员'},{id:'qa',name:'测试工程师'}];
    const run={id:'r',workflowSnapshot:{squad:{maxTurns:3,members},nodes,edges:[]},
      nodes:{t1:{status:'succeeded',squadDecision:{action:'handoff',to:'cr',summary:'代码审查'}},
             t2:{status:'succeeded',squadDecision:{action:'handoff',to:'qa',summary:'请测试 invoice.py'}},
             t3:{status:'failed',squadDecision:{action:'handoff',to:'pm',summary:'需求分析师'}}}};
    return squadHistoryHTML(run);
  })()`);
  const dom = new JSDOM('<html data-lang="en"><body></body></html>', { runScripts: 'outside-only', url: 'http://127.0.0.1/' });
  t.after(() => dom.window.close());
  for (const file of ['i18n-en.js', 'i18n.js']) {
    new vm.Script(await readFile(path.join(WEB_ROOT, file), 'utf8'), { filename: file }).runInContext(dom.getInternalVMContext());
  }
  const host = dom.window.document.createElement('div');
  host.innerHTML = html;
  dom.window.document.body.append(host);
  await new Promise((resolve) => dom.window.setTimeout(resolve, 0));
  const rows = [...host.querySelectorAll('li')].map((li) => li.textContent.replace(/\s+/g, ' ').trim());
  assert.equal(dom.window.lfTranslate('代码审查员'), 'Code reviewer', 'the dictionary would rewrite this role name');
  assert.deepEqual(rows, [
    '1 · 需求分析师 · Handoff to 代码审查员代码审查',
    '代码审查员 · Handoff to 测试工程师请测试 invoice.py',
    '3 · 测试工程师 · Turn limit reached; no handoff to 需求分析师需求分析师',
  ]);
  assert.match(host.querySelector('h3').textContent, /Squad handoffs · 3\/3 turns/);
});
