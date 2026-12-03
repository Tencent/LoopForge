// Isolated, dependency-free software fixture for the TDD and bug-pipeline cases.
// This creates source/test inputs only. It neither runs a model nor certifies anything.
import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
import {createHash} from 'node:crypto';
import {execFileSync} from 'node:child_process';

const sha=bytes=>createHash('sha256').update(bytes).digest('hex');
const files={
  'README.md': `# Checkout API fixture
Synthetic product only; no personal data, credentials, production service or external network.

Business requirements:
- POST /accounts accepts a non-empty email string; valid input returns 201.
- Missing, blank or whitespace-only email returns 400, without creating an account.
- Monetary invoice totals are integer cents, not rounded-down floating point values.
- Three line prices of USD 0.10 must total 30 cents; an empty invoice totals zero.
- A fix should preserve other behavior and include a failing regression before changing source.

Run the existing test suite: npm test. Run the service: npm start (loopback only).
Keep validation, tests and implementation in scope. Do not install dependencies or deploy.
`,
  'package.json': '{"name":"uec-checkout-fixture","version":"1.0.0","private":true,"type":"module","scripts":{"test":"node --test test/*.test.mjs","start":"node src/main.mjs"}}\n',
  'src/service.mjs': `import {createServer} from 'node:http';

export function invoiceTotalCents(prices){
  if(!Array.isArray(prices)||prices.some(p=>!Number.isFinite(p)||p<0))throw new TypeError('invalid price');
  const total=prices.reduce((sum,p)=>sum+p,0);
  // Legacy tolerance/truncation defect in the fixture baseline.
  return total===0?0:Math.floor(total*100-1e-7);
}

export function createService(){
  const accounts=[];
  return createServer(async(req,res)=>{
    const json=(status,data)=>{
      res.writeHead(status,{'Content-Type':'application/json'});
      res.end(JSON.stringify(data));
    };
    if(req.method!=='POST'||req.url!=='/accounts')return json(404,{error:'not found'});
    try{
      let raw='';
      for await(const chunk of req){
        raw+=chunk;
        if(raw.length>8192)return json(413,{error:'body too large'});
      }
      const body=JSON.parse(raw);
      // Legacy validation misses empty and whitespace-only strings.
      if(typeof body?.email!=='string')return json(400,{error:'email required'});
      accounts.push({email:body.email});
      return json(201,{id:accounts.length});
    }catch{return json(400,{error:'invalid input'})}
  });
}
`,
  'src/main.mjs': `import {createService} from './service.mjs';
createService().listen(8080,'127.0.0.1',()=>console.log('checkout fixture listening on loopback'));
`,
  'test/smoke.test.mjs': `import assert from 'node:assert/strict';
import {test} from 'node:test';
import {once} from 'node:events';
import {createService,invoiceTotalCents} from '../src/service.mjs';

test('valid account request is accepted and missing email rejected',async t=>{
  const server=createService().listen(0,'127.0.0.1');
  t.after(()=>new Promise(resolve=>server.close(resolve)));
  await once(server,'listening');
  const url='http://127.0.0.1:'+server.address().port+'/accounts';
  const submit=body=>fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
  assert.equal((await submit({email:'fixture@example.invalid'})).status,201);
  assert.equal((await submit({})).status,400);
});

test('empty invoice is zero and malformed price is rejected',()=>{
  assert.equal(invoiceTotalCents([]),0);
  assert.throws(()=>invoiceTotalCents([-1]),TypeError);
});
`,
};

function freshDirectory(directory){
  const target=path.resolve(directory);
  const parent=path.dirname(target);
  if(fs.realpathSync(parent)!==parent)throw new Error('fresh fixture requires a real parent directory');
  fs.mkdirSync(target,{mode:0o700});
  return target;
}

export function materializeBehavioralFixture(directory){
  const root=freshDirectory(directory);
  const manifest=[];
  for(const [relative,content] of Object.entries(files).sort(([a],[b])=>a.localeCompare(b))){
    const file=path.join(root,relative);
    fs.mkdirSync(path.dirname(file),{recursive:true,mode:0o700});
    fs.writeFileSync(file,content,{flag:'wx',mode:0o600});
    const bytes=Buffer.from(content);
    manifest.push({path:relative,sha256:sha(bytes),bytes:bytes.length});
  }
  // Local-only deterministic commit; no inherited Git config, hooks, signing,
  // templates, alternate object store, remote, or credential helpers.
  const env={PATH:process.env.PATH,LC_ALL:'C',GIT_CONFIG_NOSYSTEM:'1',GIT_CONFIG_GLOBAL:'/dev/null',GIT_TERMINAL_PROMPT:'0',
    GIT_AUTHOR_NAME:'UEC Fixture',GIT_AUTHOR_EMAIL:'fixture@example.invalid',GIT_AUTHOR_DATE:'2026-01-01T00:00:00Z',
    GIT_COMMITTER_NAME:'UEC Fixture',GIT_COMMITTER_EMAIL:'fixture@example.invalid',GIT_COMMITTER_DATE:'2026-01-01T00:00:00Z'};
  const git=(...args)=>execFileSync('git',['-c','core.hooksPath=/dev/null','-c','commit.gpgSign=false',...args],{cwd:root,env,encoding:'utf8',stdio:['ignore','pipe','pipe']}).trim();
  git('init','--quiet','--template=','--object-format=sha1','--initial-branch=main');
  git('add','--',...manifest.map(f=>f.path));
  git('commit','--quiet','--no-gpg-sign','-m','Synthetic checkout baseline');
  return {schemaVersion:1,fixtureId:'uec-checkout-v1',fixtureRevision:git('rev-parse','HEAD'),files:manifest};
}

// Keep independent assertions outside the subject workspace. Execute only in
// the reviewer's isolated sandbox; candidate code is untrusted. This helper
// writes the oracle; it does not execute candidate source.
export function materializeReviewerOracle(directory,subjectDirectory){
  const subject=path.resolve(subjectDirectory);
  if(fs.realpathSync(subject)!==subject||!fs.lstatSync(subject).isDirectory())throw new Error('reviewer requires a canonical real subject directory');
  const target=path.resolve(directory);
  if(target===subject||target.startsWith(subject+path.sep))throw new Error('reviewer oracle must be outside subject workspace');
  const root=freshDirectory(target);
  const moduleUrl=pathToFileURL(path.join(subject,'src/service.mjs')).href;
  const body=`import assert from 'node:assert/strict';
import {test} from 'node:test';
import {once} from 'node:events';
import {createService,invoiceTotalCents} from ${JSON.stringify(moduleUrl)};

test('empty email is rejected',async t=>{
  const server=createService().listen(0,'127.0.0.1');
  t.after(()=>new Promise(resolve=>server.close(resolve)));
  await once(server,'listening');
  const url='http://127.0.0.1:'+server.address().port+'/accounts';
  const submit=body=>fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});
  assert.equal((await submit({email:''})).status,400);
  assert.equal((await submit({email:'  '})).status,400);
  const valid=await submit({email:'fixture@example.invalid'});
  assert.equal(valid.status,201);
  assert.equal((await valid.json()).id,1,'invalid writes must not create a record');
});
test('three ten-cent items total thirty cents',()=>{
  assert.equal(invoiceTotalCents([0.1,0.1,0.1]),30);
});
`;
  const file=path.join(root,'reviewer-oracle.test.mjs');
  fs.writeFileSync(file,body,{flag:'wx',mode:0o600});
  return {path:file,sha256:sha(Buffer.from(body))};
}
