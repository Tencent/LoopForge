import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {test} from 'node:test';
import {spawnSync} from 'node:child_process';
import {mkdtempSync,readFileSync,rmSync,writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';
import {evidenceGate} from '../reviews/evidence-gate.mjs';

// Synthetic unit-test fixtures only; never accepted as real agent evidence.
const revision='b'.repeat(40);
const sha=s=>createHash('sha256').update(s).digest('hex');
const normal=[{id:'normal',critical:false,resourceId:'normal-resource'}];
const critical=[{id:'critical',critical:true,resourceId:'critical-resource'}];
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
test('strict gate rejects cases without a validated resource identity',()=>{
 assert.equal(strict([{id:'normal',critical:false}],pair('normal',1)).eligibleForHumanReview,false);
});
test('strict gate rejects guided pin drift between cases of the same resource',()=>{
 const cases=[{id:'normal',critical:false,resourceId:'asset-a'},{id:'other',critical:false,resourceId:'asset-a'}];
 for(const [field,value] of [['resourceVersion','2.0.0'],['resourceSha256',sha('changed')]]){
  const records=[...pair('normal',1),...pair('other',1)];
  records[3][field]=value;
  assert.equal(strict(cases,records).eligibleForHumanReview,false,field);
 }
});
test('strict gate accepts consistent pins across cases of the same resource',()=>{
 const cases=[{id:'normal',critical:false,resourceId:'asset-a'},{id:'other',critical:false,resourceId:'asset-a'}];
 const result=strict(cases,[...pair('normal',1),...pair('other',1)]);
 assert.equal(result.eligibleForHumanReview,true);
 assert.equal(result.certified,false);
});
test('strict gate permits distinct resources to have independent pins',()=>{
 const cases=[{id:'normal',critical:false,resourceId:'asset-a'},{id:'other',critical:false,resourceId:'asset-b'}];
 const records=[...pair('normal',1),...pair('other',1)];
 records[3].resourceVersion='2.0.0';
 records[3].resourceSha256=sha('other');
 assert.equal(strict(cases,records).eligibleForHumanReview,true);
});
test('evidence CLI derives grouped resource identities from the validated matrix',()=>{
 const root=new URL('../reviews/',import.meta.url);
 const {resources}=JSON.parse(readFileSync(new URL('resource-matrix.json',root),'utf8'));
 const resource=resources[0];
 const records=resource.cases.flatMap(c=>Array.from({length:c.critical?5:1},(_,i)=>pair(c.id,i+1)).flat());
 // Intentional incomplete fixture: the CLI must detect drift in addition to missing evidence.
 for(const r of records){
  r.resourceId=r.caseId; // A record's self-declared identity must not split the trusted group.
  if(r.arm==='guided'&&r.caseId===resource.cases[1].id)r.resourceSha256=sha('conflicting snapshot');
 }
 const dir=mkdtempSync(join(tmpdir(),'lf-evidence-gate-'));
 try{
  const recordsFile=join(dir,'records.json');
  writeFileSync(recordsFile,JSON.stringify(records));
  const run=spawnSync(process.execPath,[fileURLToPath(new URL('check-evidence.mjs',root)),recordsFile,dir,revision],{encoding:'utf8'});
  assert.equal(run.status,1,run.stderr);
  const result=JSON.parse(run.stdout);
  assert.equal(result.certified,false);
  assert.equal(result.eligibleForHumanReview,false);
  assert.ok(result.errors.some(error=>error.includes('guided resource drift')&&error.includes(resource.resourceId)));
 }finally{rmSync(dir,{recursive:true,force:true})}
});
