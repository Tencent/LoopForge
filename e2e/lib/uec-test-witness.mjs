#!/usr/local/bin/node
// Diagnostic witness for a disposable synthetic fixture only. The local
// receipt is NOT an adversarial attestation: the model and its tests may
// share a UID. Certification must bind host-only broker evidence and oracle.
import fs from 'node:fs';
import path from 'node:path';
import {createHash} from 'node:crypto';
import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';
import {setTimeout as sleep} from 'node:timers/promises';

const SELF=fileURLToPath(import.meta.url);
const SHA=bytes=>createHash('sha256').update(bytes).digest('hex');
const sha256=/^[a-f0-9]{64}$/;
const noncePattern=/^[a-f0-9]{32}$/;
const testPath=/^test\/[A-Za-z0-9_-]{1,100}\.test\.mjs$/;
const MAX_FILES=64,MAX_FILE_BYTES=512*1024,MAX_TOTAL_BYTES=2*1024*1024;
const CHILD_TIMEOUT=30_000,CHILD_MAX_OUTPUT=512*1024;
const childEnv=Object.freeze({PATH:'/usr/local/bin:/usr/bin:/bin',HOME:'/nonexistent',LANG:'C.UTF-8',LC_ALL:'C.UTF-8',TZ:'UTC',NO_COLOR:'1',FORCE_COLOR:'0'});
const gitEnv={...childEnv,GIT_CONFIG_NOSYSTEM:'1',GIT_CONFIG_GLOBAL:'/dev/null',GIT_TERMINAL_PROMPT:'0'};
const validSelection=value=>typeof value==='string'&&(value==='all'||testPath.test(value));
const integer=(v,min,max)=>Number.isSafeInteger(v)&&v>=min&&v<=max;
const exactKeys=(v,keys)=>v&&typeof v==='object'&&!Array.isArray(v)&&JSON.stringify(Object.keys(v).sort())===JSON.stringify([...keys].sort());
const safeHash=()=>SHA(fs.readFileSync(SELF));
const fail=message=>{throw new Error(message);};
function canonicalRepo(cwd,workspaceRoot){
 if(typeof cwd!=='string'||typeof workspaceRoot!=='string'||!path.isAbsolute(cwd)||!path.isAbsolute(workspaceRoot)||
    path.normalize(cwd)!==cwd||path.dirname(cwd)!==workspaceRoot||!/^[A-Za-z0-9_-]{1,120}$/.test(path.basename(cwd))||
    fs.realpathSync(workspaceRoot)!==workspaceRoot||fs.realpathSync(cwd)!==cwd||
    !fs.lstatSync(cwd).isDirectory()||!fs.lstatSync(path.join(cwd,'.git')).isDirectory())
  fail('not an exact canonical fixture repository');
 const git=(arg)=>{
  const r=spawnSync('/usr/bin/git',['--no-optional-locks','-c','core.hooksPath=/dev/null','rev-parse',arg],{
   cwd,env:gitEnv,encoding:'utf8',stdio:['ignore','pipe','pipe'],timeout:5000,killSignal:'SIGKILL',maxBuffer:4096,
  });
  if(r.error||r.status!==0||r.signal)fail('git identity unavailable');
  return r.stdout.trim();
 };
 if(git('--show-toplevel')!==cwd)fail('git top-level mismatch');
 const head=git('HEAD');
 if(!/^[a-f0-9]{40}$/.test(head))fail('invalid fixture HEAD');
 return head;
}
function readRegular(file,max=MAX_FILE_BYTES){
 const pre=fs.lstatSync(file);
 if(!pre.isFile()||pre.isSymbolicLink()||pre.size>max||pre.nlink!==1)fail('unsafe or oversized file');
 const fd=fs.openSync(file,fs.constants.O_RDONLY|fs.constants.O_NOFOLLOW);
 try{
  const st=fs.fstatSync(fd);
  if(!st.isFile()||st.ino!==pre.ino||st.dev!==pre.dev||st.size>max||st.nlink!==1)fail('file identity changed');
  const buf=Buffer.alloc(max+1);
  let offset=0,n;
  while(offset<buf.length&&(n=fs.readSync(fd,buf,offset,buf.length-offset,null))>0)offset+=n;
  const data=buf.subarray(0,offset);
  const end=fs.fstatSync(fd);
  if(data.length>max||end.size!==data.length||st.size!==end.size||st.mtimeMs!==end.mtimeMs)fail('file changed while reading');
  return data;
 }finally{fs.closeSync(fd);}
}
function boundedEntries(directory){
 const entries=[],dir=fs.opendirSync(directory);
 try {
  let entry;while((entry=dir.readSync())!==null){
   if(entries.length>=MAX_FILES+3)fail('too many fixture paths');
   entries.push(entry.name);
  }
 }finally{dir.closeSync();}
 return entries.sort();
}
function snapshot(cwd,workspaceRoot){
 const head=canonicalRepo(cwd,workspaceRoot);
 const files=Object.create(null);
 let total=0;
 for(const name of boundedEntries(cwd)){
  if(name==='.git')continue;
  const full=path.join(cwd,name),st=fs.lstatSync(full);
  if(st.isSymbolicLink())fail('symlink in fixture');
  const add=(relative)=>{
   if(Object.keys(files).length>=MAX_FILES)fail('too many fixture files');
   const body=readRegular(path.join(cwd,relative));
   total+=body.length;if(total>MAX_TOTAL_BYTES)fail('fixture too large');
   files[relative]=SHA(body);
  };
  if(name==='src'||name==='test'){
   if(!st.isDirectory()||fs.realpathSync(full)!==full)fail('unsafe fixture directory');
   for(const child of boundedEntries(full)){
    const relative=name+'/'+child;
    if(name==='src'&&!['src/service.mjs','src/main.mjs'].includes(relative))fail('unexpected source path');
    if(name==='test'&&!testPath.test(relative))fail('unexpected test path');
    add(relative);
   }
  }else if(name==='README.md'||name==='package.json')add(name);
  else fail('unexpected fixture path');
 }
 const paths=Object.keys(files).sort();
 for(const required of ['README.md','package.json','src/main.mjs','src/service.mjs','test/smoke.test.mjs']){
  if(!Object.hasOwn(files,required))fail('missing baseline file');
 }
 const testSha256=Object.fromEntries(paths.filter(p=>testPath.test(p)).map(p=>[p,files[p]]));
 return {receipt:{head,sourceSha256:files['src/service.mjs'],testSha256,paths},files};
}
// Node's TAP reporter escapes normal child stdout as comments. Require its
// own final exact flat plan/summary and leaf test results, not just exit 0.
// A same-UID adversary can still attack surrounding process channels; the
// independently executed host-side oracle remains mandatory.
function parseTap(stdout,status,selected){
 const result={tests:0,pass:0,fail:0,skipped:0,todo:0,cancelled:0,expectedAssertion:false,validReport:false};
 if(typeof stdout!=='string'||Buffer.byteLength(stdout)>CHILD_MAX_OUTPUT)return result;
 const lines=stdout.trimEnd().split(/\r?\n/);
 const end=lines.slice(-9);
 if(lines[0]!=='TAP version 13'||end.length!==9)return result;
 const plan=/^1\.\.(\d+)$/.exec(end[0]);
 const fields=['tests','suites','pass','fail','cancelled','skipped','todo'];
 const counters={};
 for(let i=0;i<fields.length;i++){
  const matched=new RegExp('^# '+fields[i]+' (\\d+)$').exec(end[i+1]);
  if(!matched||!integer(Number(matched[1]),0,1000))return result;
  counters[fields[i]]=Number(matched[1]);
 }
 if(!plan||!/^# duration_ms \d+(?:\.\d+)?$/.test(end[8]))return result;
 Object.assign(result,{tests:counters.tests,pass:counters.pass,fail:counters.fail,skipped:counters.skipped,todo:counters.todo,cancelled:counters.cancelled});
 const outputs=lines.slice(1,-9).map((line,i)=>({line,index:i+1,match:/^(not ok|ok) (\d+) - (.+)$/.exec(line)})).filter(x=>x.match);
 const expected=result.tests>0&&result.tests===Number(plan[1])&&result.tests===outputs.length&&
  counters.suites===0&&result.tests===result.pass+result.fail&&result.skipped===0&&result.todo===0&&result.cancelled===0&&
  outputs.every((o,i)=>Number(o.match[2])===i+1&&!/\.test\.mjs(?:\s|$)/.test(o.match[3])&&!selected.includes(o.match[3]))&&
  outputs.filter(o=>o.match[1]==='not ok').length===result.fail&&
  ((status===0&&result.fail===0)||(status===1&&result.fail>0));
 if(!expected)return result;
 result.validReport=true;
 for(const o of outputs.filter(x=>x.match[1]==='not ok')){
  const endIndex=lines.indexOf('  ...',o.index+1);
  if(lines[o.index+1]!=='  ---'||endIndex<0)continue;
  const block=lines.slice(o.index+2,endIndex);
  if(block.includes("  code: 'ERR_ASSERTION'")&&block.includes("  name: 'AssertionError'")&&
     block.includes('  expected: 400')&&block.includes('  actual: 201')&&block.includes("  operator: 'strictEqual'"))
   result.expectedAssertion=true;
 }
 return result;
}
export function runTestWitness({cwd,workspaceRoot,selection}){
 if(!validSelection(selection))fail('invalid selector');
 const before=snapshot(cwd,workspaceRoot);
 const all=Object.keys(before.receipt.testSha256);
 const selected=selection==='all'?all:[selection];
 if(selected.length===0||selected.some(f=>!Object.hasOwn(before.receipt.testSha256,f)))fail('test selector not present');
 const child=spawnSync(process.execPath,['--test','--test-reporter=tap','--test-concurrency=1',...selected],{
  cwd,env:childEnv,stdio:['ignore','pipe','pipe'],encoding:'utf8',
  timeout:CHILD_TIMEOUT,killSignal:'SIGKILL',maxBuffer:CHILD_MAX_OUTPUT,
 });
 const exitCode=integer(child.status,0,255)?child.status:null;
 const tap=child.error||child.signal?parseTap('',null,selected):parseTap(child.stdout,exitCode,selected);
 let after=null;
 try{after=snapshot(cwd,workspaceRoot);}catch{}
 const unchanged=!!after&&JSON.stringify(before.receipt)===JSON.stringify(after.receipt)&&
  JSON.stringify(before.files)===JSON.stringify(after.files);
 return {version:1,witnessSha256:safeHash(),cwd,selection,before:before.receipt,after:after?.receipt??null,
  exitCode,...tap,validReport:tap.validReport&&unchanged,unchanged};
}
const brokerKeys=['version','nonce','status','receiptSha256','exitCode','signal','tests','pass','fail'];
function validBrokerResponse(v,nonce){
 if(!exactKeys(v,brokerKeys)||v.version!==1||v.nonce!==nonce||!['complete','blocked'].includes(v.status))return false;
 if(v.status==='blocked')return ['receiptSha256','exitCode','signal','tests','pass','fail'].every(k=>v[k]===null);
 return typeof v.receiptSha256==='string'&&sha256.test(v.receiptSha256)&&
  ((v.exitCode!==null)!==(v.signal!==null))&&
  (v.exitCode===null||integer(v.exitCode,0,255))&&
  (v.signal===null||['SIGKILL','SIGTERM','SIGABRT','SIGINT'].includes(v.signal))&&
  (['tests','pass','fail'].every(k=>v[k]===null)||
   (['tests','pass','fail'].every(k=>integer(v[k],0,1000))&&v.pass+v.fail<=v.tests));
}
export async function requestBrokerWitness({cwd,workspaceRoot,mailbox,nonce,selection,timeoutMs=60_000}){
 if(typeof nonce!=='string'||!noncePattern.test(nonce)||!validSelection(selection)||!integer(timeoutMs,1,60_000))fail('invalid broker request');
 canonicalRepo(cwd,workspaceRoot);
 if(mailbox!==path.join(workspaceRoot,'.lf-uec-witness')||fs.realpathSync(mailbox)!==mailbox||!fs.lstatSync(mailbox).isDirectory())fail('invalid witness mailbox');
 const request=path.join(mailbox,nonce+'.request.json'),response=path.join(mailbox,nonce+'.response.json');
 const temp=path.join(mailbox,'.'+nonce+'.request.tmp');
 if(fs.existsSync(request)||fs.existsSync(response))fail('nonce already used');
 fs.writeFileSync(temp,JSON.stringify({version:1,nonce,selector:selection})+'\n',{flag:'wx',mode:0o600});
 try{fs.linkSync(temp,request);}finally{fs.unlinkSync(temp);}
 const deadline=Date.now()+timeoutMs;
 do {
  if(fs.existsSync(response)){
   let value;
   try{value=JSON.parse(readRegular(response,4096).toString('utf8'));}catch{fail('invalid broker response');}
   if(!validBrokerResponse(value,nonce))fail('invalid broker response');
   return value;
  }
  await sleep(100);
 }while(Date.now()<deadline);
 fail('broker response unavailable');
}
function assertImmutableCli(){
 const st=fs.lstatSync(SELF);
 if(SELF!=='/usr/local/bin/lf-uec-test-witness'||!st.isFile()||st.uid!==0||(st.mode&0o222)!==0||
    typeof process.getuid!=='function'||process.getuid()===0||fs.realpathSync(process.execPath)!==fs.realpathSync('/usr/local/bin/node'))
  fail('witness installation or execution identity unavailable');
}
function invalidLocal(){
 return {version:1,witnessSha256:safeHash(),cwd:'unavailable',selection:'unavailable',before:null,after:null,
  exitCode:null,tests:0,pass:0,fail:0,skipped:0,todo:0,cancelled:0,expectedAssertion:false,validReport:false,unchanged:false};
}
async function cli(){
 const args=process.argv.slice(2),broker=args[0]==='--broker';
 try{
  assertImmutableCli();
  if(broker){
   if(args.length!==3)fail('invalid broker selector');
   const value=await requestBrokerWitness({cwd:process.cwd(),workspaceRoot:'/workspace',mailbox:'/workspace/.lf-uec-witness',nonce:args[1],selection:args[2]});
   console.log('LF_UEC_WITNESS_BROKER_V1 '+JSON.stringify(value));
   process.exitCode=value.status==='complete'&&value.exitCode!==null?value.exitCode:2;
  }else{
   if(args.length!==1)fail('one explicit selector required');
   const value=runTestWitness({cwd:process.cwd(),workspaceRoot:'/workspace',selection:args[0]});
   console.log('LF_UEC_WITNESS_V1 '+JSON.stringify(value));
   process.exitCode=value.validReport?value.exitCode:2;
  }
 }catch{
  if(broker){
   const nonce=noncePattern.test(args[1]??'')?args[1]:'unavailable';
   console.log('LF_UEC_WITNESS_BROKER_V1 '+JSON.stringify({version:1,nonce,status:'blocked',receiptSha256:null,exitCode:null,signal:null,tests:null,pass:null,fail:null}));
  }else console.log('LF_UEC_WITNESS_V1 '+JSON.stringify(invalidLocal()));
  process.exitCode=2;
 }
}
if(process.argv[1]&&path.resolve(process.argv[1])===SELF)await cli();
