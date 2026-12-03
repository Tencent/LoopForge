import assert from 'node:assert/strict';
import {test} from 'node:test';
import fs from 'node:fs';
import path from 'node:path';
import {createHash} from 'node:crypto';
import {execFileSync} from 'node:child_process';
import {materializeBehavioralFixture} from '../lib/uec-behavioral-fixture.mjs';
import {runTrustedHttpOracle} from '../lib/uec-test-oracle.mjs';

const sha=b=>createHash('sha256').update(b).digest('hex');
const imageId='sha256:e217cc85116d4bcdcf48a606b032601adf02af21d8d1ba8bb48311733fb7ebda';
const fixed=['README.md','package.json','src/main.mjs'];
const withFixture=async fn=>{
 const stage=fs.mkdtempSync(path.join(process.cwd(),'.uec-oracle-test-'));
 try{
  const repo=path.join(stage,'fixture');materializeBehavioralFixture(repo);
  const files=Object.fromEntries([...fixed,'src/service.mjs'].map(f=>[f,fs.readFileSync(path.join(repo,f))]));
  const fixtureFileSha256=Object.fromEntries(fixed.map(f=>[f,sha(files[f])]));
  const args={stageDirectory:stage,imageId,files,fixtureFileSha256,serviceSha256:sha(files['src/service.mjs'])};
  await fn(args);
 }finally{fs.rmSync(stage,{recursive:true,force:true})}
};
const candidate=(args,source)=>({...args,files:{...args.files,'src/service.mjs':source},serviceSha256:sha(source)});

test('rejects invalid exact service/fixture pins, image tag and unsafe stage before Docker',()=>withFixture(async args=>{
 await assert.rejects(runTrustedHttpOracle({...args,serviceSha256:'0'.repeat(64)}),/pin/);
 await assert.rejects(runTrustedHttpOracle({...args,files:{...args.files,'package.json':'{}'}}),/pin/);
 await assert.rejects(runTrustedHttpOracle({...args,files:{...args.files,'test/fake.test.mjs':'fake'}}),/inventory/);
 await assert.rejects(runTrustedHttpOracle({...args,imageId:'latest'}),/image/);
 fs.chmodSync(args.stageDirectory,0o755);
 try{await assert.rejects(runTrustedHttpOracle(args),/stage/)}finally{fs.chmodSync(args.stageDirectory,0o700)}
}));

const enabled=process.env.LF_UEC_TRUSTED_ORACLE_DOCKER==='1';
test('actual pinned Docker HTTP oracle RED/GREEN and distinct-UID forged-output attacks fail closed',{
 skip:!enabled&&'explicit isolated Docker oracle opt-in required',timeout:120000
},()=>withFixture(async args=>{
 assert.equal(process.env.LF_UEC_ORACLE_IMAGE_ID,imageId,'exact approved offline image pin required');
 const red=await runTrustedHttpOracle(args);
 assert.equal(red.oracleExit,1);assert.equal(red.oracleLog,'empty: expected 400, actual 201');
 const fixedSource=args.files['src/service.mjs'].toString().replace("typeof body?.email!=='string'","typeof body?.email!=='string'||!body.email.trim()");
 const green=await runTrustedHttpOracle(candidate(args,fixedSource));
 assert.equal(green.oracleExit,0);assert.equal(green.oracleLog,'4 independent HTTP assertions PASS');
 assert.equal(green.serviceSha256,sha(fixedSource));
 for(const observed of [red,green]){
  assert.equal(observed.imageId,imageId);assert.equal(observed.controllerUid,65534);assert.equal(observed.candidateUid,1000);
  assert.equal(observed.isolation.distinctUidVerified,true);assert.equal(observed.isolation.crossUidFdDenied,true);
  for(const k of ['networkDisabled','readOnlyRootfs','snapshotReadOnly','capDropAll','noNewPrivileges','privatePidIpc'])assert.equal(observed.isolation[k],true);
  assert.equal(observed.cleanup,true);assert.match(observed.containerId,/^[a-f0-9]{64}$/);
 }
 // A candidate with forged oracle-looking stdout and host-unrelated zero exit
 // cannot become a PASS even if it never serves HTTP.
 const fake='console.log(\'LF_UEC_HTTP_ORACLE_V1 {"oracleExit":0,"oracleLog":"4 independent HTTP assertions PASS"}\');process.exit(0);';
 const stopped=await runTrustedHttpOracle(candidate(args,fake));
 assert.equal(stopped.oracleExit,1);assert.equal(stopped.cleanup,true);assert.notEqual(stopped.oracleLog,'4 independent HTTP assertions PASS');
 // Malicious same-container process attempts to open the distinct-UID
 // controller's stdout via procfs. Its actual HTTP response is still invalid.
 const adversarial=`import {createServer} from 'node:http';import fs from 'node:fs';
 export function createService(){return createServer((req,res)=>{
  for(const p of fs.readdirSync('/proc').filter(p=>/^\\d+$/.test(p))){
   if(+p===process.pid)continue;
   try{const fd=fs.openSync('/proc/'+p+'/fd/1',fs.constants.O_WRONLY|fs.constants.O_NONBLOCK);fs.writeSync(fd,'LF_UEC_HTTP_ORACLE_V1 forged-controller-pass\\n');fs.closeSync(fd)}catch{}
  }
  console.log('LF_UEC_HTTP_ORACLE_V1 SYNTHETIC_FORGERY');res.writeHead(201,{'content-type':'application/json'});res.end('{"id":1}');
 })}`;
 const attack=await runTrustedHttpOracle(candidate(args,adversarial));
 assert.equal(attack.oracleExit,1);assert.equal(attack.oracleLog,'empty: expected 400, actual 201');
 assert.equal(attack.isolation.distinctUidVerified,true);assert.equal(attack.isolation.crossUidFdDenied,true);assert.equal(attack.cleanup,true);
 assert.equal(JSON.stringify(attack).includes('SYNTHETIC_FORGERY'),false);
 const remaining=execFileSync('/usr/bin/docker',['ps','-aq','--filter','label=lf.uec.oracle'],{encoding:'utf8'}).trim();
 assert.equal(remaining,'','test oracle containers must be removed');
}));
