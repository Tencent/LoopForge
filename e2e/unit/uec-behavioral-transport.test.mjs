import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {test} from 'node:test';
import {materializeBehavioralFixture} from '../lib/uec-behavioral-fixture.mjs';
import {buildCheckoutProbe,parseCheckoutProbe} from '../lib/uec-behavioral-transport.mjs';

const nonce='0123456789abcdef0123456789abcdef';
const setup=t=>{
  const root=fs.mkdtempSync(path.join(os.tmpdir(),'uec-transport-'));
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  const checkout=path.join(root,'repo'),manifest=materializeBehavioralFixture(checkout);
  return {root,request:{manifest,expectedDirectory:checkout,nonce}};
};
const execute=(request,env=process.env)=>{
  // Unit test executes only the trusted synthetic fixture, not model code.
  env={...env};delete env.NODE_TEST_CONTEXT;
  const result=spawnSync('/bin/sh',['-c',buildCheckoutProbe(request)],{
    cwd:request.expectedDirectory,env,encoding:'utf8',timeout:20000
  });
  return {result,report:parseCheckoutProbe(result.stdout||'',request)};
};

test('trusted synthetic checkout validates exact revision, content and real smoke tests',t=>{
  const {request}=setup(t),{result,report}=execute(request);
  assert.equal(result.status,0,result.stdout+result.stderr);
  assert.equal(report.ready,true,JSON.stringify(report));
  assert.equal(report.actualRevision,request.manifest.fixtureRevision);
  assert.equal(report.gitExitCode,0);
  assert.equal(report.cwdMatched,true);
  assert.equal(report.ownershipMatched,true);
  assert.equal(report.filesVerified,request.manifest.files.length);
  assert.equal(report.smokeExitCode,0);
});

test('missing Git fails closed before revision and reports actual capability',t=>{
  const {root,request}=setup(t);
  const bin=path.join(root,'bin');fs.mkdirSync(bin);
  for(const name of ['node','sha256sum','stat','id','mktemp','grep','cut','rm']){
    const located=spawnSync('/bin/sh',['-c','command -v "$1"','sh',name],{encoding:'utf8'});
    assert.equal(located.status,0,name);fs.symlinkSync(located.stdout.trim(),path.join(bin,name));
  }
  const {result,report}=execute(request,{PATH:bin,HOME:root,TMPDIR:root});
  assert.notEqual(result.status,0);
  assert.equal(report.ready,false);
  assert.deepEqual(report.missingTools,['git']);
  assert.equal(report.actualRevision,null);
  assert.equal(report.gitExitCode,null);
  assert.equal(report.smokeExitCode,null);
});

test('an unexpected but valid SHA is recorded and never accepted',t=>{
  const {request}=setup(t),actual=request.manifest.fixtureRevision;
  const wrong={...request,manifest:{...request.manifest,fixtureRevision:'0'.repeat(40)}};
  const {result,report}=execute(wrong);
  assert.notEqual(result.status,0);
  assert.equal(report.ready,false);
  assert.equal(report.actualRevision,actual);
  assert.equal(report.gitExitCode,0);
  assert.equal(report.filesVerified,0);
});

test('file mutation and incomplete or duplicate nonce markers fail closed',t=>{
  const {request}=setup(t);
  const passed=execute(request);assert.equal(passed.report.ready,true);
  const prefix='LF_UEC_CHECKOUT '+nonce+' ';
  const markers=passed.result.stdout.split(/\r?\n/).filter(x=>x.startsWith(prefix));
  for(const bad of [
    markers.slice(0,-1).join('\n'),
    [...markers,markers[0]].join('\n'),
    markers.map(x=>x.replace(nonce,'f'.repeat(32))).join('\n'),
    [...markers,prefix+'arbitrary secret output'].join('\n')
  ])assert.equal(parseCheckoutProbe(bad,request).ready,false);
  const unrelated=passed.result.stdout+'\nfixture unrelated token=private\n';
  const safe=JSON.stringify(parseCheckoutProbe(unrelated,request));
  assert.ok(!safe.includes('private'));
  fs.appendFileSync(path.join(request.expectedDirectory,'src/service.mjs'),'\n// changed\n');
  const mutated=execute(request);
  assert.notEqual(mutated.result.status,0);
  assert.equal(mutated.report.ready,false);
  assert.equal(mutated.report.smokeExitCode,null);
});

test('git status nonzero with empty stdout cannot masquerade as a clean checkout',t=>{
  const {root,request}=setup(t),bin=path.join(root,'shim');fs.mkdirSync(bin);
  const git=spawnSync('/bin/sh',['-c','command -v git'],{encoding:'utf8'}).stdout.trim();
  // Synthetic unit-only fault injection. The real checkout and all other Git
  // operations are unchanged; status intentionally returns error, no stdout.
  fs.writeFileSync(path.join(bin,'git'),'#!/bin/sh\nif [ "$1" = status ]; then exit 19; fi\nexec '+JSON.stringify(git)+' "$@"\n',{mode:0o700});
  const {result,report}=execute(request,{...process.env,PATH:bin+path.delimiter+process.env.PATH});
  assert.notEqual(result.status,0);
  assert.equal(report.ready,false);
  assert.equal(report.clean,false);
  assert.equal(report.smokeExitCode,null);
});

test('reject noncanonical unsafe fixture requests before generating shell',t=>{
  const {request}=setup(t);
  const bad=[
    {...request,nonce:'x;cat /etc/passwd'},
    {...request,nonce:[nonce]},
    {...request,expectedDirectory:request.expectedDirectory+'/../repo'},
    {...request,manifest:{...request.manifest,fixtureRevision:'bad'}},
    {...request,manifest:{...request.manifest,files:[{path:'../outside',sha256:'0'.repeat(64)}]}},
    {...request,manifest:{...request.manifest,files:[request.manifest.files[0],request.manifest.files[0]]}}
  ];
  for(const item of bad)assert.throws(()=>buildCheckoutProbe(item));
});
