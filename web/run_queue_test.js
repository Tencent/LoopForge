const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const assert = require('node:assert/strict');
function localBundle() {
  const page = fs.readFileSync(path.join(__dirname, 'index.html'), 'utf8');
  const modules = [...page.matchAll(/<script src="\/(app\.js|app\/[^"?]+\.js)(?:\?[^"]*)?"><\/script>/g)];
  return modules.map(([, file]) => fs.readFileSync(path.join(__dirname, file), 'utf8')).join('\n');
}
const bundle = process.argv[2] ? fs.readFileSync(process.argv[2], 'utf8') : localBundle();
function source(name) {
  const match = new RegExp('^(?:async )?function ' + name + '\\(', 'm').exec(bundle);
  assert(match, name);
  const tail = bundle.slice(match.index);
  const next = /\n(?:async )?function |\n(?:let|const) [A-Za-z]/.exec(tail);
  return next ? tail.slice(0, next.index) : tail;
}
function load(context, names) {
  // The page copy is Chinese unless i18n.js switched the page to English.
  if (!('lfT' in context)) context.lfT = zh => zh;
  vm.createContext(context);
  for (const name of names) vm.runInContext(source(name), context);
  return context;
}
async function flush() { for (let i=0; i<12; i++) await Promise.resolve(); }
async function main() {
  const statuses = load({}, [
    'normalizeRunStatus', 'runStatus', 'runFailurePhase', 'runIsGroupMode',
    'runAwaitsConfirmation', 'runHasFailedStep', 'sopSettledStepFailures', 'runLiveState', 'runMatchesFilter',
    'runDisplayStatus', 'runDisplayStatusClass', 'runControlSignature', 'runControlToast',
  ]);
  assert.equal(statuses.runStatus('queued'), '排队中');
  assert.equal(statuses.runStatus('canceled'), '已取消');
  assert.equal(statuses.runDisplayStatusClass({status:'queued'}), 'queued');
  assert.match(statuses.runControlToast({status:'queued'},'continued'), /排队/);
  assert.notEqual(statuses.runControlSignature({status:'queued'}), statuses.runControlSignature({status:'running'}));
  const parallelGate={status:'running',nodes:{gate:{status:'waiting_approval'},build:{status:'running'}}};
  assert.equal(statuses.runDisplayStatus(parallelGate), '运行中 · 有节点待确认');
  assert.equal(statuses.runDisplayStatusClass(parallelGate), 'waiting');
  const canceledParallelGate = {...parallelGate, status:'canceled'};
  assert.equal(statuses.runDisplayStatusClass(canceledParallelGate), 'cancelled');
  assert.equal(statuses.runMatchesFilter(canceledParallelGate, 'waiting'), false);
  assert.equal(statuses.runMatchesFilter(canceledParallelGate, 'cancelled'), true);
  assert.notEqual(statuses.runControlSignature(parallelGate), statuses.runControlSignature({status:'running',nodes:{build:{status:'running'}}}));
  assert.equal(statuses.runAwaitsConfirmation({status:'running',pauseRequested:true,nodes:{gate:{status:'waiting_approval',activity:'已由用户暂停，等待补充信息'}}}), false, 'a user pause is not a confirmation');
  assert.equal(statuses.runAwaitsConfirmation({status:'running',cancelRequested:true,nodes:{gate:{status:'waiting_approval'}}}), false);
  assert.equal(statuses.runAwaitsConfirmation({status:'running',nodes:{gate:{status:'waiting_approval',activity:'Execution paused by the user'}}}), true, 'pause detection does not depend on display copy');
  // A failed sibling step must stay visible next to a human gate.
  const failedBesideGate={status:'running',nodes:{gate:{status:'waiting_approval'},build:{status:'failed'},long:{status:'running'}}};
  assert.equal(statuses.runHasFailedStep(failedBesideGate), true);
  assert.equal(statuses.runLiveState(failedBesideGate), 'failedstep', 'a failure is never hidden by a sibling wait');
  assert.equal(statuses.runMatchesFilter(failedBesideGate,'waiting'), false, 'the failed run is not filed under waiting');
  assert.equal(statuses.runMatchesFilter(failedBesideGate,'failedstep'), true, 'the failed run has its own filter');
  assert.equal(statuses.runMatchesFilter({...failedBesideGate,status:'failed'},'failedstep'), true);
  assert.equal(statuses.runMatchesFilter({status:'failed',error:'runner unavailable'},'failedstep'), false);
  assert.equal(statuses.runMatchesFilter(failedBesideGate,'active'), false, 'it is not counted as running by itself');
  assert.equal(statuses.runDisplayStatusClass(failedBesideGate), 'failed');
  assert.equal(statuses.runDisplayStatus(failedBesideGate), '待确认 · 有节点失败');
  assert.equal(statuses.runDisplayStatus({status:'running',nodes:{build:{status:'failed'}}}), '节点失败，正在收尾', 'a failure with nothing else left is settling');
  assert.equal(statuses.runDisplayStatus({status:'running',nodes:{gate:{status:'waiting_approval'},build:{status:'failed'}}}), '待确认 · 有节点失败', 'a gate still open next to a failure is neither settling nor hidden');
  assert.equal(statuses.runFailurePhase({status:'running',nodes:{build:{status:'failed'}}}), 'settling');
  assert.equal(statuses.runLiveState(parallelGate), 'waiting');
  assert.equal(statuses.runLiveState({status:'running',nodes:{build:{status:'running'}}}), 'active');
  assert.equal(statuses.runHasFailedStep({status:'running',nodes:{build:{status:'failed'}}}), true);
  const parkedBesideFailure={...failedBesideGate,status:'waiting',nodes:{...failedBesideGate.nodes,long:{status:'succeeded'}}};
  assert.equal(statuses.runHasFailedStep(parkedBesideFailure), true);
  assert.equal(statuses.runLiveState(parkedBesideFailure), 'failedstep');
  assert.equal(statuses.runDisplayStatusClass(parkedBesideFailure), 'failed');
  assert.equal(statuses.runDisplayStatus(parkedBesideFailure), '待确认 · 有节点失败');
  assert.equal(statuses.runHasFailedStep({...parkedBesideFailure,status:'failed'}), false, 'terminal failures have their own filter');
  assert.equal(statuses.runHasFailedStep({status:'running',pauseRequested:true,nodes:{build:{status:'failed'}}}), false);
  const host={dataset:{runId:'r',controlSignature:statuses.runControlSignature({status:'queued'})},querySelectorAll:()=>[],querySelector:()=>null};
  const paint=load({$:()=>host,runControlSignature:statuses.runControlSignature,runPreviewDeclared:()=>false},['runChildLinks','shouldPatchRunLive']);
  assert.equal(paint.shouldPatchRunLive({id:'r',status:'queued'}),true);
  for (const status of ['running','failed','cancelled','waiting']) assert.equal(paint.shouldPatchRunLive({id:'r',status}),false,status);
  let redraw=0;
  load(paint,['patchRunLive']);paint.renderRunDetail=()=>redraw++;
  paint.patchRunLive({id:'r',status:'running'});assert.equal(redraw,1);

  const timers=new Map(),listeners={};let nextTimer=0,refreshes=0,view='runs';
  const section={hidden:false};
  const refresh={state:{data:{runs:[{id:'r',status:'queued'}]}},document:{hidden:false,addEventListener:(name,fn)=>listeners[name]=fn},activeViewName:()=>view,$:()=>section,scopedRuns:r=>r,clearInterval:id=>timers.delete(id),setInterval:fn=>{timers.set(++nextTimer,fn);return nextTimer;},refreshRuns:()=>refreshes++};
  load(refresh,['isSOPRun','sopRuns']);
  vm.runInContext(bundle.slice(bundle.indexOf('let queuedRunRefreshTimer='),bundle.indexOf('let refreshRunsPending=')),refresh);
  refresh.syncQueuedRunRefresh();refresh.syncQueuedRunRefresh();assert.equal(timers.size,1);
  [...timers.values()][0]();assert.equal(refreshes,1);
  refresh.document.hidden=true;listeners.visibilitychange();assert.equal(timers.size,0);
  refresh.document.hidden=false;listeners.visibilitychange();assert.equal(timers.size,1);assert.equal(refreshes,2);
  section.hidden=true;refresh.syncQueuedRunRefresh();assert.equal(timers.size,0);
  section.hidden=false;view='issues';refresh.syncQueuedRunRefresh();assert.equal(timers.size,0);
  view='runs';refresh.state.data.runs=[{status:'running'}];refresh.syncQueuedRunRefresh();assert.equal(timers.size,0);

  const calls=[],messages=[],run={id:'run/1',status:'waiting',pauseRequested:true,admissionState:'released',workspaceCleanedAt:'2026-11-25T00:00:00Z'};
  const control={state:{selectedRun:run.id,activeRun:run,data:{runs:[run],issues:[]},issueDetailData:{run}},api:async(path,opts)=>{calls.push([path,opts?.method||'GET']);return{id:run.id,status:'queued',pauseRequested:false,admissionState:'queued'};},toast:m=>messages.push(m),readHumanContext:()=>'',refreshIssues:async()=>{},refreshRuns:async()=>{},startLiveRun:id=>calls.push(['stream',id]),stopLiveRun:()=>{},watchFinishedRun:()=>{},renderRunDetail:()=>{},renderRuns:()=>{},renderIssueDetailTab:()=>{}};
  load(control, [
    'cachedRun', 'queuedRunActionBlocked', 'patchCachedRun', 'paintRunControl',
    'normalizeRunStatus', 'runStatus', 'runFailurePhase', 'runIsGroupMode',
    'runAwaitsConfirmation', 'runHasFailedStep', 'runDisplayStatus', 'runControlToast',
    'sortRunsDescending', 'syncRunControlState', 'resumePausedRun',
  ]);
  control.$=()=>null;
  vm.runInContext('const runActivationRequests=new Map();',control);
  load(control,['paintRunActivationProgress','requestRunActivation']);
  await control.resumePausedRun(run.id);
  assert.deepEqual(calls.slice(0,2),[['/api/runs/run%2F1/resume','POST'],['/api/runs/run%2F1','GET']]);
  assert.equal(control.state.activeRun.status,'queued');assert.equal(control.state.activeRun.pauseRequested,false);
  assert.equal(control.state.issueDetailData.run.status,'queued');assert.equal(control.state.data.runs[0].admissionState,'queued');assert.match(messages[0],/排队/);
  const count=calls.length;
  control.afConfirm=()=>{throw new Error('queued must not confirm')};
  load(control,['pauseRun','retryWaitingNode','approveRun','rejectRun','passFailedNode','deleteRun']);
  for (const name of ['pauseRun','resumePausedRun','retryWaitingNode','approveRun','rejectRun','passFailedNode','deleteRun']) await control[name](run.id,'n');
  assert.equal(calls.length,count);
  load(control,['waitingNodeId','resumeRun','runCancelToast','runAction']);
  control.issueIdForRun=()=>'';control.issueExecutionBlocked=()=>false;
  control.runRetryNeedsContext=()=>false;control.withHumanContext=p=>p;
  assert.equal(control.waitingNodeId({status:'queued',nodes:{old:{status:'waiting_approval'}}}),undefined);
  for (const prior of ['failed','succeeded']) {
    control.patchCachedRun(run.id,{status:prior,admissionState:'released',workspaceCleanedAt:run.workspaceCleanedAt});
    const start=calls.length;
    await control.resumeRun(run.id);
    assert.deepEqual(calls.slice(start,start+2),[['/api/runs/run%2F1/retry','POST'],['/api/runs/run%2F1','GET']]);
    assert.equal(control.state.activeRun.status,'queued');assert.match(messages.at(-1),/排队/);
  }
  control.api=async(path,opts)=>{calls.push([path,opts?.method||'GET']);return{id:run.id,status:'cancelled',admissionState:'unstarted'}};
  await control.runAction(run.id,'cancel',{});
  assert.equal(control.state.activeRun.status,'cancelled');assert.equal(control.state.activeRun.admissionState,'unstarted');assert.equal(messages.at(-1),'已取消排队');
  control.patchCachedRun(run.id,{status:'queued'});
  control.api=async()=>({id:run.id,status:'cancelled',admissionState:'held'});
  await control.runAction(run.id,'cancel',{});assert.equal(messages.at(-1),'运行已取消');
  // The server stops active steps asynchronously, so the run read back right after the
  // request is usually still running with cancelRequested set.
  control.patchCachedRun(run.id,{status:'running',admissionState:'held'});
  control.api=async()=>({id:run.id,status:'running',admissionState:'held',cancelRequested:true});
  await control.runAction(run.id,'cancel',{});assert.equal(messages.at(-1),'正在取消运行，正在终止执行中的节点');
  control.api=async()=>({id:run.id,status:'succeeded',admissionState:'released'});
  await control.runAction(run.id,'cancel',{});assert.equal(messages.at(-1),'当前状态：已完成');
  let resolveControl;
  const raceCalls=[],race={state:{selectedRun:'a',activeRun:{id:'a'},data:{runs:[{id:'a'},{id:'b'}]}},api:()=>new Promise(resolve=>resolveControl=resolve),startLiveRun:id=>raceCalls.push(['start',id]),stopLiveRun:()=>raceCalls.push(['stop']),renderRunDetail:()=>{},renderRuns:()=>{},renderIssueDetailTab:()=>{}};
  load(race,['syncRunControlState','patchCachedRun','paintRunControl','sortRunsDescending']);
  const pending=race.syncRunControlState('a');
  race.state.selectedRun='b';race.state.activeRun={id:'b',status:'running'};
  const streamB={id:'b'};race.state.runStream=streamB;
  resolveControl({id:'a',status:'queued'});await pending;
  assert.equal(race.state.runStream,streamB);assert.deepEqual(raceCalls,[]);assert.equal(race.state.activeRun.id,'b');assert.equal(race.state.data.runs[0].status,'queued');

  for (const [name, hash, reviewNode] of [
    ['showRunDetail', '#/runs/r/review%20gate', 'review gate'],
    ['showRunDetail', '#/runs/other/review', ''],
    ['selectRun', '#/runs', undefined],
  ]) {
    const streams = [];
    let evaluationClosed = false;
    const context = {
      state: { selectedRun: 'previous', data: { runs: [] } },
      runEvalStream: { source: { close: () => { evaluationClosed = true; } } },
      location: { hash },
      $: () => ({ hidden: false, classList: { add: () => {} }, dataset: {}, querySelector: () => null }),
      document: { querySelector: () => ({ setAttribute: () => {} }) },
      stopQueuedRunRefresh: () => {},
      stopLiveRun: () => {},
      stopPreviewPoll: () => {},
      syncRunHash: () => {},
      api: async () => ({ id: 'r', status: 'queued' }),
      shouldPatchRunLive: () => false,
      renderRunDetail: () => {},
      renderRuns: () => {},
      startLiveRun: (id) => streams.push(id),
      toast: () => {},
    };
    load(context, ['routePart', 'runRouteId', 'loadRunMachineMetadata', 'stopRunEvalStream', 'renderRunLoadState', 'loadSelectedRunDetail', name]);
    context[name]('r');
    await flush();
    assert.deepEqual(streams, ['r'], name);
    assert.equal(context.state.runReviewNode, reviewNode, hash);
    assert.equal(evaluationClosed, true, name);
    assert.equal(context.runEvalStream, null, name);
  }
  const liveState={selectedRun:'r',data:{runs:[]}},intervals=new Map();let timer=0,status='queued',applied=[];
  const polling={state:liveState,api:async()=>({id:'r',status}),setInterval:fn=>{intervals.set(++timer,fn);return timer},clearInterval:id=>intervals.delete(id),patchCachedRun:()=>{},applyRunPayload:r=>applied.push(r.status),refreshRunPagesDelta:async()=>{},renderRuns:()=>{},renderIssueDetailTab:()=>{}};
  load(polling,['normalizeRunStatus','startPollingFallback']);polling.startPollingFallback('r');await flush();assert.equal(intervals.size,1);assert.deepEqual(applied,['queued']);
  status='running';[...intervals.values()][0]();await flush();assert.equal(intervals.size,1);
  status='succeeded';[...intervals.values()][0]();await flush();assert.equal(intervals.size,0);assert.equal(liveState.poll,null);assert.deepEqual(applied,['queued','running','succeeded']);

  const machinePaths=[];
  const machine=load({state:{selectedRun:'auto',runners:[{id:'m',name:'local',ownerUserId:9}]},escapeHTML:String,
    api:async path=>{machinePaths.push(path);return [{id:'shared',name:'Team machine',ownerUserId:3}]}},
  ['runnerConcurrencyLabel','runSandboxDetails','runExecutionChipHTML','loadRunMachineMetadata','queuedRunCalloutHTML']);
  assert.match(machine.runExecutionChipHTML({executionContext:{executionMode:'runner',executionRunnerId:'m'},workflowSnapshot:{sandboxProfileId:'native'}}),/自托管 Runner · local · 沙箱 native/);
  assert.match(machine.runnerConcurrencyLabel({runLimit:0}),/不限同时运行数/);
  assert.match(machine.runnerConcurrencyLabel({runLimit:3}),/最多同时运行 3 条/);
  machine.state.runners[0].runLimit=4;
  assert.match(machine.runExecutionChipHTML({executionContext:{executionMode:'runner',executionRunnerId:'m'}}),/本机最多 4 条/);
  const auto={id:'auto',status:'queued',executionContext:{projectId:'group/one',executionPool:'project-auto'}};
  await machine.loadRunMachineMetadata(auto);
  assert.deepEqual(machinePaths,['/api/runners?projectId=group%2Fone']);
  assert.equal(machine.state.runners[0].id,'m','detail metadata does not replace the settings list');
  assert.match(machine.runExecutionChipHTML(auto),/自动分配 · 等待可用机器/);
  assert.match(machine.queuedRunCalloutHTML(auto),/兼容且有空余名额.*空闲 1 小时后归档并释放名额/);
  assert.match(machine.queuedRunCalloutHTML({status:'queued'}),/平台所有项目共用名额，默认 10 条/);
  auto.status='running';
  auto.executionContext.executionMode='cloud';
  assert.match(machine.runExecutionChipHTML(auto),/自动分配 · 平台服务端执行/);
  auto.executionContext.executionMode='runner';
  auto.executionContext.executionRunnerId='pool-backend';
  assert.match(machine.runExecutionChipHTML(auto),/自动分配 · 执行机器（Runner） · pool-backend/);
  auto.executionContext.executionRunnerId='shared';
  auto.concurrencyExempt=true;
  assert.match(machine.runExecutionChipHTML(auto),/自动分配 · 自托管 Runner · Team machine/);

  const limitUI=load({escapeHTML:s=>String(s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))},['platformRunnerLabel','runnerRunLimitHTML']);
  assert.equal(limitUI.runnerRunLimitHTML({id:'cloud',ownerUserId:0}),'','platform machines have no per-machine limit');
  const unlimited=limitUI.runnerRunLimitHTML({id:'m',name:'mac',ownerUserId:9});
  assert.match(unlimited,/placeholder="不限" value=""/);
  assert.match(unlimited,/class="runner-tip" tabindex="0"[^>]*data-tip="[^"]*默认 10 条[^"]*共享项目共用机器名额/,'run limit rules stay in a focusable tip');
  assert.match(unlimited,/失败、暂停、待确认.*空闲 1 小时.*回收工作区，释放名额。继续或重试时自动恢复工作区/);
  assert.match(limitUI.runnerRunLimitHTML({id:'m',ownerUserId:9,runLimit:10}),/value="10"/);
  assert.equal(limitUI.runnerRunLimitHTML({name:'Platform',runLimit:10,canEditLimit:false},true),'');
  assert.match(limitUI.runnerRunLimitHTML({name:'Platform',runLimit:10,canEditLimit:true},true),/data-platform-run-limit/);
  assert.match(limitUI.runnerRunLimitHTML({name:'Platform',runLimit:10,canEditLimit:true},true),/平台所有项目共用此名额/);
  assert.doesNotMatch(limitUI.runnerRunLimitHTML({id:'"><img src=x onerror=alert(1)>',ownerUserId:9}),/<img/,'runner id is escaped');

  const saves=[],notes=[];let refreshed=0,rendered=0;
  const saver={state:{runners:[{id:'m',ownerUserId:9}]},api:async(path,opts)=>{saves.push([path,opts.method,JSON.parse(opts.body)]);return{id:'m',ownerUserId:9,runLimit:JSON.parse(opts.body).runLimit}},toast:m=>notes.push(m),refreshRunners:()=>refreshed++,renderRunnersView:()=>rendered++};
  load(saver,['saveRunnerRunLimit']);
  await saver.saveRunnerRunLimit('m','250');
  await saver.saveRunnerRunLimit('m','  ');
  assert.deepEqual(saves,[['/api/runners/m/run-limit','PUT',{runLimit:250}],['/api/runners/m/run-limit','PUT',{runLimit:0}]]);
  assert.equal(saver.state.runners[0].runLimit,0);assert.match(notes[0],/250 条/);assert.match(notes[1],/不限/);
  for (const bad of ['0.5','-2',String(Number.MAX_SAFE_INTEGER+1),'abc']) await saver.saveRunnerRunLimit('m',bad);
  assert.equal(saves.length,2,'invalid values are not sent');assert.equal(refreshed,6);

  let issueRunStatus = 'queued';
  const nodes = load({issueExecution:() => ({run:{status:issueRunStatus,nodes:{old:{status:'failed'}}}})}, ['normalizeRunStatus','currentRunNode']);
  assert.equal(nodes.currentRunNode({}),null);
  issueRunStatus = 'canceled';
  assert.equal(nodes.currentRunNode({}),null);
}
main().catch(err=>{console.error(err);process.exit(1)});
