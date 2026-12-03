// Certification-only terminal observation synchronization. The ACK releases a
// real task; it is never evidence. Only independent scoped observations may
// establish task/container coverage.
import fs from 'node:fs';
import path from 'node:path';
import {createHash} from 'node:crypto';
const marker='# LF_UEC_OBSERVATION_BARRIER_V1:';
const normalNodes=new Set(['isolation','checkout','capture','oracle','collect']);
const nodeAllowed=(nodeId,control)=>normalNodes.has(nodeId)||(control===true&&nodeId==='control-edit');
const safeId=id=>typeof id==='string'&&/^[A-Za-z0-9_-]{1,128}$/.test(id);
const nonceAllowed=n=>typeof n==='string'&&/^[a-f0-9]{32}$/.test(n);
const fullId=id=>typeof id==='string'&&/^[a-f0-9]{64}$/.test(id);
const runId=id=>typeof id==='string'&&/^run-[0-9]{1,30}$/.test(id);
const sha=body=>createHash('sha256').update(body).digest('hex');
const ackPath=n=>'/tmp/lf-uec-observer-'+n+'.ack';
function prefix(nodeId,n){
 const ack=ackPath(n);
 return [
  marker+nodeId+':'+n,
  '(',
  '  _lf_uec_obs_i=0',
  '  while [ "$_lf_uec_obs_i" -lt 300 ]; do',
  "    if [ -f '"+ack+"' ] && [ ! -L '"+ack+"' ]; then exit 0; fi",
  '    sleep 0.1 || exit 1',
  '    _lf_uec_obs_i=$((_lf_uec_obs_i + 1))',
  '  done',
  '  exit 1',
  ') || exit 124',
  ''
 ].join('\n');
}
export function buildObservationBarrierScript(nodeId,body,n,{control=false}={}){
 if(!nodeAllowed(nodeId,control)||!nonceAllowed(n)||typeof body!=='string'||!body.length||body.includes('\0')||body.includes(marker))throw new Error('invalid observation barrier request');
 return prefix(nodeId,n)+body;
}
// The shell Engine prepends precisely these exports (and repository cd). The
// synthetic single-repository protocol never permits quoting tricks, multiline
// branch manifests or a child-SOP artifact prefix.
function engineExecutionScope(lines){
 if(lines[0]!=='export AGENTFLOW_WORKSPACE="$PWD"')return null;
 const value=(line,key)=>{
  const start='export AGENTFLOW_'+key+"='";
  if(typeof line!=='string'||!line.startsWith(start)||!line.endsWith("'"))return null;
  const text=line.slice(start.length,-1);
  return /^[A-Za-z0-9_.:/@ \t-]*$/.test(text)?text:null;
 };
 const scope=value(lines[1],'EXECUTION_SCOPE');
 if(lines.at(-1)!=="export AGENTFLOW_ARTIFACT_INPUT_PREFIX=''")return null;
 if(scope==='run'&&lines.length===4&&value(lines[2],'WORK_BRANCHES')!==null)return scope;
 if(scope!=='repositories'||![8,9].includes(lines.length))return null;
 const keys=['REPOSITORY_ID','REPOSITORY_NAME','REPOSITORY_DIR','WORK_BRANCH','BASE_BRANCH'];
 const values=keys.map((k,i)=>value(lines[i+2],k));
 if(values.some(v=>v===null)||!safeId(values[0])||!values[1]||!values[4])return null;
 const dir=values[2];
 if(dir&&(!safeId(dir)||lines.length!==9||lines[7]!=="cd -- '"+dir+"'"))return null;
 if(!dir&&lines.length!==8)return null;
 return scope;
}
export function parseObservationBarrierScript(command,{control=false}={}){
 if(typeof command!=='string'||command.includes('\0'))return null;
 const offset=command.indexOf(marker);
 if(offset<0||command.indexOf(marker,offset+marker.length)!==-1)return null;
 let executionScope=null;
 if(offset!==0){
  if(command[offset-1]!=='\n')return null;
  executionScope=engineExecutionScope(command.slice(0,offset-1).split('\n'));
  if(!executionScope)return null;
 }
 const script=command.slice(offset),line=script.slice(0,script.indexOf('\n'));
 const match=line.slice(marker.length).match(/^([a-z-]+):([a-f0-9]{32})$/);
 if(!match||!nodeAllowed(match[1],control))return null;
 const nodeId=match[1],n=match[2],start=prefix(nodeId,n);
 if(!script.startsWith(start)||script.length===start.length)return null;
 return {nodeId,nonce:n,ackPath:ackPath(n),bodySha256:sha(script.slice(start.length)),executionScope};
}
export function validateObservationRegistryDirectory(registryDir,stageDirectory,{empty=false}={}){
 if(typeof registryDir!=='string'||typeof stageDirectory!=='string'||!path.isAbsolute(registryDir)||!path.isAbsolute(stageDirectory)||path.dirname(registryDir)!==stageDirectory||
    fs.realpathSync(stageDirectory)!==stageDirectory||fs.realpathSync(registryDir)!==registryDir)throw new Error('invalid observation registry scope');
 const st=fs.lstatSync(registryDir),stage=fs.lstatSync(stageDirectory);
 if(!st.isDirectory()||st.isSymbolicLink()||(st.mode&0o777)!==0o700||!stage.isDirectory()||stage.isSymbolicLink()||
    (stage.mode&0o077)!==0||(typeof process.getuid==='function'&&(st.uid!==process.getuid()||stage.uid!==process.getuid()))||
    (empty&&fs.readdirSync(registryDir).length!==0))throw new Error('invalid private observation registry');
 return registryDir;
}
export function registerObservationWorkflow(registryDir,{stageDirectory,workflowId,nodes,control=false}={}){
 validateObservationRegistryDirectory(registryDir,stageDirectory);
 if(!safeId(workflowId)||!Array.isArray(nodes)||!nodes.length||nodes.some(n=>!n||!safeId(n.id))||new Set(nodes.map(n=>n.id)).size!==nodes.length)throw new Error('invalid observation workflow');
 const entries=[];
 for(const node of nodes){
  if(node.type==='agent')continue;
  const p=parseObservationBarrierScript(node.script,{control}),executionScope=node.executionScope||'run';
  if(node.type!=='script'||node.scriptLanguage!=='shell'||node.maxAttempts!==1||node.maxReworks!==0||!['run','repositories'].includes(executionScope)||
     !p||p.executionScope!==null||p.nodeId!==node.id||entries.some(x=>x.nonce===p.nonce))throw new Error('invalid observation workflow script');
  entries.push({schemaVersion:1,workflowId,nodeId:p.nodeId,nonce:p.nonce,ackPath:p.ackPath,bodySha256:p.bodySha256,executionScope,control:control===true});
 }
 if(!entries.length)throw new Error('observation workflow requires terminal script');
 // Host-only child directory, no mounts or model access. Exclusive creation
 // prevents nonce reuse and overwriting a prior registration. No body retained.
 for(const x of entries){
  const f=path.join(registryDir,x.nonce+'.json');
  const fd=fs.openSync(f,fs.constants.O_WRONLY|fs.constants.O_CREAT|fs.constants.O_EXCL|fs.constants.O_NOFOLLOW,0o600);
  try{fs.writeFileSync(fd,JSON.stringify(x)+'\n');fs.fsyncSync(fd)}
  finally{fs.closeSync(fd)}
 }
 return entries;
}
export function assertObservationGate(proof,taskRows,{runnerId,requiredRunIds,expectedExecutions,expectedWorkflows,barrierReceipts,provider,taskObservation}={}){
 const fail=message=>{const error=new Error('observation '+message);error.code='UEC_OBSERVATION_REJECTED';throw error;};
 if(proof?.schemaVersion!==1||proof.dockerObservationErrors!==0||proof.barrierObservationErrors!==0||!Array.isArray(proof.containers)||
    taskObservation?.schemaVersion!==1||taskObservation.runnerId!==runnerId||taskObservation.taskObservationErrors!==0||taskObservation.barrierObservationErrors!==0||
    !safeId(runnerId)||!['codex','agy'].includes(provider)||!Array.isArray(requiredRunIds)||!requiredRunIds.every(runId)||
    new Set(requiredRunIds).size!==requiredRunIds.length)fail('global errors or invalid proof');
 if(!Array.isArray(taskRows)||taskRows.length>=200||taskRows.some(t=>!t||typeof t!=='object'||Array.isArray(t)))fail('task inventory unavailable');
 if(!expectedExecutions||typeof expectedExecutions!=='object'||Array.isArray(expectedExecutions)||Object.keys(expectedExecutions).length!==requiredRunIds.length)fail('expected execution inventory missing');
 const required=new Set(requiredRunIds);
 if(taskRows.some(t=>!required.has(t.runId)))fail('unexpected run in task inventory');
 if(!expectedWorkflows||typeof expectedWorkflows!=='object'||Array.isArray(expectedWorkflows)||Object.keys(expectedWorkflows).length!==requiredRunIds.length||!requiredRunIds.every(run=>safeId(expectedWorkflows[run])))fail('expected workflow identity missing');
 const terminalTasks=taskRows.filter(t=>t.provider==='terminal'&&!t.action);
 if(!Array.isArray(barrierReceipts)||barrierReceipts.length!==terminalTasks.length||new Set(barrierReceipts.map(r=>r?.taskId)).size!==barrierReceipts.length||new Set(barrierReceipts.map(r=>r?.nonce)).size!==barrierReceipts.length)fail('barrier receipt inventory mismatch');
 const containers=proof.containers;
 if(new Set(containers.map(c=>c?.id)).size!==containers.length||containers.some(c=>!fullId(c?.id)||!runId(c.runId)||!required.has(c.runId)||c.lifecycleFailed!==false||c.hostBoundariesSafe!==true||!Array.isArray(c.verifiedActiveTaskIds)||!c.verifiedActiveTaskIds.every(safeId)||new Set(c.verifiedActiveTaskIds).size!==c.verifiedActiveTaskIds.length))fail('sticky or malformed container proof');
 const seen=new Set();let cleanupPending=false;
 for(const run of requiredRunIds){
  const scoped=taskRows.filter(t=>t.runId===run),executions=[],actualNodes=new Set(),expected=expectedExecutions[run];
  if(!Array.isArray(expected)||!expected.length||expected.some(n=>!Array.isArray(n)||n.length!==2||!safeId(n[0])||!['terminal',provider].includes(n[1]))||new Set(expected.map(n=>n[0])).size!==expected.length)fail('invalid expected execution inventory');
  const expectedNodes=new Map(expected);let cleanupSeen=false;
  for(const t of scoped){
   if(!safeId(t.id)||seen.has(t.id)||t.runnerId!==runnerId)fail('task identity or owner mismatch');
   seen.add(t.id);
   if(t.action==='cleanup_run'){
    cleanupSeen=true;
    if(t.id!=='rt-cleanup-'+run||t.provider!=='terminal'||t.workspace!=='runs/'+run||t.nodeId||t.maxAttempts!==3)fail('invalid cleanup task identity');
    if(t.status==='success'&&t.attempt===1&&t.exitCode===0)continue;
    if(t.exitCode==null&&(t.status==='queued'&&t.attempt===0||['leased','running'].includes(t.status)&&t.attempt===1)){cleanupPending=true;continue;}
    fail('invalid cleanup task status');
   }
   if(t.action||t.attempt!==1||t.maxAttempts!==1||!safeId(t.nodeId)||!['terminal',provider].includes(t.provider)||!['success','failed','canceled'].includes(t.status)||!['runs/'+run+'/workspace','runs/'+run+'/'+t.nodeId].includes(t.workspace))fail('task scope or terminal state mismatch');
   if(expectedNodes.get(t.nodeId)!==t.provider||actualNodes.has(t.nodeId))fail('unexpected or duplicate execution node');
   actualNodes.add(t.nodeId);executions.push(t.id);
  }
  if(!cleanupSeen)cleanupPending=true;
  if(executions.length!==expected.length)fail('task inventory missing expected completed run nodes');
  for(const id of executions){
   const matches=containers.filter(c=>c.verifiedActiveTaskIds.includes(id));
   if(matches.length!==1||matches[0].runId!==run)fail('active task coverage missing or ambiguous');
   const t=scoped.find(t=>t.id===id);
   if(t.provider==='terminal'){
    const p=parseObservationBarrierScript(t.command),r=barrierReceipts.find(r=>r?.taskId===id);
    if(!p||!p.executionScope||!r||r.runnerId!==runnerId||r.runId!==run||r.nodeId!==t.nodeId||p.nodeId!==t.nodeId||r.workflowId!==expectedWorkflows[run]||r.executionScope!==p.executionScope||r.control!==false||r.nonce!==p.nonce||r.bodySha256!==p.bodySha256||r.commandSha256!==sha(t.command)||r.containerId!==matches[0].id||!fullId(r.sampleSha256)||matches[0].lifecycleSamples?.filter(s=>s.sampleSha256===r.sampleSha256&&s.state==='active-verified'&&s.activeTaskIds?.includes(id)).length!==1)fail('barrier receipt lacks exact observed task identity');
   }
  }
 }
 if(cleanupPending){const error=new Error('observation awaiting exact first-attempt cleanup');error.code='UEC_OBSERVATION_CLEANUP_PENDING';throw error;}
 return true;
}

// The Engine reconciles terminal workspace cleanup every 20s. A successful
// terminal run's first cleanup can settle on that sweep; 45s covers two ticks
// plus dispatch margin. Only this exact pending state may wait. No model or
// task retry, no PASS without explicit first-attempt cleanup and full proof.
export async function waitForObservationGate(check,{now=()=>performance.now(),sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms))}={}){
 const deadline=now()+45000;
 while(now()<deadline){
  try{
   if(await check()!==true)throw new Error('invalid independent observation result');
   if(now()<deadline)return true;
   break;
  }catch(error){if(error?.code!=='UEC_OBSERVATION_CLEANUP_PENDING')throw error;}
  const remaining=deadline-now();if(remaining<=0)break;
  await sleep(Math.min(200,remaining));
 }
 const error=new Error('exact first-attempt cleanup observation deadline exceeded');error.code='UEC_OBSERVATION_CLEANUP_TIMEOUT';throw error;
}
// Never publish raw provider/HTTP exceptions or their messages.
export function observationFailureKind(error){
 if(error?.code==='UEC_OBSERVATION_CLEANUP_TIMEOUT')return 'cleanup-timeout';
 if(error?.code==='UEC_OBSERVATION_REJECTED')return 'gate-rejected';
 return 'unexpected';
}

// Explicit and mutually exclusive: no-model same-driver preflight must never
// accidentally enter the full behavioral orchestrator.
export function selectTddObservationMode(full,preflight){
 if(![undefined,'0','1'].includes(full)||![undefined,'0','1'].includes(preflight)||full==='1'&&preflight==='1')throw new Error('invalid TDD protocol opt-in flags');
 return full==='1'?'full':preflight==='1'?'preflight':'disabled';
}
