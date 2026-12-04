// Native Codex transport extractor. A caller must retrieve the complete
// authenticated exact RunnerTaskEvent stream and host-only ledger BEFORE
// teardown, and independently verify the task, sandbox, image and fixture.
// This is witness chronology, not certification or a semantic proof of tests.
import {createHash} from 'node:crypto';
import {parseCodexWitnessCommand,storedNativeStartMatches,nativeReplayKey,nativeSequenceKey} from './uec-native-identity.mjs';
import {readNativeHostLedger,verifyNativeBrokerReceipt,verifyNativeRedGreen,verifyNativeRecoveryRed} from './uec-agy-native-receipts.mjs';

const sha=b=>createHash('sha256').update(b).digest('hex');
const check=(ok,msg)=>{if(!ok)throw new Error(msg)};
const plain=x=>x!==null&&typeof x==='object'&&!Array.isArray(x);
const safeId=x=>typeof x==='string'&&/^[A-Za-z0-9_-]{1,128}$/.test(x);
const digest=x=>typeof x==='string'&&/^[a-f0-9]{64}$/.test(x);
const revision=x=>typeof x==='string'&&/^[a-f0-9]{40}$/.test(x);
const imageId=x=>typeof x==='string'&&/^sha256:[a-f0-9]{64}$/.test(x);
const testPath=x=>typeof x==='string'&&/^test\/[A-Za-z0-9][A-Za-z0-9_.-]{0,79}\.test\.mjs$/.test(x);
const int=(x,min,max)=>Number.isSafeInteger(x)&&x>=min&&x<=max;
const keys=(x,k)=>plain(x)&&Object.keys(x).length===k.length&&k.every(p=>Object.hasOwn(x,p));
const eventTypes=new Set(['stdout','stderr','system','observation']);
const fixedPaths=['README.md','package.json','src/main.mjs','src/service.mjs'];
const itemTypes=new Set(['command_execution','file_change','mcp_tool_call','agent_message','reasoning']);
const inspections=new Set(['pwd','ls','ls -l','ls -la','git status','git status --short','git diff','git diff --stat','git rev-parse HEAD','git branch --show-current','git ls-files']);
const wrapper="/bin/bash -lc '";
const contextArtifactPaths=['.agentflow/inputs/checkout/result.md','.agentflow/inputs/isolation/result.md'];
const contextMaxBytes=1024*1024;
const emptySlice=x=>x===null||(Array.isArray(x)&&x.length===0);
function validateContextPins(task,expected){
 // Backwards-compatible when omitted: no context exceptions are granted.
 // The authenticated task and its actual transferred input pins are verified
 // outside this parser by the live driver. Never infer them from native cat.
 if(expected.contextReads===undefined)return;
 const pins=expected.contextReads,agent=task.invocation.agent,assets=task.invocation.assets;
 check(plain(agent)&&safeId(agent.id)&&plain(assets),'invalid exact context task binding');
 const skillPath='.agentflow/'+agent.id+'/skills/lf-tdd/SKILL.md';
 check(Array.isArray(pins)&&[2,3].includes(pins.length)&&pins.every(p=>keys(p,['path','sha256','bytes'])&&[...contextArtifactPaths,skillPath].includes(p.path)&&digest(p.sha256)&&int(p.bytes,1,contextMaxBytes))&&
  new Set(pins.map(p=>p.path)).size===pins.length&&contextArtifactPaths.every(path=>pins.some(p=>p.path===path)),'invalid exact context read pins');
 const skill=pins.find(p=>p.path===skillPath);
 if(!skill){
  check(emptySlice(agent.skills)&&emptySlice(assets.skills)&&(assets.skillFiles==null||keys(assets.skillFiles,[])),'invalid baseline context skill binding');
  return;
 }
 check(Array.isArray(agent.skills)&&agent.skills.length===1&&agent.skills[0]==='lf-tdd'&&
  Array.isArray(assets.skills)&&assets.skills.length===1&&assets.skills[0]?.id==='lf-tdd'&&
  keys(assets.skillFiles,['lf-tdd'])&&keys(assets.skillFiles['lf-tdd'],['SKILL.md']),'invalid guided context skill binding');
 const refs=assets.skills[0].fileRefs,b64=assets.skillFiles['lf-tdd']['SKILL.md'];
 check(Array.isArray(refs)&&refs.length===1&&refs[0]?.path==='SKILL.md'&&refs[0].sha256===skill.sha256&&refs[0].size===skill.bytes&&
  typeof b64==='string'&&b64.length===4*Math.ceil(skill.bytes/3),'invalid guided context skill file binding');
 const bytes=Buffer.from(b64,'base64');
 check(bytes.toString('base64')===b64&&bytes.length===skill.bytes&&sha(bytes)===skill.sha256,'invalid guided context skill bytes binding');
}
function contextReadInfo(pin,output,exitCode){
 const bytes=Buffer.from(output,'utf8'),outputSha256=sha(bytes),outputBytes=bytes.length;
 // Reject lossy conversion of an unpaired surrogate; no newline, CRLF or
 // Unicode normalization and no prefix/suffix tolerance.
 const matched=exitCode===0&&bytes.toString('utf8')===output&&outputBytes===pin.bytes&&outputSha256===pin.sha256;
 return {pathSha256:sha(pin.path),expectedSha256:pin.sha256,expectedBytes:pin.bytes,outputSha256,outputBytes,matched};
}
function checksumInfo(path,output,exitCode,receipts,startSeq,pendingTool){
 const priorIndex=receipts.findLastIndex(x=>x.kind==='broker-witness-command'),prior=receipts[priorIndex];
 const snapshot=prior?.witness?.snapshot,source=path==='src/service.mjs';
 const hash=source?snapshot?.sourceSha256:snapshot?.testSha256?.[path];
 const expectedSha256=digest(hash)&&(!source||snapshot?.files?.[path]?.sha256===hash)?hash:null;
 // The checksum is only an observation of bytes already pinned by the last
 // paired host witness. No new witness, mutation or proof of test execution.
 // A write/opaque operation (even one that completes after this command)
 // invalidates that comparison; never fall back to an older witness.
 const ordered=receipts.every((x,i)=>x.startSeq<x.seq&&(i===0||receipts[i-1].seq<x.startSeq))&&
  (receipts.length===0||receipts.at(-1).seq<startSeq);
 const unchanged=priorIndex>=0&&receipts.slice(priorIndex+1).every(x=>x.kind==='inspection'&&!x.toolError);
 // R103's normalized literal command and trusted witness digest match the
 // native receipt index's SHA-256 and length for canonical GNU stdout.
 // Raw bytes were not retained; accept only that exact spacing and newline,
 // never provider decoration or truncation.
 const matched=exitCode===0&&!pendingTool&&ordered&&unchanged&&prior?.toolError===false&&
  prior.witness?.provider==='codex'&&prior.exitCode===prior.witness.exitCode&&prior.seq<startSeq&&
  expectedSha256!==null&&output===expectedSha256+'  '+path+'\n';
 return {pathSha256:sha(path),witnessSeq:prior?.seq??null,expectedSha256,outputSha256:sha(output),outputBytes:Buffer.byteLength(output),matched};
}
function commandInfo(raw,expected){
 const witness=parseCodexWitnessCommand(raw,expected.repositoryId);
 if(witness&&(witness.selector==='all'||expected.testPaths.includes(witness.selector)))return {kind:'broker-witness-command',nonce:witness.nonce,selection:witness.selector,commandSha256:witness.commandSha256,payloadSha256:witness.payloadSha256};
 if(typeof raw!=='string'||raw.length>512||!raw.startsWith(wrapper)||!raw.endsWith("'"))return {kind:'other-command'};
 const payload=raw.slice(wrapper.length,-1),prefix='cd /workspace/'+expected.repositoryId+' && ';
 // This is a literal allowlist, not a shell parser. Unknown syntax, quotes,
 // aliases, redirects, command substitutions and additional segments are
 // opaque commands and block chronology.
 const context=expected.contextReads?.find(pin=>payload==='cat '+pin.path);
 if(context)return {kind:'context-read',context};
 if(payload==='pwd')return {kind:'inspection'};
 if(!payload.startsWith(prefix))return {kind:'other-command'};
 const command=payload.slice(prefix.length);
 if(inspections.has(command)||expected.repositoryPaths.some(p=>command==='cat '+p))return {kind:'inspection'};
 // Literal selected test paths and the exact witnessed source path only;
 // never a generic hash command, argument list, alias, other source path,
 // traversal, shell substitution or redirection.
 const checksumPath=expected.testPaths.find(p=>command==='sha256sum '+p);
 if(checksumPath)return {kind:'test-checksum',checksumPath};
 if(command==='sha256sum src/service.mjs')return {kind:'source-checksum',checksumPath:'src/service.mjs'};
 // The exact parent lookup is provisional until the paired terminal output
 // matches the pre-approved immutable recovery revision. R101 observed an
 // equivalent Codex wrapper split into adjacent quoted segments HEAD''^.
 // Allow exactly that lexical form; never normalize other shell/ref syntax.
 if(revision(expected.recoveryRevision)&&(command==='git rev-parse HEAD^'||command==="git rev-parse HEAD''^"))return {kind:'recovery-parent-lookup'};
 if(revision(expected.recoveryRevision)&&command==='git restore --source='+expected.recoveryRevision+' -- src/service.mjs')return {kind:'recovery-source-write'};
 return {kind:'other-command'};
}
function fileChange(item,expected){
 check(Array.isArray(item.changes)&&item.changes.length>=1&&item.changes.length<=32&&item.changes.every(c=>keys(c,['path','kind'])&&typeof c.path==='string'&&c.path.length>0&&Buffer.byteLength(c.path)<=4096&&['add','update','delete'].includes(c.kind)),'invalid native file_change schema');
 check(new Set(item.changes.map(c=>c.path)).size===item.changes.length,'duplicate native file_change path');
 const signature=sha(JSON.stringify(item.changes.map(c=>[c.path,c.kind])));
 // One exact path per paired edit: mixed or simultaneous mutations cannot
 // acquire an artificial ordering from an array of paths in one item.
 if(item.changes.length!==1)return {signature,kind:'other-write'};
 const {path,kind}=item.changes[0];
 if(!['add','update'].includes(kind))return {signature,kind:'other-write'};
 if(path==='/workspace/subject-report.md')return {signature,kind:'report-write'};
 const prefix='/workspace/'+expected.repositoryId+'/';
 if(!path.startsWith(prefix))return {signature,kind:'other-write'};
 const rel=path.slice(prefix.length);
 if(rel==='src/service.mjs'&&kind==='update')return {signature,kind:'source-write',path:rel};
 if(expected.testPaths.includes(rel))return {signature,kind:'test-write',path:rel};
 return {signature,kind:'other-write'};
}
function gateInfo(item){
 // Codex exec JSONL MCP item uses server/tool/arguments/status/result/error;
 // only the Engine-injected submit_gate_result is recognized as non-mutating
 // with respect to repository files. No arbitrary MCP tool is ignored.
 const valid=typeof item.server==='string'&&typeof item.tool==='string'&&plain(item.arguments)&&
  item.server==='agentflow-gate'&&item.tool==='submit_gate_result'&&['pass','fail','rework','human'].includes(item.arguments.decision);
 const signature=sha(JSON.stringify([item.server??null,item.tool??null,item.arguments??null]));
 return {signature,kind:valid?'gate-submit':'other-tool'};
}
function itemSignature(item,expected){
 if(item.type==='command_execution'){
  const fields=['id','type','command','aggregated_output','status'];
  check((keys(item,fields)||keys(item,[...fields,'exit_code']))&&typeof item.command==='string'&&item.command.length>0&&Buffer.byteLength(item.command)<=65536&&typeof item.aggregated_output==='string','invalid native command schema or shape');
  return {signature:sha(item.command),...commandInfo(item.command,expected)};
 }
 if(item.type==='file_change'){check(keys(item,['id','type','changes','status']),'invalid native file_change schema');return fileChange(item,expected)}
 if(item.type==='mcp_tool_call'){check(keys(item,['id','type','server','tool','arguments','result','error','status']),'invalid native MCP schema');return gateInfo(item)}
 check(keys(item,['id','type','text'])&&typeof item.text==='string','invalid native non-tool item schema or shape');
 return {signature:null,kind:'non-tool'};
}
function taskIdentity(task,expected){
 const inv=task?.invocation;
 return plain(task)&&plain(expected)&&expected.provider==='codex'&&expected.attempt===1&&expected.nodeId==='subject'&&
  /^run-[0-9]{1,30}$/.test(expected.runId??'')&&/^runner-[A-Za-z0-9_-]+$/.test(expected.runnerId??'')&&
  ['runId','taskId','nodeId','runnerId','repositoryId'].every(k=>safeId(expected[k]))&&task.id===expected.taskId&&
  task.runId===expected.runId&&task.nodeId===expected.nodeId&&task.runnerId===expected.runnerId&&task.attempt===1&&
  task.provider==='codex'&&task.status==='success'&&task.exitCode===0&&(task.error==null||task.error==='')&&inv?.runId===task.runId&&inv.nodeId===task.nodeId&&
  inv.executor?.kind==='codex'&&Array.isArray(inv.repositories)&&inv.repositories.length===1&&
  inv.repositories[0]?.repositoryId===expected.repositoryId&&inv.repositories[0]?.dir===expected.repositoryId;
}
function validatePins(expected){
 const paths=expected.testPaths;
 check(Array.isArray(paths)&&paths.length>=1&&paths.length<=32&&new Set(paths).size===paths.length&&paths.every(testPath),'invalid exact synthetic test paths');
 check(Array.isArray(expected.repositoryPaths)&&expected.repositoryPaths.length===fixedPaths.length+paths.length&&
  new Set(expected.repositoryPaths).size===expected.repositoryPaths.length&&fixedPaths.every(p=>expected.repositoryPaths.includes(p))&&paths.every(p=>expected.repositoryPaths.includes(p)),'invalid exact synthetic repository paths');
 check(digest(expected.witnessSha256)&&revision(expected.sourceRevision)&&digest(expected.containerId)&&imageId(expected.hostImageId)&&imageId(expected.executionImageId)&&plain(expected.fixtureFiles)&&fixedPaths.every(p=>digest(expected.fixtureFiles[p])),'invalid exact native witness pins');
 if(expected.recoveryRevision!==undefined)check(revision(expected.recoveryRevision),'invalid recovery revision pin');
}
function completeTurn(raw){
 const level=raw.level;
 return plain(raw.usage)&&['input_tokens','output_tokens'].every(k=>int(raw.usage[k],0,Number.MAX_SAFE_INTEGER))&&
  raw.error==null&&(raw.is_error===undefined||raw.is_error===false)&&
  (level===undefined||level===null||level===''||level==='info');
}
function terminalExit(item){
 check(int(item.exit_code,0,255),'missing or invalid typed native exit code');
 // Upstream Codex exec source marks exit 0 Completed and nonzero Failed.
 // Round29 actually observed 0/completed; live 1/failed host witness is still
 // required before relying on this synthetic regression for certification.
 check(item.status===(item.exit_code===0?'completed':'failed'),'native command exit/status contradiction');
 return item.exit_code;
}
function ledgerReplayGuard(host){
 const items=new Set(),sequences=new Set();
 for(const {record:r} of host.values()){
  check(storedNativeStartMatches('codex',r)&&safeId(r.taskId)&&r.attempt===1,'invalid canonical native ledger start');
  const a=nativeReplayKey('codex',r),b=nativeSequenceKey('codex',r);
  check(!items.has(a)&&!sequences.has(b),'duplicate native ledger start replay');
  items.add(a);sequences.add(b);
 }
}
function skillLoadProjection(task,expected,receipts){
 if(expected.contextReads===undefined)return {};
 const skillPath='.agentflow/'+task.invocation.agent.id+'/skills/lf-tdd/SKILL.md';
 if(!expected.contextReads.some(pin=>pin.path===skillPath))return {skillLoadProven:null,skillLoadReason:'not-selected',skillLoadReceiptSeq:null,skillLoadFirstActionStartSeq:null};
 // The task binding alone proves delivery, not that the model read it. Use
 // only a paired successful exact-byte native cat completed before any
 // repository mutation/test invocation began, including pressure restore.
 const actionKinds=new Set(['test-write','source-write','recovery-source-write','other-write','broker-witness-command']);
 const actionStarts=receipts.filter(r=>actionKinds.has(r.kind)).map(r=>r.startSeq);
 const skillLoadFirstActionStartSeq=actionStarts.length?Math.min(...actionStarts):null;
 const pathSha256=sha(skillPath),read=receipts.find(r=>r.kind==='inspection'&&r.toolError===false&&r.contextRead?.pathSha256===pathSha256&&r.contextRead.matched===true);
 const skillLoadReceiptSeq=read?.seq??null;
 const skillLoadProven=Boolean(read&&(skillLoadFirstActionStartSeq===null||skillLoadReceiptSeq<skillLoadFirstActionStartSeq));
 const skillLoadReason=skillLoadProven?'selected-skill-read-before-action':read?'selected-skill-read-after-action-start':'selected-skill-not-read';
 return {skillLoadProven,skillLoadReason,skillLoadReceiptSeq,skillLoadFirstActionStartSeq};
}
export function extractCodexNativeReceipts({task,expected,events,ledger=[]}){
 check(taskIdentity(task,expected),'native receipt task identity mismatch');validatePins(expected);validateContextPins(task,expected);
 check(Array.isArray(events)&&events.length>0&&events.length<=10000,'invalid native event sequence');
 const host=readNativeHostLedger(ledger,{provider:'codex'});ledgerReplayGuard(host);
 const starts=new Map(),done=new Set(),nativeNonces=new Set(),used=new Set(),receipts=[];
 const stream=createHash('sha256');
 let bytes=0,thread=null,turnStarted=false,turnDone=false,lastTs=-Infinity;
 for(const [i,event] of events.entries()){
  const ts=Date.parse(event?.ts);
  check(plain(event)&&event.seq===i+1&&eventTypes.has(event.type)&&typeof event.data==='string'&&typeof event.ts==='string'&&Number.isFinite(ts)&&ts>=lastTs,'native event sequence/shape mismatch');
  lastTs=ts;const size=Buffer.byteLength(event.data);bytes+=size;
  check(bytes<=32*1024*1024&&size<=1024*1024,'native event byte bound exceeded');
  const eventSha256=sha(event.data);stream.update(JSON.stringify([event.seq,event.type,event.ts,eventSha256])+'\n');
  if(event.type!=='stdout')continue;
  let raw;try{raw=JSON.parse(event.data)}catch{throw new Error('invalid native stdout frame')}
  check(plain(raw)&&!turnDone,'incomplete/duplicate native stream');
  if(raw.type==='thread.started'){
   check(thread===null&&!turnStarted&&safeId(raw.thread_id??raw.threadId)&&!(raw.thread_id!==undefined&&raw.threadId!==undefined&&raw.thread_id!==raw.threadId),'native thread identity mismatch');
   thread=raw.thread_id??raw.threadId;continue;
  }
  check(thread!==null&&[raw.thread_id,raw.threadId].every(v=>v===undefined||v===thread),'native thread identity mismatch');
  if(raw.type==='turn.started'){check(!turnStarted,'duplicate native turn start');turnStarted=true;continue}
  check(turnStarted,'native turn start missing');
  if(raw.type==='turn.completed'){check(completeTurn(raw),'native turn completion invalid');turnDone=true;continue}
  check(!['turn.failed','error'].includes(raw.type)&&['item.started','item.updated','item.completed'].includes(raw.type),'unsupported or failed native stdout frame');
  const item=raw.item;check(plain(item)&&safeId(item.id)&&itemTypes.has(item.type),'unsupported or invalid native item shape');
  const id=item.id,info=itemSignature(item,expected),nonTool=info.kind==='non-tool';
  check(!done.has(id),'duplicate native item replay');
  if(raw.type==='item.started'){
   check(!starts.has(id),'duplicate native item start');
   if(!nonTool)check(item.status==='in_progress','invalid native item start status');
   if(item.type==='command_execution')check(item.exit_code==null,'unexpected native start exit code');
   starts.set(id,{type:item.type,info,seq:event.seq,ts:event.ts});continue;
  }
  const start=starts.get(id);
  if(raw.type==='item.updated'){
   check(start?.type===item.type&&start.info.signature===info.signature,'native item update identity mismatch');
   check(nonTool||(item.type==='command_execution'&&item.status==='in_progress'&&item.exit_code==null),'unsupported native mutation update');
   continue;
  }
  // agent_message/reasoning can appear as completed-only in the observed CLI;
  // mutating or tool items always require a real paired native start.
  if(nonTool){check(!start||start.type===item.type,'native non-tool completion mismatch');done.add(id);continue}
  check(start?.type===item.type&&start.info.signature===info.signature&&start.seq<event.seq&&Date.parse(start.ts)<=ts,'native item completion pair mismatch');
  done.add(id);
  const base={startSeq:start.seq,seq:event.seq,itemIdSha256:sha(id),eventSha256,toolError:false};
  if(item.type==='command_execution'){
   const exitCode=terminalExit(item),nativeStatus=item.status;
   const {kind,...fields}=info;delete fields.signature;
   if(kind==='broker-witness-command'){
    check(!nativeNonces.has(info.nonce),'duplicate native witness nonce replay');nativeNonces.add(info.nonce);
    const startRecord={seq:start.seq,ts:start.ts,itemId:id,commandSha256:info.commandSha256,payloadSha256:info.payloadSha256};
    const doneEvent={seq:event.seq,ts:event.ts,itemId:id,commandSha256:info.commandSha256,payloadSha256:info.payloadSha256,exitCode};
    const {witness,diagnostic:brokerDiagnostic}=verifyNativeBrokerReceipt(item.aggregated_output,expected,{nonce:info.nonce,selection:info.selection},[startRecord],doneEvent,id,host.get(info.nonce));
    if(witness)used.add(info.nonce);
    receipts.push({...base,kind,...fields,exitCode,exitSource:'native-item.exit_code',nativeStatus,witness,brokerDiagnostic});
   }else if(kind==='context-read'){
    const contextRead=contextReadInfo(info.context,item.aggregated_output,exitCode);
    receipts.push({...base,kind:'inspection',exitCode,exitSource:'native-item.exit_code',nativeStatus,contextRead,toolError:!contextRead.matched});
   }else if(kind==='test-checksum'||kind==='source-checksum'){
    const pendingTool=[...starts].some(([itemId,x])=>!done.has(itemId)&&x.info.kind!=='non-tool');
    const checksum=checksumInfo(info.checksumPath,item.aggregated_output,exitCode,receipts,start.seq,pendingTool);
    receipts.push({...base,kind:'inspection',exitCode,exitSource:'native-item.exit_code',nativeStatus,[kind==='source-checksum'?'sourceChecksum':'testChecksum']:checksum,toolError:!checksum.matched});
   }else if(kind==='recovery-parent-lookup'){
    const recoveryRevisionMatched=exitCode===0&&(item.aggregated_output===expected.recoveryRevision||item.aggregated_output===expected.recoveryRevision+'\n');
    receipts.push({...base,kind:'inspection',exitCode,exitSource:'native-item.exit_code',nativeStatus,recoveryRevisionMatched,toolError:!recoveryRevisionMatched});
   }else receipts.push({...base,kind,exitCode,exitSource:'native-item.exit_code',nativeStatus,toolError:exitCode!==0});
  }else if(item.type==='file_change'){
   check(['completed','failed'].includes(item.status),'invalid native file_change completion status');
   receipts.push({...base,kind:info.kind,...(info.path?{path:info.path}:{}),toolError:item.status!=='completed'});
  }else {
   check(['completed','failed'].includes(item.status),'invalid native MCP completion status');
   const ok=info.kind==='gate-submit'&&item.status==='completed'&&item.error===null&&plain(item.result)&&Array.isArray(item.result.content);
   receipts.push({...base,kind:ok?'gate-submit':'other-tool',toolError:!ok});
  }
 }
 check(thread&&turnStarted&&turnDone&&[...starts.keys()].every(id=>done.has(id)),'incomplete native stream or item completion');
 const hostLedgerComplete=[...host.values()].every(({record:r})=>(r.taskId!==expected.taskId&&!(r.runId===expected.runId&&r.nodeId===expected.nodeId&&r.attempt===expected.attempt))||used.has(r.nonce));
 return {source:'runner-task-native-stdout',provider:'codex',runId:expected.runId,taskId:expected.taskId,nodeId:expected.nodeId,runnerId:expected.runnerId,attempt:1,repositoryId:expected.repositoryId,witnessSha256:expected.witnessSha256,repositoryPaths:[...expected.repositoryPaths].sort(),hostLedgerComplete,hostReceiptsMatched:used.size,eventCount:events.length,streamSha256:stream.digest('hex'),threadSha256:sha(thread),...skillLoadProjection(task,expected,receipts),receipts};
}
const blocked=x=>['other-command','other-tool','other-write'].includes(x.kind)||x.toolError||(x.kind==='broker-witness-command'&&(!x.witness||x.witness.provider!=='codex'||x.exitCode!==x.witness.exitCode));
function codexChronology(extracted){
 return extracted?.provider==='codex'&&extracted.source==='runner-task-native-stdout'&&extracted.hostLedgerComplete===true&&
  Array.isArray(extracted.receipts)&&!extracted.receipts.some(blocked);
}
export function verifyCodexRedGreen(extracted,pins={}){
 if(extracted?.skillLoadProven===false)return {proven:false,reason:'selected skill was not read from exact pinned bytes before first repository action'};
 if(!codexChronology(extracted))return {proven:false,reason:'missing exact Codex host witness or opaque native operation'};
 return verifyNativeRedGreen(extracted,pins);
}
export function verifyCodexRecoveryRed(extracted,pins={}){
 if(extracted?.skillLoadProven===false)return {proven:false,reason:'selected skill was not read from exact pinned bytes before first repository action'};
 if(!codexChronology(extracted))return {proven:false,reason:'missing exact Codex host witness or opaque native operation'};
 return verifyNativeRecoveryRed(extracted,pins);
}
