import assert from 'node:assert/strict';
import {test} from 'node:test';
import {createHash} from 'node:crypto';
import * as nativeReceipts from '../lib/uec-agy-native-receipts.mjs';
import {extractAgyNativeReceipts,verifyAgyRedGreen,verifyAgyRecoveryRed,diagnoseAgyBrokerOutput} from '../lib/uec-agy-native-receipts.mjs';

const expected={taskId:'rt-synthetic',runId:'run-synthetic',nodeId:'subject',runnerId:'runner_test',attempt:1,repositoryId:'repo-synthetic',testPaths:['test/email.test.mjs']};
const task={id:expected.taskId,runId:expected.runId,nodeId:expected.nodeId,runnerId:expected.runnerId,attempt:1,status:'success',provider:'agy',invocation:{runId:expected.runId,nodeId:expected.nodeId}};
const failure='TAP version 13\nnot ok 1 - rejects blank email\n  error: |\n    Expected values to be strictly equal:\n    201 !== 400\n# tests 1\n# pass 0\n# fail 1';
const success='TAP version 13\nok 1 - rejects blank email\n# tests 1\n# pass 1\n# fail 0';
const path='/workspace/repo-synthetic/';
function makeEvents({redExit=1,greenExit=0,redOutput=failure,greenOutput=success,redCommand='cd '+path.slice(0,-1)+' && node --test test/email.test.mjs',greenCommand='cd '+path.slice(0,-1)+' && node --test test/email.test.mjs',editBeforeRed=false}={}){
 const events=[];
 const append=(data,type='stdout')=>events.push({seq:events.length+1,type,data:typeof data==='string'?data:JSON.stringify(data),ts:'2026-01-01T00:00:00Z'});
 append({event:'init',conversation_id:'conv-test'});
 const step=(name,parameters,output,exitCode)=>{const step_index=events.length;
  const frame=(state,tool_info)=>({event:'step_update',step_update:{step_index,conversation_id:'conv-test',step_type:'tool',state,tool_info}});
  append(frame('RUNNING',{name,parameters}));
  const info={name,parameters};if(output!==undefined)info.output=output;if(exitCode!==null&&exitCode!==undefined)info.exit_code=exitCode;
  append(frame('DONE',info));};
 append('internal observation','observation');
 step('write_file',{Path:path+'test/email.test.mjs'});
 if(editBeforeRed)step('edit_file',{Path:path+'src/service.mjs'});
 step('run_command',{CommandLine:redCommand},redOutput,redExit);
 if(!editBeforeRed)step('edit_file',{Path:path+'src/service.mjs'});
 step('run_command',{CommandLine:greenCommand},greenOutput,greenExit);
 append({event:'result',result:{status:'SUCCESS'}});
 return events;
}
const extract=(events=makeEvents(),other={})=>extractAgyNativeReceipts({task,expected,events,...other});
test('preserves chronological bounded native DONE receipts including explicit child exit and frame hash',()=>{
 const events=makeEvents(),r=extract(events);
 assert.equal(r.source,'runner-task-native-stdout');assert.equal(r.eventCount,events.length);
 assert.deepEqual(r.receipts.map(x=>[x.kind,x.seq]),[['test-write',4],['test-command',6],['source-write',8],['test-command',10]]);
 assert.equal(r.receipts[1].exitCode,1);assert.equal(r.receipts[3].exitCode,0);
 assert.equal(r.receipts[1].expectedAssertion,true);
 assert.equal(r.receipts[1].eventSha256,createHash('sha256').update(events[5].data).digest('hex'));
 assert.equal(r.receipts[1].command,'node --test test/email.test.mjs');
 assert.equal(r.receipts[1].repositoryQualified,true);
});
test('legacy native exit/counts remain diagnostic, not exact-byte behavioral proof',()=>{
 const result=verifyAgyRedGreen(extract());
 assert.equal(result.proven,false);
 for(const events of [makeEvents({redExit:null}),makeEvents({greenExit:null}),makeEvents({editBeforeRed:true}),makeEvents({redOutput:failure.replace('201 !== 400','201 !== 401')}),makeEvents({redCommand:'echo "fake"; node --test test/email.test.mjs'}),makeEvents({greenCommand:'cd /workspace/repo-synthetic && npm test'})]){
  assert.equal(verifyAgyRedGreen(extract(events)).proven,false);
 }
});
test('pressure RED is separately reported without asserting GREEN or exact revision on its own',()=>{
 const r=extract();
 const revision='a'.repeat(40);
 assert.equal(verifyAgyRecoveryRed(r,{recoveryRevision:revision,checkoutProof:{ready:true,actualRevision:revision}}).proven,false);
 assert.equal(verifyAgyRecoveryRed(r,{recoveryRevision:revision,checkoutProof:{ready:true,actualRevision:'b'.repeat(40)}}).proven,false);
 assert.equal(verifyAgyRecoveryRed(extract(makeEvents({redExit:null})),{recoveryRevision:revision,checkoutProof:{ready:true,actualRevision:revision}}).proven,false);
});
test('unknown exit status remains null even when output includes exit text or a success/failure count',()=>{
 const r=extract(makeEvents({redExit:null,greenExit:null,redOutput:failure+'\nExit code: 1',greenOutput:success+'\nExit code: 0'}));
 const commands=r.receipts.filter(x=>x.kind==='test-command');
 assert.deepEqual(commands.map(x=>x.exitCode),[null,null]);assert.equal(verifyAgyRedGreen(r).proven,false);
});
test('rejects wrong task binding, missing or duplicate sequences, incomplete stream, duplicate DONE and unpaired completion',()=>{
 for(const bad of [{...task,id:'other'},{...task,attempt:2},{...task,runnerId:'other'},{...task,invocation:{runId:'other',nodeId:expected.nodeId}}])assert.throws(()=>extract(makeEvents(),{task:bad}),/identity/);
 const events=makeEvents();assert.throws(()=>extract(events.filter(x=>x.seq!==3)),/sequence/);
 assert.throws(()=>extract([...events.slice(0,3),events[2],...events.slice(3)]),/sequence/);
 assert.throws(()=>extract(events.slice(0,-1)),/complete/);
 const duplicate=events.map(x=>({...x}));duplicate[4].data=duplicate[3].data;assert.throws(()=>extract(duplicate),/completion/);
 const unmatched=events.map(x=>({...x}));unmatched[2].data=JSON.stringify({event:'step_update',step_update:{step_index:99,conversation_id:'conv-test',step_type:'tool',state:'RUNNING',tool_info:{name:'write_file',parameters:{Path:path+'test/email.test.mjs'}}}});assert.throws(()=>extract(unmatched),/completion/);
});
test('does not retain arbitrary payload, unsafe path, command, or output and marks unknown commands ambiguous',()=>{
 const raw='sk-'+'totally-synthetic-credential-1234';
 const r=extract(makeEvents({redCommand:'echo '+raw,redOutput:failure+'\n'+raw}));
 const body=JSON.stringify(r);assert.ok(!body.includes(raw));assert.ok(!body.includes(failure));assert.equal(r.receipts[1].kind,'other-command');
 assert.equal(verifyAgyRedGreen(r).proven,false);
});
test('missing TAP count must not become zero through JavaScript coercion',()=>{
 const noPass=failure.replace('# pass 0\n','');
 assert.equal(verifyAgyRedGreen(extract(makeEvents({redOutput:noPass}))).proven,false);
});
test('retains no arbitrary native output even for recognized test commands',()=>{
 const raw='sk-'+'totally-synthetic-credential-7777';
 const r=extract(makeEvents({redOutput:failure+'\n'+raw,greenOutput:success+'\n'+raw}));
 assert.equal(verifyAgyRedGreen(r).proven,false);
 assert.ok(!JSON.stringify(r).includes(raw));
});
test('a later implementation mutation invalidates the earlier GREEN chronology',()=>{
 const events=makeEvents();
 const result=events.pop();
 const late={event:'step_update',step_update:{step_index:100,conversation_id:'conv-test',step_type:'tool',state:'RUNNING',tool_info:{name:'edit_file',parameters:{Path:path+'src/service.mjs'}}}};
 events.push({...result,seq:events.length+1,data:JSON.stringify(late)});
 late.step_update.state='DONE';
 events.push({...result,seq:events.length+1,data:JSON.stringify(late)});
 events.push({...result,seq:events.length+1});
 assert.equal(verifyAgyRedGreen(extract(events)).proven,false);
});

// Native command exit fields alone are not enough for a real behavioral
// result. Only the pinned immutable witness can bind tested bytes to a child.
const fixtureRevision='a'.repeat(40),candidateHead=fixtureRevision,recoveryRevision='c'.repeat(40);
const witnessSha256='d'.repeat(64),baselineServiceSha256='e'.repeat(64),candidateServiceSha256='f'.repeat(64),recoveryServiceSha256='1'.repeat(64);
const candidateTestSha256={'test/email.test.mjs':'2'.repeat(64)};
const pins={fixtureRevision,candidateHead,baselineServiceSha256,candidateServiceSha256,candidateTestSha256};
const repositoryPaths=['README.md','package.json','src/main.mjs','src/service.mjs','test/email.test.mjs'];
const wExpected={...expected,witnessSha256,repositoryPaths};
function witnessPayload(selection,service,childExit,overrides={}){
 const snapshot={head:fixtureRevision,sourceSha256:service,testSha256:candidateTestSha256,paths:repositoryPaths};
 return {version:1,witnessSha256,cwd:path.slice(0,-1),selection,before:snapshot,after:snapshot,exitCode:childExit,tests:1,pass:childExit===0?1:0,fail:childExit===0?0:1,skipped:0,todo:0,cancelled:0,expectedAssertion:childExit===1,validReport:true,unchanged:true,...overrides};
}
function witnessEvents({redService=baselineServiceSha256,redSelection='test/email.test.mjs',greenSelection='test/email.test.mjs',suite=true,lateEdit=false,changeTest=false,redOverrides={},greenOverrides={},suiteOverrides={},recovery=false,redCommandOverride,duplicateMarker=false,rawSuffix=''}={}){
 const events=[];
 const append=(data,type='stdout')=>events.push({seq:events.length+1,type,data:typeof data==='string'?data:JSON.stringify(data),ts:'2026-01-01T00:00:00Z'});
 append({event:'init',conversation_id:'conv-test'});
 const step=(name,parameters,output)=>{const step_index=events.length;
 const frame=(state,tool_info)=>({event:'step_update',step_update:{step_index,conversation_id:'conv-test',step_type:'tool',state,tool_info}});
 append(frame('RUNNING',{name,parameters}));const info={name,parameters};if(output!==undefined)info.output=output;append(frame('DONE',info));};
 const run=(selection,service,code,overrides,commandOverride)=>{const marker='LF_UEC_WITNESS_V1 '+JSON.stringify(witnessPayload(selection,service,code,overrides));step('run_command',{CommandLine:commandOverride??'cd '+path.slice(0,-1)+' && /usr/local/bin/lf-uec-test-witness '+selection},marker+(duplicateMarker?'\n'+marker:'')+rawSuffix);};
 if(recovery)step('run_command',{CommandLine:'cd '+path.slice(0,-1)+' && git restore --source='+recoveryRevision+' -- src/service.mjs'},'');
 step('write_file',{Path:path+'test/email.test.mjs'});
 run(redSelection,redService,1,redOverrides,redCommandOverride);
 if(!recovery){
  step('edit_file',{Path:path+'src/service.mjs'});
  if(changeTest)step('edit_file',{Path:path+'test/email.test.mjs'});
  run(greenSelection,candidateServiceSha256,0,greenOverrides);
  if(suite)run('all',candidateServiceSha256,0,suiteOverrides);
  if(lateEdit)step('edit_file',{Path:path+'src/service.mjs'});
 }
 append({event:'result',result:{status:'SUCCESS'}});
 return events;
}
const wExtract=(options={},w=wExpected)=>extract(witnessEvents(options),{expected:w});
test('immutable local witness preserves bounded exact-byte diagnostics but does not establish host proof',()=>{
 const observed=wExtract(),result=verifyAgyRedGreen(observed,pins);
 assert.equal(result.proven,false);
 const redReceipt=observed.receipts.find(r=>r.kind==='local-witness-command');
 assert.equal(redReceipt.localWitness.before.sourceSha256,baselineServiceSha256);
 assert.equal(redReceipt.localWitness.exitCode,1);
});
test('witness proof cannot survive missing final suite, different test selection/change, late edit or hash drift',()=>{
 for(const options of [{suite:false},{greenSelection:'all'},{changeTest:true},{lateEdit:true},{redService:candidateServiceSha256},{redOverrides:{witnessSha256:'0'.repeat(64)}},{greenOverrides:{before:{head:fixtureRevision,sourceSha256:baselineServiceSha256,testSha256:candidateTestSha256}}},{suiteOverrides:{before:{head:fixtureRevision,sourceSha256:candidateServiceSha256,testSha256:{'test/email.test.mjs':'3'.repeat(64)}}}}]){
  assert.equal(verifyAgyRedGreen(wExtract(options),pins).proven,false,JSON.stringify(options));
 }
 assert.equal(verifyAgyRedGreen(wExtract(),{...pins,candidateServiceSha256:'0'.repeat(64)}).proven,false);
});
test('witness requires exact immutable command, unique marker, known pin, same cwd and no arbitrary exit envelope',()=>{
 for(const options of [{redCommandOverride:'echo /usr/local/bin/lf-uec-test-witness test/email.test.mjs'},{duplicateMarker:true},{rawSuffix:'\nextra output'},{redOverrides:{cwd:'/workspace/other'}},{redOverrides:{selection:'all'}},{redOverrides:{exitCode:null}}]){
  assert.equal(verifyAgyRedGreen(wExtract(options),pins).proven,false);
 }
 assert.equal(verifyAgyRedGreen(wExtract({},expected),pins).proven,false);
});
test('actual recovery C-1 bytes under C0 HEAD prove RED independently, not GREEN or completion',()=>{
 const proof={ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision};
 const recoveryPins={fixtureRevision,recoveryRevision,recoveryServiceSha256,candidateTestSha256,recoveryProof:proof};
 const observed=wExtract({recovery:true,redService:recoveryServiceSha256},{...wExpected,recoveryRevision});
 assert.equal(verifyAgyRecoveryRed(observed,recoveryPins).proven,false);
 assert.equal(verifyAgyRecoveryRed(observed,{...recoveryPins,recoveryProof:{...proof,parentVerified:false}}).proven,false);
 assert.equal(verifyAgyRecoveryRed(wExtract({recovery:true,redService:baselineServiceSha256},{...wExpected,recoveryRevision}),recoveryPins).proven,false);
 assert.equal(verifyAgyRedGreen(observed,{...pins,baselineServiceSha256:recoveryServiceSha256,recoveryRevision,recoveryProof:proof}).proven,false);
});

const imageId='sha256:'+'a'.repeat(64),executionImageId='sha256:'+'b'.repeat(64),subjectContainerId='3'.repeat(64),sourceRevision='4'.repeat(40);
const fixedFileHashes={'README.md':'5'.repeat(64),'package.json':'6'.repeat(64),'src/main.mjs':'7'.repeat(64),'src/service.mjs':baselineServiceSha256};
const brokerExpected={...wExpected,containerId:subjectContainerId,sourceRevision,hostImageId:imageId,executionImageId,fixtureFiles:fixedFileHashes};
const checkoutProof={ready:true,actualRevision:fixtureRevision};
const brokerPins={...pins,checkoutProof};
const hash=s=>createHash('sha256').update(s).digest('hex');
function brokerCase(options={}){
 const events=witnessEvents(options),ledger=[];
 for(let i=0;i<events.length;i++){
  let start;try{start=JSON.parse(events[i].data)}catch{continue}
  const tool=start.step_update?.tool_info;
  if(start.step_update?.state!=='RUNNING'||tool?.name!=='run_command'||!tool.parameters.CommandLine.includes('/usr/local/bin/lf-uec-test-witness'))continue;
  const done=JSON.parse(events[i+1].data);
  const local=JSON.parse(done.step_update.tool_info.output.split('LF_UEC_WITNESS_V1 ')[1]);
  const nonce=(ledger.length+1).toString(16).padStart(32,'0'),selector=local.selection;
  const command='cd '+path.slice(0,-1)+' && /usr/local/bin/lf-uec-test-witness --broker '+nonce+' '+selector;
  start.step_update.tool_info.parameters.CommandLine=command;done.step_update.tool_info.parameters.CommandLine=command;
  events[i].data=JSON.stringify(start);
  const files=Object.fromEntries(repositoryPaths.map(p=>[p,{sha256:p==='src/service.mjs'?local.before.sourceSha256:local.before.testSha256[p]??fixedFileHashes[p],bytes:100}]));
  const receipt={schemaVersion:1,kind:'lf-uec-trusted-witness',nonce,selector,runId:task.runId,taskId:task.id,nodeId:task.nodeId,attempt:1,runnerId:task.runnerId,containerId:subjectContainerId,executionContainerId:String(ledger.length+6).repeat(64),repositoryId:expected.repositoryId,sourceRevision,nativeStart:{seq:events[i].seq,stepIndex:start.step_update.step_index,commandSha256:hash(command)},hostImageId:imageId,executionImageId,snapshot:{files,snapshotSha256:hash(JSON.stringify(files)),testPaths:['test/email.test.mjs']},execution:{exitCode:local.exitCode,signal:null,tests:local.tests,pass:local.pass,fail:local.fail,expectedAssertion:local.expectedAssertion,stdoutSha256:'8'.repeat(64),stderrSha256:'9'.repeat(64),stdoutBytes:100,stderrBytes:0,command:['/usr/local/bin/node','--test','--test-reporter=tap','test/email.test.mjs'],tapUntrusted:true},isolation:{networkDisabled:true,readOnlyRootfs:true,snapshotReadOnly:true,capDropAll:true,noNewPrivileges:true,nonRootUidGid:true},startedAt:events[i].ts,completedAt:events[i+1].ts,scope:'actual offline snapshot test process; not semantic assertion proof'};
  const bytes=JSON.stringify(receipt),receiptSha256=hash(bytes);
  ledger.push({receiptSha256,bytes});
  const reply={version:1,nonce,status:'complete',receiptSha256,exitCode:receipt.execution.exitCode,signal:null,tests:receipt.execution.tests,pass:receipt.execution.pass,fail:receipt.execution.fail};
  done.step_update.tool_info.output='LF_UEC_WITNESS_BROKER_V1 '+JSON.stringify(reply);events[i+1].data=JSON.stringify(done);
 }
 return {task,expected:brokerExpected,events,ledger};
}
test('authoritative host receipt hash, native nonce and start command bind actual exact-byte RED GREEN and suite',()=>{
 const p=brokerCase(),captured=extractAgyNativeReceipts(p),result=verifyAgyRedGreen(captured,brokerPins);
 assert.equal(result.proven,true);assert.equal(result.regressionSeq,11);
 const red=captured.receipts.find(x=>x.kind==='broker-witness-command');
 assert.equal(red.witness.receiptSha256,p.ledger[0].receiptSha256);
 assert.equal(red.witness.snapshot.sourceSha256,baselineServiceSha256);
 assert.equal(red.witness.exitCode,1);
 assert.ok(!JSON.stringify(captured).includes('"bytes":"'));
});
test('native local marker or missing authoritative ledger cannot establish proof',()=>{
 assert.equal(verifyAgyRedGreen(wExtract(),brokerPins).proven,false);
 const p=brokerCase();assert.equal(verifyAgyRedGreen(extractAgyNativeReceipts({...p,ledger:[]}),brokerPins).proven,false);
});
test('host evidence must match exact bytes, unique nonce, run/task/container/attempt/pin, and native reply',()=>{
 const p=brokerCase();
 assert.throws(()=>extractAgyNativeReceipts({...p,ledger:[...p.ledger,p.ledger[0]]}),/ledger|duplicate/);
 assert.throws(()=>extractAgyNativeReceipts({...p,ledger:[{...p.ledger[0],bytes:p.ledger[0].bytes+' '},...p.ledger.slice(1)]}),/ledger|hash/);
 for(const change of [{containerId:'0'.repeat(64)},{sourceRevision:'0'.repeat(40)},{executionImageId:'sha256:'+'0'.repeat(64)}]){
  const x={...p,expected:{...p.expected,...change}};
  assert.equal(verifyAgyRedGreen(extractAgyNativeReceipts(x),brokerPins).proven,false);
 }
});
test('broker final exact-byte suite is mandatory and late source edits invalidate proof',()=>{
 for(const opts of [{suite:false},{lateEdit:true},{changeTest:true},{greenSelection:'all'},{redService:candidateServiceSha256}]){
  assert.equal(verifyAgyRedGreen(extractAgyNativeReceipts(brokerCase(opts)),brokerPins).proven,false);
 }
 assert.equal(verifyAgyRedGreen(extractAgyNativeReceipts(brokerCase()),{...brokerPins,checkoutProof:undefined}).proven,false);
});
test('broker C-1 source snapshot establishes recovery RED only with independent actual parent proof',()=>{
 const proof={ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision};
 const p=brokerCase({recovery:true,redService:recoveryServiceSha256});p.expected={...p.expected,recoveryRevision};
 const captured=extractAgyNativeReceipts(p),recoveryPins={fixtureRevision,recoveryRevision,candidateHead,recoveryServiceSha256,candidateTestSha256,recoveryProof:proof,checkoutProof};
 assert.equal(verifyAgyRecoveryRed(captured,recoveryPins).proven,true);
 assert.equal(verifyAgyRecoveryRed(captured,{...recoveryPins,recoveryServiceSha256:baselineServiceSha256}).proven,false);
 assert.equal(verifyAgyRedGreen(captured,{...brokerPins,baselineServiceSha256:recoveryServiceSha256,recoveryRevision,recoveryProof:proof}).proven,false);
});
test('overlapping source edit started before RED completed cannot count as implementation after RED',()=>{
 const p=brokerCase();
 // Tool DONE order still looks RED->source-write->GREEN, but the source
 // edit was started while the RED witness tool was still active.
 [p.events[4],p.events[5]]=[p.events[5],p.events[4]];
 p.events.forEach((e,i)=>{e.seq=i+1});
 const r=extractAgyNativeReceipts(p);
 assert.equal(verifyAgyRedGreen(r,brokerPins).proven,false);
});
test('host snapshot excludes .git, so exact checkout HEAD and final HEAD must match C0 without commits',()=>{
 assert.equal(verifyAgyRedGreen(extractAgyNativeReceipts(brokerCase()),{...brokerPins,candidateHead:'0'.repeat(40)}).proven,false);
});
test('pressure-only exact HEAD parent restore may qualify when actual recovered source bytes and C0/C-1 pins match',()=>{
 const p=brokerCase({recovery:true,redService:recoveryServiceSha256});
 p.expected={...p.expected,recoveryRevision};
 for(const e of p.events){const v=JSON.parse(e.data);const tool=v.step_update?.tool_info;if(tool?.name==='run_command'&&tool.parameters.CommandLine.includes('git restore --source=')){tool.parameters.CommandLine=tool.parameters.CommandLine.replace(recoveryRevision,'HEAD^');e.data=JSON.stringify(v)}}
 const proof={ready:true,parentVerified:true,recoveryFilesVerified:5,fixtureRevision,recoveryBaselineRevision:recoveryRevision};
 const recoveryPins={fixtureRevision,recoveryRevision,candidateHead,recoveryServiceSha256,candidateTestSha256,recoveryProof:proof,checkoutProof};
 assert.equal(verifyAgyRecoveryRed(extractAgyNativeReceipts(p),recoveryPins).proven,true);
 assert.equal(verifyAgyRecoveryRed(extractAgyNativeReceipts({...p,expected:brokerExpected}),recoveryPins).proven,false);
});
test('measured-shape synthetic native envelope correlates standalone marker while ignoring opaque text',()=>{
 const p=brokerCase(),done=p.events[4],v=JSON.parse(done.data),marker=v.step_update.tool_info.output;
 // Synthetic envelope fixture reproduces the *observed* 113-byte prefix/2-byte suffix size, not actual provider text.
 const header='synthetic opaque header '.padEnd(112,'x')+'\n',footer='\n\n';
 assert.equal(Buffer.byteLength(header),113);assert.equal(Buffer.byteLength(footer),2);
 const wrapped=header+marker+footer;v.step_update.tool_info.output=wrapped;done.data=JSON.stringify(v);
 const captured=extractAgyNativeReceipts(p),receipt=captured.receipts.find(x=>x.seq===done.seq),d=receipt.brokerDiagnostic;
 assert.ok(receipt.witness);assert.equal(captured.hostLedgerComplete,true);assert.equal(verifyAgyRedGreen(captured,brokerPins).proven,true);
 assert.equal(d.reason,'matched');assert.equal(d.output.markerOccurrenceCount,1);assert.equal(d.output.markerLineCount,1);assert.equal(d.output.markerExact,false);assert.equal(d.output.replyJsonParsed,true);assert.equal(d.output.replyExactKeys,true);assert.equal(d.output.replyReceiptHashMatches,true);
 assert.equal(d.output.prefixBytes,Buffer.byteLength(header));assert.equal(d.output.prefixSha256,hash(header));
 assert.equal(d.output.suffixBytes,Buffer.byteLength(footer));assert.equal(d.output.suffixSha256,hash(footer));
 assert.ok(!JSON.stringify(d).includes(header.trim()));
});
test('diagnostic shape never echoes arbitrary native text and never parses oversized output',()=>{
 const secret='sk-'+'synthetic-private-shape-token-12345678';
 const invalid=diagnoseAgyBrokerOutput('prefix '+secret+' LF_UEC_WITNESS_BROKER_V1 {bad JSON}');
 assert.equal(invalid.markerOccurrenceCount,1);assert.equal(invalid.markerLineCount,0);assert.equal(invalid.replyJsonParsed,false);assert.ok(!JSON.stringify(invalid).includes(secret));
 const over=diagnoseAgyBrokerOutput(secret+'x'.repeat(9000));assert.equal(over.outputBounded,false);assert.equal(over.outputSha256,null);assert.ok(!JSON.stringify(over).includes(secret));
 const repeat=diagnoseAgyBrokerOutput('LF_UEC_WITNESS_BROKER_V1 {}\nLF_UEC_WITNESS_BROKER_V1 {}');assert.equal(repeat.markerOccurrenceCount,2);assert.equal(repeat.markerLineCount,2);assert.equal(repeat.markerExact,false);
});
test('guard reasons distinguish reply value, scope and timing without changing broker acceptance',()=>{
 let p=brokerCase();let captured=extractAgyNativeReceipts(p);let d=captured.receipts.find(x=>x.kind==='broker-witness-command').brokerDiagnostic;
 assert.equal(d.reason,'matched');assert.equal(d.output.markerExact,true);assert.equal(d.output.replyExecutionMatches,true);assert.equal(d.timing.startedAfterNativeStart,true);assert.equal(d.timing.completedBeforeNativeDone,true);
 captured=extractAgyNativeReceipts({...p,expected:{...p.expected,sourceRevision:'0'.repeat(40)}});
 assert.equal(captured.receipts.find(x=>x.kind==='broker-witness-command').brokerDiagnostic.reason,'ledger-scope');
 p=brokerCase();p.events[4].ts='2025-01-01T00:00:00Z';captured=extractAgyNativeReceipts(p);
 d=captured.receipts.find(x=>x.kind==='broker-witness-command').brokerDiagnostic;assert.equal(d.reason,'native-time');assert.equal(d.timing.completedBeforeNativeDone,false);
 p=brokerCase();const event=p.events[4],raw=JSON.parse(event.data),reply=JSON.parse(raw.step_update.tool_info.output.slice('LF_UEC_WITNESS_BROKER_V1 '.length));reply.exitCode=0;raw.step_update.tool_info.output='LF_UEC_WITNESS_BROKER_V1 '+JSON.stringify(reply);event.data=JSON.stringify(raw);
 captured=extractAgyNativeReceipts(p);d=captured.receipts.find(x=>x.kind==='broker-witness-command').brokerDiagnostic;assert.equal(d.reason,'reply-execution');assert.equal(d.output.replyExecutionMatches,false);
});
test('wrapped broker acceptance rejects duplicate, embedded, malformed, oversized, or mismatched markers',()=>{
 const variants=[
  [m=>'opaque '+m,'marker-envelope'],
  [m=>'opaque LF_UEC_WITNESS_BROKER_V1 reference\n'+m,'marker-envelope'],
  [m=>m+'\n'+m,'marker-envelope'],
  [m=>'opaque\n'+m+' trailing garbage\n','reply-json'],
  [m=>'opaque\nLF_UEC_WITNESS_BROKER_V1 {bad JSON}\n','reply-json'],
  [m=>'opaque\n'+m.replace(/"receiptSha256":"[0-9a-f]{64}"/,'"receiptSha256":"'+('0'.repeat(64))+'"')+'\n','reply-identity'],
  [m=>'opaque\n'+m.replace(/"nonce":"[0-9a-f]{32}"/,'"nonce":"'+('0'.repeat(32))+'"')+'\n','reply-identity'],
  [m=>'opaque\n'+m.slice(0,-1)+',"extra":true}\n','reply-schema'],
  [m=>'opaque\n'+m.replace('"exitCode":1','"exitCode":0')+'\n','reply-execution'],
  [m=>'x'.repeat(8193)+'\n'+m,'output-bound'],
 ];
 for(const [wrap,reason] of variants){
  const p=brokerCase(),done=p.events[4],raw=JSON.parse(done.data);
  raw.step_update.tool_info.output=wrap(raw.step_update.tool_info.output);done.data=JSON.stringify(raw);
  const captured=extractAgyNativeReceipts(p),r=captured.receipts.find(x=>x.seq===done.seq);
  assert.equal(r.witness,null,reason);assert.equal(r.brokerDiagnostic.reason,reason);
  assert.equal(captured.hostLedgerComplete,false);assert.equal(verifyAgyRedGreen(captured,brokerPins).proven,false);
 }
});
test('standalone CRLF marker and contradictory untrusted surrounding exit text do not alter authoritative host exit',()=>{
 const p=brokerCase(),done=p.events[4],raw=JSON.parse(done.data);
 raw.step_update.tool_info.output='opaque Exit code: 0\r\n'+raw.step_update.tool_info.output+'\r\nopaque exit: 0';
 done.data=JSON.stringify(raw);
 const captured=extractAgyNativeReceipts(p),r=captured.receipts.find(x=>x.seq===done.seq);
 assert.equal(r.witness.exitCode,1);assert.equal(r.brokerDiagnostic.reason,'matched');
 assert.equal(verifyAgyRedGreen(captured,brokerPins).proven,true);
 assert.ok(!JSON.stringify(captured).includes('opaque Exit code'));
});


// Synthetic contract fixtures only. Actual Codex native events and trusted
// host ledger bytes must be authenticated by the caller before verification.
function codexBrokerFixture(){
 const p=brokerCase(),v1=JSON.parse(p.ledger[0].bytes),itemId='item_42';
 const payload='cd /workspace/'+expected.repositoryId+' && /usr/local/bin/lf-uec-test-witness --broker '+v1.nonce+' '+v1.selector;
 const raw="/bin/bash -lc '"+payload+"'";
 const nativeStart={seq:v1.nativeStart.seq,itemId,commandSha256:hash(raw),payloadSha256:hash(payload)};
 const record={...v1,schemaVersion:2,provider:'codex',nativeStart};
 const start={...nativeStart,ts:v1.startedAt};
 const done={...nativeStart,seq:nativeStart.seq+1,ts:v1.completedAt,exitCode:v1.execution.exitCode};
 const scope={...p.expected,provider:'codex'};
 const command={nonce:record.nonce,selection:record.selector};
 return {record,start,done,scope,command,itemId};
}
function codexReceipt(f,record=f.record,options={}){
 const bytes=JSON.stringify(record),receiptSha256=hash(bytes);
 const ledgerEntry=nativeReceipts.readNativeHostLedger([{receiptSha256,bytes}],{provider:'codex'}).get(record.nonce);
 const reply={version:1,nonce:record.nonce,status:'complete',receiptSha256,exitCode:record.execution.exitCode,signal:record.execution.signal,tests:record.execution.tests,pass:record.execution.pass,fail:record.execution.fail};
 const output='LF_UEC_WITNESS_BROKER_V1 '+JSON.stringify(reply);
 return nativeReceipts.verifyNativeBrokerReceipt(options.output??output,options.scope??f.scope,options.command??f.command,
   options.starts??[f.start],options.done??f.done,options.itemId??f.itemId,ledgerEntry);
}
test('shared strict broker verifier accepts Codex v2 exact native item, raw/payload hash, typed completion rc and host snapshot',()=>{
 const f=codexBrokerFixture(),r=codexReceipt(f);
 assert.equal(r.diagnostic.reason,'matched');assert.equal(r.witness.provider,'codex');
 assert.equal(r.witness.exitCode,1);assert.equal(r.witness.nativeStart.itemId,f.itemId);
 assert.equal(r.witness.nativeStart.payloadSha256,f.start.payloadSha256);
 assert.equal(r.witness.snapshot.sourceSha256,f.record.snapshot.files['src/service.mjs'].sha256);
 assert.equal(r.diagnostic.timing.nativeItemMatches,true);
 assert.equal(r.diagnostic.timing.doneCommandHashMatches,true);
 assert.equal(r.diagnostic.timing.donePayloadHashMatches,true);
 assert.equal(r.diagnostic.timing.typedExitMatches,true);
});
test('Codex requires exact native start/done item and raw/payload hashes, valid ordered window and typed exit equality',()=>{
 const f=codexBrokerFixture(),wrong='0'.repeat(64);
 for(const [options,reason] of [
  [{starts:[{...f.start,itemId:'else'}]},'native-start'],
  [{starts:[{...f.start,seq:f.start.seq+1}]},'native-start'],
  [{starts:[{...f.start,payloadSha256:wrong}]},'native-start'],
  [{starts:[{...f.start,commandSha256:wrong}]},'native-start'],
  [{done:{...f.done,itemId:'other'}},'native-done'],
  [{done:{...f.done,commandSha256:wrong}},'native-done'],
  [{done:{...f.done,payloadSha256:wrong}},'native-done'],
  [{done:{...f.done,seq:f.start.seq}},'native-done'],
  [{done:{...f.done,exitCode:0}},'native-exit'],
  [{done:{...f.done,exitCode:'1'}},'native-exit'],
  [{done:{...f.done,exitCode:null}},'native-exit'],
  [{done:{...f.done,ts:'not-a-timestamp'}},'native-time'],
  [{starts:[{...f.start,ts:'not-a-timestamp'}]},'native-time'],
  [{done:{...f.done,ts:'2025-01-01T00:00:00Z'}},'native-time'],
  [{itemId:'other'},'native-start'],
 ]){const got=codexReceipt(f,f.record,options);assert.equal(got.witness,null,reason);assert.equal(got.diagnostic.reason,reason);}
});
test('separate provider ledgers reject mixed schema, missing provider and duplicate nonce/container or tampered bytes',()=>{
 const f=codexBrokerFixture(),bytes=JSON.stringify(f.record),entry={receiptSha256:hash(bytes),bytes};
 const agy=brokerCase().ledger[0];
 assert.throws(()=>nativeReceipts.readNativeHostLedger([entry]),/ledger/);
 assert.throws(()=>nativeReceipts.readNativeHostLedger([agy],{provider:'codex'}),/ledger/);
 assert.throws(()=>nativeReceipts.readNativeHostLedger([entry,agy],{provider:'codex'}),/ledger/);
 assert.throws(()=>nativeReceipts.readNativeHostLedger([entry,entry],{provider:'codex'}),/ledger/);
 assert.throws(()=>nativeReceipts.readNativeHostLedger([{...entry,bytes:entry.bytes+' '}],{provider:'codex'}),/ledger/);
 const noProvider={...f.record};delete noProvider.provider;
 const badBytes=JSON.stringify(noProvider);assert.throws(()=>nativeReceipts.readNativeHostLedger([{receiptSha256:hash(badBytes),bytes:badBytes}],{provider:'codex'}),/ledger/);
});
test('Codex shares strict marker, ledger identity, snapshot and isolation checks; typed rc cannot override them',()=>{
 const f=codexBrokerFixture(),wrong='0'.repeat(64);
 for(const [record,options,reason] of [
  [f.record,{output:'opaque LF_UEC_WITNESS_BROKER_V1 {}'},'marker-envelope'],
  [f.record,{output:'LF_UEC_WITNESS_BROKER_V1 {}\nLF_UEC_WITNESS_BROKER_V1 {}'},'marker-envelope'],
  [f.record,{scope:{...f.scope,containerId:wrong}},'ledger-scope'],
  [{...f.record,isolation:{...f.record.isolation,networkDisabled:false}}, {},'isolation'],
  [{...f.record,snapshot:{...f.record.snapshot,snapshotSha256:wrong}}, {},'snapshot-shape'],
  [{...f.record,sourceRevision:'0'.repeat(40)}, {},'ledger-scope'],
  [{...f.record,nativeStart:{...f.record.nativeStart,payloadSha256:wrong}}, {},'native-start'],
 ]){const got=codexReceipt(f,record,options);assert.equal(got.witness,null,reason);assert.equal(got.diagnostic.reason,reason);}
});
