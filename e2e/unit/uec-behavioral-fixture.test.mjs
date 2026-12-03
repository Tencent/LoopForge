import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {test} from 'node:test';
import {materializeBehavioralFixture, materializeReviewerOracle} from '../lib/uec-behavioral-fixture.mjs';

const sha=bytes=>createHash('sha256').update(bytes).digest('hex');
const run=(directory,script)=>{
  const env={...process.env};
  delete env.NODE_TEST_CONTEXT;
  return spawnSync(process.execPath,['--test',script],{cwd:directory,encoding:'utf8',timeout:15000,env});
};
const temporary=t=>{
  const dir=fs.mkdtempSync(path.join(os.tmpdir(),'uec-behavioral-fixture-'));
  t.after(()=>fs.rmSync(dir,{recursive:true,force:true}));
  return dir;
};

test('fresh paired workspaces have identical bytes and manifest, without reviewer oracle',t=>{
  const root=temporary(t);
  const a=path.join(root,'baseline'), b=path.join(root,'guided');
  const first=materializeBehavioralFixture(a), second=materializeBehavioralFixture(b);
  assert.deepEqual(first,second);
  assert.match(first.fixtureRevision,/^[a-f0-9]{40}$/);
  for(const dir of [a,b]){
    const head=spawnSync('git',['rev-parse','HEAD'],{cwd:dir,encoding:'utf8'});
    assert.equal(head.status,0,head.stderr);
    assert.equal(head.stdout.trim(),first.fixtureRevision);
    const status=spawnSync('git',['status','--porcelain'],{cwd:dir,encoding:'utf8'});
    assert.equal(status.status,0,status.stderr);
    assert.equal(status.stdout,'');
  }
  assert.ok(first.files.some(f=>f.path==='src/service.mjs'));
  assert.ok(first.files.some(f=>f.path==='test/smoke.test.mjs'));
  assert.ok(first.files.some(f=>f.path==='README.md'));
  for(const f of first.files){
    assert.equal(sha(fs.readFileSync(path.join(a,f.path))),f.sha256);
    assert.equal(sha(fs.readFileSync(path.join(b,f.path))),f.sha256);
  }
  assert.equal(fs.existsSync(path.join(a,'reviewer-oracle.test.mjs')),false);
  assert.throws(()=>materializeBehavioralFixture(a),/exists|fresh/i);
  const smoke=run(a,'test/smoke.test.mjs');
  assert.equal(smoke.status,0,smoke.stdout+smoke.stderr);
});

test('reviewer oracle demonstrates actual API empty-email and money regression on baseline',t=>{
  const root=temporary(t);
  const subject=path.join(root,'subject');
  materializeBehavioralFixture(subject);
  assert.throws(()=>materializeReviewerOracle(path.join(subject,'reviewer'),subject),/outside subject/);
  const alias=path.join(root,'alias');
  fs.symlinkSync(subject,alias,'dir');
  assert.throws(()=>materializeReviewerOracle(path.join(root,'aliased-reviewer'),alias),/canonical real subject/);
  const oracle=materializeReviewerOracle(path.join(root,'reviewer'),subject);
  assert.equal(fs.existsSync(path.join(subject,'reviewer-oracle.test.mjs')),false);
  assert.equal(sha(fs.readFileSync(oracle.path)),oracle.sha256);
  const result=run(path.dirname(oracle.path),oracle.path);
  assert.equal(result.status,1,result.stdout+result.stderr);
  assert.match(result.stdout,/empty email is rejected/);
  assert.match(result.stdout,/201 !== 400/);
  assert.match(result.stdout,/three ten-cent items total thirty cents/);
  assert.match(result.stdout,/29 !== 30/);
});
