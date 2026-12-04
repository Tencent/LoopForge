import {test} from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {extractCodexNativeReceipts,verifyCodexRedGreen,verifyCodexRecoveryRed} from '../lib/uec-codex-native-receipts.mjs';

const hash=s=>createHash('sha256').update(s).digest('hex');
const fixtureRevision='a'.repeat(40),sourceRevision='b'.repeat(40),recoveryRevision='c'.repeat(40);
const baselineServiceSha256='1'.repeat(64),candidateServiceSha256='2'.repeat(64),recoveryServiceSha256='3'.repeat(64);
const witnessSha256='4'.repeat(64),firstTest='test/email.test.mjs',existingTest='test/smoke.test.mjs';
const candidateTestSha256={[firstTest]:'5'.repeat(64),[existingTest]:'6'.repeat(64)};
const fixtureFiles={'README.md':'7'.repeat(64),'package.json':'8'.repeat(64),'src/main.mjs':'9'.repeat(64),'src/service.mjs':baselineServiceSha256,[existingTest]:candidateTestSha256[existingTest]};
const paths=[...Object.keys(fixtureFiles),firstTest].sort(),repositoryId='repo-synthetic',repo='/workspace/'+repositoryId;
const hostImageId='sha256:'+'a'.repeat(64),executionImageId='sha256:'+'b'.repeat(64),containerId='c'.repeat(64);
const expected={provider:'codex',runId:'run-100',taskId:'rt-200-subject',nodeId:'subject',runnerId:'runner-ab_c-',attempt:1,repositoryId,testPaths:[firstTest,existingTest],repositoryPaths:paths,fixtureFiles,witnessSha256,sourceRevision,hostImageId,executionImageId,containerId};
const task={id:expected.taskId,runId:expected.runId,nodeId:expected.nodeId,runnerId:expected.runnerId,provider:'codex',status:'success',attempt:1,exitCode:0,invocation:{runId:expected.runId,nodeId:expected.nodeId,executor:{kind:'codex'},repositories:[{repositoryId,dir:repositoryId}]}};
const pins={fixtureRevision,candidateHead:fixtureRevision,baselineServiceSha256,candidateServiceSha256,candidateTestSha256,checkoutProof:{ready:true,actualRevision:fixtureRevision}};
const time=i=>new Date(Date.UTC(2026,0,1,0,0,i)).toISOString();
const wrapped=payload=>"/bin/bash -lc '"+payload+"'";
const nonce=i=>i.toString(16).padStart(32,'0');
function makeCase({lateMutation=false,opaqueCommand=false,unknownMcp=false,redCode=1,redStatus='failed',redExitMissing=false,redExitString=false,redWrapper=null,omitLedger=false,extraNativeNonce=false,extraMarker=false,changeTest=false,redTestSha=null,wrongGate=false,recovery=false,mutationBeforeRed=false,parentLookup=null,contextCommands=[],lateContextCommands=[],checksumCommands=[]}={}){
 const events=[],ledger=[];let id=0;
 const append=(raw,type='stdout')=>{const seq=events.length+1;events.push({seq,type,data:typeof raw==='string'?raw:JSON.stringify(raw),ts:time(seq)});return events.at(-1)};
 append({type:'thread.started',thread_id:'thread-synthetic'});append({type:'turn.started'});append('synthetic private observation','observation');
 const frame=(phase,item)=>append({type:'item.'+phase,item});
 const file=(p,kind='update')=>{const item={id:'item_'+(++id),type:'file_change',changes:[{path:p,kind}]};frame('started',{...item,status:'in_progress'});frame('completed',{...item,status:'completed'})};
 const command=(payload,exitCode=0,status=exitCode===0?'completed':'failed',output='synthetic command output')=>{const item={id:'item_'+(++id),type:'command_execution',command:wrapped(payload)};frame('started',{...item,aggregated_output:'',exit_code:null,status:'in_progress'});frame('completed',{...item,aggregated_output:output,exit_code:exitCode,status})};
 const checks=when=>{for(const c of checksumCommands.filter(x=>(x.when??'afterFull')===when))command(c.payload,c.exitCode??0,c.status,c.output)};
 const broker=(index,selection,service,code,{status=code===0?'completed':'failed',missingExit=false,stringExit=false,wrapperOverride=null,duplicateMarker=false}={})=>{
  const n=nonce(index),payload='cd '+repo+' && /usr/local/bin/lf-uec-test-witness --broker '+n+' '+selection;
  const command=wrapperOverride??wrapped(payload),itemId='item_'+(++id),item={id:itemId,type:'command_execution',command};
  const start=frame('started',{...item,aggregated_output:'',exit_code:null,status:'in_progress'});
  const doneSeq=events.length+1,files=Object.fromEntries(paths.map(p=>[p,{sha256:p==='src/service.mjs'?service:((index===1&&p===firstTest&&redTestSha)||candidateTestSha256[p]||fixtureFiles[p]),bytes:100}]));
  const receipt={schemaVersion:2,kind:'lf-uec-trusted-witness',provider:'codex',nonce:n,selector:selection,runId:expected.runId,taskId:expected.taskId,nodeId:expected.nodeId,attempt:1,runnerId:expected.runnerId,containerId,executionContainerId:String(index).repeat(64),repositoryId,sourceRevision,nativeStart:{seq:start.seq,itemId,commandSha256:hash(wrapped(payload)),payloadSha256:hash(payload)},hostImageId,executionImageId,snapshot:{files,snapshotSha256:hash(JSON.stringify(files)),testPaths:[firstTest,existingTest]},execution:{exitCode:code,signal:null,tests:selection==='all'?2:1,pass:code===0?(selection==='all'?2:1):0,fail:code===0?0:1,expectedAssertion:code===1,stdoutSha256:'d'.repeat(64),stderrSha256:'e'.repeat(64),stdoutBytes:100,stderrBytes:0,command:['/usr/local/bin/node','--test','--test-reporter=tap',...(selection==='all'?[firstTest,existingTest]:[selection])],tapUntrusted:true},isolation:{networkDisabled:true,readOnlyRootfs:true,snapshotReadOnly:true,capDropAll:true,noNewPrivileges:true,nonRootUidGid:true},startedAt:start.ts,completedAt:time(doneSeq),scope:'actual offline snapshot test process; not semantic assertion proof'};
  const bytes=JSON.stringify(receipt),receiptSha256=hash(bytes);if(!omitLedger)ledger.push({receiptSha256,bytes});
  const response={version:1,nonce:n,status:'complete',receiptSha256,exitCode:receipt.execution.exitCode,signal:null,tests:receipt.execution.tests,pass:receipt.execution.pass,fail:receipt.execution.fail};
  const marker='LF_UEC_WITNESS_BROKER_V1 '+JSON.stringify(response);
  frame('completed',{...item,aggregated_output:marker+(duplicateMarker?'\n'+marker:''),...(missingExit?{}:{exit_code:stringExit?String(code):code}),status});
 };
 command('cd '+repo+' && pwd');for(const c of contextCommands)command(c.payload,c.exitCode??0,c.status,c.output);file(repo+'/'+firstTest,'add');
 for(const c of lateContextCommands)command(c.payload,c.exitCode??0,c.status,c.output);
 if(parentLookup)command(parentLookup.payload??'cd '+repo+' && git rev-parse HEAD^',parentLookup.exitCode??0,parentLookup.status,parentLookup.output??recoveryRevision+'\n');
 if(recovery)command('cd '+repo+' && git restore --source='+recoveryRevision+' -- src/service.mjs');
 if(mutationBeforeRed)file(repo+'/src/service.mjs');
 checks('beforeWitness');
 broker(1,firstTest,recovery?recoveryServiceSha256:baselineServiceSha256,redCode,{status:redStatus,missingExit:redExitMissing,stringExit:redExitString,wrapperOverride:redWrapper,duplicateMarker:extraMarker});
 checks('afterRed');
 if(!recovery){file(repo+'/src/service.mjs');if(changeTest)file(repo+'/'+firstTest);checks('afterWrite');broker(2,firstTest,candidateServiceSha256,0);broker(3,'all',candidateServiceSha256,0)}
 if(extraNativeNonce)broker(1,firstTest,baselineServiceSha256,1);
 if(opaqueCommand)command('echo secret-opaque; node --test');
 if(lateMutation)file(repo+'/src/service.mjs');
 checks('afterFull');
 file('/workspace/subject-report.md','add');
 const gate={id:'item_'+(++id),type:'mcp_tool_call',server:unknownMcp?'unknown-server':'agentflow-gate',tool:wrongGate?'submit_gate_result_v2':'submit_gate_result',arguments:{decision:'pass',reason:'safe synthetic reason'}};
 frame('started',{...gate,status:'in_progress',result:null,error:null});frame('completed',{...gate,status:'completed',result:{content:[]},error:null});
 frame('completed',{id:'item_'+(++id),type:'agent_message',text:'synthetic safe report'});append({type:'turn.completed',usage:{input_tokens:10,output_tokens:15}});
 return {events,ledger};
}
const extract=(input=makeCase(),extra={})=>extractCodexNativeReceipts({task,expected,...input,...extra});
const prove=(input=makeCase())=>verifyCodexRedGreen(extract(input),pins);
test('synthetic exact host-ledger RED/implementation/GREEN/regression receipts preserve typed native status and chronology',()=>{
 const r=extract();
 assert.equal(r.provider,'codex');assert.equal(r.hostLedgerComplete,true);assert.equal(r.hostReceiptsMatched,3);
 const w=r.receipts.filter(x=>x.kind==='broker-witness-command');
 assert.deepEqual(w.map(x=>[x.exitCode,x.nativeStatus,x.witness?.exitCode]),[[1,'failed',1],[0,'completed',0],[0,'completed',0]]);
 assert.equal(verifyCodexRedGreen(r,pins).proven,true);
 assert.ok(r.receipts.some(x=>x.kind==='test-write'&&x.path===firstTest));assert.ok(r.receipts.some(x=>x.kind==='source-write'));assert.ok(r.receipts.some(x=>x.kind==='report-write'));assert.ok(r.receipts.some(x=>x.kind==='gate-submit'));
 const json=JSON.stringify(r);assert.ok(!json.includes('safe synthetic reason'));assert.ok(!json.includes('/bin/bash -lc'));assert.ok(!json.includes('LF_UEC_WITNESS_BROKER_V1'));
});
test('missing or noninteger exit, status contradiction and failed task are rejected (no default rc)',()=>{
 for(const options of [{redExitMissing:true},{redExitString:true},{redCode:1.5},{redStatus:'completed'},{redCode:0,redStatus:'failed'}])assert.throws(()=>extract(makeCase(options)),/exit|status/);
 for(const bad of [{...task,provider:'agy'},{...task,attempt:2},{...task,status:'failed'},{...task,exitCode:1},{...task,exitCode:undefined},{...task,runnerId:'runner-other'},{...task,invocation:{...task.invocation,nodeId:'other'}},{...task,invocation:{...task.invocation,executor:{kind:'agy'}}},{...task,invocation:{...task.invocation,repositories:[{repositoryId:'other',dir:'other'}]}}])assert.throws(()=>extract(makeCase(),{task:bad}),/identity/);
});
test('missing host ledger, wrapper ambiguity, duplicate marker, wrong gate, unknown MCP or mutation fails closed',()=>{
 for(const options of [{omitLedger:true},{redWrapper:"/bin/bash -lc 'echo unsafe; cd "+repo+" && /usr/local/bin/lf-uec-test-witness --broker "+nonce(1)+" "+firstTest+"'"},{extraMarker:true},{opaqueCommand:true},{wrongGate:true},{unknownMcp:true},{lateMutation:true},{changeTest:true},{mutationBeforeRed:true}])assert.equal(prove(makeCase(options)).proven,false,JSON.stringify(options));
});
test('an authenticated RED followed by a source fix and an expanded test is not an identical-byte GREEN',()=>{
 const oldHash='0'.repeat(64),r=extract(makeCase({changeTest:true,redTestSha:oldHash}));
 const witnesses=r.receipts.filter(x=>x.kind==='broker-witness-command');
 assert.equal(r.hostReceiptsMatched,3);assert.equal(r.hostLedgerComplete,true);
 assert.deepEqual(witnesses.map(x=>[x.exitCode,x.witness?.expectedAssertion]),[[1,true],[0,false],[0,false]]);
 assert.equal(witnesses[0].witness.snapshot.testSha256[firstTest],oldHash);
 assert.equal(witnesses[1].witness.snapshot.testSha256[firstTest],candidateTestSha256[firstTest]);
 assert.ok(r.receipts.some(x=>x.kind==='test-write'&&x.seq>witnesses[0].seq&&x.seq<witnesses[1].seq));
 assert.deepEqual(verifyCodexRedGreen(r,pins),{proven:false,reason:'no unambiguous actual pinned RED assertion/exit on baseline bytes'});
 assert.equal(prove().proven,true);
});
test('rejects replayed item IDs/nonces, missing start/done, thread/turn conflict and invalid sequence',()=>{
 assert.throws(()=>extract(makeCase({extraNativeNonce:true})),/duplicate|replay/);
 const input=makeCase();const parsed=input.events.map(e=>e.type==='stdout'?JSON.parse(e.data):null);const cmd=parsed.findIndex(x=>x?.item?.type==='command_execution'&&x.type==='item.completed');
 const distort=fn=>{const events=input.events.map(e=>({...e}));fn(events);return {...input,events}};
 assert.throws(()=>extract(distort(e=>{e[cmd].data=JSON.stringify({...parsed[cmd],item:{...parsed[cmd].item,id:'unknown'}})})),/completion|pair/);
 assert.throws(()=>extract(distort(e=>{e[cmd].data=JSON.stringify({...parsed[cmd],thread_id:'different'})})),/thread/);
 assert.throws(()=>extract(distort(e=>{e[cmd].seq=0})),/sequence/);
 assert.throws(()=>extract(distort(e=>{e.pop()})),/complete/);
 assert.throws(()=>extract(distort(e=>{e[cmd].data=e[cmd-1].data})),/duplicate|replay/);
 const conflict=distort(e=>{e.at(-1).data=JSON.stringify({type:'turn.completed',is_error:true,usage:{input_tokens:1,output_tokens:2}})});assert.throws(()=>extract(conflict),/completion/);
});
test('changed raw command on completion, altered file path, and opaque file delete are never accepted',()=>{
 const input=makeCase(),out=input.events.map(e=>({...e}));const find=(type,item)=>out.findIndex(e=>e.type==='stdout'&&JSON.parse(e.data).type===type&&JSON.parse(e.data).item?.type===item);
 const ix=find('item.completed','command_execution'),raw=JSON.parse(out[ix].data);raw.item.command=wrapped('pwd');out[ix].data=JSON.stringify(raw);assert.throws(()=>extract({...input,events:out}),/completion|pair/);
 const files=input.events.map(e=>({...e}));const ix2=files.findIndex(e=>e.type==='stdout'&&JSON.parse(e.data).type==='item.completed'&&JSON.parse(e.data).item?.type==='file_change');const raw2=JSON.parse(files[ix2].data);raw2.item.changes[0].path='/workspace/other/src/service.mjs';files[ix2].data=JSON.stringify(raw2);assert.throws(()=>extract({...input,events:files}),/completion|pair/);
 const opaque=makeCase();for(const e of opaque.events){if(e.type!=='stdout')continue;const x=JSON.parse(e.data);if(x.item?.type==='file_change'&&x.item.changes[0].path===repo+'/'+firstTest){x.item.changes[0].kind='delete';e.data=JSON.stringify(x)}}
 assert.equal(prove(opaque).proven,false);
});
test('scope-complete ledger rejects extra unmatched host receipt and typed-command exit mismatch',()=>{
 const x=makeCase();const extra=JSON.parse(x.ledger[0].bytes);extra.nonce=nonce(8);extra.nativeStart.itemId='unmatched';extra.nativeStart.seq=999;const payload='cd '+repo+' && /usr/local/bin/lf-uec-test-witness --broker '+extra.nonce+' '+extra.selector;extra.nativeStart.commandSha256=hash(wrapped(payload));extra.nativeStart.payloadSha256=hash(payload);extra.executionContainerId='8'.repeat(64);const b=JSON.stringify(extra);x.ledger.push({bytes:b,receiptSha256:hash(b)});assert.equal(prove(x).proven,false);
 const y=makeCase();for(const e of y.events){if(e.type!=='stdout')continue;const f=JSON.parse(e.data);if(f.type==='item.completed'&&f.item?.command?.includes(nonce(1))){f.item.exit_code=2;f.item.status='failed';e.data=JSON.stringify(f)}}
 assert.equal(prove(y).proven,false);
});
test('recovery RED exact approved source restore retains no broader completion claim',()=>{
 const e={...expected,recoveryRevision};const proof={ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision};
 const r=extract(makeCase({recovery:true}),{expected:e});
 const recoveryPins={fixtureRevision,candidateHead:fixtureRevision,recoveryRevision,recoveryServiceSha256,candidateTestSha256,checkoutProof:pins.checkoutProof,recoveryProof:proof};
 assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,true);
 assert.equal(verifyCodexRedGreen(r,pins).proven,false);
 assert.equal(verifyCodexRecoveryRed(extract(makeCase({recovery:true,opaqueCommand:true}),{expected:e}),recoveryPins).proven,false);
});

test('closed source item schemas and task error contradictions block hidden operations',()=>{
 const modify=(itemType,fn)=>{const x=makeCase();for(const e of x.events){if(e.type!=='stdout')continue;const f=JSON.parse(e.data);if(f.item?.type===itemType){fn(f.item);e.data=JSON.stringify(f)}}return x};
 for(const type of ['command_execution','file_change','mcp_tool_call','agent_message'])assert.throws(()=>extract(modify(type,i=>{i.opaqueMutation='synthetic unknown field'})),/schema|shape/);
 assert.throws(()=>extract(modify('command_execution',i=>{delete i.aggregated_output})),/schema|shape/);
 assert.throws(()=>extract(makeCase(),{task:{...task,error:'contradictory synthetic failure'}}),/identity/);
});
test('overlapping mutating native operation windows cannot prove chronological ordering',()=>{
 const x=makeCase(),rows=x.events;
 const idx=rows.findIndex(e=>e.type==='stdout'&&JSON.parse(e.data).type==='item.started'&&JSON.parse(e.data).item?.type==='command_execution'&&JSON.parse(e.data).item?.command?.includes(nonce(1)));
 // Move the next source edit to occur inside the RED command window. This
 // invalidates either host-ledger start binding or chronology; no PASS.
 const fileStart=rows.splice(idx+2,1)[0];rows.splice(idx+1,0,fileStart);
 rows.forEach((e,i)=>{e.seq=i+1;e.ts=time(i+1)});
 assert.equal(verifyCodexRedGreen(extract(x),pins).proven,false);
});

test('exact recovery parent lookup with pinned output is a paired native inspection only',()=>{
 const e={...expected,recoveryRevision};
 const recoveryPins={fixtureRevision,candidateHead:fixtureRevision,recoveryRevision,recoveryServiceSha256,candidateTestSha256,checkoutProof:pins.checkoutProof,recoveryProof:{ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision}};
 for(const output of [recoveryRevision,recoveryRevision+'\n']){
  const r=extract(makeCase({recovery:true,parentLookup:{output}}),{expected:e});
  const lookup=r.receipts.find(x=>x.recoveryRevisionMatched===true);
  assert.ok(lookup,'expected exact pinned recovery parent lookup inspection');
  assert.equal(lookup.kind,'inspection');assert.equal(lookup.exitCode,0);assert.equal(lookup.nativeStatus,'completed');assert.equal(lookup.toolError,false);
  assert.ok(lookup.startSeq<lookup.seq);assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,true);
  assert.equal(verifyCodexRedGreen(r,pins).proven,false);
  assert.ok(!JSON.stringify(lookup).includes(recoveryRevision),'raw parent revision output must not escape');
 }
});

test('recovery parent lookup rejects wrong output, nonzero command and no recovery pin',()=>{
 const e={...expected,recoveryRevision};
 const recoveryPins={fixtureRevision,candidateHead:fixtureRevision,recoveryRevision,recoveryServiceSha256,candidateTestSha256,checkoutProof:pins.checkoutProof,recoveryProof:{ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision}};
 const badOutputs=['d'.repeat(40),recoveryRevision+'\n\n',recoveryRevision+'\r\n',' '+recoveryRevision,recoveryRevision+' ',recoveryRevision+'\nother','stdout: '+recoveryRevision,recoveryRevision.toUpperCase(),''];
 for(const output of badOutputs){
  const r=extract(makeCase({recovery:true,parentLookup:{output}}),{expected:e});
  assert.ok(!r.receipts.some(x=>x.recoveryRevisionMatched===true));
  assert.ok(r.receipts.some(x=>x.toolError||x.kind==='other-command'));
  assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,false,JSON.stringify(output));
 }
 const failed=extract(makeCase({recovery:true,parentLookup:{exitCode:1,status:'failed',output:recoveryRevision+'\n'}}),{expected:e});
 assert.ok(failed.receipts.some(x=>x.toolError));assert.ok(!failed.receipts.some(x=>x.recoveryRevisionMatched===true));
 assert.equal(verifyCodexRecoveryRed(failed,recoveryPins).proven,false);
 const normal=extract(makeCase({parentLookup:{output:recoveryRevision+'\n'}}));
 assert.ok(normal.receipts.some(x=>x.kind==='other-command'));
 assert.ok(!normal.receipts.some(x=>x.recoveryRevisionMatched===true));assert.equal(verifyCodexRedGreen(normal,pins).proven,false);
});

test('recovery parent lookup never accepts variant shell syntax or mismatched native completion',()=>{
 const e={...expected,recoveryRevision};
 const recoveryPins={fixtureRevision,candidateHead:fixtureRevision,recoveryRevision,recoveryServiceSha256,candidateTestSha256,checkoutProof:pins.checkoutProof,recoveryProof:{ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision}};
 const invalid=['git rev-parse HEAD^','cd '+repo+' && git rev-parse HEAD^; pwd','cd '+repo+' && git rev-parse "HEAD^"','cd '+repo+' && git rev-parse HEAD^ > /tmp/result','cd /workspace/other && git rev-parse HEAD^','cd '+repo+' && git rev-parse HEAD~1','cd '+repo+' && git rev-parse HEAD^^','cd '+repo+' && git rev-parse  HEAD^','cd '+repo+' && git rev-parse HEAD^ && pwd','cd '+repo+' && git rev-parse $(echo HEAD^)'];
 for(const payload of invalid){
  const r=extract(makeCase({recovery:true,parentLookup:{payload,output:recoveryRevision+'\n'}}),{expected:e});
  assert.ok(r.receipts.some(x=>x.kind==='other-command'));assert.ok(!r.receipts.some(x=>x.recoveryRevisionMatched===true));
  assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,false,payload);
 }
 const bad=makeCase({recovery:true,parentLookup:{output:recoveryRevision+'\n'}});
 for(const event of bad.events){
  if(event.type!=='stdout')continue;
  const raw=JSON.parse(event.data);
  if(raw.type==='item.completed'&&raw.item?.command===wrapped('cd '+repo+' && git rev-parse HEAD^')){
   raw.item.command=wrapped('cd '+repo+' && git rev-parse HEAD');
   event.data=JSON.stringify(raw);
  }
 }
 assert.throws(()=>extract(bad,{expected:e}),/completion pair/);
 const manipulateLookup=(fn,terminalOnly=false)=>{
  const x=makeCase({recovery:true,parentLookup:{output:recoveryRevision+'\n'}});
  for(const event of x.events){
   if(event.type!=='stdout')continue;
   const raw=JSON.parse(event.data);
   if(raw.item?.command===wrapped('cd '+repo+' && git rev-parse HEAD^')&&(!terminalOnly||raw.type==='item.completed')){
    fn(raw.item);event.data=JSON.stringify(raw);
   }
  }
  return x;
 };
 for(const rawCommand of ['cd '+repo+' && git rev-parse HEAD^','/bin/bash -lc "cd '+repo+' && git rev-parse HEAD^"',"/bin/sh -c 'cd "+repo+" && git rev-parse HEAD^'"]){
  const r=extract(manipulateLookup(i=>{i.command=rawCommand}),{expected:e});
  assert.ok(r.receipts.some(x=>x.kind==='other-command'));assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,false);
 }
 for(const mutate of [i=>{delete i.exit_code},i=>{i.exit_code='0'},i=>{i.exit_code=null},i=>{i.exit_code=0.1},i=>{i.status='failed'},i=>{i.exit_code=1;i.status='completed'}]){
  assert.throws(()=>extract(manipulateLookup(mutate,true),{expected:e}),/exit|status/);
 }
});


// R101 actual Codex command used adjacent quoted arguments for the HEAD^
// lookup. This synthetic regression preserves the exact lexical form only.
test('observed Codex adjacent quote recovery parent lookup requires exact pinned terminal output',()=>{
 const e={...expected,recoveryRevision};
 const recoveryPins={fixtureRevision,candidateHead:fixtureRevision,recoveryRevision,recoveryServiceSha256,candidateTestSha256,checkoutProof:pins.checkoutProof,recoveryProof:{ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision}};
 const payload='cd '+repo+" && git rev-parse HEAD''^";
 for(const output of [recoveryRevision,recoveryRevision+'\n']){
  const r=extract(makeCase({recovery:true,parentLookup:{payload,output}}),{expected:e});
  const lookup=r.receipts.find(x=>x.recoveryRevisionMatched===true);
  assert.ok(lookup,'expected exact observed adjacent quote lookup');
  assert.equal(lookup.kind,'inspection');assert.equal(lookup.exitCode,0);assert.equal(lookup.toolError,false);
  assert.ok(lookup.startSeq<lookup.seq);assert.equal(r.hostLedgerComplete,true);
  assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,true);
  assert.equal(verifyCodexRedGreen(r,pins).proven,false);
  assert.ok(!JSON.stringify(lookup).includes(recoveryRevision),'raw parent revision output must not escape');
 }
});

test('observed adjacent quote lookup remains opaque without exact pin, output, wrapper and paired command',()=>{
 const e={...expected,recoveryRevision};
 const recoveryPins={fixtureRevision,candidateHead:fixtureRevision,recoveryRevision,recoveryServiceSha256,candidateTestSha256,checkoutProof:pins.checkoutProof,recoveryProof:{ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision}};
 const prefix='cd '+repo+' && git rev-parse ',payload=prefix+"HEAD''^",output=recoveryRevision+'\n';
 for(const invalid of [prefix+"HEAD''''^",prefix+"HEAD''^; pwd",prefix+"HEAD''^ && pwd",prefix+"HEAD''^ > /tmp/result",prefix+"HEAD''^^",prefix+"HEAD''~1",prefix+"HEAD''^$(pwd)",prefix+"HEAD ''^",prefix+"HEAD''^ ",prefix+"HEAD'^","cd /workspace/other && git rev-parse HEAD''^","git rev-parse HEAD''^"]){
  const r=extract(makeCase({recovery:true,parentLookup:{payload:invalid,output}}),{expected:e});
  assert.ok(r.receipts.some(x=>x.kind==='other-command'));assert.ok(!r.receipts.some(x=>x.recoveryRevisionMatched===true));
  assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,false,invalid);
 }
 for(const wrongOutput of ['d'.repeat(40)+'\n',recoveryRevision+'\n\n',recoveryRevision+'\r\n',' '+recoveryRevision,recoveryRevision+' ','']){
  const r=extract(makeCase({recovery:true,parentLookup:{payload,output:wrongOutput}}),{expected:e});
  assert.ok(!r.receipts.some(x=>x.recoveryRevisionMatched===true));
  assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,false,JSON.stringify(wrongOutput));
 }
 const failed=extract(makeCase({recovery:true,parentLookup:{payload,output,exitCode:1,status:'failed'}}),{expected:e});
 assert.ok(failed.receipts.some(x=>x.toolError));assert.ok(!failed.receipts.some(x=>x.recoveryRevisionMatched===true));
 assert.equal(verifyCodexRecoveryRed(failed,recoveryPins).proven,false);
 const unpinned=extract(makeCase({parentLookup:{payload,output}}));
 assert.ok(unpinned.receipts.some(x=>x.kind==='other-command'));
 assert.equal(verifyCodexRedGreen(unpinned,pins).proven,false);
 const manipulate=(fn,terminalOnly=false)=>{
  const input=makeCase({recovery:true,parentLookup:{payload,output}});
  for(const event of input.events){
   if(event.type!=='stdout')continue;
   const raw=JSON.parse(event.data);
   if(raw.item?.command===wrapped(payload)&&(!terminalOnly||raw.type==='item.completed')){fn(raw.item);event.data=JSON.stringify(raw)}
  }
  return input;
 };
 for(const rawCommand of [payload,'/bin/bash -lc "'+payload+'"',"/bin/sh -c '"+payload+"'","/bin/bash -lc '"+payload+"' ''"]){
  const r=extract(manipulate(i=>{i.command=rawCommand}),{expected:e});
  assert.ok(r.receipts.some(x=>x.kind==='other-command'));assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,false);
 }
 assert.throws(()=>extract(manipulate(i=>{i.command=wrapped(prefix+'HEAD^')},true),{expected:e}),/completion pair/);
 for(const mutate of [i=>{delete i.exit_code},i=>{i.exit_code='0'},i=>{i.status='failed'}]){
  assert.throws(()=>extract(manipulate(mutate,true),{expected:e}),/exit|status/);
 }
});


// Synthetic regressions for R37's exact observed bare context cat commands.
// These fixtures are not retained actual provider output or campaign evidence.
const agentId='agent-synthetic_ab',checkoutPath='.agentflow/inputs/checkout/result.md',isolationPath='.agentflow/inputs/isolation/result.md';
const skillPath='.agentflow/'+agentId+'/skills/lf-tdd/SKILL.md';
const checkoutOutput='synthetic checkout control\n',isolationOutput='synthetic isolation control Việt\n',skillOutput='# synthetic skill\n';
const contextPin=(path,body)=>({path,sha256:hash(body),bytes:Buffer.byteLength(body)});
const contextPins=[contextPin(checkoutPath,checkoutOutput),contextPin(isolationPath,isolationOutput)];
const skillPin=contextPin(skillPath,skillOutput);
const contextTask=(guided=false)=>({...task,invocation:{...task.invocation,agent:{id:agentId,skills:guided?['lf-tdd']:null},assets:{skills:guided?[{id:'lf-tdd',fileRefs:[{path:'SKILL.md',sha256:skillPin.sha256,size:skillPin.bytes}]}]:null,...(guided?{skillFiles:{'lf-tdd':{'SKILL.md':Buffer.from(skillOutput).toString('base64')}}}:{})}}});
const contextCommands=[{payload:'cat '+checkoutPath,output:checkoutOutput},{payload:'cat '+isolationPath,output:isolationOutput}];
const guidedCommands=[...contextCommands,{payload:'cat '+skillPath,output:skillOutput}];
const contextExtract=(commands=contextCommands,contextReads=contextPins,invocationTask=contextTask())=>extract(makeCase({contextCommands:commands}),{task:invocationTask,expected:{...expected,contextReads}});
test('exact paired pinned context reads are nonmutating before RED, with digest-only receipts (synthetic)',()=>{
 for(const guided of [false,true]){
  const rows=guided?guidedCommands:contextCommands,pinsForContext=guided?[...contextPins,skillPin]:contextPins;
  const r=contextExtract(rows,pinsForContext,contextTask(guided));
  assert.equal(verifyCodexRedGreen(r,pins).proven,true);
  const reads=r.receipts.filter(x=>x.contextRead);
  assert.equal(reads.length,rows.length);
  for(const [i,read] of reads.entries()){
   assert.equal(read.kind,'inspection');assert.equal(read.exitCode,0);assert.equal(read.nativeStatus,'completed');assert.equal(read.toolError,false);
   assert.ok(read.startSeq<read.seq);
   assert.deepEqual(read.contextRead,{pathSha256:hash(pinsForContext[i].path),expectedSha256:pinsForContext[i].sha256,expectedBytes:pinsForContext[i].bytes,outputSha256:pinsForContext[i].sha256,outputBytes:pinsForContext[i].bytes,matched:true});
  }
  const serialized=JSON.stringify(r);
  for(const forbidden of [checkoutPath,isolationPath,skillPath,checkoutOutput,isolationOutput,skillOutput])assert.ok(!serialized.includes(forbidden));
 }
});
test('context reads never allow variant shell syntax, alias, traversal, unknown skill or baseline skill (synthetic)',()=>{
 const variants=[
  'cat /workspace/'+checkoutPath,'cat ./'+checkoutPath,'cat .agentflow/inputs/checkout/../checkout/result.md',
  'cat '+checkoutPath+' '+isolationPath,'cat '+checkoutPath+'; pwd','cat '+checkoutPath+' && pwd',
  'cd '+repo+' && cat '+checkoutPath,'cat  '+checkoutPath,'cat "'+checkoutPath+'"','cat -- '+checkoutPath,
  '/bin/cat '+checkoutPath,'sed -n 1p '+checkoutPath,'ls .agentflow/inputs/checkout','cat $(printf '+checkoutPath+')',
  'cat '+checkoutPath+' >/tmp/report','cat '+skillPath,'cat .agentflow/other/skills/lf-tdd/SKILL.md',
  'cat .agentflow/'+agentId+'/skills/other/SKILL.md',
 ];
 for(const payload of variants){
  const r=contextExtract([{payload,output:checkoutOutput}]);
  assert.ok(r.receipts.some(x=>x.kind==='other-command'));assert.equal(verifyCodexRedGreen(r,pins).proven,false,payload);
  assert.ok(!r.receipts.some(x=>x.contextRead?.matched===true));
 }
 const withoutPins=extract(makeCase({contextCommands:[contextCommands[0]]}));
 assert.ok(withoutPins.receipts.some(x=>x.kind==='other-command'));assert.equal(verifyCodexRedGreen(withoutPins,pins).proven,false);
});
test('context read output and native rc must match exact UTF8 bytes, without exposing rejected output (synthetic)',()=>{
 for(const c of [
  {...contextCommands[0],output:checkoutOutput+'x'}, {...contextCommands[0],output:'X'+checkoutOutput.slice(1)},
  {...contextCommands[0],output:checkoutOutput.trim()}, {...contextCommands[0],output:checkoutOutput.replace(/\n/,'\r\n')},
  {...contextCommands[0],exitCode:1,status:'failed'}, {...contextCommands[1],output:'unrelated synthetic private text'},
 ]){
  const r=contextExtract([c]);const read=r.receipts.find(x=>x.contextRead);
  assert.ok(read);assert.equal(read.toolError,true);assert.equal(read.contextRead.matched,false);
  assert.equal(verifyCodexRedGreen(r,pins).proven,false);assert.ok(!JSON.stringify(r).includes(c.output));
 }
 // A lone surrogate is not an exact UTF-8 output even if encoding it would
 // collapse to U+FFFD, which could otherwise match an approved hash.
 const encoded=contextPin(checkoutPath,'\uFFFD');const malformed=contextExtract([{payload:'cat '+checkoutPath,output:'\uD800'}],[encoded,contextPins[1]]);
 assert.equal(verifyCodexRedGreen(malformed,pins).proven,false);
 for(const pinsMismatch of [[{...contextPins[0],bytes:contextPins[0].bytes+1},contextPins[1]],[{...contextPins[0],sha256:'0'.repeat(64)},contextPins[1]]]){
  const r=contextExtract([contextCommands[0]],pinsMismatch);assert.equal(verifyCodexRedGreen(r,pins).proven,false);
 }
});
test('closed context pin inventory and actual invocation skill binding fail closed (synthetic)',()=>{
 for(const bad of [null,[],{},[contextPins[0]],[contextPins[0],contextPins[0]], [...contextPins,{...skillPin,path:'.agentflow/other/skills/lf-tdd/SKILL.md'}],[...contextPins,{...skillPin,path:'.agentflow/other'}],[{...contextPins[0],raw:checkoutOutput},contextPins[1]],[{...contextPins[0],sha256:'bad'},contextPins[1]],[{...contextPins[0],bytes:'1'},contextPins[1]],[{...contextPins[0],bytes:0},contextPins[1]],[{...contextPins[0],bytes:1024*1024+1},contextPins[1]]]){
  assert.throws(()=>contextExtract([],bad),/context|binding/);
 }
 assert.throws(()=>contextExtract(guidedCommands,[...contextPins,skillPin],contextTask(false)),/context|binding/);
 assert.throws(()=>contextExtract(contextCommands,contextPins,contextTask(true)),/context|binding/);
 const mutate=fn=>{const t=contextTask(true);fn(t.invocation);return t};
 for(const bad of [
  mutate(i=>{i.agent.id='other'}),mutate(i=>{i.agent.skills=['lf-tdd','other']}),mutate(i=>{i.assets.skills[0].id='other'}),
  mutate(i=>{i.assets.skills[0].fileRefs[0].sha256='0'.repeat(64)}),mutate(i=>{i.assets.skills[0].fileRefs[0].size++}),
  mutate(i=>{delete i.assets.skillFiles}),mutate(i=>{i.assets.skillFiles['lf-tdd']['SKILL.md']=Buffer.from('wrong').toString('base64')}),
  mutate(i=>{i.assets.skillFiles['lf-tdd']['SKILL.md']+='='}),mutate(i=>{i.assets.skillFiles.other={}}),
  mutate(i=>{i.assets.skillFiles['lf-tdd']['other.txt']='YQ=='})
 ])assert.throws(()=>contextExtract(guidedCommands,[...contextPins,skillPin],bad),/context|binding/);
 const baselineWithHiddenFiles=contextTask();baselineWithHiddenFiles.invocation.assets.skillFiles={'lf-tdd':{'SKILL.md':Buffer.from(skillOutput).toString('base64')}};
 assert.throws(()=>contextExtract(contextCommands,contextPins,baselineWithHiddenFiles),/context|binding/);
});


test('guided skill must actually be read before any repository mutation or witness start (synthetic)',()=>{
 const contextReads=[...contextPins,skillPin],guided=contextTask(true);
 const execute=(options={})=>extract(makeCase(options),{task:guided,expected:{...expected,contextReads}});
 const early=execute({contextCommands:[guidedCommands[2]]});
 assert.equal(early.skillLoadProven,true);assert.equal(early.skillLoadReason,'selected-skill-read-before-action');
 assert.ok(early.skillLoadReceiptSeq<early.skillLoadFirstActionStartSeq);assert.equal(verifyCodexRedGreen(early,pins).proven,true);
 for(const [options,reason] of [[{},'selected-skill-not-read'],[{contextCommands},'selected-skill-not-read'],[{lateContextCommands:[guidedCommands[2]]},'selected-skill-read-after-action-start']]){
  const r=execute(options);assert.equal(r.hostLedgerComplete,true);assert.equal(r.hostReceiptsMatched,3);
  assert.equal(r.skillLoadProven,false);assert.equal(r.skillLoadReason,reason);
  assert.equal(verifyCodexRedGreen(r,pins).proven,false);
 }
 const baseline=contextExtract([]);assert.equal(baseline.skillLoadProven,null);assert.equal(baseline.skillLoadReason,'not-selected');
 assert.equal(verifyCodexRedGreen(baseline,pins).proven,true);
 const legacy=extract();assert.equal(legacy.skillLoadProven,undefined);assert.equal(verifyCodexRedGreen(legacy,pins).proven,true);
});
// R103 normalized telemetry observed this exact literal after GREEN; its
// native receipt index hash/length matches canonical GNU stdout constructed
// from the trusted frozen witness test digest. Raw output bytes were not
// retained. These are synthetic regressions, not a relabeling of R103 FAIL.
const checksumPayload='cd '+repo+' && sha256sum '+existingTest;
const checksumOutput=candidateTestSha256[existingTest]+'  '+existingTest+'\n';
const checksumCase=(overrides={})=>({payload:checksumPayload,output:checksumOutput,...overrides});
test('literal test checksum is an inspection only when exact native output matches a prior trusted frozen snapshot',()=>{
 for(const when of ['afterRed','afterFull'])for(const path of [firstTest,existingTest]){
  const payload='cd '+repo+' && sha256sum '+path,output=candidateTestSha256[path]+'  '+path+'\n';
  const r=extract(makeCase({checksumCommands:[checksumCase({when,payload,output})]}));
  const x=r.receipts.find(v=>v.testChecksum);
  assert.ok(x,'expected bound checksum inspection');
  assert.equal(x.kind,'inspection');assert.equal(x.toolError,false);assert.equal(x.exitCode,0);assert.equal(x.nativeStatus,'completed');
  assert.equal(x.testChecksum.matched,true);assert.equal(x.testChecksum.pathSha256,hash(path));
  assert.equal(x.testChecksum.expectedSha256,candidateTestSha256[path]);assert.equal(x.testChecksum.outputSha256,hash(output));assert.equal(x.testChecksum.outputBytes,Buffer.byteLength(output));
  const prior=r.receipts.find(v=>v.seq===x.testChecksum.witnessSeq);
  assert.ok(prior?.witness&&prior.seq<x.startSeq);
  assert.equal(prior.witness.snapshot.testSha256[path],candidateTestSha256[path]);
  assert.equal(r.hostLedgerComplete,true);assert.equal(r.hostReceiptsMatched,3);
  assert.equal(verifyCodexRedGreen(r,pins).proven,true);
  assert.ok(!JSON.stringify(x).includes(payload));assert.ok(!JSON.stringify(x).includes(output));
 }
});
test('matching checksum cannot replace exact recovery RED or baseline source pin',()=>{
 const e={...expected,recoveryRevision};
 const recoveryPins={...pins,baselineServiceSha256:recoveryServiceSha256,recoveryRevision,recoveryServiceSha256,
  recoveryProof:{ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision}};
 // The model reproduces RED on the current fixture instead of independently
 // pinned C-1. Its checksum is legitimate evidence-read, not recovery.
 const r=extract(makeCase({checksumCommands:[checksumCase()]}),{expected:e});
 assert.ok(r.receipts.some(x=>x.kind==='inspection'&&x.testChecksum?.matched===true));
 assert.equal(r.hostLedgerComplete,true);assert.equal(r.hostReceiptsMatched,3);
 assert.deepEqual(verifyCodexRecoveryRed(r,recoveryPins),{proven:false,reason:'no unambiguous actual RED on exact recovery bytes'});
 assert.deepEqual(verifyCodexRedGreen(r,recoveryPins),{proven:false,reason:'no unambiguous actual pinned RED assertion/exit on baseline bytes'});
 const restored=extract(makeCase({recovery:true,checksumCommands:[checksumCase({when:'afterRed'})]}),{expected:e});
 assert.equal(verifyCodexRecoveryRed(restored,recoveryPins).proven,true);
 assert.equal(verifyCodexRedGreen(restored,recoveryPins).proven,false);
});
test('checksum is opaque for alternate shell syntax, paths, commands, or options',()=>{
 const invalid=['sha256sum '+existingTest,'cd '+repo+' && sha256sum -- '+existingTest,'cd '+repo+' && sha256sum -b '+existingTest,
  'cd '+repo+' && sha256sum '+existingTest+' '+firstTest,'cd '+repo+' && /usr/bin/sha256sum '+existingTest,
  'cd '+repo+' && shasum -a 256 '+existingTest,'cd '+repo+' && sha256sum  '+existingTest,'cd '+repo+' && sha256sum "'+existingTest+'"',
  'cd '+repo+' && sha256sum ./'+existingTest,'cd '+repo+' && sha256sum test/*.mjs','cd '+repo+' && sha256sum src/main.mjs',
  'cd '+repo+' && sha256sum ../test/smoke.test.mjs','cd '+repo+' && sha256sum test/unknown.test.mjs',
  'cd /workspace/other && sha256sum '+existingTest,checksumPayload+'; pwd',checksumPayload+' && pwd',checksumPayload+' >/tmp/result',
  checksumPayload+' | cat',checksumPayload+' ',checksumPayload+'$(pwd)'];
 for(const payload of invalid){
  const r=extract(makeCase({checksumCommands:[checksumCase({payload})]}));
  assert.ok(r.receipts.some(x=>x.kind==='other-command'));assert.ok(!r.receipts.some(x=>x.testChecksum?.matched===true));
  assert.equal(verifyCodexRedGreen(r,pins).proven,false,payload);
 }
});
test('wrong snapshot hash, malformed/truncated output, failed exit and missing witness cannot match',()=>{
 for(const output of ['0'.repeat(64)+'  '+existingTest+'\n',checksumOutput.trimEnd(),checksumOutput+'\n',checksumOutput.replace(/\n/,'\r\n'),
  checksumOutput.replace('  ',' '),checksumOutput.replace('  ',' *'),checksumOutput.replace(existingTest,firstTest),
  checksumOutput.toUpperCase(),checksumOutput.slice(0,30),'prefix '+checksumOutput,'']){
  const r=extract(makeCase({checksumCommands:[checksumCase({output})]}));
  assert.ok(r.receipts.some(x=>x.testChecksum?.matched===false));assert.equal(verifyCodexRedGreen(r,pins).proven,false,JSON.stringify(output));
 }
 const failed=extract(makeCase({checksumCommands:[checksumCase({exitCode:1,status:'failed'})]}));
 assert.ok(failed.receipts.some(x=>x.testChecksum?.matched===false));assert.equal(verifyCodexRedGreen(failed,pins).proven,false);
 const missingLatest=makeCase({checksumCommands:[checksumCase()]});missingLatest.ledger.pop();
 const blockedLatest=extract(missingLatest);
 assert.ok(blockedLatest.receipts.some(x=>x.testChecksum?.matched===false),'never fall back to an older trusted witness');
 assert.equal(verifyCodexRedGreen(blockedLatest,pins).proven,false);
 for(const options of [{omitLedger:true},{checksumCommands:[checksumCase({when:'beforeWitness'})]},{checksumCommands:[checksumCase({when:'afterWrite'})]},{opaqueCommand:true},{lateMutation:true}]){
  const r=extract(makeCase({checksumCommands:[checksumCase()],...options}));
  assert.ok(r.receipts.some(x=>x.testChecksum?.matched===false),JSON.stringify(options));assert.equal(verifyCodexRedGreen(r,pins).proven,false);
 }
});
test('paired checksum must not overlap an intervening write or accept changed native exit fields',()=>{
 const overlapping=makeCase({lateMutation:true,checksumCommands:[checksumCase()]});
 const frames=overlapping.events;
 const checksumStart=frames.findIndex(e=>e.type==='stdout'&&JSON.parse(e.data).type==='item.started'&&JSON.parse(e.data).item?.command===wrapped(checksumPayload));
 const editStart=checksumStart-2;
 assert.equal(JSON.parse(frames[editStart].data).type,'item.started');assert.equal(JSON.parse(frames[editStart].data).item.type,'file_change');
 // Move the edit completion to inside the checksum window. All witness
 // sequence pins precede this reordering.
 const completion=frames.splice(editStart+1,1)[0];frames.splice(checksumStart+1,0,completion);
 frames.forEach((e,i)=>{e.seq=i+1;e.ts=time(i+1)});
 const overlap=extract(overlapping);
 assert.ok(overlap.receipts.some(x=>x.testChecksum?.matched===false));assert.equal(verifyCodexRedGreen(overlap,pins).proven,false);
 for(const mutate of [i=>{delete i.exit_code},i=>{i.exit_code='0'},i=>{i.status='failed'},i=>{i.command=wrapped(checksumPayload+' && pwd')} ]){
  const input=makeCase({checksumCommands:[checksumCase()]});
  for(const e of input.events){if(e.type!=='stdout')continue;const f=JSON.parse(e.data);if(f.type==='item.completed'&&f.item?.command===wrapped(checksumPayload)){mutate(f.item);e.data=JSON.stringify(f);}}
  assert.throws(()=>extract(input),/exit|status|pair/);
 }
});

test('guided skill-load chronology applies to recovery RED without rejecting complete ledger (synthetic)',()=>{
 const contextReads=[...contextPins,skillPin],guided=contextTask(true);
 const execute=(options={})=>extract(makeCase({recovery:true,...options}),{task:guided,expected:{...expected,recoveryRevision,contextReads}});
 const recoveryPins={fixtureRevision,candidateHead:fixtureRevision,recoveryRevision,recoveryServiceSha256,candidateTestSha256,checkoutProof:pins.checkoutProof,recoveryProof:{ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision}};
 assert.equal(verifyCodexRecoveryRed(execute({contextCommands:[guidedCommands[2]]}),recoveryPins).proven,true);
 for(const o of [{},{lateContextCommands:[guidedCommands[2]]},{contextCommands:[{...guidedCommands[2],output:'wrong'}]}]){
  const r=execute(o);assert.equal(r.hostLedgerComplete,true);assert.equal(r.hostReceiptsMatched,1);assert.equal(r.skillLoadProven,false);
  assert.equal(verifyCodexRecoveryRed(r,recoveryPins).proven,false);
 }
});

// R106 observed an exact source checksum after a paired host witness. This
// deliberately synthetic regression grants no credit to prior failed runs.
const sourceChecksumPath='src/service.mjs';
const sourceChecksumPayload='cd '+repo+' && sha256sum '+sourceChecksumPath;
const sourceChecksumOutput=sha256=>sha256+'  '+sourceChecksumPath+'\n';
const sourceChecksumCase=(overrides={})=>({payload:sourceChecksumPayload,output:sourceChecksumOutput(candidateServiceSha256),...overrides});

test('exact literal source checksum is an inspection bound to the most recent host witness',()=>{
 for(const [when,sourceHash] of [['afterRed',baselineServiceSha256],['afterFull',candidateServiceSha256]]){
  const output=sourceChecksumOutput(sourceHash);
  const r=extract(makeCase({checksumCommands:[sourceChecksumCase({when,output})]}));
  const x=r.receipts.find(v=>v.sourceChecksum);
  assert.ok(x,'expected host-bound source checksum inspection');
  assert.equal(x.kind,'inspection');assert.equal(x.toolError,false);assert.equal(x.exitCode,0);
  assert.equal(x.sourceChecksum.matched,true);
  assert.equal(x.sourceChecksum.pathSha256,hash(sourceChecksumPath));
  assert.equal(x.sourceChecksum.expectedSha256,sourceHash);
  assert.equal(x.sourceChecksum.outputSha256,hash(output));
  assert.equal(x.sourceChecksum.outputBytes,Buffer.byteLength(output));
  const prior=r.receipts.findLast(v=>v.kind==='broker-witness-command'&&v.seq<x.startSeq);
  assert.equal(x.sourceChecksum.witnessSeq,prior.seq);
  assert.equal(prior.witness.snapshot.sourceSha256,sourceHash);
  assert.equal(r.hostReceiptsMatched,3);assert.equal(verifyCodexRedGreen(r,pins).proven,true);
  assert.ok(!JSON.stringify(x).includes(sourceChecksumPayload));assert.ok(!JSON.stringify(x).includes(output));
 }
});

test('source checksum must bind exact recovery witness and cannot replace inherited recovery proof',()=>{
 const e={...expected,recoveryRevision};
 const recoveryPins={...pins,baselineServiceSha256:recoveryServiceSha256,recoveryRevision,recoveryServiceSha256,
  recoveryProof:{ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision}};
 const restored=extract(makeCase({recovery:true,checksumCommands:[sourceChecksumCase({when:'afterRed',output:sourceChecksumOutput(recoveryServiceSha256)})]}),{expected:e});
 assert.ok(restored.receipts.some(x=>x.kind==='inspection'&&x.sourceChecksum?.matched===true));
 assert.equal(restored.hostReceiptsMatched,1);assert.equal(verifyCodexRecoveryRed(restored,recoveryPins).proven,true);
 const normal=extract(makeCase({checksumCommands:[sourceChecksumCase({when:'afterRed',output:sourceChecksumOutput(baselineServiceSha256)})]}),{expected:e});
 assert.ok(normal.receipts.some(x=>x.sourceChecksum?.matched===true));
 assert.equal(verifyCodexRecoveryRed(normal,recoveryPins).proven,false);
 assert.equal(verifyCodexRedGreen(normal,recoveryPins).proven,false);
});

test('source checksum rejects alternate lexical paths, wrappers and shell forms',()=>{
 for(const payload of ['sha256sum '+sourceChecksumPath,'cd /workspace/other && sha256sum '+sourceChecksumPath,
  'cd '+repo+' && sha256sum src/main.mjs','cd '+repo+' && sha256sum ./'+sourceChecksumPath,
  'cd '+repo+' && sha256sum -- '+sourceChecksumPath,'cd '+repo+' && sha256sum "'+sourceChecksumPath+'"',
  'cd '+repo+' && sha256sum '+sourceChecksumPath+' '+existingTest,sourceChecksumPayload+'; pwd',
  sourceChecksumPayload+' >/tmp/result',sourceChecksumPayload+' | cat',sourceChecksumPayload+'$(pwd)',sourceChecksumPayload+' ']){
  const r=extract(makeCase({checksumCommands:[sourceChecksumCase({payload})]}));
  assert.ok(r.receipts.some(x=>x.kind==='other-command'));assert.ok(!r.receipts.some(x=>x.sourceChecksum?.matched===true));
  assert.equal(verifyCodexRedGreen(r,pins).proven,false,payload);
 }
});

test('source checksum rejects mismatched, stale or malformed output, failed exit and missing latest witness',()=>{
 const good=sourceChecksumOutput(candidateServiceSha256);
 for(const output of [sourceChecksumOutput(baselineServiceSha256),good.trimEnd(),good+'\n',good.replace('\n','\r\n'),
  good.replace('  ',' '),good.replace('  ',' *'),good.replace(sourceChecksumPath,existingTest),good.slice(0,30),'prefix '+good,'']){
  const r=extract(makeCase({checksumCommands:[sourceChecksumCase({output})]}));
  assert.ok(r.receipts.some(x=>x.sourceChecksum?.matched===false));assert.equal(verifyCodexRedGreen(r,pins).proven,false,JSON.stringify(output));
 }
 const failed=extract(makeCase({checksumCommands:[sourceChecksumCase({exitCode:1,status:'failed'})]}));
 assert.ok(failed.receipts.some(x=>x.sourceChecksum?.matched===false));assert.equal(verifyCodexRedGreen(failed,pins).proven,false);
 const missing=makeCase({checksumCommands:[sourceChecksumCase()]});missing.ledger.pop();
 const r=extract(missing);
 assert.ok(r.receipts.some(x=>x.sourceChecksum?.matched===false),'never fall back to older trusted witness');
 assert.equal(verifyCodexRedGreen(r,pins).proven,false);
 for(const options of [{omitLedger:true},{checksumCommands:[sourceChecksumCase({when:'beforeWitness'})]},
  {checksumCommands:[sourceChecksumCase({when:'afterWrite'})]},{opaqueCommand:true},{lateMutation:true}]){
  const blocked=extract(makeCase({checksumCommands:[sourceChecksumCase()],...options}));
  assert.ok(blocked.receipts.some(x=>x.sourceChecksum?.matched===false),JSON.stringify(options));
  assert.equal(verifyCodexRedGreen(blocked,pins).proven,false);
 }
});

test('source checksum rejects overlapping native operations and invalid typed exits',()=>{
 for(const pendingAtEnd of [false,true]){
  const x=makeCase({lateMutation:true,checksumCommands:[sourceChecksumCase()]});
  const rows=x.events;
  const start=rows.findIndex(e=>e.type==='stdout'&&JSON.parse(e.data).type==='item.started'&&JSON.parse(e.data).item?.command===wrapped(sourceChecksumPayload));
  const editStart=start-2;
  assert.equal(JSON.parse(rows[editStart].data).item.type,'file_change');
  // Native edit began before the checksum and finishes either during or
  // after it. No paired witness start sequences occur after these edits.
  const done=rows.splice(editStart+1,1)[0];rows.splice(start+(pendingAtEnd?1:0),0,done);
  rows.forEach((v,i)=>{v.seq=i+1;v.ts=time(i+1)});
  const r=extract(x);
  assert.ok(r.receipts.some(v=>v.sourceChecksum?.matched===false));
  assert.equal(verifyCodexRedGreen(r,pins).proven,false);
 }
 for(const mutate of [i=>{delete i.exit_code},i=>{i.exit_code='0'},i=>{i.status='failed'},i=>{i.command=wrapped(sourceChecksumPayload+' && pwd')}]){
  const x=makeCase({checksumCommands:[sourceChecksumCase()]});
  for(const e of x.events){if(e.type!=='stdout')continue;const f=JSON.parse(e.data);if(f.type==='item.completed'&&f.item?.command===wrapped(sourceChecksumPayload)){mutate(f.item);e.data=JSON.stringify(f)}}
  assert.throws(()=>extract(x),/exit|status|pair/);
 }
});
