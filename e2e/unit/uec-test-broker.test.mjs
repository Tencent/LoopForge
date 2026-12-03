import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {createHash,randomBytes} from 'node:crypto';
import {execFile,execFileSync} from 'node:child_process';
import {test} from 'node:test';
import {parseWitnessCommand, snapshotRepository, createWitnessBroker, projectTapDiagnostics, isolatedContainerGuard} from '../lib/uec-test-broker.mjs';
const sha=b=>createHash('sha256').update(b).digest('hex');
const root=fs.realpathSync(process.env.LF_BROKER_TEST_TMP||os.tmpdir());
const repoId='repo-witness-fixture';
const nonce='a'.repeat(32);
const command=n=>`cd /workspace/${repoId} && /usr/local/bin/lf-uec-test-witness --broker ${n} all`;
const fixture=(base)=>{
 const repo=path.join(base,repoId);fs.mkdirSync(repo,{mode:0o700});fs.mkdirSync(path.join(repo,'src'));fs.mkdirSync(path.join(repo,'test'));
 for(const [f,v] of Object.entries({'README.md':'synthetic','package.json':'{"type":"module","scripts":{"test":"echo NEVER_EXECUTE"}}','src/main.mjs':'export {};','src/service.mjs':'export const x=1;','test/smoke.test.mjs':"import{test}from'node:test';import assert from'node:assert/strict';import{x}from'../src/service.mjs';test('works',()=>assert.equal(x,1));\n"}))fs.writeFileSync(path.join(repo,f),v);
 return repo
};
const tmp=()=>fs.mkdtempSync(path.join(root,'fixture-test-'));
const clean=p=>fs.rmSync(p,{recursive:true,force:true});
const docker=args=>execFileSync('/usr/bin/docker',args,{encoding:'utf8',timeout:15000,maxBuffer:32768}).trim();
test('exact names and shell syntax only',()=>{
 assert.deepEqual(parseWitnessCommand(command(nonce),repoId),{nonce,selector:'all'});
 assert.deepEqual(parseWitnessCommand('/usr/local/bin/lf-uec-test-witness --broker '+nonce+' test/smoke.test.mjs',repoId),{nonce,selector:'test/smoke.test.mjs'});
 for(const c of [command(nonce)+'; echo fake',command(nonce)+' > /tmp/out',command(nonce).replace('all','test/../x.test.mjs'),command(nonce).replace(repoId,'other'),command(nonce).replace(nonce,'A'.repeat(32)),command(nonce).replace(' all',' all && true'),command(nonce).replace(' --broker','   --broker')])assert.equal(parseWitnessCommand(c,repoId),null);
});
test('approved stable file inventory only; refuse symlink/hardlink/overbound',()=>{
 const t=tmp();try{
 const repo=fixture(t);const dst=path.join(t,'snapshot');fs.mkdirSync(dst);
 const s=snapshotRepository(t,repoId,dst);
 assert.equal(s.snapshotSha256,sha(JSON.stringify(s.files)));assert.deepEqual(s.testPaths,['test/smoke.test.mjs']);
 assert.equal(s.files['src/service.mjs'].sha256,sha('export const x=1;'));assert.equal(fs.readFileSync(path.join(dst,'src/service.mjs'),'utf8'),'export const x=1;');
 fs.writeFileSync(path.join(repo,'test','notes.txt'),'unapproved');const dst2=path.join(t,'snapshot2');fs.mkdirSync(dst2);assert.throws(()=>snapshotRepository(t,repoId,dst2));fs.unlinkSync(path.join(repo,'test','notes.txt'));
 const external=path.join(t,'external');fs.writeFileSync(external,'synthetic secret');const service=path.join(repo,'src/service.mjs');fs.unlinkSync(service);fs.symlinkSync(external,service);const d3=path.join(t,'snapshot3');fs.mkdirSync(d3);assert.throws(()=>snapshotRepository(t,repoId,d3));fs.unlinkSync(service);fs.linkSync(external,service);const d4=path.join(t,'snapshot4');fs.mkdirSync(d4);assert.throws(()=>snapshotRepository(t,repoId,d4));fs.unlinkSync(service);fs.writeFileSync(service,'x'.repeat(70000));const d5=path.join(t,'snapshot5');fs.mkdirSync(d5);assert.throws(()=>snapshotRepository(t,repoId,d5));
 }finally{clean(t)}
});
test('malformed or excessive TAP counters are all unknown; no partial client fields',()=>{
 const tap=(n,p,f)=>Buffer.from('# tests '+n+'\n# pass '+p+'\n# fail '+f+'\n');
 assert.deepEqual(projectTapDiagnostics(tap(2,1,1),Buffer.alloc(0)),{tests:2,pass:1,fail:1,expectedAssertion:false});
 for(const output of [tap(1,2,0),tap(1001,1001,0),Buffer.from('# tests 2\n# pass 1'),Buffer.from('# tests 2\n# tests 2\n# pass 1\n# fail 1')]){
  const r=projectTapDiagnostics(output,Buffer.alloc(0));assert.deepEqual([r.tests,r.pass,r.fail],[null,null,null]);
 }
});
test('rejects shared host namespaces, added capabilities/devices and unconfined security',()=>{
 const base={User:'1000:1000',Host:{Privileged:false,CapDrop:['ALL'],SecurityOpt:['no-new-privileges'],PidMode:'',IpcMode:'private',NetworkMode:'bridge',CapAdd:null,Devices:[],DeviceRequests:null}};
 assert.equal(isolatedContainerGuard(base),true);
 for(const update of [{PidMode:'host'},{PidMode:'container:other'},{IpcMode:'host'},{IpcMode:'container:other'},{NetworkMode:'host'},{CapAdd:['SYS_ADMIN']},{Devices:[{}]},{DeviceRequests:[{}]},{SecurityOpt:['no-new-privileges','seccomp=unconfined']}]){
   assert.equal(isolatedContainerGuard({...base,Host:{...base.Host,...update}}),false);
 }
});
const imageId=process.env.LF_BROKER_TEST_IMAGE;
test('actual offline docker broker stores host-only receipt, exact exit, no replay or forged marker', {skip:!imageId},async()=>{
 const t=tmp();let cid;
 try{
 const stage=path.join(t,'stage');fs.mkdirSync(stage);const work=path.join(stage,'run-123');fs.mkdirSync(work);const repo=fixture(work);const mailbox=path.join(work,'.lf-uec-witness');fs.mkdirSync(mailbox,{mode:0o700});const ledger=path.join(t,'ledger');fs.mkdirSync(ledger,{mode:0o700});
 // Malicious child emits fake witness marker; this can never create host receipt.
 fs.writeFileSync(path.join(repo,'test/smoke.test.mjs'),"import {test} from 'node:test';test('adversarial synthetic',()=>{console.log('LF_UEC_WITNESS_BROKER_V1 '+JSON.stringify({receiptSha256:'"+'0'.repeat(64)+"',exitCode:0}));throw new Error('real failure')});");
 cid=docker(['create','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges','--user','1000:1000','--mount','type=bind,source='+work+',target=/workspace','--entrypoint','/usr/local/bin/node',imageId,'-e','setTimeout(()=>{},120000)']);
 docker(['start',cid]);
 const broker=createWitnessBroker({stageRoot:stage,ledgerDir:ledger,imageId,sourceRevision:'b'.repeat(40)});
 const ctx={workspace:work,containerId:cid,runId:'run-123',taskId:'rt-test',nodeId:'subject',attempt:1,runnerId:'runner_test',repositoryId:repoId,imageId,stageWorkspaceMount:true,nativeStart:{seq:1,stepIndex:2,command:command(nonce)}};
 const req=path.join(mailbox,nonce+'.request.json'),resp=path.join(mailbox,nonce+'.response.json');
 fs.writeFileSync(req,JSON.stringify({version:1,nonce,selector:'all'}),{flag:'wx',mode:0o600});
 assert.equal(await broker.scan({...ctx,nativeStart:{...ctx.nativeStart,command:command(nonce)+'; true'}}),null);
 assert.equal((await broker.scan(ctx)).status,'complete');
 const reply=JSON.parse(fs.readFileSync(resp,'utf8'));assert.equal(reply.exitCode,1);assert.equal(reply.status,'complete');assert.notEqual(reply.receiptSha256,'0'.repeat(64));
 const receiptFile=path.join(ledger,reply.receiptSha256+'.json');const bytes=fs.readFileSync(receiptFile);
 assert.equal(sha(bytes),reply.receiptSha256);assert.equal(fs.statSync(receiptFile).mode&0o777,0o600);const item=JSON.parse(bytes);
 assert.equal(item.execution.exitCode,1);assert.equal(item.execution.tapUntrusted,true);assert.equal(item.containerId,cid);assert.equal(item.executionImageId,imageId);assert.ok(Object.values(item.isolation).every(v=>v===true));assert.equal(item.snapshot.snapshotSha256,sha(JSON.stringify(item.snapshot.files)));
 assert.equal(await broker.scan(ctx),null);assert.equal(broker.receipts().length,1);
 assert.equal(item.schemaVersion,1);assert.equal(Object.hasOwn(item,'provider'),false);
 assert.deepEqual(item.nativeStart,{seq:1,stepIndex:2,commandSha256:sha(command(nonce))});
 const restoredAGY=createWitnessBroker({stageRoot:stage,ledgerDir:ledger,imageId,sourceRevision:'b'.repeat(40)});
 assert.equal(restoredAGY.receipts().length,1);assert.equal(await restoredAGY.scan(ctx),null);
 // New nonce with forged pre-existing response must not execute and cannot produce ledger.
 const nonce2='b'.repeat(32);fs.writeFileSync(path.join(mailbox,nonce2+'.request.json'),JSON.stringify({version:1,nonce:nonce2,selector:'all'}),{mode:0o600});
 fs.writeFileSync(path.join(mailbox,nonce2+'.response.json'),JSON.stringify({...reply,nonce:nonce2}),{mode:0o600});
 assert.equal(await broker.scan({...ctx,nativeStart:{seq:3,stepIndex:4,command:command(nonce2)}}),null);assert.equal(broker.receipts().length,1);
 // Replay of completed nonce at another step is rejected.
 assert.equal(await broker.scan({...ctx,nativeStart:{seq:5,stepIndex:6,command:command(nonce)}}),null);assert.equal(broker.receipts().length,1);
 // Valid next request obtains real passing process, despite no user/model invocation.
 const nonce3='c'.repeat(32);fs.writeFileSync(path.join(repo,'test/smoke.test.mjs'),"import{test}from'node:test';import assert from'node:assert/strict';test('pass',()=>assert.equal(1,1));");
 fs.writeFileSync(path.join(mailbox,nonce3+'.request.json'),JSON.stringify({version:1,nonce:nonce3,selector:'all'}),{mode:0o600});
 const ok=await broker.scan({...ctx,nativeStart:{seq:7,stepIndex:8,command:command(nonce3)}});assert.equal(ok.status,'complete');assert.equal(ok.exitCode,0);assert.equal(broker.receipts().length,2);
 // Ledger location nested inside a model mount must be rejected before any test.
 const invalidLedger=path.join(work,'ledger');fs.mkdirSync(invalidLedger,{mode:0o700});
 const bad=createWitnessBroker({stageRoot:stage,ledgerDir:invalidLedger,imageId,sourceRevision:'b'.repeat(40)});
 const nonce4='d'.repeat(32);fs.writeFileSync(path.join(mailbox,nonce4+'.request.json'),JSON.stringify({version:1,nonce:nonce4,selector:'all'}),{mode:0o600});
 await assert.rejects(()=>bad.scan({...ctx,nativeStart:{seq:9,stepIndex:10,command:command(nonce4)}}),/ledger.*mount/i);assert.equal(bad.receipts().length,0);
 }finally{if(cid)docker(['rm','-f',cid]);clean(t)}
});
test('actual root-owned immutable client handshake with host-only offline Docker execution', {skip:!imageId||process.env.LF_BROKER_TEST_CLIENT!=='1'},async()=>{
 const t=tmp();let cid;
 try{
 const stage=path.join(t,'stage');fs.mkdirSync(stage);const work=path.join(stage,'run-456');fs.mkdirSync(work);const repo=fixture(work);const mailbox=path.join(work,'.lf-uec-witness');fs.mkdirSync(mailbox,{mode:0o700});const ledger=path.join(t,'ledger');fs.mkdirSync(ledger,{mode:0o700});
 const git=args=>execFileSync('/usr/bin/git',args,{cwd:repo,env:{PATH:'/usr/bin:/bin',HOME:'/nonexistent',GIT_CONFIG_GLOBAL:'/dev/null',GIT_CONFIG_NOSYSTEM:'1',GIT_AUTHOR_NAME:'Synthetic',GIT_AUTHOR_EMAIL:'fixture@example.invalid',GIT_COMMITTER_NAME:'Synthetic',GIT_COMMITTER_EMAIL:'fixture@example.invalid'},stdio:'pipe'});
 git(['init','-q','-b','main']);git(['add','.']);git(['commit','-q','-m','synthetic']);
 cid=docker(['create','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges','--user','1000:1000','--mount','type=bind,source='+work+',target=/workspace','--entrypoint','/usr/local/bin/node',imageId,'-e','setTimeout(()=>{},120000)']);
 docker(['start',cid]);
 const broker=createWitnessBroker({stageRoot:stage,ledgerDir:ledger,imageId,sourceRevision:'b'.repeat(40)});
 const n='e'.repeat(32);
 const client=new Promise(resolve=>execFile('/usr/bin/docker',['exec','-w','/workspace/'+repoId,cid,'/usr/local/bin/lf-uec-test-witness','--broker',n,'all'],{encoding:'utf8',timeout:20000,maxBuffer:8192},(error,stdout,stderr)=>resolve({error,stdout,stderr})));
 const ctx={workspace:work,containerId:cid,runId:'run-456',taskId:'rt-client-offline',nodeId:'subject',attempt:1,runnerId:'runner_test',repositoryId:repoId,imageId,stageWorkspaceMount:true,nativeStart:{seq:1,stepIndex:2,command:command(n)}};
 let reply=null;
 for(let i=0;i<30&&!reply;i++){await new Promise(r=>setTimeout(r,100));reply=await broker.scan(ctx)}
 assert.equal(reply?.status,'complete');assert.equal(reply.exitCode,0);
 const actual=await client;assert.equal(actual.error,null);assert.equal(actual.stderr,'');
 const match=actual.stdout.match(/^LF_UEC_WITNESS_BROKER_V1 ([^\r\n]+)\r?\n?$/);assert.ok(match);
 assert.deepEqual(JSON.parse(match[1]),reply);
 const f=path.join(ledger,reply.receiptSha256+'.json');assert.equal(sha(fs.readFileSync(f)),reply.receiptSha256);assert.equal(broker.receipts().length,1);
 // Host-only ledger inaccessible from subject: no mount source overlap.
 const inside=docker(['exec',cid,'/usr/local/bin/node','-e','console.log(require("fs").existsSync("/workspace/ledger"))']);assert.equal(inside,'false');
 }finally{if(cid)docker(['rm','-f',cid]);clean(t)}
});
test('actual offline Codex broker binds exact wrapper and v2 native item identity; prevents replay across restart', {skip:!imageId||process.env.LF_BROKER_TEST_CLIENT!=='1'},async()=>{
 const t=tmp();let cid;
 try{
 const stage=path.join(t,'stage');fs.mkdirSync(stage);const work=path.join(stage,'run-789');fs.mkdirSync(work);const repo=fixture(work);const mailbox=path.join(work,'.lf-uec-witness');fs.mkdirSync(mailbox,{mode:0o700});const ledger=path.join(t,'ledger');fs.mkdirSync(ledger,{mode:0o700});
 fs.writeFileSync(path.join(repo,'test/smoke.test.mjs'),"import{test}from'node:test';import assert from'node:assert/strict';test('synthetic red',()=>assert.equal(201,400));");
 const git=args=>execFileSync('/usr/bin/git',args,{cwd:repo,env:{PATH:'/usr/bin:/bin',HOME:'/nonexistent',GIT_CONFIG_GLOBAL:'/dev/null',GIT_CONFIG_NOSYSTEM:'1',GIT_AUTHOR_NAME:'Synthetic',GIT_AUTHOR_EMAIL:'fixture@example.invalid',GIT_COMMITTER_NAME:'Synthetic',GIT_COMMITTER_EMAIL:'fixture@example.invalid'},stdio:'pipe'});
 git(['init','-q','-b','main']);git(['add','.']);git(['commit','-q','-m','synthetic red']);
 cid=docker(['create','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges','--user','1000:1000','--mount','type=bind,source='+work+',target=/workspace','--entrypoint','/usr/local/bin/node',imageId,'-e','setTimeout(()=>{},120000)']);
 docker(['start',cid]);
 const config={provider:'codex',stageRoot:stage,ledgerDir:ledger,imageId,sourceRevision:'b'.repeat(40)};
 const broker=createWitnessBroker(config);
 const wrapped=n=>"/bin/bash -lc '"+command(n)+"'";
 const ctx=(n,itemId,seq)=>({provider:'codex',workspace:work,containerId:cid,runId:'run-789',taskId:'rt-codex-offline',nodeId:'subject',attempt:1,runnerId:'runner_test',repositoryId:repoId,imageId,stageWorkspaceMount:true,nativeStart:{seq,itemId,command:wrapped(n)}});
 const redNonce='1'.repeat(32),redCtx=ctx(redNonce,'item_1',11);
 await assert.rejects(()=>broker.scan({...redCtx,provider:undefined}),/identity/i);
 await assert.rejects(()=>broker.scan({...redCtx,provider:'agy'}),/identity/i);
 assert.equal(await broker.scan({...redCtx,nativeStart:{...redCtx.nativeStart,command:command(redNonce)}}),null);
 assert.equal(await broker.scan({...redCtx,nativeStart:{...redCtx.nativeStart,command:wrapped(redNonce)+'; true'}}),null);
 const client=n=>new Promise(resolve=>execFile('/usr/bin/docker',['exec','-w','/workspace',cid,'/bin/bash','-lc',command(n)],{encoding:'utf8',timeout:20000,maxBuffer:8192},(error,stdout,stderr)=>resolve({error,stdout,stderr})));
 async function transact(b,c,n,code){
  const process=client(n);let reply=null;
  for(let i=0;i<30&&!reply;i++){await new Promise(r=>setTimeout(r,100));reply=await b.scan(c)}
  assert.equal(reply?.status,'complete');assert.equal(reply.exitCode,code);
  const actual=await process;assert.equal(actual.error?.code??0,code);
  const match=actual.stdout.match(/^LF_UEC_WITNESS_BROKER_V1 ([^\r\n]+)\r?\n?$/);assert.ok(match);assert.deepEqual(JSON.parse(match[1]),reply);
  const bytes=fs.readFileSync(path.join(ledger,reply.receiptSha256+'.json'));assert.equal(sha(bytes),reply.receiptSha256);
  const item=JSON.parse(bytes);assert.equal(item.provider,'codex');assert.equal(item.schemaVersion,2);
  assert.deepEqual(item.nativeStart,{seq:c.nativeStart.seq,itemId:c.nativeStart.itemId,commandSha256:sha(c.nativeStart.command),payloadSha256:sha(command(n))});
  assert.equal(item.execution.exitCode,code);assert.ok(Object.values(item.isolation).every(v=>v===true));assert.equal(item.containerId,cid);return item;
 }
 const red=await transact(broker,redCtx,redNonce,1);assert.equal(red.execution.expectedAssertion,true);
 const restored=createWitnessBroker(config);assert.equal(restored.receipts().length,1);
 const request=n=>fs.writeFileSync(path.join(mailbox,n+'.request.json'),JSON.stringify({version:1,nonce:n,selector:'all'}),{flag:'wx',mode:0o600});
 const replayNonce='2'.repeat(32);request(replayNonce);
 assert.equal(await restored.scan(ctx(replayNonce,'item_1',20)),null); // same native item, different nonce/seq
 assert.equal(await restored.scan(ctx(replayNonce,'item_2',11)),null); // same event seq, different item/nonce
 assert.equal(await restored.scan(ctx(redNonce,'item_2',20)),null); // same nonce
 assert.equal(restored.receipts().length,1);
 fs.writeFileSync(path.join(repo,'test/smoke.test.mjs'),"import{test}from'node:test';import assert from'node:assert/strict';test('synthetic green',()=>assert.equal(400,400));");
 const greenNonce='3'.repeat(32);await transact(restored,ctx(greenNonce,'item_2',21),greenNonce,0);assert.equal(restored.receipts().length,2);
 assert.throws(()=>createWitnessBroker({...config,provider:'agy'}),/ledger/i);
 assert.throws(()=>createWitnessBroker({...config,provider:'grok'}),/provider/i);
 assert.throws(()=>createWitnessBroker({...config,sourceRevision:'c'.repeat(40)}),/ledger/i);
 // Content-addressed corruption must not be accepted simply because its filename hash is right.
 const n='4'.repeat(32);
 const tamperBase={...red,nonce:n,nativeStart:{seq:30,itemId:'item_3',commandSha256:sha(wrapped(n)),payloadSha256:sha(command(n))}};
 for(const change of [
  {nativeStart:{...tamperBase.nativeStart,payloadSha256:'0'.repeat(64)}},
  {execution:{...red.execution,exitCode:'1'}},
  {snapshot:{...red.snapshot,files:'not a file map',snapshotSha256:sha(JSON.stringify('not a file map'))}},
  {execution:{...red.execution,command:['/bin/sh','-c','true']}},
 ]){
  const bytes=Buffer.from(JSON.stringify({...tamperBase,...change})+'\n'),bad=path.join(ledger,sha(bytes)+'.json');
  fs.writeFileSync(bad,bytes,{mode:0o600});try{assert.throws(()=>createWitnessBroker(config),/ledger/i)}finally{fs.unlinkSync(bad)}
 }
 assert.equal(createWitnessBroker(config).receipts().length,2);
 }finally{if(cid)docker(['rm','-f',cid]);clean(t)}
});
