// Host-only broker. No model can write ledgerDir. Caller must supply an
// authenticated live Runner task and native start event; this helper also
// independently inspects exact Docker boundaries. Never execute mailbox text.
import fs from 'node:fs';
import path from 'node:path';
import {createHash,randomBytes} from 'node:crypto';
import {execFile} from 'node:child_process';
import {validNativeStartShape,projectNativeStart,storedNativeStartMatches,nativeReplayKey,nativeSequenceKey} from './uec-native-identity.mjs';
export {parseWitnessCommand} from './uec-native-identity.mjs';
const sha=b=>createHash('sha256').update(b).digest('hex');
const hex64=s=>typeof s==='string'&&/^[a-f0-9]{64}$/.test(s);
const image=s=>typeof s==='string'&&/^sha256:[a-f0-9]{64}$/.test(s);
const revision=s=>typeof s==='string'&&/^[a-f0-9]{40}$/.test(s);
const id=s=>typeof s==='string'&&/^[A-Za-z0-9_-]{1,128}$/.test(s);
const nonceRx=/^[a-f0-9]{32}$/;
const testPath=s=>typeof s==='string'&&/^test\/[A-Za-z0-9][A-Za-z0-9_.-]{0,79}\.test\.mjs$/.test(s);
const pinned=['README.md','package.json','src/main.mjs','src/service.mjs'];
const maxFile=65536,maxRequest=512,maxOutput=262144;
const reqName=n=>n+'.request.json',resName=n=>n+'.response.json';
const existsEntry=p=>{try{fs.lstatSync(p);return true}catch(e){if(e?.code==='ENOENT')return false;throw e}};
const fail=(ok,reason)=>{if(!ok)throw new Error(reason)};
const within=(p,root)=>p===root||p.startsWith(root+path.sep);
const overlap=(a,b)=>within(a,b)||within(b,a);
const sameId=(a,b)=>a.dev===b.dev&&a.ino===b.ino&&a.size===b.size&&a.mtimeNs===b.mtimeNs&&a.ctimeNs===b.ctimeNs&&a.nlink===b.nlink;
const noRaw=error=>typeof error?.message==='string'&&/^[A-Za-z0-9 ._-]{1,120}$/.test(error.message)?error.message:'broker failure';
const canonicalDir=p=>{
 fail(typeof p==='string'&&path.isAbsolute(p)&&fs.realpathSync(p)===p&&fs.lstatSync(p).isDirectory()&&!fs.lstatSync(p).isSymbolicLink(),'noncanonical directory');
 return p;
};
function privateDir(p){
 canonicalDir(p);const s=fs.statSync(p);
 fail(s.uid===process.getuid()&&(s.mode&0o077)===0,'private ledger directory required');
 return p;
}
function stableRegular(p,{limit,expectedPath=p}){
 const before=fs.lstatSync(p,{bigint:true});
 fail(before.isFile()&&!before.isSymbolicLink()&&before.nlink===1n&&before.size<=BigInt(limit),'nonregular or overbound file');
 const fd=fs.openSync(p,fs.constants.O_RDONLY|fs.constants.O_NOFOLLOW|fs.constants.O_NONBLOCK);
 try{
  const opened=fs.fstatSync(fd,{bigint:true});
  fail(sameId(before,opened)&&fs.realpathSync('/proc/self/fd/'+fd)===expectedPath,'file identity changed');
  const bytes=Buffer.alloc(Number(opened.size)+1);
  let offset=0;while(offset<bytes.length){const n=fs.readSync(fd,bytes,offset,bytes.length-offset,offset);if(!n)break;offset+=n}
  const after=fs.fstatSync(fd,{bigint:true});
  fail(offset===Number(opened.size)&&sameId(opened,after)&&sameId(after,fs.lstatSync(p,{bigint:true}))&&fs.realpathSync('/proc/self/fd/'+fd)===expectedPath,'file bytes changed during read');
  return bytes.subarray(0,offset);
 }finally{fs.closeSync(fd)}
}
export function snapshotRepository(workspace,repositoryId,destination){
 canonicalDir(workspace);canonicalDir(destination);fail(id(repositoryId),'invalid repository identifier');
 const repo=canonicalDir(path.join(workspace,repositoryId));
 canonicalDir(path.join(repo,'src'));canonicalDir(path.join(repo,'test'));
 const testPaths=fs.readdirSync(path.join(repo,'test')).sort().map(n=>'test/'+n);
 fail(testPaths.length>=1&&testPaths.length<=32&&testPaths.every(testPath)&&testPaths.includes('test/smoke.test.mjs'),'invalid test inventory');
 const names=[...pinned,...testPaths].sort();const files={};
 fail(fs.readdirSync(destination).length===0,'snapshot destination must be empty');
 for(const name of names){
  const target=path.join(repo,name),data=stableRegular(target,{limit:maxFile});
  fail(data.length>0,'empty fixture file');
  const out=path.join(destination,name);fs.mkdirSync(path.dirname(out),{recursive:true,mode:0o700});
  fs.writeFileSync(out,data,{flag:'wx',mode:0o600});files[name]={sha256:sha(data),bytes:data.length}
 }
 // Validate inventory and the read files again: snapshot proves exact copied
 // bytes; concurrent candidate changes are not silently called stable.
 fail(JSON.stringify(fs.readdirSync(path.join(repo,'test')).sort().map(n=>'test/'+n))===JSON.stringify(testPaths),'test inventory changed');
 for(const name of names){
  const data=stableRegular(path.join(repo,name),{limit:maxFile});
  fail(sha(data)===files[name].sha256,'repository bytes changed during snapshot');
 }
 return {files,snapshotSha256:sha(JSON.stringify(files)),testPaths};
}
const dockerEnv={PATH:'/usr/bin:/bin',LANG:'C.UTF-8',LC_ALL:'C.UTF-8',HOME:'/nonexistent'};
function dock(args,{timeout=10000,maxBuffer=512*1024}={}){
 return new Promise(resolve=>{
  execFile('/usr/bin/docker',['--host','unix:///var/run/docker.sock',...args],{encoding:'buffer',timeout,maxBuffer,env:dockerEnv},(error,stdout,stderr)=>resolve({error,stdout:Buffer.from(stdout||''),stderr:Buffer.from(stderr||'')}));
 });
}
async function checked(args,options){
 const r=await dock(args,options);fail(!r.error,'docker control operation failed');
 return r.stdout;
}
const template='{"Id":{{json .Id}},"Image":{{json .Image}},"Mounts":{{json .Mounts}},"User":{{json .Config.User}},"Entrypoint":{{json .Config.Entrypoint}},"Cmd":{{json .Config.Cmd}},"Host":{"NetworkMode":{{json .HostConfig.NetworkMode}},"ReadonlyRootfs":{{json .HostConfig.ReadonlyRootfs}},"Privileged":{{json .HostConfig.Privileged}},"CapDrop":{{json .HostConfig.CapDrop}},"SecurityOpt":{{json .HostConfig.SecurityOpt}},"PidMode":{{json .HostConfig.PidMode}},"IpcMode":{{json .HostConfig.IpcMode}},"CapAdd":{{json .HostConfig.CapAdd}},"Devices":{{json .HostConfig.Devices}},"DeviceRequests":{{json .HostConfig.DeviceRequests}}},"State":{"Running":{{json .State.Running}},"ExitCode":{{json .State.ExitCode}},"OOMKilled":{{json .State.OOMKilled}},"Error":{{json .State.Error}}}}';
async function inspect(containerId){
 fail(hex64(containerId),'invalid container identity');
 const c=JSON.parse((await checked(['inspect','--type','container','--format',template,containerId])).toString('utf8'));
 fail(c.Id===containerId&&image(c.Image)&&Array.isArray(c.Mounts),'docker identity mismatch');
 return c
}
const nonRoot=c=>typeof c.User==='string'&&/^[1-9][0-9]*:[1-9][0-9]*$/.test(c.User);
const emptyList=x=>x===null||(Array.isArray(x)&&x.length===0);
export function isolatedContainerGuard(c){
 const h=c?.Host;
 return Boolean(h&&h.Privileged===false&&h.CapDrop?.includes('ALL')===true&&nonRoot(c)&&
   Array.isArray(h.SecurityOpt)&&h.SecurityOpt.some(x=>/^no-new-privileges(?::true)?$/.test(x))&&
   !h.SecurityOpt.some(x=>/(?:seccomp|apparmor)[=:]unconfined/i.test(x))&&
   typeof h.PidMode==='string'&&!/^(host|container:)/.test(h.PidMode)&&
   typeof h.IpcMode==='string'&&!/^(host|container:)/.test(h.IpcMode)&&
   typeof h.NetworkMode==='string'&&!/^(host|container:)/.test(h.NetworkMode)&&
   emptyList(h.CapAdd)&&emptyList(h.Devices)&&emptyList(h.DeviceRequests));
}
const guard=isolatedContainerGuard;
function subjectMount(c,ctx,stageRoot,ledgerDir,hostImageId){
 fail(c.Image===hostImageId&&c.State?.Running===true&&guard(c),'subject isolation mismatch');
 const matching=c.Mounts.filter(m=>m.Destination==='/workspace');
 fail(matching.length===1&&matching[0].Type==='bind'&&matching[0].Source===ctx.workspace,'workspace mount mismatch');
 fail(c.Mounts.every(m=>typeof m.Source==='string'&&path.isAbsolute(m.Source)&&within(m.Source,stageRoot)&&typeof m.Destination==='string'&&!/(^|\/)docker\.sock(?:\/|$)/.test(m.Destination)&&!/(^|\/)docker\.sock(?:\/|$)/.test(m.Source)),'subject mount isolation mismatch');
 for(const m of c.Mounts){const source=fs.realpathSync(m.Source);fail(within(source,stageRoot),'nonstage mount');fail(!overlap(source,ledgerDir),'ledger overlaps model mount')}
 fail(canonicalDir(ctx.workspace)===ctx.workspace&&within(ctx.workspace,stageRoot)&&ctx.workspace.split(path.sep).includes(ctx.runId),'workspace run identity mismatch');
}
export function projectTapDiagnostics(stdout,stderr){
 const body=stdout.toString('utf8')+'\n'+stderr.toString('utf8');
 const counts={tests:null,pass:null,fail:null};
 for(const key of Object.keys(counts)){
  const items=[...body.matchAll(new RegExp('^# '+key+' ([0-9]{1,6})\\r?$','gm'))];
  if(items.length===1)counts[key]=Number(items[0][1])
 }
 if(!Object.values(counts).every(n=>Number.isSafeInteger(n)&&n>=0&&n<=1000)||counts.pass+counts.fail>counts.tests){counts.tests=null;counts.pass=null;counts.fail=null}
 return {...counts,expectedAssertion:/^\s*201 !== 400\s*$/m.test(body)&&/^not ok [0-9]+ - /m.test(body)};
}
async function executeSnapshot(snapshotDir,snapshot,selector,executionImageId){
 const paths=selector==='all'?snapshot.testPaths:[selector];
 fail(paths.length>0&&paths.every(p=>snapshot.testPaths.includes(p)),'selected test missing from snapshot');
 const command=['/usr/local/bin/node','--test','--test-reporter=tap',...paths];
 let containerId=null,outcome;
 try{
  const name='lf-uec-broker-'+randomBytes(12).toString('hex');
  const create=['create','--pull','never','--name',name,'--label','lf-uec-trusted-witness=1','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges','--user','1000:1000','--pids-limit','64','--memory','256m','--cpus','1','--tmpfs','/tmp:rw,noexec,nosuid,nodev,size=16777216','--mount','type=bind,source='+snapshotDir+',target=/repo,readonly','--workdir','/repo','--env','NODE_OPTIONS=','--env','NODE_PATH=','--env','LD_PRELOAD=','--env','HOME=/tmp','--env','LANG=C.UTF-8','--env','NODE_ENV=test','--entrypoint',command[0],executionImageId,...command.slice(1)];
  containerId=(await checked(create,{timeout:15000})).toString('utf8').trim();fail(hex64(containerId),'docker child identity invalid');
  const c=await inspect(containerId);
  const isolation={networkDisabled:c.Host.NetworkMode==='none',readOnlyRootfs:c.Host.ReadonlyRootfs===true,snapshotReadOnly:c.Mounts.length===1&&c.Mounts[0].Type==='bind'&&c.Mounts[0].Source===snapshotDir&&c.Mounts[0].Destination==='/repo'&&c.Mounts[0].RW===false,capDropAll:c.Host.CapDrop?.includes('ALL')===true,noNewPrivileges:c.Host.SecurityOpt?.some(x=>/^no-new-privileges(?::true)?$/.test(x))===true,nonRootUidGid:c.User==='1000:1000'};
  fail(c.Image===executionImageId&&guard(c)&&Object.values(isolation).every(Boolean)&&JSON.stringify(c.Entrypoint)==='["/usr/local/bin/node"]'&&JSON.stringify(c.Cmd)===JSON.stringify(command.slice(1)),'actual execution container policy mismatch');
  const out=await dock(['start','-a',containerId],{timeout:45000,maxBuffer:maxOutput});
  const after=await inspect(containerId);
  // Docker State is trusted process exit; printed exit text/TAP is not.
  fail(after.State.Running===false&&after.State.OOMKilled===false&&after.State.Error===''&&Number.isInteger(after.State.ExitCode)&&after.State.ExitCode>=0&&after.State.ExitCode<=255,'actual execution incomplete');
  fail((!out.error&&after.State.ExitCode===0)||(out.error&&Number.isInteger(out.error.code)&&out.error.code===after.State.ExitCode&&!out.error.killed&&!out.error.signal),'docker command failed or incomplete output');
  fail(out.stdout.length<=maxOutput&&out.stderr.length<=maxOutput,'execution output bound exceeded');
  // Confirm child did not modify the copied snapshot. Read-only bind is independent.
  for(const [file,pin] of Object.entries(snapshot.files))fail(sha(stableRegular(path.join(snapshotDir,file),{limit:maxFile}))===pin.sha256,'snapshot drift');
  const counts=projectTapDiagnostics(out.stdout,out.stderr);
  outcome={executionContainerId:containerId,execution:{command,exitCode:after.State.ExitCode,signal:null,...counts,stdoutSha256:sha(out.stdout),stderrSha256:sha(out.stderr),stdoutBytes:out.stdout.length,stderrBytes:out.stderr.length,tapUntrusted:true},isolation};
 }finally{
  if(hex64(containerId)){await checked(['rm','-f',containerId],{timeout:15000})}
 }
 return outcome;
}
function openMailbox(workspace){
 const mailbox=path.join(workspace,'.lf-uec-witness');
 if(!existsEntry(mailbox))return null;
 const pre=fs.lstatSync(mailbox,{bigint:true});
 fail(pre.isDirectory()&&!pre.isSymbolicLink(),'mailbox not regular directory');
 const fd=fs.openSync(mailbox,fs.constants.O_RDONLY|fs.constants.O_DIRECTORY|fs.constants.O_NOFOLLOW);
 try{
  const st=fs.fstatSync(fd,{bigint:true});
  fail(st.dev===pre.dev&&st.ino===pre.ino&&fs.realpathSync('/proc/self/fd/'+fd)===mailbox,'mailbox identity changed');
  return {fd,mailbox,base:'/proc/self/fd/'+fd}
 }catch(e){fs.closeSync(fd);throw e}
}
function request(m,nonce,selector){
 const p=path.join(m.base,reqName(nonce)),canonical=path.join(m.mailbox,reqName(nonce));
 try{
  // Link publication may momentarily have nlink=2; skip until settled.
  const raw=stableRegular(p,{limit:maxRequest,expectedPath:canonical});
  const x=JSON.parse(raw.toString('utf8'));
  if(x===null||typeof x!=='object'||Array.isArray(x)||JSON.stringify(Object.keys(x).sort())!=='["nonce","selector","version"]'||x.version!==1||x.nonce!==nonce||x.selector!==selector)return null;
  // Require canonical reserialization exactly, excluding duplicate keys or hidden fields.
  const normalized=JSON.stringify({version:1,nonce,selector});
  if(raw.toString('utf8').trim()!==normalized)return null;
  return x
 }catch{return null}
}
function publish(m,nonce,obj){
 fail(fs.realpathSync(m.base)===m.mailbox,'mailbox moved');
 const tmp=path.join(m.base,'.broker-'+randomBytes(16).toString('hex')),dest=path.join(m.base,resName(nonce));
 const fd=fs.openSync(tmp,fs.constants.O_WRONLY|fs.constants.O_CREAT|fs.constants.O_EXCL|fs.constants.O_NOFOLLOW,0o600);
 try{fs.writeFileSync(fd,JSON.stringify(obj)+'\n');fs.fsyncSync(fd)}finally{fs.closeSync(fd)}
 try{fs.linkSync(tmp,dest)}finally{fs.unlinkSync(tmp)}
}
const scopeIdentity=x=>x&&id(x.taskId)&&/^run-[0-9]{1,30}$/.test(x.runId)&&x.nodeId==='subject'&&x.attempt===1&&id(x.runnerId)&&id(x.repositoryId)&&hex64(x.containerId);
const identity=(x,provider)=>scopeIdentity(x)&&x.stageWorkspaceMount===true&&
 (provider==='agy'?(x.provider===undefined||x.provider==='agy'):(x.provider==='codex'&&typeof x.runId==='string'))&&validNativeStartShape(provider,x.nativeStart);
const exactKeys=(x,keys)=>x!==null&&typeof x==='object'&&!Array.isArray(x)&&Object.keys(x).length===keys.length&&keys.every(k=>Object.hasOwn(x,k));
const codexLedgerFields=['schemaVersion','kind','provider','nonce','selector','runId','taskId','nodeId','attempt','runnerId','containerId','executionContainerId','repositoryId','sourceRevision','nativeStart','hostImageId','executionImageId','snapshot','execution','isolation','startedAt','completedAt','scope'];
const validTime=v=>typeof v==='string'&&Number.isFinite(Date.parse(v));
const boundedInt=(n,max)=>Number.isSafeInteger(n)&&n>=0&&n<=max;
function validStoredExecutionAndSnapshot(x){
 const s=x.snapshot,e=x.execution;
 if(!exactKeys(s,['files','snapshotSha256','testPaths'])||!s.files||typeof s.files!=='object'||Array.isArray(s.files)||s.snapshotSha256!==sha(JSON.stringify(s.files)))return false;
 const files=Object.keys(s.files),tests=files.filter(testPath);
 if(files.length<5||files.length>36||files.some((p,i)=>i>0&&files[i-1]>=p)||!pinned.every(p=>Object.hasOwn(s.files,p))||
   !files.every(p=>(pinned.includes(p)||testPath(p))&&exactKeys(s.files[p],['sha256','bytes'])&&hex64(s.files[p].sha256)&&boundedInt(s.files[p].bytes,maxFile)&&s.files[p].bytes>0)||
   !tests.includes('test/smoke.test.mjs')||!Array.isArray(s.testPaths)||JSON.stringify(s.testPaths)!==JSON.stringify(tests))return false;
 const selected=x.selector==='all'?tests:[x.selector];
 if(!selected.every(p=>tests.includes(p)))return false;
 const fields=['command','exitCode','signal','tests','pass','fail','expectedAssertion','stdoutSha256','stderrSha256','stdoutBytes','stderrBytes','tapUntrusted'];
 if(!exactKeys(e,fields)||!boundedInt(e.exitCode,255)||e.signal!==null||typeof e.expectedAssertion!=='boolean'||e.tapUntrusted!==true||
   !hex64(e.stdoutSha256)||!hex64(e.stderrSha256)||!boundedInt(e.stdoutBytes,maxOutput)||!boundedInt(e.stderrBytes,maxOutput))return false;
 const counts=[e.tests,e.pass,e.fail];
 return JSON.stringify(e.command)===JSON.stringify(['/usr/local/bin/node','--test','--test-reporter=tap',...selected])&&
  (counts.every(n=>n===null)||(counts.every(n=>boundedInt(n,1000))&&e.pass+e.fail<=e.tests))
}
function validCodexLedger(x,{sourceRevision,imageId,executionImageId}){
 // Loading an existing content-addressed receipt is a replay guard, not
 // acceptance of behavioral evidence. Reject corrupt/mixed provider native
 // identities and changed stage pins before restoring their reservations.
 return exactKeys(x,codexLedgerFields)&&x.schemaVersion===2&&x.kind==='lf-uec-trusted-witness'&&x.provider==='codex'&&scopeIdentity(x)&&typeof x.runId==='string'&&
  x.sourceRevision===sourceRevision&&x.hostImageId===imageId&&x.executionImageId===executionImageId&&hex64(x.executionContainerId)&&x.executionContainerId!==x.containerId&&
  storedNativeStartMatches('codex',x)&&x.scope==='actual offline snapshot test process; not semantic assertion proof'&&
  validTime(x.startedAt)&&validTime(x.completedAt)&&Date.parse(x.startedAt)<=Date.parse(x.completedAt)&&
  exactKeys(x.isolation,['networkDisabled','readOnlyRootfs','snapshotReadOnly','capDropAll','noNewPrivileges','nonRootUidGid'])&&Object.values(x.isolation).every(v=>v===true)&&
  validStoredExecutionAndSnapshot(x);
}
export function createWitnessBroker({stageRoot,ledgerDir,imageId,executionImageId=imageId,sourceRevision,provider='agy'}){
 stageRoot=canonicalDir(stageRoot);ledgerDir=privateDir(ledgerDir);
 fail(image(imageId)&&image(executionImageId)&&revision(sourceRevision),'invalid broker pins');
 fail(provider==='agy'||provider==='codex','unsupported native provider');
 const usedNonces=new Set(),usedSteps=new Set(),usedSequences=new Set(),records=[];
 const available=(x,nonce)=>{
  const key=nativeReplayKey(provider,x),sequence=nativeSequenceKey(provider,x);
  return !usedNonces.has(nonce)&&!usedSteps.has(key)&&(sequence===null||!usedSequences.has(sequence));
 };
 const reserve=(x,nonce)=>{
  usedNonces.add(nonce);usedSteps.add(nativeReplayKey(provider,x));
  const sequence=nativeSequenceKey(provider,x);if(sequence!==null)usedSequences.add(sequence);
 };
 // Fail closed on existing corrupt ledger; fresh broker cannot reuse receipts.
 for(const name of fs.readdirSync(ledgerDir)){
  fail(/^[a-f0-9]{64}\.json$/.test(name),'unexpected file in ledger directory');
  const bytes=stableRegular(path.join(ledgerDir,name),{limit:65536});fail(sha(bytes)+'.json'===name,'ledger hash mismatch');
  const x=JSON.parse(bytes);
  const valid=provider==='agy'?(x?.schemaVersion===1&&x.kind==='lf-uec-trusted-witness'&&!Object.hasOwn(x,'provider')&&typeof x.nonce==='string'&&nonceRx.test(x.nonce)&&storedNativeStartMatches('agy',x)):
    validCodexLedger(x,{sourceRevision,imageId,executionImageId});
  fail(valid&&available(x,x.nonce),'ledger identity mismatch');
  reserve(x,x.nonce);records.push({receiptSha256:sha(bytes),nonce:x.nonce,taskId:x.taskId})
 }
 async function scan(ctx){
  fail(identity(ctx,provider)&&ctx.imageId===imageId,'invalid authenticated task identity');
  const parsed=projectNativeStart(provider,ctx.nativeStart,ctx.repositoryId);
  if(!parsed||!available(ctx,parsed.nonce))return null;
  const {nonce,selector}=parsed;
  // Reject unknown mounts before touching the model-controlled mailbox.
  const c=await inspect(ctx.containerId);subjectMount(c,ctx,stageRoot,ledgerDir,imageId);
  const m=openMailbox(ctx.workspace);if(!m)return null;
  let snapshotDir=null;
  try{
   if(!available(ctx,nonce)||existsEntry(path.join(m.base,resName(nonce)))||!request(m,nonce,selector))return null;
   reserve(ctx,nonce);
   const startedAt=new Date().toISOString();
   // Snapshot as sibling under a host-only staging directory, never mounted in
   // the subject. The receipt dir contains only digest-named receipt files.
   snapshotDir=fs.mkdtempSync(path.join(path.dirname(ledgerDir),'.lf-witness-snapshot-'));
   fail(c.Mounts.every(x=>!overlap(fs.realpathSync(x.Source),snapshotDir)),'snapshot overlaps model mount');
   fs.chmodSync(snapshotDir,0o700);
   const snapshot=snapshotRepository(ctx.workspace,ctx.repositoryId,snapshotDir);
   const result=await executeSnapshot(snapshotDir,snapshot,selector,executionImageId);
   // Check that subject is still the exact observed running container.
   subjectMount(await inspect(ctx.containerId),ctx,stageRoot,ledgerDir,imageId);
   const item={schemaVersion:provider==='agy'?1:2,kind:'lf-uec-trusted-witness',...(provider==='codex'?{provider}:{}),nonce,selector,runId:ctx.runId,taskId:ctx.taskId,nodeId:ctx.nodeId,attempt:ctx.attempt,runnerId:ctx.runnerId,containerId:ctx.containerId,repositoryId:ctx.repositoryId,sourceRevision,hostImageId:imageId,executionImageId,nativeStart:parsed.nativeStart,snapshot,...result,startedAt,completedAt:new Date().toISOString(),scope:'actual offline snapshot test process; not semantic assertion proof'};
   const bytes=Buffer.from(JSON.stringify(item)+'\n'),receiptSha256=sha(bytes);
   const f=path.join(ledgerDir,receiptSha256+'.json'),fd=fs.openSync(f,fs.constants.O_WRONLY|fs.constants.O_CREAT|fs.constants.O_EXCL|fs.constants.O_NOFOLLOW,0o600);
   try{fs.writeFileSync(fd,bytes);fs.fsyncSync(fd)}finally{fs.closeSync(fd)}
   records.push({receiptSha256,nonce,taskId:ctx.taskId});
   const {exitCode,signal,tests,pass,fail:failCount}=item.execution;
   const reply={version:1,nonce,status:'complete',receiptSha256,exitCode,signal,tests,pass,fail:failCount};
   publish(m,nonce,reply);return reply
  }catch(e){
   // A pre-existing/forged response cannot be overwritten. The host ledger
   // never trusts it. Do not expose request bytes, paths or child stdout.
   const reply={version:1,nonce,status:'blocked',receiptSha256:null,exitCode:null,signal:null,tests:null,pass:null,fail:null};
   try{if(!existsEntry(path.join(m.base,resName(nonce))))publish(m,nonce,reply)}catch{}
   return {...reply,reason:noRaw(e)}
  }finally{
   if(snapshotDir)fs.rmSync(snapshotDir,{recursive:true,force:true});
   fs.closeSync(m.fd)
  }
 }
 return {scan,receipts:()=>records.map(x=>({...x}))}
}
