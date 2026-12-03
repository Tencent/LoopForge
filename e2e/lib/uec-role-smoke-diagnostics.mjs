// Diagnostic-only sanitizer for the official, single-role smoke summary.
// Not a validator, certification record, or replacement for official assertions.
const PREFIX='{"scope":"role-model-smoke-not-certification",';
const KEYS=['scope','roleId','runId','workflowId','caseId','runStatus','nodeStatus',
 'humanBoundary','attempt','provider','configuredModel','promptPin','usage',
 'artifactSha256','completionEvents','completionWarnings','completionErrors','validationErrors'].sort();
const statuses=new Set(['succeeded','failed','cancelled','rejected','waiting','waiting_approval','paused',
 'queued','pending','running','cancelling','skipped','unavailable']);
const providers=new Set(['codebuddy','codex','claude-code','opencode','cursor','agy','kimi','pi','dsh','zcode','mismatch-or-unavailable']);
const REASONS=new Map(Object.entries({
 'run boundary not observed or polling failed':'RUN_BOUNDARY_NOT_OBSERVED',
 'asset pin read failed':'ASSET_PIN_READ_FAILED',
 'telemetry read failed':'TELEMETRY_READ_FAILED',
 'required artifact body read failed':'REQUIRED_ARTIFACT_BODY_READ_FAILED',
 'isolation log read failed':'ISOLATION_LOG_READ_FAILED',
 'run/workflow identity mismatch':'RUN_WORKFLOW_IDENTITY_MISMATCH',
 'run project mismatch':'RUN_PROJECT_MISMATCH',
 'run status not succeeded':'RUN_STATUS_NOT_SUCCEEDED',
 'human approval or pause boundary requires manual resolution; smoke stopped':'HUMAN_BOUNDARY',
 'missing required isolation gate evidence':'ISOLATION_GATE_EVIDENCE_MISSING',
 'missing or failed isolation gate on the verified execution machine':'ISOLATION_GATE_FAILED',
 'role identity mismatch':'ROLE_IDENTITY_MISMATCH',
 'role artifact contract mismatch':'ROLE_ARTIFACT_CONTRACT_MISMATCH',
 'node status not succeeded':'NODE_STATUS_NOT_SUCCEEDED',
 'invalid node attempt':'INVALID_NODE_ATTEMPT',
 'provider mismatch or not a real provider':'PROVIDER_MISMATCH',
 'staged role/workflow provider mismatch':'STAGED_PROVIDER_MISMATCH',
 'explicit staged model and runtime model identity mismatch':'MODEL_IDENTITY_MISMATCH',
 'missing or mismatched role pin':'ROLE_PIN_MISSING_OR_MISMATCH',
 'missing successful completion telemetry':'SUCCESSFUL_COMPLETION_TELEMETRY_MISSING'
}));
function reasonCode(reason) {
 if(REASONS.has(reason)) return REASONS.get(reason);
 if(reason.startsWith('missing or duplicated required artifact ')) return 'REQUIRED_ARTIFACT_MISSING_OR_DUPLICATE';
 if(reason.startsWith('empty required artifact ')) return 'REQUIRED_ARTIFACT_EMPTY';
 if(reason.startsWith('artifact size or digest mismatch ')) return 'ARTIFACT_SIZE_OR_DIGEST_MISMATCH';
 return 'UNRECOGNIZED_VALIDATION_ERROR';
}
const integer=(x,min=0,max=Number.MAX_SAFE_INTEGER)=>Number.isSafeInteger(x)&&x>=min&&x<=max;
const count=x=>integer(x,0,1000000);
const digest=(x,n)=>typeof x==='string'&&x.length===n&&/^[a-f0-9]+$/.test(x);
const TERMINAL_SCOPE='role-smoke-terminal-diagnostic-not-certification';
const TERMINAL_PREFIX='{"scope":"'+TERMINAL_SCOPE+'",';
const TERMINAL_KEYS=['scope','roleId','runId','caseId','identityMatches','attempt','nodeErrorPresent',
 'nodeErrorCategory','gateDecision','telemetryState','phaseCounts','processExitCodes','certified'].sort();
// Known static engine/runtime error prefixes. These classify an observed error,
// not a causal diagnosis: errors may have been wrapped by an upstream layer.
const ERROR_PATTERNS=[
 [/^保存节点终态和产物失败(?:：|:|$)/,'ARTIFACT_STATUS_COMMIT_FAILED'],
 [/^(?:artifact contract:\s*)?(?:产物交接失败(?:：|:)\s*)?执行结果回传失败(?:：|:|$)/,'RUNNER_RESULT_REPORT_FAILED'],
 [/^(?:artifact contract:\s*)?产物交接失败(?:：|:|$)/,'ARTIFACT_HANDOFF_FAILED'],
 [/^artifact contract:/,'ARTIFACT_CONTRACT_FAILED'],
 [/^restore runner artifacts:/,'RUNNER_ARTIFACT_RESTORE_FAILED'],
 [/^agent submitted terminal failure:/,'GATE_TERMINAL_FAIL'],
 [/^agent requested rework but this node has no rework target \(rejectTo\); treated as fail:/,'GATE_REWORK_NO_TARGET'],
 [/^agent requested upstream rework:/,'GATE_REWORK_REQUESTED'],
 [/^agent requested human confirmation:/,'GATE_HUMAN_REQUESTED'],
 [/^unsupported agent terminal decision /,'GATE_DECISION_UNSUPPORTED'],
 [/^submit_gate_result (?:payload is invalid:|decision |reason is required(?:$|，)|actionRequired is required for human decisions(?:$|，)|exceeds size limits(?:$|，)|contains an invalid finding(?:$|，))/,'GATE_SUBMIT_INVALID'],
 [/^未调用 submit_gate_result(?:$|，)/,'GATE_SUBMIT_MISSING'],
 [/^未收到 submit_gate_result，恢复 CLI session 后仍未提交$/,'GATE_SUBMIT_MISSING'],
 [/^clear submit_gate_result:/,'GATE_SUBMIT_CLEAR_FAILED'],
 [/^保存节点等待确认状态失败（/,'GATE_WAIT_STATE_COMMIT_FAILED'],
 [/^runner task [A-Za-z0-9_-]+ disappeared$/,'RUNNER_TASK_DISAPPEARED'],
 [/^runner task failed(?: \(exit -?\d+\))?$/,'RUNNER_TASK_FAILED'],
 [/^runner task canceled$/,'RUNNER_TASK_CANCELED'],
 [/^executor produced no output for .+ \(stall timeout\)$/,'EXECUTOR_STALL_TIMEOUT'],
 [/^(?:exit status [1-9]\d*|executor exited (?:-1|[1-9]\d*))(?: \(exit -?\d+\))?$/,'EXECUTOR_NONZERO_EXIT'],
 [/^执行器已退出但节点终态未能保存，已自动收敛为失败；请重试本节点$/,'NODE_TERMINAL_STATE_UNSAVED'],
 [/^verification /,'VERIFICATION_FAILED'],
 [/^(?:Agent repository preparation failed validation:|Agent 仓库准备兜底校验失败:)/,'REPOSITORY_PREPARATION_FAILED'],
];
const GATE_DECISIONS=new Set(['pass','rework','fail','human']);
const SAFE_GATE_DECISIONS=new Set([...GATE_DECISIONS,'none','unavailable']);
const NO_ERROR_CATEGORIES=new Set(['NO_NODE_ERROR','NODE_ERROR_UNAVAILABLE','IDENTITY_UNVERIFIED']);
const ERROR_CATEGORIES=new Set([...NO_ERROR_CATEGORIES,'UNCLASSIFIED_NODE_ERROR',...ERROR_PATTERNS.map(([,code])=>code)]);
const PHASES=new Map([
 ['sandbox/runner.dispatch/start','runnerDispatched'],
 ['sandbox/runner.claimed/progress','runnerClaimed'],
 ['process/runner.started/start','runnerStarted'],
 ['sandbox/runner.completed/finish','runnerCompleted'],
 ['process/process.started/start','processStarted'],
 ['process/process.finished/finish','processFinished'],
 ['verification/gate.submit.received/finish','gateSubmitReceived'],
 ['verification/gate.submit.missing/progress','gateSubmitMissing'],
 ['verification/gate.terminal/finish','gateTerminal'],
 ['artifact/artifact.contract.validated/finish','artifactContractValidated'],
 ['artifact/artifact.published/finish','artifactPublished'],
 ['orchestration/node.commit.failed/finish','nodeCommitFailed'],
]);
const PHASE_KEYS=[...PHASES.values(),'processFailed','processOutputIncomplete','processOutputIncompleteKnown','processExitCodeKnown'].sort();
const emptyPhases=()=>Object.fromEntries(PHASE_KEYS.map(key=>[key,0]));
const exactKeys=(value,keys)=>value!==null&&typeof value==='object'&&!Array.isArray(value)&&
 JSON.stringify(Object.keys(value).sort())===JSON.stringify(keys);
// NodeRun.GateResult is typed by the engine. Retain its closed decision enum
// separately from the error category; reasons/findings can contain secrets.
function gateDecision(node) {
 if(node.gateResult==null)return 'none';
 return GATE_DECISIONS.has(node.gateResult?.decision)?node.gateResult.decision:'unavailable';
}
function nodeErrorCategory(node) {
 if(typeof node.error!=='string'||!node.error.trim()) return node.status==='failed'?'NODE_ERROR_UNAVAILABLE':'NO_NODE_ERROR';
 // Never retain raw provider, DB or filesystem messages. Bound classification
 // input before matching an exact known prefix; unknowns remain unknown.
 const error=node.error.trim().slice(0,2048);
 return ERROR_PATTERNS.find(([pattern])=>pattern.test(error))?.[1]??'UNCLASSIFIED_NODE_ERROR';
}
// Directly observe NodeRun.Error and scoped lifecycle telemetry before official
// strict validation and teardown. No artifact bodies, raw error strings, event
// payloads, URLs or paths are returned; never use this as a certification verdict.
export function summarizeRoleSmokeTerminal({role,run,runId,workflowId,projectId,caseId,telemetry}) {
 const roleId=typeof role?.id==='string'&&/^lf-role-[a-z0-9-]{1,100}$/.test(role.id)?role.id:'unavailable';
 const safeCaseId=roleId!=='unavailable'&&typeof caseId==='string'&&caseId.startsWith(roleId+'-')&&
  /^[A-Za-z0-9_-]{1,160}$/.test(caseId)?caseId:'unavailable';
 const safeRunId=typeof runId==='string'&&/^run-[0-9]{1,30}$/.test(runId)?runId:'unavailable';
 const node=run?.nodes?.role;
 const definition=Array.isArray(run?.workflowSnapshot?.nodes)?run.workflowSnapshot.nodes.find(n=>n?.id==='role'):null;
 const identityMatches=roleId!=='unavailable'&&safeCaseId!=='unavailable'&&safeRunId!=='unavailable'&&
  typeof workflowId==='string'&&/^[A-Za-z0-9_-]{1,160}$/.test(workflowId)&&projectId==='e2e-auto'&&
  !!node&&run?.id===runId&&run?.workflowId===workflowId&&
  run?.executionContext?.projectId===projectId&&definition?.type==='agent'&&
  definition.agentId===roleId&&integer(node.attempt,1);
 const phaseCounts=emptyPhases();
 const codes=new Set();
 if(identityMatches&&Array.isArray(telemetry)){
  for(const event of telemetry){
   if(event?.runId!==runId||event.nodeId!=='role'||event.context?.attempt!==node.attempt) continue;
   const phase=PHASES.get(event.category+'/'+event.name+'/'+event.phase);
   if(!phase) continue;
   phaseCounts[phase]=Math.min(1_000_000,phaseCounts[phase]+1);
   if(phase==='processFinished'){
    if(event.level==='error') phaseCounts.processFailed=Math.min(1_000_000,phaseCounts.processFailed+1);
    // Public telemetry may omit process attributes by design. A zero observed
    // true count is not evidence of false if the known count is zero.
    if(typeof event.attributes?.outputIncomplete==='boolean'){
     phaseCounts.processOutputIncompleteKnown=Math.min(1_000_000,phaseCounts.processOutputIncompleteKnown+1);
     if(event.attributes.outputIncomplete)phaseCounts.processOutputIncomplete=Math.min(1_000_000,phaseCounts.processOutputIncomplete+1);
    }
    if(integer(event.attributes?.exitCode,-1,255)){
     phaseCounts.processExitCodeKnown=Math.min(1_000_000,phaseCounts.processExitCodeKnown+1);
     codes.add(event.attributes.exitCode);
    }
   }
  }
 }
 const category=identityMatches?nodeErrorCategory(node):'IDENTITY_UNVERIFIED';
 return {
  scope:TERMINAL_SCOPE,roleId,caseId:safeCaseId,runId:safeRunId,identityMatches,
  attempt:identityMatches?node.attempt:'unavailable',nodeErrorPresent:!NO_ERROR_CATEGORIES.has(category),
  nodeErrorCategory:category,gateDecision:identityMatches?gateDecision(node):'unavailable',
  telemetryState:identityMatches&&Array.isArray(telemetry)?'captured':'unavailable',
  phaseCounts,processExitCodes:[...codes].sort((a,b)=>a-b),certified:false,
 };
}
function boundedTerminal(line,expected,runId) {
 if(line.length>65536||Buffer.byteLength(line,'utf8')>65536) return null;
 let x;try{x=JSON.parse(line);}catch{return null;}
 if(!exactKeys(x,TERMINAL_KEYS)||x.scope!==TERMINAL_SCOPE||x.roleId!==expected.roleId||
    x.caseId!==expected.caseId||x.runId!==runId||x.certified!==false||typeof x.identityMatches!=='boolean'||
    !(integer(x.attempt,1)||x.attempt==='unavailable')||typeof x.nodeErrorPresent!=='boolean'||
    !ERROR_CATEGORIES.has(x.nodeErrorCategory)||x.nodeErrorPresent===NO_ERROR_CATEGORIES.has(x.nodeErrorCategory)||
    !SAFE_GATE_DECISIONS.has(x.gateDecision)||
    !['captured','unavailable'].includes(x.telemetryState)||!exactKeys(x.phaseCounts,PHASE_KEYS)||
    !Object.values(x.phaseCounts).every(count)||!Array.isArray(x.processExitCodes)||
    x.processExitCodes.length>257||!x.processExitCodes.every((v,i)=>integer(v,-1,255)&&(i===0||x.processExitCodes[i-1]<v))||
    x.processExitCodes.length>x.phaseCounts.processExitCodeKnown||
    (x.phaseCounts.processExitCodeKnown===0)!==(x.processExitCodes.length===0)||
    x.phaseCounts.processExitCodeKnown>x.phaseCounts.processFinished||
    x.phaseCounts.processFailed>x.phaseCounts.processFinished||
    x.phaseCounts.processOutputIncomplete>x.phaseCounts.processOutputIncompleteKnown||
    x.phaseCounts.processOutputIncompleteKnown>x.phaseCounts.processFinished) return null;
 if(!x.identityMatches&&(x.attempt!=='unavailable'||x.nodeErrorCategory!=='IDENTITY_UNVERIFIED'||
    x.telemetryState!=='unavailable'||x.gateDecision!=='unavailable')) return null;
 if(x.identityMatches&&(!integer(x.attempt,1)||x.nodeErrorCategory==='IDENTITY_UNVERIFIED')) return null;
 if(x.telemetryState==='unavailable'&&(Object.values(x.phaseCounts).some(Boolean)||x.processExitCodes.length)) return null;
 return {
  identityMatches:x.identityMatches,attempt:x.attempt,nodeErrorPresent:x.nodeErrorPresent,
  nodeErrorCategory:x.nodeErrorCategory,gateDecision:x.gateDecision,telemetryState:x.telemetryState,
  phaseCounts:x.phaseCounts,processExitCodes:x.processExitCodes,
 };
}

function boundedSummary(line,expected,runId) {
 if(line.length>65536 || Buffer.byteLength(line,'utf8')>65536)return null;
 let x;try{x=JSON.parse(line);}catch{return null;}
 if(!x||typeof x!=='object'||Array.isArray(x)||JSON.stringify(Object.keys(x).sort())!==JSON.stringify(KEYS))return null;
 if(x.scope!=='role-model-smoke-not-certification'||x.roleId!==expected.roleId||x.caseId!==expected.caseId||
  typeof x.runId!=='string'||!/^run-[0-9]{1,30}$/.test(x.runId)||x.runId!==runId||
  typeof x.workflowId!=='string'||!/^[A-Za-z0-9_-]{1,160}$/.test(x.workflowId)||
  !statuses.has(x.runStatus)||!statuses.has(x.nodeStatus)||typeof x.humanBoundary!=='boolean'||
  !(integer(x.attempt,1)||x.attempt==='unavailable')||!providers.has(x.provider)||
  !(x.configuredModel===expected.model||x.configuredModel==='mismatch-or-unavailable')||
  !(digest(x.promptPin,16)||x.promptPin==='unavailable')||!(integer(x.usage,1)||x.usage==='unavailable')||
  !Array.isArray(x.artifactSha256)||x.artifactSha256.length>256||!x.artifactSha256.every(h=>digest(h,64))||
  !count(x.completionEvents)||!count(x.completionWarnings)||!count(x.completionErrors)||x.completionWarnings+x.completionErrors>x.completionEvents||
  !Array.isArray(x.validationErrors)||x.validationErrors.length>256||
  !x.validationErrors.every(e=>typeof e==='string'&&e.length<=1024))return null;
 // Preserve bounded booleans, status, counts and reason codes only. Never emit
 // arbitrary strings, raw provider messages, artifact bodies or raw output.
 return {
  runStatus:x.runStatus,nodeStatus:x.nodeStatus,humanBoundary:x.humanBoundary,
  attempt:x.attempt,providerMatches:x.provider===expected.provider,
  configuredModelMatches:x.configuredModel===expected.model,promptPinPresent:x.promptPin!=='unavailable',
  usage:x.usage,artifactCount:x.artifactSha256.length,completionEvents:x.completionEvents,
  completionWarnings:x.completionWarnings,completionErrors:x.completionErrors,
  errorCount:x.validationErrors.length,reasonCodes:[...new Set(x.validationErrors.map(reasonCode))].sort(),
  validationPassed:x.validationErrors.length===0
 };
}
function validExpected(expected) {
 return !!expected && typeof expected.roleId==='string' && /^lf-role-[a-z0-9-]{1,100}$/.test(expected.roleId) &&
  typeof expected.caseId==='string' && expected.caseId.startsWith(expected.roleId+'-') &&
  /^[A-Za-z0-9_-]{1,160}$/.test(expected.caseId) && providers.has(expected.provider) &&
  expected.provider!=='mismatch-or-unavailable' && typeof expected.model==='string' &&
  /^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,255}$/.test(expected.model);
}
// Use in the official producer too: reduce its scoped summary to counts and
// reason codes before the validator asserts. This is not a process verdict.
export function summarizeRoleSmokeRecord(record,expected,runId) {
 if(!validExpected(expected)) throw new TypeError('invalid trusted smoke fixture');
 return boundedSummary(JSON.stringify(record)??'',expected,runId);
}
export function summarizeRoleSmokeOutput(output,expected,exitCode) {
 if(typeof output!=='string'||!validExpected(expected))
  throw new TypeError('invalid trusted smoke fixture');
 const lines=output.split(/\r?\n/);
 const start='# role-smoke started: '+expected.roleId+' run=';
 const starts=lines.filter(l=>l.startsWith(start));
 const runId=starts.length===1&&/^run-[0-9]{1,30}$/.test(starts[0].slice(start.length))?starts[0].slice(start.length):null;
 const flags={
  isolationPassed:lines.includes('# UEC Docker isolation preflight PASS (not certification)'),
  roleRunStarted:runId!==null,
  modelSmokePassed:lines.includes('# Real-model smoke passed 1/1 selected roles; not Certified.'),
  assertionReported:output.includes('AssertionError')
 };
 const candidates=lines.filter(l=>l.startsWith(PREFIX));
 const summary=candidates.length===1&&runId?boundedSummary(candidates[0],expected,runId):null;
 const summaryState=candidates.length===0?'missing':candidates.length>1||starts.length>1?'ambiguous':summary?'captured':'rejected';
 const terminalCandidates=lines.filter(l=>l.startsWith(TERMINAL_PREFIX));
 const terminalSummary=terminalCandidates.length===1&&runId?boundedTerminal(terminalCandidates[0],expected,runId):null;
 const terminalSummaryState=terminalCandidates.length===0?'missing':
  terminalCandidates.length>1||starts.length>1?'ambiguous':terminalSummary?'captured':'rejected';
 const officialExitCode=integer(exitCode,0,255)?exitCode:null;
 return {
  scope:'role-smoke-diagnostic-not-certification',officialExitCode,flags,summaryState,summary,terminalSummaryState,terminalSummary,
  officialSmokePassed:officialExitCode===0&&flags.isolationPassed&&flags.roleRunStarted&&flags.modelSmokePassed&&
   summary?.validationPassed===true&&summary?.runStatus==='succeeded'&&summary?.nodeStatus==='succeeded'&&
   summary?.humanBoundary===false&&summary?.providerMatches===true&&summary?.configuredModelMatches===true&&
   integer(summary.attempt,1)&&summary.promptPinPresent&&summary.artifactCount>0&&
   summary.completionEvents>summary.completionWarnings+summary.completionErrors,
  certified:false
 };
}

// Attach immediately after spawning the official single-role test with piped
// stdout/stderr. Wait for close, not exit, so trailing diagnostics are drained.
// Raw process output remains bounded and in memory; only sanitized facts leave.
export async function captureRoleSmokeProcess(child,expected) {
 const limit=2*1024*1024;
 let stdout='',stderr='',bytes=0,streamLimitExceeded=false,spawnError=false;
 const append=(chunk,isStdout)=>{
  bytes+=Buffer.byteLength(chunk,'utf8');
  if(bytes>limit){
   streamLimitExceeded=true;
   return;
  }
  if(isStdout) stdout+=chunk;
  else stderr+=chunk;
 };
 child.stdout.setEncoding('utf8').on('data',chunk=>append(chunk,true));
 child.stderr.setEncoding('utf8').on('data',chunk=>append(chunk,false));
 const code=await new Promise(resolve=>{
  child.once('error',()=>{spawnError=true;});
  child.once('close',resolve);
 });
 const diagnostic=summarizeRoleSmokeOutput(
  streamLimitExceeded?'':stdout,expected,spawnError?null:code,
 );
 // An assertion on stderr is useful as a boolean, but all trusted phase
 // markers and JSON summaries must come from the official stdout stream.
 diagnostic.flags.assertionReported ||= stderr.includes('AssertionError');
 return {
  ...diagnostic,streamLimitExceeded,spawnError,
  officialSmokePassed: diagnostic.officialSmokePassed&&!streamLimitExceeded&&!spawnError,
 };
}
