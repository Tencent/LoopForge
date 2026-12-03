import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {createHash,randomBytes} from 'node:crypto';
import {spawn,spawnSync,execFileSync} from 'node:child_process';
import * as observation from '../lib/uec-observation-barrier.mjs';
const {buildObservationBarrierScript,parseObservationBarrierScript,registerObservationWorkflow,assertObservationGate}=observation;
import {buildTddSnapshotScript,buildTddCollectScript} from '../lib/uec-tdd-terminal-scripts.mjs';
const sha=b=>createHash('sha256').update(b).digest('hex');
const nonce=()=>randomBytes(16).toString('hex');
const makeTmp=t=>{const d=fs.mkdtempSync(path.join(os.tmpdir(),'uec-observer-barrier-'));t.after(()=>fs.rmSync(d,{recursive:true,force:true}));return d};
const makeAck=(t,n)=>{const p='/tmp/lf-uec-observer-'+n+'.ack';t.after(()=>{try{fs.unlinkSync(p)}catch(e){if(e.code!=='ENOENT')throw e}});return p};
const touch=p=>fs.closeSync(fs.openSync(p,'wx',0o600));
const shell=(script,cwd,env=process.env)=>spawnSync('sh',['-lc',script],{cwd,env,encoding:'utf8',timeout:5000});
const engineRun=body=>['export AGENTFLOW_WORKSPACE="$PWD"',"export AGENTFLOW_EXECUTION_SCOPE='run'","export AGENTFLOW_WORK_BRANCHES='repo\tmain\tmain'","export AGENTFLOW_ARTIFACT_INPUT_PREFIX=''",body].join('\n');
const engineRepo=body=>['export AGENTFLOW_WORKSPACE="$PWD"',"export AGENTFLOW_EXECUTION_SCOPE='repositories'","export AGENTFLOW_REPOSITORY_ID='repo'","export AGENTFLOW_REPOSITORY_NAME='repo'","export AGENTFLOW_REPOSITORY_DIR='repo'","export AGENTFLOW_WORK_BRANCH=''","export AGENTFLOW_BASE_BRANCH='main'","cd -- 'repo'","export AGENTFLOW_ARTIFACT_INPUT_PREFIX=''",body].join('\n');
test('prefix parser binds exact node/nonce/body with raw and canonical engine envelope; rejects aliases/extra markers',()=>{
 const n=nonce(),body="set -eu\nprintf 'body\\n'\n",script=buildObservationBarrierScript('checkout',body,n);
 assert.ok(script.startsWith('# LF_UEC_OBSERVATION_BARRIER_V1:checkout:'+n+'\n'));assert.ok(script.endsWith(body));
 const expected={nodeId:'checkout',nonce:n,ackPath:'/tmp/lf-uec-observer-'+n+'.ack',bodySha256:sha(body)};
 for(const [s,executionScope] of [[script,null],[engineRepo(script),'repositories'],[engineRun(script),'run']])assert.deepEqual(parseObservationBarrierScript(s),{...expected,executionScope});
 for(const s of ['echo hi\n'+script,script.replace('sleep 0.1','sleep 0.2'),script+'\n# LF_UEC_OBSERVATION_BARRIER_V1:checkout:'+n,engineRepo(script).replace("cd -- 'repo'","cd -- 'other'"),engineRun(script).replace("AGENTFLOW_ARTIFACT_INPUT_PREFIX=''","AGENTFLOW_ARTIFACT_INPUT_PREFIX='other'"),script.replace(n,n.toUpperCase())])assert.equal(parseObservationBarrierScript(s),null);
 for(const [node,invalid,bodyText] of [['../escape',n,body],['checkout','../x',body],['capture',n,''],['capture',n,'bad\0body']])assert.throws(()=>buildObservationBarrierScript(node,bodyText,invalid));
 assert.throws(()=>buildObservationBarrierScript('control-edit',body,n));
 const control=buildObservationBarrierScript('control-edit',body,n,{control:true});assert.equal(parseObservationBarrierScript(control),null);assert.equal(parseObservationBarrierScript(control,{control:true}).nodeId,'control-edit');
});
test('actual fast operation remains blocked until fresh regular ACK; original stdout/stderr/pwd/artifact/exit exact',async t=>{
 const d=makeTmp(t),n=nonce(),ack=makeAck(t,n);
 const body="set -eu\nprintf 'STDOUT\\n'\nprintf 'STDERR\\n' >&2\npwd -P > artifact\nexit 17";
 const child=spawn('sh',['-lc',buildObservationBarrierScript('capture',body,n)],{cwd:d,stdio:['ignore','pipe','pipe']});
 let stdout='',stderr='';child.stdout.on('data',b=>stdout+=b);child.stderr.on('data',b=>stderr+=b);
 const closed=new Promise((resolve,reject)=>{child.once('error',reject);child.once('close',resolve)});
 t.after(()=>{if(child.exitCode===null)child.kill('SIGKILL')});
 await new Promise(r=>setTimeout(r,250));assert.equal(child.exitCode,null);assert.equal(fs.existsSync(path.join(d,'artifact')),false);assert.equal(stdout,'');assert.equal(stderr,'');
 touch(ack);assert.equal(await closed,17);assert.equal(stdout,'STDOUT\n');assert.equal(stderr,'STDERR\n');assert.equal(fs.readFileSync(path.join(d,'artifact'),'utf8'),d+'\n');
});
test('existing real ACK does not mask original shell errexit, explicit failure or trap',t=>{
 const d=makeTmp(t),n=nonce();touch(makeAck(t,n));
 for(const body of ["set -e\nfalse\nprintf bad", "trap 'printf final' EXIT\nexit 9","printf 'ok\\n'"]) {
  const original=shell(body,d),guided=shell(buildObservationBarrierScript('oracle',body,n),d);
  assert.deepEqual([guided.status,guided.stdout,guided.stderr],[original.status,original.stdout,original.stderr]);
 }
});
test('missing/wrong/symlink ACK cannot run body; barrier timeout status bounded and does not fabricate operation output',t=>{
 const d=makeTmp(t),n=nonce(),ack=makeAck(t,n),wrong=makeAck(t,nonce());touch(wrong);
 // Fixture replaces only sleep with a successful no-op to execute the exact
 // production 300-iteration failure path quickly. Actual blocking tested above.
 const body="printf body > ran",script=buildObservationBarrierScript('checkout',body,n);
 const accelerated="sleep(){ :; }\n"+script;
 for(const kind of ['absent','symlink']){
  if(kind==='symlink')fs.symlinkSync(wrong,ack);
  const result=shell(accelerated,d);assert.equal(result.status,124);assert.equal(result.stdout,'');assert.equal(result.stderr,'');assert.equal(fs.existsSync(path.join(d,'ran')),false);
 }
});
const node=(id,body,n,scope='run',control=false)=>({id,type:'script',scriptLanguage:'shell',script:buildObservationBarrierScript(id,body,n,{control}),maxAttempts:1,maxReworks:0,executionScope:scope});
test('registry immutable exact nonce workflow node scope hash; mode and duplicate/foreign/control gate',t=>{
 const stage=makeTmp(t),dir=path.join(stage,'registry');fs.mkdirSync(dir,{mode:0o700});const n=nonce(),body='true';
 assert.throws(()=>registerObservationWorkflow(dir,{stageDirectory:stage,workflowId:'wf',nodes:[node('control-edit',body,n,'run',true)]}));
 const nodes=[node('checkout',body,n,'repositories'),{id:'subject',type:'agent'}];
 const result=registerObservationWorkflow(dir,{stageDirectory:stage,workflowId:'wf',nodes});
 assert.equal(result.length,1);
 const f=path.join(dir,n+'.json'),bytes=fs.readFileSync(f);
 const expected={schemaVersion:1,workflowId:'wf',nodeId:'checkout',nonce:n,ackPath:'/tmp/lf-uec-observer-'+n+'.ack',bodySha256:sha(body),executionScope:'repositories',control:false};
 assert.deepEqual(JSON.parse(bytes),expected);assert.equal(fs.statSync(f).mode&0o777,0o600);
 assert.throws(()=>registerObservationWorkflow(dir,{stageDirectory:stage,workflowId:'wf2',nodes}));assert.deepEqual(fs.readFileSync(f),bytes);
 const alias=path.join(stage,'alias');fs.symlinkSync(dir,alias);assert.throws(()=>registerObservationWorkflow(alias,{stageDirectory:stage,workflowId:'wf',nodes}));
 fs.chmodSync(dir,0o755);assert.throws(()=>registerObservationWorkflow(dir,{stageDirectory:stage,workflowId:'wf',nodes}));
 fs.chmodSync(dir,0o700);const c=nonce();
 assert.deepEqual(registerObservationWorkflow(dir,{stageDirectory:stage,workflowId:'wf-control',nodes:[node('control-edit',body,c,'run',true)],control:true})[0],{...expected,workflowId:'wf-control',nodeId:'control-edit',nonce:c,ackPath:'/tmp/lf-uec-observer-'+c+'.ack',executionScope:'run',control:true});
});
const RUN='run-123',RID='runner-A_B',TASK='rt-1-checkout-script';
const command=engineRepo(buildObservationBarrierScript('checkout','true','b'.repeat(32)));
const row={id:TASK,runId:RUN,nodeId:'checkout',runnerId:RID,provider:'terminal',status:'success',attempt:1,maxAttempts:1,workspace:'runs/'+RUN+'/workspace',command};
const container={id:'a'.repeat(64),runId:RUN,lifecycleFailed:false,hostBoundariesSafe:true,verifiedActiveTaskIds:[TASK],lifecycleSamples:[{sampleSha256:'c'.repeat(64),state:'active-verified',activeTaskIds:[TASK]}]};
const proof={schemaVersion:1,dockerObservationErrors:0,barrierObservationErrors:0,containers:[container]};
const taskObservation={schemaVersion:1,runnerId:RID,taskObservationErrors:0,barrierObservationErrors:0};
const receipt={runnerId:RID,runId:RUN,taskId:TASK,nodeId:'checkout',workflowId:'wf',containerId:container.id,executionScope:'repositories',control:false,nonce:'b'.repeat(32),bodySha256:sha('true'),commandSha256:sha(command),sampleSha256:'c'.repeat(64)};
const cleanup={id:'rt-cleanup-'+RUN,runId:RUN,runnerId:RID,provider:'terminal',action:'cleanup_run',workspace:'runs/'+RUN,status:'success',attempt:1,maxAttempts:3,exitCode:0};
const gate=(p=proof,rows=[row,cleanup],tasks=taskObservation,required=[RUN],expected={[RUN]:[['checkout','terminal']]},receipts=[receipt],workflows={[RUN]:'wf'})=>assertObservationGate(p,rows,{runnerId:RID,requiredRunIds:required,expectedExecutions:expected,expectedWorkflows:workflows,barrierReceipts:receipts,provider:'codex',taskObservation:tasks});
test('fail-fast gate cannot accept sticky/global error, missing/foreign/duplicate/ambiguous coverage or malformed inventory',()=>{
 assert.equal(gate(),true);
 for(const [p,rows,tasks,required] of [
  [{...proof,dockerObservationErrors:1},[row],taskObservation,[RUN]],
  [{...proof,barrierObservationErrors:1},[row],taskObservation,[RUN]],
  [{...proof,barrierObservationErrors:undefined},[row],taskObservation,[RUN]],
  [proof,[row],{...taskObservation,barrierObservationErrors:1},[RUN]],
  [proof,[row],{...taskObservation,barrierObservationErrors:undefined},[RUN]],
  [proof,[row],{...taskObservation,taskObservationErrors:1},[RUN]],
  [{...proof,containers:[{...container,lifecycleFailed:true}]},[row],taskObservation,[RUN]],
  [{...proof,containers:[{...container,verifiedActiveTaskIds:[]}]},[row],taskObservation,[RUN]],
  [{...proof,containers:[container,{...container,id:'b'.repeat(64)}]},[row],taskObservation,[RUN]],
  [proof,[],taskObservation,[RUN]],[proof,[{...row,runnerId:'runner-X'}],taskObservation,[RUN]],
  [proof,[{...row,status:'running'}],taskObservation,[RUN]],[proof,[row,row],taskObservation,[RUN]],
  [proof,{},taskObservation,[RUN]],[proof,[row],taskObservation,['run-999']]
 ])assert.throws(()=>gate(p,rows,tasks,required),/observation|coverage|inventory/i);
 assert.throws(()=>gate({...proof,dockerObservationErrors:1},[],taskObservation,[],{}));
 assert.throws(()=>gate(proof,[row],taskObservation,[RUN],{[RUN]:[['checkout','terminal'],['capture','terminal']]}));
 assert.throws(()=>gate(proof,[row],taskObservation,[RUN],{[RUN]:[['capture','terminal']]}));
 assert.throws(()=>gate(proof,[row],taskObservation,[RUN],{}));
 assert.throws(()=>gate(proof,[row],taskObservation,[RUN],{[RUN]:[['checkout','terminal'],['checkout','terminal']]}));
 assert.throws(()=>gate(proof,[row,{...row,id:'rt-2-foreign-script',runId:'run-999'}]));
 assert.throws(()=>gate({...proof,containers:[container,{...container,id:'b'.repeat(64),runId:'run-999',verifiedActiveTaskIds:[]}]},[row]));
 for(const receipts of [[],[receipt,receipt],[{...receipt,commandSha256:'d'.repeat(64)}],[{...receipt,sampleSha256:'d'.repeat(64)}],[{...receipt,workflowId:'foreign'}],[{...receipt,executionScope:'run'}],[{...receipt,control:true}],[{...receipt,containerId:'d'.repeat(64)}]])assert.throws(()=>gate(proof,[row],taskObservation,[RUN],{[RUN]:[['checkout','terminal']]},receipts));
 assert.throws(()=>gate({...proof,containers:[{...container,lifecycleSamples:[{...container.lifecycleSamples[0],state:'idle-verified'}]}]}));
});
test('exact cleanup may await only its legitimate first claim; terminal cleanup failure and rerun block',()=>{
 assert.equal(gate(proof,[row,cleanup]),true);
 assert.throws(()=>gate(proof,[row]),e=>e.code==='UEC_OBSERVATION_CLEANUP_PENDING');
 for(const pending of [{...cleanup,attempt:0,status:'queued',exitCode:undefined},{...cleanup,status:'leased',exitCode:undefined},{...cleanup,status:'running',exitCode:undefined}])
  assert.throws(()=>gate(proof,[row,pending]),e=>e.code==='UEC_OBSERVATION_CLEANUP_PENDING');
 for(const invalid of [{...cleanup,status:'failed',exitCode:1},{...cleanup,attempt:2},{...cleanup,exitCode:1},{...cleanup,nodeId:'checkout'},{...cleanup,maxAttempts:2},{...cleanup,status:'queued'},{...cleanup,attempt:0,status:'running'},{...cleanup,status:'leased',exitCode:0}])
  assert.throws(()=>gate(proof,[row,invalid]),e=>e.code!=='UEC_OBSERVATION_CLEANUP_PENDING');
 assert.throws(()=>gate(proof,[{...row,maxAttempts:2},cleanup]));
});
// Test-only deterministic clock. The failure motivating this test is actual
// R76 isolation remaining idle for 12.513s with no cleanup row, before the
// previous 10s driver deadline. Engine reconciliation is every 20s.
const clock=()=>{let ms=0;return {now:()=>ms,sleep:async n=>{ms+=n;}}};
test('full and official driver-only preflight are explicit, mutually exclusive, and fail closed on invalid flags',()=>{
 const mode=observation.selectTddObservationMode;
 assert.equal(mode(undefined,undefined),'disabled');assert.equal(mode('0','0'),'disabled');
 assert.equal(mode('1','0'),'full');assert.equal(mode('0','1'),'preflight');
 assert.equal(mode('1',undefined),'full');assert.equal(mode(undefined,'1'),'preflight');
 for(const flags of [['1','1'],['true','0'],['0','yes'],['2',undefined],[undefined,'2']])assert.throws(()=>mode(...flags));
});
test('driver gate waits past a 20s Engine sweep for the same first-attempt cleanup without weakening validation',async()=>{
 const c=clock();let calls=0;
 const passed=await observation.waitForObservationGate(()=>{calls++;return gate(proof,c.now()<21000?[row]:[row,cleanup]);},c);
 assert.equal(passed,true);assert.equal(c.now(),21000);assert.ok(calls>1);
});
test('only typed cleanup pending is polled; sticky, failed, retry or malformed results fail immediately',async()=>{
 for(const check of [()=>gate({...proof,dockerObservationErrors:1},[row]),()=>gate(proof,[row,{...cleanup,status:'failed',exitCode:1}]),()=>gate(proof,[row,{...cleanup,attempt:2}]),()=>null,()=>{throw new Error('private provider payload');}]){
  const c=clock();let calls=0;
  await assert.rejects(async()=>observation.waitForObservationGate(()=>{calls++;return check()},c));
  assert.equal(calls,1);assert.equal(c.now(),0);
 }
});
test('driver cleanup wait is finite and emits only allowlisted diagnostic category',async()=>{
 const c=clock();let calls=0;
 await assert.rejects(async()=>observation.waitForObservationGate(()=>{calls++;return gate(proof,[row])},c),e=>e.code==='UEC_OBSERVATION_CLEANUP_TIMEOUT'&&observation.observationFailureKind(e)==='cleanup-timeout');
 assert.equal(c.now(),45000);assert.ok(calls<=226);
 assert.equal(observation.observationFailureKind(new Error('secret/API error body')),'unexpected');
 let rejected;try{gate({...proof,dockerObservationErrors:1})}catch(e){rejected=e}
 assert.equal(observation.observationFailureKind(rejected),'gate-rejected');
});

test('exported actual snapshot and collect builders retain exact fixture and artifact behavior',t=>{
 const d=makeTmp(t),repo=path.join(d,'repo');fs.mkdirSync(repo);fs.mkdirSync(path.join(repo,'src'));fs.mkdirSync(path.join(repo,'test'));
 fs.writeFileSync(path.join(repo,'src/service.mjs'),'export const n=1;\n');fs.writeFileSync(path.join(repo,'test/smoke.test.mjs'),'// smoke\n');
 const git=(...args)=>execFileSync('git',['-C',repo,'-c','user.name=LF Fixture','-c','user.email=fixture@example.invalid',...args],{encoding:'utf8',stdio:['ignore','pipe','pipe']}).trim();
 git('init','-q','-b','main');git('add','.');git('commit','-qm','fixture');const c0=git('rev-parse','HEAD');
 fs.writeFileSync(path.join(repo,'src/service.mjs'),'export const n=2;\n');
 const snapshot=shell(buildTddSnapshotScript('repo','subject',c0),d);assert.equal(snapshot.status,0,snapshot.stderr);
 const data=JSON.parse(fs.readFileSync(path.join(d,'uec-snapshot.json')));assert.equal(data.head,c0);assert.deepEqual(data.scope,['src/service.mjs']);assert.equal(data.files['src/service.mjs'],'export const n=2;\n');
 const names=['baseline-oracle-log','baseline-regression-log','oracle-log','regression-log'],collect=buildTddCollectScript(names);
 assert.notEqual(shell(collect,d).status,0);for(const n of names)fs.writeFileSync(path.join(d,n+'.txt'),'fixture');
 assert.equal(shell(collect,d).status,0);assert.throws(()=>buildTddCollectScript(['x; exit 0']));
});
