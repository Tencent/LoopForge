import {test} from 'node:test';
import assert from 'node:assert/strict';
import {summarizeRoleSmokeOutput,summarizeRoleSmokeRecord} from '../lib/uec-role-smoke-diagnostics.mjs';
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
   "test('synthetic collector regression',()=>{console.log("+JSON.stringify(lines(failed,''))+"); assert.fail('SYNTHETIC_PRIVATE_TEST_DETAIL');});\n");
  const env={...process.env};
  delete env.NODE_TEST_CONTEXT;
  const child=spawn(process.execPath,['--test','--test-reporter=spec',file],{env,stdio:['ignore','pipe','pipe']});
  const d=await captureRoleSmokeProcess(child,expected);
  assert.equal(d.summaryState,'captured');
  assert.equal(d.officialExitCode,1);
  assert.equal(d.summary.validationPassed,false);
  assert.equal(d.flags.assertionReported,true);
  assert.equal(d.officialSmokePassed,false);
  assert.equal(JSON.stringify(d).includes('SYNTHETIC_PRIVATE_TEST_DETAIL'),false);
 }finally{
  await fs.rm(dir,{recursive:true,force:true});
 }
});
