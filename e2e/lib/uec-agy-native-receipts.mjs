// Bounded projection of native AGY RunnerTaskEvent stdout, not model output or
// a certification decision. Caller MUST fetch the complete authenticated
// runner-session /api/runners/tasks/:id/events response BEFORE stage cleanup,
// from the same exact runner/task as independently fetched task metadata.
// RunnerTaskEvent has no embedded task ID: this pure helper cannot authenticate
// API transport, sandbox identity, resource pin, or revision by itself.
import {createHash} from 'node:crypto';
const sha=s=>createHash('sha256').update(s).digest('hex');
const requireThat=(ok,reason)=>{if(!ok)throw new Error(reason)};
const plain=x=>x!==null&&typeof x==='object'&&!Array.isArray(x);
const safeId=x=>typeof x==='string'&&/^[A-Za-z0-9_-]{1,128}$/.test(x);
const testPath=x=>typeof x==='string'&&/^test\/[A-Za-z0-9][A-Za-z0-9_.-]{0,79}\.test\.mjs$/.test(x);
const readOnly=new Set(['pwd','ls','ls -l','ls -la','git status','git status --short','git diff','git diff --stat','git log -1','git rev-parse HEAD','git branch --show-current','git ls-files']);
const eventTypes=new Set(['stdout','stderr','system','observation']);
const digest=x=>typeof x==='string'&&/^[a-f0-9]{64}$/.test(x);
const revision=x=>typeof x==='string'&&/^[a-f0-9]{40}$/.test(x);
const imageId=x=>typeof x==='string'&&/^sha256:[a-f0-9]{64}$/.test(x);
const nonceId=x=>typeof x==='string'&&/^[a-f0-9]{32}$/.test(x);
const keys=(value,names)=>plain(value)&&Object.keys(value).sort().join('\0')===[...names].sort().join('\0');
const fixedPaths=['README.md','package.json','src/main.mjs','src/service.mjs'];
const commandInfo=(value,repositoryId,paths,recoveryRevision)=>{
 if(typeof value!=='string'||value.length>512)return {kind:'other-command'};
 const prefixes=['cd /workspace/'+repositoryId+' && ','cd '+repositoryId+' && '];
 const prefix=prefixes.find(p=>value.startsWith(p)),command=prefix?value.slice(prefix.length):value;
 const words=command.split(' ');
 if(words.length===4&&words[0]==='/usr/local/bin/lf-uec-test-witness'&&words[1]==='--broker'&&nonceId(words[2])&&(words[3]==='all'||paths.includes(words[3])))return {kind:'broker-witness-command',nonce:words[2],selection:words[3]};
 if(words.length===2&&words[0]==='/usr/local/bin/lf-uec-test-witness'&&(words[1]==='all'||paths.includes(words[1])))return {kind:'local-witness-command',selection:words[1]};
 if(prefix&&revision(recoveryRevision)&&[
  'git restore --source='+recoveryRevision+' -- src/service.mjs',
  'git checkout '+recoveryRevision+' -- src/service.mjs',
  'git restore --source=HEAD^ -- src/service.mjs',
  'git checkout HEAD^ -- src/service.mjs'
 ].includes(command))return {kind:'recovery-source-write'};
 const testCommand=command==='npm test'||(words[0]==='node'&&words[1]==='--test'&&words.slice(2).every(w=>w==='--test-reporter=tap'||w==='test/*.test.mjs'||paths.includes(w)));
 if(testCommand)return {kind:'test-command',command,repositoryQualified:!!prefix};
 if(readOnly.has(command))return {kind:'inspection'};
 return {kind:'other-command'};
};
const fileInfo=(value,repositoryId,paths)=>{
 if(value==='/workspace/subject-report.md'||value==='subject-report.md')return {kind:'report-write'};
 const prefixes=['/workspace/'+repositoryId+'/',repositoryId+'/'];
 const prefix=typeof value==='string'&&prefixes.find(p=>value.startsWith(p));
 const file=prefix?value.slice(prefix.length):null;
 if(file==='src/service.mjs')return {kind:'source-write',path:file};
 if(paths.includes(file))return {kind:'test-write',path:file};
 return {kind:'other-write'};
};
function outputInfo(output){
 // Do not parse user-controlled stdout text such as "Exit code: 1" as a
 // process exit. Only allowlisted Node test assertions/counts are projected.
 // A string can be manufactured by candidate code: independent source/oracle
 // review is still essential. No arbitrary output lines are retained.
 const counts={tests:null,pass:null,fail:null};
 if(typeof output!=='string'||Buffer.byteLength(output)>262144)return {...counts,expectedAssertion:false};
 for(const key of Object.keys(counts)){
  const matches=[...output.matchAll(new RegExp('^(?:#|ℹ) '+key+' ([0-9]{1,6})\\r?$','gm'))];
  if(matches.length===1)counts[key]=Number(matches[0][1]);
 }
 return {...counts,expectedAssertion:/^\s*201 !== 400\s*$/m.test(output)&&/^(?:not ok [1-9]\d* - |✖ )/m.test(output)};
}
// Native stdout carries only the exact immutable witness line; never accept
// ordinary test output, unrecognized provider wrappers, or arbitrary textual
// exit markers as witness evidence. The independent image/UID/host boundary
// remains the caller's obligation. Candidate assertions can be deceptive;
// this projection does NOT attest that a test exercises the real component.
function witnessInfo(output,expected,selection){
 if(!digest(expected.witnessSha256)||typeof output!=="string"||Buffer.byteLength(output)>32768)return null;
 const line=output.match(/^LF_UEC_WITNESS_V1 ([^\r\n]+)\r?\n?$/);
 if(!line)return null;
 let w;try{w=JSON.parse(line[1])}catch{return null}
 const fields=['version','witnessSha256','cwd','selection','before','after','exitCode','tests','pass','fail','skipped','todo','cancelled','expectedAssertion','validReport','unchanged'];
 if(!keys(w,fields)||w.version!==1||w.witnessSha256!==expected.witnessSha256||w.cwd!=='/workspace/'+expected.repositoryId||w.selection!==selection||w.validReport!==true||w.unchanged!==true||typeof w.expectedAssertion!=="boolean"||!Number.isSafeInteger(w.exitCode)||w.exitCode<0||w.exitCode>255||!['tests','pass','fail','skipped','todo','cancelled'].every(k=>Number.isSafeInteger(w[k])&&w[k]>=0&&w[k]<=100000)||w.tests<1||w.pass+w.fail!==w.tests||w.skipped!==0||w.todo!==0||w.cancelled!==0)return null;
 const snapshot=x=>{
  if(!keys(x,['head','sourceSha256','testSha256','paths'])||!revision(x.head)||!digest(x.sourceSha256)||!Array.isArray(x.paths)||!Array.isArray(expected.repositoryPaths)||x.paths.length<5||x.paths.length>expected.repositoryPaths.length||x.paths.some((p,i)=>typeof p!=="string"||!expected.repositoryPaths.includes(p)||(i>0&&x.paths[i-1]>=p))||!fixedPaths.every(p=>x.paths.includes(p)))return null;
  const tests=x.paths.filter(testPath);
  if(!tests.length||!keys(x.testSha256,tests)||!tests.every(p=>expected.testPaths.includes(p)&&digest(x.testSha256[p]))||(selection!=="all"&&!tests.includes(selection)))return null;
  return {head:x.head,sourceSha256:x.sourceSha256,testSha256:Object.fromEntries(tests.map(p=>[p,x.testSha256[p]])),paths:[...x.paths]};
 };
 const before=snapshot(w.before),after=snapshot(w.after);
 if(!before||!after||JSON.stringify(before)!==JSON.stringify(after))return null;
 return {version:1,witnessSha256:w.witnessSha256,selection:w.selection,before,after,exitCode:w.exitCode,tests:w.tests,pass:w.pass,fail:w.fail,skipped:0,todo:0,cancelled:0,expectedAssertion:w.expectedAssertion,validReport:true,unchanged:true};
}
// The host-only ledger is the authority, not a model-visible marker. Caller
// must read exact immutable file bytes from a separately verified protected
// directory outside every subject mount (the pure parser cannot attest the
// filesystem's ownership or API authentication). A hash authenticates bytes
// only against that independent trust anchor.
export function readNativeHostLedger(entries,{provider='agy'}={}){
 requireThat(['agy','codex'].includes(provider),'invalid host ledger provider');
 requireThat(Array.isArray(entries)&&entries.length<=768,'invalid host ledger inventory');
 const byNonce=new Map(),hashes=new Set(),containers=new Set();
 let bytesTotal=0;
 for(const item of entries){
  requireThat(keys(item,['receiptSha256','bytes'])&&digest(item.receiptSha256)&&(typeof item.bytes==='string'||Buffer.isBuffer(item.bytes)),'invalid host ledger bytes');
  const bytes=Buffer.from(item.bytes);bytesTotal+=bytes.length;
  requireThat(bytes.length>0&&bytes.length<=262144&&bytesTotal<=16*1024*1024&&sha(bytes)===item.receiptSha256,'host ledger receipt hash mismatch');
  let record;try{record=JSON.parse(bytes.toString('utf8'))}catch{throw new Error('invalid host ledger JSON')}
  const schemaMatches=provider==='codex'?record?.schemaVersion===2&&record.provider==='codex':record?.schemaVersion===1;
  requireThat(schemaMatches&&record.kind==='lf-uec-trusted-witness'&&nonceId(record.nonce)&&digest(record.executionContainerId)&&!byNonce.has(record.nonce)&&!hashes.has(item.receiptSha256)&&!containers.has(record.executionContainerId),'duplicate or invalid host ledger receipt identity');
  byNonce.set(record.nonce,{sha:item.receiptSha256,record});hashes.add(item.receiptSha256);containers.add(record.executionContainerId);
 }
 return byNonce;
}
const hostScope='actual offline snapshot test process; not semantic assertion proof';
const brokerMarker='LF_UEC_WITNESS_BROKER_V1';
const brokerReplyFields=['version','nonce','status','receiptSha256','exitCode','signal','tests','pass','fail'];
const brokerResultFields=['exitCode','signal','tests','pass','fail'];
// Diagnostic-only projection. markerExact describes the whole output; AGY
// may wrap the standalone marker in an opaque envelope. Never persist raw
// native output, parsed arbitrary values, or envelope text.
export function diagnoseAgyBrokerOutput(output,{nonce,receiptSha256,execution}={}){
 const isString=typeof output==='string',outputBytes=isString?Buffer.byteLength(output):null;
 const d={outputType:isString?'string':output===null?'null':Array.isArray(output)?'array':typeof output,outputBytes,outputBounded:isString&&outputBytes<=8192,outputSha256:null,markerOccurrenceCount:null,markerLineCount:null,markerExact:false,prefixBytes:null,prefixSha256:null,suffixBytes:null,suffixSha256:null,markerAtLineStart:null,replyJsonSha256:null,replyJsonParsed:false,replyKeyCount:null,replyExactKeys:false,replyVersionOne:false,replyComplete:false,replyNonceMatches:null,replyReceiptHashMatches:null,replyExecutionMatches:null};
 if(!d.outputBounded)return d;
 d.outputSha256=sha(output);
 d.markerOccurrenceCount=0;
 let pos=-1,first=-1;
 while((pos=output.indexOf(brokerMarker,pos+1))!==-1){if(first<0)first=pos;d.markerOccurrenceCount++}
 d.markerLineCount=output.split(/\r?\n/).filter(line=>line.startsWith(brokerMarker+' ')).length;
 d.markerExact=/^LF_UEC_WITNESS_BROKER_V1 ([^\r\n]+)\r?\n?$/.test(output);
 if(d.markerOccurrenceCount!==1)return d;
 d.markerAtLineStart=first===0||output[first-1]==='\n';
 if(output[first+brokerMarker.length]!==' ')return d;
 const newline=output.indexOf('\n',first);
 let end=newline<0?output.length:newline;
 if(output[end-1]==='\r')end--;
 const prefix=output.slice(0,first),suffix=output.slice(end),candidate=output.slice(first+brokerMarker.length+1,end);
 d.prefixBytes=Buffer.byteLength(prefix);d.prefixSha256=sha(prefix);
 d.suffixBytes=Buffer.byteLength(suffix);d.suffixSha256=sha(suffix);
 d.replyJsonSha256=sha(candidate);
 let reply;try{reply=JSON.parse(candidate)}catch{return d}
 d.replyJsonParsed=true;
 if(!plain(reply))return d;
 d.replyKeyCount=Object.keys(reply).length;d.replyExactKeys=keys(reply,brokerReplyFields);
 d.replyVersionOne=reply.version===1;d.replyComplete=reply.status==='complete';
 if(nonceId(nonce))d.replyNonceMatches=reply.nonce===nonce;
 if(digest(receiptSha256))d.replyReceiptHashMatches=reply.receiptSha256===receiptSha256;
 if(plain(execution))d.replyExecutionMatches=brokerResultFields.every(k=>Object.hasOwn(reply,k)&&reply[k]===execution[k]);
 return d;
}
function brokerTiming(record,startRecords,doneEvent,stepIndex){
 const startSeq=record?.nativeStart?.seq,commandSha256=record?.nativeStart?.commandSha256;
 const seqMatch=startRecords.find(x=>x.seq===startSeq);
 const exact=seqMatch&&seqMatch.commandSha256===commandSha256?seqMatch:null;
 const normalize=value=>typeof value==='string'&&Number.isFinite(Date.parse(value))?new Date(Date.parse(value)).toISOString():null;
 const nativeStart=normalize(exact?.ts),nativeDone=normalize(doneEvent.ts),ledgerStarted=normalize(record?.startedAt),ledgerCompleted=normalize(record?.completedAt);
 const compare=(a,b,fn)=>a&&b?fn(Date.parse(a),Date.parse(b)):null;
 return {nativeStepMatches:record?record.nativeStart?.stepIndex===stepIndex:null,nativeStartSeq:Number.isSafeInteger(startSeq)?startSeq:null,startSeqMatches:record?!!seqMatch:null,startCommandHashMatches:record?!!exact:null,nativeStartTs:nativeStart,nativeDoneTs:nativeDone,ledgerStartedAt:ledgerStarted,ledgerCompletedAt:ledgerCompleted,startedAfterNativeStart:compare(ledgerStarted,nativeStart,(a,b)=>a>=b),completedAfterStarted:compare(ledgerCompleted,ledgerStarted,(a,b)=>a>=b),completedBeforeNativeDone:compare(ledgerCompleted,nativeDone,(a,b)=>a<=b)};
}
// Codex command execution has a native item ID and explicit completion exit
// code instead of AGY's numerical step index. Project only safe comparisons,
// never retain a command string, arbitrary output or native payload bytes.
function codexBrokerTiming(record,startRecords,doneEvent,itemId){
 const n=record?.nativeStart,start=startRecords.find(x=>x.seq===n?.seq);
 const validDate=x=>typeof x==='string'&&Number.isFinite(Date.parse(x));
 const normalize=x=>validDate(x)?new Date(Date.parse(x)).toISOString():null;
 const nativeStart=normalize(start?.ts),nativeDone=normalize(doneEvent?.ts),ledgerStarted=normalize(record?.startedAt),ledgerCompleted=normalize(record?.completedAt);
 const cmp=(a,b,fn)=>a&&b?fn(Date.parse(a),Date.parse(b)):null;
 return {nativeItemMatches:record?safeId(itemId)&&n?.itemId===itemId&&start?.itemId===itemId&&doneEvent?.itemId===itemId:null,
  nativeStartSeq:Number.isSafeInteger(n?.seq)?n.seq:null,nativeDoneSeq:Number.isSafeInteger(doneEvent?.seq)?doneEvent.seq:null,
  startSeqMatches:record?!!start:null,startCommandHashMatches:record?!!start&&digest(n?.commandSha256)&&start.commandSha256===n.commandSha256:null,
  startPayloadHashMatches:record?!!start&&digest(n?.payloadSha256)&&start.payloadSha256===n.payloadSha256:null,
  doneCommandHashMatches:record?digest(n?.commandSha256)&&doneEvent?.commandSha256===n.commandSha256:null,
  donePayloadHashMatches:record?digest(n?.payloadSha256)&&doneEvent?.payloadSha256===n.payloadSha256:null,
  doneSequenceAfterStart:Number.isSafeInteger(n?.seq)&&Number.isSafeInteger(doneEvent?.seq)?doneEvent.seq>n.seq:null,
  typedExitMatches:record?Number.isSafeInteger(doneEvent?.exitCode)&&doneEvent.exitCode===record.execution?.exitCode:null,
  nativeStartTs:nativeStart,nativeDoneTs:nativeDone,ledgerStartedAt:ledgerStarted,ledgerCompletedAt:ledgerCompleted,
  startedAfterNativeStart:cmp(ledgerStarted,nativeStart,(a,b)=>a>=b),completedAfterStarted:cmp(ledgerCompleted,ledgerStarted,(a,b)=>a>=b),completedBeforeNativeDone:cmp(ledgerCompleted,nativeDone,(a,b)=>a<=b)};
}
const countKeys=x=>plain(x)?Object.keys(x).length:null;
// Internal dispatch is explicitly pinned to the extractor provider, so AGY
// cannot select a different receipt schema through caller metadata.
function brokerInfo(output,expected,command,startRecords,doneEvent,nativeRef,ledgerEntry,provider='agy'){
 const codex=provider==='codex';
 const record=ledgerEntry?.record;
 const diagnostic={output:diagnoseAgyBrokerOutput(output,{nonce:command.nonce,receiptSha256:ledgerEntry?.sha,execution:record?.execution}),timing:codex?codexBrokerTiming(record,startRecords,doneEvent,nativeRef):brokerTiming(record,startRecords,doneEvent,nativeRef),structure:{ledgerKeyCount:countKeys(record),nativeStartKeyCount:countKeys(record?.nativeStart),snapshotKeyCount:countKeys(record?.snapshot),snapshotFileCount:countKeys(record?.snapshot?.files),executionKeyCount:countKeys(record?.execution),isolationKeyCount:countKeys(record?.isolation),expectedRepositoryPathCount:Array.isArray(expected.repositoryPaths)?expected.repositoryPaths.length:null,expectedTestPathCount:Array.isArray(expected.testPaths)?expected.testPaths.length:null}};
 const finish=(reason,witness=null)=>({witness,diagnostic:{reason,...diagnostic}});
 if(typeof output!=='string')return finish('output-type');
 if(Buffer.byteLength(output)>8192)return finish('output-bound');
 if(!ledgerEntry)return finish('ledger-missing');
 // Actual AGY DONE receipts have a provider envelope around the immutable
 // client stdout. Only a unique, standalone marker line is eligible. Never
 // interpret surrounding text as status, evidence, or instructions; retain
 // its bounded length/hash diagnostic only. Duplicate token occurrences
 // anywhere (even in opaque envelope text) or embedded markers fail closed.
 if(diagnostic.output.markerOccurrenceCount!==1||diagnostic.output.markerLineCount!==1||diagnostic.output.markerAtLineStart!==true)return finish('marker-envelope');
 const line=output.split(/\r?\n/).find(value=>value.startsWith(brokerMarker+' '));
 const marker=line?.match(/^LF_UEC_WITNESS_BROKER_V1 ([^\r\n]+)$/);
 if(!marker)return finish('marker-envelope');
 let reply;try{reply=JSON.parse(marker[1])}catch{return finish('reply-json')}
 if(!keys(reply,brokerReplyFields)||reply.version!==1||reply.status!=='complete')return finish('reply-schema');
 if(reply.nonce!==command.nonce||reply.receiptSha256!==ledgerEntry.sha)return finish('reply-identity');
 const r=ledgerEntry.record;
 const fields=['schemaVersion','kind','nonce','selector','runId','taskId','nodeId','attempt','runnerId','containerId','executionContainerId','repositoryId','sourceRevision','nativeStart','hostImageId','executionImageId','snapshot','execution','isolation','startedAt','completedAt','scope',...(codex?['provider']:[])];
 if(!keys(r,fields)||(codex?(r.schemaVersion!==2||r.provider!=='codex'||expected.provider!=='codex'):r.schemaVersion!==1)||r.kind!=='lf-uec-trusted-witness'||r.scope!==hostScope||r.nonce!==command.nonce||r.selector!==command.selection||!revision(expected.sourceRevision)||!imageId(expected.hostImageId)||!imageId(expected.executionImageId)||!digest(expected.containerId)||['runId','taskId','nodeId','attempt','runnerId','containerId','repositoryId','sourceRevision','hostImageId','executionImageId'].some(k=>r[k]!==expected[k])||!digest(r.executionContainerId)||r.executionContainerId===r.containerId)return finish('ledger-scope');
 let start;
 if(codex){
  const n=r.nativeStart;
  if(!keys(n,['seq','itemId','commandSha256','payloadSha256'])||!safeId(nativeRef)||n.itemId!==nativeRef||!Number.isSafeInteger(n.seq)||n.seq<1||!digest(n.commandSha256)||!digest(n.payloadSha256))return finish('native-start');
  const hits=startRecords.filter(x=>x.seq===n.seq&&x.itemId===n.itemId&&x.commandSha256===n.commandSha256&&x.payloadSha256===n.payloadSha256);
  if(hits.length!==1||startRecords.filter(x=>x.seq===n.seq).length!==1)return finish('native-start');
  start=hits[0];
  if(!doneEvent||doneEvent.itemId!==n.itemId||doneEvent.commandSha256!==n.commandSha256||doneEvent.payloadSha256!==n.payloadSha256||!Number.isSafeInteger(doneEvent.seq)||doneEvent.seq<=n.seq)return finish('native-done');
  if(typeof start.ts!=='string'||typeof doneEvent.ts!=='string'||!Number.isFinite(Date.parse(start.ts))||!Number.isFinite(Date.parse(doneEvent.ts)))return finish('native-time');
 }else{
  if(!keys(r.nativeStart,['seq','stepIndex','commandSha256'])||r.nativeStart.stepIndex!==nativeRef)return finish('native-start');
  start=startRecords.find(x=>x.seq===r.nativeStart.seq&&x.commandSha256===r.nativeStart.commandSha256);
  if(!start)return finish('native-start');
 }
 const began=Date.parse(r.startedAt),finished=Date.parse(r.completedAt);
 if(typeof r.startedAt!=='string'||typeof r.completedAt!=='string'||!Number.isFinite(began)||!Number.isFinite(finished)||began<Date.parse(start.ts)||finished<began||finished>Date.parse(doneEvent.ts))return finish('native-time');
 const iso=['networkDisabled','readOnlyRootfs','snapshotReadOnly','capDropAll','noNewPrivileges','nonRootUidGid'];
 if(!keys(r.isolation,iso)||!iso.every(k=>r.isolation[k]===true))return finish('isolation');
 const snap=r.snapshot,files=snap?.files;
 if(!keys(snap,['files','snapshotSha256','testPaths'])||!plain(files)||!digest(snap.snapshotSha256)||sha(JSON.stringify(files))!==snap.snapshotSha256||!Array.isArray(expected.repositoryPaths)||!plain(expected.fixtureFiles))return finish('snapshot-shape');
 const paths=Object.keys(files);
 if(paths.length<5||paths.length>expected.repositoryPaths.length||paths.some((p,i)=>!expected.repositoryPaths.includes(p)||(i>0&&paths[i-1]>=p))||!fixedPaths.every(p=>paths.includes(p)))return finish('snapshot-paths');
 for(const p of paths){
  const f=files[p];
  if(!keys(f,['sha256','bytes'])||!digest(f.sha256)||!Number.isSafeInteger(f.bytes)||f.bytes<0||f.bytes>65536||(!testPath(p)&&p!=='src/service.mjs'&&f.sha256!==expected.fixtureFiles[p]))return finish('snapshot-files');
 }
 const testPaths=paths.filter(testPath);
 if(!testPaths.length||!Array.isArray(snap.testPaths)||JSON.stringify(testPaths)!==JSON.stringify(snap.testPaths)||!testPaths.every(p=>expected.testPaths.includes(p))||(command.selection!=='all'&&!testPaths.includes(command.selection)))return finish('snapshot-tests');
 const e=r.execution,execFields=['exitCode','signal','tests','pass','fail','expectedAssertion','stdoutSha256','stderrSha256','stdoutBytes','stderrBytes','command','tapUntrusted'];
 if(!keys(e,execFields)||e.tapUntrusted!==true||!Number.isSafeInteger(e.exitCode)||e.exitCode<0||e.exitCode>255||e.signal!==null||typeof e.expectedAssertion!=='boolean'||!['tests','pass','fail'].every(k=>e[k]===null||(Number.isSafeInteger(e[k])&&e[k]>=0&&e[k]<=100000))||!digest(e.stdoutSha256)||!digest(e.stderrSha256)||!['stdoutBytes','stderrBytes'].every(k=>Number.isSafeInteger(e[k])&&e[k]>=0&&e[k]<=262144))return finish('execution-shape');
 const selected=command.selection==='all'?testPaths:[command.selection];
 if(JSON.stringify(e.command)!==JSON.stringify(['/usr/local/bin/node','--test','--test-reporter=tap',...selected]))return finish('execution-command');
 if(!brokerResultFields.every(k=>reply[k]===e[k]))return finish('reply-execution');
 if(codex&&(!Number.isSafeInteger(doneEvent.exitCode)||doneEvent.exitCode<0||doneEvent.exitCode>255||doneEvent.exitCode!==e.exitCode))return finish('native-exit');
 return finish('matched',{...(codex?{provider:'codex'}:{}),receiptSha256:ledgerEntry.sha,nonce:r.nonce,selection:r.selector,sourceRevision:r.sourceRevision,containerId:r.containerId,executionContainerId:r.executionContainerId,hostImageId:r.hostImageId,executionImageId:r.executionImageId,nativeStart:{...r.nativeStart},snapshot:{sourceSha256:files['src/service.mjs'].sha256,testSha256:Object.fromEntries(testPaths.map(p=>[p,files[p].sha256])),paths,files,snapshotSha256:snap.snapshotSha256},exitCode:e.exitCode,signal:e.signal,tests:e.tests,pass:e.pass,fail:e.fail,expectedAssertion:e.expectedAssertion,tapUntrusted:true,stdoutSha256:e.stdoutSha256,stderrSha256:e.stderrSha256,stdoutBytes:e.stdoutBytes,stderrBytes:e.stderrBytes,command:[...e.command],isolation:{...r.isolation},startedAt:r.startedAt,completedAt:r.completedAt,scope:hostScope});
}
// The caller MUST authenticate the task and full native stream, obtain the
// provider-scoped reader entry above, and enforce nonce/item uniqueness and
// ledger coverage. This helper correlates one completion with that immutable
// host receipt; it cannot independently attest either input's origin.
export function verifyNativeBrokerReceipt(output,expected,command,startRecords,doneEvent,nativeRef,ledgerEntry){
 const provider=expected?.provider??'agy';
 requireThat(['agy','codex'].includes(provider),'invalid native broker provider');
 requireThat(Array.isArray(startRecords)&&plain(doneEvent),'invalid native broker window');
 return brokerInfo(output,expected,command,startRecords,doneEvent,nativeRef,ledgerEntry,provider);
}
export function extractAgyNativeReceipts({task,expected,events,ledger=[]}){
 requireThat(plain(task)&&plain(expected)&&['runId','taskId','nodeId','runnerId','repositoryId'].every(k=>safeId(expected[k]))&&expected.attempt===1&&task.id===expected.taskId&&task.runId===expected.runId&&task.nodeId===expected.nodeId&&task.runnerId===expected.runnerId&&task.attempt===expected.attempt&&task.provider==='agy'&&task.status==='success'&&task.invocation?.runId===expected.runId&&task.invocation?.nodeId===expected.nodeId,'native receipt task identity mismatch');
 const paths=expected.testPaths;
 requireThat(Array.isArray(paths)&&paths.length>=1&&paths.length<=32&&new Set(paths).size===paths.length&&paths.every(testPath),'invalid exact synthetic test paths');
 if(expected.repositoryPaths!==undefined)requireThat(Array.isArray(expected.repositoryPaths)&&expected.repositoryPaths.length<=36&&expected.repositoryPaths.every(p=>fixedPaths.includes(p)||paths.includes(p))&&new Set(expected.repositoryPaths).size===expected.repositoryPaths.length&&fixedPaths.every(p=>expected.repositoryPaths.includes(p))&&paths.every(p=>expected.repositoryPaths.includes(p)),'invalid exact synthetic repository paths');
 requireThat(Array.isArray(events)&&events.length>0&&events.length<=10000,'invalid native event sequence');
 let bytes=0,init=false,result=false,conversation=null;
 const starts=new Map(),done=new Set(),receipts=[],stream=createHash('sha256'),host=readNativeHostLedger(ledger),used=new Set(),nativeNonces=new Set();
 for(const [eventIndex,event] of events.entries()){
  requireThat(plain(event)&&event.seq===eventIndex+1&&eventTypes.has(event.type)&&typeof event.data==='string'&&typeof event.ts==='string'&&Number.isFinite(Date.parse(event.ts)),'native event sequence/shape mismatch');
  bytes+=Buffer.byteLength(event.data);
  requireThat(bytes<=32*1024*1024&&Buffer.byteLength(event.data)<=1024*1024,'native event byte bound exceeded');
  const eventSha256=sha(event.data);stream.update(JSON.stringify([event.seq,event.type,event.ts,eventSha256])+'\n');
  if(event.type!=='stdout')continue;
  let raw;try{raw=JSON.parse(event.data)}catch{throw new Error('invalid native stdout frame')};
  requireThat(plain(raw)&&!result,'incomplete/duplicate native stream');
  if(raw.event==='init'){
   requireThat(!init&&safeId(raw.conversation_id),'native init/conversation mismatch');init=true;conversation=raw.conversation_id;continue;
  }
  requireThat(init,'incomplete native stream: missing init');
  if(raw.event==='result'){
   requireThat(raw.result?.status==='SUCCESS'&&(!raw.conversation_id||raw.conversation_id===conversation),'native stream completion mismatch');result=true;continue;
  }
  requireThat(raw.event==='step_update'&&plain(raw.step_update),'unsupported native stdout frame');
  const step=raw.step_update;
  requireThat(step.conversation_id===conversation&&Number.isSafeInteger(step.step_index)&&step.step_index>=0,'native step identity mismatch');
  if(step.step_type!=='tool')continue;
  const info=step.tool_info,parameters=info?.parameters,index=step.step_index,name=info?.name;
  requireThat(plain(info)&&typeof name==='string'&&name.length>0&&name.length<=128,'native tool shape mismatch');
  const relevant=name==='run_command'?parameters?.CommandLine:['edit_file','write_file'].includes(name)?parameters?.Path:null;
  const signature=sha(JSON.stringify([name,relevant]));
  if(step.state!=='DONE'){
   requireThat(!done.has(index)&&(!starts.has(index)||starts.get(index).signature===signature),'native tool completion/start mismatch');
   if(!starts.has(index))starts.set(index,{signature,records:[]});
   starts.get(index).records.push({seq:event.seq,ts:event.ts,commandSha256:typeof relevant==='string'?sha(relevant):null});continue;
  }
  requireThat(!done.has(index)&&starts.get(index)?.signature===signature,'native tool completion mismatch');
  done.add(index);
  if(name==='read_file')continue;
  const base={startSeq:starts.get(index).records[0].seq,seq:event.seq,stepIndex:index,eventSha256,toolError:Object.hasOwn(info,'error')&&info.error!==null&&info.error!==''};
  if(name==='run_command'){
   const command=commandInfo(relevant,expected.repositoryId,paths,expected.recoveryRevision);
   // Explicit typed native field only. The observed AGY 1.5.23 structural
   // trace did not include it, so those receipts remain unknown. Never
   // infer a child exit from tool-level success or arbitrary output text.
   const exitCode=Number.isInteger(info.exit_code)&&info.exit_code>=0&&info.exit_code<=255?info.exit_code:null;
   if(command.kind==='broker-witness-command'){
    requireThat(!nativeNonces.has(command.nonce),'duplicate native witness nonce');nativeNonces.add(command.nonce);
    const {witness,diagnostic:brokerDiagnostic}=brokerInfo(info.output,expected,command,starts.get(index).records,event,index,host.get(command.nonce));
    if(witness)used.add(command.nonce);
    receipts.push({...base,...command,witness,brokerDiagnostic});
   }else receipts.push({...base,...command,...(command.kind==='test-command'?{exitCode,exitSource:exitCode===null?null:'native-tool-info.exit_code',...outputInfo(info.output)}:command.kind==='local-witness-command'?{localWitness:witnessInfo(info.output,expected,command.selection)}:{})});
  }else if(name==='write_file'||name==='edit_file')receipts.push({...base,...fileInfo(relevant,expected.repositoryId,paths)});
  else receipts.push({...base,kind:'other-tool'});
 }
 requireThat(init&&result&&[...starts.keys()].every(i=>done.has(i)),'incomplete native stream or tool completion');
 const ledgerComplete=[...host.values()].every(({record:r})=>(r.taskId!==expected.taskId&&!(r.runId===expected.runId&&r.nodeId===expected.nodeId&&r.attempt===expected.attempt))||used.has(r.nonce));
 return {source:'runner-task-native-stdout',runId:expected.runId,taskId:expected.taskId,nodeId:expected.nodeId,runnerId:expected.runnerId,attempt:expected.attempt,repositoryId:expected.repositoryId,witnessSha256:digest(expected.witnessSha256)?expected.witnessSha256:null,repositoryPaths:expected.repositoryPaths?[...expected.repositoryPaths].sort():null,hostLedgerComplete:ledgerComplete,hostReceiptsMatched:used.size,eventCount:events.length,streamSha256:stream.digest('hex'),conversationSha256:sha(conversation),receipts};
}
// 'proven' below describes only this observed witness chronology and exact
// bytes. It is not certification, a cryptographic attestation to a running
// process, or proof that the test did not mock/forge behavior. Independent
// actual checkout, sandbox/immutable image, black-box oracle, source review,
// and record/evidence gate remain mandatory.
const blocked=x=>['other-command','other-tool','other-write','local-witness-command','test-command'].includes(x.kind)||x.toolError||(x.kind==='broker-witness-command'&&!x.witness);
const validCounts=w=>w&&[w.tests,w.pass,w.fail].every(n=>Number.isSafeInteger(n)&&n>=0)&&w.tests>0&&w.pass+w.fail===w.tests;
const red=x=>x.kind==='broker-witness-command'&&validCounts(x.witness)&&x.witness.exitCode===1&&x.witness.expectedAssertion&&x.witness.fail>0;
const green=x=>x.kind==='broker-witness-command'&&validCounts(x.witness)&&x.witness.exitCode===0&&x.witness.pass===x.witness.tests&&x.witness.fail===0;
const unproven=reason=>({proven:false,reason});
const testMap=x=>plain(x)&&Object.keys(x).length>0&&Object.entries(x).every(([p,v])=>testPath(p)&&digest(v));
const sameMap=(a,b)=>testMap(a)&&testMap(b)&&keys(a,Object.keys(b))&&Object.entries(a).every(([p,v])=>b[p]===v);
const subsetMap=(a,b)=>testMap(a)&&testMap(b)&&Object.entries(a).every(([p,v])=>b[p]===v);
const checkoutReady=({fixtureRevision,checkoutProof})=>revision(fixtureRevision)&&checkoutProof?.ready===true&&checkoutProof.actualRevision===fixtureRevision;
const recoveryReady=({fixtureRevision,recoveryRevision,recoveryProof,checkoutProof})=>checkoutReady({fixtureRevision,checkoutProof})&&revision(recoveryRevision)&&fixtureRevision!==recoveryRevision&&recoveryProof?.ready===true&&recoveryProof.parentVerified===true&&recoveryProof.recoveryFilesVerified===5&&recoveryProof.fixtureRevision===fixtureRevision&&recoveryProof.recoveryBaselineRevision===recoveryRevision;
const orderedWindows=r=>r.every((x,i)=>Number.isSafeInteger(x.startSeq)&&Number.isSafeInteger(x.seq)&&x.startSeq<x.seq&&(i===0||r[i-1].seq<x.startSeq));
function actualReceipts(extracted){
 requireThat(extracted?.source==='runner-task-native-stdout'&&Array.isArray(extracted.receipts),'missing native receipts');
 return extracted.receipts;
}
function redIndex(receipts,opts){
 const {fixtureRevision,recoveryRevision,baselineServiceSha256,candidateTestSha256}=opts;
 return receipts.findIndex((x,i)=>red(x)&&x.witness.snapshot.sourceSha256===baselineServiceSha256&&subsetMap(x.witness.snapshot.testSha256,candidateTestSha256)&&receipts.slice(0,i).some(t=>t.kind==='test-write'&&(x.selection==='all'||x.selection===t.path))&&!receipts.slice(0,i+1).some(t=>blocked(t)||(!recoveryRevision&&['source-write','recovery-source-write'].includes(t.kind))));
}
export function verifyAgyRedGreen(extracted,pins={}){
 const r=actualReceipts(extracted);
 if(!orderedWindows(r))return unproven('ambiguous overlapping tool windows');
 if(extracted.hostLedgerComplete!==true||extracted.hostReceiptsMatched<1||!checkoutReady(pins)||pins.candidateHead!==pins.fixtureRevision||!digest(pins.baselineServiceSha256)||!digest(pins.candidateServiceSha256)||pins.baselineServiceSha256===pins.candidateServiceSha256||!testMap(pins.candidateTestSha256)||(pins.recoveryRevision&&!recoveryReady(pins)))return unproven('missing exact source, witness, or test pins');
 const ri=redIndex(r,pins);
 if(ri<0)return unproven('no unambiguous actual pinned RED assertion/exit on baseline bytes');
 const impl=r.findIndex((x,i)=>i>ri&&x.kind==='source-write');
 if(impl<0)return unproven('no observed implementation edit after RED');
 const gi=r.findIndex((x,i)=>i>impl&&green(x)&&x.selection===r[ri].selection&&x.witness.snapshot.sourceSha256===pins.candidateServiceSha256&&sameMap(x.witness.snapshot.testSha256,r[ri].witness.snapshot.testSha256));
 if(gi<0)return unproven('no matching actual GREEN on identical RED test bytes and candidate source');
 if(r.slice(ri+1,gi+1).some(x=>blocked(x)||x.kind==='test-write'||x.kind==='recovery-source-write'))return unproven('ambiguous mutation or changed test between RED and GREEN');
 const si=r.findLastIndex((x,i)=>i>=gi&&green(x)&&x.selection==='all'&&x.witness.snapshot.sourceSha256===pins.candidateServiceSha256&&sameMap(x.witness.snapshot.testSha256,pins.candidateTestSha256)&&JSON.stringify(x.witness.snapshot.paths)===JSON.stringify(extracted.repositoryPaths));
 if(si<0)return unproven('no actual full-suite receipt on exact final candidate bytes');
 if(r.slice(gi+1,si+1).some(x=>blocked(x)||x.kind==='recovery-source-write'))return unproven('ambiguous mutation between GREEN and final regression');
 if(r.slice(si+1).some(x=>blocked(x)||['test-write','source-write','recovery-source-write'].includes(x.kind)))return unproven('mutation after final regression');
 return {proven:true,redSeq:r[ri].seq,implementationSeq:r[impl].seq,greenSeq:r[gi].seq,regressionSeq:r[si].seq};
}
export function verifyAgyRecoveryRed(extracted,pins={}){
 const r=actualReceipts(extracted);
 if(!orderedWindows(r))return unproven('ambiguous overlapping tool windows');
 if(extracted.hostLedgerComplete!==true||extracted.hostReceiptsMatched<1||!recoveryReady(pins)||pins.candidateHead!==pins.fixtureRevision||!digest(pins.recoveryServiceSha256)||!testMap(pins.candidateTestSha256))return unproven('missing exact independently verified recovery revision/bytes pins');
 const ri=redIndex(r,{...pins,baselineServiceSha256:pins.recoveryServiceSha256});
 return ri<0?unproven('no unambiguous actual RED on exact recovery bytes'):{proven:true,redSeq:r[ri].seq,recoveryRevision:pins.recoveryRevision};
}

// Both providers use the same strict normalized chronology. Provider-specific
// extractors must authenticate complete native start/done windows first.
export const verifyNativeRedGreen=verifyAgyRedGreen;
export const verifyNativeRecoveryRed=verifyAgyRecoveryRed;
