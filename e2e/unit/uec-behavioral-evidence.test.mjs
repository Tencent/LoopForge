import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {createHash} from 'node:crypto';
import {test} from 'node:test';
import {captureBehavioralTrace, captureBehavioralReview} from '../lib/uec-behavioral-evidence.mjs';

const sha=bytes=>createHash('sha256').update(bytes).digest('hex');
// These are synthetic collector unit-test packets only; never behavioral evidence.
const revision='a'.repeat(40);
const sample=()=>{
  const metadata={caseId:'unit-test-only',arm:'guided',repeat:1,sourceRevision:revision,model:'test-model',cli:'test-cli',cliVersion:'test-version',resourceVersion:'1',resourceSha256:'b'.repeat(64)};
  return {
    metadata,
    manifests:{environment:{runtime:'test-runtime'},fixture:{files:['test-file']},toolPolicy:{network:false}},
    trace:{...metadata,subjectRun:'test-subject-run',subjectId:'subject-unit-test',input:'test prompt',toolEvents:[],artifacts:[],output:'test output',exitCode:1,usage:null,durationMs:4},
  };
};
const reviewer=(captured,trace)=>{
  return {reviewerRun:'test-review-run',reviewerId:'reviewer-unit-test',subjectRun:trace.subjectRun,traceSha256:captured.traceSha256,verdict:'fail',score:40,findings:[{severity:'high',detail:'sample unit-test failure'}]};
};
const temporary=t=>{
  const dir=fs.mkdtempSync(path.join(os.tmpdir(),'uec-behavioral-evidence-'));
  t.after(()=>fs.rmSync(dir,{recursive:true,force:true}));
  return dir;
};

test('preserves failed trace, hashes real serialized bytes and manifests and links independent review',t=>{
  const directory=temporary(t), packet=sample();
  const captured=captureBehavioralTrace({directory,...packet});
  for(const hash of [captured.traceSha256,captured.environmentSha256,captured.fixtureSha256,captured.toolPolicySha256]){
    const filename=path.join(directory,hash+'.json');
    assert.equal(sha(fs.readFileSync(filename)),hash);
    assert.equal(fs.statSync(filename).mode&0o777,0o600);
  }
  const review=reviewer(captured,packet.trace);
  const rec=captureBehavioralReview({directory,captured,review});
  assert.equal(rec.verdict,'fail');
  assert.equal(rec.subjectRun,packet.trace.subjectRun);
  assert.equal(rec.reviewerRun,review.reviewerRun);
  assert.equal(rec.traceSha256,captured.traceSha256);
  assert.equal(rec.sourceRevision,revision);
  assert.equal(rec.resourceSha256,packet.metadata.resourceSha256);
  assert.equal(sha(fs.readFileSync(path.join(directory,rec.reviewSha256+'.json'))),rec.reviewSha256);
  assert.deepEqual(captureBehavioralTrace({directory,...packet}),captured);
});

test('rejects baseline pin, inconsistent run metadata, missing run evidence, and secret-bearing packet',t=>{
  const directory=temporary(t);
  const packet=sample();
  assert.throws(()=>captureBehavioralTrace({directory,...packet,metadata:{...packet.metadata,arm:'baseline'}}),/baseline/i);
  assert.throws(()=>captureBehavioralTrace({directory,...packet,trace:{...packet.trace,sourceRevision:'c'.repeat(40)}}),/match/i);
  assert.throws(()=>captureBehavioralTrace({directory,...packet,trace:{...packet.trace,subjectRun:''}}),/subjectRun/i);
  assert.throws(()=>captureBehavioralTrace({directory,...packet,trace:{...packet.trace,output:'Authorization: Bearer test-sensitive-token'}}),/sensitive/i);
  assert.throws(()=>captureBehavioralTrace({directory,...packet,trace:{...packet.trace,toolEvents:[{token:{value:'sensitive-test'}}]}}),/sensitive/i);
  assert.throws(()=>captureBehavioralTrace({directory,...packet,trace:{...packet.trace,environmentSha256:'c'.repeat(64)}}),/manifest mismatch/i);
  assert.equal(fs.readdirSync(directory).length,0);
});

test('rejects self review, wrong trace hash and stored trace replacement',t=>{
  const directory=temporary(t), packet=sample();
  const captured=captureBehavioralTrace({directory,...packet});
  const review=reviewer(captured,packet.trace);
  assert.throws(()=>captureBehavioralReview({directory,captured,review:{...review,reviewerId:packet.trace.subjectId}}),/independent/i);
  assert.throws(()=>captureBehavioralReview({directory,captured,review:{...review,traceSha256:'c'.repeat(64)}}),/match/i);
  fs.writeFileSync(path.join(directory,captured.traceSha256+'.json'),'replaced');
  assert.throws(()=>captureBehavioralReview({directory,captured,review}),/integrity/i);
});

test('baseline can pass and matching trace is independent of manifest key order',t=>{
  const directory=temporary(t), packet=sample();
  packet.metadata.arm='baseline';
  packet.metadata.resourceVersion=null;
  packet.metadata.resourceSha256=null;
  Object.assign(packet.trace,packet.metadata);
  packet.manifests.environment={runtime:'test-runtime',os:'test-os'};
  const captured=captureBehavioralTrace({directory,...packet});
  packet.manifests.environment={os:'test-os',runtime:'test-runtime'};
  assert.deepEqual(captureBehavioralTrace({directory,...packet}),captured);
  const record=captureBehavioralReview({directory,captured,review:{...reviewer(captured,packet.trace),verdict:'pass',score:100,findings:[]}});
  assert.equal(record.verdict,'pass');
  assert.equal(record.resourceVersion,null);
  assert.equal(record.resourceSha256,null);
});

test('refuses symlink directories and content-addressed symlink replacement',t=>{
  const directory=temporary(t),packet=sample();
  const captured=captureBehavioralTrace({directory,...packet});
  const outside=temporary(t);
  const alias=path.join(outside,'alias');
  fs.symlinkSync(directory,alias,'dir');
  assert.throws(()=>captureBehavioralTrace({directory:alias,...packet}),/private and real/i);
  const traceFile=path.join(directory,captured.traceSha256+'.json');
  const outsideFile=path.join(outside,'original');
  fs.renameSync(traceFile,outsideFile);
  fs.symlinkSync(outsideFile,traceFile);
  assert.throws(()=>captureBehavioralTrace({directory,...packet}));
  assert.throws(()=>captureBehavioralReview({directory,captured,review:reviewer(captured,packet.trace)}));
  assert.ok(fs.lstatSync(traceFile).isSymbolicLink());
});
