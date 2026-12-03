import {test} from 'node:test';
import assert from 'node:assert/strict';
import {summarizeRoleSmokeOutput,summarizeRoleSmokeRecord,summarizeRoleSmokeTerminal} from '../lib/uec-role-smoke-diagnostics.mjs';
const expected={roleId:'lf-role-backend-engineer',caseId:'lf-role-backend-engineer-normal',provider:'codex',model:'gpt-5.6-luna'};
const start='# role-smoke started: '+expected.roleId+' run=run-123';
const isolated='# UEC Docker isolation preflight PASS (not certification)';
const passed='# Real-model smoke passed 1/1 selected roles; not Certified.';
const base={
 scope:'role-model-smoke-not-certification',roleId:expected.roleId,runId:'run-123',
 workflowId:'e2e-auto-uec-role-smoke-test',caseId:expected.caseId,
 runStatus:'succeeded',nodeStatus:'succeeded',humanBoundary:false,attempt:1,
 provider:expected.provider,configuredModel:expected.model,promptPin:'0123456789abcdef',
 usage:123,artifactSha256:['a'.repeat(64)],completionEvents:1,completionWarnings:0,
 completionErrors:0,validationErrors:[]
};
const failed={...base,runStatus:'waiting',nodeStatus:'waiting_approval',humanBoundary:true,
 validationErrors:['run status not succeeded','human approval or pause boundary requires manual resolution; smoke stopped','node status not succeeded']};
const lines=(x,tail='AssertionError')=>[isolated,start,JSON.stringify(x),tail].join('\n');
test('retain official FAIL summary and distinguish human boundary',()=>{
 const d=summarizeRoleSmokeOutput(lines(failed),expected,1);
 assert.equal(d.summaryState,'captured');
 assert.deepEqual(d.summary.reasonCodes,['HUMAN_BOUNDARY','NODE_STATUS_NOT_SUCCEEDED','RUN_STATUS_NOT_SUCCEEDED']);
 assert.equal(d.summary.humanBoundary,true);
 assert.equal(d.summary.validationPassed,false);
 assert.equal(d.flags.isolationPassed,true);
 assert.equal(d.flags.roleRunStarted,true);
 assert.equal(d.flags.assertionReported,true);
 assert.equal(d.officialExitCode,1);
 assert.equal(d.certified,false);
});
test('retain PASS summary without claiming certification',()=>{
 const d=summarizeRoleSmokeOutput(lines(base,passed),expected,0);
 assert.equal(d.summaryState,'captured');
 assert.equal(d.summary.validationPassed,true);
 assert.equal(d.summary.reasonCodes.length,0);
 assert.equal(d.flags.modelSmokePassed,true);
 assert.equal(d.officialExitCode,0);
 assert.equal(d.certified,false);
});
test('map unknown and artifact-specific errors to bounded codes, never copy raw output',()=>{
 const secret='SYNTHETIC_PRIVATE_TEST_MARKER';
 const x={...failed,validationErrors:['missing or duplicated required artifact '+secret,'unrecognized provider message '+secret]};
 const d=summarizeRoleSmokeOutput(lines(x,'AssertionError: '+secret),expected,1);
 assert.equal(d.summaryState,'captured');
 assert.deepEqual(d.summary.reasonCodes,['REQUIRED_ARTIFACT_MISSING_OR_DUPLICATE','UNRECOGNIZED_VALIDATION_ERROR']);
 assert.equal(JSON.stringify(d).includes(secret),false);
});
test('pre-summary failures still preserve safe phase flags',()=>{
 const d=summarizeRoleSmokeOutput([isolated,start,'AssertionError: private example'].join('\n'),expected,1);
 assert.equal(d.summaryState,'missing'); assert.equal(d.summary,null);
 assert.equal(d.flags.isolationPassed,true); assert.equal(d.flags.roleRunStarted,true);
 assert.equal(d.flags.assertionReported,true);
 assert.equal(JSON.stringify(d).includes('private example'),false);
});
test('reject wrong identity, malformed, oversized, and duplicate records',()=>{
 for(const raw of [JSON.stringify({...base,roleId:'other-role'}),'{"scope":"role-model-smoke-not-certification",BROKEN',JSON.stringify({...base,validationErrors:Array(257).fill('x')})]){
  const d=summarizeRoleSmokeOutput([isolated,start,raw].join('\n'),expected,1);
  assert.equal(d.summaryState,'rejected');assert.equal(d.summary,null);
 }
 const d=summarizeRoleSmokeOutput([lines(base),JSON.stringify(failed)].join('\n'),expected,1);
 assert.equal(d.summaryState,'ambiguous');assert.equal(d.summary,null);
});
test('provider/model mismatch not raw-copied and invalid summaries never become PASS',()=>{
 const actual='PRIVATE_MODEL_FIELD';
 const d=summarizeRoleSmokeOutput(lines({...failed,provider:'mismatch-or-unavailable',configuredModel:actual}),expected,1);
 assert.equal(d.summaryState,'rejected'); assert.equal(d.summary,null);
 assert.equal(JSON.stringify(d).includes(actual),false);
 const known=summarizeRoleSmokeOutput(lines({...failed,provider:'mismatch-or-unavailable',configuredModel:'mismatch-or-unavailable'}),expected,1);
 assert.equal(known.summaryState,'captured');
 assert.equal(known.summary.providerMatches,false);assert.equal(known.summary.configuredModelMatches,false);
});

test('reject a mismatched run identity and ambiguous starts rather than infer PASS',()=>{
 const other={...base,runId:'run-999'};
 for(const output of [
  lines(other,passed),
  [lines(base,passed),'# role-smoke started: '+expected.roleId+' run=run-999'].join('\n'),
  [isolated,JSON.stringify(base),passed].join('\n'),
 ]){
  const d=summarizeRoleSmokeOutput(output,expected,0);
  assert.equal(d.officialSmokePassed,false);
  assert.notEqual(d.summaryState,'captured');
 }
});
test('reject contradictory success records and respect the official process result',()=>{
 for(const changes of [
  {promptPin:'unavailable'},{completionEvents:0},{completionWarnings:1},
  {completionErrors:1},{artifactSha256:[]},{attempt:'unavailable'},
 ]){
  const d=summarizeRoleSmokeOutput(lines({...base,...changes},passed),expected,0);
  assert.equal(d.summaryState,'captured');
  assert.equal(d.officialSmokePassed,false);
 }
 assert.equal(summarizeRoleSmokeOutput(lines(base,passed),expected,1).officialSmokePassed,false);
 assert.equal(summarizeRoleSmokeOutput(lines(base,passed),expected,0).officialSmokePassed,true);
});

test('producer and external wrapper retain the same bounded diagnostics',()=>{
 const record={...failed,validationErrors:['missing or duplicated required artifact SYNTHETIC_PRIVATE_DATA']};
 const producer=summarizeRoleSmokeRecord(record,expected,'run-123');
 const wrapper=summarizeRoleSmokeOutput(lines(record),expected,1);
 assert.deepEqual(producer,wrapper.summary);
 assert.equal(JSON.stringify(producer).includes('SYNTHETIC_PRIVATE_DATA'),false);
 assert.equal(summarizeRoleSmokeRecord(record,expected,'run-999'),null);
});

test('collector drains real subprocess stdout/stderr through close and retains FAIL',async()=>{
 const {spawn}=await import('node:child_process');
 const {captureRoleSmokeProcess}=await import('../lib/uec-role-smoke-diagnostics.mjs');
 const child=spawn(process.execPath,['-e',
  'process.stdout.write('+JSON.stringify(lines(failed,'')+'\n')+'); process.stderr.write("AssertionError: SYNTHETIC_PRIVATE_OUTPUT"); process.exitCode=1;',
 ],{stdio:['ignore','pipe','pipe']});
 const d=await captureRoleSmokeProcess(child,expected);
 assert.equal(d.summaryState,'captured');
 assert.equal(d.summary.humanBoundary,true);
 assert.equal(d.officialExitCode,1);
 assert.equal(d.flags.assertionReported,true);
 assert.equal(d.officialSmokePassed,false);
 assert.equal(JSON.stringify(d).includes('SYNTHETIC_PRIVATE_OUTPUT'),false);
});
test('collector never trusts pass markers from stderr or unbounded process data',async()=>{
 const {spawn}=await import('node:child_process');
 const {captureRoleSmokeProcess}=await import('../lib/uec-role-smoke-diagnostics.mjs');
 const erroneousOutput=spawn(process.execPath,['-e','process.stderr.write('+JSON.stringify(lines(base,passed)+'\n')+');'],{stdio:['ignore','pipe','pipe']});
 const d=await captureRoleSmokeProcess(erroneousOutput,expected);
 assert.equal(d.officialSmokePassed,false);
 assert.equal(d.summaryState,'missing');
 const oversizedOutput=spawn(process.execPath,['-e','process.stdout.write("x".repeat(3*1024*1024));'],{stdio:['ignore','pipe','pipe']});
 const oversized=await captureRoleSmokeProcess(oversizedOutput,expected);
 assert.equal(oversized.streamLimitExceeded,true);
 assert.equal(oversized.officialSmokePassed,false);
});

test('collector retains emitted FAIL summary from actual Node spec test reporter',async()=>{
 const {spawn}=await import('node:child_process');
 const {captureRoleSmokeProcess}=await import('../lib/uec-role-smoke-diagnostics.mjs');
 const fs=await import('node:fs/promises');
 const path=await import('node:path');
 const dir=await fs.mkdtemp(path.join(process.cwd(),'.uec-diagnostic-test-'));
 try {
  const file=path.join(dir,'fixture.test.mjs');
  await fs.writeFile(file,
   "import {test} from 'node:test'; import assert from 'node:assert/strict';\n"+
   "test('synthetic collector regression',()=>{console.log("+JSON.stringify([lines(failed,''),JSON.stringify(terminalRecord)].join('\n'))+"); assert.fail('SYNTHETIC_PRIVATE_TEST_DETAIL');});\n");
  const env={...process.env};
  delete env.NODE_TEST_CONTEXT;
  const child=spawn(process.execPath,['--test','--test-reporter=spec',file],{env,stdio:['ignore','pipe','pipe']});
  const d=await captureRoleSmokeProcess(child,expected);
  assert.equal(d.summaryState,'captured');
  assert.equal(d.officialExitCode,1);
  assert.equal(d.summary.validationPassed,false);
  assert.equal(d.flags.assertionReported,true);
  assert.equal(d.terminalSummaryState,'captured');
  assert.equal(d.terminalSummary.nodeErrorCategory,'ARTIFACT_STATUS_COMMIT_FAILED');
  assert.equal(d.officialSmokePassed,false);
  assert.equal(JSON.stringify(d).includes('SYNTHETIC_PRIVATE_TEST_DETAIL'),false);
 }finally{
  await fs.rm(dir,{recursive:true,force:true});
 }
});

const phaseCounts={runnerDispatched:1,runnerClaimed:1,runnerStarted:1,runnerCompleted:1,processStarted:1,
 processFinished:1,processFailed:0,processOutputIncomplete:0,processOutputIncompleteKnown:0,processExitCodeKnown:1,
 gateSubmitReceived:0,gateSubmitMissing:0,gateTerminal:0,artifactContractValidated:1,artifactPublished:1,nodeCommitFailed:1};
const terminalRecord={scope:'role-smoke-terminal-diagnostic-not-certification',roleId:expected.roleId,
 caseId:expected.caseId,runId:'run-123',identityMatches:true,attempt:1,nodeErrorPresent:true,
 nodeErrorCategory:'ARTIFACT_STATUS_COMMIT_FAILED',gateDecision:'none',telemetryState:'captured',phaseCounts,processExitCodes:[0],certified:false};
test('retains terminal category emitted by official test before fail/cleanup, without changing verdict',()=>{
 const diagnostic=summarizeRoleSmokeOutput([lines(failed),JSON.stringify(terminalRecord)].join('\n'),expected,1);
 assert.equal(diagnostic.terminalSummaryState,'captured');
 assert.equal(diagnostic.terminalSummary.nodeErrorCategory,'ARTIFACT_STATUS_COMMIT_FAILED');
 assert.equal(diagnostic.terminalSummary.phaseCounts.nodeCommitFailed,1);
 assert.equal(diagnostic.officialSmokePassed,false);
 const legacy=summarizeRoleSmokeOutput(lines(base,passed),expected,0);
 assert.equal(legacy.terminalSummaryState,'missing');
 assert.equal(legacy.officialSmokePassed,true);
});
test('reject wrong terminal identity, duplicate records and unbounded/unrecognized data',()=>{
 const bad=[
  {...terminalRecord,runId:'run-999'},
  {...terminalRecord,nodeErrorCategory:'SYNTHETIC_PRIVATE_RAW_ERROR'},
  {...terminalRecord,nodeError:'SYNTHETIC_PRIVATE_RAW_ERROR'},
  {...terminalRecord,phaseCounts:{...phaseCounts,extra:'SYNTHETIC_PRIVATE_RAW_ERROR'}},
  {...terminalRecord,processExitCodes:[0,999999]},
  {...terminalRecord,phaseCounts:{...phaseCounts,processFailed:2}},
 ];
 for(const x of bad){
  const d=summarizeRoleSmokeOutput([lines(failed),JSON.stringify(x)].join('\n'),expected,1);
  assert.equal(d.terminalSummaryState,'rejected');
  assert.equal(d.terminalSummary,null);
  assert.equal(JSON.stringify(d).includes('SYNTHETIC_PRIVATE_RAW_ERROR'),false);
 }
 const repeated=summarizeRoleSmokeOutput([lines(failed),JSON.stringify(terminalRecord),JSON.stringify(terminalRecord)].join('\n'),expected,1);
 assert.equal(repeated.terminalSummaryState,'ambiguous');
 assert.equal(repeated.terminalSummary,null);
});
test('producer classifies scoped authoritative node.Error and only allowlisted attempt telemetry',async()=>{
 const {summarizeRoleSmokeTerminal}=await import('../lib/uec-role-smoke-diagnostics.mjs');
 const event=(category,name,phase,extras={})=>({runId:'run-123',nodeId:'role',context:{attempt:1},category,name,phase,...extras});
 const evidence={role:{id:expected.roleId},runId:'run-123',workflowId:'workflow-123',projectId:'e2e-auto',caseId:expected.caseId,
  run:{id:'run-123',workflowId:'workflow-123',executionContext:{projectId:'e2e-auto'},
   workflowSnapshot:{nodes:[{id:'role',type:'agent',agentId:expected.roleId}]},nodes:{role:{status:'failed',attempt:1,error:'保存节点终态和产物失败：SYNTHETIC_PRIVATE_RAW_ERROR'}}},
  telemetry:[
   event('sandbox','runner.dispatch','start'),event('sandbox','runner.claimed','progress'),
   event('process','runner.started','start'),event('sandbox','runner.completed','finish'),
   event('process','process.started','start'),event('process','process.finished','finish',{level:'info',attributes:{exitCode:0,secret:'SYNTHETIC_PRIVATE_RAW_ERROR'}}),
   event('artifact','artifact.contract.validated','finish'),event('artifact','artifact.published','finish'),
   event('orchestration','node.commit.failed','finish',{message:'SYNTHETIC_PRIVATE_RAW_ERROR'}),
   event('process','process.finished','finish',{context:{attempt:9},level:'error',attributes:{exitCode:1}}),
   event('process','process.finished','finish',{runId:'run-999',level:'error',attributes:{exitCode:1}}),
   event('process','process.finished','finish',{nodeId:'isolation',level:'error',attributes:{exitCode:1}}),
   event('verification','process.finished','finish',{level:'error',attributes:{exitCode:1}}),
   event('process','process.finished','progress',{level:'error',attributes:{exitCode:1}}),
  ]};
 const result=summarizeRoleSmokeTerminal(evidence);
 assert.deepEqual(result,terminalRecord);
 assert.equal(JSON.stringify(result).includes('SYNTHETIC_PRIVATE_RAW_ERROR'),false);
 evidence.run.nodes.role.error='unrecognized SCT SYNTHETIC_PRIVATE_RAW_ERROR';
 assert.equal(summarizeRoleSmokeTerminal(evidence).nodeErrorCategory,'UNCLASSIFIED_NODE_ERROR');
 evidence.run.nodes.role.error='artifact contract: 产物交接失败：SYNTHETIC_PRIVATE_RAW_ERROR';
 assert.equal(summarizeRoleSmokeTerminal(evidence).nodeErrorCategory,'ARTIFACT_HANDOFF_FAILED');
 evidence.run.nodes.role.error='执行结果回传失败：SYNTHETIC_PRIVATE_RAW_ERROR';
 assert.equal(summarizeRoleSmokeTerminal(evidence).nodeErrorCategory,'RUNNER_RESULT_REPORT_FAILED');
 evidence.run.nodes.role.error='产物交接失败：执行结果回传失败：SYNTHETIC_PRIVATE_RAW_ERROR';
 assert.equal(summarizeRoleSmokeTerminal(evidence).nodeErrorCategory,'RUNNER_RESULT_REPORT_FAILED');
 evidence.run.nodes.role.error=undefined;
 assert.equal(summarizeRoleSmokeTerminal(evidence).nodeErrorCategory,'NODE_ERROR_UNAVAILABLE');
 evidence.run.executionContext.projectId='foreign';
 const unverified=summarizeRoleSmokeTerminal(evidence);
 assert.equal(unverified.identityMatches,false);
 assert.equal(unverified.nodeErrorCategory,'IDENTITY_UNVERIFIED');
 assert.equal(unverified.telemetryState,'unavailable');
 assert.equal(unverified.phaseCounts.nodeCommitFailed,0);
 assert.deepEqual(unverified.processExitCodes,[]);
 evidence.runId='SYNTHETIC_PRIVATE_RAW_ERROR';
 const badIdentity=summarizeRoleSmokeTerminal(evidence);
 assert.equal(badIdentity.runId,'unavailable');
 assert.equal(badIdentity.identityMatches,false);
 assert.equal(JSON.stringify(badIdentity).includes('SYNTHETIC_PRIVATE_RAW_ERROR'),false);
});

const roleId='lf-role-backend-engineer',caseId=roleId+'-normal',runId='run-123',workflowId='workflow-123';
const secret='SYNTHETIC_PRIVATE_GATE_REASON';
const event=(name,phase,extras={})=>({runId,nodeId:'role',context:{attempt:1},category:'verification',name,phase,...extras});
const fixture=(decision,error)=>{
 const node={status:'failed',attempt:1,error,...(decision===null?{}:{gateResult:{decision,reason:secret,summary:secret,findings:[{title:secret,evidence:secret}]}})};
 return {role:{id:roleId},caseId,runId,workflowId,projectId:'e2e-auto',
  run:{id:runId,workflowId,executionContext:{projectId:'e2e-auto'},workflowSnapshot:{nodes:[{id:'role',type:'agent',agentId:roleId}]},nodes:{role:node}},
  telemetry:[event('gate.submit.received','finish',{attributes:{decision,reason:secret}}),event('gate.terminal','finish',{message:secret}),
    event('gate.submit.missing','progress',{context:{attempt:2},message:secret}),event('gate.terminal','finish',{runId:'run-999'})]};
};
test('source-defined gate terminal decisions have bounded categories, never reasons',()=>{
 const cases=[
 ['fail','agent submitted terminal failure: '+secret,'GATE_TERMINAL_FAIL'],
 ['rework','agent requested rework but this node has no rework target (rejectTo); treated as fail: '+secret,'GATE_REWORK_NO_TARGET'],
 ['rework','agent requested upstream rework: '+secret,'GATE_REWORK_REQUESTED'],
 ['human','agent requested human confirmation: '+secret,'GATE_HUMAN_REQUESTED'],
 ['pass','artifact contract: '+secret,'ARTIFACT_CONTRACT_FAILED'],
 [null,'unsupported agent terminal decision "'+secret+'"','GATE_DECISION_UNSUPPORTED'],
 [null,'submit_gate_result payload is invalid: '+secret,'GATE_SUBMIT_INVALID'],
 [null,'submit_gate_result decision "'+secret+'" is invalid','GATE_SUBMIT_INVALID'],
 [null,'submit_gate_result reason is required','GATE_SUBMIT_INVALID'],
 [null,'submit_gate_result actionRequired is required for human decisions','GATE_SUBMIT_INVALID'],
 [null,'submit_gate_result exceeds size limits','GATE_SUBMIT_INVALID'],
 [null,'submit_gate_result contains an invalid finding','GATE_SUBMIT_INVALID'],
 [null,'未调用 submit_gate_result，且执行器没有返回可恢复的 CLI session ID','GATE_SUBMIT_MISSING'],
 [null,'未收到 submit_gate_result，恢复 CLI session 后仍未提交','GATE_SUBMIT_MISSING'],
 [null,'clear submit_gate_result: '+secret,'GATE_SUBMIT_CLEAR_FAILED'],
 [null,'保存节点等待确认状态失败（'+secret+'）：agent requested human confirmation: '+secret,'GATE_WAIT_STATE_COMMIT_FAILED'],
 [null,'restore runner artifacts: '+secret,'RUNNER_ARTIFACT_RESTORE_FAILED'],
 ];
 for(const [decision,error,category] of cases){
  const result=summarizeRoleSmokeTerminal(fixture(decision,error));
  assert.equal(result.nodeErrorCategory,category,error);
  assert.equal(result.gateDecision,decision??'none');
  assert.equal(result.phaseCounts.gateSubmitReceived,1);
  assert.equal(result.phaseCounts.gateTerminal,1);
  assert.equal(result.phaseCounts.gateSubmitMissing,0);
  assert.equal(JSON.stringify(result).includes(secret),false);
  assert.equal(result.certified,false);
 }
});
test('unknown decision and foreign identities fail closed; wrapper accepts only closed enum and phase counts',()=>{
 const f=fixture(secret,'unknown '+secret);
 const d=summarizeRoleSmokeTerminal(f);
 assert.equal(d.gateDecision,'unavailable');
 assert.equal(d.nodeErrorCategory,'UNCLASSIFIED_NODE_ERROR');
 assert.equal(JSON.stringify(d).includes(secret),false);
 const line=x=>['# role-smoke started: '+roleId+' run='+runId,JSON.stringify(x)].join('\n');
 const expected={roleId,caseId,provider:'codex',model:'gpt-5.6-luna'};
 const parsed=summarizeRoleSmokeOutput(line(d),expected,1);
 assert.equal(parsed.terminalSummaryState,'captured');
 assert.equal(parsed.terminalSummary.gateDecision,'unavailable');
 assert.equal(summarizeRoleSmokeOutput(line({...d,gateDecision:secret}),expected,1).terminalSummaryState,'rejected');
 f.run.executionContext.projectId='foreign';const foreign=summarizeRoleSmokeTerminal(f);
 assert.equal(foreign.gateDecision,'unavailable');assert.equal(foreign.phaseCounts.gateSubmitReceived,0);
 assert.equal(JSON.stringify(foreign).includes(secret),false);
});

test('process attribute evidence distinguishes absent attributes, explicit false and true',()=>{
 const f=fixture('pass','artifact contract: '+secret);
 const process=(attributes,extras={})=>({runId,nodeId:'role',context:{attempt:1},category:'process',name:'process.finished',phase:'finish',attributes,...extras});
 f.telemetry=[process(undefined),process({outputIncomplete:false,exitCode:0}),process({outputIncomplete:true,exitCode:1},{level:'error'}),
   process({outputIncomplete:'false',exitCode:'0'}),process({outputIncomplete:true,exitCode:255},{context:{attempt:2}})];
 const d=summarizeRoleSmokeTerminal(f);
 assert.equal(d.phaseCounts.processFinished,4);
 assert.equal(d.phaseCounts.processOutputIncompleteKnown,2);
 assert.equal(d.phaseCounts.processOutputIncomplete,1);
 assert.equal(d.phaseCounts.processExitCodeKnown,2);
 assert.deepEqual(d.processExitCodes,[0,1]);
 const identity={roleId,caseId,provider:'codex',model:'gpt-5.6-luna'};
 const line=x=>['# role-smoke started: '+roleId+' run='+runId,JSON.stringify(x)].join('\n');
 assert.equal(summarizeRoleSmokeOutput(line(d),identity,1).terminalSummaryState,'captured');
 for(const bad of [
  {...d,phaseCounts:{...d.phaseCounts,processOutputIncompleteKnown:0}},
  {...d,phaseCounts:{...d.phaseCounts,processExitCodeKnown:0}},
  {...d,phaseCounts:{...d.phaseCounts,processExitCodeKnown:5}},
 ]){
  assert.equal(summarizeRoleSmokeOutput(line(bad),identity,1).terminalSummaryState,'rejected');
 }
 f.telemetry=[process(undefined)];
 const absent=summarizeRoleSmokeTerminal(f);
 assert.equal(absent.phaseCounts.processFinished,1);
 assert.equal(absent.phaseCounts.processOutputIncompleteKnown,0);
 assert.equal(absent.phaseCounts.processExitCodeKnown,0);
 assert.equal(absent.phaseCounts.processOutputIncomplete,0);
 assert.deepEqual(absent.processExitCodes,[]);
});
