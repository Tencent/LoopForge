const fs = require('node:fs');
const vm = require('node:vm');
const assert = require('node:assert/strict');
const bundle = fs.readFileSync(process.argv[2], 'utf8');
function source(name) {
  const match = new RegExp('^(?:async )?function ' + name + '\\(', 'm').exec(bundle);
  assert(match, name);
  const tail = bundle.slice(match.index);
  const next = /\n(?:async )?function |\n(?:let|const) [A-Za-z]|\n\/\//.exec(tail);
  return next ? tail.slice(0, next.index) : tail;
}
const users = [{id: 1, loginName: 'owner'}, {id: 2, loginName: 'pm', chineseName: '产品'}, {id: 3, loginName: 'dev'}, {id: 4, loginName: 'viewer'}];
const project = {id: 'p', ownerId: 1, members: [{userId: 2, role: 'member'}, {userId: 3, role: 'maintainer'}, {userId: 4, role: 'viewer'}]};
function context(currentUser) {
  const ctx = {
    state: {authRequired: true, currentUser, data: {users, projects: [project], runs: []}, workflow: {projectId: 'p'}},
    lfT: zh => zh, escapeHTML: v => String(v), scopedRuns: r => r,
    turnsExhausted: () => false, clarificationEvidenceHTML: () => '',
  };
  vm.createContext(ctx);
  for (const name of ['userById', 'userDisplay', 'approverUserIds', 'approverNamesText', 'waitingNodeId', 'runWriteProjectId',
    'runDecisionBlock', 'canDecideRun', 'nodeApproverIds', 'nodeDecisionBlock', 'nodeApproversHTML', 'runReadOnlyHTML', 'approvalItems',
    'approvalQuestionHTML', 'flowApproverCandidates']) vm.runInContext(source(name), ctx);
  return ctx;
}
function run(id, approvers, responsibleUserId = 1) {
  return {id, status: 'waiting', workflowId: 'wf', executionContext: {projectId: 'p', responsibleUserId},
    nodes: {gate: {status: 'waiting_approval', ...(approvers ? {approvers: {userIds: approvers}} : {})}}};
}

const pm = context({id: 2});
const assigned = run('assigned', [2]);
assert.deepEqual([...pm.nodeApproverIds(assigned, 'gate')], [2]);
assert.equal(pm.nodeDecisionBlock(assigned, 'gate'), '', 'designated approver decides');
assert.match(pm.nodeApproversHTML(assigned, 'gate'), /pm\(产品\)/);
assert.equal(pm.nodeApproversHTML(run('open'), 'gate'), '', 'open gates show no assignee line');
assert.match(pm.approvalQuestionHTML(assigned.nodes.gate, assigned, undefined, 'gate'), /指定确认人[\s\S]*pm\(产品\)/,
  'list summaries carry no snapshot nodes, so cards name approvers by node id');

const owner = context({id: 1});
assert.equal(owner.canDecideRun(assigned), true, 'run controls stay with project writers');
assert.equal(owner.nodeDecisionBlock(assigned, 'gate'), 'approver');
assert.match(owner.runReadOnlyHTML(assigned, 'gate'), /只能由指定确认人处理：pm\(产品\)/);
assert.equal(owner.nodeDecisionBlock(run('open'), 'gate'), '', 'gates without approvers keep the project rule');

const admin = context({id: 3, isPlatformAdmin: true});
assert.equal(admin.nodeDecisionBlock(assigned, 'gate'), '', 'platform admins can always decide');

const snapshot = {...run('snapshot'), workflowSnapshot: {nodes: [{id: 'gate', type: 'approval', approvers: {userIds: [3]}}]}};
delete snapshot.nodes.gate.approvers;
assert.deepEqual([...owner.nodeApproverIds(snapshot, 'gate')], [3], 'full run views read the frozen node');

const runs = [assigned, run('mine-open'), run('assigned-to-dev', [3]), run('other-open', null, 3)];
for (const [user, ids] of [[1, ['mine-open']], [2, ['assigned']], [3, ['assigned-to-dev', 'other-open']]]) {
  const ctx = context({id: user});
  ctx.state.data.runs = runs;
  assert.deepEqual(ctx.approvalItems().map(r => r.id), ids, `approval items for user ${user}`);
}

assert.deepEqual(owner.flowApproverCandidates().map(u => u.id), [1, 2, 3], 'read-only members are not offered as approvers');
owner.state.data.projects = [{id: 'p'}];
assert.equal(owner.flowApproverCandidates().length, users.length, 'open projects offer every user');
