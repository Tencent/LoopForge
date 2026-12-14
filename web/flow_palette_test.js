const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

// Use production visibility, collision handling and palette code. Export the
// private helpers in this VM only, without booting the rest of the SPA.
const app = fs.readFileSync('app.js', 'utf8');
const helpers = app.slice(app.indexOf('function projectWorkflowAgent('), app.indexOf('async function refreshWorkflowAgents('));
const palette = fs.readFileSync('app/flow-palette.js', 'utf8').replace(
  'return {icon,paint,render,bind,',
  'return {roleResults,words,insert,roleCard,setScope:value=>scope=value,icon,paint,render,bind,'
);
const state = {
  projectFilter: 'local',
  workflow: {id: 'w', projectId: 'local', nodes: [{name: 'unsaved name', agentId: 'r3'}]},
  data: {
    projects: [{id: 'team', name: 'Quality'}],
    executors: [{id: 'cli', model: 'Astra'}],
    workflows: [{id: 'w', nodes: [{name: 'old name', agentId: 'r3'}]}],
    agents: Array.from({length: 1000}, (_, i) => ({
      id: 'r' + i, name: i < 5 ? 'Developer' : 'Role ' + i,
      projectId: i % 2 ? 'team' : 'local', shared: true, executorId: 'cli'
    }))
  }
};
state.data.agents.push({id: 'private', projectId: 'team', name: 'Forbidden'});
const inserted = [];
const ctx = vm.createContext({
  state,
  lfT: (_, text) => text,
  catalogGeneric: wf => wf?.generic,
  document: {getElementById: () => ({classList: {contains: () => false}})},
  flowReadOnly: () => !!state.readonly,
  flowReadOnlyReason: () => 'Read-only',
  toast() {},
  addNode: (type, opts) => inserted.push([type, opts.agentId]),
});
const api = vm.runInContext(helpers + palette + '\nflowPalette', ctx);
function search(text = '', filter = 'all') {
  api.setScope(filter);
  return Array.from(api.roleResults(ctx.workflowAgents(), api.words(text)).roles);
}
assert.equal(search().length, 1000);
assert.equal(search()[0].id, 'r3');
assert.equal(search('forbidden').length, 0);
assert.equal(search('', 'local').length, 500);
assert.equal(search('', 'shared').length, 500);
assert.equal(search('developer', 'used').length, 1);
assert.equal(search('ＡＳＴＲＡ quality 999')[0].id, 'r999');
assert.equal(search('unsaved name')[0].id, 'r3');
assert.equal(search('old name').length, 0);
assert.equal(search('r1')[0].id, 'r1', 'exact ID should precede partial matches');
assert.equal(new Set(search('developer').map(role => role.detail)).size, 5);
state.workflow.nodes = [];
assert.equal(search('', 'used').length, 1000, 'stale filter after removing the last used role should reset');
api.insert({type: 'agent', agentId: 'private'});
api.insert({type: 'unknown'});
api.insert({type: 'agent', agentId: 'r999'});
state.readonly = true;
api.insert({type: 'script'});
assert.deepEqual(inserted, [['agent', 'r999']]);
state.workflow = {id: 'template', generic: true};
state.genericTemplateAgents = [{id: 'packed', name: 'Packaged'}];
assert.deepEqual(search().map(role => role.id), ['packed']);
