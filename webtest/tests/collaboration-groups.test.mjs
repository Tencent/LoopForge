import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp, settle } from '../lib/load-app.mjs';

async function openSquad(t, lang) {
  const app = await loadApp({lang});
  t.after(app.close);
  app.evaluate(`
    state.data.projects=[{id:'alpha'},{id:'beta'}];
    state.projectFilter='alpha';
    state.data.agents=Array.from({length:60},(_,i)=>({id:'r'+i,name:'Role '+i,projectId:'alpha'}));
    state.data.agents.push({id:'shared',name:'UX',projectId:'beta',shared:true});
    bindSquadForm();
  `);
  const get=id=>app.document.getElementById(id);
  get('openAgentSquad').click();
  return get;
}

test('searching a large squad roster keeps the selected opener and hidden members', async t=>{
  const get=await openSquad(t,'en');
  const members=get('squadMembers'),search=get('squadRoleSearch');
  assert.equal(search.placeholder,'Search roles');
  assert.equal(search.getAttribute('aria-label'),search.placeholder);
  members.querySelector('[value="r0"]').click();
  search.value=' uX ';
  search.oninput();
  assert.equal(members.querySelectorAll('label:not([hidden])').length,1);
  members.querySelector('[value="shared"]').click();
  assert.equal(get('squadFirst').value,'r0');
  assert.equal(get('startAgentSquad').disabled,false);
  search.value='absent';
  search.oninput();
  assert.equal(get('squadNoResults').hidden,false);
  assert.equal(get('squadFirst').options.length,2);
});

test('squad membership is bounded and resets when switching project', async t=>{
  const get=await openSquad(t,'zh');
  const boxes=[...get('squadMembers').querySelectorAll('input')];
  boxes.slice(0,12).forEach(box=>box.click());
  assert.equal(boxes[12].disabled,true);
  boxes[0].click();
  assert.equal(boxes[12].disabled,false);
  get('squadRoleSearch').value='Role';
  get('squadProject').value='beta';
  get('squadProject').onchange();
  assert.equal(get('squadRoleSearch').value,'');
  assert.equal(get('squadFirst').options.length,0);
  assert.equal(get('startAgentSquad').disabled,true);
  assert.deepEqual([...get('squadMembers').querySelectorAll('input')].map(box=>box.value),['shared']);
});

test('a group-mode run detail shows the existing collaboration copy', async (t) => {
  const app = await loadApp();
  t.after(app.close);
  const workflow = app.evaluate('structuredClone(state.data.workflows[0])');
  workflow.collaborationMode = 'group';
  workflow.version = 3;
  workflow.nodes = [
    { id: 'node-1', type: 'agent', name: 'Implement' },
    { id: 'task-1', type: 'agent', name: 'Room task', requestId: 'req-1' },
  ];
  const run = {
    ...app.evaluate('structuredClone(state.data.runs[0])'),
    status: 'succeeded',
    kind: 'sop',
    finishedAt: '2026-10-21T10:05:00Z',
    workflowSnapshot: workflow,
    nodes: { 'node-1': { status: 'succeeded', attempt: 1 } },
  };
  app.router.get('/api/runs/run-1', run);
  app.evaluate(`state.data.runs=[${JSON.stringify(run)}];state.selectedRun='run-1';state.activeRun=state.data.runs[0]`);
  app.evaluate(`switchView('runs');showRunDetail('run-1')`);
  await settle(6);
  app.evaluate('renderRunDetail(state.activeRun)');

  const detail = app.document.querySelector('#runDetail').textContent;
  assert.match(detail, /协作模式/);
  assert.match(detail, /历史协作记录/);
  assert.match(detail, /LOOP 主干已冷冻/);
  assert.match(detail, /1 步可展开/);
  assert.match(detail, /群内任务 1 个/);
  assert.match(detail, /冷冻 LOOP v3/);
  assert.doesNotMatch(app.evaluate(`document.querySelector('#runDetail .run-progress-cell span').textContent`), /执行进度/);
});
