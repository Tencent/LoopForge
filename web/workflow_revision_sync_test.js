const fs = require('node:fs');
const vm = require('node:vm');
const assert = require('node:assert/strict');

const orchestrateSrc = fs.readFileSync(process.argv[2], 'utf8');
const flowsSrc = fs.readFileSync(process.argv[3], 'utf8');
const sopsSrc = fs.readFileSync(process.argv[4], 'utf8');

function extractFn(src, name) {
  const match = new RegExp('^(?:async )?function ' + name + '\\(', 'm').exec(src);
  assert(match, `missing function ${name}`);
  const tail = src.slice(match.index);
  const next = /\n(?:async )?function |\n(?:let|const) [A-Za-z]/.exec(tail);
  return next ? tail.slice(0, next.index) : tail;
}

async function testMergeAIEditPreservesRevision() {
  const ctx = {
    normalizeAINode: (raw) => ({ ...raw }),
    normalizeAIEdge: (e) => ({ ...e }),
  };
  vm.createContext(ctx);
  vm.runInContext(extractFn(orchestrateSrc, 'mergeAIEdit'), ctx);

  const base = {
    id: 'sop-1',
    name: 'Release',
    revision: 6,
    publishedRevision: 5,
    version: 2,
    status: 'published',
    createdAt: '2026-11-01T00:00:00Z',
    updatedAt: '2026-11-29T00:00:00Z',
    nodes: [{ id: 'n1', name: 'Build', type: 'script', script: 'echo ok', position: { x: 10, y: 20 } }],
    edges: [],
  };
  const staleIncoming = {
    id: 'sop-1',
    name: 'Release v2',
    revision: 3,
    publishedRevision: 2,
    version: 1,
    status: 'draft',
    nodes: [
      { id: 'n1', name: 'Build', type: 'script' },
      { id: 'n2', name: 'Review', type: 'approval' },
    ],
    edges: [{ source: 'n1', target: 'n2' }],
  };

  const merged = ctx.mergeAIEdit(base, staleIncoming);
  assert.equal(merged.revision, 6, 'mergeAIEdit must keep base revision');
  assert.equal(merged.publishedRevision, 5, 'mergeAIEdit must keep base publishedRevision');
  assert.equal(merged.version, 2, 'mergeAIEdit must keep base version');
  assert.equal(merged.status, 'published', 'mergeAIEdit must keep base status');
  assert.equal(merged.name, 'Release v2');
  assert.equal(merged.nodes.length, 2);

  const zeroRevisionIncoming = { ...staleIncoming, revision: 0 };
  const mergedZero = ctx.mergeAIEdit(base, zeroRevisionIncoming);
  assert.equal(mergedZero.revision, 6, 'mergeAIEdit must not reset revision to 0');
}

async function testShellForAIWorkflowPreservesRevision() {
  const ctx = {
    state: {
      projectFilter: 'p1',
      data: { workflows: [{ id: 'sop-1', name: 'Old', revision: 4, version: 1, nodes: [], edges: [] }] },
      workflow: { id: 'sop-1', name: 'Current', revision: 6, version: 2, nodes: [], edges: [] },
    },
    clone: (v) => JSON.parse(JSON.stringify(v)),
    uid: () => 'sop-new',
  };
  vm.createContext(ctx);
  vm.runInContext(extractFn(orchestrateSrc, 'shellForAIWorkflow'), ctx);

  const shell = ctx.shellForAIWorkflow({ id: 'sop-1', name: 'Rebuilt', revision: 6 });
  assert.equal(shell.revision, 6, 'shellForAIWorkflow must keep the latest known revision');

  const unsavedNew = ctx.shellForAIWorkflow({ id: 'sop-2', name: 'Fresh', revision: 3, version: 2 });
  assert.equal(unsavedNew.revision, 0, 'brand-new AI workflow id must start at revision 0 so PUT does not 409');
  assert.equal(unsavedNew.version, 2);
}

async function testRefreshWorkflowMetricsSyncsWorkflows() {
  const serverWf = { id: 'sop-1', name: 'Updated', revision: 6, nodes: [], edges: [] };
  const ctx = {
    state: {
      workflowDirty: false,
      workflow: { id: 'sop-1', name: 'Stale', revision: 5, nodes: [], edges: [] },
      workflowSaved: { id: 'sop-1', name: 'Stale', revision: 5, nodes: [], edges: [] },
      data: { workflows: [{ id: 'sop-1', name: 'Stale', revision: 5, nodes: [], edges: [] }], workflowMetrics: [], runs: [] },
    },
    clone: (v) => JSON.parse(JSON.stringify(v)),
    projectQuery: () => '?projectId=p1',
    updateApprovalBadge: () => {},
    renderSOPCatalog: () => {},
    toast: (m) => { throw new Error(m); },
    api: async (path) => {
      if (path === '/api/workflows') return [serverWf];
      return [];
    },
  };
  vm.createContext(ctx);
  vm.runInContext(extractFn(sopsSrc, 'refreshWorkflowMetrics'), ctx);

  await ctx.refreshWorkflowMetrics();
  assert.equal(ctx.state.data.workflows[0].revision, 6, 'refreshWorkflowMetrics must refresh state.data.workflows');
  assert.equal(ctx.state.workflow.revision, 6, 'clean active workflow must sync to newer revision');

  // Dirty active workflow must not be clobbered.
  ctx.state.workflowDirty = true;
  ctx.state.workflow = { id: 'sop-1', name: 'Local Edit', revision: 5, nodes: [], edges: [] };
  await ctx.refreshWorkflowMetrics();
  assert.equal(ctx.state.workflow.name, 'Local Edit', 'dirty active workflow must not be overwritten');
  assert.equal(ctx.state.data.workflows[0].revision, 6);
}

async function testSyncWorkflowFromServerAndSaveConflict() {
  const toasts = [];
  let serverWf = { id: 'sop-1', name: 'Server v6', revision: 6, updatedAt: '2026-11-29T12:00:00Z', nodes: [], edges: [] };
  let cleaned = 0;
  const ctx = {
    state: {
      workflowDirty: false,
      workflow: { id: 'sop-1', name: 'Stale v5', revision: 5, updatedAt: '2026-11-29T11:00:00Z', nodes: [], edges: [] },
      workflowSaved: null,
      data: { workflows: [{ id: 'sop-1', name: 'Stale v5', revision: 5, nodes: [], edges: [] }] },
    },
    clone: (v) => JSON.parse(JSON.stringify(v)),
    catalogGeneric: () => false,
    catalogForeign: () => false,
    issueProjectWritable: () => true,
    isPlatformAdmin: () => false,
    markWorkflowClean: () => { cleaned++; },
    renderWorkflowMeta: () => {},
    renderSOPCatalog: () => {},
    renderCanvas: () => {},
    renderProperties: () => {},
    toast: (m) => toasts.push(m),
    api: async (path, opts) => {
      if (path === '/api/workflows/sop-1') return serverWf;
      if (path === '/api/workflows' && opts?.method === 'PUT') {
        throw new Error('workflow revision conflict: current revision is 6');
      }
      throw new Error(`unexpected path ${path}`);
    },
  };
  vm.createContext(ctx);
  vm.runInContext(extractFn(flowsSrc, 'syncWorkflowFromServer'), ctx);
  vm.runInContext(extractFn(flowsSrc, 'flowReadOnly'), ctx);
  vm.runInContext(extractFn(flowsSrc, 'saveWorkflow'), ctx);

  // Clean sync updates both cache and active workflow.
  await ctx.syncWorkflowFromServer('sop-1');
  assert.equal(ctx.state.data.workflows[0].revision, 6);
  assert.equal(ctx.state.workflow.revision, 6);
  assert.equal(cleaned, 1);

  // On save conflict, cache is refreshed to revision 6 while preserving unsaved edits.
  ctx.state.workflowDirty = true;
  ctx.state.workflow = { id: 'sop-1', name: 'Unsaved Edit', revision: 5, nodes: [], edges: [] };
  ctx.state.data.workflows = [{ id: 'sop-1', name: 'Stale v5', revision: 5, nodes: [], edges: [] }];
  await assert.rejects(() => ctx.saveWorkflow(), /revision conflict/);
  // Allow background sync promise to settle.
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(ctx.state.data.workflows[0].revision, 6, 'conflict must refresh cached workflow revision');
  assert.equal(ctx.state.workflow.name, 'Unsaved Edit', 'conflict must not clobber unsaved edits');
  assert.ok(toasts.some((m) => m.includes('保存冲突')));
}

async function main() {
  await testMergeAIEditPreservesRevision();
  await testShellForAIWorkflowPreservesRevision();
  await testRefreshWorkflowMetricsSyncsWorkflows();
  await testSyncWorkflowFromServerAndSaveConflict();
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
