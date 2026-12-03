import test from 'node:test';
import assert from 'node:assert/strict';
import { loadApp } from '../lib/load-app.mjs';

const project = `[{id:'team',ownerId:1,members:[{userId:1,role:'owner'},{userId:2,role:'member',duties:['testing']}]}]`;

function parallelRun(order) {
  const nodes = {
    assigned: `{id:'assigned',type:'approval',approval:{userIds:[2]}}`,
    open: `{id:'open',type:'approval'}`,
  };
  const waiting = {
    assigned: `assigned:{status:'waiting_approval',approval:{userIds:[2]}}`,
    open: `open:{status:'waiting_approval'}`,
  };
  return `{id:'parallel',status:'waiting',executionContext:{projectId:'team',responsibleUserId:1},
    workflowSnapshot:{nodes:[${order.map(id => nodes[id]).join(',')}]},
    nodes:{${order.map(id => waiting[id]).join(',')}}}`;
}

for (const order of [['assigned', 'open'], ['open', 'assigned']]) {
  test(`parallel gates pick the step the current user can decide (${order.join(' before ')})`, async (t) => {
    const app = await loadApp();
    t.after(app.close);
    app.evaluate(`
      state.authRequired=true;
      state.data.projects=${project};
      state.projectFilter='team';
      state.data.runs=[${parallelRun(order)}];
      state.currentUser={id:1};
    `);
    assert.equal(app.evaluate('waitingNodeId(state.data.runs[0])'), 'open', 'the run owner decides the unassigned step');
    assert.equal(app.evaluate('approvalItems().length'), 1, 'the run owner keeps the todo');
    app.evaluate('state.currentUser={id:2}');
    assert.equal(app.evaluate('waitingNodeId(state.data.runs[0])'), 'assigned', 'the designated approver gets their own step');
    assert.equal(app.evaluate('approvalItems().length'), 1, 'the designated approver keeps the todo');
  });
}

async function remindersFor(userId, run) {
  const app = await loadApp();
  app.router.get('/api/runs?approval=me', [run]);
  app.evaluate(`
    state.authRequired=true;
    state.data.projects=${project};
    state.currentUser={id:${userId}};
    window.__notes=[];
    window.Notification=function(title,options){window.__notes.push({title,body:options?.body})};
    window.Notification.permission='granted';
    localStorage.setItem('agentflow.approvalReminders.v1.${userId}','on');
  `);
  await app.evaluate('checkApprovalReminders()');
  const notes = app.evaluate('window.__notes.length');
  app.close();
  return notes;
}

test('desktop reminders follow the step approver, and unassigned steps keep the run owner rule', async () => {
  const assigned = `{id:'assigned-run',status:'waiting',executionContext:{projectId:'team',responsibleUserId:1},
    workflowSnapshot:{nodes:[{id:'gate',type:'approval',approval:{duties:['testing']}}]},
    nodes:{gate:{status:'waiting_approval',approval:{duties:['testing']}}}}`;
  const open = `{id:'open-run',status:'waiting',executionContext:{projectId:'team',responsibleUserId:1},
    workflowSnapshot:{nodes:[{id:'gate',type:'approval'}]},
    nodes:{gate:{status:'waiting_approval'}}}`;
  const asRun = source => JSON.parse(JSON.stringify(eval(`(${source})`)));
  assert.equal(await remindersFor(2, asRun(assigned)), 1, 'the duty-based approver is reminded');
  assert.equal(await remindersFor(1, asRun(assigned)), 0, 'the run owner is not reminded about a step assigned to someone else');
  assert.equal(await remindersFor(1, asRun(open)), 1, 'the run owner is reminded about an unassigned step');
  assert.equal(await remindersFor(2, asRun(open)), 0, 'other members are not reminded about an unassigned step');
});
