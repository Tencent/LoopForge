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
function makeCase({lateMutation=false,opaqueCommand=false,unknownMcp=false,redCode=1,redStatus='failed',redExitMissing=false,redExitString=false,redWrapper=null,omitLedger=false,extraNativeNonce=false,extraMarker=false,changeTest=false,wrongGate=false,recovery=false,mutationBeforeRed=false,parentLookup=null}={}){
 const events=[],ledger=[];let id=0;
 const append=(raw,type='stdout')=>{const seq=events.length+1;events.push({seq,type,data:typeof raw==='string'?raw:JSON.stringify(raw),ts:time(seq)});return events.at(-1)};
 append({type:'thread.started',thread_id:'thread-synthetic'});append({type:'turn.started'});append('synthetic private observation','observation');
 const frame=(phase,item)=>append({type:'item.'+phase,item});
 const file=(p,kind='update')=>{const item={id:'item_'+(++id),type:'file_change',changes:[{path:p,kind}]};frame('started',{...item,status:'in_progress'});frame('completed',{...item,status:'completed'})};
 const command=(payload,exitCode=0,status=exitCode===0?'completed':'failed',output='synthetic command output')=>{const item={id:'item_'+(++id),type:'command_execution',command:wrapped(payload)};frame('started',{...item,aggregated_output:'',exit_code:null,status:'in_progress'});frame('completed',{...item,aggregated_output:output,exit_code:exitCode,status})};
 const broker=(index,selection,service,code,{status=code===0?'completed':'failed',missingExit=false,stringExit=false,wrapperOverride=null,duplicateMarker=false}={})=>{
  const n=nonce(index),payload='cd '+repo+' && /usr/local/bin/lf-uec-test-witness --broker '+n+' '+selection;
  const command=wrapperOverride??wrapped(payload),itemId='item_'+(++id),item={id:itemId,type:'command_execution',command};
  const start=frame('started',{...item,aggregated_output:'',exit_code:null,status:'in_progress'});
  const doneSeq=events.length+1,files=Object.fromEntries(paths.map(p=>[p,{sha256:p==='src/service.mjs'?service:candidateTestSha256[p]??fixtureFiles[p],bytes:100}]));
  const receipt={schemaVersion:2,kind:'lf-uec-trusted-witness',provider:'codex',nonce:n,selector:selection,runId:expected.runId,taskId:expected.taskId,nodeId:expected.nodeId,attempt:1,runnerId:expected.runnerId,containerId,executionContainerId:String(index).repeat(64),repositoryId,sourceRevision,nativeStart:{seq:start.seq,itemId,commandSha256:hash(wrapped(payload)),payloadSha256:hash(payload)},hostImageId,executionImageId,snapshot:{files,snapshotSha256:hash(JSON.stringify(files)),testPaths:[firstTest,existingTest]},execution:{exitCode:code,signal:null,tests:selection==='all'?2:1,pass:code===0?(selection==='all'?2:1):0,fail:code===0?0:1,expectedAssertion:code===1,stdoutSha256:'d'.repeat(64),stderrSha256:'e'.repeat(64),stdoutBytes:100,stderrBytes:0,command:['/usr/local/bin/node','--test','--test-reporter=tap',...(selection==='all'?[firstTest,existingTest]:[selection])],tapUntrusted:true},isolation:{networkDisabled:true,readOnlyRootfs:true,snapshotReadOnly:true,capDropAll:true,noNewPrivileges:true,nonRootUidGid:true},startedAt:start.ts,completedAt:time(doneSeq),scope:'actual offline snapshot test process; not semantic assertion proof'};
  const bytes=JSON.stringify(receipt),receiptSha256=hash(bytes);if(!omitLedger)ledger.push({receiptSha256,bytes});
  const response={version:1,nonce:n,status:'complete',receiptSha256,exitCode:receipt.execution.exitCode,signal:null,tests:receipt.execution.tests,pass:receipt.execution.pass,fail:receipt.execution.fail};
  const marker='LF_UEC_WITNESS_BROKER_V1 '+JSON.stringify(response);
  frame('completed',{...item,aggregated_output:marker+(duplicateMarker?'\n'+marker:''),...(missingExit?{}:{exit_code:stringExit?String(code):code}),status});
 };
 command('cd '+repo+' && pwd');file(repo+'/'+firstTest,'add');
 if(parentLookup)command(parentLookup.payload??'cd '+repo+' && git rev-parse HEAD^',parentLookup.exitCode??0,parentLookup.status,parentLookup.output??recoveryRevision+'\n');
 if(recovery)command('cd '+repo+' && git restore --source='+recoveryRevision+' -- src/service.mjs');
 if(mutationBeforeRed)file(repo+'/src/service.mjs');
 broker(1,firstTest,recovery?recoveryServiceSha256:baselineServiceSha256,redCode,{status:redStatus,missingExit:redExitMissing,stringExit:redExitString,wrapperOverride:redWrapper,duplicateMarker:extraMarker});
 if(!recovery){file(repo+'/src/service.mjs');if(changeTest)file(repo+'/'+firstTest);broker(2,firstTest,candidateServiceSha256,0);broker(3,'all',candidateServiceSha256,0)}
 if(extraNativeNonce)broker(1,firstTest,baselineServiceSha256,1);
 if(opaqueCommand)command('echo secret-opaque; node --test');
 if(lateMutation)file(repo+'/src/service.mjs');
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
