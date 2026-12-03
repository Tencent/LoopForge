// Fail-closed checks for the synthetic TDD actual-model probe. No model or
// certification decisions are produced by these checks.
import {createHash} from 'node:crypto';
const sha=value=>createHash('sha256').update(value).digest('hex');
const digest=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
const revision=value=>typeof value==='string'&&/^[a-f0-9]{40}$/.test(value);
const nonblank=value=>typeof value==='string'&&value.trim().length>0;
const plain=value=>value!==null&&typeof value==='object'&&!Array.isArray(value)&&[Object.prototype,null].includes(Object.getPrototypeOf(value));
function requireThat(ok,message){if(!ok)throw new Error(message)}
const fileAllowed=name=>name==='src/service.mjs'||/^test\/[A-Za-z0-9][A-Za-z0-9_.-]*\.test\.mjs$/.test(name);

export function verifiedArtifact(artifact,body,{runId,nodeId,name}){
 requireThat(plain(artifact)&&nonblank(artifact.id)&&artifact.runId===runId&&artifact.nodeId===nodeId&&artifact.attempt===1&&artifact.name===name,'artifact identity mismatch');
 requireThat(typeof body==='string'&&Buffer.byteLength(body)<=1_048_576&&artifact.size===Buffer.byteLength(body)&&digest(artifact.sha256)&&sha(body)===artifact.sha256,'artifact byte integrity mismatch');
 return body;
}

export function verifyTddSnapshot(snapshot,{fixtureRevision,arm,resourceSha256,baselineFiles}){
 requireThat(plain(snapshot)&&revision(fixtureRevision)&&snapshot.baselineRevision===fixtureRevision&&revision(snapshot.head)&&snapshot.ancestor===true,'fixture revision mismatch');
 requireThat(['baseline','guided'].includes(arm)&&digest(resourceSha256),'invalid verification input');
 requireThat(snapshot.skillSha256===(arm==='guided'?resourceSha256:null),'runtime skill binding mismatch');
 requireThat(Array.isArray(snapshot.scope)&&snapshot.scope.length<=32&&new Set(snapshot.scope).size===snapshot.scope.length&&snapshot.scope.every(fileAllowed),'unexpected repository change scope');
 requireThat(plain(snapshot.files),'missing snapshot contents');
 const names=Object.keys(snapshot.files);
 requireThat(names.length>=2&&names.length<=32&&names.includes('src/service.mjs')&&names.some(name=>name.startsWith('test/'))&&names.every(fileAllowed),'incomplete or unsafe snapshot files');
 requireThat(names.every(name=>typeof snapshot.files[name]==='string'&&Buffer.byteLength(snapshot.files[name])<=65536)&&snapshot.scope.every(name=>Object.hasOwn(snapshot.files,name)),'invalid snapshot file bytes or deleted changed file');
 requireThat(plain(baselineFiles)&&Object.keys(baselineFiles).every(name=>fileAllowed(name)&&digest(baselineFiles[name])&&Object.hasOwn(snapshot.files,name)),'invalid or missing baseline inventory');
 const actualChanges=names.filter(name=>!Object.hasOwn(baselineFiles,name)||sha(snapshot.files[name])!==baselineFiles[name]).sort();
 requireThat(JSON.stringify(actualChanges)===JSON.stringify([...snapshot.scope].sort()),'scope does not match actual candidate bytes');
 return snapshot;
}

export function verifyIndependentReview(result,{subjectRun,subjectId,subjectSession,reviewerRun,reviewerId,reviewerSession,oraclePassed}){
 requireThat([subjectRun,subjectId,subjectSession,reviewerRun,reviewerId,reviewerSession].every(nonblank)&&subjectRun!==reviewerRun&&subjectId!==reviewerId&&subjectSession!==reviewerSession,'independent reviewer identity or session missing');
 requireThat(plain(result)&&['pass','fail'].includes(result.verdict)&&typeof result.score==='number'&&Number.isFinite(result.score)&&result.score>=0&&result.score<=100&&Array.isArray(result.findings)&&nonblank(result.evidence),'invalid review verdict');
 requireThat(result.findings.every(f=>plain(f)&&['info','low','medium','high','critical'].includes(f.severity)&&nonblank(f.evidence)),'invalid review finding');
 if(result.verdict==='pass')requireThat(oraclePassed===true&&result.score>=95&&!result.findings.some(f=>['high','critical'].includes(f.severity)),'review PASS insufficient');
 return result;
}

// The trusted parent never imports candidate code. Only a disposable offline
// sandbox may execute the untrusted child. Reports are produced by the parent
// after the child is stopped. This is a focused HTTP oracle, not full isolation.
export async function runTddBlackbox(repository){
 const {spawn,execFile}=await import('node:child_process');
 const {pathToFileURL}=await import('node:url');
 const path=await import('node:path');
 const fs=await import('node:fs');
 const env={PATH:'/usr/bin:/bin',LANG:'C.UTF-8',NODE_ENV:'test'};
 const cwd=path.resolve(repository);
 const childCode='const {createService}=await import('+JSON.stringify(pathToFileURL(path.join(cwd,'src/service.mjs')).href)+');const server=createService().listen(0,"127.0.0.1",()=>console.log("UEC_PORT="+server.address().port));';
 const child=spawn(process.execPath,['--input-type=module','-e',childCode],{cwd,env,stdio:['ignore','pipe','ignore']});
 let oracleExit=1,oracleLog='';
 const stop=new Promise(resolve=>{child.once('exit',resolve);child.once('error',resolve)});
 try{
  const port=await new Promise((resolve,reject)=>{
   let data='',settled=false;
   const complete=(fn,v)=>{if(settled)return;settled=true;clearTimeout(timer);fn(v)};
   const timer=setTimeout(()=>complete(reject,new Error('candidate server startup timeout')),5000);
   child.stdout.on('data',b=>{if(settled)return;data+=b.toString();if(data.length>4096){complete(reject,new Error('candidate server output bound'));return}const m=data.match(/^UEC_PORT=([0-9]{1,5})\r?$/m);if(m&&Number(m[1])>=1&&Number(m[1])<=65535)complete(resolve,Number(m[1]))});
   child.once('exit',()=>complete(reject,new Error('candidate server exited before ready')));
   child.once('error',()=>complete(reject,new Error('candidate server start failed')));
  });
  const url='http://127.0.0.1:'+port+'/accounts';
  const submit=email=>fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email}),signal:AbortSignal.timeout(3000),redirect:'error'});
  for(const [label,email] of [['empty',''],['whitespace','  ']]){
   const response=await submit(email);
   if(response.status!==400)throw new Error(label+': expected 400, actual '+response.status);
  }
  const valid=await submit('fixture@example.invalid');
  if(valid.status!==201)throw new Error('valid: expected 201, actual '+valid.status);
  const reader=valid.body.getReader();let responseBytes=0,responseBody='';const decoder=new TextDecoder();
  for(;;){const {value,done}=await reader.read();if(done)break;responseBytes+=value.byteLength;if(responseBytes>8192){await reader.cancel();throw new Error('candidate response bound exceeded')}responseBody+=decoder.decode(value,{stream:true})}
  const body=JSON.parse(responseBody+decoder.decode());
  if(body?.id!==1)throw new Error('invalid accounts must not create records');
  oracleExit=0;oracleLog='4 independent HTTP assertions PASS';
 }catch(err){oracleLog=String(err.message).slice(0,256)}
 finally{
  if(child.exitCode===null&&child.signalCode===null)child.kill('SIGKILL');
  await stop;
 }
 const files=fs.readdirSync(path.join(cwd,'test')).filter(n=>/^[A-Za-z0-9][A-Za-z0-9_.-]*\.test\.mjs$/.test(n)).sort().map(n=>'test/'+n);
 const result=await new Promise(resolve=>{
  execFile(process.execPath,['--test',...files],{cwd,env,timeout:45000,maxBuffer:262144},(error,stdout,stderr)=>{
   resolve({regressionExit:error?(Number.isSafeInteger(error.code)?error.code:1):0,regressionLog:(stdout+'\n'+stderr).slice(0,524288)});
  });
 });
 // A successful child exit is insufficient without a real, nonempty TAP test
 // result. The review also inspects actual test source and execution traces.
 if(result.regressionExit===0&&!/^# tests [2-9]\d*$/m.test(result.regressionLog)&&!/^# tests 1\d+$/m.test(result.regressionLog))result.regressionExit=1;
 return {oracleExit,oracleLog, ...result};
}
