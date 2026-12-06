import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import path from 'node:path';
import vm from 'node:vm';
import { JSDOM } from 'jsdom';
import { loadApp, WEB_ROOT } from '../lib/load-app.mjs';

const HAN = /[\u3400-\u9fff]/;

async function translateHTML(html) {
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
  return { dom, host };
}

test('child SOP cache immediately refetches when parent recovers from failed or cancels within throttle window', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);

  let childState = {
    id: 'run-child', status: 'failed', workflowId: 'child-wf',
    workflowSnapshot: { id: 'child-wf', name: '子流程A', nodes: [{ id: 's1', name: '子步骤', type: 'script' }], edges: [] },
    nodes: { s1: { status: 'failed', attempt: 1, error: 'boom' } },
  };
  let childFetches = 0;
  app.router.get('/api/runs/run-child', () => {
    childFetches += 1;
    return childState;
  });

  const parentFailed = {
    id: 'run-parent', status: 'failed', workflowId: 'parent-wf',
    workflowSnapshot: { id: 'parent-wf', name: '父流程', nodes: [{ id: 'sub', name: '调用子流程', type: 'sop', sopWorkflowId: 'child-wf' }], edges: [] },
    nodes: { sub: { status: 'failed', attempt: 1, childRunId: 'run-child', finishedAt: '2026-12-06T10:00:00Z' } },
  };
  app.evaluate(`state.activeRun=${JSON.stringify(parentFailed)};state.selectedRun='run-parent';`);
  app.evaluate(`refreshChildRuns(state.activeRun, { force: true })`);
  await new Promise(r => setTimeout(r, 40));
  assert.equal(childFetches, 1);
  assert.equal(app.evaluate(`state.childRuns['run-child']?.run?.status`), 'failed');

  // Child recovers and parent transitions failed -> succeeded within <4s of last poll.
  childState = {
    ...childState,
    status: 'succeeded',
    nodes: { s1: { status: 'succeeded', attempt: 2 } },
  };
  const parentRecovered = {
    ...parentFailed,
    status: 'succeeded',
    nodes: { sub: { status: 'succeeded', attempt: 2, childRunId: 'run-child', finishedAt: '2026-12-06T10:00:02Z' } },
  };
  app.evaluate(`applyRunPayload(${JSON.stringify(parentRecovered)})`);
  await new Promise(r => setTimeout(r, 40));
  assert.equal(childFetches, 2, 'should immediately invalidate stale failed child cache after recovery');
  assert.equal(app.evaluate(`state.childRuns['run-child']?.run?.status`), 'succeeded');

  // Parent cancels within <4s while cached child is still running: must refetch even without force.
  childState = { ...childState, status: 'running', nodes: { s1: { status: 'running', attempt: 1 } } };
  const parentRunning = {
    ...parentFailed,
    status: 'running',
    nodes: { sub: { status: 'running', attempt: 1, childRunId: 'run-child' } },
  };
  app.evaluate(`state.activeRun=${JSON.stringify(parentRunning)};`);
  app.evaluate(`refreshChildRuns(state.activeRun, { force: true })`);
  await new Promise(r => setTimeout(r, 40));
  assert.equal(app.evaluate(`state.childRuns['run-child']?.run?.status`), 'running');

  childState = { ...childState, status: 'cancelled', nodes: { s1: { status: 'cancelled', attempt: 1 } } };
  const parentCancelled = {
    ...parentFailed,
    status: 'cancelled',
    nodes: { sub: { status: 'cancelled', attempt: 1, childRunId: 'run-child', finishedAt: '2026-12-06T10:00:03Z' } },
  };
  app.evaluate(`applyRunPayload(${JSON.stringify(parentCancelled)})`);
  await new Promise(r => setTimeout(r, 40));
  assert.equal(app.evaluate(`state.childRuns['run-child']?.run?.status`), 'cancelled', 'parent cancel within 4s throttle must refresh cached running child');
});

// A run that finished stops its child watcher. Running the same step again
// (or resuming it after a restart) starts a new child LOOP; the watcher has to
// follow that one instead of trusting the finished child cached from before.
test('child SOP watcher follows the current child LOOP when a finished run re-runs its step', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.get('/api/runs', () => [{ id: 'run-parent', status: 'succeeded', workflowId: 'parent-wf', workflowName: '父流程', createdAt: '2026-12-06T10:00:00Z' }]);
  app.router.get('/api/tasks', () => []);
  app.router.get('/api/issues', () => []);
  app.router.get('/api/projects', () => []);
  app.router.get('/api/notifications', () => []);
  app.router.get('/api/auth/current', () => ({ user: { id: 'user-1', name: 'Test User', username: 'tester', isGuest: false, isPlatformAdmin: true }, authRequired: false }));

  const child = (id, status, gate) => ({
    id, status, workflowId: 'child-wf',
    workflowSnapshot: { id: 'child-wf', name: '子流程', nodes: [{ id: 'hold', name: '停止执行', type: 'approval' }], edges: [] },
    nodes: { hold: { status: gate, attempt: 1 } },
  });
  const fetched = [];
  app.router.get('/api/runs/run-old-child', () => { fetched.push('run-old-child'); return child('run-old-child', 'succeeded', 'succeeded'); });
  app.router.get('/api/runs/run-new-child', () => { fetched.push('run-new-child'); return child('run-new-child', 'waiting', 'waiting_approval'); });

  const finished = {
    id: 'run-parent', status: 'succeeded', workflowId: 'parent-wf',
    workflowSnapshot: { id: 'parent-wf', name: '父流程', nodes: [{ id: 'sub', name: '子流程节点', type: 'sop', sopWorkflowId: 'child-wf' }], edges: [] },
    nodes: { sub: { status: 'succeeded', attempt: 1, childRunId: 'run-old-child', finishedAt: '2026-12-06T10:00:00Z' } },
  };
  const rerunning = {
    ...finished,
    status: 'running',
    nodes: { sub: { status: 'running', attempt: 2, childRunId: 'run-new-child' } },
  };
  // The page followed the first child while the parent ran, then the parent
  // finished and the watcher stopped. Re-running the step starts a new child.
  app.evaluate(`state.activeRun=null;state.childRuns={};state.childRunTimer=null;state.childRunWatch=null;state.childRunWatchMode='idle';applyRunPayload(${JSON.stringify(finished)})`);
  await new Promise(r => setTimeout(r, 60));
  app.evaluate(`state.childRuns={'run-old-child':{run:${JSON.stringify(child('run-old-child', 'succeeded', 'succeeded'))},at:Date.now(),loading:false}};state.childRunWatch='run-parent';state.childRunWatchMode='idle'`);
  await app.evaluate(`applyRunPayload(${JSON.stringify(rerunning)})`);
  await new Promise(r => setTimeout(r, 60));
  assert.ok(fetched.includes('run-new-child'), 're-running a finished parent step must start following its new child LOOP (fetched ' + JSON.stringify(fetched) + ', mode ' + app.evaluate(`state.childRunWatchMode`) + ')');
  assert.equal(app.evaluate(`state.childRunWatchMode`), 'live');
  assert.equal(app.evaluate(`Object.keys(state.childRuns).join(',')`), 'run-new-child', 'the finished child of the previous attempt must leave the cache');
  assert.equal(app.evaluate(`state.childRuns['run-new-child']?.run?.status`), 'waiting');
  app.evaluate(`clearInterval(state.childRunTimer);state.childRunTimer=null;stopRunSnapshotPoll();`);
});

test('English child SOP callout and panel render English chrome while preserving Chinese names', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);

  const parent = {
    id: 'run-parent-en', status: 'running', workflowId: 'parent-wf',
    workflowSnapshot: {
      id: 'parent-wf', name: '主交付流程',
      nodes: [{ id: 'sub', name: '子流程节点', type: 'sop', sopWorkflowId: 'child-wf' }],
      edges: [],
    },
    nodes: { sub: { status: 'running', attempt: 1, childRunId: 'run-child-en' } },
  };
  const child = {
    id: 'run-child-en', status: 'waiting', workflowId: 'child-wf',
    workflowSnapshot: {
      id: 'child-wf', name: '子交付模板',
      nodes: [{ id: 'gate', name: '子人工审批', type: 'approval' }],
      edges: [],
    },
    nodes: { gate: { status: 'waiting_approval', attempt: 1 } },
  };
  app.evaluate(`state.childRuns={ 'run-child-en': { run: ${JSON.stringify(child)}, at: Date.now(), loading: false } };`);
  const callout = app.evaluate(`childSOPCalloutHTML(${JSON.stringify(parent)})`);
  const panel = app.evaluate(`childSOPPanelHTML(${JSON.stringify(parent)}, 'sub')`);
  assert.match(callout, /Child LOOP inside “子流程节点” awaits human approval/);
  assert.doesNotMatch(callout, /里的子 LOOP/);
  assert.match(panel, /Child LOOP: <span>子交付模板<\/span>/);
  assert.match(panel, /Open child LOOP run/);
  assert.doesNotMatch(panel, /打开子 LOOP/);
});

test('English project repo card and project header keep user Chinese names intact and translate chrome', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);

  const repos = [{ id: 'r1', name: 'demo-repo', cloneUrl: 'https://github.com/org/demo-repo', defaultBranch: 'main' }];
  const repoHTML = app.evaluate(`projectRepoListHTML(${JSON.stringify(repos)}, '')`);
  const { dom: repoDom, host: repoHost } = await translateHTML(repoHTML);
  t.after(() => repoDom.window.close());
  assert.match(repoHost.textContent, /No integration branch/);
  assert.match(repoHost.textContent, /Add repository/);
  assert.equal(repoHost.querySelector('[data-repo-edit]')?.getAttribute('aria-label'), 'Edit repository demo-repo');
  assert.equal(repoHost.querySelector('[data-repo-delete]')?.getAttribute('aria-label'), 'Delete repository demo-repo');
  assert.doesNotMatch(repoHost.textContent, HAN);

  const headerHTML = `<span data-i18n-skip>客服交班QA项目</span>`;
  const { dom, host } = await translateHTML(headerHTML);
  t.after(() => dom.window.close());
  assert.equal(host.textContent.trim(), '客服交班QA项目', 'user project name must not be rewritten into QAProjects');
});

test('a finished parent on screen refetches its own snapshot so a re-run elsewhere is shown', async (t) => {
  const app = await loadApp({ lang: 'en' });
  t.after(app.close);
  app.router.get('/api/runs', () => []);

  const child = (id, status, gate) => ({
    id, status, workflowId: 'child-wf',
    workflowSnapshot: { id: 'child-wf', name: '子流程', nodes: [{ id: 'hold', name: '停止执行', type: 'approval' }], edges: [] },
    nodes: { hold: { status: gate, attempt: 1 } },
  });
  // The page opens the parent while the server still shows it finished.
  const parentFetches = [];
  app.router.get('/api/runs/run-parent', () => { parentFetches.push(Date.now()); return serverParent; });
  app.router.get('/api/runs/run-new-child', () => child('run-new-child', 'waiting', 'waiting_approval'));

  const workflowSnapshot = { id: 'parent-wf', name: '父流程', nodes: [{ id: 'sub', name: '子流程节点', type: 'sop', sopWorkflowId: 'child-wf' }], edges: [] };
  // The page shows a finished parent whose step had no child LOOP.
  let serverParent = {
    id: 'run-parent', status: 'succeeded', workflowId: 'parent-wf', workflowSnapshot,
    nodes: { sub: { status: 'succeeded', attempt: 1 } },
  };
  app.evaluate(`state.childRuns={};state.activeRun=null;state.runWorkspace=null;state.runLogs=null;state.runTelemetry=null;state.selectedRunNode=null;state.runDetailRequest=0;state.data.runs=[${JSON.stringify(serverParent)}];state.childRunTimer=null;state.childRunWatch=null;state.childRunWatchMode='idle';switchView('runs');showRunDetail('run-parent')`);
  await new Promise(r => setTimeout(r, 2000));
  assert.equal(app.evaluate(`state.activeRun?.status`), 'succeeded');
  const fetchesBefore = parentFetches.length;
  assert.ok(fetchesBefore >= 1);

  // Another tab approves the child and re-runs the step on the finished parent:
  // this page never saw the parent finish, so its own view is stale, not running.
  serverParent = {
    ...serverParent, status: 'running',
    nodes: { sub: { status: 'running', attempt: 2, childRunId: 'run-new-child' } },
  };
  await new Promise(r => setTimeout(r, 9000));
  assert.equal(app.evaluate(`Object.keys(state.childRuns).join(',')`), 'run-new-child', 'a re-run picked up from the finished snapshot starts following its child');
  assert.ok(parentFetches.length > fetchesBefore, 'a finished run on screen refetches its snapshot: ' + parentFetches.length);
  assert.equal(app.evaluate(`state.activeRun?.status`), 'running', 'the page adopts the re-running parent');
  assert.equal(app.evaluate(`state.activeRun.nodes.sub.childRunId`), 'run-new-child');
  assert.equal(app.evaluate(`Object.keys(state.childRuns).join(',')`), 'run-new-child', 'the page follows the child started by the re-run');
  assert.equal(app.evaluate(`state.childRunWatchMode`), 'live');
  assert.equal(app.evaluate(`state.childRuns['run-new-child']?.run?.status`), 'waiting');
  app.evaluate(`clearInterval(state.childRunTimer);state.childRunTimer=null;stopRunSnapshotPoll();`);
});
