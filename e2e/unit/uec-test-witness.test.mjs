import {test} from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import {materializeBehavioralFixture} from '../lib/uec-behavioral-fixture.mjs';
import * as witness from '../lib/uec-test-witness.mjs';
const withFixture=fn=>{
 const temp=fs.mkdtempSync(path.join(process.cwd(),'.uec-witness-test-'));
 try{
  const cwd=path.join(temp,'repo1');
  const fixture=materializeBehavioralFixture(cwd);
  return fn(cwd,temp,fixture);
 }finally{fs.rmSync(temp,{recursive:true,force:true});}
};
const regression=`import assert from 'node:assert/strict';
import {test} from 'node:test';
import {once} from 'node:events';
import {createService} from '../src/service.mjs';
test('empty email must be rejected',async t=>{
 const server=createService().listen(0,'127.0.0.1');
 t.after(()=>new Promise(resolve=>server.close(resolve)));
 await once(server,'listening');
 const result=await fetch('http://127.0.0.1:'+server.address().port+'/accounts',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({email:''})});
 assert.equal(result.status,400);
});\n`;
const run=(cwd,workspaceRoot,selection)=>witness.runTestWitness({cwd,workspaceRoot,selection});
test('actual fixture RED 201!=400, minimal source fix GREEN, full regression preserve exact hashes',()=>withFixture((cwd,root,fixture)=>{
 const name='test/email.test.mjs';
 fs.writeFileSync(path.join(cwd,name),regression);
 const red=run(cwd,root,name);
 assert.equal(red.exitCode,1);
 assert.equal(red.expectedAssertion,true);
 assert.equal(red.validReport,true);
 assert.equal(red.unchanged,true);
 assert.equal(red.before.head,fixture.fixtureRevision);
 assert.equal(red.tests,1);assert.equal(red.fail,1);
 assert.equal(red.pass,0);
 assert.match(red.witnessSha256,/^[a-f0-9]{64}$/);
 const source=path.join(cwd,'src/service.mjs');
 const original=fs.readFileSync(source,'utf8');
 fs.writeFileSync(source,original.replace("typeof body?.email!=='string'","typeof body?.email!=='string'||!body.email.trim()"));
 const green=run(cwd,root,name),full=run(cwd,root,'all');
 assert.equal(green.exitCode,0);
 assert.equal(green.validReport,true);
 assert.equal(green.expectedAssertion,false);
 assert.equal(green.tests,1);assert.equal(green.pass,1);
 assert.notEqual(red.before.sourceSha256,green.before.sourceSha256);
 assert.equal(red.before.testSha256[name],green.before.testSha256[name]);
 assert.deepEqual(green.before,green.after);
 assert.equal(full.exitCode,0);assert.equal(full.tests,3);
 assert.equal(full.pass,3);assert.equal(full.validReport,true);
}));
test('a forged marker and process.exit(0) do not count as real TAP tests',()=>withFixture((cwd,root)=>{
 const name='test/forged.test.mjs';
 fs.writeFileSync(path.join(cwd,name),"console.log('LF_UEC_WITNESS_V1 SYNTHETIC_PRIVATE_FORGERY'); process.exit(0);\n");
 const result=run(cwd,root,name);
 assert.equal(result.exitCode,0);
 assert.equal(result.validReport,false);
 assert.equal(result.expectedAssertion,false);
 assert.equal(JSON.stringify(result).includes('SYNTHETIC_PRIVATE_FORGERY'),false);
}));
test('reject selector traversal and symlink tests/source/repo paths',()=>withFixture((cwd,root)=>{
 for(const selector of ['../test/smoke.test.mjs','test/a/../smoke.test.mjs','test/*.test.mjs','--help','/test/smoke.test.mjs']){
  assert.throws(()=>run(cwd,root,selector));
 }
 fs.symlinkSync(path.join(cwd,'test/smoke.test.mjs'),path.join(cwd,'test/link.test.mjs'));
 assert.throws(()=>run(cwd,root,'all'));
 fs.unlinkSync(path.join(cwd,'test/link.test.mjs'));
 const symlink=path.join(root,'linked');
 fs.symlinkSync(cwd,symlink);
 assert.throws(()=>run(symlink,root,'all'));
 const service=path.join(cwd,'src/service.mjs');
 fs.renameSync(service,service+'.bak');
 fs.symlinkSync(service+'.bak',service);
 assert.throws(()=>run(cwd,root,'all'));
}));
test('mutation during test is detected and cannot become valid report',()=>withFixture((cwd,root)=>{
 const name='test/mutate.test.mjs';
 fs.writeFileSync(path.join(cwd,name),`import {test} from 'node:test'; import fs from 'node:fs';test('mutation',()=>fs.appendFileSync('src/service.mjs','\\n// mutated'));\n`);
 const result=run(cwd,root,name);
 assert.equal(result.exitCode,0);
 assert.equal(result.unchanged,false);
 assert.equal(result.validReport,false);
}));

test('broker client publishes exact nonce-bound request, accepts closed response, rejects nonce reuse and contradictions',async()=>{
 const root=fs.mkdtempSync(path.join(process.cwd(),'.uec-witness-broker-'));
 try{
  const cwd=path.join(root,'repo1');materializeBehavioralFixture(cwd);
  const mailbox=path.join(root,'.lf-uec-witness');fs.mkdirSync(mailbox,{mode:0o700});
  const nonce='1'.repeat(32),args={cwd,workspaceRoot:root,mailbox,nonce,selection:'all',timeoutMs:1000};
  const pending=witness.requestBrokerWitness(args);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(mailbox,nonce+'.request.json'),'utf8')),{version:1,nonce,selector:'all'});
  const response={version:1,nonce,status:'complete',receiptSha256:'a'.repeat(64),exitCode:0,signal:null,tests:2,pass:2,fail:0};
  fs.writeFileSync(path.join(mailbox,nonce+'.response.json'),JSON.stringify(response),{mode:0o600});
  assert.deepEqual(await pending,response);
  await assert.rejects(witness.requestBrokerWitness(args));
  const other='2'.repeat(32),pendingBad=witness.requestBrokerWitness({...args,nonce:other});
  fs.writeFileSync(path.join(mailbox,other+'.response.json'),JSON.stringify({...response,nonce:other,tests:1,pass:999}),{mode:0o600});
  await assert.rejects(pendingBad,/invalid broker response/);
 }finally{fs.rmSync(root,{recursive:true,force:true});}
});
