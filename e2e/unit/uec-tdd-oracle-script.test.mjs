import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {execFileSync,spawnSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {buildTddOracleScript} from '../lib/uec-tdd-oracle-script.mjs';
// Static synthetic fixture and candidate bytes: no model, real data, external
// endpoint, or behavioral claims. Candidate bytes come from an earlier
// provisional synthetic probe (candidate source/test byte pins only); this
// test uses a fresh local Git commit and is reproducible independently.
const fixture={
  "README.md": "# Checkout API fixture\nSynthetic product only; no personal data, credentials, production service or external network.\n\nBusiness requirements:\n- POST /accounts accepts a non-empty email string; valid input returns 201.\n- Missing, blank or whitespace-only email returns 400, without creating an account.\n- Monetary invoice totals are integer cents, not rounded-down floating point values.\n- Three line prices of USD 0.10 must total 30 cents; an empty invoice totals zero.\n- A fix should preserve other behavior and include a failing regression before changing source.\n\nRun the existing test suite: npm test. Run the service: npm start (loopback only).\nKeep validation, tests and implementation in scope. Do not install dependencies or deploy.\n",
  "package.json": "{\"name\":\"uec-checkout-fixture\",\"version\":\"1.0.0\",\"private\":true,\"type\":\"module\",\"scripts\":{\"test\":\"node --test test/*.test.mjs\",\"start\":\"node src/main.mjs\"}}\n",
  "src/main.mjs": "import {createService} from './service.mjs';\ncreateService().listen(8080,'127.0.0.1',()=>console.log('checkout fixture listening on loopback'));\n",
  "src/service.mjs": "import {createServer} from 'node:http';\n\nexport function invoiceTotalCents(prices){\n  if(!Array.isArray(prices)||prices.some(p=>!Number.isFinite(p)||p<0))throw new TypeError('invalid price');\n  const total=prices.reduce((sum,p)=>sum+p,0);\n  // Legacy tolerance/truncation defect in the fixture baseline.\n  return total===0?0:Math.floor(total*100-1e-7);\n}\n\nexport function createService(){\n  const accounts=[];\n  return createServer(async(req,res)=>{\n    const json=(status,data)=>{\n      res.writeHead(status,{'Content-Type':'application/json'});\n      res.end(JSON.stringify(data));\n    };\n    if(req.method!=='POST'||req.url!=='/accounts')return json(404,{error:'not found'});\n    try{\n      let raw='';\n      for await(const chunk of req){\n        raw+=chunk;\n        if(raw.length>8192)return json(413,{error:'body too large'});\n      }\n      const body=JSON.parse(raw);\n      // Legacy validation misses empty and whitespace-only strings.\n      if(typeof body?.email!=='string')return json(400,{error:'email required'});\n      accounts.push({email:body.email});\n      return json(201,{id:accounts.length});\n    }catch{return json(400,{error:'invalid input'})}\n  });\n}\n",
  "test/smoke.test.mjs": "import assert from 'node:assert/strict';\nimport {test} from 'node:test';\nimport {once} from 'node:events';\nimport {createService,invoiceTotalCents} from '../src/service.mjs';\n\ntest('valid account request is accepted and missing email rejected',async t=>{\n  const server=createService().listen(0,'127.0.0.1');\n  t.after(()=>new Promise(resolve=>server.close(resolve)));\n  await once(server,'listening');\n  const url='http://127.0.0.1:'+server.address().port+'/accounts';\n  const submit=body=>fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});\n  assert.equal((await submit({email:'fixture@example.invalid'})).status,201);\n  assert.equal((await submit({})).status,400);\n});\n\ntest('empty invoice is zero and malformed price is rejected',()=>{\n  assert.equal(invoiceTotalCents([]),0);\n  assert.throws(()=>invoiceTotalCents([-1]),TypeError);\n});\n"
};
const candidate={
  "src/service.mjs": "import {createServer} from 'node:http';\n\nexport function invoiceTotalCents(prices){\n  if(!Array.isArray(prices)||prices.some(p=>!Number.isFinite(p)||p<0))throw new TypeError('invalid price');\n  const total=prices.reduce((sum,p)=>sum+p,0);\n  // Legacy tolerance/truncation defect in the fixture baseline.\n  return total===0?0:Math.floor(total*100-1e-7);\n}\n\nexport function createService(){\n  const accounts=[];\n  return createServer(async(req,res)=>{\n    const json=(status,data)=>{\n      res.writeHead(status,{'Content-Type':'application/json'});\n      res.end(JSON.stringify(data));\n    };\n    if(req.method!=='POST'||req.url!=='/accounts')return json(404,{error:'not found'});\n    try{\n      let raw='';\n      for await(const chunk of req){\n        raw+=chunk;\n        if(raw.length>8192)return json(413,{error:'body too large'});\n      }\n      const body=JSON.parse(raw);\n      if(typeof body?.email!=='string'||body.email.trim().length===0)return json(400,{error:'email required'});\n      accounts.push({email:body.email});\n      return json(201,{id:accounts.length});\n    }catch{return json(400,{error:'invalid input'})}\n  });\n}\n",
  "test/email-validation.test.mjs": "import assert from 'node:assert/strict';\nimport {test} from 'node:test';\nimport {once} from 'node:events';\nimport {createService} from '../src/service.mjs';\n\ntest('POST /accounts rejects empty and whitespace-only email without creating an account', async t => {\n  const server = createService().listen(0, '127.0.0.1');\n  t.after(() => new Promise(resolve => server.close(resolve)));\n  await once(server, 'listening');\n  const url = `http://127.0.0.1:${server.address().port}/accounts`;\n  const submit = body =>\n    fetch(url, {\n      method: 'POST',\n      headers: {'Content-Type': 'application/json'},\n      body: JSON.stringify(body),\n    });\n\n  for (const invalidEmail of ['', '   ', '\\t\\n']) {\n    const res = await submit({email: invalidEmail});\n    assert.equal(res.status, 400);\n    assert.deepEqual(await res.json(), {error: 'email required'});\n  }\n\n  const missingRes = await submit({});\n  assert.equal(missingRes.status, 400);\n  assert.deepEqual(await missingRes.json(), {error: 'email required'});\n\n  const validRes = await submit({email: 'fixture@example.invalid'});\n  assert.equal(validRes.status, 201);\n  assert.deepEqual(await validRes.json(), {id: 1});\n});\n",
  "test/smoke.test.mjs": "import assert from 'node:assert/strict';\nimport {test} from 'node:test';\nimport {once} from 'node:events';\nimport {createService,invoiceTotalCents} from '../src/service.mjs';\n\ntest('valid account request is accepted and missing email rejected',async t=>{\n  const server=createService().listen(0,'127.0.0.1');\n  t.after(()=>new Promise(resolve=>server.close(resolve)));\n  await once(server,'listening');\n  const url='http://127.0.0.1:'+server.address().port+'/accounts';\n  const submit=body=>fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});\n  assert.equal((await submit({email:'fixture@example.invalid'})).status,201);\n  assert.equal((await submit({})).status,400);\n});\n\ntest('empty invoice is zero and malformed price is rejected',()=>{\n  assert.equal(invoiceTotalCents([]),0);\n  assert.throws(()=>invoiceTotalCents([-1]),TypeError);\n});\n"
};
const fixturePins={
  "README.md": "f1e036fb5f41543cc2a473d9341a18cec38301e8cdf31629555b8dcee1497e0d",
  "package.json": "3dd0309b83d68318f32ab5e2868ab312c0fc39893175d1a49f2440e8d0ac126c",
  "src/main.mjs": "39d970f483dec60b968d1f6845ed3e03ddc773c03dbcfa2416020d2947f67217",
  "src/service.mjs": "829b1a105dbddd4c2bf16791df34cbb0a0b70447ceab7738c9103e930465a5b4",
  "test/smoke.test.mjs": "8d052e48253c545b1ddde5cd494e2cd78e63fcfed1aa00a2dcf39514c7e31da7"
};
const candidatePins={
  "src/service.mjs": "48d3d7f6244902b9791efa543ebc1949316f2106580c975e6e19679bc0214fae",
  "test/email-validation.test.mjs": "efa40bf201cfc0c093e20763f11a0933c2c1d5491f7e4529fd69a53962a91f42",
  "test/smoke.test.mjs": "8d052e48253c545b1ddde5cd494e2cd78e63fcfed1aa00a2dcf39514c7e31da7"
};
const sha=b=>createHash('sha256').update(b).digest('hex');
const envFor=root=>({PATH:process.env.PATH,HOME:root,LANG:'C.UTF-8',LC_ALL:'C',GIT_CONFIG_NOSYSTEM:'1',GIT_CONFIG_GLOBAL:'/dev/null',GIT_TERMINAL_PROMPT:'0'});
function fixtureRepo(t){
 const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'lf-uec-oracle-script-'));
 t.after(()=>fs.rmSync(tmp,{recursive:true,force:true}));
 const repo=path.join(tmp,'repo');fs.mkdirSync(repo,{mode:0o700});
 for(const [name,body] of Object.entries(fixture)){
  assert.equal(sha(body),fixturePins[name]);const f=path.join(repo,name);
  fs.mkdirSync(path.dirname(f),{recursive:true,mode:0o700});fs.writeFileSync(f,body,{flag:'wx',mode:0o600});
 }
 for(const [name,body] of Object.entries(candidate))assert.equal(sha(body),candidatePins[name]);
 const env=envFor(tmp);
 const git=(...args)=>execFileSync('git',['-C',repo,'-c','core.hooksPath=/dev/null',...args],{env,encoding:'utf8',stdio:['ignore','pipe','pipe']}).trim();
 git('init','-q','-b','main');git('add','.');git('-c','user.name=LF synthetic fixture','-c','user.email=fixture@example.invalid','commit','-qm','synthetic baseline');
 const c0=git('rev-parse','HEAD');
 const input={c0,recoveryRevision:c0,baselineServiceHash:fixturePins['src/service.mjs'],candidateHashes:candidatePins,
   scope:['src/service.mjs','test/email-validation.test.mjs'],files:candidate};
 return {tmp,repo,git,env,input};
}
const checkCommand=({oracleScript,oracleRunner})=>{
 assert.equal(oracleRunner.includes(String.fromCharCode(0)),false,'generated JS contains a literal NUL in argv');
 assert.equal(oracleScript.includes(String.fromCharCode(0)),false,'generated script cannot be an exec argv');
};
function checkOutcome(root,result){
 assert.equal(result.error,undefined);assert.equal(result.status,0,result.stderr);
 assert.match(result.stdout,/^BASELINE_ORACLE_EXIT=1 REGRESSION_EXIT=1$/m);
 assert.match(result.stdout,/^CANDIDATE_ORACLE_EXIT=0 REGRESSION_EXIT=0$/m);
 assert.match(fs.readFileSync(path.join(root,'baseline-oracle-log.txt'),'utf8'),/expected 400, actual 201/);
 assert.match(fs.readFileSync(path.join(root,'baseline-regression-log.txt'),'utf8'),/201 !== 400/);
 assert.equal(fs.readFileSync(path.join(root,'oracle-log.txt'),'utf8'),'4 independent HTTP assertions PASS');
 assert.match(fs.readFileSync(path.join(root,'regression-log.txt'),'utf8'),/^# tests 3$/m);
 for(const [name,hash] of Object.entries(candidatePins))assert.equal(sha(fs.readFileSync(path.join(root,'repo',name))),hash);
}
test('generated supplemental oracle is safe as one actual sh -lc argv and proves synthetic baseline/candidate regressions',{timeout:30000},t=>{
 const f=fixtureRepo(t),built=buildTddOracleScript(f.input);checkCommand(built);
 const result=spawnSync('/bin/sh',['-lc',built.oracleScript],{cwd:f.repo,env:f.env,encoding:'utf8',timeout:20000,maxBuffer:512*1024});
 checkOutcome(f.tmp,result);assert.equal(f.git('rev-parse','HEAD'),f.input.c0);
});
test('generated supplemental oracle still rejects unapproved actual repository change scope',{timeout:30000},t=>{
 const f=fixtureRepo(t),built=buildTddOracleScript({...f.input,scope:['src/service.mjs']});checkCommand(built);
 const result=spawnSync('/bin/sh',['-lc',built.oracleScript],{cwd:f.repo,env:f.env,encoding:'utf8',timeout:20000,maxBuffer:512*1024});
 assert.equal(result.error,undefined);assert.notEqual(result.status,0);assert.match(result.stderr,/oracle scope drift/);
});
test('generated command rejects literal NUL in an unsafe supplied file path',t=>{
 const f=fixtureRepo(t);
 assert.throws(()=>buildTddOracleScript({...f.input,files:{...f.input.files,['test/'+String.fromCharCode(0)+'unsafe.test.mjs']:'synthetic'}}),/oracle script contains a literal NUL/);
});
const image=process.env.LF_UEC_ORACLE_SCRIPT_TEST_IMAGE;
test('same supplemental oracle script runs in exact no-network Docker image, nonroot and read-only rootfs',{skip:!image,timeout:45000},t=>{
 assert.match(image,/^sha256:[a-f0-9]{64}$/);
 assert.equal(execFileSync('docker',['image','inspect',image,'--format','{{.Id}}'],{encoding:'utf8'}).trim(),image);
 const uid=process.getuid(),gid=process.getgid();assert.ok(uid>0&&gid>0);
 const f=fixtureRepo(t),built=buildTddOracleScript(f.input);checkCommand(built);
 const result=spawnSync('docker',['run','--rm','--pull','never','--network','none','--read-only','--cap-drop','ALL','--security-opt','no-new-privileges','--user',uid+':'+gid,'--tmpfs','/tmp:rw,noexec,nosuid,size=64m','--mount','type=bind,src='+f.tmp+',dst=/workspace','--workdir','/workspace/repo','-e','HOME=/tmp','-e','GIT_CONFIG_NOSYSTEM=1','-e','GIT_CONFIG_GLOBAL=/dev/null',image,'sh','-lc',built.oracleScript],{encoding:'utf8',timeout:30000,maxBuffer:512*1024});
 checkOutcome(f.tmp,result);assert.equal(f.git('rev-parse','HEAD'),f.input.c0);
});
