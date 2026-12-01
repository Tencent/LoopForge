import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {test} from 'node:test';
import {evidenceGate} from '../reviews/evidence-gate.mjs';

// Synthetic unit-test fixtures only; never accepted as real agent evidence.
const revision='b'.repeat(40);
const sha=s=>createHash('sha256').update(s).digest('hex');
const normal=[{id:'normal',critical:false}];
const critical=[{id:'critical',critical:true}];
function pair(caseId,repeat){
 return ['baseline','guided'].map(arm=>{
  const id=`${caseId}-${repeat}-${arm}`;
  return {caseId,arm,repeat,sourceRevision:revision,subjectRun:`subject-${id}`,reviewerRun:`review-${id}`,subjectId:'subject',reviewerId:'reviewer',traceSha256:sha(`trace-${id}`),reviewSha256:sha(`review-${id}`),verdict:'pass',model:'fixture-model',cli:'fixture-cli',cliVersion:'1.0.0',environmentSha256:sha('environment'),fixtureSha256:sha('fixture'),toolPolicySha256:sha('policy'),resourceVersion:arm==='guided'?'1.2.3':null,resourceSha256:arm==='guided'?sha('resource'):null};
 });
}
const strict=(cases,records)=>evidenceGate(cases,records,revision,{strict:true});
const repeated=()=>Array.from({length:5},(_,i)=>pair('critical',i+1)).flat();
test('strict gate rejects one pair for a critical case',()=>assert.equal(strict(critical,pair('critical',1)).eligibleForHumanReview,false));
test('strict gate accepts five distinct matched critical pairs without certification',()=>{
 const result=strict(critical,repeated());assert.equal(result.eligibleForHumanReview,true);assert.equal(result.minimumRecords,10);assert.equal(result.certified,false);
});
test('strict gate accepts additional matched repetitions',()=>assert.equal(strict(critical,[...repeated(),...pair('critical',6)]).eligibleForHumanReview,true));
test('strict gate rejects missing model metadata',()=>{const r=pair('normal',1);delete r[0].model;assert.equal(strict(normal,r).eligibleForHumanReview,false)});
test('strict gate rejects unmatched model, CLI, environment, fixture or tool policy',()=>{
 for(const field of ['model','cli','cliVersion','environmentSha256','fixtureSha256','toolPolicySha256']){const r=pair('normal',1);r[1][field]=field.endsWith('Sha256')?sha('other'):'other';assert.equal(strict(normal,r).eligibleForHumanReview,false,field)}
});
test('strict gate rejects a baseline with the subject resource loaded',()=>{const r=pair('normal',1);r[0].resourceVersion='1.2.3';r[0].resourceSha256=sha('resource');assert.equal(strict(normal,r).eligibleForHumanReview,false)});
test('strict gate rejects missing guided resource pin',()=>{const r=pair('normal',1);r[1].resourceSha256=null;assert.equal(strict(normal,r).eligibleForHumanReview,false)});
test('strict gate rejects drift in guided resource bytes across repetitions',()=>{const r=repeated();r[3].resourceSha256=sha('changed');assert.equal(strict(critical,r).eligibleForHumanReview,false)});
test('strict gate rejects reused runs and evidence across repetitions',()=>{const r=repeated();r[2].subjectRun=r[0].subjectRun;r[2].traceSha256=r[0].traceSha256;assert.equal(strict(critical,r).eligibleForHumanReview,false)});
test('strict gate rejects noncontiguous or invalid repetitions',()=>{const r=repeated();r[8].repeat=7;r[9].repeat=7;assert.equal(strict(critical,r).eligibleForHumanReview,false);const invalid=pair('normal',1);invalid[0].repeat=0;assert.equal(strict(normal,invalid).eligibleForHumanReview,false)});
test('strict gate rejects an empty or duplicate case matrix',()=>{assert.equal(strict([],[]).eligibleForHumanReview,false);assert.equal(strict([...normal,...normal],pair('normal',1)).eligibleForHumanReview,false)});
test('strict gate rejects malformed record rows without throwing',()=>assert.equal(strict(normal,[null,...pair('normal',1)]).eligibleForHumanReview,false));
test('strict gate rejects execution profile drift across matched repetitions',()=>{const r=repeated();r[2].model=r[3].model='other-model';assert.equal(strict(critical,r).eligibleForHumanReview,false)});
