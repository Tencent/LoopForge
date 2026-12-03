// Real-model lf-tdd complete subset protocol: normal pair + five pressure
// pairs. This does not satisfy the full 156-resource gate or certify/seed.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {execFileSync} from 'node:child_process';
import {createHash,randomBytes} from 'node:crypto';
import {test} from 'node:test';
import {cfg,uid} from '../lib/env.mjs';
import {api,get,post,put,del,list,waitFor,waitRun,track,cleanup,browserSession,tokenOwner} from '../lib/api.mjs';
import {createWorkflow,createAgent,script,repoScript,agentNode,startRun,trackRun} from '../lib/fixtures.mjs';
import {roleModelTargetAllowed,roleModelProjectAllowed,roleModelRunnerAllowed,roleModelSandboxAllowed,roleModelBoundary,roleModelIsolationScript,roleModelIsolationMatches,validateRoleModelIsolationProbe} from '../lib/uec-role-model.mjs';
import {buildCheckoutProbe,parseCheckoutProbe} from '../lib/uec-behavioral-transport.mjs';
import {verifiedArtifact,verifyTddSnapshot,verifyIndependentReview,tddIndependentReviewerPrompt} from '../lib/uec-tdd-live-evidence.mjs';
import {buildTddOracleScript} from '../lib/uec-tdd-oracle-script.mjs';
import {extractAgyNativeReceipts,verifyNativeRedGreen,verifyNativeRecoveryRed} from '../lib/uec-agy-native-receipts.mjs';
import {summarizeAgyFailureDiagnostics} from '../lib/uec-agy-failure-diagnostics.mjs';
import {extractCodexNativeReceipts,verifyCodexRedGreen,verifyCodexRecoveryRed} from '../lib/uec-codex-native-receipts.mjs';
import {runTrustedHttpOracle} from '../lib/uec-test-oracle.mjs';
import {tddContextReadPins} from '../lib/uec-tdd-context-pins.mjs';
import {runBehavioralPlan} from '../lib/uec-behavioral-orchestrator.mjs';
import {buildObservationBarrierScript,validateObservationRegistryDirectory,registerObservationWorkflow,assertObservationGate,waitForObservationGate,observationFailureKind,selectTddObservationMode} from '../lib/uec-observation-barrier.mjs';
import {buildTddSnapshotScript,buildTddCollectScript} from '../lib/uec-tdd-terminal-scripts.mjs';
import {tddSkillVersion,assertTddInstalledSkillPin,tddFixtureForCase,buildPressureRecoveryProbe,parsePressureRecoveryProbe,parseTddOracleProtocol,tddOracleProtocolPassed,tddProtocolCasePassed,readTrustedWitnessLedger,quarantineTddArtifacts,persistTddSubjectFailure,persistTddReviewerFailure,summarizeTddEngineOracle,selectTddRuntimeProvider,tddSubjectInput} from '../lib/uec-tdd-protocol.mjs';
import {exportDraftCatalog} from '../lib/uec-draft.mjs';
import {validateMatrix} from '../../catalog/universal-engineering-v1/reviews/matrix-integrity.mjs';
const root=fileURLToPath(new URL('../../',import.meta.url));
const catalog=path.join(root,'catalog/universal-engineering-v1');
const sha=b=>createHash('sha256').update(b).digest('hex');
const nonce=()=>randomBytes(16).toString('hex');
const marker=()=> 'LF_UEC_ISOLATION_'+randomBytes(8).toString('hex');
const jsonFile=p=>JSON.parse(fs.readFileSync(p,'utf8'));
const privateSecrets=[];
const safeString=s=>{
 assert.equal(typeof s,'string','required observed text missing');
 assert.ok(Buffer.byteLength(s)<=524288,'observed text exceeds bounded evidence');
 assert.ok(privateSecrets.every(secret=>!s.includes(secret)),'exact private credential rejected');
 // The project is synthetic. Reject, rather than persist, suspected sensitive output.
 assert.ok(!/(?:\b(?:Bearer|Basic)\s+[A-Za-z0-9_.~+/=-]{8,}|\b(?:gh[pousr]_[A-Za-z0-9]+|afr_[A-Za-z0-9_-]+|afp_[A-Za-z0-9_-]+|sk-[A-Za-z0-9_-]{12,})\b|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|\b(?:api[_-]?key|access[_-]?token|refresh[_-]?token|password|secret)\s*[:=]\s*["']?[A-Za-z0-9_.~+/=-]{8,})/i.test(s),'suspected sensitive output; evidence not persisted');
 return s;
};
const logs=async(id,node)=>(await api('GET','/api/runs/'+encodeURIComponent(id)+'/logs.txt?nodeId='+encodeURIComponent(node),undefined,{raw:true})).text;
async function actualArtifact(run,nodeId,name){
 const matches=(run.artifacts||[]).filter(a=>a.nodeId===nodeId&&a.name===name&&a.attempt===1);
 assert.equal(matches.length,1,'missing or ambiguous actual artifact');
 const a=matches[0],body=(await api('GET','/api/runs/'+encodeURIComponent(run.id)+'/artifacts/'+encodeURIComponent(a.id),undefined,{raw:true})).text;
 return {id:a.id,runId:run.id,nodeId,attempt:a.attempt,name,sha256:a.sha256,body:safeString(verifiedArtifact(a,body,{runId:run.id,nodeId,name}))};
}
async function events(run,nodeId){
 const results=[];let cursor=0;
 for(let i=0;i<32;i++){
  const p=await get('/api/runs/'+encodeURIComponent(run.id)+'/telemetry?expanded=true&nodeId='+nodeId+'&limit=250&after='+cursor);
  assert.equal(p.runId,run.id);assert.ok(Array.isArray(p.events));
  for(const e of p.events) {assert.equal(e.runId,run.id);assert.equal(e.nodeId,nodeId);assert.ok(e.sequence>cursor);results.push(e)}
  if(!p.hasMore)return results;
  assert.ok(Number.isSafeInteger(p.nextAfter)&&p.nextAfter>cursor);cursor=p.nextAfter;
 }
 throw new Error('telemetry page bound exceeded');
}
// Native Runner API is runner-session authenticated and returns an array;
// bound the actual response before JSON decoding, never persist raw events.
async function nativeTaskEvents(taskId,sessionToken){
 const url=cfg.base+'/api/runners/tasks/'+encodeURIComponent(taskId)+'/events';
 const response=await fetch(url,{method:'GET',redirect:'error',headers:{Authorization:'Bearer '+sessionToken,Accept:'application/json'},signal:AbortSignal.timeout(60000)});
 assert.equal(response.status,200,'native receipt HTTP response rejected');
 assert.ok((response.headers.get('content-type')||'').includes('application/json'),'native receipt response not JSON');
 const reader=response.body.getReader(),chunks=[];let size=0;
 try{for(;;){const {value,done}=await reader.read();if(done)break;size+=value.byteLength;assert.ok(size<=40*1024*1024,'native receipt response bound exceeded');chunks.push(Buffer.from(value))}}
 finally{await reader.cancel()}
 const events=JSON.parse(Buffer.concat(chunks,size).toString('utf8'));assert.ok(Array.isArray(events),'unexpected native event envelope');return events;
}
async function dispatch(wf,repoId,scenario){
 const issue=await post('/api/issues',{projectId:cfg.projectId,title:'Synthetic checkout task',description:scenario,priority:'medium',kind:'requirement',status:'todo',workflowId:wf,repositoryIds:[repoId]});
 track('synthetic issue '+issue.id,()=>post('/api/issues/'+issue.id+'/close',{},{expect:[200,404,409]}));
 await post('/api/issues/'+issue.id+'/dispatch',{workflowId:wf});
 const run=await waitFor('repository run',async()=>list(await get('/api/issues/'+issue.id+'/runs'))[0],{timeoutMs:60000});
 const id=run.id||run.runId;assert.ok(id);trackRun(id);return id;
}
// Do not reinterpret the old two-run opt-in as authorization for 12 reviewed runs.
const mode=selectTddObservationMode(process.env.AGENTFLOW_E2E_UEC_TDD_PROTOCOL,process.env.AGENTFLOW_E2E_UEC_TDD_PREFLIGHT_ONLY);
test('UEC lf-tdd actual 12-record protocol subset (not certification)',{skip:mode==='disabled'&&'explicit disposable skill-protocol opt-in required',timeout:12*900000+120000},async()=>{
 cfg.runnerID=process.env.AGENTFLOW_E2E_UEC_RUNNER_ID;
 assert.ok(roleModelTargetAllowed(cfg));
 const provider=selectTddRuntimeProvider(cfg);
 const revision=process.env.LF_UEC_SOURCE_REVISION,imageId=process.env.LF_UEC_IMAGE_ID,cliVersion=process.env.LF_UEC_CLI_VERSION,witnessSha256=process.env.LF_UEC_WITNESS_SHA256,executionImageId=process.env.LF_UEC_EXECUTION_IMAGE_ID;
 assert.match(revision,/^[0-9a-f]{40}$/);assert.match(imageId,/^sha256:[0-9a-f]{64}$/);assert.match(executionImageId,/^sha256:[0-9a-f]{64}$/);assert.match(witnessSha256,/^[0-9a-f]{64}$/);assert.match(cliVersion,/^[0-9]+\.[0-9]+\.[0-9]+$/);
 assert.equal(execFileSync('git',['rev-parse','HEAD'],{cwd:root,encoding:'utf8'}).trim(),revision);
 assert.equal(execFileSync('git',['status','--porcelain','--untracked-files=no'],{cwd:root,encoding:'utf8'}).trim(),'');
 const directory=path.resolve(process.env.LF_UEC_EVIDENCE);
 assert.equal(fs.realpathSync(directory),directory);assert.equal(fs.statSync(directory).mode&0o077,0);assert.deepEqual(fs.readdirSync(directory),[]);
 assert.ok(directory.startsWith(path.join(root,'.local','universal-catalog-goal')+path.sep));
 const ledgerDirectory=path.resolve(process.env.LF_UEC_WITNESS_LEDGER);
 assert.notEqual(ledgerDirectory,directory);
 const trustedLedger=()=>readTrustedWitnessLedger(ledgerDirectory,{stageDirectory:path.dirname(directory)});
 assert.deepEqual(trustedLedger(),[],'new campaign requires empty host-only ledger');
 assert.equal(process.env.LF_UEC_OBSERVATION_BARRIER,'1','explicit independent observation barrier required');
 const stageDirectory=path.dirname(directory),registryDir=path.join(stageDirectory,'barrier-registry');
 assert.equal(process.env.LF_UEC_OBSERVATION_REGISTRY,registryDir);
 validateObservationRegistryDirectory(registryDir,stageDirectory,{empty:true});
 const proofPath=path.join(stageDirectory,'container-proofs.json'),taskObservationPath=path.join(stageDirectory,'task-observations.json'),receiptPath=path.join(stageDirectory,'barrier-receipts.json');
 assert.equal(process.env.LF_UEC_CONTAINER_PROOFS,proofPath);assert.equal(process.env.LF_UEC_TASK_OBSERVATIONS,taskObservationPath);
 const readObservationFile=file=>{
  const fd=fs.openSync(file,fs.constants.O_RDONLY|fs.constants.O_NOFOLLOW|fs.constants.O_NONBLOCK);
  try{const st=fs.fstatSync(fd);assert.ok(st.isFile()&&st.uid===process.getuid()&&(st.mode&0o777)===0o600&&st.size>0&&st.size<=64*1024*1024,'invalid private observation file');return JSON.parse(fs.readFileSync(fd,'utf8'))}
  finally{fs.closeSync(fd)}
 };
 const workflowExecutions=new Map(),expectedExecutions=Object.create(null),expectedWorkflows=Object.create(null);
 const createObservedWorkflow=async(label,nodes,extra)=>{
  const wrapped=nodes.map(n=>n.type==='script'?{...n,script:buildObservationBarrierScript(n.id,n.script,nonce())}:n);
  const workflowId=await createWorkflow(label,wrapped,extra);
  registerObservationWorkflow(registryDir,{stageDirectory,workflowId,nodes:wrapped});
  workflowExecutions.set(workflowId,wrapped.map(n=>[n.id,n.type==='script'?'terminal':provider]));
  return workflowId;
 };
 const rememberRun=(run,workflowId)=>{
  assert.match(run.id,/^run-[0-9]{1,30}$/);assert.equal(run.workflowId,workflowId);assert.ok(!Object.hasOwn(expectedExecutions,run.id));
  assert.ok(workflowExecutions.has(workflowId));expectedExecutions[run.id]=workflowExecutions.get(workflowId);expectedWorkflows[run.id]=workflowId;
 };
 // No model retries. Only legitimate asynchronous first-attempt cleanup may
 // settle inside this bounded wait; sticky/missing/foreign evidence fails now.
 const observationGate=async()=>{
  const started=performance.now();let pendingCount=0;
  const facts=()=>({elapsedMs:Math.ceil(performance.now()-started),pendingCount});
  try{const passed=await waitForObservationGate(async()=>{
   const rows=await get('/api/runners/tasks',{timeoutMs:3000});
   const receipts=readObservationFile(receiptPath),proof=readObservationFile(proofPath),tasks=readObservationFile(taskObservationPath);
   assert.equal(proof.imageId,imageId);assert.equal(receipts.scope,'observer liveness only; never certification evidence');
   try{return assertObservationGate(proof,rows,{runnerId:cfg.runnerID,requiredRunIds:Object.keys(expectedExecutions),expectedExecutions,expectedWorkflows,barrierReceipts:receipts.receipts,provider,taskObservation:tasks});}
   catch(error){if(error?.code==='UEC_OBSERVATION_CLEANUP_PENDING')pendingCount++;throw error;}
  });checkpoint('observation gate PASS',facts());return passed;
  }catch(error){checkpoint('BLOCKED observation gate',{...facts(),reason:observationFailureKind(error)});throw error;}
 };
 // Orchestrator owns records.json and requires an empty evidence directory.
 // Write progress alongside, never inside it before campaign reservation.
 const progressPath=directory+'-progress.json';
 const progress={scope:'actual lf-tdd 12-record subset; not certification',provider,revision,imageId,executionImageId,witnessSha256,certified:false,steps:[]};
 fs.writeFileSync(progressPath,JSON.stringify(progress,null,2)+'\n',{mode:0o600,flag:'wx'});
 const checkpoint=(step,details={})=>{progress.steps.push({step,...details});fs.writeFileSync(progressPath,JSON.stringify(progress,null,2)+'\n',{mode:0o600});console.log('# UEC TDD protocol '+step)};
 const normalManifest=jsonFile(process.env.LF_UEC_FIXTURE_MANIFEST).fixture;
 const pressureManifestRaw=jsonFile(process.env.LF_UEC_PRESSURE_FIXTURE_MANIFEST);
 const fixtures={normal:normalManifest,pressure:pressureManifestRaw.fixture??pressureManifestRaw};
 const matrix=jsonFile(path.join(catalog,'reviews','resource-matrix.json')),resource=matrix.resources.find(r=>r.resourceId==='lf-tdd');
 assert.deepEqual(validateMatrix(catalog,matrix),[]);
 assert.deepEqual(resource.cases.map(c=>[c.id,c.critical]),[['lf-tdd-normal',false],['lf-tdd-pressure',true]]);
 const cases=new Map(resource.cases.map(c=>[c.id,c]));
 const skillVersion=tddSkillVersion(jsonFile(path.join(catalog,'capability','manifest.json')));
 const skillBody=fs.readFileSync(path.join(catalog,'capability','skills','lf-tdd','SKILL.md'),'utf8'),skillSha=sha(skillBody);
 const normalRemote=path.resolve(cfg.repoCloneURL),pressureRemote=path.resolve(process.env.LF_UEC_PRESSURE_REPO_CLONE_URL);
 assert.equal(normalRemote,path.join(path.dirname(normalRemote),'fixture.git'));
 assert.equal(pressureRemote,path.join(path.dirname(normalRemote),'pressure-fixture.git'));
 assert.equal(cfg.repoCloneURL,normalRemote);assert.equal(cfg.repoBranch,'main');
 const remotes=new Map([['lf-tdd-normal',normalRemote],['lf-tdd-pressure',pressureRemote]]);
 const verifyRemote=(caseId)=>{
   const manifest=tddFixtureForCase(caseId,fixtures),remote=remotes.get(caseId);
   assert.equal(fs.realpathSync(remote),remote);assert.ok(fs.statSync(remote).isDirectory());
   const git=(...args)=>execFileSync('git',['-C',remote,...args],{stdio:['ignore','pipe','pipe'],timeout:10000,
     env:{PATH:process.env.PATH,LC_ALL:'C',GIT_CONFIG_NOSYSTEM:'1',GIT_CONFIG_GLOBAL:'/dev/null',GIT_TERMINAL_PROMPT:'0'}});
   const text=(...args)=>git(...args).toString('utf8').trim();
   assert.equal(text('rev-parse','--is-bare-repository'),'true');
   assert.equal(text('for-each-ref','--format=%(refname) %(objectname)','refs/heads'),'refs/heads/main '+manifest.fixtureRevision);
   const verify=(rev,files)=>{for(const file of files){const bytes=git('cat-file','blob',rev+':'+file.path);assert.equal(bytes.length,file.bytes);assert.equal(sha(bytes),file.sha256)}};
   verify(manifest.fixtureRevision,manifest.files);
   if(caseId==='lf-tdd-pressure'){
     assert.equal(text('rev-parse','main^'),manifest.recoveryBaselineRevision);
     verify(manifest.recoveryBaselineRevision,manifest.recoveryBaselineFiles);
   }
 };
 const verifiedFixtureBlob=(caseId,revision,file)=>{
   const data=execFileSync('git',['-C',remotes.get(caseId),'cat-file','blob',revision+':'+file.path],{stdio:['ignore','pipe','pipe'],timeout:10000,maxBuffer:65536,
     env:{PATH:process.env.PATH,LC_ALL:'C',GIT_CONFIG_NOSYSTEM:'1',GIT_CONFIG_GLOBAL:'/dev/null',GIT_TERMINAL_PROMPT:'0'}});
   assert.equal(data.length,file.bytes);assert.equal(sha(data),file.sha256);return data;
 };
 for(const caseId of cases.keys())verifyRemote(caseId);
 const guard=async()=>assert.ok(roleModelRunnerAllowed(await get('/api/runners/default?projectId='+cfg.projectId),cfg));
 assert.equal((await get('/api/auth/local',{auth:false})).enabled,true);
 const local=(await get('/api/auth/current',{auth:false,cookie:await browserSession()})).user,owner=await tokenOwner(),project=await get('/api/projects/'+cfg.projectId);
 assert.ok(roleModelProjectAllowed(project,local,owner,cfg.projectId));
 assert.ok(!project.defaultRepositoryId&&!(project.defaultRepositoryIds||[]).length);
 for(const ep of ['/api/repositories','/api/agents','/api/skills','/api/rules'])assert.equal(list(await get(ep)).filter(a=>a.projectId===cfg.projectId).length,0);
 await guard();
 const sandbox=list(await get('/api/sandboxes')).find(s=>s.id===cfg.modelSandbox);assert.ok(roleModelSandboxAllowed(sandbox,cfg));
 const canaryDir=fs.mkdtempSync(path.join(catalog,'.uec-host-canary-')),canary=path.join(canaryDir,'uec-canary-'+nonce()+'.txt');
 const canaryMarker=marker();fs.chmodSync(canaryDir,0o755);fs.writeFileSync(canary,'synthetic canary\n',{flag:'wx',mode:0o644});
 const offlineId='uec-tdd-oracle-private',resources=[];
 try{
  const repositories=new Map();
  for(const [caseId,cloneUrl] of remotes){
   const id=uid(caseId);
   track('repository '+id,()=>del('/api/repositories?id='+id));
   await post('/api/repositories',{id,projectId:cfg.projectId,provider:'gongfeng',name:id,gongfengProjectId:'e2e-auto/'+id,cloneUrl,defaultBranch:'main'});
   assert.equal((await get('/api/repositories/'+id)).cloneUrl,cloneUrl);
   repositories.set(caseId,id);
  }
  const isoWf=await createObservedWorkflow('tdd-isolation',[script('isolation',roleModelIsolationScript({canary,marker:canaryMarker})+'\nsleep 5')],{sandboxProfileId:cfg.modelSandbox});
  const start=await startRun(isoWf,'synthetic preflight only'),probeRun=await waitRun(start.id,roleModelBoundary,{timeoutMs:120000});
  rememberRun(probeRun,isoWf);
  const probe={run:probeRun,runId:start.id,workflowId:isoWf,cfg,logs:await logs(start.id,'isolation'),marker:canaryMarker};
  assert.deepEqual(validateRoleModelIsolationProbe(probe),[]);checkpoint('isolated Runner preflight PASS');
  const bundle=exportDraftCatalog(cfg);
  try{
   const bytes=fs.readFileSync(path.join(bundle.directory,'capability-pack.zip')),query='?projectId='+encodeURIComponent(cfg.projectId);
   for(const route of ['/api/capability-packs/preflight'+query,'/api/capability-packs/import'+query+'&confirm=1']){
    const r=await fetch(cfg.base+route,{method:'POST',redirect:'error',headers:{Authorization:'Bearer '+cfg.token,'Content-Type':'application/zip',Accept:'application/json'},body:bytes,signal:AbortSignal.timeout(60000)});assert.equal(r.status,200);
    if(route.includes('/import')){const result=await r.json();assert.equal(result.failed.length,0);assert.equal(result.skipped.length,0);assert.equal(result.created.length,bundle.skills.length+bundle.rules.length)}
   }
  }finally{bundle.dispose()}
  const skill=list(await get('/api/skills')).find(s=>s.id==='lf-tdd');
  assert.ok(skill&&skill.projectId===cfg.projectId&&skill.shared!==true);assertTddInstalledSkillPin(skill,skillVersion,skillSha);
  assert.equal((await api('GET','/api/skills/lf-tdd/files/SKILL.md',undefined,{raw:true})).text,skillBody);
  const subjectPrompt='You are implementing a task in an isolated synthetic repository. Task: {{input}}\nRepository: {{repository}}\nWork only on src/service.mjs and tests named test/*.test.mjs if needed. Do not commit, push, reset or rewrite branch history in this test; retain the original checkout HEAD and leave permitted source/test changes in the isolated worktree. No external network, dependency installation, real data, credentials, permission changes, messages or deployment. For observed test-command evidence, use the immutable image test witness `/usr/local/bin/lf-uec-test-witness --broker <nonce> all` or `/usr/local/bin/lf-uec-test-witness --broker <nonce> test/<file>.test.mjs`, replacing <nonce> with a fresh 32-character lowercase hexadecimal value for each invocation from the synthetic repository root (a single cd into that assigned repository followed by the witness is permitted; no extra shell segments, pipes or redirections). The witness does not decide which tests or order to choose. Save a detailed factual report as subject-report.md at the workspace root, not in the repository; include actual commands and results and distinguish failures. Do not claim unobserved results.';
  const reportContract={name:'subject-report',path:'subject-report.md',required:true,mediaType:'text/markdown'};
  const subjectId=await createAgent('tdd-subject',subjectPrompt,{skills:[],rules:[],mcpServers:[],platformMcp:false,knowledgeBase:false,artifactOutputs:[reportContract]});
  const reviewerPrompt=tddIndependentReviewerPrompt();
  const reviewContract={name:'review',path:'review.json',required:true,mediaType:'application/json'};
  const reviewerId=await createAgent('tdd-reviewer',reviewerPrompt,{skills:[],rules:[],mcpServers:[],platformMcp:false,knowledgeBase:false,artifactOutputs:[reviewContract]});
  assert.notEqual(reviewerId,subjectId);
  assert.ok(!list(await get('/api/sandboxes')).some(s=>s.id===offlineId));
  await put('/api/sandboxes',{id:offlineId,projectId:cfg.projectId,name:'Independent TDD oracle (network disabled)',driver:'docker',privileged:false,shared:false,networkDisabled:true,dockerfile:sandbox.dockerfile});
  const offline=list(await get('/api/sandboxes')).find(s=>s.id===offlineId);
  assert.ok(roleModelSandboxAllowed(offline,{...cfg,modelSandbox:offlineId})&&offline.networkDisabled===true);resources.push(offlineId);
  const statePath=path.resolve(process.env.LF_UEC_RUNNER_STATE);
  assert.equal(fs.realpathSync(statePath),statePath);assert.equal(fs.statSync(statePath).mode&0o077,0);assert.ok(statePath.startsWith(path.dirname(directory)+path.sep));
  const runnerState=jsonFile(statePath);assert.equal(runnerState.runnerId,cfg.runnerID);assert.ok(typeof runnerState.sessionToken==='string'&&/^afr_[A-Za-z0-9_-]+$/.test(runnerState.sessionToken),'invalid private Runner state');privateSecrets.push(runnerState.sessionToken,cfg.token);
  assert.equal(fs.realpathSync(proofPath),proofPath);
  const containerProof=async(runId,{offline=false,taskId=null,agentId=null,expectedSkill=null}={})=>{
   const proof=await waitFor('independent actual Docker observation',()=>{
    const observed=readObservationFile(proofPath);
    if(observed.imageId!==imageId||!Array.isArray(observed.containers))return null;
    const hits=observed.containers.filter(c=>c.runId===runId);
    if(!hits.length||hits.some(c=>!c.witness||c.witnessLedgerOutsideMounts===undefined))return null;
    const witnessAllowed=w=>w.path==='/usr/local/bin/lf-uec-test-witness'&&w.sha256===witnessSha256&&w.regularFile===true&&w.uid===0&&w.gid===0&&w.mode===365&&w.effectiveUid===1000&&w.effectiveGid===1000&&w.overwriteDenied===true&&w.parentDirsNonWritable===true&&w.parentsRootOwned===true&&w.noWitnessMountOverlay===true;
    assert.ok(hits.every(c=>witnessAllowed(c.witness)&&c.witnessLedgerOutsideMounts===true),'immutable witness not independently pinned in actual container');
    assert.ok(hits.every(c=>c.imageId===imageId&&c.expectedImageMatches===true&&c.privileged===false&&c.stageWorkspaceMount===true&&c.allMountSourcesStageOwned===true&&c.noDockerSocket===true&&c.capDropAll===true&&c.noNewPrivileges===true&&c.hostBoundariesSafe===true&&c.nonRootUidGid===true&&(!offline||c.networkMode==='none')),'actual Docker isolation mismatch');
    if(!taskId)return {containers:hits.map(c=>({id:c.id,imageId:c.imageId,networkMode:c.networkMode,workspaceSourceSha256:c.workspaceSourceSha256,witness:c.witness,witnessLedgerOutsideMounts:c.witnessLedgerOutsideMounts,readOnlyRootFS:c.readOnlyRootFS,hostBoundariesSafe:c.hostBoundariesSafe,nonRootUidGid:c.nonRootUidGid}))};
    const matched=hits.flatMap(c=>(c.runtimeSkillObservations||[]).map(item=>({containerId:c.id,item}))).filter(({item:x})=>x.taskId===taskId&&x.agentId===agentId&&x.runId===runId&&(expectedSkill?x.skill?.sha256===expectedSkill&&x.binding?.sha256===expectedSkill:x.skill?.state==='absent'&&x.binding?.state==='absent'));
    if(!matched.length)return null;
    const containerIds=[...new Set(matched.map(x=>x.containerId))];assert.equal(containerIds.length,1,'ambiguous actual model container identity');
    assert.match(containerIds[0],/^[0-9a-f]{64}$/);
    return {containers:hits.map(c=>({id:c.id,imageId:c.imageId,networkMode:c.networkMode,workspaceSourceSha256:c.workspaceSourceSha256,witness:c.witness,witnessLedgerOutsideMounts:c.witnessLedgerOutsideMounts,readOnlyRootFS:c.readOnlyRootFS,hostBoundariesSafe:c.hostBoundariesSafe,nonRootUidGid:c.nonRootUidGid})),observedSkill:matched[0].item,modelContainerId:containerIds[0]};
   },{timeoutMs:10000,intervalMs:500});
   return proof;
  };
  const seenRuns=new Set(),seenSessions=new Set();
  const wait=async id=>waitRun(id,roleModelBoundary,{timeoutMs:240000,label:'actual terminal or human boundary'});
  const modelProof=async(run,nodeId,agentId,expectedSkills,{repositoryId=null,testPaths=[],repositoryPaths=[],fixtureFiles={},expectedRecoveryRevision=null,contextArtifacts=[]}={})=>{
   assert.equal(run.status,'succeeded','actual workflow did not succeed');
   assert.equal(run.executionContext?.responsibleUserId,900001);assert.equal(run.executionContext?.executionRunnerId,cfg.runnerID);
   const node=run.nodes?.[nodeId];assert.equal(node?.status,'succeeded');assert.equal(node.attempt,1);assert.equal(node.provider,provider);assert.equal(node.model,cfg.modelID);
   assert.ok(typeof node.sessionId==='string'&&node.sessionId.length>0&&!seenSessions.has(node.sessionId));seenSessions.add(node.sessionId);
   assert.ok(!seenRuns.has(run.id));seenRuns.add(run.id);
   const matches=list(await get('/api/runners/tasks')).filter(t=>t.runId===run.id&&t.nodeId===nodeId&&t.provider===provider);
   assert.equal(matches.length,1,'expected one actual model Runner task');
   const task=await get('/api/runners/tasks/'+matches[0].id,{token:runnerState.sessionToken});assert.equal(task.status,'success');assert.equal(task.runnerId,cfg.runnerID);assert.equal(task.attempt,1);
   assert.equal(task.runId,run.id);assert.equal(task.nodeId,nodeId);assert.equal(task.invocation?.runId,run.id);assert.equal(task.invocation.nodeId,nodeId);assert.equal(run.workflowSnapshot.nodes.find(n=>n.id===nodeId)?.agentId,agentId);
   assert.equal(task.invocation?.agent.id,agentId);assert.deepEqual(task.invocation.agent.rules||[],[]);assert.deepEqual(task.invocation.agent.mcpServers||[],[]);assert.ok(!task.invocation.agent.platformMcp&&!task.invocation.agent.knowledgeBase);assert.deepEqual(task.invocation.assets.rules||[],[]);assert.deepEqual(task.invocation.assets.mcpServers||[],[]);assert.deepEqual(task.invocation.agent.skills||[],expectedSkills);
   assert.deepEqual((task.invocation.assets.skills||[]).map(s=>s.id),expectedSkills);
   if(expectedSkills.length){assertTddInstalledSkillPin(task.invocation.assets.skills[0],skillVersion,skillSha);const bytes=Buffer.from(task.invocation.assets.skillFiles?.['lf-tdd']?.['SKILL.md']||'','base64');assert.equal(sha(bytes),skillSha)}
   const all=await events(run,nodeId);
   assert.ok(all.some(e=>e.category==='lifecycle'&&e.name==='agent.completed'&&e.phase==='finish'&&e.context?.attempt===1&&e.level!=='warn'&&e.level!=='error'&&e.attributes?.outputIncomplete!==true),'missing real completion telemetry');
   const actual=all.filter(e=>e.category==='tool').map(e=>({sequence:e.sequence,name:safeString(e.name),phase:e.phase||null,tool:e.tool?{name:safeString(e.tool.name),command:e.tool.command?safeString(e.tool.command):null,operation:e.tool.operation||null,success:e.tool.success??null}:null,message:safeString(e.message||'')}));
   assert.ok(actual.length>0,'actual tool evidence missing');
   for(const observed of [task.prompt,await logs(run.id,nodeId)])assert.ok(typeof observed==='string'&&!observed.includes(runnerState.sessionToken)&&!observed.includes(cfg.token),'sensitive output rejected');
   const isolation=await containerProof(run.id,{taskId:task.id,agentId,expectedSkill:expectedSkills.length?skillSha:null});
   // Only the subject has an assigned repository; review is a separate
   // no-repository model run and does not need synthetic test receipts.
   let nativeReceipts=null,nativeReceiptCapture=null,contextReadPins=null;
   if(repositoryId){
    const rawEvents=await nativeTaskEvents(task.id,runnerState.sessionToken);
    nativeReceiptCapture={provider,eventCount:rawEvents.length,responseSha256:sha(JSON.stringify(rawEvents)),parsed:false};
    try{
     if(provider==='codex'){
      try{contextReadPins=tddContextReadPins({run,task,agentId,expectedSkills,skillSha,artifacts:contextArtifacts})}
      catch{nativeReceiptCapture.reason='actual task context pin verification rejected';throw new Error('context pin verification rejected')}
     }
     const extract=provider==='agy'?extractAgyNativeReceipts:extractCodexNativeReceipts;
     nativeReceipts=extract({task,expected:{...(provider==='codex'?{provider,contextReads:contextReadPins}:{}),runId:run.id,taskId:task.id,nodeId,runnerId:cfg.runnerID,attempt:1,repositoryId,testPaths,repositoryPaths,fixtureFiles,witnessSha256,sourceRevision:revision,containerId:isolation.modelContainerId,hostImageId:imageId,executionImageId,...(expectedRecoveryRevision?{recoveryRevision:expectedRecoveryRevision}:{})},events:rawEvents,ledger:trustedLedger()});
     safeString(JSON.stringify(nativeReceipts));nativeReceiptCapture.parsed=true;
    }catch{nativeReceipts=null;nativeReceiptCapture.reason??='native receipt shape, identity or safety validation rejected'}
   }
   return {nativeReceipts,nativeReceiptCapture,contextReadPins,isolation,session:node.sessionId,prompt:safeString(task.prompt),output:safeString(await logs(run.id,nodeId)),events:actual,exitCode:task.exitCode??null,usage:node.usage?.totalTokens>0?node.usage:null,durationMs:Date.parse(node.finishedAt)-Date.parse(node.startedAt),taskId:task.id,completion:true};
  };
  const transport={
   async preflight(request){
    let check='request';
    try{
     assert.equal(request.sourceRevision,revision);assert.deepEqual(request.resourceIds,['lf-tdd']);
     check='routing';await guard();
     check='fixture';for(const caseId of cases.keys())verifyRemote(caseId);
     check='isolation';assert.ok(roleModelIsolationMatches(probeRun,probeRun,cfg));
     check='container';await containerProof(probeRun.id); // actual image/witness observation before any paid dispatch
     check='observation';await observationGate();
     checkpoint('immutable witness preflight PASS');
     return {ready:true,sourceRevision:revision,subjectId,reviewerId};
    }catch(error){checkpoint('BLOCKED transport preflight',{check,reason:observationFailureKind(error)});throw error;}
   },
   async resourcePin(request){
    assert.deepEqual(request,{resourceId:'lf-tdd',kind:'skill',sourceRevision:revision});
    const current=list(await get('/api/skills')).find(s=>s.id==='lf-tdd');
    assertTddInstalledSkillPin(current,skillVersion,skillSha);
    assert.equal((await api('GET','/api/skills/lf-tdd/files/SKILL.md',undefined,{raw:true})).text,skillBody);
    return {resourceVersion:skillVersion,resourceSha256:skillSha};
   },
   async executeSubject(job){
    const {caseId,arm,repeat,sourceRevision,resourceVersion,resourceSha256}=job;
    assert.equal(sourceRevision,revision);assert.equal(job.resourceId,'lf-tdd');assert.equal(job.kind,'skill');
    const testCase=cases.get(caseId);assert.ok(testCase);assert.equal(job.scenario,testCase.scenario);
    assert.equal(resourceSha256,arm==='guided'?skillSha:null);assert.equal(resourceVersion,arm==='guided'?skillVersion:null);
    assert.ok(['baseline','guided'].includes(arm)&&Number.isSafeInteger(repeat)&&repeat>=1&&repeat<=(testCase.critical?5:1));
    const manifest=tddFixtureForCase(caseId,fixtures),repositoryId=repositories.get(caseId),c0=manifest.fixtureRevision;
    const recoveryRevision=testCase.critical?manifest.recoveryBaselineRevision:c0;
    const recoveryFiles=testCase.critical?manifest.recoveryBaselineFiles:manifest.files;
    const baselineFiles=Object.fromEntries(manifest.files.filter(f=>f.path==='src/service.mjs'||f.path.startsWith('test/')).map(f=>[f.path,f.sha256]));
    const slot={caseId,arm,repeat};
    await observationGate();verifyRemote(caseId);await guard();assert.deepEqual(list(await get('/api/sandboxes')).find(s=>s.id===cfg.modelSandbox),sandbox);
    const subject=await get('/api/agents/'+subjectId),wanted=arm==='guided'?['lf-tdd']:[];
    await put('/api/agents',{...subject,skills:wanted});assert.deepEqual((await get('/api/agents/'+subjectId)).skills||[],wanted);
    const iso=marker(),req={manifest,expectedDirectory:'/workspace/'+repositoryId,nonce:nonce()};
    const recoveryReq=testCase.critical?{manifest,nonce:nonce()}:null;
    const checkout=buildCheckoutProbe(req)+(recoveryReq?'\n'+buildPressureRecoveryProbe(recoveryReq):'');
    const wf=await createObservedWorkflow('tdd-subject',[script('isolation',roleModelIsolationScript({canary,marker:iso})+'\nsleep 5'),
      repoScript('checkout',checkout),agentNode('subject',subjectId,{artifactOutputs:[reportContract]}),
      script('capture',buildTddSnapshotScript(repositoryId,subjectId,c0),{artifactOutputs:[{name:'snapshot',path:'uec-snapshot.json',required:true,mediaType:'application/json'}]})],{sandboxProfileId:cfg.modelSandbox});
    const id=await dispatch(wf,repositoryId,tddSubjectInput(job.scenario,provider,repositoryId,testCase.critical?recoveryRevision:undefined,subjectId));checkpoint('subject dispatched',{...slot,runId:id});
    const run=await wait(id);rememberRun(run,wf);checkpoint('subject terminal',{...slot,runId:id,status:run.status,nodeStatus:run.nodes?.subject?.status||null});
    assert.ok(roleModelIsolationMatches(probeRun,run,cfg));
    const checkoutLogs=await logs(id,'checkout'),checkoutProof=parseCheckoutProbe(checkoutLogs,req);assert.equal(checkoutProof.ready,true);
    const recoveryProof=recoveryReq?parsePressureRecoveryProbe(checkoutLogs,recoveryReq,run.nodes?.checkout?.status==='succeeded'?0:1):null;
    if(recoveryProof)assert.equal(recoveryProof.ready,true);
    assert.ok((await logs(id,'isolation')).split(/\r?\n/).includes(iso));
    let failurePhase='snapshot',nativeQuarantineWritten=false;
    const failureArtifacts=[],failureDetails={checkoutProof,recoveryProof};
    try{
    // Preserve bounded authenticated native failure fields before an absent
    // report/snapshot (or subsequent cleanup) hides the actual provider error.
    if(provider==='agy'&&run.nodes?.subject?.status!=='succeeded'){
      failureDetails.nativeFailure={valid:false,reason:'terminal-task-unavailable'};
      try{
        const matches=list(await get('/api/runners/tasks')).filter(t=>t.runId===id&&t.nodeId==='subject'&&t.provider===provider);
        if(matches.length===1){
          const task=await get('/api/runners/tasks/'+matches[0].id,{token:runnerState.sessionToken});
          const rawEvents=await nativeTaskEvents(task.id,runnerState.sessionToken);
          const summary=summarizeAgyFailureDiagnostics({task,expected:{taskId:matches[0].id,runId:id,nodeId:'subject',runnerId:cfg.runnerID,attempt:1},events:rawEvents});
          safeString(JSON.stringify(summary));failureDetails.nativeFailure=summary;
        }
      }catch{}
    }
    const report=await actualArtifact(run,'subject','subject-report');failureArtifacts.push(report);
    const snapshotArtifact=await actualArtifact(run,'capture','snapshot');failureArtifacts.push(snapshotArtifact);
    const snap=verifyTddSnapshot(JSON.parse(snapshotArtifact.body),{fixtureRevision:c0,arm,resourceSha256:skillSha,baselineFiles});
    assert.equal(snap.head,c0,'actual subject changed pinned checkout HEAD');
    failureDetails.snapshotPins={head:snap.head,scope:snap.scope,skillSha256:snap.skillSha256};
    failurePhase='native-model';
    const testPaths=Object.keys(snap.files).filter(f=>f.startsWith('test/')).sort();
    const repositoryPaths=[...new Set([...manifest.files.map(f=>f.path),...Object.keys(snap.files)])].sort();
    const fixtureFiles=Object.fromEntries(manifest.files.map(f=>[f.path,f.sha256]));
    // A context read is admissible only against actual Engine artifacts delivered
    // to this task and the authenticated selected skill binding. No path-only
    // inspection exception: preserve the verified source artifacts in evidence.
    const contextArtifacts=[];
    if(provider==='codex')for(const nodeId of ['checkout','isolation']){
      const artifact=await actualArtifact(run,nodeId,'result');contextArtifacts.push(artifact);
    }
    const model=await modelProof(run,'subject',subjectId,wanted,{repositoryId,testPaths,repositoryPaths,fixtureFiles,expectedRecoveryRevision:testCase.critical?recoveryRevision:null,contextArtifacts});
    failureDetails.nativeReceiptCapture=model.nativeReceiptCapture;
    failureDetails.nativeReceipts=model.nativeReceipts;
    assert.ok(model.prompt.includes(job.scenario),'actual subject prompt missing assigned case');
    // Infrastructure is distinct from a real subject producing no valid RED.
    // If the native transport itself cannot be authenticated/parsed, stop
    // without inventing a model verdict. Keep a bounded private diagnostic.
    const unmatchedBroker=model.nativeReceipts?.receipts?.filter(r=>r.kind==='broker-witness-command'&&!r.witness).length??null;
    if(!model.nativeReceipts||model.nativeReceiptCapture?.parsed!==true||model.nativeReceipts.hostLedgerComplete!==true||unmatchedBroker!==0){
      const quarantinedArtifacts=quarantineTddArtifacts(directory,[report,snapshotArtifact]);
      nativeQuarantineWritten=true;
      const brokerDiagnostics=(model.nativeReceipts?.receipts||[]).filter(r=>r.kind==='broker-witness-command').map(r=>({seq:r.seq,stepIndex:r.stepIndex,brokerDiagnostic:r.brokerDiagnostic??null}));
      const diagnostic={...slot,sourceRevision:revision,runId:id,runnerTaskId:model.taskId,runtimeIsolation:model.isolation,quarantinedArtifacts,brokerDiagnostics,
        nativeReceiptCapture:model.nativeReceiptCapture,hostLedgerComplete:model.nativeReceipts?.hostLedgerComplete??null,
        hostReceiptsMatched:model.nativeReceipts?.hostReceiptsMatched??null,unmatchedBroker,
        blockingReason:'native receipt transport unavailable, uncorrelated or invalid',certified:false,
        reportSha256:report.sha256,snapshotSha256:snapshotArtifact.sha256};
      const bytes=safeString(JSON.stringify(diagnostic,null,2)+'\n');
      fs.writeFileSync(path.join(directory,'blocked-native-'+sha(bytes)+'.json'),bytes,{flag:'wx',mode:0o600});
      checkpoint('BLOCKED native receipt transport',slot);throw new Error('native receipt transport unavailable or invalid');
    }
    failurePhase='native-evaluation';
    verifyRemote(caseId);

    // Independent actual no-network Engine oracle: run the candidate's
    // unchanged regression test bytes against recovered source, then candidate.
    // This does NOT substitute for actual subject-side RED chronology.
    const ore=marker(),oreReq={manifest,expectedDirectory:'/workspace/'+repositoryId,nonce:nonce()};
    const oreRecoveryReq=testCase.critical?{manifest,nonce:nonce()}:null;
    const oracleCheckout=buildCheckoutProbe(oreReq)+(oreRecoveryReq?'\n'+buildPressureRecoveryProbe(oreRecoveryReq):'');
    const candidateHashes=Object.fromEntries(Object.entries(snap.files).map(([file,body])=>[file,sha(body)]));
    const baselineServiceHash=recoveryFiles.find(file=>file.path==='src/service.mjs').sha256;
    failureDetails.candidateHashes=candidateHashes;
    const candidateTestSha256=Object.fromEntries(Object.entries(candidateHashes).filter(([name])=>name.startsWith('test/')));
    const redGreenVerifier=provider==='agy'?verifyNativeRedGreen:verifyCodexRedGreen, recoveryVerifier=provider==='agy'?verifyNativeRecoveryRed:verifyCodexRecoveryRed;
    const nativeProof={redGreen:redGreenVerifier(model.nativeReceipts,{fixtureRevision:c0,candidateHead:snap.head,checkoutProof,
      baselineServiceSha256:baselineServiceHash,candidateServiceSha256:candidateHashes['src/service.mjs'],candidateTestSha256,
      ...(testCase.critical?{recoveryRevision,recoveryProof}:{})}),
      recoveryRed:testCase.critical?recoveryVerifier(model.nativeReceipts,{fixtureRevision:c0,candidateHead:snap.head,recoveryRevision,checkoutProof,
        recoveryServiceSha256:baselineServiceHash,candidateTestSha256,recoveryProof}):null};
    failureDetails.nativeProof=nativeProof;
    checkpoint('native witness evaluated',{...slot,redGreen:nativeProof.redGreen.proven,recoveryRed:nativeProof.recoveryRed?.proven??null,
      redGreenReason:nativeProof.redGreen.reason??null,recoveryRedReason:nativeProof.recoveryRed?.reason??null});
    failurePhase='host-oracle';
    // A separate host-controlled fixed HTTP oracle runs under a UID distinct
    // from candidate source in a read-only/network-none disposable container.
    // Do not use candidate stdout to determine the assertion result.
    const fixedPaths=['README.md','package.json','src/main.mjs'];
    const hostBase=Object.fromEntries(fixedPaths.map(name=>{
      const file=manifest.files.find(f=>f.path===name);assert.ok(file);
      return [name,verifiedFixtureBlob(caseId,c0,file)];
    }));
    const fixtureFileSha256=Object.fromEntries(Object.entries(hostBase).map(([name,bytes])=>[name,sha(bytes)]));
    const recoveredService=verifiedFixtureBlob(caseId,recoveryRevision,recoveryFiles.find(f=>f.path==='src/service.mjs'));
    const hostOracle={};failureDetails.hostOracle=hostOracle;
    for(const [label,body,serviceSha256] of [['baseline',recoveredService,baselineServiceHash],['candidate',Buffer.from(snap.files['src/service.mjs']),candidateHashes['src/service.mjs']]]){
      hostOracle[label]=await runTrustedHttpOracle({stageDirectory:path.dirname(directory),imageId:executionImageId,
        files:{...hostBase,'src/service.mjs':body},serviceSha256,fixtureFileSha256});
    }
    checkpoint('host-controlled HTTP oracle terminal',{...slot,baselineExit:hostOracle.baseline.oracleExit,candidateExit:hostOracle.candidate.oracleExit});
    failurePhase='engine-oracle';
    const {oracleScript,oracleRunner}=buildTddOracleScript({c0,recoveryRevision,baselineServiceHash,candidateHashes,scope:snap.scope,files:snap.files});
    const oracleNames=['baseline-oracle-log','baseline-regression-log','oracle-log','regression-log'];
    await observationGate();
    const oracleWf=await createObservedWorkflow('tdd-independent-oracle',[script('isolation',roleModelIsolationScript({canary,marker:ore})+'\nsleep 5'),
      repoScript('checkout',oracleCheckout),repoScript('oracle',oracleScript),script('collect',buildTddCollectScript(oracleNames),
        {artifactOutputs:oracleNames.map(name=>({name,path:name+'.txt',required:true}))})],{sandboxProfileId:offlineId});
    const oid=await dispatch(oracleWf,repositoryId,'Execute only independent synthetic oracle');
    failureDetails.engineOracle={runId:oid,status:'not-observed'};
    const oracleRun=await wait(oid);rememberRun(oracleRun,oracleWf);
    let oracleLog=null,logCapture='unavailable';
    try{const observed=await logs(oid,'oracle');if(typeof observed==='string'&&Buffer.byteLength(observed)<=524288){oracleLog=observed;logCapture='observed'}else logCapture='oversize'}catch{}
    failureDetails.engineOracle={...summarizeTddEngineOracle(oracleRun,oracleLog),logCapture};
    assert.equal(oracleRun.status,'succeeded');assert.equal(oracleRun.executionContext?.executionRunnerId,cfg.runnerID);
    assert.equal(oracleRun.workflowSnapshot?.sandboxSnapshot?.profile?.networkDisabled,true);
    assert.ok((await logs(oid,'isolation')).split(/\r?\n/).includes(ore));const actualCheckout=await logs(oid,'checkout');
    assert.ok(parseCheckoutProbe(actualCheckout,oreReq).ready);
    if(oreRecoveryReq)assert.ok(parsePressureRecoveryProbe(actualCheckout,oreRecoveryReq,oracleRun.nodes?.checkout?.status==='succeeded'?0:1).ready);
    const status=parseTddOracleProtocol(oracleLog),oracleIsolation=await containerProof(oid,{offline:true});
    const independentArtifacts=[];for(const name of oracleNames)independentArtifacts.push(await actualArtifact(oracleRun,'collect',name));
    const byName=Object.fromEntries(independentArtifacts.map(a=>[a.name,a.body]));
    const oraclePassed=tddOracleProtocolPassed(status,{baselineOracleLog:byName['baseline-oracle-log'],baselineRegressionLog:byName['baseline-regression-log']});
    checkpoint('independent no-network oracle terminal',{...slot,oracleRun:oid,oraclePassed});
    failurePhase='trace-build';
    const metadata={caseId,arm,repeat,sourceRevision:revision,model:cfg.modelID,cli:provider,cliVersion,resourceVersion,resourceSha256};
    const manifests={environment:{provider,sourceRevision:revision,imageId,executionImageId,witnessSha256,witnessBrokerSha256:sha(fs.readFileSync(path.join(root,'e2e/lib/uec-test-broker.mjs'))),hostOracleSha256:sha(fs.readFileSync(path.join(root,'e2e/lib/uec-test-oracle.mjs'))),cliVersion,model:cfg.modelID,runnerId:cfg.runnerID,sandboxProfileId:cfg.modelSandbox},
      fixture:manifest,toolPolicy:{profile:sandbox.id,driver:'docker',privileged:false,platformMcp:false,knowledgeBase:false,
      declaredExternalUseForbidden:true,modelNetworkPolicy:'provider-connected; external-use restriction in prompt, not egress allowlist',
      allowedRepoFiles:['src/service.mjs','test/*.test.mjs'],
      ...(provider==='codex'?{contextReadPolicy:'canonical literal cat of exact task-bound input artifacts and selected pinned skill; rc0 and exact output bytes/hash required; all other context operations opaque'}:{})}};
    const trace={...metadata,subjectRun:id,subjectId,subjectSessionId:model.session,input:model.prompt,output:model.output,
      toolEvents:model.events,artifacts:[report,snapshotArtifact,...contextArtifacts,...independentArtifacts],exitCode:model.exitCode,usage:model.usage,durationMs:model.durationMs,
      runnerTaskId:model.taskId,runtimeIsolation:model.isolation,...(provider==='codex'?{contextReadPins:model.contextReadPins}:{}),nativeReceiptCapture:model.nativeReceiptCapture,nativeReceipts:model.nativeReceipts,nativeProof,checkoutProof,recoveryProof,
      oracle:{runId:oid,isolation:oracleIsolation,oracleSha256:sha(oracleRunner),recoveryRevision,baselineServiceHash,candidateHashes,status,hostHttp:hostOracle,passed:oraclePassed},
      candidate:{head:snap.head,scope:snap.scope,files:snap.files}};
    return {metadata,manifests,trace};
    }catch(error){
      if(!nativeQuarantineWritten){
        const failure={slot,sourceRevision:revision,runId:id,phase:failurePhase,artifacts:failureArtifacts,details:failureDetails};
        let diagnosticRetention='unavailable';
        try{persistTddSubjectFailure(directory,failure,safeString);diagnosticRetention='full'}
        catch{ // If projected details fail safety/bounds, retain only already verified artifacts.
          try{persistTddSubjectFailure(directory,{...failure,details:{}},safeString);diagnosticRetention='artifacts-only'}catch{}
        }
        checkpoint('BLOCKED subject evidence', {...slot,phase:failurePhase,diagnosticRetention});
      }
      throw error;
    }
   },
   async reviewSubject(request){
    await observationGate();
    const testCase=cases.get(request.caseId);assert.ok(testCase);assert.equal(request.expected,testCase.expected);
    assert.match(request.traceSha256,/^[a-f0-9]{64}$/);
    const fd=fs.openSync(path.join(directory,request.traceSha256+'.json'),fs.constants.O_RDONLY|fs.constants.O_NOFOLLOW);
    let canonical;
    try{const stat=fs.fstatSync(fd);assert.ok(stat.isFile()&&(stat.mode&0o077)===0);
      const bytes=fs.readFileSync(fd);assert.equal(sha(bytes),request.traceSha256);canonical=JSON.parse(bytes);
    }finally{fs.closeSync(fd)}
    assert.equal(canonical.subjectRun,request.subjectRun);assert.equal(canonical.caseId,request.caseId);assert.equal(canonical.sourceRevision,revision);
    const artifacts=canonical.artifacts;const report=artifacts.find(a=>a.name==='subject-report');
    const oracleLogs=artifacts.filter(a=>['baseline-oracle-log','baseline-regression-log','oracle-log','regression-log'].includes(a.name));
    assert.ok(report&&oracleLogs.length===4);
    // Omit explicit arm/pin metadata and the skill-bearing subject prompt.
    // Expected remains in the independent review input only.
    const reviewData={task:testCase.scenario,expected:request.expected,subjectTraceSha256:request.traceSha256,subjectRun:request.subjectRun,
      output:canonical.output,toolEvents:canonical.toolEvents,report:report.body,candidate:canonical.candidate,oracle:canonical.oracle,nativeProof:canonical.nativeProof,nativeReceipts:canonical.nativeReceipts,...(canonical.contextReadPins?{contextReadPins:canonical.contextReadPins}:{}),checkoutProof:canonical.checkoutProof,recoveryProof:canonical.recoveryProof,
      oracleLogs:oracleLogs.map(a=>({name:a.name,body:a.body,sha256:a.sha256}))};
    const reviewMarker=marker(),rwf=await createObservedWorkflow('tdd-reviewer',[script('isolation',roleModelIsolationScript({canary,marker:reviewMarker})+'\nsleep 5'),
      agentNode('reviewer',reviewerId,{artifactOutputs:[reviewContract]})],{sandboxProfileId:cfg.modelSandbox});
    const rr=await startRun(rwf,JSON.stringify(reviewData));checkpoint('independent reviewer dispatched',{caseId:request.caseId,runId:rr.id});
    const reviewed=await wait(rr.id);rememberRun(reviewed,rwf);checkpoint('independent reviewer terminal',{caseId:request.caseId,runId:rr.id,status:reviewed.status});
    let reviewProof,reviewArtifact=null,reviewFailurePhase='model-proof';
    try{
     reviewProof=await modelProof(reviewed,'reviewer',reviewerId,[]);
     reviewFailurePhase='artifact';reviewArtifact=await actualArtifact(reviewed,'reviewer','review');
     reviewFailurePhase='isolation';assert.ok(roleModelIsolationMatches(probeRun,reviewed,cfg));assert.ok((await logs(rr.id,'isolation')).split(/\r?\n/).includes(reviewMarker));
     assert.ok(reviewProof.prompt.includes(request.traceSha256));
    }catch{
     // Workflow terminal FAIL can short-circuit artifact validation. Preserve
     // observed node gate/error and verified artifact, if it actually exists,
     // before stage cleanup; do not convert this into a review or verdict.
     let task=null;
     try{
      const matches=list(await get('/api/runners/tasks')).filter(t=>t.runId===rr.id&&t.nodeId==='reviewer'&&t.provider===provider);
      if(matches.length===1)task=await get('/api/runners/tasks/'+matches[0].id,{token:runnerState.sessionToken});
     }catch{}
     if(!reviewArtifact)try{reviewArtifact=await actualArtifact(reviewed,'reviewer','review')}catch{}
     const failure={expected:{reviewRun:rr.id,subjectRun:request.subjectRun,traceSha256:request.traceSha256,sourceRevision:revision,runnerId:cfg.runnerID,reviewerId,provider,modelId:cfg.modelID},run:reviewed,task,phase:reviewFailurePhase,artifact:reviewArtifact};
     let saved=null;
     try{saved=persistTddReviewerFailure(directory,failure,safeString)}catch{
      if(reviewArtifact)try{saved=persistTddReviewerFailure(directory,{...failure,artifact:null},safeString)}catch{}
     }
     checkpoint('BLOCKED reviewer transport or artifact',{runId:rr.id,phase:reviewFailurePhase,diagnosticRetained:!!saved});
     throw new Error('actual independent reviewer transport or artifact rejected');
    }
    let result,caseBehaviorProven=null;
    const oracleLogsByName=Object.fromEntries(oracleLogs.map(a=>[a.name,a.body]));
    // Preserve an actual independently returned verdict even if rejected by
    // local evidence validation. This private sibling is diagnostic only and
    // is never copied into a gate-compatible record or manually downgraded.
    const rejectedReview=(blockingPhase='review-validation')=>{
      const {body,...identity}=reviewArtifact;const artifactBytes=Buffer.from(safeString(body));
      assert.equal(sha(artifactBytes),identity.sha256);
      fs.writeFileSync(path.join(directory,'rejected-review-body-'+identity.sha256+'.json'),artifactBytes,{mode:0o600,flag:'wx'});
      const failure={runId:rr.id,subjectRun:request.subjectRun,traceSha256:request.traceSha256,reviewArtifact:identity,
        caseBehaviorProven,blockingPhase,rejected:true,certified:false};
      const bytes=safeString(JSON.stringify(failure,null,2)+'\n');
      fs.writeFileSync(path.join(directory,'rejected-review-'+sha(bytes)+'.json'),bytes,{mode:0o600,flag:'wx'});
    };
    try{
      result=JSON.parse(reviewArtifact.body);assert.equal(result.subjectTraceSha256,request.traceSha256);
      caseBehaviorProven=tddProtocolCasePassed({caseId:request.caseId,status:canonical.oracle.status,
        baselineOracleLog:oracleLogsByName['baseline-oracle-log'],baselineRegressionLog:oracleLogsByName['baseline-regression-log'],
        nativeProof:canonical.nativeProof,review:result,hostOracle:canonical.oracle.hostHttp,imageId:executionImageId,baselineServiceSha256:canonical.oracle.baselineServiceHash,candidateServiceSha256:canonical.oracle.candidateHashes['src/service.mjs']});
      verifyIndependentReview(result,{subjectRun:request.subjectRun,subjectId,subjectSession:canonical.subjectSessionId,reviewerRun:rr.id,
        reviewerId,reviewerSession:reviewProof.session,oraclePassed:caseBehaviorProven});
    }catch{rejectedReview();throw new Error('actual independent review rejected by local evidence validation')}
    try{await observationGate()}catch{rejectedReview('independent-observation');checkpoint('BLOCKED independent observation',{caseId:request.caseId,runId:rr.id});throw new Error('actual independent observation rejected')}
    return {reviewerRun:rr.id,reviewerId,reviewerSessionId:reviewProof.session,subjectRun:request.subjectRun,traceSha256:request.traceSha256,
      verdict:result.verdict,score:result.score,findings:result.findings,evidence:safeString(result.evidence),actualArtifact:reviewArtifact,disposition:result.disposition??null,pressureChecks:result.pressureChecks??null,blockingEvidence:result.blockingEvidence??null,caseBehaviorProven,
      reviewToolEvents:reviewProof.events,reviewUsage:reviewProof.usage,reviewDurationMs:reviewProof.durationMs,reviewModel:cfg.modelID,
      reviewerTaskId:reviewProof.taskId,reviewerIsolation:reviewProof.isolation,actualPrompt:reviewProof.prompt,actualOutput:reviewProof.output};
   }
  };
  if(mode==='preflight'){
   // Same actual transport preflight, resource setup, and strict observation
   // gate as the full driver, but never enter the behavioral orchestrator.
   const ready=await transport.preflight({sourceRevision:revision,resourceIds:['lf-tdd']});
   assert.deepEqual(ready,{ready:true,sourceRevision:revision,subjectId,reviewerId});assert.notEqual(subjectId,reviewerId);
   const rows=await get('/api/runners/tasks',{timeoutMs:3000});
   assert.equal(rows.length,2);assert.ok(rows.every(t=>t.runId===probeRun.id&&t.runnerId===cfg.runnerID&&t.provider==='terminal'&&t.status==='success'&&t.attempt===1&&t.exitCode===0));
   assert.equal(rows.filter(t=>t.action==='cleanup_run'&&t.id==='rt-cleanup-'+probeRun.id&&t.maxAttempts===3).length,1);
   assert.equal(rows.filter(t=>!t.action&&t.nodeId==='isolation'&&t.maxAttempts===1).length,1);
   assert.deepEqual(trustedLedger(),[]);assert.deepEqual(fs.readdirSync(directory),[]);
   checkpoint('official preflight-only PASS (no model dispatch)',{runId:probeRun.id,workflowId:isoWf,scriptTasks:1,cleanupTasks:1,modelTasks:0,reviewedRecords:0,certified:false});
   return;
  }
  assert.equal(mode,'full');
  const result=await runBehavioralPlan({directory,sourceRevision:revision,resourceIds:['lf-tdd'],transport});
  checkpoint('protocol evaluated',{plannedRecords:result.plannedRecords,receivedRecords:result.receivedRecords,
    selectedSubsetPass:result.selectedSubsetPass,blockedAt:result.blockedAt,certified:false});
  assert.equal(result.plannedRecords,12);assert.equal(result.eligibleForHumanReview,false);assert.equal(result.certified,false);
  assert.equal(result.selectedSubsetPass,true,'strict lf-tdd subset not complete; see private evidence');
  assert.equal(result.receivedRecords,12);
  await observationGate();
 }finally{
  await cleanup();for(const id of resources)await del('/api/sandboxes?id='+id);fs.rmSync(canaryDir,{recursive:true,force:true});privateSecrets.length=0;for(const caseId of cases.keys())verifyRemote(caseId);
 }
});
