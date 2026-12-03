import test from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {summarizeAgyFailureDiagnostics as summarize} from '../lib/uec-agy-failure-diagnostics.mjs';

const sha=s=>createHash('sha256').update(s).digest('hex');
const expected={taskId:'rt-synthetic',runId:'run-synthetic',nodeId:'subject',runnerId:'runner_test',attempt:1};
const task={id:expected.taskId,runId:expected.runId,nodeId:expected.nodeId,runnerId:expected.runnerId,attempt:1,provider:'agy',status:'failed',exitCode:3,error:'exit status 3',invocation:{runId:expected.runId,nodeId:expected.nodeId}};
const ts='2026-12-03T12:00:00.000Z';
const frame=(seq,raw,type='stdout')=>({seq,type,ts,data:typeof raw==='string'?raw:JSON.stringify(raw)});
const init=(seq=1)=>frame(seq,{event:'init',conversation_id:'c-1'});
const step=(seq,index,stepType,extras={})=>frame(seq,{event:'step_update',step_update:{step_index:index,conversation_id:'c-1',step_type:stepType,...extras}});
const finish=(seq,extra={})=>frame(seq,{event:'result',result:{status:'FAILED',...extra}});
const analyze=(events,t=task,e=expected)=>summarize({task:t,expected:e,events});
const diagnostic=(result,source)=>result.diagnostics.find(x=>x.source===source);
const privateText='DO_NOT_RETAIN_opaque-secret_token';

// Synthetic event fixtures mirror the native translator contract, not live evidence.
test('failure projection separates process exit, native provider errors, stderr and tool errors without leaking text',()=>{
 const nested={message:{error:'quota exceeded '+privateText},extra:privateText};
 const events=[init(),step(2,1,'error_message',{error:nested}),step(3,2,'tool',{state:'DONE',tool_info:{error:'permission denied '+privateText,output:'rate limit '+privateText}}),frame(4,'connect ECONNREFUSED '+privateText,'stderr'),finish(5,{error:{message:'quota exhausted '+privateText},response:'authentication failed '+privateText})];
 const result=analyze(events);
 assert.equal(result.valid,true);assert.equal(result.taskStatus,'failed');assert.equal(result.processExitCode,3);assert.equal(result.nativeCoverage,'complete');assert.equal(result.nativeResultStatus,'FAILED');
 assert.equal(result.eventCount,5);assert.equal(result.fieldCount,5);assert.equal(result.omittedFields,0);
 assert.deepEqual(result.sourceCounts,{'task.error':1,stderr:1,'step.error':1,'tool_info.error':1,'result.error':1});
 assert.deepEqual(result.providerClassification,{status:'SINGLE_HEURISTIC',categories:['PROVIDER_QUOTA']});
 assert.deepEqual(diagnostic(result,'task.error').categories,['UNRECOGNIZED']);
 assert.deepEqual(diagnostic(result,'tool_info.error').categories,['UNRECOGNIZED']);
 assert.deepEqual(diagnostic(result,'stderr').categories,['PROVIDER_NETWORK']);
 assert.deepEqual(diagnostic(result,'step.error'),{source:'step.error',seq:2,shape:'object',byteLength:Buffer.byteLength(JSON.stringify(nested)),sha256:sha(JSON.stringify(nested)),scanTruncated:false,categories:['PROVIDER_QUOTA']});
 assert.equal(result.conversationSha256,sha('c-1'));assert.match(result.streamSha256,/^[a-f0-9]{64}$/);assert.match(result.fieldStreamSha256,/^[a-f0-9]{64}$/);
 assert.ok(!JSON.stringify(result).includes(privateText)); assert.ok(!JSON.stringify(result).includes('permission denied'));
});

test('bare exit 3, arbitrary ordinary output and response cannot classify a provider',()=>{
 const result=analyze([init(),step(2,0,'agent_response',{text_delta:'rate limit quota '+privateText}),step(3,1,'tool',{state:'DONE',tool_info:{output:'429 Too Many Requests '+privateText}}),finish(4,{response:'quota exceeded '+privateText})]);
 assert.equal(result.valid,true);assert.equal(result.processExitCode,3);assert.equal(result.nativeCoverage,'complete');
 assert.deepEqual(result.providerClassification,{status:'UNRECOGNIZED',categories:[]});
 assert.equal(diagnostic(result,'result.error').shape,'missing');assert.equal(diagnostic(result,'result.error').sha256,null);
 assert.ok(!JSON.stringify(result).includes(privateText));
});

test('bounded valid preflight failure and truncated live stream remain explicit, never invent native result',()=>{
 const startup=analyze([frame(1,'No space left on device '+privateText,'stderr')],{...task,exitCode:undefined});
 assert.equal(startup.valid,true);assert.equal(startup.nativeCoverage,'no-stdout');assert.equal(startup.nativeResultStatus,null);assert.equal(startup.processExitCode,null);
 assert.deepEqual(diagnostic(startup,'stderr').categories,['RESOURCE_QUOTA']);assert.deepEqual(startup.providerClassification,{status:'UNRECOGNIZED',categories:[]});
 const partial=analyze([init(),step(2,1,'error_message',{error:'TLS handshake failure'})]);
 assert.equal(partial.valid,true);assert.equal(partial.nativeCoverage,'incomplete');assert.equal(partial.nativeResultStatus,null);
 assert.deepEqual(partial.providerClassification,{status:'SINGLE_HEURISTIC',categories:['PROVIDER_NETWORK']});
});

test('unknown native result status and non-string diagnostic shape are explicit and hashed without leakage',()=>{
 const status='UNKNOWN_'+privateText;
 const error=[privateText,429];
 const result=analyze([init(),finish(2,{status,error})]);
 assert.equal(result.valid,true);assert.equal(result.nativeResultStatus,'UNKNOWN');
 assert.deepEqual(result.nativeResultStatusInfo,{byteLength:Buffer.byteLength(status),sha256:sha(status)});
 assert.deepEqual(diagnostic(result,'result.error'),{source:'result.error',seq:2,shape:'array',byteLength:Buffer.byteLength(JSON.stringify(error)),sha256:sha(JSON.stringify(error)),scanTruncated:false,categories:['UNRECOGNIZED']});
 assert.ok(!JSON.stringify(result).includes(privateText));
});

test('conflicting explicitly native categories remain ambiguous; disk quota is not provider quota',()=>{
 const result=analyze([init(),step(2,1,'error_message',{error:'disk quota exceeded'}),finish(3,{error:{message:'Too many requests; invalid API key',code:429}})]);
 assert.equal(result.valid,true);
 assert.deepEqual(diagnostic(result,'step.error').categories,['RESOURCE_QUOTA']);
 assert.deepEqual(diagnostic(result,'result.error').categories,['PROVIDER_AUTH','PROVIDER_RATE_LIMIT']);
 assert.deepEqual(result.providerClassification,{status:'AMBIGUOUS',categories:['PROVIDER_AUTH','PROVIDER_RATE_LIMIT','RESOURCE_QUOTA']});
});

test('classification uses bounded recognized fields, independent of unknown values and total retained count',()=>{
 const errors=Array.from({length:70},(_,i)=>step(i+2,i,'error_message',{error:{notRecognized:'authentication failed '+privateText}}));
 const large='q'.repeat(33000)+' quota exceeded '+privateText;
 const result=analyze([init(),...errors,finish(72,{error:large})]);
 assert.equal(result.valid,true);assert.equal(result.fieldCount,72);assert.equal(result.diagnostics.length,64);assert.equal(result.omittedFields,8);
 assert.equal(result.sourceCounts['step.error'],70);assert.equal(result.sourceCounts['result.error'],1);
 assert.deepEqual(result.providerClassification,{status:'UNRECOGNIZED',categories:[]});
 const oversized=analyze([init(),finish(2,{error:large})]);
 assert.equal(diagnostic(oversized,'result.error').scanTruncated,true);assert.equal(diagnostic(oversized,'result.error').byteLength,Buffer.byteLength(large));assert.equal(diagnostic(oversized,'result.error').sha256,sha(large));
 assert.deepEqual(diagnostic(oversized,'result.error').categories,['UNRECOGNIZED']);
 assert.ok(!JSON.stringify(result).includes(privateText));
});

test('rejects wrong identities, missing/duplicate sequence, malformed native/stdout, contradictory conversation and bounds',()=>{
 const valid=[init(),finish(2)];
 const malformed=[
  [valid,{...task,runnerId:'wrong'}], [valid,{...task,provider:'codex'}], [valid,{...task,invocation:{runId:'wrong',nodeId:'subject'}}], [valid,{...task,status:'running'}], [valid,{...task,exitCode:'3'}], [valid,{...task,error:{message:privateText}}],
  [undefined],[[]],[[init(),finish(3)]],[[init(),finish(1)]],[[init(),{...finish(2),ts:'bad'}]],[[init(),frame(2,'bad '+privateText)]],[[init(),frame(2,{event:'step_update',step_update:{step_type:'error_message',step_index:1,conversation_id:'c-other',error:privateText}})]],[[init(),finish(2),finish(3)]],[[init(),frame(2,{event:'result',result:{}})]],[[init(),frame(2,'x'.repeat(1024*1024+1),'stderr')]],[[init(),frame(2,{event:'mystery',value:privateText})]]
 ];
 for(const [events,t] of malformed){const r=analyze(events,t);assert.equal(r.valid,false);assert.equal(typeof r.reason,'string');assert.ok(!JSON.stringify(r).includes(privateText));assert.equal(Object.hasOwn(r,'diagnostics'),false);}
});

test('native success on failed process is not reclassified from result.response or success error field',()=>{
 const result=analyze([init(),finish(2,{status:'SUCCESS',response:privateText,error:'quota exceeded'})]);
 assert.equal(result.valid,true);assert.equal(result.nativeResultStatus,'SUCCESS');assert.equal(result.taskStatus,'failed');assert.equal(result.processExitCode,3);
 assert.equal(result.sourceCounts['result.error'],0);assert.deepEqual(result.providerClassification,{status:'UNRECOGNIZED',categories:[]});
});

test('accepts Runner exit -1 sentinel without attributing a provider cause; invalid top-level input is fail-closed',()=>{
 const result=analyze([frame(1,'unrecognized process startup failure','stderr')],{...task,exitCode:-1});
 assert.equal(result.valid,true);assert.equal(result.processExitCode,-1);assert.deepEqual(result.providerClassification,{status:'UNRECOGNIZED',categories:[]});
 for(const input of [null,[],true,undefined])assert.equal(summarize(input).valid,false);
});

test('retains aggregate categories and byte counts for omitted diagnostics, including exact decoded UTF-8 bytes',()=>{
 const errors=Array.from({length:65},(_,i)=>step(i+2,i,'error_message',{error:'lỗi chưa xác định'}));
 const events=[init(),...errors,finish(67,{error:'quota exceeded'})];
 const result=analyze(events);
 assert.equal(result.valid,true);assert.equal(result.diagnostics.length,64);assert.equal(result.omittedFields,3);
 assert.equal(result.streamByteLength,events.reduce((n,e)=>n+Buffer.byteLength(e.data),0));
 assert.equal(result.fieldByteLength,Buffer.byteLength(task.error)+65*Buffer.byteLength('lỗi chưa xác định')+Buffer.byteLength('quota exceeded'));
 assert.equal(result.sourceCategoryCounts['step.error'].UNRECOGNIZED,65);assert.equal(result.sourceCategoryCounts['result.error'].PROVIDER_QUOTA,1);
 assert.deepEqual(result.providerClassification,{status:'SINGLE_HEURISTIC',categories:['PROVIDER_QUOTA']});
 const altered=analyze([...events.slice(0,-1),finish(67,{error:'quota exceeded!'})]);
 assert.notEqual(result.fieldStreamSha256,altered.fieldStreamSha256);assert.notEqual(result.streamSha256,altered.streamSha256);
});
