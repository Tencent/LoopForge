import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {spawnSync} from 'node:child_process';
import {mkdtempSync,writeFileSync,symlinkSync,unlinkSync,rmSync} from 'node:fs';
import {join} from 'node:path';
import {test} from 'node:test';
import * as roleModel from '../lib/uec-role-model.mjs';
const {roleModelTargetAllowed, validateRoleModelEvidence} = roleModel;

const env = {
  AGENTFLOW_E2E_UEC_DRAFT: '1',
  AGENTFLOW_E2E_UEC_ROLE_MODEL: '1',
  AGENTFLOW_E2E_BASE: 'http://127.0.0.1:18090',
  AGENTFLOW_E2E_PROJECT: 'e2e-auto',
  AGENTFLOW_E2E_MODEL_ID: 'model-fixture',
  AGENTFLOW_E2E_EXECUTOR: 'codex',
  AGENTFLOW_E2E_UEC_RUNNER_ID:'runner-fixture',
};
const cfg = {base: env.AGENTFLOW_E2E_BASE, projectId: 'e2e-auto', executor: 'codex', model: true, modelID:env.AGENTFLOW_E2E_MODEL_ID,runnerID:env.AGENTFLOW_E2E_UEC_RUNNER_ID};
const hash = value => createHash('sha256').update(value).digest('hex');

test('paid role model smoke requires an explicit local disposable target and real provider', () => {
  assert.equal(roleModelTargetAllowed(cfg, env), true);
  for (const override of [
    {base:'https://production.example.com'}, {base:'http://127.0.0.1:18090/path'},
    {projectId:'other'}, {executor:'mock'}, {executor:'codebuddy'}, {model:false}, {modelID:'other-model'},
  ]) assert.equal(roleModelTargetAllowed({...cfg,...override}, env), false);
  for (const key of Object.keys(env))
    assert.equal(roleModelTargetAllowed(cfg, {...env,[key]:''}), false, key);
});

test('role smoke requires a valid explicit model identifier in both cfg and environment', () => {
  for (const modelID of ['', ' ', 'default', 'DEFAULT', 'mock', 'auto', 'unknown', 'model with space', 'model\nname']) {
    assert.equal(roleModelTargetAllowed({...cfg,modelID}, {...env,AGENTFLOW_E2E_MODEL_ID:modelID}), false, JSON.stringify(modelID));
  }
  const modelID='openrouter/example:free';
  assert.equal(roleModelTargetAllowed({...cfg,executor:'opencode',modelID}, {...env,AGENTFLOW_E2E_EXECUTOR:'opencode',AGENTFLOW_E2E_MODEL_ID:modelID}), true);
});

const role={id:'lf-role-fixture',executorId:'codex',model:'model-fixture',prompt:'Synthetic prompt',artifactOutputs:[{name:'report',path:'report.md',mediaType:'text/markdown',required:true}]};
const runId='run-fixture';
const workflowId='workflow-fixture';
const body='Synthetic artifact for unit test only.\n';
function fixtureProbe(selected) {
  const run={id:'run-probe',workflowId:'wf-probe',status:'succeeded',
    workflowSnapshot:{sandboxSnapshot:isolationSnapshot,nodes:[{id:'isolation',type:'script'}]},
    executionContext:{...isolationContext},nodes:{isolation:{status:'succeeded',attempt:1}}};
  return {run,runId:run.id,workflowId:run.workflowId,cfg:selected,
    marker:'LF_UEC_ISOLATION_1111111111111111',logs:'LF_UEC_ISOLATION_1111111111111111\n'};
}
function fixture() {
  const selected={...cfg,modelSandbox:isolationSandbox.id,runnerID:'runner-fixture'};
  const probe=fixtureProbe(selected);
  return {
    isolation:{probe,cfg:selected,marker:'LF_UEC_ISOLATION_0123456789abcdef',logs:'LF_UEC_ISOLATION_0123456789abcdef\n'},
    role,runId,workflowId,projectId:cfg.projectId,expectedProvider:'codex',expectedModel:'model-fixture',
    run:{id:runId,workflowId,status:'succeeded',executionContext:{...isolationContext},
      workflowSnapshot:{sandboxSnapshot:isolationSnapshot,edges:[{source:'isolation',target:'role',when:'success'}],nodes:[{id:'isolation',type:'script'},{id:'role',type:'agent',agentId:role.id,executorId:role.executorId,artifactOutputs:role.artifactOutputs}]},
      nodes:{isolation:{status:'succeeded',attempt:1},role:{status:'succeeded',attempt:1,provider:'codex',model:'model-fixture',usage:{totalTokens:5}}},
      artifacts:[{id:'artifact-id',runId,nodeId:'role',attempt:1,name:'report',path:'report.md',mediaType:'text/markdown',size:Buffer.byteLength(body),sha256:hash(body)}]},
    pins:[{runId,assetKind:'agent',assetId:role.id,hash:hash(role.prompt).slice(0,16)}],
    artifactBodies:{'artifact-id':body},
    telemetry:[{runId,nodeId:'role',category:'lifecycle',name:'agent.completed',phase:'finish',provider:'codex',context:{attempt:1}}],
  };
}
function detects(data,field) {
  assert.ok(validateRoleModelEvidence(data).some(error=>error.includes(field)), field);
}

test('checks model completion, actual role pin and artifact digest without granting certification', () => {
  assert.deepEqual(validateRoleModelEvidence(fixture()), []);
});

test('rejects a failed, mocked, wrong-project or unrelated model node', () => {
  let data=fixture();
  data.run.status='failed';
  detects(data,'run status');
  data=fixture();
  data.run.executionContext.projectId='foreign';
  detects(data,'project');
  data=fixture();
  data.run.nodes.role.status='skipped';
  detects(data,'node status');
  data=fixture();
  data.run.nodes.role.provider='mock';
  detects(data,'provider');
  data=fixture();
  data.run.workflowSnapshot.nodes=[{id:'role',type:'agent',agentId:'wrong'}];
  detects(data,'role identity');
});

test('rejects uncaptured prompt pin, missing model completion and stale/tampered artifacts', () => {
  let data=fixture();
  data.pins[0].hash='not-current';
  detects(data,'role pin');
  data=fixture();
  data.telemetry=[];
  detects(data,'completion telemetry');
  data=fixture();
  data.run.artifacts[0].attempt=2;
  detects(data,'required artifact');
  data=fixture();
  data.run.artifacts[0].runId='foreign';
  detects(data,'required artifact');
  data=fixture();
  data.telemetry[0].context.attempt=2;
  detects(data,'completion telemetry');
  data=fixture();
  data.telemetry[0].level='warn';
  detects(data,'completion telemetry');
  data=fixture();
  data.artifactBodies['artifact-id']='tampered';
  detects(data,'digest');
});

test('usage may be unavailable, but a genuine provider/model and completion telemetry remain required', () => {
  const data=fixture();
  delete data.run.nodes.role.usage;
  assert.deepEqual(validateRoleModelEvidence(data), []);
  data.run.nodes.role.model='';
  detects(data,'model');
});


test('runtime model must match an explicit staged provider/model pin', () => {
  let data=fixture();
  data.run.nodes.role.model='other-model';
  detects(data,'model');
  data=fixture();
  delete data.expectedModel;
  detects(data,'model');
  data=fixture();
  data.role={...data.role,model:'other-model'};
  detects(data,'model');
  data=fixture();
  data.role={...data.role,executorId:'claude'};
  detects(data,'provider');
  data=fixture();
  data.run.workflowSnapshot.nodes[1].executorId='claude';
  detects(data,'provider');
});


test('requires token and local-login identity to own the isolated private project', () => {
  const localUser={id:900001,loginName:'e2e-local',isPlatformAdmin:true};
  const tokenUser={...localUser};
  const project={id:'e2e-auto',ownerId:900001,members:[{userId:900001,role:'maintainer'}]};
  const otherAdmin={id:900002,loginName:'other-admin',isPlatformAdmin:true};
  assert.equal(roleModel.roleModelProjectAllowed({...project,ownerId:900002,members:[]},otherAdmin,otherAdmin,cfg.projectId),false);
  const allowed=(p=project, local=localUser, owner=tokenUser)=>roleModel.roleModelProjectAllowed(p,local,owner,cfg.projectId);
  assert.equal(allowed(),true);
  assert.equal(allowed({...project,id:'other'}),false);
  assert.equal(allowed({...project,ownerId:4567}),false);
  assert.equal(allowed({...project,restricted:true}),false);
  assert.equal(allowed({...project,members:[{userId:4567,role:'viewer'}]}),false);
  assert.equal(allowed(project,{...localUser,isPlatformAdmin:false}),false);
  assert.equal(allowed(project,{...localUser,isGuest:true}),false);
  assert.equal(allowed(project,localUser,{...tokenUser,id:4567}),false);
  assert.equal(allowed(project,localUser,{...tokenUser,loginName:'someone-else'}),false);
  assert.equal(allowed(project,localUser,{...tokenUser,isPlatformAdmin:false}),false);
  assert.equal(allowed(project,localUser,null),false);
});

test('cleanup requires exact persisted private asset snapshot, including every nested field', () => {
  const saved={id:'role',projectId:'e2e-auto',name:'role',model:'model-fixture',executorId:'codex',
    artifactOutputs:[{name:'report',path:'report.md'}],version:1};
  const snapshot=structuredClone(saved);
  const matches=(current,before=snapshot)=>roleModel.roleModelCleanupMatches(current,before,cfg.projectId);
  assert.equal(matches(saved),true);
  assert.equal(matches(saved,null),false);
  assert.equal(matches({...saved,model:'other'}),false);
  assert.equal(matches({...saved,artifactOutputs:[{name:'report',path:'other.md'}]}),false);
  assert.equal(matches({...saved,unknownField:'new'}),false);
  assert.equal(matches({...saved,version:2}),false);
  assert.equal(matches({...saved,projectId:'other'},{...snapshot,projectId:'other'}),false);
  assert.equal(matches({...saved,shared:true},{...snapshot,shared:true}),false);
  assert.equal(matches({...saved,generic:true},{...snapshot,generic:true}),false);
  assert.equal(matches(null),false);
});


test('stops polling at a terminal state or human/pause boundary without treating either as success', () => {
  for (const status of ['succeeded','failed','cancelled','rejected','waiting','paused','waiting_approval'])
    assert.equal(roleModel.roleModelBoundary({status}),true,status);
  for (const status of ['queued','pending','running','cancelling',''])
    assert.equal(roleModel.roleModelBoundary({status}),false,status);
  assert.equal(roleModel.roleModelBoundary({status:'running',nodes:{role:{status:'waiting_approval'}}}),true);
  assert.equal(roleModel.roleModelBoundary({status:'running',pauseRequested:true}),true);
  assert.equal(roleModel.roleModelBoundary(null),false);
  const data=fixture();
  data.run.status='waiting';
  data.run.nodes.role.status='waiting_approval';
  assert.ok(validateRoleModelEvidence(data).length > 0,'human wait must not validate as success');
  const inconsistent=fixture();
  inconsistent.run.pauseRequested=true;
  assert.ok(validateRoleModelEvidence(inconsistent).length > 0,'paused run must not validate as success');
});

test('captures compact sanitized evidence for a rejected or incomplete run without raw messages', () => {
  const data=fixture();
  data.run.status='waiting';
  data.run.error='PRIVATE_RAW_PROVIDER_MESSAGE';
  data.run.nodes.role.status='waiting_approval';
  data.run.nodes.role.model='PRIVATE_UNEXPECTED_MODEL';
  data.run.nodes.role.gateResult={decision:'human',reason:'PRIVATE_GATE_TEXT'};
  data.telemetry[0].level='warn';
  data.telemetry[0].message='PRIVATE_TELEMETRY_PAYLOAD';
  data.run.artifacts[0].content='PRIVATE_ARTIFACT_BODY';
  const validationErrors=validateRoleModelEvidence(data);
  const summary=roleModel.roleModelEvidenceSummary({...data,caseId:'role-normal',validationErrors});
  assert.equal(summary.runStatus,'waiting');
  assert.equal(summary.nodeStatus,'waiting_approval');
  assert.equal(summary.configuredModel,'mismatch-or-unavailable');
  assert.equal(summary.completionEvents,1);
  assert.equal(summary.completionWarnings,1);
  assert.deepEqual(summary.artifactSha256,[hash(body)]);
  assert.deepEqual(summary.validationErrors,validationErrors);
  assert.equal(JSON.stringify(summary).includes('PRIVATE_'),false);
});

const isolationSandbox = {id:'e2e-model-docker',projectId:'e2e-auto',driver:'docker',privileged:false,shared:false};
const isolationSnapshot = {profile:isolationSandbox,dockerfile:{content:'FROM test-only-image'}};
const isolationContext = {projectId:'e2e-auto',executionMode:'runner',executionRunnerId:'runner-fixture'};

test('paid smoke rejects native, privileged, shared and foreign model sandboxes before dispatch', () => {
  const selected={...cfg,modelSandbox:isolationSandbox.id,runnerID:'runner-fixture'};
  assert.equal(roleModel.roleModelSandboxAllowed(isolationSandbox,selected),true);
  for(const change of [
    {driver:'native'},{driver:'bwrap'},{driver:'seatbelt'},{driver:'local'},
    {privileged:true},{shared:true},{projectId:'foreign'},{id:'other'},
  ]) assert.equal(roleModel.roleModelSandboxAllowed({...isolationSandbox,...change},selected),false,JSON.stringify(change));
  assert.equal(roleModel.roleModelSandboxAllowed(null,selected),false);
});

test('isolation probe requires real terminal script success, the Docker snapshot, execution machine and exact proof', () => {
  const selected={...cfg,modelSandbox:isolationSandbox.id,runnerID:'runner-fixture'};
  const probe={id:'run-probe',workflowId:'wf-probe',status:'succeeded',
    workflowSnapshot:{sandboxSnapshot:isolationSnapshot,nodes:[{id:'isolation',type:'script'}]},
    executionContext:isolationContext,nodes:{isolation:{status:'succeeded',attempt:1}}};
  const marker='LF_UEC_ISOLATION_0123456789abcdef';
  const proof={run:probe,runId:'run-probe',workflowId:'wf-probe',cfg:selected,logs:marker+'\n',marker};
  assert.deepEqual(roleModel.validateRoleModelIsolationProbe(proof),[]);
  for(const bad of [
    {...proof,logs:'some output'}, {...proof,logs:'not '+marker},
    {...proof,run:{...probe,id:'other'}},
    {...proof,run:{...probe,status:'failed'}},
    {...proof,run:{...probe,nodes:{isolation:{status:'failed',attempt:1}}}},
    {...proof,run:{...probe,executionContext:{...isolationContext,executionRunnerId:''}}},
    {...proof,run:{...probe,executionContext:{...isolationContext,executionMode:'cloud'}}},
    {...proof,run:{...probe,executionContext:{...isolationContext,executionPool:'cloud'}}},
    {...proof,run:{...probe,executionContext:{...isolationContext,projectId:'other'}}},
    {...proof,run:{...probe,workflowSnapshot:{...probe.workflowSnapshot,sandboxSnapshot:{profile:{...isolationSandbox,driver:'native'}}}}},
  ]) assert.notEqual(roleModel.validateRoleModelIsolationProbe(bad).length,0);
  assert.equal(roleModel.roleModelIsolationMatches(probe,probe,selected),true);
  assert.equal(roleModel.roleModelIsolationMatches(probe,{...probe,executionContext:{...isolationContext,executionRunnerId:'other'}},selected),false);
  assert.equal(roleModel.roleModelIsolationMatches(probe,{...probe,workflowSnapshot:{...probe.workflowSnapshot,sandboxSnapshot:{...isolationSnapshot,dockerfile:{content:'FROM changed'}}}},selected),false);
});

test('role evidence rejects a run lacking a successful preceding isolation gate when a probe is supplied', () => {
  const data=fixture();
  const selected={...cfg,modelSandbox:isolationSandbox.id,runnerID:'runner-fixture'};
  const probe=fixtureProbe(selected);
  data.run.executionContext=isolationContext;
  data.run.workflowSnapshot.sandboxSnapshot=isolationSnapshot;
  delete data.isolation;
  detects(data,'isolation gate');
  data.isolation={probe,cfg:selected,marker:'LF_UEC_ISOLATION_0123456789abcdef',logs:'LF_UEC_ISOLATION_0123456789abcdef\n'};
  data.run.workflowSnapshot.nodes.shift();
  detects(data,'isolation gate');
  data.run.workflowSnapshot.nodes.unshift({id:'isolation',type:'script'});
  data.run.workflowSnapshot.edges=[{source:'isolation',target:'role',when:'success'}];
  data.run.nodes.isolation={status:'succeeded',attempt:1};
  assert.deepEqual(validateRoleModelEvidence(data),[]);
  data.run.nodes.isolation.status='failed';
  detects(data,'isolation gate');
});

test('model smoke requires an explicit fixed online project Runner, not platform or pool routing',()=>{
  const selected={...cfg,modelSandbox:isolationSandbox.id,runnerID:'runner-fixture'};
  const defaults={runnerId:'runner-fixture',projectRunnerId:'runner-fixture',projectRunnerMode:'',
    online:true,cloudPool:{configured:false},runner:{id:'runner-fixture',ownerUserId:900001,status:'online'}};
  assert.equal(roleModel.roleModelRunnerAllowed(defaults,selected),true);
  for(const change of [
    {projectRunnerMode:'auto'},{projectRunnerMode:'platform'},{projectRunnerId:''},
    {runnerId:'other'},{online:false},{cloudPool:{configured:true}},
    {runner:{...defaults.runner,ownerUserId:1}},
  ]) assert.equal(roleModel.roleModelRunnerAllowed({...defaults,...change},selected),false,JSON.stringify(change));
});

test('role smoke rejects a probe with no terminal proof even if sandbox and runner match',()=>{
  const data=fixture();
  data.isolation.probe.run.status='failed';
  detects(data,'isolation gate');
});

test('isolation script uses only a generated canary and nonce, with valid shell syntax',()=>{
  const canary='/checkout with spaces/uec-canary-0123456789abcdef0123456789abcdef.txt';
  const marker='LF_UEC_ISOLATION_0123456789abcdef';
  const body=roleModel.roleModelIsolationScript({canary,marker});
  assert.match(body,/\.dockerenv/);
  assert.match(body,/CapEff/);
  assert.match(body,/NoNewPrivs/);
  assert.ok(body.includes(canary));
  if (process.platform!=='win32') assert.equal(spawnSync('sh',['-n'],{input:body}).status,0);
  for(const invalid of [
    {canary:'relative/uec-canary-0123456789abcdef0123456789abcdef.txt',marker},
    {canary:'/some/secret.txt',marker},
    {canary:'/tmp/uec-canary-0123456789abcdef0123456789abcdef.txt',marker},
    {canary:'/checkout/../uec-canary-0123456789abcdef0123456789abcdef.txt',marker},
    {canary,marker:'echo something'},
  ]) assert.throws(()=>roleModel.roleModelIsolationScript(invalid));
});

// Execute the actual host-canary guard in a real shell with synthetic data.
// A failed non-final command in an AND-list does not trigger set -e.
test('isolation stops immediately for an existing host canary or dangling link',{skip:process.platform==='win32'},()=>{
  const dir=mkdtempSync(join(process.cwd(),'.uec-test-'));
  const canary=join(dir,'uec-canary-0123456789abcdef0123456789abcdef.txt');
  const marker='LF_UEC_ISOLATION_0123456789abcdef';
  try {
    const body=roleModel.roleModelIsolationScript({canary,marker});
    const guard=body.split('\n').filter(line=>line.includes(canary));
    assert.ok(guard.length>0);
    const probe=()=>spawnSync('sh',['-c',['set -eu',...guard,'echo '+marker].join('\n')],{encoding:'utf8'});
    assert.equal(probe().status,0);
    writeFileSync(canary,'synthetic only');
    assert.notEqual(probe().status,0);
    assert.ok(!probe().stdout.includes(marker));
    unlinkSync(canary);
    symlinkSync(join(dir,'missing'),canary);
    assert.notEqual(probe().status,0);
    assert.ok(!probe().stdout.includes(marker));
  } finally { rmSync(dir,{recursive:true,force:true}); }
});

// randomID() generates 12 random bytes encoded with RawURLEncoding, whose
// alphabet includes both '-' and '_'. Exercise all three independent guards.
const base64urlRunnerID = 'runner-Ab_cd-Ef01234567';
const runnerSelection = runnerID => ({
  ...cfg, modelSandbox:isolationSandbox.id, runnerID,
});
const runnerDefaults = runnerID => ({
  runnerId:runnerID, projectRunnerId:runnerID, projectRunnerMode:'',
  online:true, cloudPool:{configured:false}, runner:{id:runnerID,ownerUserId:900001,status:'online'},
});
const runnerProbe = runnerID => {
  const probe = fixtureProbe(runnerSelection(runnerID));
  probe.run.executionContext.executionRunnerId=runnerID;
  return probe;
};

test('target guard accepts a pinned Base64URL Runner ID containing an underscore',()=>{
  const selected=runnerSelection(base64urlRunnerID);
  const selectedEnv={...env,AGENTFLOW_E2E_UEC_RUNNER_ID:base64urlRunnerID};
  assert.equal(roleModel.roleModelTargetAllowed(selected,selectedEnv),true);
  assert.equal(roleModel.roleModelTargetAllowed(selected,env),false,'environment must pin the same Runner');
  assert.equal(roleModel.roleModelTargetAllowed({...selected,base:'https://production.example.test'},selectedEnv),false);
});

test('routing guard accepts an underscore only on the exact owned online project Runner',()=>{
  const selected=runnerSelection(base64urlRunnerID);
  const defaults=runnerDefaults(base64urlRunnerID);
  assert.equal(roleModel.roleModelRunnerAllowed(defaults,selected),true);
  for(const change of [
    {runnerId:'runner-other'}, {projectRunnerId:'runner-other'}, {projectRunnerMode:'auto'},
    {projectRunnerMode:'platform'}, {online:false}, {cloudPool:{configured:true}},
    {runner:{...defaults.runner,id:'runner-other'}}, {runner:{...defaults.runner,ownerUserId:1}},
    {runner:{...defaults.runner,status:'offline'}},
  ]) assert.equal(roleModel.roleModelRunnerAllowed({...defaults,...change},selected),false,JSON.stringify(change));
});

test('isolation proof recognizes the same Base64URL Runner without accepting alternate execution identities',()=>{
  const selected=runnerSelection(base64urlRunnerID);
  const proof=runnerProbe(base64urlRunnerID);
  assert.deepEqual(roleModel.validateRoleModelIsolationProbe(proof),[]);
  assert.equal(roleModel.roleModelIsolationMatches(proof.run,proof.run,selected),true);
  for(const change of [
    {executionRunnerId:'runner-other'}, {executionMode:'cloud'}, {executionPool:'cloud'}, {projectId:'foreign'},
  ]) assert.equal(roleModel.roleModelIsolationMatches(proof.run,
    {...proof.run,executionContext:{...proof.run.executionContext,...change}},selected),false,JSON.stringify(change));
});

test('all Runner guards continue rejecting non-Base64URL identifiers',()=>{
  for(const runnerID of ['runner-', 'other-A_b','runner-a/b','runner-a+b','runner-a=b','runner-a.b','runner-a b','runner-a\n','runner-a%5Fb']){
    const selected=runnerSelection(runnerID);
    assert.equal(roleModel.roleModelTargetAllowed(selected,{...env,AGENTFLOW_E2E_UEC_RUNNER_ID:runnerID}),false,runnerID);
    assert.equal(roleModel.roleModelRunnerAllowed(runnerDefaults(runnerID),selected),false,runnerID);
    const proof=runnerProbe(runnerID);
    assert.notEqual(roleModel.validateRoleModelIsolationProbe(proof).length,0,runnerID);
  }
});
