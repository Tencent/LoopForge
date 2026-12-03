// Diagnostic-only projection of authenticated AGY RunnerTaskEvent failures.
// The caller MUST obtain exact terminal task metadata and the complete events
// response from the same authenticated Runner session before stage cleanup.
// RunnerTaskEvent has no taskId field: this pure helper cannot authenticate
// transport/Runner identity or prove model behavior, cause, or certification.
import {createHash} from 'node:crypto';
const sha=s=>createHash('sha256').update(s).digest('hex');
const plain=x=>x!==null&&typeof x==='object'&&!Array.isArray(x)&&[Object.prototype,null].includes(Object.getPrototypeOf(x));
const safeId=x=>typeof x==='string'&&/^[A-Za-z0-9_-]{1,128}$/.test(x);
const has=(value,key)=>Object.hasOwn(value,key);
const MAX_EVENTS=10000,MAX_EVENT_BYTES=1024*1024,MAX_STREAM_BYTES=32*1024*1024,MAX_SCAN_BYTES=32*1024,MAX_FIELDS=64;
const eventTypes=new Set(['stdout','stderr','system','observation']);
const invalid=reason=>({valid:false,reason});
const shapeOf=value=>value===undefined?'missing':value===null?'null':Array.isArray(value)?'array':typeof value;

// Match only known error-bearing fields. Do not inspect arbitrary object
// properties: the native translator's errorText traverses message/error/data/name.
// A bounded structured HTTP status is a heuristic, not evidence of root cause.
function errorScan(value,depth=0){
 if(depth>8)return {text:'',status:null,truncated:true};
 if(typeof value==='string')return {text:value,status:null,truncated:false};
 if(!plain(value))return {text:'',status:null,truncated:false};
 const status=['status','statusCode','code'].map(k=>value[k]).find(n=>Number.isInteger(n)&&n>=400&&n<=599)??null;
 for(const key of ['message','error',...(plain(value.data)?['data']:[]),'name']){
  const found=errorScan(value[key],depth+1);
  if(found.text||found.status!==null||found.truncated)return {...found,status:status??found.status};
 }
 return {text:'',status,truncated:false};
}
function categorize({text,status,truncated}){
 const categories=new Set();
 if(!truncated){
  const resource=/\b(?:disk quota|no space left|out of memory|oom(?:killed| kill)|enospc|edquot)\b/i.test(text);
  if(resource)categories.add('RESOURCE_QUOTA');
  if(status===429||/\b(?:rate[- ]limit(?:ed|ing)?|too many requests|http(?: status)?\s*[:=]?\s*429)\b/i.test(text))categories.add('PROVIDER_RATE_LIMIT');
  if((!resource&&/\b(?:quota (?:exceeded|exhausted|reached)|usage limit(?: exceeded| reached| exhausted)?)\b/i.test(text))||/\bprovider quota\b/i.test(text))categories.add('PROVIDER_QUOTA');
  if(status===401||status===403||/\b(?:unauthenticated|unauthori[sz]ed|authentication failed|authori[sz]ation failed|invalid (?:api[- ]?key|credentials|access token)|expired (?:access token|credentials))\b/i.test(text))categories.add('PROVIDER_AUTH');
  if(/\b(?:invalid model|unknown model|unsupported model|model (?:not found|unavailable|does not exist))\b/i.test(text))categories.add('MODEL_UNAVAILABLE');
  if((status>=500&&status<=599)||/\b(?:service unavailable|internal server error|http(?: status)?\s*[:=]?\s*5\d\d)\b/i.test(text))categories.add('PROVIDER_UNAVAILABLE');
  if(/\b(?:econnrefused|econnreset|enotfound|eai_again|dns (?:failure|error|lookup failed)|connection (?:refused|reset)|tls (?:handshake|certificate|error)|network (?:error|unreachable|failure))\b/i.test(text))categories.add('PROVIDER_NETWORK');
  if(/\b(?:timed out|timeout|deadline exceeded|etimedout)\b/i.test(text))categories.add('TIMEOUT');
  if(/\b(?:docker daemon|docker runtime|oci runtime|container runtime)\b/i.test(text))categories.add('DOCKER_RUNTIME');
  if(/\b(?:artifact missing|missing artifact|artifact not found)\b/i.test(text))categories.add('ARTIFACT_MISSING');
 }
 return categories.size?[...categories].sort():['UNRECOGNIZED'];
}
function diagnostic(source,seq,value){
 const shape=shapeOf(value);
 const serialized=typeof value==='string'?value:value===undefined?null:JSON.stringify(value);
 const byteLength=serialized===null?0:Buffer.byteLength(serialized);
 const scan=byteLength>MAX_SCAN_BYTES?{text:'',status:null,truncated:true}:errorScan(value);
 return {source,seq,shape,byteLength,sha256:serialized===null?null:sha(serialized),scanTruncated:scan.truncated,categories:categorize(scan)};
}

export function summarizeAgyFailureDiagnostics(input){
 try{
  if(!plain(input))return invalid('invalid diagnostic input');
  const {task,expected,events}=input;
  if(!plain(task)||!plain(expected)||!['taskId','runId','nodeId','runnerId'].every(k=>safeId(expected[k]))||expected.attempt!==1||task.id!==expected.taskId||task.runId!==expected.runId||task.nodeId!==expected.nodeId||task.runnerId!==expected.runnerId||task.attempt!==expected.attempt||task.provider!=='agy'||task.status!=='failed'||task.invocation?.runId!==expected.runId||task.invocation?.nodeId!==expected.nodeId)return invalid('task identity or terminal status mismatch');
  const exitCode=task.exitCode??null;
  if(exitCode!==null&&(!Number.isSafeInteger(exitCode)||exitCode<-1||exitCode>255))return invalid('invalid process exit code');
  if(task.error!==undefined&&(typeof task.error!=='string'||Buffer.byteLength(task.error)>MAX_EVENT_BYTES))return invalid('invalid task error field');
  if(!Array.isArray(events)||events.length===0||events.length>MAX_EVENTS)return invalid('invalid event sequence bound');
  let bytes=0,stdout=0,conversation=null,nativeResultStatus=null,nativeResultStatusInfo=null,fieldCount=0,fieldByteLength=0;
  const stream=createHash('sha256'),fieldStream=createHash('sha256'),diagnostics=[],providerCategories=new Set();
  const sourceCounts={'task.error':0,stderr:0,'step.error':0,'tool_info.error':0,'result.error':0};
  const sourceCategoryCounts=Object.fromEntries(Object.keys(sourceCounts).map(source=>[source,{}]));
  const add=(source,seq,value)=>{
   const d=diagnostic(source,seq,value);sourceCounts[source]++;fieldCount++;fieldByteLength+=d.byteLength;
   for(const category of d.categories)sourceCategoryCounts[source][category]=(sourceCategoryCounts[source][category]??0)+1;
   fieldStream.update(JSON.stringify(d)+'\n');
   if(diagnostics.length<MAX_FIELDS)diagnostics.push(d);
   // Only explicitly designated native provider-error fields contribute to
   // this aggregate. Stderr, task.error and tool errors remain separate
   // diagnostic sources; candidate/tool output may be adversarial.
   if(source==='step.error'||source==='result.error')for(const category of d.categories)if(category!=='UNRECOGNIZED')providerCategories.add(category);
  };
  add('task.error',null,task.error);
  for(const [index,event] of events.entries()){
   if(!plain(event)||event.seq!==index+1||!eventTypes.has(event.type)||typeof event.data!=='string'||typeof event.ts!=='string'||event.ts.length>64||!Number.isFinite(Date.parse(event.ts)))return invalid('event sequence or shape mismatch');
   const size=Buffer.byteLength(event.data);bytes+=size;
   if(size>MAX_EVENT_BYTES||bytes>MAX_STREAM_BYTES)return invalid('event byte bound exceeded');
   stream.update(JSON.stringify([event.seq,event.type,event.ts,sha(event.data)])+'\n');
   if(event.type==='stderr'){add('stderr',event.seq,event.data);continue;}
   if(event.type!=='stdout')continue;
   stdout++;
   let raw;try{raw=JSON.parse(event.data)}catch{return invalid('invalid native stdout frame');}
   if(!plain(raw)||nativeResultStatus!==null)return invalid('invalid native stream completion');
   if(raw.event==='init'){
    if(conversation!==null||!safeId(raw.conversation_id))return invalid('native init identity mismatch');
    conversation=raw.conversation_id;continue;
   }
   if(conversation===null)return invalid('missing native init identity');
   if(has(raw,'conversation_id')&&raw.conversation_id!==conversation)return invalid('native conversation identity mismatch');
   if(raw.event==='result'){
    const result=raw.result;
    if(!plain(result)||typeof result.status!=='string'||result.status.length===0||Buffer.byteLength(result.status)>1024)return invalid('invalid native result shape');
    nativeResultStatus=['SUCCESS','FAILED'].includes(result.status)?result.status:'UNKNOWN';
    if(nativeResultStatus==='UNKNOWN')nativeResultStatusInfo={byteLength:Buffer.byteLength(result.status),sha256:sha(result.status)};
    if(nativeResultStatus!=='SUCCESS')add('result.error',event.seq,result.error);
    continue;
   }
   if(raw.event!=='step_update'||!plain(raw.step_update))return invalid('invalid native stdout envelope');
   const step=raw.step_update;
   if(step.conversation_id!==conversation||!Number.isSafeInteger(step.step_index)||step.step_index<0||typeof step.step_type!=='string'||step.step_type.length===0||step.step_type.length>128)return invalid('native step identity or shape mismatch');
   if(step.step_type==='error_message')add('step.error',event.seq,step.error);
   if(step.step_type==='tool'&&step.state==='DONE'){
    if(!plain(step.tool_info))return invalid('invalid native tool shape');
    if(has(step.tool_info,'error')&&step.tool_info.error!==null&&step.tool_info.error!=='')add('tool_info.error',event.seq,step.tool_info.error);
   }
  }
  const categories=[...providerCategories].sort();
  return {valid:true,taskStatus:task.status,processExitCode:exitCode,nativeCoverage:stdout===0?'no-stdout':nativeResultStatus===null?'incomplete':'complete',nativeResultStatus,nativeResultStatusInfo,eventCount:events.length,streamByteLength:bytes,streamSha256:stream.digest('hex'),conversationSha256:conversation===null?null:sha(conversation),fieldCount,fieldByteLength,omittedFields:fieldCount-diagnostics.length,fieldStreamSha256:fieldStream.digest('hex'),sourceCounts,sourceCategoryCounts,providerClassification:{status:categories.length===0?'UNRECOGNIZED':categories.length===1?'SINGLE_HEURISTIC':'AMBIGUOUS',categories},diagnostics};
 }catch{return invalid('diagnostic shape or serialization rejected');}
}
