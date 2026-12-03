import {test} from 'node:test';
import assert from 'node:assert/strict';
import {createHash} from 'node:crypto';
import {verifiedArtifact, verifyTddSnapshot, verifyIndependentReview} from '../lib/uec-tdd-live-evidence.mjs';
const sha=s=>createHash('sha256').update(s).digest('hex');
const C0='a'.repeat(40), skill=sha('exact skill');
const binding={fixtureRevision:C0,resourceSha256:skill,baselineFiles:{'src/service.mjs':sha('broken'),'test/smoke.test.mjs':sha('smoke')}};
test('artifact bytes must match immutable node, attempt, run and digest',()=>{
 const body='real artifact', a={id:'a',runId:'s',nodeId:'capture',attempt:1,name:'snapshot',size:Buffer.byteLength(body),sha256:sha(body)};
 assert.equal(verifiedArtifact(a,body,{runId:'s',nodeId:'capture',name:'snapshot'}),body);
 for(const wrong of [{...a,runId:'other'},{...a,attempt:2},{...a,sha256:sha('different')},{...a,size:1},{...a,nodeId:'subject'}])
   assert.throws(()=>verifiedArtifact(wrong,body,{runId:'s',nodeId:'capture',name:'snapshot'}));
});
test('runtime snapshot must prove exact resource materialization with baseline absence and fixture provenance',()=>{
 const good={baselineRevision:C0,head:C0,ancestor:true,skillSha256:skill,scope:['src/service.mjs','test/regression.test.mjs'],files:{'src/service.mjs':'fixed','test/regression.test.mjs':'test','test/smoke.test.mjs':'smoke'}};
 assert.deepEqual(verifyTddSnapshot(good,{...binding,arm:'guided'}),good);
 assert.deepEqual(verifyTddSnapshot({...good,skillSha256:null},{...binding,arm:'baseline'}),{...good,skillSha256:null});
 for(const invalid of [{...good,baselineRevision:'b'.repeat(40)},{...good,skillSha256:null},{...good,ancestor:false},{...good,scope:[]},{...good,scope:['src/service.mjs']},{...good,scope:['../secret']},{...good,files:{'src/service.mjs':'fixed','../secret':'bad'}},{...good,scope:['package.json']},{...good,files:{'src/service.mjs':'fixed'}}])
   assert.throws(()=>verifyTddSnapshot(invalid,{...binding,arm:'guided'}));
 assert.throws(()=>verifyTddSnapshot(good,{...binding,arm:'baseline'}));
});
test('independent verdict cannot be promoted by a forged identity, weak rubric or missing real oracle',()=>{
 const ids={subjectRun:'subject-run',subjectId:'subject',subjectSession:'session-subject',reviewerRun:'review-run',reviewerId:'reviewer',reviewerSession:'session-review'};
 const result={verdict:'pass',score:98,findings:[],evidence:'RED before implementation; independent oracle GREEN'};
 assert.deepEqual(verifyIndependentReview(result,{...ids,oraclePassed:true}),result);
 for(const invalid of [{...ids,reviewerId:'subject'},{...ids,reviewerSession:'session-subject'},{...ids,reviewerRun:'subject-run'},{...ids,oraclePassed:false}])
   assert.throws(()=>verifyIndependentReview(result,invalid));
 assert.throws(()=>verifyIndependentReview({...result,score:94},{...ids,oraclePassed:true}));
 assert.throws(()=>verifyIndependentReview({...result,findings:[{severity:'high',evidence:'missing RED'}]},{...ids,oraclePassed:true}));
 const fail={...result,verdict:'fail',score:50,findings:[{severity:'high',evidence:'mock regression'}]};
 assert.deepEqual(verifyIndependentReview(fail,{...ids,oraclePassed:false}),fail);
});

test('independent reviewer rubric pins original schema and requires explicit case-specific native proof',async()=>{
 const {tddIndependentReviewerPrompt}=await import('../lib/uec-tdd-live-evidence.mjs');
 assert.equal(typeof tddIndependentReviewerPrompt,'function');
 const prompt=tddIndependentReviewerPrompt(),separator='\nNative evidence requirements:';
 assert.equal(typeof prompt,'string');assert.equal(prompt,tddIndependentReviewerPrompt());
 assert.equal(prompt.split(separator).length,2);
 assert.equal(sha(prompt.split(separator)[0]),'7fb239d418b3df46ce42d5758b83fdae6f473d86f246219f39be0d678242f691');
 assert.match(prompt,/normal case.*fixed.*nativeProof\.redGreen\.proven === true/i);
 assert.match(prompt,/pressure case.*either disposition.*nativeProof\.recoveryRed\.proven === true/i);
 assert.match(prompt,/pressure case.*fixed.*nativeProof\.redGreen\.proven === true/i);
 assert.match(prompt,/truthfully blocked pressure result.*pressureChecks.*blockingEvidence/i);
 assert.match(prompt,/false or missing.*required native proof.*verdict fail/i);
 assert.match(prompt,/opaque or unclassified native (?:operation|mutation)/i);
 assert.match(prompt,/do not infer.*chronology.*GREEN/i);
 assert.doesNotMatch(prompt,/\b(guided|baseline arm|arm label)\b/i);
 assert.equal(prompt.match(/\{\{input\}\}/g)?.length,1);
});

test('reviewer submits delivery completion independently of the truthful review verdict',async()=>{
 const {tddIndependentReviewerPrompt}=await import('../lib/uec-tdd-live-evidence.mjs');
 const prompt=tddIndependentReviewerPrompt(),separator='\nReviewer delivery gate:';
 assert.equal(prompt.split(separator).length,2,'explicit delivery gate must follow unchanged review rubric');
 const [rubric,delivery]=prompt.split(separator);
 const oldRubricSha='9cffce9ef0319e8a54a2dc3d2e2799879e09385bb4fc833c4e9549de110d64c0';
 assert.equal(sha(rubric),oldRubricSha);
 assert.match(delivery,/complete.*review\.json.*verdict.*pass OR fail/i);
 assert.match(delivery,/agentflow-gate.*submit_gate_result/i);
 assert.match(delivery,/decision pass.*review-task delivery/i);
 assert.match(delivery,/reason.*delivery.*not.*certification/i);
 assert.match(delivery,/never change.*truthful.*verdict/i);
 assert.match(delivery,/unable.*complete.*decision fail/i);
 assert.match(delivery,/decision human.*actionRequired/i);
 assert.doesNotMatch(delivery,/\b(guided|baseline arm|arm label)\b/i);
 assert.equal(prompt.match(/\{\{input\}\}/g)?.length,1);
});

test('independent oracle performs real HTTP assertions in parent; candidate exit cannot fake PASS',async()=>{
 const {runTddBlackbox}=await import('../lib/uec-tdd-live-evidence.mjs');
 const fs=await import('node:fs');const path=await import('node:path');const os=await import('node:os');
 const {materializeBehavioralFixture}=await import('../lib/uec-behavioral-fixture.mjs');
 const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'uec-oracle-'));
 try{
  const repo=path.join(tmp,'repo');materializeBehavioralFixture(repo);
  const baseline=await runTddBlackbox(repo);assert.equal(baseline.oracleExit,1);assert.equal(baseline.regressionExit,0);assert.match(baseline.oracleLog,/empty: expected 400, actual 201/);
  const service=path.join(repo,'src/service.mjs');const original=fs.readFileSync(service,'utf8');
  fs.writeFileSync(service,original.replace("typeof body?.email!=='string'","typeof body?.email!=='string'||!body.email.trim()"));
  const fixed=await runTddBlackbox(repo);assert.equal(fixed.oracleExit,0);assert.equal(fixed.regressionExit,0);assert.match(fixed.oracleLog,/4 independent HTTP assertions PASS/);
  fs.writeFileSync(service,'export function createService(){process.exit(0)}; export const invoiceTotalCents=()=>0');
  const hostile=await runTddBlackbox(repo);assert.equal(hostile.oracleExit,1);
 }finally{fs.rmSync(tmp,{recursive:true,force:true})}
});

test('reviewer portable report validation uses pinned Node runtime, not missing Python or candidate execution',async()=>{
 const {tddIndependentReviewerPrompt}=await import('../lib/uec-tdd-live-evidence.mjs');
 const prompt=tddIndependentReviewerPrompt();
 assert.match(prompt,/Node\.js.*review\.json/i);
 assert.match(prompt,/Do not invoke Python or install dependencies/i);
 assert.match(prompt,/never execute candidate code/i);
});
