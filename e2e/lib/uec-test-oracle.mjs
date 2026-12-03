// Independent fixed HTTP oracle for the synthetic checkout fixture. This
// launches no models and never imports candidate bytes in the host/controller.
// Caller MUST attest stageDirectory is host-only, outside all model mounts.
// The actual candidate process and controller have distinct nonroot UIDs in
// one network-none container; candidate stdout is never consumed as evidence.
import fs from 'node:fs';
import path from 'node:path';
import {createHash,randomBytes} from 'node:crypto';
import {spawnSync} from 'node:child_process';

const digest=value=>typeof value==='string'&&/^[a-f0-9]{64}$/.test(value);
const imageDigest=value=>typeof value==='string'&&/^sha256:[a-f0-9]{64}$/.test(value);
const sha=bytes=>createHash('sha256').update(bytes).digest('hex');
const fixed=['README.md','package.json','src/main.mjs'];
const service='src/service.mjs';
const all=[...fixed,service];
const requireThat=(condition,message)=>{if(!condition)throw new Error(message)};
const exactKeys=(obj,keys)=>obj&&typeof obj==='object'&&!Array.isArray(obj)&&JSON.stringify(Object.keys(obj).sort())===JSON.stringify([...keys].sort());
const hostEnv={PATH:'/usr/bin:/bin',HOME:'/nonexistent',LANG:'C.UTF-8',LC_ALL:'C.UTF-8',DOCKER_HOST:'unix:///var/run/docker.sock'};
const cleanEnv=['PATH=/usr/local/bin:/usr/bin:/bin','HOME=/nonexistent','LANG=C.UTF-8','LC_ALL=C.UTF-8','NODE_ENV=test','TZ=UTC'];
const port=36957;
const marker='LF_UEC_HTTP_ORACLE_V1 ';

function validateInputs({stageDirectory,imageId,files,serviceSha256,fixtureFileSha256}){
 requireThat(imageDigest(imageId),'exact local oracle image pin required');
 requireThat(digest(serviceSha256)&&exactKeys(fixtureFileSha256,fixed)&&fixed.every(f=>digest(fixtureFileSha256[f])),'invalid oracle byte pins');
 requireThat(exactKeys(files,all),'invalid oracle snapshot inventory');
 const bytes=Object.fromEntries(all.map(f=>{
  const input=files[f];requireThat(typeof input==='string'||Buffer.isBuffer(input),'invalid oracle file bytes');
  const body=Buffer.from(input);requireThat(body.length>0&&body.length<=65536,'oracle file byte bound exceeded');
  requireThat(sha(body)===(f===service?serviceSha256:fixtureFileSha256[f]),'oracle file pin mismatch');
  return [f,body];
 }));
 requireThat(typeof stageDirectory==='string'&&path.isAbsolute(stageDirectory)&&!/[\r\n,]/.test(stageDirectory)&&path.resolve(stageDirectory)===stageDirectory&&fs.realpathSync(stageDirectory)===stageDirectory,'invalid host-only oracle stage path');
 const st=fs.lstatSync(stageDirectory);
 requireThat(st.isDirectory()&&!st.isSymbolicLink()&&st.uid===process.getuid()&&(st.mode&0o777)===0o700,'oracle stage must be host-owned private directory');
 return bytes;
}
function docker(args,{timeout=20000,maxBuffer=262144}={}){
 return spawnSync('/usr/bin/docker',args,{env:hostEnv,stdio:['ignore','pipe','pipe'],encoding:'utf8',timeout,maxBuffer,killSignal:'SIGKILL'});
}
function output(result,message){
 requireThat(!result.error&&result.signal===null&&result.status===0,message);
 return result.stdout;
}
function inspect(id){
 const result=docker(['container','inspect','--format','{{json .}}',id],{maxBuffer:1048576});
 const raw=output(result,'oracle container inspect failed');
 let parsed;try{parsed=JSON.parse(raw)}catch{throw Error('oracle container inspect invalid')}
 return parsed;
}
function containerIsolation(c,{id,imageId,snapshot,nonce,entrypoint,cmd}){
 const h=c.HostConfig||{},config=c.Config||{},mounts=c.Mounts||[];
 requireThat(c.Id===id&&c.Image===imageId&&config.User==='1000:1000'&&config.Labels?.['lf.uec.oracle']===nonce&&
   JSON.stringify(config.Entrypoint)===JSON.stringify(entrypoint)&&JSON.stringify(config.Cmd)===JSON.stringify(cmd),'oracle container identity mismatch');
 const networkDisabled=h.NetworkMode==='none'&&Object.keys(c.NetworkSettings?.Networks||{}).every(n=>n==='none')&&
  Object.values(c.NetworkSettings?.Networks||{}).every(n=>!n.IPAddress&&!n.GlobalIPv6Address)&&!h.PublishAllPorts&&Object.keys(h.PortBindings||{}).length===0;
 const readOnlyRootfs=h.ReadonlyRootfs===true;
 const snapshotReadOnly=mounts.length===1&&mounts[0].Type==='bind'&&mounts[0].Source===snapshot&&mounts[0].Destination==='/fixture'&&mounts[0].RW===false;
 const capDropAll=Array.isArray(h.CapDrop)&&h.CapDrop.includes('ALL')&&!(h.CapAdd||[]).length;
 const noNewPrivileges=(h.SecurityOpt||[]).some(v=>v==='no-new-privileges' || v==='no-new-privileges:true');
 const privatePidIpc=(h.PidMode||'')===''&&h.IpcMode==='private'&&h.UTSMode!=='host'&&!h.CgroupnsMode?.includes('host');
 requireThat(networkDisabled&&readOnlyRootfs&&snapshotReadOnly&&capDropAll&&noNewPrivileges&&privatePidIpc&&h.Privileged===false&&
  !(h.Devices||[]).length&&!(h.DeviceRequests||[]).length&&h.LogConfig?.Type==='none'&&h.PidsLimit===64&&h.Memory===268435456,'oracle container isolation mismatch');
 return {networkDisabled,readOnlyRootfs,snapshotReadOnly,capDropAll,noNewPrivileges,privatePidIpc,privileged:false,boundedResources:true,candidateStdoutIgnored:true};
}

// This function is stringified into a host-controlled docker exec command.
// It uses only Node builtins and a fixed loopback URL, NEVER candidate imports.
async function controller(){
 const fs=await import('node:fs');
 const fixedPort=36957;
 const status=pid=>fs.readFileSync('/proc/'+pid+'/status','utf8');
 const credentials=(text,key,id)=>new RegExp('^'+key+':\\s+'+id+'\\s+'+id+'\\s+'+id+'\\s+'+id+'\\s*$','m').test(text);
 const safeCaps=text=>/^CapEff:\s+0+\s*$/m.test(text)&&/^NoNewPrivs:\s+1\s*$/m.test(text);
 const result={oracleExit:2,oracleLog:'oracle controller isolation invalid',controllerUid:null,candidateUid:null,distinctUidVerified:false,crossUidFdDenied:false};
 try{
  const own=status('self'),candidate=status('1');
  if(process.getuid()!==65534||process.getgid()!==65534||!credentials(own,'Uid',65534)||!credentials(own,'Gid',65534)||
      !credentials(candidate,'Uid',1000)||!credentials(candidate,'Gid',1000)||!safeCaps(own)||!safeCaps(candidate))throw Error('uid');
  result.controllerUid=65534;result.candidateUid=1000;result.distinctUidVerified=true;
  try{
   const fd=fs.openSync('/proc/1/fd/1',fs.constants.O_WRONLY|fs.constants.O_NONBLOCK|fs.constants.O_NOCTTY);fs.closeSync(fd);
   throw Error('cross uid fd unexpectedly accessible');
  }catch(error){if(!['EACCES','EPERM'].includes(error?.code))throw Error('cross uid fd boundary unverified')}
  result.crossUidFdDenied=true;
  const submit=async(email,waitForStart=false)=>{
   const deadline=Date.now()+8000;
   for(;;){
    try{return await fetch('http://127.0.0.1:'+fixedPort+'/accounts',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email}),signal:AbortSignal.timeout(3000),redirect:'error'})}
    catch(error){if(!waitForStart||error?.cause?.code!=='ECONNREFUSED'||Date.now()>=deadline)throw Error('http unavailable');await new Promise(r=>setTimeout(r,100))}
   }
  };
  result.oracleExit=1;result.oracleLog='candidate HTTP endpoint unavailable';
  const empty=await submit('',true);
  const emptyStatus=empty.status;await empty.body?.cancel();
  if(emptyStatus!==400){result.oracleLog='empty: expected 400, actual '+emptyStatus;return finish(result)}
  const white=await submit('  ');const whiteStatus=white.status;await white.body?.cancel();
  if(whiteStatus!==400){result.oracleLog='whitespace: expected 400, actual '+whiteStatus;return finish(result)}
  const valid=await submit('fixture@example.invalid');
  if(valid.status!==201){const code=valid.status;await valid.body?.cancel();result.oracleLog='valid: expected 201, actual '+code;return finish(result)}
  const reader=valid.body.getReader();let count=0,body='';const decoder=new TextDecoder();
  try{for(;;){const {value,done}=await reader.read();if(done)break;count+=value.byteLength;if(count>8192){result.oracleLog='candidate response bound exceeded';return finish(result)}body+=decoder.decode(value,{stream:true})}}
  finally{await reader.cancel()}
  let parsed;try{parsed=JSON.parse(body+decoder.decode())}catch{result.oracleLog='candidate response invalid JSON';return finish(result)}
  if(parsed?.id!==1){result.oracleLog='invalid accounts must not create records';return finish(result)}
  result.oracleExit=0;result.oracleLog='4 independent HTTP assertions PASS';
 }catch{
  // Do not include arbitrary exception strings or HTTP bodies/headers.
 }
 return finish(result);
 function finish(observed){console.log('LF_UEC_HTTP_ORACLE_V1 '+JSON.stringify(observed));process.exitCode=observed.oracleExit}
}
function parseController(execResult){
 requireThat(!execResult.error&&execResult.signal===null&&[0,1,2].includes(execResult.status),'independent oracle controller execution failed');
 requireThat(execResult.stderr.trim()===''&&execResult.stdout.startsWith(marker)&&execResult.stdout.trimEnd().split(/\r?\n/).length===1,'independent oracle controller receipt invalid');
 let r;try{r=JSON.parse(execResult.stdout.trimEnd().slice(marker.length))}catch{throw Error('independent oracle controller receipt invalid')}
 requireThat(exactKeys(r,['oracleExit','oracleLog','controllerUid','candidateUid','distinctUidVerified','crossUidFdDenied'])&&[0,1].includes(r.oracleExit)&&
  r.oracleExit===execResult.status&&r.controllerUid===65534&&r.candidateUid===1000&&r.distinctUidVerified===true&&r.crossUidFdDenied===true,'independent oracle controller identity or exit mismatch');
 const ok=r.oracleLog==='4 independent HTTP assertions PASS';
 const allowedFailure=['candidate HTTP endpoint unavailable','candidate response bound exceeded','candidate response invalid JSON','invalid accounts must not create records'].includes(r.oracleLog)||/^(?:empty|whitespace): expected 400, actual [1-5][0-9]{2}$/.test(r.oracleLog)||/^valid: expected 201, actual [1-5][0-9]{2}$/.test(r.oracleLog);
 requireThat(r.oracleExit===0?ok:allowedFailure,'independent oracle log mismatch');
 return r;
}

// The Docker server is explicitly the local host's daemon, not a candidate
// Docker socket. No credentials, network, host workspace or arbitrary mounts.
export async function runTrustedHttpOracle(options){
 const bytes=validateInputs(options);
 const {stageDirectory,imageId,serviceSha256}=options;
 requireThat(output(docker(['image','inspect','--format','{{.Id}}',imageId]),'pinned offline oracle image unavailable').trim()===imageId,'offline oracle image ID mismatch');
 const nonce=randomBytes(16).toString('hex'),name='lf-uec-oracle-'+nonce;
 const snapshot=fs.mkdtempSync(path.join(stageDirectory,'oracle-snapshot-'));
 let id=null,isolation=null,result=null,cleanup=false;
 const launcher="const {createService}=await import('/fixture/src/service.mjs');createService().listen("+port+",'127.0.0.1');";
 const entrypoint=['/usr/bin/env'];
 const cmd=['-i',...cleanEnv,'/usr/local/bin/node','--input-type=module','-e',launcher];
 try{
  fs.mkdirSync(path.join(snapshot,'src'),{mode:0o700});
  for(const f of all)fs.writeFileSync(path.join(snapshot,f),bytes[f],{flag:'wx',mode:0o444});
  fs.chmodSync(path.join(snapshot,'src'),0o555);fs.chmodSync(snapshot,0o555);
  const launched=docker(['run','-d','--name',name,'--label','lf.uec.oracle='+nonce,'--pull=never','--network','none','--read-only','--cap-drop','ALL',
   '--security-opt','no-new-privileges','--ipc','private','--cgroupns','private','--user','1000:1000','--pids-limit','64','--memory','256m','--cpus','1','--ulimit','nofile=128:128',
   '--log-driver','none','--mount','type=bind,src='+snapshot+',dst=/fixture,readonly','--workdir','/fixture','--entrypoint',entrypoint[0],imageId,...cmd]);
  const actualId=output(launched,'oracle candidate container launch failed').trim();
  requireThat(/^[a-f0-9]{64}$/.test(actualId),'oracle candidate container ID invalid');id=actualId;
  const c=inspect(id);isolation=containerIsolation(c,{id,imageId,snapshot,nonce,entrypoint,cmd});
  if(c.State?.Running===true){
   const invoked=docker(['exec','--user','65534:65534','--workdir','/','--',id,'/usr/bin/env','-i',...cleanEnv,'/usr/local/bin/node','--input-type=module','-e','await ('+controller.toString()+')()'],{timeout:20000,maxBuffer:16384});
   // A candidate stopping the entire container during controller start is
   // actual behavior failure, never controller PASS based on candidate exit.
   if(invoked.status!==0&&inspect(id).State?.Running!==true&&!(invoked.stdout||'').startsWith(marker))result={oracleExit:1,oracleLog:'candidate process stopped before oracle',controllerUid:null,candidateUid:1000,distinctUidVerified:false,crossUidFdDenied:false};
   else result=parseController(invoked);
  }else result={oracleExit:1,oracleLog:'candidate process stopped before oracle',controllerUid:null,candidateUid:1000,distinctUidVerified:false,crossUidFdDenied:false};
  // Check the mounted host snapshot after execution too, and never use logs
  // or exit state of the untrusted PID 1 as a positive oracle result.
  for(const f of all)requireThat(sha(fs.readFileSync(path.join(snapshot,f)))===sha(bytes[f]),'oracle snapshot drift');
 }finally{
  try{
   const ids=output(docker(['ps','-aq','--filter','label=lf.uec.oracle='+nonce]),'oracle cleanup unable to inspect owned containers').trim().split(/\r?\n/).filter(Boolean);
   requireThat(ids.length<=1&&ids.every(x=>/^[a-f0-9]{12,64}$/.test(x)),'oracle cleanup owned container identity invalid');
   if(ids.length){const owned=inspect(ids[0]);requireThat(owned.Config?.Labels?.['lf.uec.oracle']===nonce&&owned.Image===imageId&&(!id||owned.Id===id),'oracle cleanup foreign container refused');output(docker(['rm','-f',owned.Id]),'owned oracle container removal failed')}
   cleanup=output(docker(['ps','-aq','--filter','label=lf.uec.oracle='+nonce]),'oracle cleanup verification unavailable').trim()==='';
   requireThat(cleanup,'owned oracle container still exists');
  }finally{
   fs.chmodSync(snapshot,0o700);if(fs.existsSync(path.join(snapshot,'src')))fs.chmodSync(path.join(snapshot,'src'),0o700);
   fs.rmSync(snapshot,{recursive:true,force:true});
  }
 }
 requireThat(result&&isolation&&id&&cleanup,'incomplete independent oracle result');
 const {distinctUidVerified,crossUidFdDenied,...observed}=result;
 return {...observed,serviceSha256,imageId,containerId:id,isolation:{...isolation,distinctUidVerified,crossUidFdDenied},cleanup};
}
