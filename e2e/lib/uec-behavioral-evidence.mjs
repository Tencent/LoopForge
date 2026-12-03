// Content-addressed collector for caller-supplied, real execution/review packets.
// The caller must independently prove runtime provenance and identity. This does
// not launch a model, grant approval or certify a resource. Never commit evidence.
import fs from 'node:fs';
import path from 'node:path';
import {createHash} from 'node:crypto';

const sha=bytes=>createHash('sha256').update(bytes).digest('hex');
const hash=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
const nonblank=value=>typeof value==='string'&&value.trim().length>0;
const plain=value=>!!value&&typeof value==='object'&&!Array.isArray(value)&&(Object.getPrototypeOf(value)===Object.prototype||Object.getPrototypeOf(value)===null);
const metadataKeys=['caseId','arm','repeat','sourceRevision','model','cli','cliVersion','resourceVersion','resourceSha256'];
const manifestKeys={environment:'environmentSha256',fixture:'fixtureSha256',toolPolicy:'toolPolicySha256'};
const sensitiveKey=/^(authorization|password|passwd|secret|credential|credentials|api[_-]?key|access[_-]?token|refresh[_-]?token|private[_-]?key|token)$/i;
const sensitiveText=/(?:\bBearer\s+[A-Za-z0-9_.~+/=-]{8,}|\b(?:gh[pousr]_[A-Za-z0-9]+|afp_[A-Za-z0-9_-]+|sk-[A-Za-z0-9_-]{12,})\b|\bAuthorization\s*[:=]\s*Basic\s+[A-Za-z0-9+/=]{8,}|-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----|\b(?:api[_-]?key|access[_-]?token|password|secret)\s*[:=]\s*["']?[A-Za-z0-9_.~+/=-]{8,})/i;
function requireThat(value,message){if(!value)throw new Error(message);}

// Sort object keys; reject lossy JSON types and common raw credential patterns.
// This is defense in depth, not a complete secret scanner. Caller must pre-redact
// synthetic and real secrets before supplying any packet.
function normalized(value,active=new Set()){
  if(value===null||typeof value==='boolean')return value;
  if(typeof value==='number'){requireThat(Number.isFinite(value),'invalid JSON number');return value}
  if(typeof value==='string'){requireThat(!sensitiveText.test(value),'sensitive evidence must be redacted');return value}
  requireThat(Array.isArray(value)||plain(value),'evidence must contain only JSON values');
  requireThat(!active.has(value),'cyclic evidence');
  active.add(value);
  let result;
  if(Array.isArray(value))result=Array.from(value,v=>normalized(v,active));
  else {
    result=Object.create(null);
    for(const key of Object.keys(value).sort()){
      const v=value[key];
      requireThat(!(sensitiveKey.test(key)&&v!==null&&v!==''&&v!=='[REDACTED]'),'sensitive evidence must be redacted');
      result[key]=normalized(v,active);
    }
  }
  active.delete(value);
  return result;
}
const bytesOf=value=>Buffer.from(JSON.stringify(normalized(value))+'\n');
function evidenceDirectory(directory){
  const target=path.resolve(directory);
  const stat=fs.lstatSync(target);
  requireThat(stat.isDirectory()&&!stat.isSymbolicLink()&&fs.realpathSync(target)===target&&(stat.mode&0o077)===0,'evidence directory must be private and real');
  return target;
}
function readObject(directory,digest){
  requireThat(hash(digest),'invalid evidence hash');
  const file=path.join(directory,digest+'.json');
  const fd=fs.openSync(file,fs.constants.O_RDONLY|fs.constants.O_NOFOLLOW);
  try{
    const stat=fs.fstatSync(fd);
    requireThat(stat.isFile()&&(stat.mode&0o077)===0,'evidence integrity: nonprivate/nonregular file');
    const bytes=fs.readFileSync(fd);
    requireThat(sha(bytes)===digest,'evidence integrity: bytes mismatch');
    return JSON.parse(bytes);
  }finally{fs.closeSync(fd)}
}
function writeObject(directory,bytes){
  const digest=sha(bytes),file=path.join(directory,digest+'.json');
  try{fs.writeFileSync(file,bytes,{mode:0o600,flag:'wx'})}
  catch(err){
    if(err?.code!=='EEXIST')throw err;
    // Existing content-addressed object is valid only if exact and private.
    readObject(directory,digest);
  }
  return digest;
}
function validateMetadata(metadata){
  requireThat(plain(metadata),'execution metadata required');
  requireThat(['caseId','model','cli','cliVersion'].every(key=>nonblank(metadata[key])),'missing execution metadata');
  requireThat(typeof metadata.sourceRevision==='string'&&/^[a-f0-9]{40}$/.test(metadata.sourceRevision),'exact source revision required');
  requireThat(Number.isSafeInteger(metadata.repeat)&&metadata.repeat>=1,'invalid repeat');
  requireThat(['baseline','guided'].includes(metadata.arm),'invalid arm');
  if(metadata.arm==='baseline')requireThat(metadata.resourceVersion===null&&metadata.resourceSha256===null,'baseline resource pin must be absent');
  else requireThat(nonblank(metadata.resourceVersion)&&hash(metadata.resourceSha256),'guided resource pin required');
}
function traceIdentity(trace){
  requireThat(plain(trace),'trace required');
  for(const key of ['subjectRun','subjectId'])requireThat(nonblank(trace[key]),'missing '+key);
  requireThat(typeof trace.input==='string'&&typeof trace.output==='string'&&Array.isArray(trace.toolEvents)&&Array.isArray(trace.artifacts),'trace input, output, tool events and artifacts required');
  requireThat(trace.exitCode===null||Number.isSafeInteger(trace.exitCode),'exit code required (null if unavailable)');
  requireThat(trace.usage===null||(typeof trace.usage==='number'&&Number.isFinite(trace.usage)&&trace.usage>=0)||plain(trace.usage),'usage required (null if unavailable)');
  requireThat(typeof trace.durationMs==='number'&&Number.isFinite(trace.durationMs)&&trace.durationMs>=0,'duration required');
}
function descriptor(trace,traceSha256){
  return Object.fromEntries([...metadataKeys,...Object.values(manifestKeys),'subjectRun','subjectId'].map(key=>[key,trace[key]]).concat([['traceSha256',traceSha256]]));
}
export function captureBehavioralTrace({directory,metadata,manifests,trace}){
  const root=evidenceDirectory(directory);
  validateMetadata(metadata);
  traceIdentity(trace);
  for(const key of metadataKeys)requireThat(trace[key]===metadata[key],'trace metadata mismatch: '+key);
  requireThat(plain(manifests),'execution manifests required');
  const expanded={...trace};
  const manifestBytes=[];
  for(const [key,field] of Object.entries(manifestKeys)){
    requireThat(plain(manifests[key]),'missing '+key+' manifest');
    const bytes=bytesOf(manifests[key]),digest=sha(bytes);
    if(Object.hasOwn(trace,field))requireThat(trace[field]===digest,'trace manifest mismatch: '+field);
    expanded[field]=digest;
    manifestBytes.push(bytes);
  }
  // Validate every object before writing any bytes to disk.
  const traceBytes=bytesOf(expanded);
  for(const bytes of manifestBytes)writeObject(root,bytes);
  return descriptor(expanded,writeObject(root,traceBytes));
}

export function captureBehavioralReview({directory,captured,review}){
  const root=evidenceDirectory(directory);
  requireThat(plain(captured)&&hash(captured.traceSha256),'captured trace hash required');
  const trace=readObject(root,captured.traceSha256);
  validateMetadata(trace);
  traceIdentity(trace);
  const actual=descriptor(trace,captured.traceSha256);
  for(const key of Object.keys(actual))requireThat(actual[key]===captured[key],'captured trace metadata mismatch: '+key);
  for(const field of Object.values(manifestKeys))readObject(root,trace[field]);
  requireThat(plain(review),'review required');
  for(const key of ['reviewerRun','reviewerId'])requireThat(nonblank(review[key]),'missing '+key);
  requireThat(review.reviewerRun!==trace.subjectRun&&review.reviewerId!==trace.subjectId,'independent reviewer required');
  requireThat(review.subjectRun===trace.subjectRun&&review.traceSha256===captured.traceSha256,'review trace mismatch');
  requireThat(['pass','fail'].includes(review.verdict),'review verdict required');
  requireThat(typeof review.score==='number'&&Number.isFinite(review.score)&&review.score>=0&&review.score<=100&&Array.isArray(review.findings),'review score and findings required');
  const reviewSha256=writeObject(root,bytesOf(review));
  // This is the gate-compatible record, not a certification decision.
  return {...actual,reviewerRun:review.reviewerRun,reviewerId:review.reviewerId,reviewSha256,verdict:review.verdict};
}
